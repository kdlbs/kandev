import fs from "node:fs";
import path from "node:path";
import { expect, type Page } from "@playwright/test";
import type { BackendContext } from "../fixtures/backend";
import type { SeedData } from "../fixtures/test-base";
import type { ApiClient } from "./api-client";
import { DatabaseSync } from "./node-sqlite";
import { pollUntil } from "./poll-until";
import { firstSessionId, waitForSessionState } from "./session";
import { readMockACPTrace } from "./transient-turn-runtime-continuity";
import type { PrAssetCapture } from "./pr-asset-capture";
import { watchWs, type WsWatcher } from "./causal-waits";
import { SessionPage } from "../pages/session-page";

type ShellFixture = {
  taskId: string;
  sessionId: string;
  profileId: string;
  tracePath: string;
  dispose: () => Promise<void>;
};

async function createClaudeV2Profile(
  apiClient: ApiClient,
  signalFile: string,
  tracePath: string,
): Promise<string> {
  const { agents } = await apiClient.listAgents();
  const agent = agents.find((candidate) => candidate.name === "claude-acp");
  if (!agent) throw new Error("claude-acp mock provider was not registered");
  const profile = await apiClient.createAgentProfile(
    agent.id,
    `Claude shell identity ${Date.now()}`,
    {
      model: "mock-fast",
      auto_fallback: false,
      env_vars: [
        { key: "E2E_MOCK_AGENT_ACP_V2", value: "true" },
        { key: "E2E_MOCK_AGENT_ACP_TRACE_FILE", value: tracePath },
        { key: "E2E_MOCK_AGENT_CLAUDE_SHELL_IDENTITY_SIGNAL_FILE", value: signalFile },
      ],
    },
  );
  return profile.id;
}

export async function createClaudeShellIdentityFixture(
  backend: BackendContext,
  apiClient: ApiClient,
  seedData: SeedData,
  signalFile: string,
): Promise<ShellFixture> {
  let profileId = "";
  let taskId = "";
  const tracePath = `${signalFile}.trace.jsonl`;
  fs.rmSync(tracePath, { force: true });
  const dispose = async () => {
    try {
      if (taskId) await apiClient.deleteTask(taskId).catch(() => {});
      if (profileId) await apiClient.deleteAgentProfile(profileId, true).catch(() => {});
    } finally {
      fs.rmSync(signalFile, { force: true });
      fs.rmSync(tracePath, { force: true });
      await backend.restart();
    }
  };
  try {
    await backend.restart({
      KANDEV_MOCK_PROVIDERS: "claude-acp",
      E2E_MOCK_AGENT_CLAUDE_SHELL_IDENTITY_SIGNAL_FILE: signalFile,
    });
    profileId = await createClaudeV2Profile(apiClient, signalFile, tracePath);
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Claude shell identity",
      profileId,
      {
        description: "/e2e:claude-shell-identity",
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
      },
    );
    taskId = task.id;
    const sessionId = task.session_id ?? (await firstSessionId(apiClient, task.id));
    return { taskId, sessionId, profileId, tracePath, dispose };
  } catch (error) {
    await dispose();
    throw error;
  }
}

function quotedEntity(native: string, detail: string): string {
  return `${JSON.stringify(native)}:${detail}`;
}

