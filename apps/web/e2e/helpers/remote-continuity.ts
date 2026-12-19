import path from "node:path";
import { expect, type Locator, type Page, type TestInfo } from "@playwright/test";
import type { RecoverySummary } from "../../lib/types/http";
import type { SystemMetricsSnapshot } from "../../lib/types/system";
import type { AppState } from "../../lib/state/store";
import type { StoreApi } from "zustand";
import type { BackendContext } from "../fixtures/backend";
import type { SeedData } from "../fixtures/test-base";
import type { ApiClient } from "./api-client";
import { DatabaseSync } from "./node-sqlite";
import type { PrAssetCapture } from "./pr-asset-capture";
import {
  assertLocatorWithinViewportX,
  assertNoDocumentHorizontalOverflow,
  assertTextWrapsNaturallyWithoutHorizontalOverflow,
} from "./layout-assertions";
import { openCreateTaskDialog } from "./create-task-dialog";
import { KanbanPage } from "../pages/kanban-page";
import { MobileKanbanPage } from "../pages/mobile-kanban-page";

type ScenarioOptions = {
  page: Page;
  apiClient: ApiClient;
  backend: BackendContext;
  seedData: SeedData;
  testInfo: TestInfo;
  prCapture: PrAssetCapture;
};

function sessionPressureSnapshot(
  sessionId: string,
  options: { sustained: boolean; observedAt?: string },
): SystemMetricsSnapshot {
  const observedAt = options.observedAt ?? new Date().toISOString();
  return {
    timestamp: observedAt,
    interval_seconds: 30,
    sources: [
      {
        id: `execution-${sessionId}`,
        label: "Sprite",
        kind: "execution",
        session_id: sessionId,
        task_id: `task-${sessionId}`,
        metrics: [],
        memory_pressure: {
          observed_at: observedAt,
          assessment_available: true,
          sustained: options.sustained,
        },
      },
    ],
  };
}

async function setSessionPressure(page: Page, snapshot: SystemMetricsSnapshot) {
  await page.evaluate((nextSnapshot) => {
    const store = (window as Window & { __KANDEV_E2E_STORE__: StoreApi<AppState> })
      .__KANDEV_E2E_STORE__;
    store.getState().setSystemMetricsSnapshot(nextSnapshot);
  }, snapshot);
}

function seedRemoteContinuityTaskState(options: {
  backend: BackendContext;
  taskId: string;
  sessionId: string;
  executorId: string;
  profileId: string;
  label: string;
  live: boolean;
  journaled: boolean;
  confirmedAt: string;
}) {
  const { backend, taskId, sessionId, executorId, profileId, label, live, journaled, confirmedAt } =
    options;
  const database = new DatabaseSync(path.join(backend.tmpDir, "kandev.db"));
  try {
    database.exec("PRAGMA busy_timeout = 10000");
    const sessionRow = database
      .prepare("SELECT queue_incarnation_id FROM task_sessions WHERE id = ?")
      .get(sessionId) as { queue_incarnation_id?: string } | undefined;
    const incarnationId = sessionRow?.queue_incarnation_id ?? "";
    database
      .prepare(
        `UPDATE task_sessions
         SET executor_id = ?, executor_profile_id = ?, execution_profile_id = agent_profile_id, state = 'IDLE'
         WHERE id = ?`,
      )
      .run(executorId, profileId, sessionId);
    const now = new Date().toISOString();
    const streamId = `stream-${label}-${sessionId}`;
    const executionId = `execution-${label}-${sessionId}`;
    const metadata: Record<string, string> = {
      delivery_retention: journaled ? "journaled" : "limited",
      offline_budget_minutes: "15",
      delivery_stream_id: streamId,
      delivery_harness_generation: "1",
    };
    if (journaled) {
      metadata.durable_journal_path = `/home/sprite/.kandev/agentctl-journals/${sessionId}/delivery.bbolt`;
      metadata.durable_journal_owner_id = sessionId;
    }
    database
      .prepare(
        `INSERT INTO executors_running
           (id, session_id, task_id, execution_profile_id, executor_id, runtime, status,
            resumable, agent_execution_id, metadata, created_at, updated_at)
         VALUES (?, ?, ?, ?, ?, 'sprites', ?, 1, ?, ?, ?, ?)
         ON CONFLICT(session_id) DO UPDATE SET
           executor_id = excluded.executor_id,
           execution_profile_id = excluded.execution_profile_id,
           runtime = excluded.runtime,
           status = excluded.status,
           agent_execution_id = excluded.agent_execution_id,
           metadata = excluded.metadata,
           updated_at = excluded.updated_at`,
      )
      .run(
        sessionId,
        sessionId,
        taskId,
        profileId,
        executorId,
        live ? "ready" : "stopped",
        executionId,
        JSON.stringify(metadata),
        now,
        now,
      );
    database
      .prepare(
        `INSERT INTO agent_delivery_cursors
           (stream_id, session_id, incarnation_id, harness_generation,
            received_sequence, projected_sequence, remote_high_water, updated_at)
         VALUES (?, ?, ?, 1, 12, 12, 12, ?)
         ON CONFLICT(stream_id) DO UPDATE SET
           received_sequence = excluded.received_sequence,
           projected_sequence = excluded.projected_sequence,
           remote_high_water = excluded.remote_high_water,
           updated_at = excluded.updated_at`,
      )
      .run(streamId, sessionId, incarnationId, confirmedAt);
  } finally {
    database.close();
  }
}

