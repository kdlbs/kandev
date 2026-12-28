import { expect, test } from "../../fixtures/test-base";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import type { ApiClient } from "../../helpers/api-client";
import { SessionPage } from "../../pages/session-page";
import { startWorkflowEndpointHoldScenario } from "./workflow-endpoint-hold.helpers";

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

test("keeps the hold notice readable and lets a person send or move the task", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}) => {
  test.setTimeout(240_000);
  const scenario = await startWorkflowEndpointHoldScenario(apiClient, seedData, {
    signalOnSendNow: false,
  });
  const session = new SessionPage(testPage);
  await testPage.goto(`/t/${scenario.taskId}`);
  await session.waitForLoad();
  await expect(session.activeChat().getByText(HOLD_NOTICE, { exact: true })).toBeVisible();
  await assertNoDocumentHorizontalOverflow(testPage, "workflow endpoint hold notice on phone");
  await prCapture.screenshot("phone-held-prompt", {
    caption: "Held prompt and recovery guidance on a phone",
  });

  await testPage.reload();
  await session.waitForLoad();
  await expect(session.activeChat().getByText(HOLD_NOTICE, { exact: true })).toBeVisible();
  const identity = await apiClient.getQueueSessionIdentity(scenario.taskId, scenario.sessionId);
  await expect.poll(async () => (await apiClient.getQueueStatus(identity)).entries.length).toBe(1);

  await session.sendMessageViaButton(`e2e:message(${JSON.stringify(scenario.directReplyMarker)})`);
  await waitForAgentMarker(apiClient, scenario.sessionId, scenario.directReplyMarker);
  await expect(
    session.activeChat().getByText(scenario.directReplyMarker, { exact: true }),
  ).toBeVisible();
  expect((await apiClient.getTask(scenario.taskId)).workflow_step_id).toBe(scenario.heldStepId);

  const chat = session.activeChat();
  await chat.getByTestId("queue-chip").tap();
  const panel = chat.getByTestId("queued-ghost-list");
  const heldRow = panel.getByTestId("queue-entry").filter({ hasText: scenario.heldPromptMarker });
  await expect(heldRow).toBeVisible();
  await heldRow.getByTestId("queue-entry-send-now").tap();
  await waitForAgentMarker(apiClient, scenario.sessionId, scenario.heldPromptMarker);
  await expect(chat.getByText(scenario.heldPromptMarker, { exact: true })).toBeVisible();
  await expect(heldRow).toHaveCount(0);
  expect((await apiClient.getTask(scenario.taskId)).workflow_step_id).toBe(scenario.heldStepId);
  await assertNoDocumentHorizontalOverflow(testPage, "workflow endpoint hold queue on phone");

  await session.moveToWorkflowStep({ id: scenario.doneStepId, name: "Done" });
  await expect
    .poll(async () => (await apiClient.getTask(scenario.taskId)).workflow_step_id)
    .toBe(scenario.doneStepId);
});
