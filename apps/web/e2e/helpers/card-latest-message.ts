import { expect, type Locator } from "@playwright/test";
import type { SeedData } from "../fixtures/test-base";
import type { ApiClient } from "./api-client";
import { waitForSessionDone, waitForSessionState } from "./session";

export const LATEST_MESSAGE_ENV = { KANDEV_FEATURES_CARD_LATEST_MESSAGE: "true" };

export type AgentTask = { taskId: string; sessionId: string };

/** The strip at the bottom of a task card, and the parts a user reads. */
export function latestMessageStrip(card: Locator) {
  const strip = card.getByTestId("task-card-latest-message");
  return {
    strip,
    status: strip.getByTestId("task-card-latest-message-status"),
    text: strip.getByTestId("task-card-latest-message-text"),
  };
}

export async function expectLatestMessage(
  card: Locator,
  expected: { status: string; text: string },
): Promise<void> {
  const { status, text } = latestMessageStrip(card);
  await expect(text).toHaveText(expected.text, { timeout: 30_000 });
  await expect(status).toHaveText(expected.status, { timeout: 30_000 });
}

async function startAgentTask(
  apiClient: ApiClient,
  seedData: SeedData,
  title: string,
  script: string,
): Promise<AgentTask> {
  const task = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    title,
    seedData.agentProfileId,
    {
      description: script,
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    },
  );
  if (!task.session_id) throw new Error("createTaskWithAgent did not return a session_id");
  return { taskId: task.id, sessionId: task.session_id };
}

/** An agent that said `message` and ended its turn. */
export async function seedFinishedTurn(
  apiClient: ApiClient,
  seedData: SeedData,
  title: string,
  message: string,
): Promise<AgentTask> {
  const task = await startAgentTask(
    apiClient,
    seedData,
    title,
    `e2e:message(${JSON.stringify(message)})`,
  );
  await waitForSessionDone(
    apiClient,
    task.taskId,
    task.sessionId,
    "the agent should end its turn before the board is read",
    60_000,
  );
  return task;
}

/** An agent that said `message` and keeps working until the test stops it. */
export function seedWorkingTurn(
  apiClient: ApiClient,
  seedData: SeedData,
  title: string,
  message: string,
): Promise<AgentTask> {
  return startAgentTask(
    apiClient,
    seedData,
    title,
    `e2e:message(${JSON.stringify(message)})\ne2e:delay(120000)`,
  );
}

/** An agent that asks `question` and waits for the answer. */
export async function seedOpenQuestion(
  apiClient: ApiClient,
  seedData: SeedData,
  title: string,
  question: string,
): Promise<AgentTask> {
  const questions = [
    {
      id: "decision",
      title: "Decision",
      prompt: question,
      options: [
        { label: "Yes", description: "Go on" },
        { label: "No", description: "Stop here" },
      ],
    },
  ];
  const task = await startAgentTask(
    apiClient,
    seedData,
    title,
    `e2e:message("I have one question before I go on.")\ne2e:mcp:kandev:ask_user_question_kandev(${JSON.stringify({ questions })})`,
  );
  await waitForSessionState(apiClient, {
    taskId: task.taskId,
    sessionId: task.sessionId,
    expectedState: "WAITING_FOR_INPUT",
    message: "the agent should wait for the answer before the board is read",
    timeout: 60_000,
  });
  return task;
}

export async function stopAgentTask(apiClient: ApiClient, task: AgentTask): Promise<void> {
  await apiClient
    .stopSession({
      session_id: task.sessionId,
      reason: "latest-message e2e cleanup",
      force: true,
    })
    .catch(() => undefined);
}
