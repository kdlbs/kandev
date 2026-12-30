import type { Locator } from "@playwright/test";
import fs from "node:fs";
import { freezeCapacityRetries } from "./capacity-retry-clock";
import path from "node:path";
import { expect } from "@playwright/test";
import type { BackendContext } from "../fixtures/backend";
import type { SeedData } from "../fixtures/test-base";
import type { ApiClient } from "./api-client";
import type { SessionPage } from "../pages/session-page";
import { pollUntil } from "./poll-until";

type SessionMessage = Awaited<ReturnType<ApiClient["listSessionMessages"]>>["messages"][number];

export type MockACPTrace = {
  event: string;
  session_id: string;
  process_id: string;
  connection_id: string;
  prompt?: string;
  value?: string;
  scenario?: string;
  effect?: string;
  terminal_id?: string;
};

export async function createRetainedCapacityFixture(
  backend: BackendContext,
  apiClient: ApiClient,
  seedData: SeedData,
  scenario: string,
  options: { initialPrompt?: string; controlRetryClock?: boolean } = {},
) {
  const tracePath = path.join(backend.tmpDir, `retained-capacity-${Date.now()}.jsonl`);
  let profileId = "";
  let taskId = "";
  const dispose = async () => {
    try {
      if (taskId) await apiClient.deleteTask(taskId);
      if (profileId) await apiClient.deleteAgentProfile(profileId, true);
    } finally {
      fs.rmSync(tracePath, { force: true });
      await backend.restart();
    }
  };
  try {
    await backend.restart({ KANDEV_DEBUG_PPROF_ENABLED: "true" });
    if (options.controlRetryClock || scenario === "exhaust") await freezeCapacityRetries(backend);
    const { agents } = await apiClient.listAgents();
    const agent = agents.find((candidate) => candidate.name === "mock-agent");
    if (!agent) throw new Error("mock-agent was not registered");
    const profile = await apiClient.createAgentProfile(agent.id, `Capacity ${Date.now()}`, {
      model: "mock-fast",
      auto_fallback: false,
      env_vars: [{ key: "E2E_MOCK_AGENT_ACP_TRACE_FILE", value: tracePath }],
    });
    profileId = profile.id;
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      `Retained capacity ${scenario}`,
      profile.id,
      {
        description:
          options.initialPrompt ??
          (scenario === "exhaust" ? "/capacity-exhaust:100" : `/capacity-${scenario}`),
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
      },
    );
    taskId = task.id;
    if (!task.session_id) throw new Error("created task has no session ID");
    return { taskId, sessionId: task.session_id, tracePath, dispose };
  } catch (error) {
    try {
      await dispose();
    } catch (cleanupError) {
      console.warn("Retained capacity fixture cleanup failed", cleanupError);
    }
    throw error;
  }
}

export async function waitForRetainedTurnFailure(
  apiClient: ApiClient,
  sessionId: string,
  disposition?: string,
): Promise<SessionMessage> {
  return pollUntil(
    async () => {
      const { messages } = await apiClient.listSessionMessages(sessionId);
      return messages.find(
        (message) =>
          message.metadata?.runtime_retained === true &&
          (disposition === undefined || message.metadata.recovery_disposition === disposition),
      );
    },
    (message): message is SessionMessage => message !== undefined,
    180_000,
    `waiting for retained provider failure${disposition ? ` (${disposition})` : ""}`,
  );
}

export function readMockACPTrace(tracePath: string): MockACPTrace[] {
  const content = fs.readFileSync(tracePath, "utf8").trim();
  return content ? content.split("\n").map((line) => JSON.parse(line) as MockACPTrace) : [];
}

export function assertRetainedACPTrace(tracePath: string, expectedPrompts: number) {
  const records = readMockACPTrace(tracePath);
  const nativeRecords = records.filter((record) => record.session_id);
  expect(nativeRecords.length).toBeGreaterThan(0);
  for (const record of nativeRecords) {
    expect(record.process_id).toBeTruthy();
    expect(record.connection_id).toBeTruthy();
    expect(record.session_id).toBeTruthy();
  }
  expect(new Set(nativeRecords.map((record) => record.process_id)).size).toBe(1);
  expect(new Set(nativeRecords.map((record) => record.connection_id)).size).toBe(1);
  expect(new Set(nativeRecords.map((record) => record.session_id)).size).toBe(1);
  expect(records.filter((record) => record.event === "initialize")).toHaveLength(1);
  expect(records.filter((record) => record.event === "session_new")).toHaveLength(1);
  expect(records.filter((record) => record.event === "session_load")).toHaveLength(0);
  expect(records.filter((record) => record.event === "resume")).toHaveLength(0);
  expect(records.filter((record) => record.event === "prompt")).toHaveLength(expectedPrompts);
}

