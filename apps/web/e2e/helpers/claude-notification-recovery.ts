import fs from "node:fs";
import path from "node:path";
import { expect, type Page } from "@playwright/test";
import type { SeedData } from "../fixtures/test-base";
import type { ApiClient } from "./api-client";
import { pollUntil } from "./poll-until";
import { firstSessionId, waitForSessionState } from "./session";
import { readMockACPTrace } from "./transient-turn-runtime-continuity";
import type { PrAssetCapture } from "./pr-asset-capture";
import { SessionPage } from "../pages/session-page";

const FINAL_REPLY = "Background follow-up final reply.";
const FOLLOW_UP_STARTED = "Background follow-up started.";
const SIMPLE_PROMPT = "/e2e:simple-message";
const SIMPLE_RESPONSE = "This is a simple mock response for e2e testing.";
const EMPTY_TURN_NOTICE = "The agent finished without a reply.";

export type NotificationFixture = {
  taskId: string;
  sessionId: string;
  tracePath: string;
  releaseFile: string;
  dispose: () => Promise<void>;
};

async function resolveClaudeAgentID(apiClient: ApiClient): Promise<string> {
  return pollUntil(
    async () =>
      (await apiClient.listAgents()).agents.find((candidate) => candidate.name === "claude-acp")
        ?.id ?? "",
    (agentId) => agentId !== "",
    30_000,
    "waiting for the claude-acp mock provider to register",
  );
}

export async function createClaudeNotificationFixture(
  apiClient: ApiClient,
  seedData: SeedData,
  releaseFile: string,
  command: string,
  title: string,
): Promise<NotificationFixture> {
  fs.rmSync(releaseFile, { force: true });
  fs.rmSync(`${releaseFile}.withdraw`, { force: true });
  fs.rmSync(`${releaseFile}.start`, { force: true });
  fs.rmSync(`${releaseFile}.started`, { force: true });
  const suffix = `${Date.now()}-${Math.random().toString(16).slice(2)}`;
  const tracePath = path.join(path.dirname(releaseFile), `claude-notification-${suffix}.jsonl`);
  const agentId = await resolveClaudeAgentID(apiClient);
  let profileId = "";
  let taskId = "";
  const dispose = async () => {
    try {
      if (taskId) await apiClient.deleteTask(taskId).catch(() => {});
      if (profileId) await apiClient.deleteAgentProfile(profileId, true).catch(() => {});
    } finally {
      fs.rmSync(tracePath, { force: true });
      fs.rmSync(releaseFile, { force: true });
      fs.rmSync(`${releaseFile}.withdraw`, { force: true });
      fs.rmSync(`${releaseFile}.start`, { force: true });
      fs.rmSync(`${releaseFile}.started`, { force: true });
    }
  };
  try {
    const profile = await apiClient.createAgentProfile(agentId, `Claude notification ${suffix}`, {
      model: "mock-fast",
      auto_fallback: false,
      env_vars: [{ key: "E2E_MOCK_AGENT_ACP_TRACE_FILE", value: tracePath }],
    });
    profileId = profile.id;
    const task = await apiClient.createTaskWithAgent(seedData.workspaceId, title, profileId, {
      description: command,
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    });
    taskId = task.id;
    const sessionId = task.session_id ?? (await firstSessionId(apiClient, task.id));
    return { taskId, sessionId, tracePath, releaseFile, dispose };
  } catch (error) {
    await dispose();
    throw error;
  }
}

async function openNotificationTask(
  testPage: Page,
  fixture: NotificationFixture,
): Promise<SessionPage> {
  const session = new SessionPage(testPage);
  await testPage.goto(`/t/${fixture.taskId}`);
  await session.waitForLoad();
  await session.expectChatResponseVisible("Detached shell is running in the background.");
  await session.expectChatResponseVisible(FOLLOW_UP_STARTED);
  return session;
}

export function releaseFollowUp(fixture: NotificationFixture) {
  fs.writeFileSync(fixture.releaseFile, "release-follow-up");
}

export function promptRecords(fixture: NotificationFixture) {
  return readMockACPTrace(fixture.tracePath).filter((record) => record.event === "prompt");
}

export function promptCount(fixture: NotificationFixture, text: string): number {
  return promptRecords(fixture).filter((record) => record.prompt?.includes(text)).length;
}

async function finalReplyCount(apiClient: ApiClient, sessionId: string): Promise<number> {
  const { messages } = await apiClient.listSessionMessages(sessionId);
  return messages.filter(
    (message) => message.author_type === "agent" && message.content?.includes(FINAL_REPLY),
  ).length;
}

