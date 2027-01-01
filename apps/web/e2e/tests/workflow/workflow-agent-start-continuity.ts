import { openPhoneTaskContext } from "../../helpers/phone-task-navigation";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { expect } from "../../fixtures/test-base";
import type { Locator, Page, TestInfo } from "@playwright/test";
import type { BackendContext } from "../../fixtures/backend";
import type { ApiClient } from "../../helpers/api-client";
import type { SeedData } from "../../fixtures/test-base";
import type { PrAssetCapture } from "../../helpers/pr-asset-capture";
import type { RecoverySummary } from "../../../lib/types/http";
import { DatabaseSync } from "../../helpers/node-sqlite";
import {
  ControlledSpritesUpload,
  type ControlledSpritesUploadOutcome,
} from "../../helpers/controlled-sprites-upload";
import { SessionPage } from "../../pages/session-page";
import {
  createWorkflowAgentProfiles,
  pollWorkflowTaskSessions,
  waitForWorkflowProfileSession,
} from "./workflow-agent-switch-helpers";
import {
  assertNoTransientRecoveryAdvice,
  installRecoveryObservation,
  markRecoveryObservation,
  readRecoveryObservations,
} from "./workflow-agent-start-observations";
import { checkRecoveryNoticeAction } from "../../helpers/recovery-notice";

type ScenarioOptions = {
  page: Page;
  apiClient: ApiClient;
  seedData: SeedData;
  testInfo: TestInfo;
  prCapture: PrAssetCapture;
  expectFailure: boolean;
};

type FirstStartScenarioOptions = ScenarioOptions & {
  backend: BackendContext;
  controlledUploadOutcome?: ControlledSpritesUploadOutcome;
};

type WorkflowStartFixture = {
  taskId: string;
  taskPath: string;
  profileAId: string;
  profileBId: string;
  stepB: { id: string; name: string };
  tracePath: string;
};

type MockACPTraceEvent = {
  event: string;
  session_id: string;
  process_id?: string;
  prompt?: string;
};

type RecoverySummaryNotifier = {
  clear: () => void;
  wait: () => Promise<void>;
  notify: (summary: RecoverySummary) => void;
};

type ControlledUploadFlowOptions = {
  page: Page;
  apiClient: ApiClient;
  backend: BackendContext;
  session: SessionPage;
  upload: ControlledSpritesUpload | undefined;
  taskId: string;
  sessionId: string;
  notify: RecoverySummaryNotifier;
  testInfo: TestInfo;
  prCapture: PrAssetCapture;
  tracePath: string;
  outcome: ControlledSpritesUploadOutcome | undefined;
};

type FirstStartPromptOptions = ScenarioOptions & {
  apiClient: ApiClient;
  taskId: string;
  sessionId: string;
  profileId: string;
  mode: string;
  tracePath: string;
  notify: RecoverySummaryNotifier;
  session: SessionPage;
  controlledUploadOutcome?: ControlledSpritesUploadOutcome;
};

function recoverySummary(
  taskId: string,
  sessionId: string,
  values: Partial<RecoverySummary> = {},
): RecoverySummary {
  return {
    task_id: taskId,
    session_id: sessionId,
    generation: 1,
    revision: Date.now(),
    workspace_lifetime: "resource",
    output_recovery: "journaled",
    offline_budget_minutes: 15,
    offline_cancellation: "supported",
    connection: "connected",
    history_integrity: "verified",
    turn_disposition: "running",
    safe_action: "none",
    ...values,
  };
}

function readMockACPTrace(tracePath: string): MockACPTraceEvent[] {
  if (!fs.existsSync(tracePath)) return [];
  return fs
    .readFileSync(tracePath, "utf8")
    .split("\n")
    .filter(Boolean)
    .map((line) => JSON.parse(line) as MockACPTraceEvent);
}

async function makeNotifier(page: Page) {
  let send: ((payload: RecoverySummary) => void) | undefined;
  await page.routeWebSocket(/\/ws$/, (socket) => {
    const server = socket.connectToServer();
    send = (payload) =>
      socket.send(
        JSON.stringify({
          id: `workflow-recovery-${payload.session_id}-${payload.revision}`,
          type: "notification",
          action: "task_session.recovery_summary_changed",
          payload,
        }),
      );
    socket.onMessage((data) => server.send(data));
    server.onMessage((data) => socket.send(data));
  });
  return {
    clear: () => {
      send = undefined;
    },
    notify: (payload: RecoverySummary) => {
      if (!send) throw new Error("The task websocket is not connected");
      send(payload);
    },
    wait: () => expect.poll(() => Boolean(send), { timeout: 15_000 }).toBe(true),
  };
}

async function createWorkflowStartFixture(
  apiClient: ApiClient,
  seedData: SeedData,
  testInfo: TestInfo,
  expectFailure: boolean,
): Promise<WorkflowStartFixture> {
  const mode = expectFailure ? "failure" : "success";
  const suffix = `${testInfo.project.name}-${process.pid}-${Date.now()}`;
  const tracePath = path.join(os.tmpdir(), `workflow-agent-start-${suffix}.jsonl`);
  fs.rmSync(tracePath, { force: true });
  const { profileA, profileB } = await createWorkflowAgentProfiles(
    apiClient,
    seedData.agentProfileId,
  );
  await apiClient.updateAgentProfile(profileB.id, {
    model: "mock-slow",
    auto_fallback: false,
    require_exact_model: true,
    env_vars: [
      { key: "E2E_MOCK_AGENT_ACP_TRACE_FILE", value: tracePath },
      ...(expectFailure
        ? [
            { key: "E2E_MOCK_AGENT_INITIALIZE_DELAY", value: "20s" },
            { key: "E2E_MOCK_AGENT_FAIL_INITIALIZE", value: "true" },
          ]
        : [
            {
              key: "E2E_MOCK_AGENT_INITIALIZE_RELEASE_FILE",
              value: testInfo.outputPath("initialize.release"),
            },
          ]),
    ],
  });
  const workflow = await apiClient.createWorkflow(
    seedData.workspaceId,
    `Remote continuity ${mode} ${suffix}`,
  );
  const stepA = await apiClient.createWorkflowStep(workflow.id, "Profile A", 0, {
    is_start_step: true,
  });
  const stepB = await apiClient.createWorkflowStep(workflow.id, "Profile B", 1);
  await apiClient.createWorkflowStep(workflow.id, "Done", 2);
  await apiClient.updateWorkflowStep(stepA.id, {
    agent_profile_id: profileA.id,
    events: { on_enter: [{ type: "auto_start_agent" }] },
  });
  await apiClient.updateWorkflowStep(stepB.id, {
    agent_profile_id: profileB.id,
    prompt: "/slow 8s",
    events: { on_enter: [{ type: "auto_start_agent" }] },
  });
  const task = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    `Workflow startup ${mode} ${suffix}`,
    profileA.id,
    {
      workflow_id: workflow.id,
      workflow_step_id: stepA.id,
      repository_ids: [seedData.repositoryId],
    },
  );
  return {
    taskId: task.id,
    taskPath: `/t/${task.id}`,
    profileAId: profileA.id,
    profileBId: profileB.id,
    stepB: { id: stepB.id, name: "Profile B" },
    tracePath,
  };
}

