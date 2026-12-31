import { expect } from "@playwright/test";
import type { BackendContext } from "../fixtures/backend";
import type { SeedData } from "../fixtures/test-base";
import type { ApiClient } from "./api-client";
import { advanceCapacityRetries, freezeCapacityRetries } from "./capacity-retry-clock";
import { pollUntil } from "./poll-until";
import type { SessionPage } from "../pages/session-page";

const OPENCODE_AGENT_NAME = "opencode-acp";

export const STORAGE_FAILURE_MESSAGE = "Internal error: Failed to execute statement";
export const STORAGE_RECOVERY_TEXT = "OpenCode recovered after the storage failure.";

type SessionMessage = Awaited<ReturnType<ApiClient["listSessionMessages"]>>["messages"][number];

export async function createOpenCodeStorageFixture(
  backend: BackendContext,
  apiClient: ApiClient,
  seedData: SeedData,
  command: string,
) {
  let profileId = "";
  let taskId = "";
  const dispose = async () => {
    try {
      if (taskId) await apiClient.deleteTask(taskId);
      if (profileId) await apiClient.deleteAgentProfile(profileId, true);
    } finally {
      await backend.restart();
    }
  };
  try {
    await backend.restart({
      KANDEV_DEBUG_PPROF_ENABLED: "true",
      KANDEV_MOCK_PROVIDERS: OPENCODE_AGENT_NAME,
    });
    await freezeCapacityRetries(backend);
    const { agents } = await apiClient.listAgents();
    const agent = agents.find((candidate) => candidate.name === OPENCODE_AGENT_NAME);
    if (!agent) throw new Error("opencode-acp was not registered");
    const profile = await apiClient.createAgentProfile(agent.id, `OpenCode storage ${Date.now()}`, {
      model: "mock-fast",
      auto_fallback: false,
    });
    profileId = profile.id;
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      `OpenCode storage ${Date.now()}`,
      profile.id,
      {
        description: command,
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
      },
    );
    taskId = task.id;
    if (!task.session_id) throw new Error("created task has no session ID");
    return { taskId, sessionId: task.session_id, dispose };
  } catch (error) {
    try {
      await dispose();
    } catch (cleanupError) {
      console.warn("OpenCode storage fixture cleanup failed", cleanupError);
    }
    throw error;
  }
}

export async function waitForStorageRetryNotice(
  apiClient: ApiClient,
  sessionId: string,
  attempt: number,
) {
  return pollUntil(
    async () => {
      const { messages } = await apiClient.listSessionMessages(sessionId);
      return messages.find(
        (message) =>
          message.metadata?.retrying === true &&
          message.metadata?.failure_code === "agent_storage_unavailable" &&
          message.metadata?.recovery_phase === "waiting" &&
          message.metadata?.attempt === attempt,
      );
    },
    (message): message is SessionMessage => message !== undefined,
    60_000,
    `waiting for storage retry notice attempt ${attempt}`,
  );
}

export async function advanceStorageRetry(
  backend: BackendContext,
  apiClient: ApiClient,
  sessionId: string,
  attempt: number,
) {
  const notice = await waitForStorageRetryNotice(apiClient, sessionId, attempt);
  await advanceCapacityRetries(backend, Number(notice.metadata?.retry_in_seconds) || 0);
  return notice;
}

export async function driveStorageRetries(
  backend: BackendContext,
  apiClient: ApiClient,
  sessionId: string,
  firstAttempt: number,
  lastAttempt: number,
) {
  for (let attempt = firstAttempt; attempt <= lastAttempt; attempt++) {
    await advanceStorageRetry(backend, apiClient, sessionId, attempt);
  }
}

export function storageNotice(session: SessionPage) {
  return session.activeChat().getByTestId("store-failure-notice");
}

export function reconnectingNotice(session: SessionPage) {
  return session
    .activeChat()
    .locator('[data-testid="store-failure-notice"][data-state="retrying"]');
}

export function pausedNotice(session: SessionPage) {
  return session.activeChat().locator('[data-testid="store-failure-notice"][data-state="stopped"]');
}

export async function waitForStorageExhausted(apiClient: ApiClient, sessionId: string) {
  return pollUntil(
    async () => {
      const { messages } = await apiClient.listSessionMessages(sessionId);
      return messages.find(
        (message) =>
          message.metadata?.runtime_retained === true &&
          message.metadata?.failure_code === "agent_storage_unavailable" &&
          message.metadata?.recovery_disposition === "exhausted",
      );
    },
    (message): message is SessionMessage => message !== undefined,
    120_000,
    "waiting for exhausted OpenCode storage failure",
  );
}

export async function waitForStorageRecovery(apiClient: ApiClient, sessionId: string) {
  return pollUntil(
    async () => {
      const { messages } = await apiClient.listSessionMessages(sessionId);
      return messages.find(
        (message) =>
          message.author_type === "agent" && message.content?.includes(STORAGE_RECOVERY_TEXT),
      );
    },
    (message): message is SessionMessage => message !== undefined,
    60_000,
    "waiting for OpenCode storage recovery output",
  );
}

export async function visibleUserContinueMessages(apiClient: ApiClient, sessionId: string) {
  const { messages } = await apiClient.listSessionMessages(sessionId);
  return messages.filter(
    (message) => message.author_type === "user" && message.content === "continue",
  );
}

export async function expectStorageControlsTouchSized(row: ReturnType<typeof pausedNotice>) {
  for (const testId of [
    "store-failure-details-toggle",
    "store-failure-continue-button",
    "store-failure-copy-button",
    "store-failure-dismiss-button",
  ]) {
    const box = await row.getByTestId(testId).boundingBox();
    expect(box?.height ?? 0, `${testId} height`).toBeGreaterThanOrEqual(44);
  }
  await expect(row.getByTestId("store-failure-paused-message")).toHaveCSS(
    "overflow-wrap",
    /anywhere|break-word/,
  );
  expect(await row.evaluate((element) => element.scrollWidth <= element.clientWidth + 1)).toBe(
    true,
  );
}
