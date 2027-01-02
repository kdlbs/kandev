import { randomUUID } from "node:crypto";
import { expect, type Page } from "@playwright/test";
import type { ApiClient } from "../../helpers/api-client";
import type { SeedData } from "../../fixtures/test-base";
import { waitForSessionDone } from "../../helpers/session";

export async function seedLivePermissionTask(
  apiClient: ApiClient,
  seedData: SeedData,
  title: string,
  scenario: "/e2e:multi-permission" | "/e2e:permission-flow" = "/e2e:multi-permission",
): Promise<{ taskId: string; sessionId: string }> {
  const task = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    title,
    seedData.agentProfileId,
    {
      description: scenario,
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    },
  );
  if (!task.session_id) throw new Error("multi-permission task did not return a session");
  await expectPendingPermission(apiClient, task.session_id);
  return { taskId: task.id, sessionId: task.session_id };
}

export async function expectPendingPermission(apiClient: ApiClient, sessionId: string) {
  await expect
    .poll(
      async () => {
        const { messages } = await apiClient.listSessionMessages(sessionId);
        return messages.filter(
          (message) =>
            message.type === "permission_request" &&
            (message.metadata?.status === undefined || message.metadata.status === "pending"),
        ).length;
      },
      { timeout: 60_000, message: "a permission request should be pending" },
    )
    .toBeGreaterThan(0);
}

export async function seedUnansweredQuestion(
  apiClient: ApiClient,
  seedData: SeedData,
  title: string,
): Promise<{
  taskId: string;
  sourceSessionId: string;
  targetSessionId: string;
  pendingId: string;
}> {
  const task = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    title,
    seedData.agentProfileId,
    {
      description: "/e2e:simple-message",
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    },
  );
  if (!task.session_id) throw new Error("unanswered fixture did not create its target session");
  await waitForSessionDone(
    apiClient,
    task.id,
    task.session_id,
    "late-answer target session should be ready",
  );

  const firstTurn = new Date(Date.now() - 120_000).toISOString();
  const laterTurn = new Date(Date.now() - 60_000).toISOString();
  const { session_id: sourceSessionId } = await apiClient.seedTaskSession(task.id, {
    state: "COMPLETED",
    startedAt: firstTurn,
    completedAt: laterTurn,
  });
  await apiClient.setPrimarySession(task.session_id);
  const pendingId = `inbox-answer-${randomUUID()}`;
  const questionId = `question-${pendingId}`;
  await apiClient.seedSessionMessage(sourceSessionId, {
    type: "clarification_request",
    newTurn: true,
    turnStartedAt: firstTurn,
    turnCompletedAt: firstTurn,
    createdAt: firstTurn,
    metadata: {
      pending_id: pendingId,
      session_id: sourceSessionId,
      question_id: questionId,
      question_index: 0,
      question_total: 1,
      status: "pending",
      question: {
        id: questionId,
        title: "Choose a deployment target",
        prompt: "Which target should the task use?",
        allow_custom_text: false,
        options: [{ option_id: "target-staging", label: "Staging", description: "" }],
      },
    },
  });
  await apiClient.seedSessionMessage(sourceSessionId, {
    type: "message",
    content: "Starting a later turn without answering the earlier question.",
    newTurn: true,
    turnStartedAt: laterTurn,
    createdAt: laterTurn,
  });
  return {
    taskId: task.id,
    sourceSessionId,
    targetSessionId: task.session_id,
    pendingId,
  };
}

export async function routeOnePermissionRespondFailure(page: Page) {
  let shouldFail = false;
  let failureCount = 0;
  await page.routeWebSocket(/\/ws(?:\?.*)?$/, (client) => {
    const server = client.connectToServer();
    client.onMessage((message) => {
      if (typeof message !== "string") {
        server.send(message);
        return;
      }
      const forwarded: string[] = [];
      for (const part of message.split("\n")) {
        if (!part.trim()) continue;
        let frame: { id?: unknown; action?: unknown; type?: unknown } | null = null;
        try {
          frame = JSON.parse(part) as { id?: unknown; action?: unknown; type?: unknown };
        } catch {
          forwarded.push(part);
          continue;
        }
        if (
          shouldFail &&
          frame !== null &&
          frame.type === "request" &&
          frame.action === "permission.respond" &&
          typeof frame.id === "string"
        ) {
          shouldFail = false;
          failureCount += 1;
          client.send(
            JSON.stringify({
              id: frame.id,
              type: "error",
              payload: {
                code: "temporary_failure",
                message: "Temporary permission delivery failure",
              },
            }),
          );
        } else {
          forwarded.push(part);
        }
      }
      if (forwarded.length > 0) server.send(forwarded.join("\n"));
    });
    server.onMessage((message) => client.send(message));
  });
  return {
    failNext: () => {
      shouldFail = true;
    },
    failureCount: () => failureCount,
  };
}