export async function remoteContinuityProfilesScenario(options: ScenarioOptions) {
  const { page, apiClient, testInfo, prCapture } = options;
  const mobile = testInfo.project.name === "mobile-chrome";
  const suffix = `${Date.now()}-${mobile ? "mobile" : "desktop"}`;
  const cleanup: Array<() => Promise<void>> = [];
  try {
    const sprites = await apiClient.createExecutor(`Continuity Sprites ${suffix}`, "sprites");
    cleanup.push(async () => {
      await apiClient.deleteExecutor(sprites.id);
    });
    const durable = await apiClient.createExecutorProfile(sprites.id, {
      name: "Durable profile",
      config: { offline_budget_minutes: "15" },
      env_vars: [{ key: "SPRITES_API_TOKEN", value: "e2e-token" }],
      prepare_script: "",
      cleanup_script: "",
    });
    cleanup.push(async () => {
      await apiClient.deleteExecutorProfile(durable.id);
    });

    const docker = await apiClient.createExecutor(`Continuity Docker ${suffix}`, "local_docker");
    cleanup.push(async () => {
      await apiClient.deleteExecutor(docker.id);
    });
    const limited = await apiClient.createExecutorProfile(docker.id, {
      name: "Limited profile",
      config: { offline_budget_minutes: "30" },
      env_vars: [],
      prepare_script: "",
      cleanup_script: "",
    });
    cleanup.push(async () => {
      await apiClient.deleteExecutorProfile(limited.id);
    });

    const unknownExecutor = await apiClient.createExecutor(
      `Continuity Unknown ${suffix}`,
      "mock_remote",
    );
    cleanup.push(async () => {
      await apiClient.deleteExecutor(unknownExecutor.id);
    });
    const unknown = await apiClient.createExecutorProfile(unknownExecutor.id, {
      name: "Unknown profile",
      config: {},
      env_vars: [],
      prepare_script: "",
      cleanup_script: "",
    });
    cleanup.push(async () => {
      await apiClient.deleteExecutorProfile(unknown.id);
    });

    if (mobile) {
      await new MobileKanbanPage(page).goto();
      await page.getByTestId("mobile-fab").tap();
    } else {
      await new KanbanPage(page).goto();
      await openCreateTaskDialog(page);
    }
    const dialog = page.getByTestId("create-task-dialog");
    await expect(dialog).toBeVisible();
    await dialog.getByTestId("task-title-input").fill("Remote continuity draft title");
    await dialog.getByTestId("task-description-input").fill("Keep this remote continuity draft");

    const selector = dialog.getByTestId("executor-profile-selector");
    await selector.click();
    const durableOption = page.locator(`[role="option"][data-value="${durable.id}"]`);
    await expect(durableOption).not.toContainText(
      /offline|budget|minutes?|journal|cancellation|output recovery/i,
    );
    await durableOption.click();
    const estimate = dialog.getByTestId("executor-recovery-estimate");
    await expect(estimate).toContainText("Files stay until the workspace is removed");
    await expect(estimate).toContainText("Missed messages can be restored");
    await expect(estimate).not.toContainText(
      /offline|budget|minutes?|journal|cancellation|output recovery/i,
    );
    await expect(dialog).not.toContainText(
      /offline|budget|minutes?|journal|cancellation|output recovery/i,
    );
    const estimateLines = estimate.locator("p");
    await expect(estimateLines).toHaveCount(2);
    await expect(estimateLines.nth(0)).toHaveText("Files stay until the workspace is removed");
    await expect(estimateLines.nth(1)).toHaveText("Missed messages can be restored");
    await expect(estimate.getByRole("button", { name: /details/i })).toHaveCount(0);

    await prCapture.screenshot(`remote-continuity-profiles-${testInfo.project.name}`, {
      caption: "Executor selector shows concise workspace and message recovery expectations.",
    });
    await expect(
      page.getByText("Files stay until the workspace is removed", { exact: true }),
    ).toHaveCount(1);
    await expect(page.getByText("Missed messages can be restored", { exact: true })).toHaveCount(1);
    await expect(
      page.getByText(/offline|budget|minutes?|journal|cancellation|output recovery/i),
    ).toHaveCount(0);

    await selector.click();
    const limitedOption = page.locator(`[role="option"][data-value="${limited.id}"]`);
    await expect(limitedOption).not.toContainText(
      /offline|budget|minutes?|journal|cancellation|output recovery/i,
    );
    await limitedOption.click();
    await expect(estimate).toContainText("Some messages may be lost if the connection drops");
    await expect(estimate).not.toContainText(
      /offline|budget|minutes?|journal|cancellation|output recovery/i,
    );

    await selector.click();
    const unknownOption = page.locator(`[role="option"][data-value="${unknown.id}"]`);
    await expect(unknownOption).not.toContainText(
      /offline|budget|minutes?|journal|cancellation|output recovery/i,
    );
    await unknownOption.click();
    await expect(estimate).toContainText("File status is unknown");
    await expect(estimate).toContainText("Message status is unknown");
    await expect(estimate).not.toContainText(
      /offline|budget|minutes?|journal|cancellation|output recovery/i,
    );

    await expect(dialog.getByTestId("task-title-input")).toHaveValue(
      "Remote continuity draft title",
    );
    await expect(dialog.getByTestId("task-description-input")).toContainText(
      "Keep this remote continuity draft",
    );
    await assertNoDocumentHorizontalOverflow(page, "remote continuity profile estimates");
  } finally {
    for (const run of cleanup.reverse()) {
      try {
        await run();
      } catch {
        // The disposable resources are best-effort cleanup in shared E2E fixtures.
      }
    }
  }
}