async function waitForWorkflowStartAttempt(
  apiClient: ApiClient,
  taskId: string,
  profileId: string,
) {
  let sessionId = "";
  await expect
    .poll(
      async () => {
        const { sessions } = await apiClient.listTaskSessions(taskId);
        const candidate = sessions.find((item) => item.agent_profile_id === profileId);
        sessionId = candidate?.id ?? "";
        if (!sessionId) return false;
        const { session } = await apiClient.getTaskSession(sessionId);
        return (
          session.state === "STARTING" &&
          typeof session.metadata?.agent_start_attempt_id === "string" &&
          Boolean(session.metadata.agent_start_attempt_id)
        );
      },
      { timeout: 45_000, message: "Profile B did not expose its real active start attempt" },
    )
    .toBe(true);
  const session = (await apiClient.getTaskSession(sessionId)).session;
  return { sessionId, attemptId: String(session.metadata?.agent_start_attempt_id ?? "") };
}

async function waitForStoredSummary(page: Page, sessionId: string, attemptId: string) {
  await page.waitForFunction(
    ({ id, launchAttemptId }) => {
      const store = (
        window as Window & {
          __KANDEV_E2E_STORE__?: {
            getState: () => {
              taskSessions: { items: Record<string, { recovery_summary?: RecoverySummary }> };
            };
          };
        }
      ).__KANDEV_E2E_STORE__;
      return (
        store?.getState().taskSessions.items[id]?.recovery_summary?.launch_attempt_id ===
        launchAttemptId
      );
    },
    { id: sessionId, launchAttemptId: attemptId },
  );
}

function makeStaleSummary(taskId: string, sessionId: string, revision: number) {
  return recoverySummary(taskId, sessionId, {
    revision,
    connection: "stopped",
    history_integrity: "unverified",
    turn_disposition: "stopped",
    safe_action: "resume",
    launch_attempt_id: "previous-launch",
  });
}

async function assertNoRecoveryAdvice(session: SessionPage) {
  const chat = session.activeChat();
  await expect(chat.getByTestId("remote-continuity-warning")).toHaveCount(0);
  await expect(chat.getByTestId("remote-continuity-details")).toHaveCount(0);
  await expect(chat.getByTestId("remote-continuity-resume")).toHaveCount(0);
  await expect(chat.getByTestId("remote-continuity-start-fresh")).toHaveCount(0);
  await expect(chat.getByTestId("recovery-resume-button")).toHaveCount(0);
  await expect(chat.getByText("Resuming session", { exact: true })).toHaveCount(0);
}

function assertNoFirstStartRecoveryAdvice(
  observations: Awaited<ReturnType<typeof readRecoveryObservations>>,
  sessionId: string,
) {
  const startupPhases = new Set([
    "before-first-send",
    "during-startup",
    "startup-after-reload",
    "startup-after-reload-summary",
    "attached-pending-summary",
  ]);
  const recorded = observations.filter(
    (observation) =>
      observation.targetSessionId === sessionId && startupPhases.has(observation.phase),
  );
  expect(recorded.map((observation) => observation.phase)).toEqual(
    expect.arrayContaining([...startupPhases]),
  );
  for (const observation of recorded) {
    expect(observation.items).toEqual(
      expect.not.arrayContaining([
        expect.objectContaining({ testId: "remote-continuity-warning" }),
        expect.objectContaining({ testId: "remote-continuity-details" }),
        expect.objectContaining({ testId: "remote-continuity-resume" }),
        expect.objectContaining({ testId: "remote-continuity-start-fresh" }),
        expect.objectContaining({ testId: "recovery-resume-button" }),
        expect.objectContaining({ testId: "remote-continuity-summary", history: "unverified" }),
      ]),
    );
    const recoveryCard = observation.items.find((item) => item.testId === "session-recovery-card");
    expect(recoveryCard?.text ?? "").not.toContain("Resuming session");
  }
}

async function selectWorkflowSession(
  page: Page,
  session: SessionPage,
  sessionId: string,
  mobile: boolean,
  expectPrimary = false,
) {
  if (mobile) {
    await openPhoneTaskContext(page);
    const row = page.getByTestId(`mobile-session-row-${sessionId}`);
    await expect(row).toBeVisible();
    if (expectPrimary) await expect(row.locator(".tabler-icon-star")).toBeVisible();
    await row.tap();
  } else {
    const tab = session.sessionTabBySessionId(sessionId);
    await expect(tab).toBeVisible({ timeout: 30_000 });
    if (expectPrimary) await expect(session.primaryStarInSessionTab(sessionId)).toBeVisible();
    await tab.click();
  }
  await expect(session.activeChat()).toHaveAttribute("data-session-id", sessionId);
}

async function sendHealthyProfileASummary(
  page: Page,
  taskId: string,
  sessionId: string,
  notify: (summary: RecoverySummary) => void,
) {
  const summary = recoverySummary(taskId, sessionId);
  notify(summary);
  await page.waitForFunction((id) => {
    const store = (
      window as Window & {
        __KANDEV_E2E_STORE__?: {
          getState: () => {
            taskSessions: { items: Record<string, { recovery_summary?: RecoverySummary }> };
          };
        };
      }
    ).__KANDEV_E2E_STORE__;
    return (
      store?.getState().taskSessions.items[id]?.recovery_summary?.history_integrity === "verified"
    );
  }, sessionId);
}

async function switchTabsAndAssertAOwnsItsFacts(
  page: Page,
  session: SessionPage,
  profileASessionId: string,
  profileBSessionId: string,
  mobile: boolean,
) {
  await selectWorkflowSession(page, session, profileASessionId, mobile);
  await markRecoveryObservation(page, profileASessionId, "startup-after-tab-switch");
  const aSummary = await page.evaluate((id) => {
    const store = (
      window as Window & {
        __KANDEV_E2E_STORE__?: {
          getState: () => {
            taskSessions: { items: Record<string, { recovery_summary?: RecoverySummary }> };
          };
        };
      }
    ).__KANDEV_E2E_STORE__;
    return store?.getState().taskSessions.items[id]?.recovery_summary;
  }, profileASessionId);
  expect(aSummary).toMatchObject({ connection: "connected", history_integrity: "verified" });
  await selectWorkflowSession(page, session, profileBSessionId, mobile, true);
  await markRecoveryObservation(page, profileBSessionId, "startup-after-tab-switch");
  await assertNoRecoveryAdvice(session);
}

async function reloadDuringWorkflowStart({
  page,
  session,
  apiClient,
  fixture,
  profileBSessionId,
  activeAttemptId,
  notify,
  mobile,
}: {
  page: Page;
  session: SessionPage;
  apiClient: ApiClient;
  fixture: WorkflowStartFixture;
  profileBSessionId: string;
  activeAttemptId: string;
  mobile: boolean;
  notify: {
    clear: () => void;
    wait: () => Promise<void>;
    notify: (summary: RecoverySummary) => void;
  };
}) {
  notify.clear();
  await page.reload();
  await session.waitForLoad();
  await notify.wait();
  await selectWorkflowSession(page, session, profileBSessionId, mobile, true);
  await markRecoveryObservation(page, profileBSessionId, "startup-after-reload");
  const current = (await apiClient.getTaskSession(profileBSessionId)).session;
  expect(current.state).toBe("STARTING");
  expect(current.metadata?.agent_start_attempt_id).toBe(activeAttemptId);
  const stale = makeStaleSummary(fixture.taskId, profileBSessionId, Date.now());
  notify.notify(stale);
  await waitForStoredSummary(page, profileBSessionId, "previous-launch");
  await markRecoveryObservation(page, profileBSessionId, "startup-after-reload-summary");
  await assertNoRecoveryAdvice(session);
  await expect(session.activeChat().getByTestId("chat-input-editor")).toBeEnabled();
}

