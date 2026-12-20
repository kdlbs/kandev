import { expect, test } from "../../fixtures/test-base";
import { SessionPage } from "../../pages/session-page";

test("phone: real host usage totals survive reload without route substitution", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}) => {
  test.setTimeout(120_000);
  const task = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    "Real live usage recovery phone",
    seedData.agentProfileId,
    {
      description: "/e2e:simple-message",
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    },
  );
  const sessionId = task.session_id ?? task.primary_session_id;
  if (!sessionId) throw new Error("The real usage scenario task has no session");
  const session = new SessionPage(testPage);
  await testPage.goto(`/t/${task.id}`);
  await session.waitForLoad();
  await session.waitForDirectInput();
  await session.sendMessageViaButton("Reply briefly /with-usage");
  await session.waitForChatIdle({ timeout: 30_000 });
  await expect
    .poll(
      async () => {
        const response = await testPage.request.get(
          `/api/v1/tasks/${task.id}/sessions/${sessionId}/usage`,
        );
        if (!response.ok()) return null;
        const totals = (await response.json()) as {
          tokens_total?: number;
          event_count?: number;
        };
        return { tokens: totals.tokens_total, events: totals.event_count };
      },
      { timeout: 30_000, message: "Waiting for the real committed session usage projection" },
    )
    .toEqual({ tokens: 150, events: 1 });

  const trigger = testPage.getByTestId("chat-status-bar").getByTestId("conversation-usage-trigger");
  await expect(trigger).toBeVisible({ timeout: 15_000 });
  await trigger.tap();
  const drawer = testPage.getByTestId("conversation-usage-drawer");
  await expect(drawer).toBeVisible();
  await expect(drawer.getByTestId("usage-turn-summary")).toContainText("150", {
    timeout: 15_000,
  });
  await expect(drawer).not.toContainText("Usage pending");

  await testPage.reload();
  const reloadedTrigger = testPage
    .getByTestId("chat-status-bar")
    .getByTestId("conversation-usage-trigger");
  await expect(reloadedTrigger).toBeVisible({ timeout: 15_000 });
  await reloadedTrigger.tap();
  const refreshed = testPage.getByTestId("conversation-usage-drawer");
  await expect(refreshed.getByTestId("usage-turn-summary")).toContainText("150", {
    timeout: 15_000,
  });
  const overflow = await testPage.evaluate(() => {
    const root = document.scrollingElement ?? document.documentElement;
    return root.scrollWidth > root.clientWidth + 1;
  });
  expect(overflow).toBe(false);
  await prCapture.screenshot("r2-real-phone-usage", {
    caption:
      "Real host phone usage drawer after reload, from a committed mock-agent /with-usage turn",
  });
});