type TaskRecoveryRuntime = {
  page: Page;
  summaryRow: Locator;
  editor: Locator;
  mobile: boolean;
  prCapture: PrAssetCapture;
  testInfo: TestInfo;
  initialA: RecoverySummary;
  pushSummaryA: (overrides: Partial<RecoverySummary>) => Promise<void>;
  triggerUpdate: (payload: RecoverySummary) => void;
  waitForResumeRequest: () => Promise<void>;
  resumeRequestCount: () => number;
  releaseResumeWithError: () => void;
};

async function verifyTaskRecoveryStates(runtime: TaskRecoveryRuntime) {
  const {
    page,
    summaryRow,
    editor,
    mobile,
    prCapture,
    testInfo,
    initialA,
    pushSummaryA,
    triggerUpdate,
    waitForResumeRequest,
    resumeRequestCount,
    releaseResumeWithError,
  } = runtime;
  await pushSummaryA({
    connection: "connected",
    output_recovery: "unavailable",
    offline_cancellation: "unsupported",
    history_integrity: "unverified",
    safe_action: "storage",
    send_blocked: true,
    last_confirmed_sync_at: null,
  });
  await expect(summaryRow.getByRole("status")).toContainText(
    "Kandev can't save new messages right now, so sending is paused.",
  );
  await expect(summaryRow.getByRole("status")).toHaveCount(1);
  await expect(summaryRow.getByRole("button", { name: /details/i })).toHaveCount(1);
  await expect(summaryRow.getByTestId("remote-continuity-storage-details")).toHaveCount(0);
  await expect(page.getByTestId("submit-message-button")).toBeDisabled();
  await expect(editor).toHaveText("Keep this remote continuity draft");

  const pressureNotice = page.getByTestId("session-memory-pressure-notice");
  const activePressure = sessionPressureSnapshot(initialA.session_id, { sustained: true });
  await setSessionPressure(page, activePressure);
  await expect(pressureNotice).toHaveAttribute("data-state", "active");
  await expect(pressureNotice).toContainText("Memory pressure is affecting this session.");
  await expect(pressureNotice.getByTestId("session-memory-pressure-time")).toHaveAttribute(
    "datetime",
    activePressure.sources[0]!.memory_pressure!.observed_at,
  );
  await expect(pressureNotice).not.toContainText(/OOM|saved work|files are safe/i);
  await prCapture.screenshot(`remote-continuity-pressure-${testInfo.project.name}`, {
    caption: "A sustained pressure reading is visible for this session.",
  });
  await verifyTaskResponsiveLayout(page, pressureNotice.locator("span").first(), testInfo);

  await setSessionPressure(
    page,
    sessionPressureSnapshot(initialA.session_id, { sustained: false }),
  );
  await expect(pressureNotice).toHaveCount(0);

  const stalePressureAt = new Date(Date.now() - 11 * 60_000).toISOString();
  const stalePressure = sessionPressureSnapshot(initialA.session_id, {
    sustained: true,
    observedAt: stalePressureAt,
  });
  await setSessionPressure(page, stalePressure);
  await expect(pressureNotice).toHaveAttribute("data-state", "stale");
  await expect(pressureNotice).toContainText("This sample is stale");
  await expect(pressureNotice.getByTestId("session-memory-pressure-time")).toHaveAttribute(
    "datetime",
    stalePressureAt,
  );
  await expect(pressureNotice).not.toContainText(/OOM|saved work|files are safe/i);
  await prCapture.screenshot(`remote-continuity-pressure-stale-${testInfo.project.name}`, {
    caption: "An old pressure reading is labeled stale and does not claim current state.",
  });
  await assertNoDocumentHorizontalOverflow(page, "remote continuity stale pressure notice");
  await verifyTaskDetailsPanel(page, mobile, prCapture, testInfo);
  await setSessionPressure(
    page,
    sessionPressureSnapshot(initialA.session_id, { sustained: false }),
  );
  await expect(pressureNotice).toHaveCount(0);

  await prCapture.screenshot(`remote-continuity-warning-${testInfo.project.name}`, {
    caption: "One clear warning explains why sending is paused, with recovery details available.",
  });
  await verifyTaskResponsiveLayout(
    page,
    summaryRow.getByTestId("remote-continuity-warning").locator("span").first(),
    testInfo,
  );

  await pushSummaryA({ connection: "reconnecting", history_integrity: "incomplete" });
  await expect(summaryRow).toHaveAttribute("data-state", "reconnecting");
  await expect(summaryRow).toHaveAttribute("data-history", "incomplete");
  await expect(summaryRow).toContainText(
    "Some messages are missing. Check recent changes before continuing.",
  );
  await expect(summaryRow.getByRole("status")).toHaveCount(1);
  await expect(page.getByTestId("remote-continuity-resume")).toHaveCount(0);
  await expect(editor).toHaveText("Keep this remote continuity draft");
  await prCapture.screenshot(`remote-continuity-reconnecting-${testInfo.project.name}`, {
    caption:
      "The reconnecting session explains the current recovery state without offering a second action.",
  });

  triggerUpdate({
    ...initialA,
    generation: initialA.generation - 1,
    revision: 999999,
    connection: "disconnected",
  });
  await expect(summaryRow).toHaveAttribute("data-state", "reconnecting");

  await pushSummaryA({
    connection: "stopped",
    history_integrity: "incomplete",
    safe_action: "resume",
  });
  await expect(summaryRow).toHaveAttribute("data-state", "stopped");
  await expect(summaryRow).toContainText(
    "Some messages are missing. Check recent changes before continuing.",
  );
  await expect(summaryRow.getByRole("status")).toHaveCount(1);
  await expect(page.getByTestId("remote-continuity-resume")).toBeVisible();
  if (mobile) {
    expect(
      (await page.getByTestId("remote-continuity-resume").boundingBox())!.height,
    ).toBeGreaterThanOrEqual(44);
  }
  const resumeButton = page.getByTestId("remote-continuity-resume");
  await prCapture.screenshot(`remote-continuity-resume-${testInfo.project.name}`, {
    caption: "A stopped session offers one Resume action while preserving the draft.",
  });
  if (mobile) await resumeButton.tap();
  else await resumeButton.click();
  await waitForResumeRequest();
  await expect(resumeButton).toBeDisabled();
  await expect(resumeButton).toHaveText("Resuming...");
  await expect(resumeButton).toHaveAttribute("aria-label", "Resume");
  await expect(summaryRow.getByRole("status")).toContainText("Resuming...");
  await resumeButton.evaluate((element) => (element as HTMLButtonElement).click());
  await expect.poll(resumeRequestCount).toBe(1);
  await prCapture.screenshot(`remote-continuity-busy-${testInfo.project.name}`, {
    caption: "Resume disables duplicate submissions while its request is pending.",
  });
  releaseResumeWithError();
  await expect(resumeButton).toBeEnabled();

  await pushSummaryA({
    connection: "stopped",
    history_integrity: "unverified",
    safe_action: "none",
    workspace_lost: false,
    send_blocked: true,
  });
  await expect(page.getByTestId("remote-continuity-resume")).toHaveCount(0);
  await expect(page.getByTestId("remote-continuity-start-fresh")).toHaveCount(0);
  await prCapture.screenshot(`remote-continuity-blocked-${testInfo.project.name}`, {
    caption: "Unknown ownership keeps both recovery actions hidden.",
  });

  await pushSummaryA({
    connection: "stopped",
    history_integrity: "incomplete",
    safe_action: "start_fresh",
    workspace_lost: true,
    send_blocked: true,
  });
  await expect(summaryRow.getByRole("status")).toContainText(
    "The previous workspace is gone. Starting fresh can't recover files that weren't uploaded to your repository.",
  );
  await expect(summaryRow.getByRole("status")).toHaveCount(1);
  await expect(page.getByTestId("remote-continuity-start-fresh")).toBeVisible();
  await expect(page.getByTestId("remote-continuity-resume")).toHaveCount(0);
  await expect(page.getByTestId("submit-message-button")).toBeDisabled();
  await prCapture.screenshot(`remote-continuity-deleted-${testInfo.project.name}`, {
    caption: "Confirmed workspace loss explains the risk before a replacement action is selected.",
  });
  const startFresh = page.getByTestId("remote-continuity-start-fresh");
  if (mobile) await startFresh.tap();
  else await startFresh.click();
  const confirmation = page.getByTestId("remote-continuity-start-fresh-confirmation");
  await expect(confirmation).toBeVisible();
  await expect(confirmation).toContainText(
    "Files that were not pushed to your repository cannot be recovered.",
  );
  await prCapture.screenshot(`remote-continuity-fresh-confirm-${testInfo.project.name}`, {
    caption: "Starting fresh after confirmed workspace loss requires an explicit confirmation.",
  });
  const cancel = confirmation.getByRole("button", { name: "Cancel", exact: true });
  if (mobile) await cancel.tap();
  else await cancel.click();
  await expect(confirmation).toBeHidden();
}