async function captureFirstWorkflowAttachment({
  page,
  apiClient,
  session,
  profileBSessionId,
  testInfo,
  fixture,
  prCapture,
}: {
  page: Page;
  apiClient: ApiClient;
  session: SessionPage;
  profileBSessionId: string;
  testInfo: TestInfo;
  fixture: WorkflowStartFixture;
  prCapture: PrAssetCapture;
}) {
  await expect
    .poll(async () => (await apiClient.getTaskSession(profileBSessionId)).session.state, {
      timeout: 45_000,
      message: "Profile B did not reach the attached state before its first response",
    })
    .toBe("RUNNING");
  await markRecoveryObservation(page, profileBSessionId, "attached-pending-summary");
  await assertNoRecoveryAdvice(session);
  await expect(session.activeChat().getByTestId("chat-input-editor")).toBeEnabled();
  await expect
    .poll(
      () => readMockACPTrace(fixture.tracePath).filter((event) => event.event === "prompt").length,
      {
        timeout: 20_000,
        message: "the workflow startup should deliver exactly one step prompt after attachment",
      },
    )
    .toBe(1);
  const trace = readMockACPTrace(fixture.tracePath);
  expect(trace.filter((event) => event.event === "initialize")).toHaveLength(1);
  expect(trace.filter((event) => event.event === "session_new")).toHaveLength(1);
  const prompts = trace.filter((event) => event.event === "prompt");
  expect(prompts).toHaveLength(1);
  expect(prompts[0]?.prompt).toContain("/slow 8s");
  await prCapture.screenshot(`remote-workflow-success-${testInfo.project.name}-attached`, {
    caption: "Profile B is attached while its delayed first response is still in progress.",
  });
}

async function exerciseControlledSpritesUpload({
  page,
  apiClient,
  backend,
  session,
  upload,
  taskId,
  sessionId,
  notify,
  testInfo,
  prCapture,
  outcome,
}: {
  page: Page;
  apiClient: ApiClient;
  backend: BackendContext;
  session: SessionPage;
  upload: ControlledSpritesUpload;
  taskId: string;
  sessionId: string;
  notify: RecoverySummaryNotifier;
  testInfo: TestInfo;
  prCapture: PrAssetCapture;
  outcome: ControlledSpritesUploadOutcome;
}) {
  const request = await upload.waitForRequest(sessionId);
  expect(request).toMatchObject({
    task_id: taskId,
    session_id: sessionId,
    executor_type: "local",
    path: "/usr/local/bin/agentctl",
    mode: "0755",
  });
  expect(request.task_title).toContain("E2E Sprite upload");
  expect(request.content_bytes).toBeGreaterThan(0);
  expect(request.content_sha256).toMatch(/^[a-f0-9]{64}$/);

  const panel = session.activeChat().getByTestId("prepare-progress-panel");
  await expect(panel).toBeVisible();
  await expect(panel).toHaveAttribute("data-status", "preparing");
  await expect(panel).toContainText("Uploading agent controller");
  const duringUpload = (await apiClient.getTaskSession(sessionId)).session;
  expect(duringUpload.state).toBe("CREATED");
  expect(duringUpload.metadata?.agent_start_attempt_id ?? "").toBe("");
  const database = new DatabaseSync(path.join(backend.tmpDir, "kandev.db"));
  try {
    database.exec("PRAGMA busy_timeout = 10000");
    expect(
      database.prepare("SELECT id FROM executors_running WHERE session_id = ?").get(sessionId),
    ).toBeUndefined();
  } finally {
    database.close();
  }
  await markRecoveryObservation(page, sessionId, "during-preparation");
  await assertNoRecoveryAdvice(session);

  const staleRevision = Math.max(Date.now(), duringUpload.recovery_summary?.revision ?? 0) + 1;
  notify.notify(makeStaleSummary(taskId, sessionId, staleRevision));
  await waitForStoredSummary(page, sessionId, "previous-launch");
  await assertNoRecoveryAdvice(session);
  await prCapture.screenshot(
    `remote-first-start-upload-${outcome}-${testInfo.project.name}-uploading`,
    {
      caption:
        "The real filesystem upload is held while startup progress remains visible without recovery advice.",
    },
  );

  notify.clear();
  await page.reload();
  await session.waitForLoad();
  await notify.wait();
  await expect(session.activeChat()).toHaveAttribute("data-session-id", sessionId);
  const afterReload = (await apiClient.getTaskSession(sessionId)).session;
  expect(afterReload.state).toBe("CREATED");
  expect(afterReload.metadata?.agent_start_attempt_id ?? "").toBe("");
  await markRecoveryObservation(page, sessionId, "preparation-after-reload");
  await assertNoRecoveryAdvice(session);
  notify.notify(makeStaleSummary(taskId, sessionId, staleRevision + 1));
  await waitForStoredSummary(page, sessionId, "previous-launch");
  await markRecoveryObservation(page, sessionId, "preparation-after-reload-summary");
  await assertNoRecoveryAdvice(session);

  upload.release(sessionId, outcome);
  const result = await upload.waitForResult(sessionId);
  expect(result.http_status).toBe(outcome === "success" ? 201 : 400);
  await testInfo.attach(`controlled-sprites-upload-${outcome}-request.json`, {
    body: Buffer.from(JSON.stringify(request, null, 2)),
    contentType: "application/json",
  });
  await testInfo.attach(`controlled-sprites-upload-${outcome}-result.json`, {
    body: Buffer.from(JSON.stringify(result, null, 2)),
    contentType: "application/json",
  });
  if (outcome === "success") {
    const exec = await upload.waitForExec(sessionId);
    expect(exec.command).toEqual(["test", "-x", "/usr/local/bin/agentctl"]);
    expect(exec.exit_code).toBe(0);
    await testInfo.attach("controlled-sprites-upload-success-executable-check.json", {
      body: Buffer.from(JSON.stringify(exec, null, 2)),
      contentType: "application/json",
    });
  }
}