export async function singleSettledWorkload(
  apiClient: ApiClient,
  fixture: NotificationFixture,
): Promise<void> {
  const { workloads } = await pollUntil(
    () => apiClient.listBackgroundWorkloads(fixture.sessionId),
    (result) => result.workloads.length === 1 && result.workloads[0]?.state !== "running",
    30_000,
    "waiting for the single detached shell workload to settle",
  );
  expect(workloads).toHaveLength(1);
}

async function waitForRunningNotificationTurn(
  apiClient: ApiClient,
  fixture: NotificationFixture,
): Promise<void> {
  await waitForSessionState(apiClient, {
    taskId: fixture.taskId,
    sessionId: fixture.sessionId,
    expectedState: "RUNNING",
    message: "waiting for the agent-started notification follow-up to run",
    timeout: 30_000,
  });
}

export async function waitForSettledNotificationTurn(
  apiClient: ApiClient,
  session: SessionPage,
  fixture: NotificationFixture,
): Promise<void> {
  await waitForSessionState(apiClient, {
    taskId: fixture.taskId,
    sessionId: fixture.sessionId,
    expectedState: "WAITING_FOR_INPUT",
    message: "waiting for the Claude notification follow-up turn to settle",
    timeout: 60_000,
  });
  await session.waitForChatIdle({ timeout: 30_000, requireEditable: true });
  await expect.poll(() => finalReplyCount(apiClient, fixture.sessionId)).toBe(1);
}

async function reloadAndExpectSettledHistory(
  testPage: Page,
  apiClient: ApiClient,
  session: SessionPage,
  fixture: NotificationFixture,
  capture?: { prCapture?: PrAssetCapture; name: string; caption: string },
): Promise<void> {
  await testPage.reload();
  await session.waitForLoad();
  await session.waitForDirectInput(30_000);
  const finalReply = session.activeChat().getByText(FINAL_REPLY).first();
  await expect(finalReply).toBeVisible({ timeout: 30_000 });
  await expect.poll(() => finalReplyCount(apiClient, fixture.sessionId)).toBe(1);
  await singleSettledWorkload(apiClient, fixture);
  if (capture) {
    await finalReply.scrollIntoViewIfNeeded();
    await capture.prCapture?.screenshot(capture.name, { caption: capture.caption });
  }
}

async function expectBoundaryNotificationRecovery(
  testPage: Page,
  apiClient: ApiClient,
  seedData: SeedData,
  releaseFile: string,
  prCapture?: PrAssetCapture,
): Promise<void> {
  const surface = (testPage.viewportSize()?.width ?? 0) < 768 ? "phone" : "desktop";
  const fixture = await createClaudeNotificationFixture(
    apiClient,
    seedData,
    releaseFile,
    "/claude-notification-recovery",
    `Claude notification boundary ${Date.now()}`,
  );
  try {
    const session = await openNotificationTask(testPage, fixture);
    await waitForRunningNotificationTurn(apiClient, fixture);
    releaseFollowUp(fixture);
    await expect(session.activeChat().getByText(FINAL_REPLY).first()).toBeVisible({
      timeout: 30_000,
    });
    await waitForSettledNotificationTurn(apiClient, session, fixture);
    expect(promptCount(fixture, "/claude-notification-recovery")).toBe(1);
    await singleSettledWorkload(apiClient, fixture);
    const finalReply = session.activeChat().getByText(FINAL_REPLY).first();
    await finalReply.scrollIntoViewIfNeeded();
    await prCapture?.screenshot(`${surface}-live`, {
      caption: "Claude notification follow-up settles once and leaves the composer usable.",
    });

    await reloadAndExpectSettledHistory(testPage, apiClient, session, fixture, {
      prCapture,
      name: `${surface}-reloaded`,
      caption: "Reloaded history keeps one settled notification reply with the composer available.",
    });
    await session.sendMessageViaButton(SIMPLE_PROMPT);
    await session.expectChatResponseVisible(SIMPLE_RESPONSE, 0, { timeout: 30_000 });
    await waitForSessionState(apiClient, {
      taskId: fixture.taskId,
      sessionId: fixture.sessionId,
      expectedState: "WAITING_FOR_INPUT",
      message: "waiting for the reloaded composer prompt to settle",
      timeout: 60_000,
    });
    expect(promptCount(fixture, SIMPLE_PROMPT)).toBe(1);
    expect(promptCount(fixture, "/claude-notification-recovery")).toBe(1);
    await expect.poll(() => finalReplyCount(apiClient, fixture.sessionId)).toBe(1);
    await singleSettledWorkload(apiClient, fixture);
  } finally {
    await fixture.dispose();
  }
}