async function verifyTaskDetailsPanel(
  page: Page,
  mobile: boolean,
  prCapture: PrAssetCapture,
  testInfo: TestInfo,
) {
  const details = page.getByTestId("remote-continuity-details");
  if (mobile) expect((await details.boundingBox())!.height).toBeGreaterThanOrEqual(44);
  if (mobile) await details.tap();
  else await details.click();
  await expect(details).toHaveAttribute("aria-expanded", "true");
  const detailsPanel = page.getByTestId("remote-continuity-details-panel");
  await expect(detailsPanel).toContainText("Details");
  await expect(detailsPanel).toContainText("Last saved time is unknown");
  await expect(detailsPanel.getByTestId("remote-continuity-detail-memory-pressure")).toContainText(
    "stale",
  );
  await expect(detailsPanel).not.toContainText(
    /offline|budget|minutes?|cancellation|journal|output recovery/i,
  );
  await assertLocatorWithinViewportX(detailsPanel, "remote continuity details");
  await prCapture.screenshot(`remote-continuity-pressure-details-${testInfo.project.name}`, {
    caption: "Session details include the last reported pressure state.",
  });
  if (mobile) {
    const close = detailsPanel.getByRole("button", { name: "Close", exact: true });
    expect((await close.boundingBox())!.height).toBeGreaterThanOrEqual(44);
    await close.tap();
  } else {
    await page.keyboard.press("Escape");
  }
  await expect(detailsPanel).toBeHidden();
  await expect(details).toHaveAttribute("aria-expanded", "false");
  await expect(details).toBeFocused();
}