async function verifyFailedControlledSpritesUpload({
  apiClient,
  page,
  session,
  sessionId,
  tracePath,
  testInfo,
  prCapture,
}: {
  apiClient: ApiClient;
  page: Page;
  session: SessionPage;
  sessionId: string;
  tracePath: string;
  testInfo: TestInfo;
  prCapture: PrAssetCapture;
}) {
  await expect
    .poll(async () => (await apiClient.getTaskSession(sessionId)).session.state, {
      timeout: 60_000,
      message: "the terminal agentctl upload failure should settle the first launch",
    })
    .toBe("FAILED");
  const failed = (await apiClient.getTaskSession(sessionId)).session;
  expect(failed.error_message ?? "").toContain("fixture upload denied");
  expect(failed.metadata?.agent_start_attempt_id ?? "").toBe("");
  expect(failed.agent_execution_id ?? "").toBe("");
  expect(failed.session_recovery_blocks ?? []).toEqual([]);

  const panel = session.activeChat().getByTestId("prepare-progress-panel");
  await expect(panel).toHaveAttribute("data-status", "failed");
  await expect(panel).toContainText("Environment setup failed");
  await panel.getByRole("button", { name: "Show preparation details" }).click();
  await expect(panel).toContainText("fixture upload denied");
  await assertNoRecoveryAdvice(session);
  const recoveryCard = session.activeChat().getByTestId("session-recovery-card");
  await expect(recoveryCard).toBeVisible();
  await expect(recoveryCard).toHaveAttribute("data-recovering", "false");
  await expect(recoveryCard.getByTestId("recovery-resume-button")).toHaveCount(0);
  await checkRecoveryNoticeAction(page, recoveryCard, "recovery-fresh-button", (action) =>
    expect(action).toBeEnabled(),
  );
  const trace = readMockACPTrace(tracePath);
  expect(trace.filter((event) => event.event === "initialize")).toHaveLength(0);
  expect(trace.filter((event) => event.event === "session_new")).toHaveLength(0);
  expect(trace.filter((event) => event.event === "prompt")).toHaveLength(0);
  await page.reload();
  await session.waitForLoad();
  await expect(session.activeChat()).toHaveAttribute("data-session-id", sessionId);
  await expect(session.activeChat().getByTestId("prepare-progress-panel")).toHaveAttribute(
    "data-status",
    "failed",
  );
  const reloadedPanel = session.activeChat().getByTestId("prepare-progress-panel");
  await expect(reloadedPanel).toContainText("Environment setup failed");
  await reloadedPanel.getByRole("button", { name: "Show preparation details" }).click();
  await expect(reloadedPanel).toContainText("fixture upload denied");
  await assertNoRecoveryAdvice(session);
  const reloadedRecoveryCard = session.activeChat().getByTestId("session-recovery-card");
  await expect(reloadedRecoveryCard).toHaveAttribute("data-recovering", "false");
  await expect(reloadedRecoveryCard.getByTestId("recovery-resume-button")).toHaveCount(0);
  await checkRecoveryNoticeAction(page, reloadedRecoveryCard, "recovery-fresh-button", (action) =>
    expect(action).toBeEnabled(),
  );
  await testInfo.attach("controlled-sprites-upload-failure-session.json", {
    body: Buffer.from(
      JSON.stringify(
        {
          expectedAttemptId: null,
          session: {
            id: failed.id,
            taskId: failed.task_id,
            state: failed.state,
            errorMessage: failed.error_message,
            startAttemptId: failed.metadata?.agent_start_attempt_id ?? null,
            agentExecutionId: failed.agent_execution_id ?? null,
            recoveryBlocks: failed.session_recovery_blocks ?? [],
          },
        },
        null,
        2,
      ),
    ),
    contentType: "application/json",
  });
  await prCapture.screenshot(`remote-first-start-upload-failure-${testInfo.project.name}-failed`, {
    caption:
      "The real filesystem PUT failure is visible with valid fresh-start recovery and no stale Resume state.",
  });
}

function assertNoRunningExecution(backend: BackendContext, sessionId: string) {
  const database = new DatabaseSync(path.join(backend.tmpDir, "kandev.db"));
  try {
    database.exec("PRAGMA busy_timeout = 10000");
    expect(
      database.prepare("SELECT id FROM executors_running WHERE session_id = ?").get(sessionId),
    ).toBeUndefined();
  } finally {
    database.close();
  }
}

function assertPreparedExecution(
  backend: BackendContext,
  sessionId: string,
  taskId: string,
  agentExecutionId: string,
) {
  const database = new DatabaseSync(path.join(backend.tmpDir, "kandev.db"));
  try {
    database.exec("PRAGMA busy_timeout = 10000");
    const row = database
      .prepare(
        "SELECT id, task_id, agent_execution_id, status FROM executors_running WHERE session_id = ?",
      )
      .get(sessionId);
    expect(row).toMatchObject({
      id: sessionId,
      task_id: taskId,
      agent_execution_id: agentExecutionId,
      status: "prepared",
    });
  } finally {
    database.close();
  }
}

async function verifySuccessfulWorkflowStart({
  page,
  apiClient,
  session,
  fixture,
  profileASessionId,
  profileBSessionId,
  sharedEnvironmentId,
  activeAttemptId,
  notify,
  mobile,
}: {
  page: Page;
  apiClient: ApiClient;
  session: SessionPage;
  fixture: WorkflowStartFixture;
  profileASessionId: string;
  profileBSessionId: string;
  sharedEnvironmentId: string;
  activeAttemptId: string;
  notify: RecoverySummaryNotifier;
  mobile: boolean;
}) {
  await expect
    .poll(async () => (await apiClient.getTaskSession(profileBSessionId)).session.state, {
      timeout: 60_000,
      message: "the delayed Profile B session did not finish its first prompt",
    })
    .toBe("WAITING_FOR_INPUT");
  await session.expectChatResponseVisible("Slow response complete after 8s.", 0, {
    timeout: 30_000,
  });
  const trace = readMockACPTrace(fixture.tracePath);
  expect(trace.filter((event) => event.event === "initialize")).toHaveLength(1);
  expect(trace.filter((event) => event.event === "session_new")).toHaveLength(1);
  const prompts = trace.filter((event) => event.event === "prompt");
  expect(prompts).toHaveLength(1);
  expect(prompts[0]?.prompt).toContain("/slow 8s");
  const healthyRevision = Date.now();
  notify.notify(
    recoverySummary(fixture.taskId, profileBSessionId, {
      revision: healthyRevision,
      launch_attempt_id: activeAttemptId,
      connection: "connected",
      history_integrity: "verified",
      turn_disposition: "completed",
      safe_action: "none",
    }),
  );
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
      const summary = store?.getState().taskSessions.items[id]?.recovery_summary;
      return summary?.revision === revision && summary.connection === "connected";
    },
    { id: profileBSessionId, revision: healthyRevision },
  );
  await selectWorkflowSession(page, session, profileBSessionId, mobile, true);
  await expect(session.activeChat().getByTestId("remote-continuity-warning")).toHaveCount(0);
  await expect(session.activeChat().getByTestId("remote-continuity-resume")).toHaveCount(0);
  await expect(session.activeChat().getByText("Slow response complete after 8s.")).toBeVisible();
  const sessions = await pollWorkflowTaskSessions(apiClient, fixture.taskId, 2);
  expect(sessions.find((item) => item.id === profileBSessionId)).toMatchObject({
    agent_profile_id: fixture.profileBId,
    is_primary: true,
    task_environment_id: sharedEnvironmentId,
  });
  expect(sessions.find((item) => item.id === profileASessionId)).toMatchObject({
    agent_profile_id: fixture.profileAId,
    task_environment_id: sharedEnvironmentId,
  });
}

