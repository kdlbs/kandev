import path from "node:path";
import { expect, type Locator, type Page, type TestInfo } from "@playwright/test";
import type { RecoverySummary } from "../../lib/types/http";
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
  await verifyTaskDetailsPanel(page, mobile);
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
}

async function verifyTaskDetailsPanel(page: Page, mobile: boolean) {
  const details = page.getByTestId("remote-continuity-details");
  if (mobile) expect((await details.boundingBox())!.height).toBeGreaterThanOrEqual(44);
  if (mobile) await details.tap();
  else await details.click();
  await expect(details).toHaveAttribute("aria-expanded", "true");
  const detailsPanel = page.getByTestId("remote-continuity-details-panel");
  await expect(detailsPanel).toContainText("Details");
  await expect(detailsPanel).toContainText("Last saved time is unknown");
  await expect(detailsPanel).not.toContainText(
    /offline|budget|minutes?|cancellation|journal|output recovery/i,
  );
  await assertLocatorWithinViewportX(detailsPanel, "remote continuity details");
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

async function verifyTaskResponsiveLayout(page: Page, advice: Locator, testInfo: TestInfo) {
  const initialViewport = page.viewportSize();
  await assertNoDocumentHorizontalOverflow(page, "remote continuity active task");
  if (testInfo.project.name === "chromium") {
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
  if (initialViewport) await page.setViewportSize(initialViewport);
}

async function verifyTaskBState(options: {
  page: Page;
  taskBId: string;
  notify: ((payload: RecoverySummary) => void) | undefined;
  initialA: RecoverySummary;
  revisionA: number;
  summaryRow: Locator;
}) {
  const { page, taskBId, notify, initialA, revisionA, summaryRow } = options;
  await page.goto(`/t/${taskBId}`);
  await expect(page.getByTestId("chat-input-area")).toBeVisible();
  await expect(summaryRow).toHaveAttribute("data-state", "stopped");
  await expect(summaryRow).toHaveAttribute("data-history", "unverified");
  await expect(summaryRow).toContainText(
    "Saved messages haven't been checked. Check recent changes before continuing.",
  );
  await expect(summaryRow).not.toContainText("18:20");
  await expect(page.getByTestId("remote-continuity-resume")).toBeVisible();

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
  const profile = await apiClient.createExecutorProfile(executor.id, {
    name: `Continuity task profile ${suffix}`,
    config: { offline_budget_minutes: "15" },
    env_vars: [{ key: "SPRITES_API_TOKEN", value: "e2e-token" }],
    prepare_script: "",
    cleanup_script: "",
  });
  let taskAId = "";
  let taskBId = "";
  try {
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
    taskAId = taskA.task.id;
    taskBId = taskB.task.id;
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
      socket.onMessage((data) => server.send(data));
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
    });
  } finally {
    if (taskAId) await apiClient.deleteTask(taskAId).catch(() => undefined);
    if (taskBId) await apiClient.deleteTask(taskBId).catch(() => undefined);
    await apiClient.deleteExecutorProfile(profile.id).catch(() => undefined);
    await apiClient.deleteExecutor(executor.id).catch(() => undefined);
  }
}
