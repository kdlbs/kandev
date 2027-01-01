import path from "node:path";
import { expect, type Locator, type Page, type TestInfo } from "@playwright/test";
import type { RecoverySummary } from "../../lib/types/http";
import type { SystemMetricsGlobalSettings, SystemMetricsSnapshot } from "../../lib/types/system";
import { waitForFiniteAnimations } from "./animations";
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
    const executionId = `execution-${sessionId}`;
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

function seedPreparedRemoteEnvironment(options: {
  backend: BackendContext;
  taskId: string;
  sessionId: string;
  executorId: string;
  profileId: string;
}) {
  const { backend, taskId, sessionId, executorId, profileId } = options;
  const database = new DatabaseSync(path.join(backend.tmpDir, "kandev.db"));
  try {
    database.exec("PRAGMA busy_timeout = 10000");
    database.exec("BEGIN IMMEDIATE");
    const environmentId = `environment-${sessionId}`;
    database
      .prepare(
        `INSERT INTO task_environments (
           id, task_id, executor_type, executor_id, executor_profile_id,
           control_port, status, workspace_path, container_id, sandbox_id,
           task_dir_name, created_at, updated_at
         ) VALUES (?, ?, 'sprites', ?, ?, 8765, 'ready', '', '', '', '', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
         ON CONFLICT(task_id) WHERE retired_at IS NULL DO UPDATE SET
           executor_type = excluded.executor_type,
           executor_id = excluded.executor_id,
           executor_profile_id = excluded.executor_profile_id,
           control_port = excluded.control_port,
           status = excluded.status,
           workspace_path = excluded.workspace_path,
           container_id = excluded.container_id,
           sandbox_id = excluded.sandbox_id,
           task_dir_name = excluded.task_dir_name,
           updated_at = CURRENT_TIMESTAMP
         RETURNING id`,
      )
      .get(environmentId, taskId, executorId, profileId);
    database
      .prepare("UPDATE task_sessions SET task_environment_id = ? WHERE id = ?")
      .run(environmentId, sessionId);
    database.exec("COMMIT");
  } catch (error) {
    try {
      database.exec("ROLLBACK");
    } catch {
      // Preserve the fixture error if SQLite already ended the transaction.
    }
    throw error;
  } finally {
    database.close();
  }
}

