import path from "node:path";
import { expect, type Locator, type Page, type TestInfo } from "@playwright/test";
import type { TaskSession } from "@/lib/types/http";
import type { BackendContext } from "../../fixtures/backend";
import type { SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import type { PrAssetCapture } from "../../helpers/pr-asset-capture";
import { DatabaseSync } from "../../helpers/node-sqlite";
import { SessionPage } from "../../pages/session-page";

type ScenarioOptions = {
  page: Page;
  apiClient: ApiClient;
  backend: BackendContext;
  seedData: SeedData;
  testInfo: TestInfo;
  prCapture: PrAssetCapture;
};

type PreparationMarker = {
  preparation_id: string;
  preparation_started_at: string;
};

function seedActivePreparation(options: {
  backend: BackendContext;
  sessionId: string;
  executorId: string;
  profileId: string;
  tagged: boolean;
}): PreparationMarker {
  const { backend, sessionId, executorId, profileId, tagged } = options;
  const database = new DatabaseSync(path.join(backend.tmpDir, "kandev.db"));
  try {
    database.exec("PRAGMA busy_timeout = 10000");
    const row = database
      .prepare("SELECT metadata FROM task_sessions WHERE id = ?")
      .get(sessionId) as { metadata?: string } | undefined;
    if (!row) throw new Error(`Missing seeded session ${sessionId}`);
    const metadata = JSON.parse(row.metadata || "{}") as Record<string, unknown>;
    const startedAt = new Date().toISOString();
    const marker = {
      preparation_id: `active-preparation-${sessionId}`,
      preparation_started_at: startedAt,
    };
    const previousMarker = {
      preparation_id: `previous-preparation-${sessionId}`,
      preparation_started_at: new Date(Date.now() - 60_000).toISOString(),
    };
    metadata.prepare_attempt = marker;
    metadata.prepare_result = {
      ...previousMarker,
      status: "preparing",
      steps: [{ name: "Uploading agent controller", status: "running" }],
    };
    if (tagged) metadata.agent_start_attempt_id = `start-${sessionId}`;
    else delete metadata.agent_start_attempt_id;

    database.exec("BEGIN IMMEDIATE");
    database
      .prepare(
        `UPDATE task_sessions
         SET executor_id = ?, executor_profile_id = ?, execution_profile_id = agent_profile_id,
             state = 'CREATED', error_message = '', metadata = ?
         WHERE id = ?`,
      )
      .run(executorId, profileId, JSON.stringify(metadata), sessionId);
    database.prepare("DELETE FROM executors_running WHERE session_id = ?").run(sessionId);
    database.exec("COMMIT");
    return marker;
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

function completeActivePreparation(options: {
  backend: BackendContext;
  sessionId: string;
  taskId: string;
  executorId: string;
  profileId: string;
  marker: PreparationMarker;
}) {
  const { backend, sessionId, taskId, executorId, profileId, marker } = options;
  const database = new DatabaseSync(path.join(backend.tmpDir, "kandev.db"));
  try {
    database.exec("PRAGMA busy_timeout = 10000");
    const row = database
      .prepare("SELECT metadata FROM task_sessions WHERE id = ?")
      .get(sessionId) as { metadata?: string } | undefined;
    if (!row) throw new Error(`Missing seeded session ${sessionId}`);
    const metadata = JSON.parse(row.metadata || "{}") as Record<string, unknown>;
    metadata.prepare_result = {
      ...marker,
      status: "completed",
      steps: [{ name: "Uploading agent controller", status: "completed" }],
    };
    const now = new Date().toISOString();
    const executionId = `execution-${sessionId}`;

    database.exec("BEGIN IMMEDIATE");
    database
      .prepare("UPDATE task_sessions SET state = 'RUNNING', metadata = ? WHERE id = ?")
      .run(JSON.stringify(metadata), sessionId);
    database
      .prepare(
        `INSERT INTO executors_running
           (id, session_id, task_id, execution_profile_id, executor_id, runtime, status,
            resumable, agent_execution_id, metadata, created_at, updated_at)
         VALUES (?, ?, ?, ?, ?, 'sprites', 'ready', 1, ?, '{}', ?, ?)
         ON CONFLICT(session_id) DO UPDATE SET
           execution_profile_id = excluded.execution_profile_id,
           executor_id = excluded.executor_id,
           runtime = excluded.runtime,
           status = excluded.status,
           agent_execution_id = excluded.agent_execution_id,
           metadata = excluded.metadata,
           updated_at = excluded.updated_at`,
      )
      .run(sessionId, sessionId, taskId, profileId, executorId, executionId, now, now);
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

function failActiveSpriteControllerPreparation(options: {
  backend: BackendContext;
  sessionId: string;
  marker: PreparationMarker;
  includePrepareResult: boolean;
}) {
  const { backend, sessionId, marker, includePrepareResult } = options;
  const database = new DatabaseSync(path.join(backend.tmpDir, "kandev.db"));
  try {
    database.exec("PRAGMA busy_timeout = 10000");
    const row = database
      .prepare("SELECT metadata, task_id FROM task_sessions WHERE id = ?")
      .get(sessionId) as { metadata?: string; task_id: string } | undefined;
    if (!row) throw new Error(`Missing seeded session ${sessionId}`);
    const task = database
      .prepare("SELECT workspace_id FROM tasks WHERE id = ?")
      .get(row.task_id) as { workspace_id?: string } | undefined;
    if (!task?.workspace_id) throw new Error(`Missing task for session ${sessionId}`);
    const metadata = JSON.parse(row.metadata || "{}") as Record<string, unknown>;
    const detail = "The agent controller checksum did not match after upload.";
    const occurredAt = new Date().toISOString();
    const stamp = `sprite-controller-failure-${sessionId}`;
    const causes = [
      {
        operation: "start",
        code: "unknown",
        reason: "sprite_controller_digest_mismatch",
        detail,
      },
    ];
    if (includePrepareResult) {
      metadata.prepare_result = {
        ...marker,
        status: "failed",
        error_message: detail,
        steps: [{ name: "Uploading agent controller", status: "failed", error: detail }],
      };
    } else {
      delete metadata.prepare_result;
    }
    metadata.last_agent_error = {
      scope: "session",
      stamp,
      occurred_at: occurredAt,
      message: "The agent could not start.",
      phase: "bootstrap",
      causes,
    };
    metadata.agent_delivery_history_gaps = {
      [`controller-upload-gap-${sessionId}`]: {
        stream_id: `controller-upload-gap-${sessionId}`,
        incarnation_id: `incarnation-${sessionId}`,
        harness_generation: 1,
        submission_id: `submission-${sessionId}`,
        payload_hash: "fixture-controller-upload-gap",
        native_session_id: "",
        gap: {
          first_sequence: 1,
          last_sequence: 1,
          received_sequence: 0,
          projected_sequence: 0,
        },
      },
    };
    const activeError = {
      scope: "session",
      session_id: sessionId,
      stamp,
      occurred_at: occurredAt,
      preview: "The agent could not start.",
      phase: "bootstrap",
      causes,
    };
    const summaryRow = database
      .prepare("SELECT summary, revision FROM task_status_summaries WHERE task_id = ?")
      .get(row.task_id) as { summary?: string; revision?: number } | undefined;
    const summary = JSON.parse(summaryRow?.summary || "{}") as Record<string, unknown>;
    summary.primary_session = { id: sessionId, state: "FAILED" };
    summary.has_running_session = false;
    summary.active_error = activeError;

    database.exec("BEGIN IMMEDIATE");
    database
      .prepare(
        `UPDATE task_sessions
         SET state = 'FAILED', error_message = ?, metadata = ?
         WHERE id = ?`,
      )
      .run(detail, JSON.stringify(metadata), sessionId);
    database.prepare("DELETE FROM executors_running WHERE session_id = ?").run(sessionId);
    if (summaryRow) {
      database
        .prepare(
          `UPDATE task_status_summaries
           SET revision = ?, summary = ?, updated_at = ?
           WHERE task_id = ?`,
        )
        .run((summaryRow.revision ?? 0) + 1, JSON.stringify(summary), occurredAt, row.task_id);
    } else {
      database
        .prepare(
          `INSERT INTO task_status_summaries (task_id, workspace_id, revision, summary, updated_at)
           VALUES (?, ?, 1, ?, ?)`,
        )
        .run(row.task_id, task.workspace_id, JSON.stringify(summary), occurredAt);
    }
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

async function observeRecoveryActions(page: Page, key: string) {
  await page.addInitScript((storageKey) => {
    const selectors = [
      '[data-testid="remote-continuity-warning"]',
      '[data-testid="remote-continuity-details"]',
      '[data-testid="remote-continuity-resume"]',
      '[data-testid="remote-continuity-start-fresh"]',
    ];
    if (sessionStorage.getItem(storageKey) === null) sessionStorage.setItem(storageKey, "[]");
    const record = (element: Element) => {
      const target = element.matches(selectors.join(","))
        ? element
        : element.querySelector(selectors.join(","));
      if (!target) return;
      const events = JSON.parse(sessionStorage.getItem(storageKey) ?? "[]") as string[];
      events.push(target.getAttribute("data-testid") ?? "unknown");
      sessionStorage.setItem(storageKey, JSON.stringify(events));
    };
    const observer = new MutationObserver((records) => {
      for (const mutation of records) {
        for (const node of mutation.addedNodes) {
          if (node instanceof Element) record(node);
        }
      }
    });
    observer.observe(document, { childList: true, subtree: true });
  }, key);
}

async function assertNoRecoveryActions(page: Page, key: string) {
  await expect(page.getByTestId("remote-continuity-warning")).toHaveCount(0);
  await expect(page.getByTestId("remote-continuity-details")).toHaveCount(0);
  await expect(page.getByTestId("remote-continuity-resume")).toHaveCount(0);
  await expect(page.getByTestId("remote-continuity-start-fresh")).toHaveCount(0);
  const events = await page.evaluate(
    (storageKey) => JSON.parse(sessionStorage.getItem(storageKey) ?? "[]") as string[],
    key,
  );
  expect(events).toEqual([]);
}

async function assertFailedFreshSpritePreparation(options: {
  backend: BackendContext;
  apiClient: ApiClient;
  page: Page;
  marker: PreparationMarker;
  session: SessionPage;
  sessionId: string;
  testInfo: TestInfo;
  prCapture: PrAssetCapture;
  includePrepareResult: boolean;
}) {
  const {
    backend,
    apiClient,
    page,
    marker,
    session,
    sessionId,
    testInfo,
    prCapture,
    includePrepareResult,
  } = options;
  failActiveSpriteControllerPreparation({ backend, sessionId, marker, includePrepareResult });
  const failed = (await apiClient.getTaskSession(sessionId)).session;
  expect(failed.state).toBe("FAILED");
  expect(failed.agent_execution_id ?? "").toBe("");
  expect(failed.metadata?.last_agent_error).toBeTruthy();
  expect(failed.metadata?.agent_start_attempt_id).toBe(`start-${sessionId}`);
  expect(failed.recovery_summary?.history_integrity).toBe("incomplete");
  assertFailedPrepareResult(failed, includePrepareResult);
  expect((await apiClient.listSessionMessages(sessionId)).messages).toEqual([]);
  expect((await apiClient.listSessionTurns(sessionId)).turns).toEqual([]);

  const persistedFailureTurnId = await seedFailedUploadTurn({
    apiClient,
    session,
    sessionId,
    includePrepareResult,
  });

  await page.reload();
  await session.waitForLoad();
  await assertFailedPreparationPanel(session, includePrepareResult);
  const continuity = page.getByTestId("remote-continuity-summary");
  await expect(continuity).toBeVisible();
  await expect(continuity).toHaveAttribute("data-history", "incomplete");
  await expect(continuity).toContainText(
    "Some messages are missing. Check recent changes before continuing.",
  );
  await expect(page.getByText(/Saved messages haven't been checked/i)).toHaveCount(0);
  await expect(page.getByText(/Kandev lost the connection/i)).toHaveCount(0);
  await expect(page.getByTestId("remote-continuity-resume")).toHaveCount(0);
  await assertNoEmptyReplyNotice(session);
  await expect(page.getByTestId("last-agent-error-notice")).toHaveCount(0);
  await expect(page.getByText(/Agent has encountered an error/i)).toHaveCount(0);
  const setupRecovery = page.getByTestId("session-bootstrap-recovery-card");
  await expect(setupRecovery).toBeVisible();
  await expect(setupRecovery).toContainText("checksum mismatch");
  await expect(setupRecovery).toContainText(/retry/i);
  await expect(page.getByTestId("recovery-resume-button")).toHaveCount(1);
  await assertPersistedFailedUploadTurn(apiClient, sessionId, persistedFailureTurnId);
  await assertPhoneSetupRecoveryClearsHeader(page, setupRecovery, testInfo);
  await prCapture.screenshot(
    `remote-initial-upload-failed-${includePrepareResult ? "with" : "without"}-result-${testInfo.project.name}`,
    {
      caption:
        "A failed fresh controller upload keeps its setup recovery and genuine missing-message warning without a duplicate Resume.",
    },
  );
  await page.screenshot({
    animations: "disabled",
    path: testInfo.outputPath(
      `remote-initial-upload-failed-${includePrepareResult ? "with" : "without"}-result.png`,
    ),
  });
}

function assertFailedPrepareResult(failed: TaskSession, includePrepareResult: boolean) {
  if (includePrepareResult) {
    expect(failed.metadata?.prepare_result).toMatchObject({ status: "failed" });
    return;
  }
  expect(failed.metadata?.prepare_result).toBeUndefined();
}

async function seedFailedUploadTurn(options: {
  apiClient: ApiClient;
  session: SessionPage;
  sessionId: string;
  includePrepareResult: boolean;
}): Promise<string> {
  const { apiClient, session, sessionId, includePrepareResult } = options;
  if (includePrepareResult) return "";
  const failedPrompt = "e2e:failed-sprite-controller-upload";
  const failedTurn = await apiClient.seedSessionMessage(sessionId, {
    type: "message",
    authorType: "user",
    content: failedPrompt,
    newTurn: true,
    turnMetadata: { error_terminated: true },
  });
  if (!failedTurn.turnId) throw new Error("failed upload fixture did not create its turn");
  await apiClient.seedSessionMessage(sessionId, {
    type: "status",
    content: "Agent startup failed: controller upload did not complete.",
  });
  await apiClient.completeSessionTurn(failedTurn.turnId);
  const persistedFailureTurn = (await apiClient.listSessionTurns(sessionId)).turns.find(
    (turn) => turn.id === failedTurn.turnId,
  );
  expect(persistedFailureTurn?.metadata).toMatchObject({
    error_terminated: true,
    reply_outcome: "none",
  });
  expect(persistedFailureTurn?.completed_at).toBeTruthy();
  await expect(session.activeChat().getByText(failedPrompt, { exact: true })).toBeVisible();
  await assertNoEmptyReplyNotice(session);
  return failedTurn.turnId;
}

async function assertFailedPreparationPanel(session: SessionPage, includePrepareResult: boolean) {
  const panel = session.activeChat().getByTestId("prepare-progress-panel");
  if (!includePrepareResult) {
    if (await panel.count()) await expect(panel).toHaveAttribute("data-status", "failed");
    return;
  }
  await expect(panel).toBeVisible();
  await expect(panel).toHaveAttribute("data-status", "failed");
  await panel.getByRole("button", { name: /show preparation details/i }).click();
  await expect(panel).toContainText("Uploading agent controller");
}

async function assertNoEmptyReplyNotice(session: SessionPage) {
  await expect(
    session.activeChat().getByText("The agent finished without a reply.", { exact: true }),
  ).toHaveCount(0);
}

async function assertPersistedFailedUploadTurn(
  apiClient: ApiClient,
  sessionId: string,
  turnId: string,
) {
  if (!turnId) return;
  const persistedMessages = (await apiClient.listSessionMessages(sessionId)).messages;
  expect(
    persistedMessages.filter(
      (message) =>
        message.author_type === "user" && message.content === "e2e:failed-sprite-controller-upload",
    ),
  ).toHaveLength(1);
}

async function assertPhoneSetupRecoveryClearsHeader(
  page: Page,
  setupRecovery: Locator,
  testInfo: TestInfo,
) {
  if (testInfo.project.name !== "mobile-chrome") return;
  const mobileHeader = page.getByTestId("mobile-task-identity").locator("xpath=ancestor::header");
  const [headerBounds, setupRecoveryBounds] = await Promise.all([
    mobileHeader.boundingBox(),
    setupRecovery.boundingBox(),
  ]);
  expect(headerBounds, "mobile task header should be measurable").not.toBeNull();
  expect(setupRecoveryBounds, "setup recovery card should be measurable").not.toBeNull();
  expect(setupRecoveryBounds!.y).toBeGreaterThanOrEqual(headerBounds!.y + headerBounds!.height);
}

async function verifyFreshSpriteSetupFailureVariants(options: {
  backend: BackendContext;
  apiClient: ApiClient;
  page: Page;
  marker: PreparationMarker;
  session: SessionPage;
  sessionId: string;
  testInfo: TestInfo;
  prCapture: PrAssetCapture;
}) {
  for (const includePrepareResult of [true, false]) {
    await assertFailedFreshSpritePreparation({ ...options, includePrepareResult });
  }
}

async function runActivePreparationVariant(options: ScenarioOptions, tagged: boolean) {
  const { page, apiClient, backend, seedData, testInfo, prCapture } = options;
  const variant = tagged ? "tagged" : "untagged";
  const suffix = `${Date.now()}-${testInfo.project.name}-${variant}`;
  const observationKey = `remote-initial-preparation-actions-${suffix}`;
  const executor = await apiClient.createExecutor(`Initial preparation ${suffix}`, "sprites");
  let profileId = "";
  let taskId = "";
  try {
    const profile = await apiClient.createExecutorProfile(executor.id, {
      name: `Initial preparation profile ${suffix}`,
      config: { offline_budget_minutes: "15" },
      env_vars: [{ key: "SPRITES_API_TOKEN", value: "e2e-token" }],
      prepare_script: "",
      cleanup_script: "",
    });
    profileId = profile.id;
    const task = await apiClient.createTask(seedData.workspaceId, `Initial upload ${suffix}`, {
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      agent_profile_id: seedData.agentProfileId,
      repository_ids: [seedData.repositoryId],
    });
    taskId = task.id;
    const { session_id: sessionId } = await apiClient.seedTaskSession(task.id, {
      state: "RUNNING",
      agentProfileId: seedData.agentProfileId,
    });
    const marker = seedActivePreparation({
      backend,
      sessionId,
      executorId: executor.id,
      profileId: profile.id,
      tagged,
    });
    await apiClient.setPrimarySession(sessionId);

    const initial = (await apiClient.getTaskSession(sessionId)).session;
    expect(initial.state).toBe("CREATED");
    expect(initial.agent_execution_id ?? "").toBe("");
    expect(initial.recovery_summary?.connection).toBe("preparing");
    expect(initial.recovery_summary?.safe_action).toBe("none");
    expect(initial.metadata?.agent_start_attempt_id ?? "").toBe(tagged ? `start-${sessionId}` : "");

    await observeRecoveryActions(page, observationKey);
    const session = new SessionPage(page);
    await page.goto(`/t/${task.id}`);
    await session.waitForLoad();
    await expect(session.activeChat()).toHaveAttribute("data-session-id", sessionId);
    const panel = session.activeChat().getByTestId("prepare-progress-panel");
    await expect(panel).toBeVisible();
    await expect(panel).toHaveAttribute("data-status", "preparing");
    await expect(panel).toContainText("Uploading agent controller");
    await assertNoRecoveryActions(page, observationKey);
    await prCapture.screenshot(`remote-initial-upload-${variant}-${testInfo.project.name}`, {
      caption: "A CREATED remote session shows the held upload step without recovery advice.",
    });

    const otherTab = await page.context().newPage();
    try {
      await otherTab.goto("about:blank");
      await otherTab.bringToFront();
      await page.bringToFront();
    } finally {
      await otherTab.close();
    }
    await page.reload();
    await session.waitForLoad();
    const reloaded = (await apiClient.getTaskSession(sessionId)).session;
    expect(reloaded.recovery_summary?.connection).toBe("preparing");
    await expect(session.activeChat().getByTestId("prepare-progress-panel")).toHaveAttribute(
      "data-status",
      "preparing",
    );
    await assertNoRecoveryActions(page, observationKey);
    await prCapture.screenshot(`remote-initial-upload-${variant}-${testInfo.project.name}-reload`, {
      caption: "Reload and a browser tab switch preserve preparation without a disconnect warning.",
    });

    if (tagged) {
      await verifyFreshSpriteSetupFailureVariants({
        backend,
        apiClient,
        page,
        marker,
        session,
        sessionId,
        testInfo,
        prCapture,
      });
    } else {
      completeActivePreparation({
        backend,
        sessionId,
        taskId: task.id,
        executorId: executor.id,
        profileId: profile.id,
        marker,
      });
      await page.reload();
      await session.waitForLoad();
      const attached = (await apiClient.getTaskSession(sessionId)).session;
      expect(attached.state).toBe("RUNNING");
      expect(attached.recovery_summary?.connection).toBe("connected");
    }
  } finally {
    if (taskId) await apiClient.deleteTask(taskId).catch(() => undefined);
    if (profileId) await apiClient.deleteExecutorProfile(profileId).catch(() => undefined);
    await apiClient.deleteExecutor(executor.id).catch(() => undefined);
  }
}

export async function remoteContinuityInitialPreparationScenario(options: ScenarioOptions) {
  await runActivePreparationVariant(options, false);
  await runActivePreparationVariant(options, true);
}