export async function seedLegacyClaudeShellPair(
  backend: BackendContext,
  apiClient: ApiClient,
  seedData: SeedData,
  profileId: string,
) {
  const task = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    `Legacy Claude shell pair ${Date.now()}`,
    profileId,
    {
      description: "",
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
      start_agent: false,
    },
  );
  const sessionId = `legacy-shell-session-${Date.now()}`;
  const native = "native-legacy-shell";
  const callID = quotedEntity(native, "toolu_legacy");
  const shellID = quotedEntity(native, "shell:toolu_legacy");
  const origin = "turn-legacy";
  const now = new Date().toISOString();
  const database = new DatabaseSync(path.join(backend.tmpDir, "kandev.db"));
  try {
    database.exec("PRAGMA busy_timeout = 10000");
    database
      .prepare(
        `INSERT INTO task_sessions
           (id, task_id, agent_profile_id, queue_incarnation_id, state, started_at, updated_at)
         VALUES (?, ?, ?, ?, 'WAITING_FOR_INPUT', ?, ?)`,
      )
      .run(sessionId, task.id, profileId, sessionId, now, now);
    const launchCapabilities = JSON.stringify({
      discovery: "events_only",
      output: "none",
      transcript: false,
      parentage: false,
      reasoning_summary: false,
      attributable_usage: false,
    });
    const shellCapabilities = JSON.stringify({
      discovery: "snapshot",
      output: "snapshot",
      transcript: true,
      parentage: false,
      reasoning_summary: false,
      attributable_usage: false,
    });
    const insert = database.prepare(
      `INSERT INTO task_session_background_work
         (id, task_id, session_id, kind, title, state, parent_work_id, origin_turn_id,
          source_message_id, source_call_id, capabilities, exit_code, output, output_truncated,
          output_offset, started_at, finished_at, revision, created_at, updated_at)
       VALUES (?, ?, ?, 'shell', 'Run detached identity check', ?, NULL, ?, '', ?, ?, NULL, ?, 0, 0, ?, ?, 1, ?, ?)`,
    );
    insert.run(
      callID,
      task.id,
      sessionId,
      "running",
      origin,
      callID,
      launchCapabilities,
      "",
      now,
      null,
      now,
      now,
    );
    insert.run(
      shellID,
      task.id,
      sessionId,
      "ended",
      origin,
      callID,
      shellCapabilities,
      "Retained legacy shell output",
      now,
      now,
      now,
      now,
    );
  } finally {
    database.close();
  }
  return { taskId: task.id, sessionId, callID, shellID, origin };
}

export type ShellWorkload = {
  work_id: string;
  title: string;
  command?: string;
  state: string;
  exit_code?: number | null;
  source_call_id?: string;
  origin_turn_id?: string;
  output?: string;
  revision?: number;
};

export async function listShellWorkloads(apiClient: ApiClient, sessionId: string) {
  const result = await apiClient.listBackgroundWorkloads(sessionId);
  return result.workloads as ShellWorkload[];
}

async function openBackgroundWorkHistory(page: Page): Promise<void> {
  if ((page.viewportSize()?.width ?? 0) < 768) {
    await page.getByTestId("mobile-task-views-trigger").click();
    await page.getByTestId("mobile-background-work-open").tap();
    await expect(page.getByTestId("background-work-mobile-panel")).toBeVisible();
  } else {
    await page.getByTestId("dockview-add-panel-btn").first().click();
    await page.getByTestId("add-panel-background-work").click();
    await expect(page.getByTestId("background-work-overview")).toBeVisible();
  }
  await page.getByTestId("background-work-tab-history").click();
  await expect(page.getByTestId("background-work-tab-history")).toHaveAttribute(
    "data-state",
    "active",
  );
}

type ClaudeShellIdentityFlowOptions = {
  testPage: Page;
  apiClient: ApiClient;
  backend: BackendContext;
  seedData: SeedData;
  signalFile: string;
  prCapture?: PrAssetCapture;
};

type ShellJourney = ClaudeShellIdentityFlowOptions & {
  session: SessionPage;
  fixture: ShellFixture;
  surface: string;
  ws: WsWatcher;
};

const SHELL_DESCRIPTION = "Run detached identity check";
const SHELL_COMMAND = "go test ./...";

async function ensureShellSummaryOpen({ testPage, surface }: ShellJourney, running: ShellWorkload) {
  const summaryTitle = testPage.getByTestId(`background-work-summary-title-${running.work_id}`);
  if (!(await summaryTitle.isVisible().catch(() => false))) {
    const chip = testPage.getByTestId("background-work-chip");
    await expect(chip).toHaveAccessibleName("1 Background Job");
    await expect(chip).toHaveText("1 background");
    if (surface === "phone") await chip.tap();
    else await chip.click();
    await expect(summaryTitle).toBeVisible();
  }
  return summaryTitle;
}

