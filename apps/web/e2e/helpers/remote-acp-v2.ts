import { expect, type Page } from "@playwright/test";
import type { BackendContext } from "../fixtures/backend";
import type { ApiClient } from "./api-client";
import { openTaskSession, waitForLatestSessionDone, waitForSessionDone } from "./session";

const COMPLETED = "ACP v2 completed response";

type RemoteACPV2Options = {
  apiClient: ApiClient;
  backend: BackendContext;
  testPage: Page;
  workspaceId: string;
  workflowId: string;
  startStepId: string;
  repositoryId: string;
  executorProfileId: string;
};

/**
 * Completes an ACP v2 turn on a remote executor, restarts the backend, and
 * completes a second turn on the restored remote session. Replies are counted
 * from persisted messages so a replay or duplicate answer fails the case.
 */
export async function expectRemoteACPV2TurnAcrossRestart(
  options: RemoteACPV2Options,
): Promise<void> {
  const { apiClient, backend, testPage, ...seed } = options;
  const { agents } = await apiClient.listAgents();
  const agent = agents.find((item) => item.name === "mock-agent");
  if (!agent) throw new Error("mock-agent is required");

  const profile = await apiClient.createAgentProfile(agent.id, "Remote ACP v2", {
    model: "mock-fast",
    auto_approve: true,
    env_vars: [{ key: "E2E_MOCK_AGENT_ACP_V2", value: "true" }],
  });
  let taskId: string | undefined;
  try {
    const task = await apiClient.createTaskWithAgent(
      seed.workspaceId,
      "Remote ACP v2",
      profile.id,
      {
        description: "/e2e:acp-v2-complete",
        workflow_id: seed.workflowId,
        workflow_step_id: seed.startStepId,
        repository_ids: [seed.repositoryId],
        executor_profile_id: seed.executorProfileId,
      },
    );
    taskId = task.id;
    const sessionId = task.session_id;
    if (!sessionId) throw new Error("Remote ACP v2 task has no session");

    await waitForLatestSessionDone(apiClient, task.id, 1, "Wait for the remote ACP v2 turn");
    const replyCount = async () => {
      const { messages } = await apiClient.listSessionMessages(sessionId);
      return messages.filter(
        (message) => message.author_type === "agent" && message.content.trim() === COMPLETED,
      ).length;
    };
    await expect.poll(replyCount, { timeout: 30_000 }).toBe(1);

    await backend.restart();
    const restored = await openTaskSession(testPage, task.id);
    await restored.composerReady();
    await restored.sendMessageViaButton("/e2e:acp-v2-complete");
    await expect
      .poll(replyCount, { timeout: 60_000, message: "restored remote ACP v2 reply persisted" })
      .toBe(2);
    await waitForSessionDone(
      apiClient,
      task.id,
      sessionId,
      "Wait for the restored remote ACP v2 turn",
      30_000,
    );
    const { messages } = await apiClient.listSessionMessages(sessionId);
    expect(
      messages.filter((message) => message.metadata?.kind === "model_selection_warning"),
    ).toHaveLength(0);
  } finally {
    if (taskId) await apiClient.deleteTask(taskId).catch(() => undefined);
    await apiClient.deleteAgentProfile(profile.id, true);
  }
}