function markRemoteSessionStarting(options: {
  backend: BackendContext;
  sessionId: string;
  attemptId: string;
  executorId: string;
  profileId: string;
}) {
  const { backend, sessionId, attemptId, executorId, profileId } = options;
  const database = new DatabaseSync(path.join(backend.tmpDir, "kandev.db"));
  try {
    database.exec("PRAGMA busy_timeout = 10000");
    // A workflow can start a new agent on a prepared environment without a running record yet.
    database
      .prepare(
        `UPDATE task_sessions
         SET executor_id = ?, executor_profile_id = ?, state = 'STARTING', error_message = '',
             metadata = json_set(COALESCE(NULLIF(metadata, ''), '{}'), '$.agent_start_attempt_id', ?)
         WHERE id = ?`,
      )
      .run(executorId, profileId, attemptId, sessionId);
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
    const trigger = dialog.getByRole("button", { name: "View recovery estimates", exact: true });
    const estimate = mobile
      ? page
          .getByRole("dialog", { name: "Recovery estimates" })
          .getByTestId("executor-recovery-estimate")
      : page.locator('[data-slot="tooltip-content"] > [data-testid="executor-recovery-estimate"]');
    const openEstimate = async () => {
      if (mobile) await trigger.tap();
      else await trigger.click();
      await expect(estimate).toBeVisible();
    };
    const closeEstimate = async () => {
      await page.keyboard.press("Escape");
      await expect(estimate).toHaveCount(0);
    };
    await openEstimate();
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
      estimate.getByText("Files stay until the workspace is removed", { exact: true }),
    ).toHaveCount(1);
    await expect(
      estimate.getByText("Missed messages can be restored", { exact: true }),
    ).toHaveCount(1);
    await expect(
      page.getByText(/offline|budget|minutes?|journal|cancellation|output recovery/i),
    ).toHaveCount(0);

    await closeEstimate();
    await selector.click();
    const limitedOption = page.locator(`[role="option"][data-value="${limited.id}"]`);
    await expect(limitedOption).not.toContainText(
      /offline|budget|minutes?|journal|cancellation|output recovery/i,
    );
    await limitedOption.click();
    await openEstimate();
    await expect(estimate).toContainText("Some messages may be lost if the connection drops");
    await expect(estimate).not.toContainText(
      /offline|budget|minutes?|journal|cancellation|output recovery/i,
    );

    await closeEstimate();
    await selector.click();
    const unknownOption = page.locator(`[role="option"][data-value="${unknown.id}"]`);
    await expect(unknownOption).not.toContainText(
      /offline|budget|minutes?|journal|cancellation|output recovery/i,
    );
    await unknownOption.click();
    await openEstimate();
    await expect(estimate).toContainText("File status is unknown");
    await expect(estimate).toContainText("Message status is unknown");
    await expect(estimate).not.toContainText(
      /offline|budget|minutes?|journal|cancellation|output recovery/i,
    );

    await closeEstimate();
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
  notifyMetrics: (payload: SystemMetricsSnapshot) => Promise<void>;
  waitForMetricsSubscription: () => Promise<void>;
  waitForResumeRequest: (count?: number) => Promise<void>;
  waitForFreshStartRequest: () => Promise<void>;
  recoveryActions: () => string[];
  releaseResumeWithError: () => void;
  releaseFreshStartWithError: () => void;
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
    notifyMetrics,
    waitForMetricsSubscription,
    waitForResumeRequest,
    waitForFreshStartRequest,
    recoveryActions,
    releaseResumeWithError,
    releaseFreshStartWithError,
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
  await expect(page.getByTestId("app-status-metrics")).toHaveCount(0);
  await expect(page.getByTestId("app-status-drawer")).not.toBeVisible();
  await waitForMetricsSubscription();
  await notifyMetrics(activePressure);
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
  await verifyTaskResponsiveLayout(
    page,
    pressureNotice.locator("span").first(),
    testInfo,
    mobile ? undefined : { prCapture, name: "remote-continuity-pressure" },
  );

  await notifyMetrics(sessionPressureSnapshot(initialA.session_id, { sustained: false }));
  await expect(pressureNotice).toHaveCount(0);

  const stalePressureAt = new Date(Date.now() - 11 * 60_000).toISOString();
  const stalePressure = sessionPressureSnapshot(initialA.session_id, {
    sustained: true,
    observedAt: stalePressureAt,
  });
  await notifyMetrics(stalePressure);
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
  await notifyMetrics(sessionPressureSnapshot(initialA.session_id, { sustained: false }));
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
  const resumeButton = page.getByTestId("remote-continuity-resume");
  if (mobile) {
    await expect
      .poll(async () => {
        await waitForFiniteAnimations(resumeButton);
        return (await resumeButton.boundingBox())?.height ?? 0;
      })
      .toBeGreaterThanOrEqual(44);
  }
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
  await expect.poll(recoveryActions).toEqual(["resume"]);
  await prCapture.screenshot(`remote-continuity-busy-${testInfo.project.name}`, {
    caption: "Resume disables duplicate submissions while its request is pending.",
  });
  await pushSummaryA({
    connection: "connected",
    history_integrity: "verified",
    safe_action: "none",
    workspace_lost: false,
    send_blocked: false,
  });
  await expect(summaryRow).toHaveCount(0);
  releaseResumeWithError();
  // A later summary on the same socket fences the preceding rejection.
  await pushSummaryA({ last_confirmed_sync_at: new Date().toISOString() });
  await expect(summaryRow).toHaveCount(0);
  await expect(page.getByTestId("remote-continuity-recovery-error")).toHaveCount(0);
  await expect(page.getByTestId("submit-message-button")).toBeEnabled();
  await expect(editor).toHaveText("Keep this remote continuity draft");
  await prCapture.screenshot(`remote-continuity-recovered-${testInfo.project.name}`, {
    caption:
      "A healthy connection retires the late Resume failure and keeps the draft ready to send.",
  });
  await pushSummaryA({
    connection: "stopped",
    history_integrity: "incomplete",
    safe_action: "resume",
    send_blocked: true,
  });
  const currentResumeButton = page.getByTestId("remote-continuity-resume");
  if (mobile) await currentResumeButton.tap();
  else await currentResumeButton.click();
  await waitForResumeRequest(2);
  await expect.poll(recoveryActions).toEqual(["resume", "resume"]);
  releaseResumeWithError();
  await expect(page.getByTestId("remote-continuity-recovery-error")).toContainText(
    "The session could not be recovered.",
  );
  await expect(editor).toHaveText("Keep this remote continuity draft");
  await waitForFiniteAnimations(page.getByTestId("remote-continuity-recovery-error"));
  await prCapture.screenshot(`remote-continuity-recovery-error-${testInfo.project.name}`, {
    caption: "The current Resume rejection stays visible while preserving the draft.",
  });
  await verifyTaskOverflowAtWidths(
    page,
    page.getByTestId("remote-continuity-recovery-error"),
    mobile ? [320, 390] : [768],
    "remote continuity recovery error",
  );
  await pushSummaryA({
    connection: "connected",
    history_integrity: "verified",
    safe_action: "none",
    workspace_lost: false,
    send_blocked: false,
  });
  await expect(summaryRow).toHaveCount(0);
  await expect(page.getByTestId("remote-continuity-recovery-error")).toHaveCount(0);
  await expect(page.getByTestId("submit-message-button")).toBeEnabled();
  await expect(editor).toHaveText("Keep this remote continuity draft");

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

  if (mobile) await startFresh.tap();
  else await startFresh.click();
  await expect(confirmation).toBeVisible();
  const confirmFresh = confirmation.getByTestId("remote-continuity-confirm-start-fresh");
  if (mobile) await confirmFresh.tap();
  else await confirmFresh.click();
  await waitForFreshStartRequest();
  await expect.poll(recoveryActions).toEqual(["resume", "resume", "fresh_start"]);
  releaseFreshStartWithError();
  await expect(page.getByTestId("remote-continuity-recovery-error")).toContainText(
    "The session could not be recovered.",
  );
  await expect(editor).toHaveText("Keep this remote continuity draft");
  await assertNoDocumentHorizontalOverflow(page, "remote continuity recovery error");
  await prCapture.screenshot(`remote-continuity-fresh-start-error-${testInfo.project.name}`, {
    caption:
      "A failed recovery shows a clear error while preserving the draft and safe next action.",
  });

  if (mobile) await startFresh.tap();
  else await startFresh.click();
  await expect(confirmation).toBeVisible();
  await pushSummaryA({ safe_action: "none", workspace_lost: false });
  await expect(confirmation).toBeHidden();
  await expect(page.getByTestId("remote-continuity-start-fresh")).toHaveCount(0);
  await expect.poll(recoveryActions).toEqual(["resume", "resume", "fresh_start"]);
  await expect(editor).toHaveText("Keep this remote continuity draft");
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
    await waitForFiniteAnimations(detailsPanel);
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
      await waitForFiniteAnimations(page.locator("body"));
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
    await waitForFiniteAnimations(page.locator("body"));
    await assertNoDocumentHorizontalOverflow(page, "remote continuity desktop narrow");
    await assertTextWrapsNaturallyWithoutHorizontalOverflow(advice, "remote continuity warning");
    await page.evaluate(() => {
      document.documentElement.style.fontSize = "200%";
    });
    await waitForFiniteAnimations(page.locator("body"));
    await assertNoDocumentHorizontalOverflow(page, "remote continuity desktop 200% zoom");
    await page.evaluate(() => {
      document.documentElement.style.fontSize = "";
    });
    if (initialViewport) await page.setViewportSize(initialViewport);
    return;
  }
  for (const width of [320, 390]) {
    await page.setViewportSize({ width, height: 900 });
    await waitForFiniteAnimations(page.locator("body"));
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
    await waitForFiniteAnimations(page.locator("body"));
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

async function verifyTaskOverflowAtWidths(
  page: Page,
  target: Locator,
  widths: number[],
  label: string,
) {
  const initialViewport = page.viewportSize();
  if (!initialViewport) throw new Error("remote continuity layout requires a fixed viewport");
  try {
    for (const width of widths) {
      await page.setViewportSize({ width, height: initialViewport.height });
      await waitForFiniteAnimations(page.locator("body"));
      await assertNoDocumentHorizontalOverflow(page, `${label} at ${width}px`);
      await expect(target).toBeVisible();
      await assertLocatorWithinViewportX(target, `${label} at ${width}px`);
    }
  } finally {
    await page.setViewportSize(initialViewport);
  }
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
  notifyMetrics: (payload: SystemMetricsSnapshot) => Promise<void>;
  waitForMetricsSubscription: () => Promise<void>;
  initialA: RecoverySummary;
  revisionA: number;
  summaryRow: Locator;
  sessionAId: string;
}) {
  const {
    page,
    taskBId,
    notify,
    notifyMetrics,
    waitForMetricsSubscription,
    initialA,
    revisionA,
    summaryRow,
    sessionAId,
  } = options;
  await page.goto(`/t/${taskBId}`);
  await expect(page.getByTestId("chat-input-area")).toBeVisible({ timeout: 15_000 });
  await expect(summaryRow).toHaveAttribute("data-state", "stopped");
  await expect(summaryRow).toHaveAttribute("data-history", "unverified");
  await expect(summaryRow).toContainText(
    "Saved messages haven't been checked. Check recent changes before continuing.",
  );
  await expect(summaryRow).not.toContainText("18:20");
  await expect(page.getByTestId("remote-continuity-resume")).toBeVisible();
  await waitForMetricsSubscription();
  await notifyMetrics(sessionPressureSnapshot(sessionAId, { sustained: true }));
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
  await waitForMetricsSubscription();
  await expect(summaryRow).toHaveAttribute("data-state", "stopped");
  await expect(summaryRow).toContainText(
    "Saved messages haven't been checked. Check recent changes before continuing.",
  );
}