async function expectShellDetailOpen(journey: ShellJourney, running: ShellWorkload) {
  const { testPage, surface } = journey;
  const detail =
    surface === "phone"
      ? testPage.getByTestId("background-work-drawer-detail")
      : testPage.getByTestId(`background-work-detail-${running.work_id}`);
  if (!(await detail.isVisible().catch(() => false))) {
    await ensureShellSummaryOpen(journey, running);
    const openButton = testPage.getByTestId(`background-work-open-button-${running.work_id}`);
    await expect(openButton).toBeVisible();
    if (surface === "phone") await openButton.tap();
    else await openButton.click();
  }
  await expect(detail).toBeVisible();
  await expect(detail.getByTestId("stop-workload-button")).toBeVisible();
  if (surface === "phone") {
    await expect(detail.getByTestId("background-work-drawer-title")).toHaveText(SHELL_DESCRIPTION);
    await expect(detail.getByTestId("background-work-detail-command")).toHaveText(SHELL_COMMAND);
  } else {
    await expect(detail.getByTestId("background-work-detail-command-preview")).toHaveText(
      SHELL_COMMAND,
    );
  }
  return detail;
}

async function expectRunningShellJob(journey: ShellJourney): Promise<ShellWorkload> {
  const { apiClient, fixture, surface, prCapture } = journey;
  await pollUntil(
    () => listShellWorkloads(apiClient, fixture.sessionId),
    (workloads) => workloads.length === 1 && workloads[0]?.state === "running",
    60_000,
    "waiting for one running Claude shell identity job",
  );
  const running = (await listShellWorkloads(apiClient, fixture.sessionId))[0]!;
  expect(running.title).toBe(SHELL_DESCRIPTION);
  expect(running.command).toBe(SHELL_COMMAND);
  expect(running.source_call_id).toBe(running.work_id);
  expect(running.work_id).toContain(":shell-launch");
  await waitForSessionState(apiClient, {
    taskId: fixture.taskId,
    sessionId: fixture.sessionId,
    expectedState: "WAITING_FOR_INPUT",
    message: "waiting for the self-started shell launch turn to settle",
    timeout: 60_000,
  });
  await expect
    .poll(
      async () =>
        (await apiClient.getTaskSession(fixture.sessionId)).session.parked_on_background_work,
    )
    .toBe(true);
  await expect(journey.testPage.getByTestId("background-process-chip")).toHaveCount(0);
  if (surface === "desktop")
    await expect(
      journey.session
        .sidebarTaskItem("Claude shell identity")
        .getByTestId("task-state-background-running"),
    ).toBeVisible();
  const summaryTitle = await ensureShellSummaryOpen(journey, running);
  await expect(summaryTitle).toHaveText(SHELL_DESCRIPTION);
  await prCapture?.screenshot(`${surface}-live`, {
    caption: "One named Claude detached shell is tracked before its terminal frame arrives.",
  });
  await expectShellDetailOpen(journey, running);
  await prCapture?.screenshot(`${surface}-detail`, {
    caption: "The named Claude shell detail offers Stop and keeps the full command.",
  });
  return running;
}

async function reloadWithChatVisible(journey: ShellJourney): Promise<void> {
  const { testPage, session, surface } = journey;
  await testPage.reload();
  if (surface !== "phone") {
    await session.waitForDockviewReady();
    await session.clickSessionChatTab();
  }
  await session.waitForLoad();
}

async function expectTargetedStop(
  journey: ShellJourney,
  running: ShellWorkload,
  detail: Awaited<ReturnType<typeof expectShellDetailOpen>>,
): Promise<void> {
  const { apiClient, fixture, surface, prCapture, ws } = journey;
  const stopButton = detail.getByTestId("stop-workload-button");
  const stopResponse = ws.waitForResponse("session.background_work.action", {
    requestWhere: (payload) => {
      const request = payload as { action?: unknown; work_id?: unknown };
      return request.action === "stop" && request.work_id === running.work_id;
    },
  });
  if (surface === "phone") await stopButton.tap();
  else await stopButton.click();
  await stopResponse;
  await expect(detail.getByTestId("background-work-detail-error")).toHaveCount(0);
  const cancellations = await pollUntil(
    () =>
      readMockACPTrace(fixture.tracePath).filter((record) => record.event === "terminal_cancel"),
    (records) => records.length === 1,
    30_000,
    "waiting for the targeted terminal cancel request",
  );
  expect(cancellations[0]?.terminal_id).toBe("shell-launch");
  expect(
    readMockACPTrace(fixture.tracePath).filter((record) => record.event === "session_cancel"),
  ).toHaveLength(0);
  const afterStop = await listShellWorkloads(apiClient, fixture.sessionId);
  expect(afterStop).toHaveLength(1);
  expect(afterStop[0]?.state).toBe("running");
  expect(afterStop[0]?.work_id).toBe(running.work_id);
  expect(afterStop[0]?.title).toBe(SHELL_DESCRIPTION);
  await prCapture?.screenshot(`${surface}-stopped`, {
    caption: "Stop acknowledges the targeted cancellation while the job remains running.",
  });
}

