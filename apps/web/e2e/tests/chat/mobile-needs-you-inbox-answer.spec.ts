// AC-UI-INBOX-TRIAGE-002.8: a quick answer also works on a phone
// on a phone-sized viewport, where rows and controls fall back to the 44px
// touch target (control-sizing.tsx's coarse-pointer breakpoint) instead of the
// desktop-density button. This mirrors needs-you-inbox-answer.spec.ts's
// desktop coverage rather than duplicating its assertions.
import { test, expect } from "../../fixtures/test-base";
import { waitForAgentMessage, waitForSessionState } from "../../helpers/session";
import { expectInboxToOpenQuickChat } from "./inbox-quick-chat-helpers";

const MIN_TOUCH_TARGET_PX = 44;

test.describe("Inbox answer flow on mobile", () => {
  test("quick-answering a row removes it and resumes the task without navigation", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    test.setTimeout(90_000);
    const title = "Mobile Inbox Quick Answer Flow";
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      title,
      seedData.agentProfileId,
      {
        description: "/e2e:clarification",
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
      },
    );
    if (!task.session_id) throw new Error("expected an active session for the Inbox answer flow");

    await waitForSessionState(apiClient, {
      taskId: task.id,
      sessionId: task.session_id,
      expectedState: "WAITING_FOR_INPUT",
      message: "clarification session should reach its blocking state before the Inbox is opened",
      timeout: 60_000,
    });

    await testPage.goto("/needs-you-inbox");

    const row = testPage.getByTestId("needs-you-inbox-row").filter({ hasText: title });
    await expect(row).toBeVisible({ timeout: 30_000 });
    const actions = row.getByTestId("inbox-row-actions");
    await actions.tap();
    const actionMenu = testPage.getByRole("menu");
    await expect(actionMenu).toBeVisible();
    await expect(actionMenu.getByRole("menuitem")).toHaveText([/^Open task/, /^Snooze/, "Dismiss"]);
    await prCapture.screenshot("phone-question-menu", {
      caption: "Phone question row menu orders Open task, Snooze, and Dismiss",
    });
    await testPage.keyboard.press("Escape");
    await expect(actions).toBeFocused();
    await prCapture.screenshot("phone-question-row", {
      caption: "Phone Inbox quick-answer row",
    });

    const answer = row.getByTestId("inbox-quick-answer").filter({ hasText: "PostgreSQL" });
    const answerBox = await answer.boundingBox();
    expect(answerBox, "quick answer should have a box").not.toBeNull();
    expect(answerBox!.height).toBeGreaterThanOrEqual(MIN_TOUCH_TARGET_PX);
    await answer.click();

    await expect(row).toHaveCount(0, { timeout: 15_000 });
    await waitForAgentMessage(apiClient, task.session_id, "You answered:", 30_000);

    // The document itself must not scroll horizontally on a phone viewport.
    const overflow = await testPage.evaluate(() => ({
      scrollWidth: document.documentElement.scrollWidth,
      clientWidth: document.documentElement.clientWidth,
    }));
    expect(overflow.scrollWidth).toBeLessThanOrEqual(overflow.clientWidth);
  });
});

// @covers AC-UI-INBOX-OPEN-TASK-001.1
test("opens the target Quick Chat from Inbox", async ({ testPage }) => {
  test.setTimeout(90_000);
  await expectInboxToOpenQuickChat(testPage, true);
});
