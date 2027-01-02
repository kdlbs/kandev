import { expect, test } from "../../fixtures/test-base";

test("phone unarchive shows the stored-file warning without exposing its path", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}) => {
  const task = await apiClient.createTask(seedData.workspaceId, "Phone unarchive warning", {
    workflow_id: seedData.workflowId,
    workflow_step_id: seedData.startStepId,
  });
  await apiClient.archiveTask(task.id);
  await testPage.goto(`/t/${task.id}`);

  const privatePath = "/private/task/workspace";
  await testPage.route(`**/api/v1/tasks/${task.id}/unarchive`, async (route) => {
    const response = await route.fetch();
    const body = (await response.json()) as Record<string, unknown>;
    await route.fulfill({
      response,
      json: {
        ...body,
        workspace_recovery: [{ task_id: task.id, status: "failed", message: privatePath }],
      },
    });
  });

  const unarchiveButton = testPage.getByTestId("task-unarchive-button");
  await expect(unarchiveButton).toBeVisible();
  await unarchiveButton.tap();
  await expect(unarchiveButton).toHaveCount(0);

  const toast = testPage.getByTestId("toast-message");
  await expect(toast).toContainText("Stored workspace files could not be restored.");
  await expect(toast).not.toContainText(privatePath);
  const toastBox = await toast.boundingBox();
  const viewport = testPage.viewportSize();
  expect(toastBox).not.toBeNull();
  expect(viewport).not.toBeNull();
  expect(toastBox!.x).toBeGreaterThanOrEqual(0);
  expect(toastBox!.x + toastBox!.width).toBeLessThanOrEqual(viewport!.width);
  expect(toastBox!.y).toBeGreaterThanOrEqual(0);
  expect(toastBox!.y + toastBox!.height).toBeLessThanOrEqual(viewport!.height);
  await expect
    .poll(() => testPage.evaluate(() => document.documentElement.scrollWidth))
    .toBeLessThanOrEqual(viewport!.width);
  await prCapture.screenshot("phone-unarchive-storage-warning", {
    locator: toast,
    caption: "The phone toast stays inside the viewport and reports the stored-file warning.",
  });
});