async function expectStopFailureVisible(
  journey: ShellJourney,
  detail: Awaited<ReturnType<typeof expectShellDetailOpen>>,
): Promise<void> {
  const { surface, prCapture } = journey;
  const stopButton = detail.getByTestId("stop-workload-button");
  if (surface === "phone") await stopButton.tap();
  else await stopButton.click();
  const errorLine = detail.getByTestId("background-work-detail-error");
  await expect(errorLine).toBeVisible();
  await expect(errorLine).toHaveText("Action failed");
  await expect(stopButton).toBeEnabled();
  await prCapture?.screenshot(`${surface}-stop-error`, {
    caption: "A failed Stop is visible while the Stop control stays usable.",
  });
}

async function expectEndedShellWorkload(
  journey: ShellJourney,
  running: ShellWorkload,
): Promise<void> {
  const { apiClient, fixture } = journey;
  await apiClient.scriptBackgroundProbe(fixture.sessionId, ["live"]);
  fs.writeFileSync(journey.signalFile, "release-terminal-frames");
  const ended = await pollUntil(
    () => listShellWorkloads(apiClient, fixture.sessionId),
    (workloads) => workloads.length === 1 && workloads[0]?.state === "ended",
    60_000,
    "waiting for the shell identity job to end after terminal replay",
  );
  expect(ended).toHaveLength(1);
  const workload = ended[0]!;
  expect(workload.work_id).toBe(running.work_id);
  expect(workload.source_call_id).toBe(running.work_id);
  expect(workload.title).toBe(SHELL_DESCRIPTION);
  expect(workload.command).toBe(SHELL_COMMAND);
  expect(workload.exit_code ?? null).toBeNull();
  expect(workload.origin_turn_id ?? "").not.toBe("");
  expect(workload.output ?? "").toContain("Mock shell identity output");
  expect(workload.output ?? "").toContain("finished");
  await expect
    .poll(async () =>
      (await apiClient.listSessionMessages(fixture.sessionId)).messages.some((m) =>
        m.content?.includes("Detached check finished."),
      ),
    )
    .toBe(true);
  await expect
    .poll(async () => {
      const { session } = await apiClient.getTaskSession(fixture.sessionId);
      return [session.state, session.parked_on_background_work];
    })
    .toEqual(["WAITING_FOR_INPUT", false]);
  await expect(journey.testPage.getByTestId("background-work-chip")).toHaveCount(0);
  await expect(journey.testPage.getByTestId("background-process-chip")).toHaveCount(0);
}

async function expectTerminalShellJob(
  journey: ShellJourney,
  running: ShellWorkload,
): Promise<void> {
  const { apiClient, fixture } = journey;
  await reloadWithChatVisible(journey);
  const afterReconnect = await listShellWorkloads(apiClient, fixture.sessionId);
  expect(afterReconnect).toHaveLength(1);
  expect(afterReconnect[0]?.state).toBe("running");
  expect(afterReconnect[0]?.work_id).toBe(running.work_id);
  expect(afterReconnect[0]?.title).toBe(SHELL_DESCRIPTION);
  expect(afterReconnect[0]?.command).toBe(SHELL_COMMAND);

  const detail = await expectShellDetailOpen(journey, running);
  await expectTargetedStop(journey, running, detail);
  await expectStopFailureVisible(journey, detail);
  await expectEndedShellWorkload(journey, running);
}

