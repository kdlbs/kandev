import { expect } from "@playwright/test";
import type { ApiClient } from "../../helpers/api-client";

type SessionSeed = {
  workspaceId: string;
  workflowId: string;
  startStepId: string;
  repositoryId: string;
};

export async function createMockFastSessionWithUnavailableEffort(
  apiClient: ApiClient,
  seedData: SessionSeed,
  title: string,
) {
  const { agents } = await apiClient.listAgents();
  const mockAgent = agents.find((agent) => agent.name === "mock-agent") ?? agents[0];
  if (!mockAgent)
    throw new Error("mock-agent is not available for unavailable launch setting test");

  const profile = await apiClient.createAgentProfile(
    mockAgent.id,
    `Unavailable effort ${Date.now()}`,
    {
      model: "mock-smart",
    },
  );
  const task = await apiClient.createTaskWithAgent(seedData.workspaceId, title, profile.id, {
    description: "/e2e:simple-message",
    workflow_id: seedData.workflowId,
    workflow_step_id: seedData.startStepId,
    repository_ids: [seedData.repositoryId],
  });
  if (!task.session_id) {
    await apiClient.deleteAgentProfile(profile.id, true);
    throw new Error("unavailable launch setting session was not created");
  }

  await expect
    .poll(
      async () => {
        const { session } = await apiClient.getTaskSession(task.session_id!);
        return session.state;
      },
      { timeout: 60_000, message: "mock-smart session did not finish its setup turn" },
    )
    .toMatch(/^(WAITING_FOR_INPUT|COMPLETED)$/);

  await apiClient.setSessionConfigOption(task.session_id, "effort", "max");
  await apiClient.setSessionModel(task.session_id, "mock-fast");
  return { taskId: task.id, sessionId: task.session_id, profileId: profile.id };
}

export async function expectPromptTurnAnswered(
  apiClient: ApiClient,
  sessionId: string,
  prompt: string,
  previousMessageIds: ReadonlySet<string>,
) {
  await expect
    .poll(
      async () => {
        const { messages } = await apiClient.listSessionMessages(sessionId);
        const userMessage = messages.find(
          (message) =>
            !previousMessageIds.has(message.id) &&
            message.author_type === "user" &&
            message.content === prompt,
        );
        return Boolean(
          userMessage?.turn_id &&
          messages.some(
            (message) =>
              !previousMessageIds.has(message.id) &&
              message.author_type === "agent" &&
              message.type !== "error" &&
              message.turn_id === userMessage.turn_id,
          ),
        );
      },
      {
        timeout: 45_000,
        message: `agent did not answer the prompt "${prompt}" in its turn`,
      },
    )
    .toBe(true);
}