async function expectNoBoundaryNotificationRecovery(
  testPage: Page,
  apiClient: ApiClient,
  seedData: SeedData,
  releaseFile: string,
): Promise<void> {
  const fixture = await createClaudeNotificationFixture(
    apiClient,
    seedData,
    releaseFile,
    "/claude-notification-recovery-no-boundary",
    `Claude notification idle ${Date.now()}`,
  );
  try {
    const session = await openNotificationTask(testPage, fixture);
    await waitForRunningNotificationTurn(apiClient, fixture);
    releaseFollowUp(fixture);
    await expect(session.activeChat().getByText(FINAL_REPLY).first()).toBeVisible({
      timeout: 30_000,
    });
    await waitForSettledNotificationTurn(apiClient, session, fixture);
    expect(promptCount(fixture, "/claude-notification-recovery-no-boundary")).toBe(1);
    await singleSettledWorkload(apiClient, fixture);
    await reloadAndExpectSettledHistory(testPage, apiClient, session, fixture);
  } finally {
    await fixture.dispose();
  }
}

async function expectQueuedNotificationRecovery(
  testPage: Page,
  apiClient: ApiClient,
  seedData: SeedData,
  releaseFile: string,
): Promise<void> {
  const fixture = await createClaudeNotificationFixture(
    apiClient,
    seedData,
    releaseFile,
    "/claude-notification-recovery",
    `Claude notification queue ${Date.now()}`,
  );
  try {
    const session = await openNotificationTask(testPage, fixture);
    await waitForRunningNotificationTurn(apiClient, fixture);
    const identity = await apiClient.getQueueSessionIdentity(fixture.taskId, fixture.sessionId);
    await apiClient.setQueueAutoRun(identity, false);
    await apiClient.queueMessage(identity, SIMPLE_PROMPT);
    await expect.poll(async () => (await apiClient.getQueueStatus(identity)).count).toBe(1);
    const started = await apiClient.setQueueAutoRun(identity, true);
    expect(started.auto_run).toBe(true);
    expect(started.dispatched).toBe(false);
    expect((await apiClient.getQueueStatus(identity)).count).toBe(1);
    expect(promptCount(fixture, SIMPLE_PROMPT)).toBe(0);
    releaseFollowUp(fixture);

    await session.expectChatResponseVisible(SIMPLE_RESPONSE, 0, { timeout: 45_000 });
    await expect
      .poll(async () => (await apiClient.getQueueStatus(identity)).count, { timeout: 30_000 })
      .toBe(0);
    await waitForSessionState(apiClient, {
      taskId: fixture.taskId,
      sessionId: fixture.sessionId,
      expectedState: "WAITING_FOR_INPUT",
      message: "waiting for the queued follow-up to settle once",
      timeout: 60_000,
    });
    await session.waitForChatIdle({ timeout: 30_000, requireEditable: true });
    await expect.poll(() => finalReplyCount(apiClient, fixture.sessionId)).toBe(1);
    expect(promptCount(fixture, SIMPLE_PROMPT)).toBe(1);
    expect(promptCount(fixture, "/claude-notification-recovery")).toBe(1);
    const { messages } = await apiClient.listSessionMessages(fixture.sessionId);
    expect(
      messages.filter(
        (message) => message.author_type === "user" && message.content === SIMPLE_PROMPT,
      ),
    ).toHaveLength(1);
    await singleSettledWorkload(apiClient, fixture);

    await reloadAndExpectSettledHistory(testPage, apiClient, session, fixture);
    expect(promptCount(fixture, SIMPLE_PROMPT)).toBe(1);
    expect((await apiClient.getQueueStatus(identity)).count).toBe(0);
    await expect(session.activeChat().getByText(SIMPLE_RESPONSE).first()).toBeVisible();
  } finally {
    await fixture.dispose();
  }
}

