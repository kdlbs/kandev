import type { Page } from "@playwright/test";
import { expect, test } from "../../fixtures/test-base";
import type { SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import { SessionPage } from "../../pages/session-page";

async function openRealUsageTask(
  testPage: Page,
  apiClient: ApiClient,
  seedData: SeedData,
  title: string,
) {
  test.setTimeout(120_000);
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
  const sessionId = task.session_id ?? task.primary_session_id;
  if (!sessionId) throw new Error("The real usage scenario task has no session");
  const session = new SessionPage(testPage);
  await testPage.goto(`/t/${task.id}`);
  await session.waitForLoad();
  await session.waitForChatIdle({ timeout: 30_000 });
  await session.sendMessage("Reply briefly /with-usage");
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
  return { taskId: task.id, sessionId };
}

test("real host usage totals survive reload without route substitution", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}) => {
  await openRealUsageTask(testPage, apiClient, seedData, "Real live usage recovery desktop");
  const trigger = testPage.getByTestId("chat-status-bar").getByTestId("conversation-usage-trigger");
  await expect(trigger).toBeVisible({ timeout: 15_000 });
  await trigger.click();
  const popover = testPage.getByTestId("conversation-usage-popover");
  await expect(popover).toBeVisible();
  await expect(popover.getByTestId("usage-turn-summary")).toContainText("150", {
    timeout: 15_000,
  });
  await expect(popover).not.toContainText("Usage pending");

  await testPage.reload();
  const reloadedTrigger = testPage
    .getByTestId("chat-status-bar")
    .getByTestId("conversation-usage-trigger");
  await expect(reloadedTrigger).toBeVisible({ timeout: 15_000 });
  await reloadedTrigger.click();
  const refreshed = testPage.getByTestId("conversation-usage-popover");
  await expect(refreshed.getByTestId("usage-turn-summary")).toContainText("150", {
    timeout: 15_000,
  });
  await expect(refreshed).not.toContainText("Usage pending");
  await prCapture.screenshot("r2-real-desktop-usage", {
    caption:
      "Real host desktop usage popover after reload, from a committed mock-agent /with-usage turn",
  });
});
