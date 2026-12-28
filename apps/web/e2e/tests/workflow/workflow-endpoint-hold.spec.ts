import { expect, test } from "../../fixtures/test-base";
import { SessionPage } from "../../pages/session-page";
import { startWorkflowEndpointHoldScenario } from "./workflow-endpoint-hold.helpers";
import type { ApiClient } from "../../helpers/api-client";

const HOLD_NOTICE =
  "Step prompt on hold. Kandev couldn't confirm that this agent can signal completion in the reused conversation. Send it anyway, move the task, or continue in a new conversation.";

async function waitForAgentMarker(apiClient: ApiClient, sessionId: string, marker: string) {
  await expect
    .poll(
      async () => {
        const { messages } = await apiClient.listSessionMessages(sessionId);
        return messages.some(
          (message) => message.author_type === "agent" && message.content.includes(marker),
        );
      },
      { timeout: 45_000, message: `session ${sessionId} did not emit ${marker}` },
    )
    .toBe(true);
}

async function waitForWorkflowStep(
  apiClient: ApiClient,
  taskId: string,
  sessionId: string,
  stepId: string,
) {
  let latestStepId = "";
  await expect
    .poll(
      async () => {
        latestStepId = (await apiClient.getTask(taskId)).workflow_step_id ?? "";
        return latestStepId;
      },
      { timeout: 45_000, message: "Send Now did not complete the held workflow step" },
    )
    .toBe(stepId)
    .catch(async (error: Error) => {
      const [{ messages }, { turns }, history] = await Promise.all([
        apiClient.listSessionMessages(sessionId),
        apiClient.listSessionTurns(sessionId),
        apiClient.listWorkflowHistory(sessionId),
      ]);
      const recentMessages = messages.slice(-8).map((message) => ({
        author: message.author_type,
        type: message.type,
        turnId: message.turn_id,
        content: message.content.slice(0, 240),
        metadata: message.metadata,
      }));
      throw new Error(
        `${error.message}; latest step=${latestStepId}; turns=${JSON.stringify(turns)}; ` +
          `history=${JSON.stringify(history.history)}; messages=${JSON.stringify(recentMessages)}`,
      );
    });
}

test("holds an unattached reused prompt until Send Now reconnects the completion endpoint", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}) => {
  test.setTimeout(240_000);
  const scenario = await startWorkflowEndpointHoldScenario(apiClient, seedData);
  const session = new SessionPage(testPage);
  await testPage.goto(`/t/${scenario.taskId}`);
  await session.waitForLoad();
  const chat = session.activeChat();

  await expect(chat.getByText(HOLD_NOTICE, { exact: true })).toBeVisible();
  await testPage.reload();
  await session.waitForLoad();
  await expect(session.activeChat().getByText(HOLD_NOTICE, { exact: true })).toBeVisible();
  await prCapture.screenshot("desktop-held-prompt", {
    caption: "Held prompt and recovery guidance after reload",
  });

  const identity = await apiClient.getQueueSessionIdentity(scenario.taskId, scenario.sessionId);
  const queueStatus = await apiClient.getQueueStatus(identity);
  expect(queueStatus.entries).toHaveLength(1);
  expect(queueStatus.entries[0].metadata?.workflow_endpoint_held).toBe(true);
  expect((await apiClient.getTask(scenario.taskId)).workflow_step_id).toBe(scenario.heldStepId);

  await session.sendMessage(`e2e:message(${JSON.stringify(scenario.directReplyMarker)})`);
  await waitForAgentMarker(apiClient, scenario.sessionId, scenario.directReplyMarker);
  await expect(
    session.activeChat().getByText(scenario.directReplyMarker, { exact: true }),
  ).toBeVisible();
  expect((await apiClient.getTask(scenario.taskId)).workflow_step_id).toBe(scenario.heldStepId);
  await expect.poll(async () => (await apiClient.getQueueStatus(identity)).entries.length).toBe(1);

  const chip = session.activeChat().getByTestId("queue-chip");
  await chip.click();
  const panel = session.activeChat().getByTestId("queued-ghost-list");
  const heldRow = panel.getByTestId("queue-entry").filter({ hasText: scenario.heldPromptMarker });
  await expect(heldRow).toBeVisible();
  await heldRow.hover();
  await heldRow.getByTestId("queue-entry-send-now").click();

  await waitForAgentMarker(apiClient, scenario.sessionId, scenario.heldPromptMarker);
  await expect(
    session.activeChat().getByText(scenario.heldPromptMarker, { exact: true }),
  ).toBeVisible();
  await waitForWorkflowStep(apiClient, scenario.taskId, scenario.sessionId, scenario.doneStepId);
  await expect.poll(async () => (await apiClient.getQueueStatus(identity)).entries.length).toBe(0);
  await expect(heldRow).toHaveCount(0);
  const history = await apiClient.listWorkflowHistory(scenario.sessionId);
  expect(
    (history.history ?? []).filter((item) => item.to_step_id === scenario.doneStepId),
  ).toHaveLength(1);
});