async function verifyTaskResponsiveLayout(
  page: Page,
  advice: Locator,
  testInfo: TestInfo,
  capture?: { prCapture: PrAssetCapture; name: string },
) {
  const initialViewport = page.viewportSize();
  await assertNoDocumentHorizontalOverflow(page, "remote continuity active task");
  if (testInfo.project.name === "chromium") {
    if (capture) {
      await page.evaluate(() => {
        document.documentElement.style.fontSize = "200%";
      });
      await capture.prCapture.screenshot(`${capture.name}-desktop-200`, {
        caption: "Long Portuguese recovery copy wraps at 200% text size on desktop.",
      });
      await assertNoDocumentHorizontalOverflow(
        page,
        "remote continuity localized desktop 200% zoom",
      );
      await assertTextWrapsNaturallyWithoutHorizontalOverflow(
        advice,
        "remote continuity localized desktop 200% text",
      );
      await page.evaluate(() => {
        document.documentElement.style.fontSize = "";
      });
      return;
    }
    await page.setViewportSize({ width: 390, height: 900 });
    await assertNoDocumentHorizontalOverflow(page, "remote continuity desktop narrow");
    await assertTextWrapsNaturallyWithoutHorizontalOverflow(advice, "remote continuity warning");
    await page.evaluate(() => {
      document.documentElement.style.fontSize = "200%";
    });
    await assertNoDocumentHorizontalOverflow(page, "remote continuity desktop 200% zoom");
    await page.evaluate(() => {
      document.documentElement.style.fontSize = "";
    });
    if (initialViewport) await page.setViewportSize(initialViewport);
    return;
  }
  for (const width of [320, 390]) {
    await page.setViewportSize({ width, height: 900 });
    await assertNoDocumentHorizontalOverflow(page, `remote continuity phone ${width}px`);
    if (width === 320) {
      await assertTextWrapsNaturallyWithoutHorizontalOverflow(
        advice,
        "remote continuity phone warning",
      );
    }
  }
  if (capture) {
    await page.setViewportSize({ width: 320, height: 900 });
    await page.evaluate(() => {
      document.documentElement.style.fontSize = "200%";
    });
    await capture.prCapture.screenshot(`${capture.name}-phone-200`, {
      caption: "Long Portuguese recovery copy wraps at 200% text size on a narrow phone.",
    });
    await assertNoDocumentHorizontalOverflow(page, "remote continuity localized phone 200% zoom");
    await assertScrollableLocalizedPhoneConfirmation(page, advice);
    await capture.prCapture.screenshot(`${capture.name}-phone-200-bottom`, {
      caption:
        "The final Portuguese recovery copy is reachable while both confirmation actions stay visible.",
    });
    await page.evaluate(() => {
      document.documentElement.style.fontSize = "";
    });
  }
  if (initialViewport) await page.setViewportSize(initialViewport);
}