async function verifyFailedWorkflowStart({
  page,
  session,
  apiClient,
  fixture,
  profileBSessionId,
  activeAttemptId,
  mobile,
  testInfo,
}: {
  page: Page;
  session: SessionPage;
  apiClient: ApiClient;
  fixture: WorkflowStartFixture;
  profileBSessionId: string;
  activeAttemptId: string;
  mobile: boolean;
  testInfo: TestInfo;
}) {
  await expect
    .poll(async () => (await apiClient.getTaskSession(profileBSessionId)).session.state, {
      timeout: 60_000,
      message: "the configured ACP initialization failure did not reach the session",
    })
    .toBe("FAILED");
  await page.reload();
  await session.waitForLoad();
  await selectWorkflowSession(page, session, profileBSessionId, mobile);
  const failedSession = (await apiClient.getTaskSession(profileBSessionId)).session;
  expect(failedSession.error_message ?? "").toContain("could not start");
  expect(failedSession.metadata?.agent_start_attempt_id).toBe(activeAttemptId);
  expect(failedSession.session_recovery_blocks ?? []).toEqual([]);
  expect(failedSession.metadata?.agent_delivery_recovery).toBeUndefined();
  const recoveryCard = session.activeChat().getByTestId("session-recovery-card");
  await expect(recoveryCard).toBeVisible({ timeout: 30_000 });
  await expect(recoveryCard).toContainText("could not start");
  await expect(recoveryCard).toHaveAttribute("data-recovering", "false");
  await expect(recoveryCard.getByText("Resuming session", { exact: true })).toHaveCount(0);
  await expect(recoveryCard.getByTestId("recovery-resume-button")).toHaveCount(0);
  await checkRecoveryNoticeAction(page, recoveryCard, "recovery-fresh-button", (action) =>
    expect(action).toBeEnabled(),
  );
  await checkRecoveryNoticeAction(
    page,
    recoveryCard,
    "recovery-restore-workspace-button",
    (action) => expect(action).toBeEnabled(),
  );
  await testInfo.attach("workflow-agent-start-failure-session.json", {
    body: Buffer.from(
      JSON.stringify(
        {
          expectedAttemptId: activeAttemptId,
          session: {
            id: failedSession.id,
            taskId: failedSession.task_id,
            state: failedSession.state,
            errorMessage: failedSession.error_message,
            startAttemptId: failedSession.metadata?.agent_start_attempt_id ?? null,
            executionId: failedSession.agent_execution_id,
            deliveryRecovery: failedSession.metadata?.agent_delivery_recovery ?? null,
            recoveryBlocks: failedSession.session_recovery_blocks ?? [],
          },
        },
        null,
        2,
      ),
    ),
    contentType: "application/json",
  });
  const trace = readMockACPTrace(fixture.tracePath);
  expect(trace.filter((event) => event.event === "initialize")).toHaveLength(1);
  expect(trace.filter((event) => event.event === "session_new")).toHaveLength(0);
  expect(trace.filter((event) => event.event === "prompt")).toHaveLength(0);
}

async function attachWorkflowEvidence(
  page: Page,
  testInfo: TestInfo,
  tracePath: string,
  mode: string,
) {
  try {
    const observations = await readRecoveryObservations(page);
    await testInfo.attach(`remote-continuity-${mode}-dom-mutations`, {
      body: Buffer.from(JSON.stringify(observations, null, 2)),
      contentType: "application/json",
    });
  } catch {
    await testInfo.attach(`remote-continuity-${mode}-dom-mutations`, {
      body: Buffer.from("[]"),
      contentType: "application/json",
    });
  }
  if (fs.existsSync(tracePath)) {
    await testInfo.attach(`remote-continuity-${mode}-mock-acp-trace`, {
      path: tracePath,
      contentType: "application/x-ndjson",
    });
  }
}

export async function workflowAgentStartContinuityScenario({
  page,
  apiClient,
  seedData,
  testInfo,
  prCapture,
  expectFailure,
}: ScenarioOptions) {
  const mode = expectFailure ? "failure" : "success";
  const mobile = testInfo.project.name === "mobile-chrome";
  await installRecoveryObservation(page);
  const fixture = await createWorkflowStartFixture(apiClient, seedData, testInfo, expectFailure);
  const notify = await makeNotifier(page);
  const session = new SessionPage(page);
  await page.goto(fixture.taskPath);
  await session.waitForLoad();
  const profileASessionId = await waitForWorkflowProfileSession(
    apiClient,
    fixture.taskId,
    fixture.profileAId,
  );
  const environmentId = (await apiClient.getTaskSession(profileASessionId)).session
    .task_environment_id;
  expect(environmentId).toBeTruthy();
  await expect(session.activeChat()).toHaveAttribute("data-session-id", profileASessionId);
  if (!mobile) await expect(session.sessionTabBySessionId(profileASessionId)).toBeVisible();
  await session.composerReady();
  await markRecoveryObservation(page, profileASessionId, "before-move");
  await notify.wait();
  await sendHealthyProfileASummary(page, fixture.taskId, profileASessionId, notify.notify);
  await prCapture.screenshot(`remote-workflow-${mode}-${testInfo.project.name}-before-move`, {
    caption: "Profile A is ready before the manual workflow move.",
  });

  await session.moveToWorkflowStep(fixture.stepB);
  const { sessionId: profileBSessionId, attemptId } = await waitForWorkflowStartAttempt(
    apiClient,
    fixture.taskId,
    fixture.profileBId,
  );
  await expect
    .poll(async () => {
      const current = (await apiClient.getTaskSession(profileBSessionId)).session;
      return current.is_primary && current.task_environment_id === environmentId;
    })
    .toBe(true);
  await selectWorkflowSession(page, session, profileBSessionId, mobile, true);
  await markRecoveryObservation(page, profileBSessionId, "during-startup");
  await expect(session.activeChat().getByTestId("chat-input-editor")).toBeVisible();
  await expect(session.activeChat().getByTestId("chat-input-editor")).toBeEnabled();
  await assertNoRecoveryAdvice(session);
  await prCapture.screenshot(`remote-workflow-${mode}-${testInfo.project.name}-starting`, {
    caption: "Profile B remains in real STARTING state without stale recovery advice.",
  });

  try {
    if (expectFailure) {
      await verifyFailedWorkflowStart({
        page,
        session,
        apiClient,
        fixture,
        profileBSessionId,
        activeAttemptId: attemptId,
        mobile,
        testInfo,
      });
      await prCapture.screenshot(`remote-workflow-${mode}-${testInfo.project.name}-failed`, {
        caption: "The actual ACP initialization error is visible on failed Profile B.",
      });
    } else {
      const current = (await apiClient.getTaskSession(profileBSessionId)).session.recovery_summary;
      const staleRevision = Math.max(Date.now(), current?.revision ?? 0) + 1;
      notify.notify(makeStaleSummary(fixture.taskId, profileBSessionId, staleRevision));
      await waitForStoredSummary(page, profileBSessionId, "previous-launch");
      await assertNoRecoveryAdvice(session);
      await switchTabsAndAssertAOwnsItsFacts(
        page,
        session,
        profileASessionId,
        profileBSessionId,
        mobile,
      );
      await reloadDuringWorkflowStart({
        page,
        session,
        apiClient,
        fixture,
        profileBSessionId,
        activeAttemptId: attemptId,
        notify,
        mobile,
      });
      await prCapture.screenshot(`remote-workflow-${mode}-${testInfo.project.name}-reloaded`, {
        caption: "Reload preserves B's active attempt and suppresses stale Resume advice.",
      });
      // Keep the handshake pending through tab switches and the full page reload.
      fs.writeFileSync(testInfo.outputPath("initialize.release"), "ready");
      await captureFirstWorkflowAttachment({
        page,
        apiClient,
        session,
        profileBSessionId,
        testInfo,
        fixture,
        prCapture,
      });
      await verifySuccessfulWorkflowStart({
        page,
        apiClient,
        session,
        fixture,
        profileASessionId,
        profileBSessionId,
        sharedEnvironmentId: environmentId,
        activeAttemptId: attemptId,
        notify,
        mobile,
      });
      assertNoTransientRecoveryAdvice(await readRecoveryObservations(page), profileBSessionId);
      await markRecoveryObservation(page, profileBSessionId, "attached");
      await prCapture.screenshot(`remote-workflow-${mode}-${testInfo.project.name}-first-receipt`, {
        caption: "Profile B's single workflow prompt returned its first completed response.",
      });
    }
  } finally {
    await attachWorkflowEvidence(page, testInfo, fixture.tracePath, mode);
  }
}

