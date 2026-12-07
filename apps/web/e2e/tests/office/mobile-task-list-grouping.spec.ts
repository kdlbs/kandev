import { test, expect } from "../../fixtures/office-fixture";

test.describe("Office task list on mobile", () => {
  test("searches, groups by priority, collapses a group, and opens a task", async ({
    testPage,
    apiClient,
    officeSeed,
  }) => {
    const token = `Mobile Group ${Date.now()}`;
    const highTask = await apiClient.createTask(officeSeed.workspaceId, `${token} High`, {
      workflow_id: officeSeed.workflowId,
      priority: "high",
    });
    const lowTask = await apiClient.createTask(officeSeed.workspaceId, `${token} Low`, {
      workflow_id: officeSeed.workflowId,
      priority: "low",
    });

    await testPage.goto("/office/tasks");
    await testPage.getByTestId("office-task-search").fill(token);
    await expect(testPage.getByTestId(`office-task-row-${highTask.id}`)).toBeVisible({
      timeout: 15_000,
    });
    await expect(testPage.getByTestId(`office-task-row-${lowTask.id}`)).toBeVisible();

    await testPage.getByTestId("office-task-mobile-view-settings-trigger").tap();
    const settings = testPage.getByTestId("office-task-mobile-view-settings");
    await expect(settings).toBeVisible();
    await settings.getByTestId("office-task-group-select").tap();
    await testPage.getByTestId("office-task-group-option-priority").tap();
    await testPage.keyboard.press("Escape");

    const highGroup = testPage.getByTestId("office-task-group-priority-high");
    const lowGroup = testPage.getByTestId("office-task-group-priority-low");
    await expect(highGroup).toBeVisible();
    await expect(highGroup.getByTestId("office-task-group-count-priority-high")).toHaveText("1");
    await expect(lowGroup.getByTestId(`office-task-row-${lowTask.id}`)).toBeVisible();

    await highGroup.getByTestId("office-task-group-toggle-priority-high").tap();
    await expect(highGroup.getByTestId(`office-task-row-${highTask.id}`)).toBeHidden();
    await expect(lowGroup.getByTestId(`office-task-row-${lowTask.id}`)).toBeVisible();

    await lowGroup.locator("[data-office-task-open]").tap();
    await expect(testPage).toHaveURL(new RegExp(`/office/tasks/${lowTask.id}$`));
    await expect(testPage.getByTestId("office-task-title")).toHaveText(`${token} Low`);
  });
});