async function assertScrollableLocalizedPhoneConfirmation(page: Page, advice: Locator) {
  const body = page.getByTestId("mobile-confirmation-body");
  const initial = await body.evaluate((element) => {
    const style = window.getComputedStyle(element);
    return {
      clientHeight: element.clientHeight,
      clientWidth: element.clientWidth,
      overflowY: style.overflowY,
      scrollHeight: element.scrollHeight,
      scrollWidth: element.scrollWidth,
    };
  });
  expect(initial.overflowY).toMatch(/auto|scroll/);
  expect(initial.scrollHeight).toBeGreaterThan(initial.clientHeight);
  expect(initial.scrollWidth).toBeLessThanOrEqual(initial.clientWidth + 1);

  const text = await advice.evaluate((element) => {
    const style = window.getComputedStyle(element);
    return {
      height: element.getBoundingClientRect().height,
      lineHeight: Number.parseFloat(style.lineHeight),
      clientWidth: element.clientWidth,
      scrollWidth: element.scrollWidth,
    };
  });
  expect(text.height).toBeGreaterThan(text.lineHeight * 1.5);
  expect(text.scrollWidth).toBeLessThanOrEqual(text.clientWidth + 1);

  const bottom = await body.evaluate((element) => {
    element.scrollTop = element.scrollHeight;
    return {
      clientHeight: element.clientHeight,
      scrollHeight: element.scrollHeight,
      scrollTop: element.scrollTop,
    };
  });
  expect(bottom.scrollTop).toBeGreaterThan(0);
  expect(bottom.scrollTop + bottom.clientHeight).toBeGreaterThanOrEqual(bottom.scrollHeight - 1);

  const bodyBox = await body.boundingBox();
  const textBox = await advice.boundingBox();
  expect(bodyBox).not.toBeNull();
  expect(textBox).not.toBeNull();
  const textBottom = textBox!.y + textBox!.height;
  const bodyBottom = bodyBox!.y + bodyBox!.height;
  expect(textBottom).toBeLessThanOrEqual(bodyBottom + 1);
  expect(textBottom).toBeGreaterThan(bodyBox!.y);

  const viewport = page.viewportSize();
  if (!viewport)
    throw new Error("Phone viewport is unavailable during localized confirmation review");
  const confirmation = page.getByTestId("remote-continuity-start-fresh-confirmation");
  const controls = [
    page.getByTestId("remote-continuity-confirm-start-fresh"),
    confirmation.locator("footer button").nth(1),
  ];
  for (const control of controls) {
    await expect(control).toBeVisible();
    await expect(control).toBeInViewport({ ratio: 1 });
    const box = await control.boundingBox();
    expect(box).not.toBeNull();
    expect(box!.height).toBeGreaterThanOrEqual(44);
    expect(box!.y + box!.height).toBeLessThanOrEqual(viewport.height + 1);
    expect(box!.x + box!.width).toBeLessThanOrEqual(viewport.width + 1);
  }
}