async function assertFailedFirstStartCard(card: Locator) {
  await expect(card).toHaveCount(1);
  await expect(card).toBeVisible({ timeout: 30_000 });
  await expect(card).toContainText("could not start");
  await expect(card).toHaveAttribute("data-recovering", "false");
  await expect(card.getByText("Resuming session", { exact: true })).toHaveCount(0);
  await expect(card.getByTestId("recovery-resume-button")).toHaveCount(0);
  await checkRecoveryNoticeAction(card.page(), card, "recovery-fresh-button", (action) =>
    expect(action).toHaveCount(1),
  );
  await checkRecoveryNoticeAction(card.page(), card, "recovery-fresh-button", (action) =>
    expect(action).toBeEnabled(),
  );
  await checkRecoveryNoticeAction(
    card.page(),
    card,
    "recovery-restore-workspace-button",
    (action) => expect(action).toHaveCount(1),
  );
  await checkRecoveryNoticeAction(
    card.page(),
    card,
    "recovery-restore-workspace-button",
    (action) => expect(action).toBeEnabled(),
  );
}

async function assertPersistedBootstrapFailureTurn(
  apiClient: ApiClient,
  session: SessionPage,
  sessionId: string,
) {
  await expect
    .poll(
      async () => {
        const [{ messages }, { turns }] = await Promise.all([
          apiClient.listSessionMessages(sessionId),
          apiClient.listSessionTurns(sessionId),
        ]);
        const prompt = messages.find(
          (message) => message.author_type === "user" && message.content.includes("/slow 8s"),
        );
        const turn = turns.find((item) => item.id === prompt?.turn_id);
        return Boolean(
          prompt?.turn_id &&
          turn?.completed_at &&
          turn.metadata?.error_terminated === true &&
          turn.metadata?.reply_outcome === "none" &&
          messages.some(
            (message) =>
              message.turn_id === prompt.turn_id &&
              message.type === "status" &&
              message.content.includes("Agent startup failed:"),
          ),
        );
      },
      {
        timeout: 30_000,
        message: "bootstrap status and error-terminated turn should settle together",
      },
    )
    .toBe(true);
  const [{ messages }, { turns }] = await Promise.all([
    apiClient.listSessionMessages(sessionId),
    apiClient.listSessionTurns(sessionId),
  ]);
  const prompts = messages.filter(
    (message) => message.author_type === "user" && message.content.includes("/slow 8s"),
  );
  expect(prompts).toHaveLength(1);
  const prompt = prompts[0]!;
  expect(prompt.turn_id).toBeTruthy();
  const turn = turns.find((item) => item.id === prompt.turn_id);
  expect(turn?.completed_at).toBeTruthy();
  expect(turn?.metadata).toMatchObject({ error_terminated: true, reply_outcome: "none" });
  const statuses = messages.filter(
    (message) => message.type === "status" && message.content.includes("Agent startup failed:"),
  );
  expect(statuses).toHaveLength(1);
  expect(statuses[0]?.turn_id).toBe(prompt.turn_id);
  await expect(
    session.activeChat().getByText("The agent finished without a reply.", { exact: true }),
  ).toHaveCount(0);
}

async function verifyFailedFirstStart({
  apiClient,
  attemptId,
  page,
  prCapture,
  session,
  sessionId,
  testInfo,
  tracePath,
}: {
  apiClient: ApiClient;
  attemptId: string;
  page: Page;
  prCapture: PrAssetCapture;
  session: SessionPage;
  sessionId: string;
  testInfo: TestInfo;
  tracePath: string;
}) {
  await expect
    .poll(async () => (await apiClient.getTaskSession(sessionId)).session.state, {
      timeout: 60_000,
      message: "the configured first-start initialization failure should settle",
    })
    .toBe("FAILED");
  const failed = (await apiClient.getTaskSession(sessionId)).session;
  expect(failed.error_message ?? "").toContain("could not start");
  expect(failed.metadata?.agent_start_attempt_id).toBe(attemptId);
  expect(failed.session_recovery_blocks ?? []).toHaveLength(0);
  const lastAgentError = failed.metadata?.last_agent_error as Record<string, unknown> | undefined;
  expect(lastAgentError).toMatchObject({ phase: "bootstrap" });
  expect(lastAgentError?.stamp).toBeTruthy();
  await assertFailedFirstStartCard(session.activeChat().getByTestId("session-recovery-card"));
  await assertPersistedBootstrapFailureTurn(apiClient, session, sessionId);

  await page.reload();
  await session.waitForLoad();
  await expect(session.activeChat()).toHaveAttribute("data-session-id", sessionId);
  await assertFailedFirstStartCard(session.activeChat().getByTestId("session-recovery-card"));
  await assertPersistedBootstrapFailureTurn(apiClient, session, sessionId);

  const trace = readMockACPTrace(tracePath);
  expect(trace.filter((event) => event.event === "initialize")).toHaveLength(1);
  expect(trace.filter((event) => event.event === "session_new")).toHaveLength(0);
  expect(trace.filter((event) => event.event === "prompt")).toHaveLength(0);
  await prCapture.screenshot(`remote-first-start-failure-${testInfo.project.name}-failed`, {
    caption:
      "The first controller initialization failure is visible and the valid recovery actions remain enabled.",
  });
}

function firstStartMode(
  expectFailure: boolean,
  uploadOutcome?: ControlledSpritesUploadOutcome,
): string {
  if (uploadOutcome) return `upload-${uploadOutcome}`;
  return expectFailure ? "failure" : "success";
}

async function configureFirstStartProfile(
  apiClient: ApiClient,
  profileId: string,
  tracePath: string,
  expectFailure: boolean,
) {
  const envVars = [
    { key: "E2E_MOCK_AGENT_ACP_TRACE_FILE", value: tracePath },
    { key: "E2E_MOCK_AGENT_INITIALIZE_DELAY", value: "20s" },
  ];
  if (expectFailure) envVars.push({ key: "E2E_MOCK_AGENT_FAIL_INITIALIZE", value: "true" });
  await apiClient.updateAgentProfile(profileId, {
    model: "mock-slow",
    auto_fallback: false,
    require_exact_model: true,
    env_vars: envVars,
  });
}

async function createUploadWorkflow(
  apiClient: ApiClient,
  workspaceId: string,
  outcome: ControlledSpritesUploadOutcome,
  suffix: string,
) {
  const workflow = await apiClient.createWorkflow(
    workspaceId,
    `Sprite upload ${outcome} ${suffix}`,
  );
  const step = await apiClient.createWorkflowStep(workflow.id, "Waiting", 0, {
    is_start_step: true,
  });
  return { workflowId: workflow.id, stepId: step.id };
}