export function assertKnownFailedCommandCapacityACPTrace(tracePath: string) {
  const records = readMockACPTrace(tracePath);
  const prompts = records.filter((record) => record.event === "prompt");
  assertRetainedACPTrace(tracePath, 2);
  expect(
    prompts.filter((record) => record.prompt?.includes("/capacity-known-failed-command")),
  ).toHaveLength(1);
  expect(records.filter((record) => record.event === "known_command_failure")).toHaveLength(1);
}

export async function expectKnownFailedCommandVisible(session: SessionPage) {
  const chat = session.activeChat();
  const group = chat
    .getByTestId("activity-toggle")
    .filter({ hasText: /2 tool calls/ })
    .first();
  await expect(group).toBeVisible({ timeout: 30_000 });
  if ((await group.getAttribute("aria-expanded")) !== "true") {
    await group.click();
  }
  const command = chat.getByText("go test ./focused", { exact: true }).first();
  await expect(command).toBeVisible();
}

export async function waitForKnownFailedCommandMessage(apiClient: ApiClient, sessionId: string) {
  return pollUntil(
    async () => {
      const { messages } = await apiClient.listSessionMessages(sessionId);
      return messages.find((message) => {
        if (!message.type?.startsWith("tool_")) return false;
        const status = message.metadata?.status;
        if (status !== "error" && status !== "failed") return false;
        const title = String(message.metadata?.title ?? message.content ?? "");
        return /Run focused fixture command|go test \.\/focused/.test(title);
      });
    },
    (message): message is SessionMessage => message !== undefined,
    60_000,
    "waiting for the failed command tool result",
  );
}

export function assertCompletedCapacityACPTrace(tracePath: string, originalCommand: string) {
  const records = readMockACPTrace(tracePath);
  const prompts = records.filter((record) => record.event === "prompt");
  assertRetainedACPTrace(tracePath, 2);
  expect(prompts.filter((record) => record.prompt?.includes(originalCommand))).toHaveLength(1);
  const effects = records.filter((record) => record.event === "completed_side_effect");
  expect(effects).toHaveLength(1);
  expect(effects[0]).toMatchObject({ scenario: "completed-tools", effect: "fixture.txt" });
}

export async function expectCompletedCapacityProgress(session: SessionPage) {
  const retryNotice = session.transientRetryCard();
  const completedContinuation = session
    .activeChat()
    .getByText("Mock provider continued the unfinished request without repeating completed work.", {
      exact: true,
    });
  await expect
    .poll(
      async () => (await retryNotice.isVisible()) || (await completedContinuation.isVisible()),
      {
        timeout: 30_000,
        message: "the chat should show the pending retry or its completed continuation",
      },
    )
    .toBe(true);
}

export function assertRetainedFailureMessage(message: SessionMessage) {
  expect(message.content).toContain("Selected model is at capacity.");
  expect(message.metadata).toMatchObject({
    variant: "error",
    runtime_retained: true,
    recovery_actions: false,
  });
}

/** The row states the failure in plain words and keeps the provider reason in its details. */
export async function expectCapacityRow(errorRow: Locator) {
  await expect(errorRow).toContainText("The agent couldn't finish this turn.");
  const toggle = errorRow.getByTestId("turn-error-details-toggle");
  await toggle.click();
  await expect(errorRow.getByTestId("retained-turn-failure-details")).toContainText(
    "Selected model is at capacity.",
  );
  await toggle.click();
}

export async function expectRetainedTurnReady(session: SessionPage) {
  const errorRow = session.activeChat().getByTestId("session-recovery-action-message");
  await expect(errorRow).toHaveCount(1);
  await expectCapacityRow(errorRow);
  await expect(session.recoveryResumeButton()).toHaveCount(0);
  await session.expectRecoveryActionAbsent("recovery-fresh-button");
  await expect(session.activeChat().getByTestId("session-recovery-card")).toHaveCount(0);
  await expect(session.activeChat().getByTestId("chat-input-area")).toBeVisible();
  await expect(
    session.activeChat().getByRole("button", { name: "Session model settings" }),
  ).toBeVisible();
}