export async function expectClaudeIdleCompactionRecovery(
  testPage: Page,
  apiClient: ApiClient,
  seedData: SeedData,
  releaseFile: string,
  prCapture?: PrAssetCapture,
): Promise<void> {
  testPage.setDefaultTimeout(30_000);
  const surface = (testPage.viewportSize()?.width ?? 0) < 768 ? "phone" : "desktop";
  const fixture = await createClaudeNotificationFixture(
    apiClient,
    seedData,
    releaseFile,
    "/e2e:claude-idle-compaction",
    `Claude idle compaction ${Date.now()}`,
  );
  try {
    const session = new SessionPage(testPage);
    await testPage.goto(`/t/${fixture.taskId}`);
    await session.waitForLoad();
    await session.expectChatResponseVisible("Idle compaction fixture ready.");
    await waitForSessionState(apiClient, {
      taskId: fixture.taskId,
      sessionId: fixture.sessionId,
      expectedState: "WAITING_FOR_INPUT",
      message: "waiting for the mock compaction prompt turn to settle",
      timeout: 60_000,
    });
    fs.writeFileSync(`${releaseFile}.start`, "start-compaction");
    await expect
      .poll(() => fs.existsSync(`${releaseFile}.started`), { timeout: 30_000 })
      .toBe(true);
    await waitForSessionState(apiClient, {
      taskId: fixture.taskId,
      sessionId: fixture.sessionId,
      expectedState: "RUNNING",
      message: "waiting for the idle compaction cycle to start",
      timeout: 30_000,
    });
    const identity = await apiClient.getQueueSessionIdentity(fixture.taskId, fixture.sessionId);
    await apiClient.setQueueAutoRun(identity, false);
    await apiClient.queueMessage(identity, SIMPLE_PROMPT);
    await expect.poll(async () => (await apiClient.getQueueStatus(identity)).count).toBe(1);
    const started = await apiClient.setQueueAutoRun(identity, true);
    expect(started.auto_run).toBe(true);
    expect(started.dispatched).toBe(false);
    expect(promptCount(fixture, SIMPLE_PROMPT)).toBe(0);

    fs.writeFileSync(releaseFile, "release-compaction");

    await session.waitForChatIdle({ timeout: 30_000, requireEditable: true });
    await waitForSessionState(apiClient, {
      taskId: fixture.taskId,
      sessionId: fixture.sessionId,
      expectedState: "WAITING_FOR_INPUT",
      message: "waiting for the idle compaction cycle to settle",
      timeout: 60_000,
    });
    await expect.poll(async () => (await apiClient.getQueueStatus(identity)).count).toBe(0);
    await expect.poll(() => promptCount(fixture, SIMPLE_PROMPT)).toBe(1);
    expect(promptCount(fixture, "/e2e:claude-idle-compaction")).toBe(1);
    await expect(session.activeChat().getByText(SIMPLE_RESPONSE).first()).toBeVisible({
      timeout: 30_000,
    });
    await expect(session.activeChat().getByText(EMPTY_TURN_NOTICE, { exact: true })).toHaveCount(0);
    const { messages } = await apiClient.listSessionMessages(fixture.sessionId);
    expect(
      messages.filter(
        (message) => message.author_type === "user" && message.content === SIMPLE_PROMPT,
      ),
    ).toHaveLength(1);
    await prCapture?.screenshot(`${surface}-compaction`, {
      caption: "An idle compaction settles and answers the queued follow-up once.",
    });

    await testPage.reload();
    await session.waitForLoad();
    await session.waitForDirectInput(30_000);
    await expect(session.activeChat().getByText(SIMPLE_RESPONSE).first()).toBeVisible({
      timeout: 30_000,
    });
    await expect(session.activeChat().getByText(EMPTY_TURN_NOTICE, { exact: true })).toHaveCount(0);
    await expect.poll(() => promptCount(fixture, SIMPLE_PROMPT)).toBe(1);
    expect((await apiClient.getQueueStatus(identity)).count).toBe(0);

    await session.sendMessageViaButton(SIMPLE_PROMPT);
    await expect.poll(() => promptCount(fixture, SIMPLE_PROMPT), { timeout: 30_000 }).toBe(2);
    await waitForSessionState(apiClient, {
      taskId: fixture.taskId,
      sessionId: fixture.sessionId,
      expectedState: "WAITING_FOR_INPUT",
      message: "waiting for the post-reload composer prompt to settle",
      timeout: 60_000,
    });
    await session.expectChatResponseVisible(SIMPLE_RESPONSE, 1, { timeout: 30_000 });
  } finally {
    await fixture.dispose();
  }
}

export async function expectClaudeNotificationRecovery(
  testPage: Page,
  apiClient: ApiClient,
  seedData: SeedData,
  releaseFile: string,
  prCapture?: PrAssetCapture,
): Promise<void> {
  testPage.setDefaultTimeout(30_000);
  await expectBoundaryNotificationRecovery(testPage, apiClient, seedData, releaseFile, prCapture);
  await expectNoBoundaryNotificationRecovery(testPage, apiClient, seedData, releaseFile);
  await expectQueuedNotificationRecovery(testPage, apiClient, seedData, releaseFile);
}