async function verifyTaskBState(options: {
  page: Page;
  taskBId: string;
  notify: ((payload: RecoverySummary) => void) | undefined;
  initialA: RecoverySummary;
  revisionA: number;
  summaryRow: Locator;
  sessionAId: string;
}) {
  const { page, taskBId, notify, initialA, revisionA, summaryRow, sessionAId } = options;
  await page.goto(`/t/${taskBId}`);
  await expect(page.getByTestId("chat-input-area")).toBeVisible();
  await expect(summaryRow).toHaveAttribute("data-state", "stopped");
  await expect(summaryRow).toHaveAttribute("data-history", "unverified");
  await expect(summaryRow).toContainText(
    "Saved messages haven't been checked. Check recent changes before continuing.",
  );
  await expect(summaryRow).not.toContainText("18:20");
  await expect(page.getByTestId("remote-continuity-resume")).toBeVisible();
  await setSessionPressure(page, sessionPressureSnapshot(sessionAId, { sustained: true }));
  await expect(page.getByTestId("session-memory-pressure-notice")).toHaveCount(0);

  notify?.({
    ...initialA,
    generation: initialA.generation,
    revision: revisionA + 1000,
    connection: "connected",
  });
  await expect(summaryRow).toHaveAttribute("data-state", "stopped");

  await page.reload();
  await expect(page.getByTestId("chat-input-area")).toBeVisible();
  await expect(summaryRow).toHaveAttribute("data-state", "stopped");
  await expect(summaryRow).toContainText(
    "Saved messages haven't been checked. Check recent changes before continuing.",
  );
}

