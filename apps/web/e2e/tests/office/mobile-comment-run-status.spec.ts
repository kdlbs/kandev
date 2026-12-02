import { expect, test } from "../../fixtures/office-fixture";

test("Office chat run details open by touch and fit the phone viewport", async ({
  testPage,
  apiClient,
  officeSeed,
  prCapture,
}) => {
  const task = await apiClient.createTask(officeSeed.workspaceId, "Chat activity on a phone", {
    workflow_id: officeSeed.workflowId,
  });
  const comment = await apiClient.seedComment({
    taskId: task.id,
    authorType: "user",
    authorId: "user",
    body: "Which jobs are ready to playtest?",
  });
  const { run_id: runId } = await apiClient.seedRun({
    agentProfileId: officeSeed.agentId,
    reason: "task_comment",
    status: "claimed",
    claimedAt: new Date().toISOString(),
    taskId: task.id,
    commentId: comment.comment_id,
    idempotencyKey: `task_comment:${comment.comment_id}`,
  });
  await apiClient.seedRunEvent({ runId, eventType: "runtime.action", level: "info" });

  await testPage.setViewportSize({ width: 390, height: 844 });
  await testPage.goto(`/office/tasks/${task.id}`);
  const badge = testPage.getByRole("button", { name: /Agent running/ });
  await expect(badge).toHaveAttribute("aria-expanded", "false");
  await badge.tap();
  await expect(testPage.getByText("Agent action recorded", { exact: true })).toBeVisible();
  await expect(badge).toContainText("Last activity");
  const link = testPage.getByRole("link", { name: "View run" });
  await expect(link).toBeVisible();
  const box = await link.boundingBox();
  expect(box?.x).toBeGreaterThanOrEqual(0);
  expect((box?.x ?? 0) + (box?.width ?? 0)).toBeLessThanOrEqual(390);
  await prCapture.screenshot("office-chat-run-activity-mobile", {
    caption: "Office chat shows recent run activity on a phone.",
  });
});