async function createFirstStartTask(options: {
  apiClient: ApiClient;
  seedData: SeedData;
  profileId: string;
  mode: string;
  suffix: string;
  uploadOutcome?: ControlledSpritesUploadOutcome;
  uploadWorkflow?: { workflowId: string; stepId: string };
}) {
  const { apiClient, seedData, profileId, mode, suffix, uploadOutcome, uploadWorkflow } = options;
  return apiClient.createTask(
    seedData.workspaceId,
    uploadOutcome
      ? `E2E Sprite upload ${uploadOutcome} ${suffix}`
      : `Remote first start ${mode} ${suffix}`,
    {
      agent_profile_id: profileId,
      workflow_id: uploadWorkflow?.workflowId ?? seedData.workflowId,
      workflow_step_id: uploadWorkflow?.stepId ?? seedData.startStepId,
      repository_ids: [seedData.repositoryId],
      ...(!uploadOutcome ? { prepare_session: true } : {}),
    },
  );
}

async function assertUnstartedFirstStartSession(
  apiClient: ApiClient,
  sessionId: string,
  uploadOutcome?: ControlledSpritesUploadOutcome,
) {
  if (!uploadOutcome && !sessionId) {
    throw new Error("prepared first-start task did not return a session ID");
  }
  if (!uploadOutcome) {
    await expect
      .poll(async () => (await apiClient.getTaskSession(sessionId)).session.state, {
        timeout: 30_000,
        message: "a prepared first-start session should remain unstarted",
      })
      .toBe("CREATED");
  }
}

async function resolveCreatedUploadSession(
  apiClient: ApiClient,
  taskId: string,
  profileId: string,
): Promise<string> {
  let sessionId = "";
  await expect
    .poll(
      async () => {
        const { sessions } = await apiClient.listTaskSessions(taskId);
        const created = sessions.find((candidate) => candidate.agent_profile_id === profileId);
        sessionId = created?.id ?? "";
        return created?.state ?? "";
      },
      {
        timeout: 30_000,
        message: "opening the task should prepare one CREATED session in the no-auto-start step",
      },
    )
    .toBe("CREATED");
  return sessionId;
}

async function assertPreparedFirstStartSession(options: {
  apiClient: ApiClient;
  backend: BackendContext;
  sessionId: string;
  taskId: string;
  uploadOutcome?: ControlledSpritesUploadOutcome;
}) {
  const { apiClient, backend, sessionId, taskId, uploadOutcome } = options;
  if (!sessionId) throw new Error("first-start session did not load on the task page");
  const session = (await apiClient.getTaskSession(sessionId)).session;
  expect(session.state).toBe("CREATED");
  expect(session.metadata?.agent_start_attempt_id ?? "").toBe("");
  if (uploadOutcome) {
    assertNoRunningExecution(backend, sessionId);
    return;
  }
  expect(session.agent_execution_id).toBeTruthy();
  assertPreparedExecution(backend, sessionId, taskId, session.agent_execution_id ?? "");
}

async function runControlledUploadFlow(options: ControlledUploadFlowOptions): Promise<boolean> {
  const { upload, outcome } = options;
  if (!upload || !outcome) return false;
  await markRecoveryObservation(options.page, options.sessionId, "during-preparation");
  await assertNoRecoveryAdvice(options.session);
  await upload.waitForRequest(options.sessionId);
  await exerciseControlledSpritesUpload({
    page: options.page,
    apiClient: options.apiClient,
    backend: options.backend,
    session: options.session,
    upload,
    taskId: options.taskId,
    sessionId: options.sessionId,
    notify: options.notify,
    testInfo: options.testInfo,
    prCapture: options.prCapture,
    outcome,
  });
  if (outcome !== "failure") return false;
  await verifyFailedControlledSpritesUpload({
    apiClient: options.apiClient,
    page: options.page,
    session: options.session,
    sessionId: options.sessionId,
    tracePath: options.tracePath,
    testInfo: options.testInfo,
    prCapture: options.prCapture,
  });
  return true;
}

async function completeFirstStartSuccess(options: FirstStartPromptOptions & { attemptId: string }) {
  const {
    apiClient,
    page,
    prCapture,
    session,
    sessionId,
    taskId,
    testInfo,
    tracePath,
    notify,
    mode,
  } = options;
  notify.clear();
  await page.reload();
  await session.waitForLoad();
  await notify.wait();
  await expect(session.activeChat()).toHaveAttribute("data-session-id", sessionId);
  await markRecoveryObservation(page, sessionId, "startup-after-reload");
  const resumed = (await apiClient.getTaskSession(sessionId)).session;
  expect(resumed.state).toBe("STARTING");
  expect(resumed.metadata?.agent_start_attempt_id).toBe(options.attemptId);
  const summary = (await apiClient.getTaskSession(sessionId)).session.recovery_summary;
  const staleRevision = Math.max(Date.now(), summary?.revision ?? 0) + 1;
  notify.notify(makeStaleSummary(taskId, sessionId, staleRevision));
  await waitForStoredSummary(page, sessionId, "previous-launch");
  await markRecoveryObservation(page, sessionId, "startup-after-reload-summary");
  await assertNoRecoveryAdvice(session);
  await expect
    .poll(async () => (await apiClient.getTaskSession(sessionId)).session.state, {
      timeout: 45_000,
      message: "the first-start session should attach before its delayed first response",
    })
    .toBe("RUNNING");
  await markRecoveryObservation(page, sessionId, "attached-pending-summary");
  await assertNoRecoveryAdvice(session);
  await expect(session.activeChat().getByTestId("chat-input-editor")).toBeEnabled();
  await expect
    .poll(() => readMockACPTrace(tracePath).filter((event) => event.event === "prompt").length, {
      timeout: 30_000,
      message: "the initial prompt should reach the mock ACP after the session attaches",
    })
    .toBe(1);
  const trace = readMockACPTrace(tracePath);
  expect(trace.filter((event) => event.event === "initialize")).toHaveLength(1);
  expect(trace.filter((event) => event.event === "session_new")).toHaveLength(1);
  expect(trace.filter((event) => event.event === "prompt")).toHaveLength(1);
  await prCapture.screenshot(`remote-first-start-${mode}-${testInfo.project.name}-attached`, {
    caption: "The first agent is attached while its delayed response is still running.",
  });
  await expect
    .poll(async () => (await apiClient.getTaskSession(sessionId)).session.state, {
      timeout: 60_000,
      message: "the first-start prompt should finish after attachment",
    })
    .toBe("WAITING_FOR_INPUT");
  await session.expectChatResponseVisible("Slow response complete after 8s.", 0, {
    timeout: 30_000,
  });
  const messages = await apiClient.listSessionMessages(sessionId);
  expect(
    messages.messages.filter(
      (message) => message.author_type === "user" && message.content.trim() === "/slow 8s",
    ),
  ).toHaveLength(1);
  assertNoFirstStartRecoveryAdvice(await readRecoveryObservations(page), sessionId);
  await markRecoveryObservation(page, sessionId, "attached");
  await prCapture.screenshot(`remote-first-start-${mode}-${testInfo.project.name}-complete`, {
    caption: "The first launch delivered one prompt and rendered its first response.",
  });
}