async function expectReloadedShellHistory(
  journey: ShellJourney,
  running: ShellWorkload,
): Promise<void> {
  const { testPage, apiClient, fixture, surface, prCapture } = journey;
  await reloadWithChatVisible(journey);
  const reloaded = await listShellWorkloads(apiClient, fixture.sessionId);
  expect(reloaded).toHaveLength(1);
  expect(reloaded[0]?.work_id).toBe(running.work_id);
  expect(reloaded[0]?.title).toBe(SHELL_DESCRIPTION);
  expect(reloaded[0]?.command).toBe(SHELL_COMMAND);
  expect(reloaded[0]?.state).toBe("ended");
  expect(reloaded[0]?.exit_code ?? null).toBeNull();
  await expect(testPage.getByTestId("background-work-chip")).toHaveCount(0);
  await expect(testPage.getByTestId("background-process-chip")).toHaveCount(0);
  if (surface === "desktop")
    await expect(
      journey.session
        .sidebarTaskItem("Claude shell identity")
        .getByTestId("task-state-background-running"),
    ).toHaveCount(0);
  await prCapture?.screenshot(`${surface}-empty`, {
    caption: "After the automatic follow-up, the ended job has no active indicator.",
  });
  await openBackgroundWorkHistory(testPage);
  const card = testPage.getByTestId(`background-workload-card-${running.work_id}`);
  await expect(card).toBeVisible();
  await expect(card.getByTestId(`background-workload-title-${running.work_id}`)).toHaveText(
    SHELL_DESCRIPTION,
  );
  await expect(card.getByTestId(`background-work-state-${running.work_id}`)).toHaveText("Ended");
  await prCapture?.screenshot(`${surface}-reloaded`, {
    caption: "Reloaded history keeps one named ended Claude shell entry with unknown exit code.",
  });
}

async function expectLegacyShellPairConvergence({
  testPage,
  apiClient,
  backend,
  seedData,
  session,
  fixture,
}: ShellJourney): Promise<void> {
  const legacy = await seedLegacyClaudeShellPair(backend, apiClient, seedData, fixture.profileId);
  const legacyWorkloads = await pollUntil(
    () => listShellWorkloads(apiClient, legacy.sessionId),
    (workloads) => workloads.length === 1 && workloads[0]?.state === "ended",
    30_000,
    "waiting for the seeded legacy shell pair to converge",
  );
  expect(legacyWorkloads[0]?.work_id).toBe(legacy.callID);
  expect(legacyWorkloads[0]?.source_call_id).toBe(legacy.callID);
  expect(legacyWorkloads[0]?.origin_turn_id).toBe(legacy.origin);
  expect(legacyWorkloads[0]?.exit_code ?? null).toBeNull();
  expect(legacyWorkloads[0]?.output ?? "").toContain("Retained legacy shell output");
  const database = new DatabaseSync(path.join(backend.tmpDir, "kandev.db"), { readOnly: true });
  try {
    database.exec("PRAGMA busy_timeout = 10000");
    const rows = database
      .prepare("SELECT id FROM task_session_background_work WHERE session_id = ?")
      .all(legacy.sessionId) as Array<{ id: string }>;
    expect(rows.map((row) => row.id)).toEqual([legacy.callID]);
  } finally {
    database.close();
  }
  await testPage.goto(`/t/${legacy.taskId}`);
  await session.waitForLoad();
  await openBackgroundWorkHistory(testPage);
  await expect(testPage.getByTestId("background-work-tab-active")).toHaveText("Active (0)");
  await expect(testPage.getByTestId("background-work-tab-history")).toHaveText("History (1)");
  const legacyCard = testPage.getByTestId(`background-workload-card-${legacy.callID}`);
  await expect(legacyCard).toBeVisible();
  await expect(legacyCard.getByTestId(`background-work-state-${legacy.callID}`)).toHaveText(
    "Ended",
  );
}

export async function expectClaudeShellIdentityFlow({
  testPage,
  apiClient,
  backend,
  seedData,
  signalFile,
  prCapture,
}: ClaudeShellIdentityFlowOptions): Promise<void> {
  testPage.setDefaultTimeout(30_000);
  const surface = (testPage.viewportSize()?.width ?? 0) < 768 ? "phone" : "desktop";
  const fixture = await createClaudeShellIdentityFixture(backend, apiClient, seedData, signalFile);
  try {
    const ws = watchWs(testPage);
    const session = new SessionPage(testPage);
    await testPage.goto(`/t/${fixture.taskId}`);
    await session.waitForLoad();
    await session.expectChatResponseVisible("Detached shell identity launched.");
    const journey: ShellJourney = {
      testPage,
      apiClient,
      backend,
      seedData,
      signalFile,
      prCapture,
      session,
      fixture,
      surface,
      ws,
    };
    const running = await expectRunningShellJob(journey);
    await expectTerminalShellJob(journey, running);
    await expectReloadedShellHistory(journey, running);
    await expectLegacyShellPairConvergence(journey);
  } finally {
    await fixture.dispose();
  }
}