export async function remoteContinuityTaskScenario(options: ScenarioOptions) {
  const { page, apiClient, backend, seedData, testInfo, prCapture } = options;
  const mobile = testInfo.project.name === "mobile-chrome";
  const suffix = `${Date.now()}-${mobile ? "mobile" : "desktop"}`;
  const executor = await apiClient.createExecutor(`Continuity task ${suffix}`, "sprites");
  const taskIds: string[] = [];
  let profileId = "";
  try {
    const profile = await apiClient.createExecutorProfile(executor.id, {
      name: `Continuity task profile ${suffix}`,
      config: { offline_budget_minutes: "15" },
      env_vars: [{ key: "SPRITES_API_TOKEN", value: "e2e-token" }],
      prepare_script: "",
      cleanup_script: "",
    });
    profileId = profile.id;
    const makeTask = async (
      title: string,
      label: string,
      live: boolean,
      journaled: boolean,
      confirmedAt: string,
    ) => {
      const task = await apiClient.createTask(seedData.workspaceId, title, {
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        agent_profile_id: seedData.agentProfileId,
        repository_ids: [seedData.repositoryId],
      });
      taskIds.push(task.id);
      const { session_id: sessionId } = await apiClient.seedTaskSession(task.id, {
        state: "WAITING_FOR_INPUT",
        agentProfileId: seedData.agentProfileId,
      });
      await apiClient.setPrimarySession(sessionId);
      seedRemoteContinuityTaskState({
        backend,
        taskId: task.id,
        sessionId,
        executorId: executor.id,
        profileId: profile.id,
        label,
        live,
        journaled,
        confirmedAt,
      });
      return { task, sessionId };
    };
    const taskA = await makeTask(
      `Remote continuity A ${testInfo.project.name}`,
      "a",
      true,
      true,
      "2026-12-15T18:20:00.000Z",
    );
    const taskB = await makeTask(
      `Remote continuity B ${testInfo.project.name}`,
      "b",
      false,
      false,
      "2026-12-15T11:45:00.000Z",
    );
    const sessionA = (await apiClient.getTaskSession(taskA.sessionId)).session;
    const sessionB = (await apiClient.getTaskSession(taskB.sessionId)).session;
    const initialA = sessionA.recovery_summary;
    const initialB = sessionB.recovery_summary;
    expect(initialA?.connection).toBe("connected");
    expect(initialA?.history_integrity).toBe("verified");
    expect(initialA?.output_recovery).toBe("journaled");
    expect(initialB?.connection).toBe("stopped");
    expect(initialB?.output_recovery).toBe("limited");
    expect(initialB?.history_integrity).toBe("unverified");
    if (!initialA || !initialB) throw new Error("remote continuity seed produced no summary");
    let revisionA = initialA.revision;

    let notify: ((payload: RecoverySummary) => void) | undefined;
    let resumeRequestCountValue = 0;
    let resolveResumeRequestSeen: (() => void) | undefined;
    let releaseResumeRequest: (() => void) | undefined;
    let resumeRequestSeen = new Promise<void>((resolve) => {
      resolveResumeRequestSeen = resolve;
    });
    await page.routeWebSocket(/\/ws$/, (socket) => {
      const server = socket.connectToServer();
      notify = (payload) =>
        socket.send(
          JSON.stringify({
            id: `recovery-${payload.generation}-${payload.revision}`,
            type: "notification",
            action: "task_session.recovery_summary_changed",
            payload,
          }),
        );
      socket.onMessage((data) => {
        const raw = typeof data === "string" ? data : data.toString();
        let frame: { id?: string; type?: string; action?: string; payload?: { action?: string } };
        try {
          frame = JSON.parse(raw) as typeof frame;
        } catch {
          server.send(data);
          return;
        }
        if (
          frame.type === "request" &&
          frame.action === "session.recover" &&
          frame.payload?.action === "resume" &&
          typeof frame.id === "string"
        ) {
          resumeRequestCountValue += 1;
          resolveResumeRequestSeen?.();
          resolveResumeRequestSeen = undefined;
          releaseResumeRequest = () => {
            socket.send(
              JSON.stringify({
                id: frame.id,
                type: "response",
                payload: {
                  success: false,
                  error: "The recovery request is held by this E2E fixture.",
                },
              }),
            );
          };
          return;
        }
        server.send(data);
      });
      server.onMessage((data) => socket.send(data));
    });

    await page.goto(`/t/${taskA.task.id}`);
    await expect(page.getByTestId("chat-input-area")).toBeVisible();
    await expect.poll(() => Boolean(notify)).toBe(true);
    const summaryRow = page.getByTestId("remote-continuity-summary");
    await expect(summaryRow).toHaveAttribute("data-compact", "true");
    await expect(summaryRow).toContainText("Connected");
    const editor = page.getByTestId("chat-input-editor");
    await editor.fill("Keep this remote continuity draft");
    await expect(editor).toHaveText("Keep this remote continuity draft");

    const pushSummaryA = async (overrides: Partial<RecoverySummary>) => {
      revisionA += 1;
      notify?.({
        ...initialA,
        generation: initialA.generation,
        revision: revisionA,
        ...overrides,
      });
    };

    await verifyTaskRecoveryStates({
      page,
      summaryRow,
      editor,
      mobile,
      prCapture,
      testInfo,
      initialA,
      pushSummaryA,
      triggerUpdate: (payload) => notify?.(payload),
      waitForResumeRequest: () => resumeRequestSeen,
      resumeRequestCount: () => resumeRequestCountValue,
      releaseResumeWithError: () => {
        if (!releaseResumeRequest) throw new Error("Resume request did not reach the E2E fixture");
        releaseResumeRequest();
        releaseResumeRequest = undefined;
        resumeRequestSeen = Promise.resolve();
      },
    });

    // After verification, collapse to the compact connected summary.
    await pushSummaryA({});
    await expect(summaryRow).toHaveAttribute("data-compact", "true");
    await expect(summaryRow).toContainText("Connected");
    await expect(summaryRow).toContainText("Last saved");
    await expect(summaryRow).not.toContainText(
      /offline|budget|minutes?|journal|cancellation|output recovery/i,
    );
    await expect(page.getByTestId("submit-message-button")).toBeEnabled();
    await prCapture.screenshot(`remote-continuity-active-${testInfo.project.name}`, {
      caption: "The connected workspace shows its last saved time.",
    });

    await verifyTaskBState({
      page,
      taskBId: taskB.task.id,
      notify,
      initialA,
      revisionA,
      summaryRow,
      sessionAId: taskA.sessionId,
    });

    await page
      .context()
      .addCookies([{ name: "kandev_locale", value: "pt-pt", url: backend.baseUrl }]);
    await page.goto(`/t/${taskA.task.id}`);
    await expect(page.getByTestId("chat-input-area")).toBeVisible();
    await expect(page.locator("html")).toHaveAttribute("lang", "pt-pt");
    await expect.poll(() => Boolean(notify)).toBe(true);
    await pushSummaryA({
      connection: "stopped",
      history_integrity: "incomplete",
      safe_action: "start_fresh",
      workspace_lost: true,
      send_blocked: true,
    });
    const localizedWarning = page.getByTestId("remote-continuity-warning");
    await expect(localizedWarning).toContainText(
      "A área de trabalho anterior já não está disponível. Começar de novo não recupera ficheiros que não tenham sido enviados para o repositório.",
    );
    const startFresh = page.getByTestId("remote-continuity-start-fresh");
    if (mobile) await startFresh.tap();
    else await startFresh.click();
    const localizedConfirmation = page.getByTestId("remote-continuity-start-fresh-confirmation");
    await expect(localizedConfirmation).toBeVisible();
    await expect(localizedConfirmation).toContainText(
      "A área de trabalho anterior foi confirmada como perdida. Os ficheiros que não foram enviados para o repositório não podem ser recuperados.",
    );
    await verifyTaskResponsiveLayout(page, localizedConfirmation.locator("p"), testInfo, {
      prCapture,
      name: "remote-continuity-localized-confirmation",
    });
  } finally {
    for (const taskId of taskIds) await apiClient.deleteTask(taskId).catch(() => undefined);
    if (profileId) await apiClient.deleteExecutorProfile(profileId).catch(() => undefined);
    await apiClient.deleteExecutor(executor.id).catch(() => undefined);
  }
}