async function runFirstStartPrompt(options: FirstStartPromptOptions) {
  const {
    apiClient,
    page,
    prCapture,
    session,
    sessionId,
    taskId,
    testInfo,
    tracePath,
    notify,
    mode,
  } = options;
  await session.composerReady();
  await markRecoveryObservation(page, sessionId, "before-first-send");
  await assertNoRecoveryAdvice(session);
  if (!options.controlledUploadOutcome) {
    await prCapture.screenshot(`remote-first-start-${mode}-${testInfo.project.name}-ready`, {
      caption: "The first-start session has no running record and is ready for its initial prompt.",
    });
  }
  await session.sendMessageViaButton("/slow 8s");
  const started = await waitForWorkflowStartAttempt(apiClient, taskId, options.profileId);
  expect(started.sessionId).toBe(sessionId);
  const attemptId = started.attemptId;
  await markRecoveryObservation(page, sessionId, "during-startup");
  await assertNoRecoveryAdvice(session);
  const current = (await apiClient.getTaskSession(sessionId)).session.recovery_summary;
  const staleRevision = Math.max(Date.now(), current?.revision ?? 0) + 1;
  notify.notify(makeStaleSummary(taskId, sessionId, staleRevision));
  await waitForStoredSummary(page, sessionId, "previous-launch");
  await markRecoveryObservation(page, sessionId, "startup-after-reload-summary");
  await assertNoRecoveryAdvice(session);
  await prCapture.screenshot(`remote-first-start-${mode}-${testInfo.project.name}-starting`, {
    caption: "Delayed first-start initialization shows progress with no stale recovery actions.",
  });
  if (options.expectFailure) {
    await verifyFailedFirstStart({
      apiClient,
      attemptId,
      page,
      prCapture,
      session,
      sessionId,
      testInfo,
      tracePath,
    });
    return;
  }
  await completeFirstStartSuccess({ ...options, attemptId });
}

async function attachControlledUploadEvidence(
  upload: ControlledSpritesUpload,
  sessionId: string,
  testInfo: TestInfo,
) {
  const attachments = [
    ["request", upload.requestPath(sessionId)],
    ["result", upload.resultPath(sessionId)],
    ["exec", upload.execPath(sessionId)],
  ] as const;
  for (const [name, filePath] of attachments) {
    if (!fs.existsSync(filePath)) continue;
    await testInfo.attach(`controlled-sprites-upload-${name}`, {
      path: filePath,
      contentType: "application/json",
    });
  }
}

async function cleanupFirstStartScenario(options: {
  apiClient: ApiClient;
  backend: BackendContext;
  page: Page;
  testInfo: TestInfo;
  profileAId: string;
  profileBId: string;
  taskId: string;
  sessionId: string;
  workflowId: string;
  mode: string;
  tracePath: string;
  expectFailure: boolean;
  upload?: ControlledSpritesUpload;
}) {
  const {
    apiClient,
    backend,
    page,
    testInfo,
    profileAId,
    profileBId,
    taskId,
    sessionId,
    workflowId,
    mode,
    tracePath,
    expectFailure,
    upload,
  } = options;
  if (upload) {
    try {
      await upload.settle(sessionId);
      await attachControlledUploadEvidence(upload, sessionId, testInfo);
    } finally {
      await upload.close();
    }
  }
  if (taskId) await apiClient.deleteTask(taskId).catch(() => undefined);
  if (workflowId) await apiClient.deleteWorkflow(workflowId).catch(() => undefined);
  await apiClient.deleteAgentProfile(profileAId, true).catch(() => undefined);
  await apiClient.deleteAgentProfile(profileBId, true).catch(() => undefined);
  if (fs.existsSync(tracePath)) {
    await testInfo.attach(`remote-first-start-${mode}-mock-acp-trace`, {
      path: tracePath,
      contentType: "application/x-ndjson",
    });
  }
  await testInfo.attach(`remote-first-start-${mode}-dom-mutations`, {
    body: Buffer.from(
      JSON.stringify(await readRecoveryObservations(page).catch(() => []), null, 2),
    ),
    contentType: "application/json",
  });
  if (expectFailure) {
    await testInfo.attach("remote-first-start-failure-backend-log", {
      path: backend.logPath,
      contentType: "text/plain",
    });
  }
}

export async function firstStartContinuityScenario(options: FirstStartScenarioOptions) {
  const {
    page,
    apiClient,
    seedData,
    backend,
    testInfo,
    prCapture,
    expectFailure,
    controlledUploadOutcome,
  } = options;
  const mode = firstStartMode(expectFailure, controlledUploadOutcome);
  const suffix = `${process.pid}-${Date.now()}`;
  const tracePath = path.join(os.tmpdir(), `remote-first-start-${suffix}.jsonl`);
  fs.rmSync(tracePath, { force: true });
  const { profileA, profileB } = await createWorkflowAgentProfiles(
    apiClient,
    seedData.agentProfileId,
  );
  let taskId = "";
  let sessionId = "";
  let workflowId = "";
  let upload: ControlledSpritesUpload | undefined;
  try {
    if (controlledUploadOutcome) upload = ControlledSpritesUpload.start();
    await configureFirstStartProfile(apiClient, profileB.id, tracePath, expectFailure);
    let uploadWorkflow: { workflowId: string; stepId: string } | undefined;
    if (controlledUploadOutcome) {
      uploadWorkflow = await createUploadWorkflow(
        apiClient,
        seedData.workspaceId,
        controlledUploadOutcome,
        suffix,
      );
      workflowId = uploadWorkflow.workflowId;
    }
    const task = await createFirstStartTask({
      apiClient,
      seedData,
      profileId: profileB.id,
      mode,
      suffix,
      uploadOutcome: controlledUploadOutcome,
      uploadWorkflow,
    });
    taskId = task.id;
    sessionId = task.session_id ?? "";
    await assertUnstartedFirstStartSession(apiClient, sessionId, controlledUploadOutcome);

    await installRecoveryObservation(page);
    const notify = await makeNotifier(page);
    const session = new SessionPage(page);
    await page.goto(`/t/${task.id}`);
    await session.waitForLoad();
    if (controlledUploadOutcome) {
      sessionId = await resolveCreatedUploadSession(apiClient, task.id, profileB.id);
    }
    await expect(session.activeChat()).toHaveAttribute("data-session-id", sessionId);
    await notify.wait();
    await assertPreparedFirstStartSession({
      apiClient,
      backend,
      sessionId,
      taskId: task.id,
      uploadOutcome: controlledUploadOutcome,
    });
    const uploadFailed = await runControlledUploadFlow({
      page,
      apiClient,
      backend,
      session,
      upload,
      taskId: task.id,
      sessionId,
      notify,
      testInfo,
      prCapture,
      tracePath,
      outcome: controlledUploadOutcome,
    });
    if (uploadFailed) return;
    await runFirstStartPrompt({
      ...options,
      profileId: profileB.id,
      taskId: task.id,
      sessionId,
      mode,
      tracePath,
      notify,
      session,
    });
  } finally {
    await cleanupFirstStartScenario({
      apiClient,
      backend,
      page,
      testInfo,
      profileAId: profileA.id,
      profileBId: profileB.id,
      taskId,
      sessionId,
      workflowId,
      mode,
      tracePath,
      expectFailure,
      upload,
    });
  }
}
