import { expect } from "@playwright/test";
import type { ApiClient } from "./api-client";

// v0.97.0 and current main share these production HTTP/WS request shapes.
// Capability errors stay fatal: no SQL seeding or current-backend fallback.
export async function waitForUpgradeTurn(
  api: ApiClient,
  taskId: string,
  sessionId: string,
  minimumResponses = 1,
) {
  await expect
    .poll(
      async () => {
        const messages = (await api.listSessionMessages(sessionId)).messages;
        return messages.filter((message) => message.content.includes("simple mock response"))
          .length;
      },
      { timeout: 90_000, message: `actual mock response for ${taskId}/${sessionId}` },
    )
    .toBeGreaterThanOrEqual(minimumResponses);
  await expect
    .poll(
      async () =>
        (await api.listTaskSessions(taskId)).sessions.find((s) => s.id === sessionId)?.state,
      { timeout: 90_000, message: `settled turn ${sessionId}` },
    )
    .toBe("WAITING_FOR_INPUT");
}
export async function sendUpgradeFollowup(api: ApiClient, taskId: string, sessionId: string) {
  const before = (await api.listSessionMessages(sessionId)).messages.filter((m) =>
    m.content.includes("simple mock response"),
  ).length;
  await api.addUserMessage(taskId, sessionId, "/e2e:simple-message");
  await waitForUpgradeTurn(api, taskId, sessionId, before + 1);
}

export async function stopActiveUpgradeTurn(
  api: Pick<
    ApiClient,
    "addUserMessage" | "listSessionMessages" | "listTaskSessions" | "stopSession"
  >,
  taskId: string,
  sessionId: string,
) {
  // RUNNING can be persisted before the mock agent receives the prompt.
  const marker = "Upgrade turn accepted";
  await api.addUserMessage(taskId, sessionId, `/e2e:cancel-hold ${marker}`);
  await expect
    .poll(
      async () => {
        const { messages } = await api.listSessionMessages(sessionId);
        return messages.some((m) => m.author_type === "agent" && m.content.trim() === marker);
      },
      { timeout: 30_000, message: `agent accepted the turn to stop in ${sessionId}` },
    )
    .toBe(true);
  await expect
    .poll(
      async () =>
        (await api.listTaskSessions(taskId)).sessions.find((s) => s.id === sessionId)?.state,
      { timeout: 30_000 },
    )
    .toBe("RUNNING");
  await api.stopSession({ session_id: sessionId });
}

// A session can reach WAITING_FOR_INPUT before its task is reconciled to REVIEW.
export async function moveUpgradeTask(
  api: Pick<ApiClient, "getTask" | "moveTask">,
  taskId: string,
  workflowId: string,
  sourceStepId: string,
  targetStepId: string,
) {
  await expect
    .poll(() => api.getTask(taskId), {
      timeout: 30_000,
      message: `task ${taskId} ready to move from ${sourceStepId}`,
    })
    .toMatchObject({ workflow_step_id: sourceStepId, state: "REVIEW" });
  await api.moveTask(taskId, workflowId, targetStepId);
}