type RemoteContinuityTaskRuntime = {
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

async function verifyRemoteContinuityTaskStates(runtime: RemoteContinuityTaskRuntime) {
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
  await verifyRemoteContinuityTaskDetailsPanel(page, mobile);
  await prCapture.screenshot(`remote-continuity-warning-${testInfo.project.name}`, {
    caption: "One clear warning explains why sending is paused, with recovery details available.",
  });
  await verifyRemoteContinuityTaskResponsiveLayout(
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

async function verifyRemoteContinuityTaskDetailsPanel(page: Page, mobile: boolean) {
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

async function verifyRemoteContinuityTaskResponsiveLayout(
  page: Page,
  advice: Locator,
  testInfo: TestInfo,
) {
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

async function verifyRemoteContinuityTaskBState(options: {
  page: Page;
  taskBId: string;
  notify: ((payload: RecoverySummary) => void) | undefined;
  initialA: RecoverySummary;
  revisionA: number;
  summaryRow: Locator;
}) {
  const { page, taskBId, notify, initialA, revisionA, summaryRow } = options;
  await page.goto(`/t/${taskBId}`);
  await expect(page.getByTestId("chat-input-area")).toBeVisible({ timeout: 15_000 });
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

async function openTaskCloud(page: Page, mobile: boolean) {
  const trigger = page.getByTestId("executor-settings-button");
  await expect(trigger).toBeVisible();
  if (mobile) await trigger.tap();
  else await trigger.click();
  const surface = page.getByTestId(
    mobile ? "executor-settings-drawer" : "executor-settings-popover",
  );
  await expect(surface).toBeVisible();
  return { surface, facts: page.getByTestId("remote-continuity-facts") };
}

async function closeTaskCloud(page: Page, mobile: boolean) {
  const surface = page.getByTestId(
    mobile ? "executor-settings-drawer" : "executor-settings-popover",
  );
  if (await surface.isVisible()) {
    if (mobile) await surface.getByRole("button", { name: "Close" }).tap();
    else await page.getByTestId("executor-settings-button").click();
  }
  await expect(surface).toBeHidden();
}

async function activateForViewport(locator: Locator, mobile: boolean) {
  if (mobile) await locator.tap();
  else await locator.click();
}

async function verifyTaskCloudReset(options: {
  page: Page;
  surface: Locator;
  mobile: boolean;
  prCapture: PrAssetCapture;
  testInfo: TestInfo;
}) {
  const { page, surface, mobile, prCapture, testInfo } = options;
  const resetButton = surface.getByTestId("executor-settings-reset");
  await expect(resetButton).toBeEnabled();
  await activateForViewport(resetButton, mobile);
  const resetDialog = page.getByRole("alertdialog", { name: "Reset environment?" });
  await expect(resetDialog).toBeVisible();
  await expect(resetDialog.getByTestId("reset-env-confirm")).toBeDisabled();
  await prCapture.screenshot(`remote-continuity-reset-${testInfo.project.name}`, {
    caption: "Reset asks for confirmation and acknowledgment before changing the task environment.",
  });
  await activateForViewport(resetDialog.getByRole("button", { name: "Cancel" }), mobile);
  await expect(resetDialog).toBeHidden();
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
      seedPreparedRemoteEnvironment({
        backend,
        taskId: task.id,
        sessionId,
        executorId: executor.id,
        profileId: profile.id,
      });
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
    await expect(page.getByTestId("chat-input-area")).toBeVisible({ timeout: 15_000 });
    await expect.poll(() => Boolean(notify)).toBe(true);
    const summaryRow = page.getByTestId("remote-continuity-summary");
    await expect(summaryRow).toHaveCount(0);
    const { surface: cloudSurface, facts: cloudFacts } = await openTaskCloud(page, mobile);
    await expect(cloudSurface.getByText("Unknown", { exact: true })).toBeVisible();
    await expect(cloudFacts).toBeVisible();
    await expect(cloudFacts).toContainText("Connected");
    await expect(cloudFacts).toContainText("Last saved");
    await expect(cloudFacts).toContainText("Files stay until the workspace is removed");
    await prCapture.screenshot(`remote-continuity-cloud-${testInfo.project.name}`, {
      caption:
        "The task cloud shows an unknown provider status alongside the active session’s saved recovery facts.",
    });
    await verifyTaskCloudReset({ page, surface: cloudSurface, mobile, prCapture, testInfo });
    await closeTaskCloud(page, mobile);
    await expect(cloudFacts).toHaveCount(0);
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

    await verifyRemoteContinuityTaskStates({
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

    // Recovery remains in chat when it needs attention, then moves back to the cloud when healthy.
    await pushSummaryA({});
    await expect(summaryRow).toHaveCount(0);
    await expect(page.getByTestId("submit-message-button")).toBeEnabled();
    await openTaskCloud(page, mobile);
    await expect(cloudFacts).toBeVisible();
    await expect(cloudFacts).toContainText("Connected");
    await expect(cloudFacts).toContainText("Last saved");
    await prCapture.screenshot(`remote-continuity-active-${testInfo.project.name}`, {
      caption: "The connected task cloud shows the active session's last saved time.",
    });

    await verifyRemoteContinuityTaskBState({
      page,
      taskBId: taskB.task.id,
      notify,
      initialA,
      revisionA,
      summaryRow,
    });
  } finally {
    for (const taskId of taskIds) await apiClient.deleteTask(taskId).catch(() => undefined);
    if (profileId) await apiClient.deleteExecutorProfile(profileId).catch(() => undefined);
    await apiClient.deleteExecutor(executor.id).catch(() => undefined);
  }
}

export async function remoteContinuityFallbackScenario(options: ScenarioOptions) {
  const { page, apiClient, backend, seedData, testInfo, prCapture } = options;
  const mobile = testInfo.project.name === "mobile-chrome";
  const suffix = `${Date.now()}-${mobile ? "mobile" : "desktop"}`;
  const executor = await apiClient.createExecutor(`Continuity fallback ${suffix}`, "sprites");
  let profileId = "";
  let taskId = "";
  try {
    const profile = await apiClient.createExecutorProfile(executor.id, {
      name: `Continuity fallback profile ${suffix}`,
      config: { offline_budget_minutes: "15" },
      env_vars: [{ key: "SPRITES_API_TOKEN", value: "e2e-token" }],
      prepare_script: "",
      cleanup_script: "",
    });
    profileId = profile.id;
    const task = await apiClient.createTask(seedData.workspaceId, `Continuity fallback ${suffix}`, {
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      agent_profile_id: seedData.agentProfileId,
    });
    taskId = task.id;
    const { session_id: sessionId } = await apiClient.seedTaskSession(task.id, {
      state: "WAITING_FOR_INPUT",
      agentProfileId: seedData.agentProfileId,
    });
    await apiClient.setPrimarySession(sessionId);
    await apiClient.seedSessionMessage(sessionId, {
      type: "message",
      content: "Remote session status without a task cloud",
      authorType: "agent",
      createdAt: "2026-12-15T18:20:00.000Z",
    });
    seedRemoteContinuityTaskState({
      backend,
      taskId: task.id,
      sessionId,
      executorId: executor.id,
      profileId: profile.id,
      label: "fallback",
      live: true,
      journaled: true,
      confirmedAt: "2026-12-15T18:20:00.000Z",
    });

    const statusRequestIDs = new Set<string>();
    let taskCloudSuppressed = false;
    await page.routeWebSocket(/\/ws$/, (socket) => {
      const server = socket.connectToServer();
      socket.onMessage((message) => {
        if (typeof message === "string") {
          for (const part of message.split("\n")) {
            try {
              const frame = JSON.parse(part) as {
                type?: unknown;
                action?: unknown;
                id?: unknown;
                payload?: unknown;
              };
              const payload = frame.payload as Record<string, unknown> | undefined;
              if (
                frame.type === "request" &&
                frame.action === "task.session.status" &&
                typeof frame.id === "string" &&
                payload?.task_id === task.id &&
                payload.session_id === sessionId
              ) {
                statusRequestIDs.add(frame.id);
              }
            } catch {
              continue;
            }
          }
        }
        server.send(message);
      });
      server.onMessage((message) => {
        if (typeof message === "string") {
          for (const part of message.split("\n")) {
            try {
              const frame = JSON.parse(part) as {
                type?: unknown;
                id?: unknown;
                payload?: unknown;
              };
              if (
                frame.type === "response" &&
                typeof frame.id === "string" &&
                statusRequestIDs.has(frame.id)
              ) {
                taskCloudSuppressed = true;
              }
            } catch {
              continue;
            }
          }
        }
        socket.send(rewriteSessionStatusWithoutTaskCloud(message, statusRequestIDs));
      });
    });
    await page.goto(`/t/${task.id}`);
    await expect(page.getByTestId("chat-input-area")).toBeVisible({ timeout: 15_000 });
    await expect
      .poll(() => taskCloudSuppressed, {
        message: "the task session status response should suppress the task cloud",
        timeout: 10_000,
      })
      .toBe(true);
    await expect(page.getByTestId("executor-settings-button")).toHaveCount(0);

    const summary = page.getByTestId("remote-continuity-summary");
    await expect(summary).toBeVisible();
    await expect(summary).toHaveAttribute("data-compact", "true");
    await expect(summary).toHaveAttribute("data-state", "connected");
    await expect(summary).toContainText("Connected");
    await prCapture.screenshot(`remote-continuity-fallback-${testInfo.project.name}`, {
      caption: "A compact Connected control exposes saved session status without the task cloud.",
    });
    await verifyTaskResponsiveLayout(page, summary, testInfo);

    const details = summary.getByTestId("remote-continuity-details");
    if (mobile) await details.tap();
    else await details.click();
    const panel = page.getByTestId("remote-continuity-details-panel");
    await expect(panel.getByTestId("remote-continuity-detail-connection")).toHaveText("Connected");
    await expect(panel.getByTestId("remote-continuity-detail-history")).toHaveText(
      "All saved messages are present",
    );
    await prCapture.screenshot(`remote-continuity-fallback-details-${testInfo.project.name}`, {
      caption: "The Connected fallback opens the same saved session facts on every viewport.",
    });
    if (mobile) await panel.getByRole("button", { name: "Close", exact: true }).tap();
    else await page.keyboard.press("Escape");
    await expect(panel).toBeHidden();
  } finally {
    if (taskId) await apiClient.deleteTask(taskId).catch(() => undefined);
    if (profileId) await apiClient.deleteExecutorProfile(profileId).catch(() => undefined);
    await apiClient.deleteExecutor(executor.id).catch(() => undefined);
  }
}

function rewriteSessionStatusWithoutTaskCloud(
  message: string | Buffer,
  requestIDs: Set<string>,
): string | Buffer {
  if (typeof message !== "string") return message;
  let changed = false;
  const rewritten = message
    .split("\n")
    .map((part) => {
      if (!part.trim()) return part;
      try {
        const frame = JSON.parse(part) as {
          type?: unknown;
          id?: unknown;
          payload?: unknown;
        };
        const payload = frame.payload as Record<string, unknown> | undefined;
        if (
          frame.type !== "response" ||
          typeof frame.id !== "string" ||
          !requestIDs.delete(frame.id) ||
          !payload
        ) {
          return part;
        }
        changed = true;
        return JSON.stringify({
          ...frame,
          payload: { ...payload, executor_type: "worktree", is_remote_executor: false },
        });
      } catch {
        return part;
      }
    })
    .join("\n");
  return changed ? rewritten : message;
}

export async function remoteContinuityStartupScenario(options: ScenarioOptions) {
  const { page, apiClient, backend, seedData, testInfo, prCapture } = options;
  const mobile = testInfo.project.name === "mobile-chrome";
  const suffix = `${Date.now()}-${mobile ? "mobile" : "desktop"}`;
  const executor = await apiClient.createExecutor(`Continuity startup ${suffix}`, "sprites");
  let profileId = "";
  let taskId = "";
  try {
    await page.addInitScript(() => {
      const key = "remote-continuity-startup-frames";
      const selectors = [
        '[data-testid="remote-continuity-warning"]',
        '[data-testid="remote-continuity-details"]',
        '[data-testid="remote-continuity-resume"]',
        '[data-testid="remote-continuity-start-fresh"]',
      ];
      const record = (element: Element) => {
        const candidate = element.matches(selectors.join(","))
          ? element
          : element.querySelector(selectors.join(","));
        if (!candidate) return;
        const entries = JSON.parse(sessionStorage.getItem(key) ?? "[]") as Array<{
          testId: string | null;
          text: string;
        }>;
        entries.push({
          testId: candidate.getAttribute("data-testid"),
          text: candidate.textContent?.trim() ?? "",
        });
        sessionStorage.setItem(key, JSON.stringify(entries));
      };
      const observer = new MutationObserver((records) => {
        for (const mutation of records) {
          for (const node of mutation.addedNodes) {
            if (node instanceof Element) record(node);
          }
        }
      });
      observer.observe(document, { childList: true, subtree: true });
    });
    const profile = await apiClient.createExecutorProfile(executor.id, {
      name: `Continuity startup profile ${suffix}`,
      config: { offline_budget_minutes: "15" },
      env_vars: [{ key: "SPRITES_API_TOKEN", value: "e2e-token" }],
      prepare_script: "",
      cleanup_script: "",
    });
    profileId = profile.id;
    const task = await apiClient.createTask(seedData.workspaceId, `Remote startup ${suffix}`, {
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      agent_profile_id: seedData.agentProfileId,
      repository_ids: [seedData.repositoryId],
    });
    taskId = task.id;
    const startingAttempt = `launch-${task.id}`;
    const { session_id: sessionId } = await apiClient.seedTaskSession(task.id, {
      state: "IDLE",
      agentProfileId: seedData.agentProfileId,
      metadata: { agent_start_attempt_id: startingAttempt },
    });
    seedPreparedRemoteEnvironment({
      backend,
      taskId: task.id,
      sessionId,
      executorId: executor.id,
      profileId: profile.id,
    });
    markRemoteSessionStarting({
      backend,
      sessionId,
      attemptId: startingAttempt,
      executorId: executor.id,
      profileId: profile.id,
    });
    await apiClient.setPrimarySession(sessionId);
    const startingSession = (await apiClient.getTaskSession(sessionId)).session;
    const initialSummary = startingSession.recovery_summary;
    expect(startingSession.metadata?.agent_start_attempt_id).toBe(startingAttempt);
    if (!initialSummary) throw new Error("remote startup seed produced no recovery summary");

    let notify: ((payload: RecoverySummary) => void) | undefined;
    await page.routeWebSocket(/\/ws$/, (socket) => {
      const server = socket.connectToServer();
      notify = (payload) =>
        socket.send(
          JSON.stringify({
            id: `startup-recovery-${payload.generation}-${payload.revision}`,
            type: "notification",
            action: "task_session.recovery_summary_changed",
            payload,
          }),
        );
      socket.onMessage((data) => server.send(data));
      server.onMessage((data) => socket.send(data));
    });

    await page.goto(`/t/${task.id}`);
    await expect(page.getByTestId("chat-input-area")).toBeVisible({ timeout: 15_000 });
    await expect.poll(() => Boolean(notify)).toBe(true);
    const chatSummary = page.getByTestId("remote-continuity-summary");
    const composer = page.getByTestId("chat-input-editor");
    await expect(composer).toBeVisible();
    await expect(composer).toBeEnabled();
    await expect(chatSummary).toHaveCount(0);
    await prCapture.screenshot(`remote-startup-before-summary-${testInfo.project.name}`, {
      caption: "A fresh agent launch keeps the composer available without a recovery warning.",
    });

    const current = (await apiClient.getTaskSession(sessionId)).session.recovery_summary;
    const staleSummary = {
      ...(current ?? initialSummary),
      revision: Math.max(current?.revision ?? 0, initialSummary.revision) + 1,
      connection: "stopped",
      history_integrity: "unverified",
      safe_action: "resume",
      launch_attempt_id: "previous-launch",
    } as RecoverySummary;
    notify?.(staleSummary);
    await page.waitForFunction((targetSessionId) => {
      const store = (
        window as Window & {
          __KANDEV_E2E_STORE__?: {
            getState: () => {
              taskSessions: {
                items: Record<string, { recovery_summary?: RecoverySummary }>;
              };
            };
          };
        }
      ).__KANDEV_E2E_STORE__;
      return (
        store?.getState().taskSessions.items[targetSessionId]?.recovery_summary
          ?.launch_attempt_id === "previous-launch"
      );
    }, sessionId);
    await expect(chatSummary).toHaveCount(0);
    await expect(page.getByTestId("remote-continuity-warning")).toHaveCount(0);
    await expect(page.getByTestId("remote-continuity-details")).toHaveCount(0);
    await expect(page.getByTestId("remote-continuity-resume")).toHaveCount(0);
    await prCapture.screenshot(`remote-startup-stale-summary-${testInfo.project.name}`, {
      caption: "A delayed stopped snapshot from an earlier attempt cannot interrupt fresh startup.",
    });

    await page.reload();
    await expect(page.getByTestId("chat-input-area")).toBeVisible();
    await expect(chatSummary).toHaveCount(0);
    await expect(page.getByTestId("remote-continuity-resume")).toHaveCount(0);
    await expect(page.getByTestId("remote-continuity-warning")).toHaveCount(0);
    await expect(page.getByTestId("remote-continuity-details")).toHaveCount(0);
    await expect(page.getByTestId("remote-continuity-start-fresh")).toHaveCount(0);
    await expect(composer).toBeVisible();
    const startupFramesBeforeAttachment = await page.evaluate(() =>
      JSON.parse(sessionStorage.getItem("remote-continuity-startup-frames") ?? "[]"),
    );
    expect(startupFramesBeforeAttachment).toEqual([]);
    await prCapture.screenshot(`remote-startup-reload-${testInfo.project.name}`, {
      caption:
        "Reload retains the active launch identity and does not offer stale recovery actions.",
    });
  } finally {
    if (taskId) await apiClient.deleteTask(taskId).catch(() => undefined);
    if (profileId) await apiClient.deleteExecutorProfile(profileId).catch(() => undefined);
    await apiClient.deleteExecutor(executor.id).catch(() => undefined);
  }
}

type MetricsDisplaySettings = {
  show_in_topbar?: boolean;
  simplified?: boolean;
};

function sessionPressureSnapshot(
  sessionId: string,
  options: { sustained: boolean; observedAt?: string },
): SystemMetricsSnapshot {
  const observedAt = options.observedAt ?? new Date().toISOString();
  return {
    timestamp: new Date().toISOString(),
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

type RemoteContinuityAction = "resume" | "fresh_start";
type RemoteContinuitySocket = import("@playwright/test").WebSocketRoute;
type RemoteContinuitySocketMessage = Parameters<RemoteContinuitySocket["send"]>[0];
type RemoteContinuitySocketFrame = {
  id?: string;
  type?: string;
  action?: string;
  payload?: { action?: string; sources?: SystemMetricsSnapshot["sources"] };
};

function parseRemoteContinuitySocketFrame(
  data: RemoteContinuitySocketMessage,
): RemoteContinuitySocketFrame | undefined {
  try {
    const raw = typeof data === "string" ? data : data.toString();
    return JSON.parse(raw) as RemoteContinuitySocketFrame;
  } catch {
    return undefined;
  }
}

function createRecoveryRequestGate(action: RemoteContinuityAction) {
  let seenCount = 0;
  const waiters: Array<{ count: number; resolve: () => void }> = [];
  const releaseResponses: Array<() => void> = [];
  return {
    wait: (count = 1) =>
      seenCount >= count
        ? Promise.resolve()
        : new Promise<void>((resolve) => waiters.push({ count, resolve })),
    markSeen: (release: () => void) => {
      seenCount++;
      releaseResponses.push(release);
      for (let index = waiters.length - 1; index >= 0; index--) {
        const waiter = waiters[index];
        if (waiter && waiter.count <= seenCount) {
          waiters.splice(index, 1);
          waiter.resolve();
        }
      }
    },
    releaseWithError: () => {
      const release = releaseResponses.shift();
      if (!release) throw new Error(`${action} request did not reach the E2E fixture`);
      release();
    },
  };
}

type RemoteContinuitySocketState = {
  notify?: (payload: RecoverySummary) => void;
  socket?: RemoteContinuitySocket;
  metricsSubscriptionSeen: boolean;
  activeMetricsOverride?: { version: number; snapshot: SystemMetricsSnapshot };
  deliveredMetricsOverrideVersion: number;
  metricsOverrideVersion: number;
  recoveryRequests: RemoteContinuityAction[];
  requestGates: Record<RemoteContinuityAction, ReturnType<typeof createRecoveryRequestGate>>;
};

function createRemoteContinuitySocketState(): RemoteContinuitySocketState {
  return {
    metricsSubscriptionSeen: false,
    deliveredMetricsOverrideVersion: 0,
    metricsOverrideVersion: 0,
    recoveryRequests: [],
    requestGates: {
      resume: createRecoveryRequestGate("resume"),
      fresh_start: createRecoveryRequestGate("fresh_start"),
    },
  };
}

function handleRecoverySocketRequest(
  frame: RemoteContinuitySocketFrame,
  socket: RemoteContinuitySocket,
  state: RemoteContinuitySocketState,
): boolean {
  const action = frame.payload?.action;
  if (
    frame.type !== "request" ||
    frame.action !== "session.recover" ||
    typeof frame.id !== "string" ||
    (action !== "resume" && action !== "fresh_start")
  ) {
    return false;
  }
  state.recoveryRequests.push(action);
  state.requestGates[action].markSeen(() =>
    socket.send(
      JSON.stringify({
        id: frame.id,
        type: "response",
        payload: {
          success: false,
          error: "The recovery request is held by this E2E fixture.",
        },
      }),
    ),
  );
  return true;
}

function handleRemoteContinuityClientMessage(
  data: RemoteContinuitySocketMessage,
  server: RemoteContinuitySocket,
  socket: RemoteContinuitySocket,
  state: RemoteContinuitySocketState,
) {
  const frame = parseRemoteContinuitySocketFrame(data);
  if (!frame) {
    server.send(data);
    return;
  }
  if (frame.type === "request" && frame.action === "system.metrics.subscribe") {
    state.metricsSubscriptionSeen = true;
    server.send(data);
    return;
  }
  if (handleRecoverySocketRequest(frame, socket, state)) return;
  server.send(data);
}

function mergeRemoteContinuityMetrics(
  frame: RemoteContinuitySocketFrame,
  override: SystemMetricsSnapshot,
): RemoteContinuitySocketFrame {
  const current = frame.payload as SystemMetricsSnapshot;
  const overriddenSessionIds = new Set(
    override.sources.map((source) => source.session_id).filter(Boolean),
  );
  return {
    ...frame,
    payload: {
      ...current,
      sources: [
        ...current.sources.filter(
          (source) => !source.session_id || !overriddenSessionIds.has(source.session_id),
        ),
        ...override.sources,
      ],
    },
  };
}

function handleRemoteContinuityServerMessage(
  data: RemoteContinuitySocketMessage,
  socket: RemoteContinuitySocket,
  state: RemoteContinuitySocketState,
) {
  const frame = parseRemoteContinuitySocketFrame(data);
  const override = state.activeMetricsOverride;
  if (
    frame?.action === "system.metrics.updated" &&
    override &&
    frame.payload &&
    Array.isArray(frame.payload.sources)
  ) {
    state.deliveredMetricsOverrideVersion = Math.max(
      state.deliveredMetricsOverrideVersion,
      override.version,
    );
    socket.send(JSON.stringify(mergeRemoteContinuityMetrics(frame, override.snapshot)));
    return;
  }
  socket.send(data);
}

async function installRemoteContinuityTransport(page: Page) {
  const state = createRemoteContinuitySocketState();
  await page.routeWebSocket(/\/ws$/, (socket) => {
    const server = socket.connectToServer();
    state.socket = socket;
    state.metricsSubscriptionSeen = false;
    state.notify = (payload) =>
      socket.send(
        JSON.stringify({
          id: `recovery-${payload.generation}-${payload.revision}`,
          type: "notification",
          action: "task_session.recovery_summary_changed",
          payload,
        }),
      );
    socket.onMessage((data) => handleRemoteContinuityClientMessage(data, server, socket, state));
    server.onMessage((data) => handleRemoteContinuityServerMessage(data, socket, state));
  });
  return {
    notify: (payload: RecoverySummary) => {
      if (!state.notify) throw new Error("Remote continuity WebSocket is not connected");
      state.notify(payload);
    },
    waitForConnection: async () => {
      await expect.poll(() => Boolean(state.notify)).toBe(true);
    },
    notifyMetrics: async (payload: SystemMetricsSnapshot) => {
      if (!state.socket || !state.metricsSubscriptionSeen) {
        throw new Error("Active remote session has not subscribed to system metrics");
      }
      const version = ++state.metricsOverrideVersion;
      state.activeMetricsOverride = { version, snapshot: payload };
      await expect.poll(() => state.deliveredMetricsOverrideVersion >= version).toBe(true);
      await page.waitForFunction((expected) => {
        const store = (
          window as Window & {
            __KANDEV_E2E_STORE__?: {
              getState: () => { system: { metrics?: SystemMetricsSnapshot } };
            };
          }
        ).__KANDEV_E2E_STORE__;
        return store
          ?.getState()
          .system.metrics?.sources.some(
            (source) =>
              source.id === expected.id &&
              source.memory_pressure?.observed_at === expected.memory_pressure?.observed_at &&
              source.memory_pressure?.sustained === expected.memory_pressure?.sustained,
          );
      }, payload.sources[0]!);
    },
    waitForMetricsSubscription: async () => {
      await expect.poll(() => state.metricsSubscriptionSeen).toBe(true);
    },
    recoveryActions: () => [...state.recoveryRequests],
    waitForResumeRequest: (count = 1) => state.requestGates.resume.wait(count),
    waitForFreshStartRequest: () => state.requestGates.fresh_start.wait(),
    releaseResumeWithError: () => state.requestGates.resume.releaseWithError(),
    releaseFreshStartWithError: () => state.requestGates.fresh_start.releaseWithError(),
  };
}

type SeededContinuityTask = {
  task: Awaited<ReturnType<ApiClient["createTask"]>>;
  sessionId: string;
};
type RemoteContinuityTransport = Awaited<ReturnType<typeof installRemoteContinuityTransport>>;

async function verifyRemoteContinuityTaskBrowser(options: {
  page: Page;
  backend: BackendContext;
  testInfo: TestInfo;
  prCapture: PrAssetCapture;
  mobile: boolean;
  taskA: SeededContinuityTask;
  taskB: SeededContinuityTask;
  initialA: RecoverySummary;
  transport: RemoteContinuityTransport;
}) {
  const { page, backend, testInfo, prCapture, mobile, taskA, taskB, initialA, transport } = options;
  let revisionA = initialA.revision;
  await page.goto(`/t/${taskA.task.id}`);
  await expect(page.getByTestId("chat-input-area")).toBeVisible({ timeout: 15_000 });
  await transport.waitForConnection();
  const summaryRow = page.getByTestId("remote-continuity-summary");
  await expect(summaryRow).toHaveCount(0);
  const editor = page.getByTestId("chat-input-editor");
  await editor.fill("Keep this remote continuity draft");
  await expect(editor).toHaveText("Keep this remote continuity draft");

  const pushSummaryA = async (overrides: Partial<RecoverySummary>) => {
    revisionA += 1;
    transport.notify({
      ...initialA,
      generation: initialA.generation,
      revision: revisionA,
      ...overrides,
    });
    if (overrides.last_confirmed_sync_at) {
      await page.waitForFunction(
        ({ id, revision }) => {
          const store = (
            window as Window & {
              __KANDEV_E2E_STORE__?: {
                getState: () => {
                  taskSessions: { items: Record<string, { recovery_summary?: RecoverySummary }> };
                };
              };
            }
          ).__KANDEV_E2E_STORE__;
          return store?.getState().taskSessions.items[id]?.recovery_summary?.revision === revision;
        },
        { id: initialA.session_id, revision: revisionA },
      );
    }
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
    triggerUpdate: transport.notify,
    notifyMetrics: transport.notifyMetrics,
    waitForMetricsSubscription: transport.waitForMetricsSubscription,
    waitForResumeRequest: transport.waitForResumeRequest,
    waitForFreshStartRequest: transport.waitForFreshStartRequest,
    recoveryActions: transport.recoveryActions,
    releaseResumeWithError: transport.releaseResumeWithError,
    releaseFreshStartWithError: transport.releaseFreshStartWithError,
  });

  await pushSummaryA({});
  await expect(summaryRow).toHaveCount(0);
  await expect(page.getByTestId("submit-message-button")).toBeEnabled();
  await prCapture.screenshot(`remote-continuity-active-${testInfo.project.name}`, {
    caption: "The connected workspace shows its last saved time.",
  });

  await verifyTaskBState({
    page,
    taskBId: taskB.task.id,
    notify: transport.notify,
    notifyMetrics: transport.notifyMetrics,
    waitForMetricsSubscription: transport.waitForMetricsSubscription,
    initialA,
    revisionA,
    summaryRow,
    sessionAId: taskA.sessionId,
  });

  await page
    .context()
    .addCookies([{ name: "kandev_locale", value: "pt-pt", url: backend.baseUrl }]);
  await page.goto(`/t/${taskA.task.id}`);
  await expect(page.getByTestId("chat-input-area")).toBeVisible({ timeout: 15_000 });
  await expect(page.locator("html")).toHaveAttribute("lang", "pt-pt");
  await transport.waitForConnection();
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
}

type RemoteContinuityTaskResources = {
  executor: Awaited<ReturnType<ApiClient["createExecutor"]>>;
  metricsDisplayBaseline: MetricsDisplaySettings;
  globalMetricsBaseline: SystemMetricsGlobalSettings;
  taskIds: string[];
  suffix: string;
  mobile: boolean;
  profileId?: string;
};

async function prepareRemoteContinuityTaskResources(
  options: ScenarioOptions,
): Promise<RemoteContinuityTaskResources> {
  const { apiClient, testInfo } = options;
  const mobile = testInfo.project.name === "mobile-chrome";
  const suffix = `${Date.now()}-${mobile ? "mobile" : "desktop"}`;
  const userSettings = await apiClient.getUserSettings();
  const metricsDisplayBaseline = userSettings.settings.system_metrics_display ?? {
    show_in_topbar: false,
  };
  const globalMetricsResponse = await apiClient.rawRequest(
    "GET",
    "/api/v1/system/metrics/settings",
  );
  expect(globalMetricsResponse.ok).toBe(true);
  const globalMetricsBaseline = (
    (await globalMetricsResponse.json()) as { settings: SystemMetricsGlobalSettings }
  ).settings;
  const executor = await apiClient.createExecutor(`Continuity task ${suffix}`, "sprites");
  return {
    executor,
    metricsDisplayBaseline,
    globalMetricsBaseline,
    taskIds: [],
    suffix,
    mobile,
  };
}

async function runRemoteContinuityTaskScenario(
  options: ScenarioOptions,
  resources: RemoteContinuityTaskResources,
) {
  const { page, apiClient, backend, seedData, testInfo, prCapture } = options;
  const { executor, globalMetricsBaseline, metricsDisplayBaseline, suffix, mobile } = resources;
  const globalMetricsUpdate = await apiClient.rawRequest(
    "PATCH",
    "/api/v1/system/metrics/settings",
    {
      ...globalMetricsBaseline,
      interval_seconds: 1,
      collect_execution: true,
    },
  );
  expect(globalMetricsUpdate.ok).toBe(true);
  const displayUpdate = await apiClient.rawRequest("PATCH", "/api/v1/user/settings", {
    system_metrics_display: { ...metricsDisplayBaseline, show_in_topbar: false },
  });
  expect(displayUpdate.ok).toBe(true);

  const profile = await apiClient.createExecutorProfile(executor.id, {
    name: `Continuity task profile ${suffix}`,
    config: { offline_budget_minutes: "15" },
    env_vars: [{ key: "SPRITES_API_TOKEN", value: "e2e-token" }],
    prepare_script: "",
    cleanup_script: "",
  });
  resources.profileId = profile.id;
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
    resources.taskIds.push(task.id);
    const { session_id: sessionId } = await apiClient.seedTaskSession(task.id, {
      state: "WAITING_FOR_INPUT",
      agentProfileId: seedData.agentProfileId,
    });
    await apiClient.setPrimarySession(sessionId);
    seedPreparedRemoteEnvironment({
      backend,
      taskId: task.id,
      sessionId,
      executorId: executor.id,
      profileId: profile.id,
    });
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
  const transport = await installRemoteContinuityTransport(page);
  await verifyRemoteContinuityTaskBrowser({
    page,
    backend,
    testInfo,
    prCapture,
    mobile,
    taskA,
    taskB,
    initialA,
    transport,
  });
}

async function cleanupRemoteContinuityTaskScenario(
  apiClient: ApiClient,
  resources: RemoteContinuityTaskResources,
) {
  const restoreErrors = await restoreRemoteMetricsSettings(
    apiClient,
    resources.globalMetricsBaseline,
    resources.metricsDisplayBaseline,
  );
  for (const taskId of resources.taskIds) await apiClient.deleteTask(taskId).catch(() => undefined);
  if (resources.profileId) {
    await apiClient.deleteExecutorProfile(resources.profileId).catch(() => undefined);
  }
  await apiClient.deleteExecutor(resources.executor.id).catch(() => undefined);
  return restoreErrors;
}

function throwRemoteContinuityScenarioErrors(
  scenarioFailed: boolean,
  scenarioError: unknown,
  restoreErrors: string[],
) {
  if (scenarioFailed && restoreErrors.length > 0) {
    throw new AggregateError(
      [scenarioError, ...restoreErrors],
      "Remote continuity scenario failed and metrics settings cleanup also failed",
    );
  }
  if (scenarioFailed) throw scenarioError;
  if (restoreErrors.length > 0) {
    throw new Error(`Failed to restore metrics E2E settings: ${restoreErrors.join(", ")}`);
  }
}

export async function remoteContinuityPressureScenario(options: ScenarioOptions) {
  const resources = await prepareRemoteContinuityTaskResources(options);
  let scenarioFailed = false;
  let scenarioError: unknown;
  try {
    await runRemoteContinuityTaskScenario(options, resources);
  } catch (error) {
    scenarioFailed = true;
    scenarioError = error;
  }
  const restoreErrors = await cleanupRemoteContinuityTaskScenario(options.apiClient, resources);
  throwRemoteContinuityScenarioErrors(scenarioFailed, scenarioError, restoreErrors);
}

async function restoreRemoteMetricsSettings(
  apiClient: ApiClient,
  globalBaseline: SystemMetricsGlobalSettings,
  displayBaseline: MetricsDisplaySettings,
) {
  const errors: string[] = [];
  const globalResponse = await apiClient
    .rawRequest("PATCH", "/api/v1/system/metrics/settings", globalBaseline)
    .catch((error: unknown) => {
      errors.push(`system metrics settings: ${String(error)}`);
      return null;
    });
  if (globalResponse && !globalResponse.ok) {
    errors.push(`system metrics settings: ${globalResponse.status}`);
  }

  const displayResponse = await apiClient
    .rawRequest("PATCH", "/api/v1/user/settings", {
      system_metrics_display: displayBaseline,
    })
    .catch((error: unknown) => {
      errors.push(`metrics display settings: ${String(error)}`);
      return null;
    });
  if (displayResponse && !displayResponse.ok) {
    errors.push(`metrics display settings: ${displayResponse.status}`);
  }

  return errors;
}
