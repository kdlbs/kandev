import { openPhoneTaskSwitcher } from "../../helpers/phone-task-navigation";
import { test, expect } from "../../fixtures/test-base";
import { SessionPage } from "../../pages/session-page";

test.describe("Desktop task-row menu grouping", () => {
  test("orders the groups and persists a priority choice", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    const sameWorkflowStep =
      seedData.steps.find((step) => step.id !== seedData.startStepId) ??
      (await apiClient.createWorkflowStep(seedData.workflowId, "Menu grouping second step", 1)).id;
    const targetWorkflow = await apiClient.createWorkflow(
      seedData.workspaceId,
      "Menu grouping target workflow",
    );
    const targetStep = await apiClient.createWorkflowStep(targetWorkflow.id, "Incoming", 0);
    const task = await apiClient.createTask(seedData.workspaceId, "Menu grouping root task", {
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
      priority: "high",
    });

    await testPage.goto(`/t/${task.id}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();

    const row = session.sidebarTaskItem(task.title).first();
    await expect(row).toBeVisible();
    await row.click({ button: "right" });

    const menu = testPage.locator('[data-slot="context-menu-content"][data-state="open"]').last();
    await expect(menu).toBeVisible();
    const labels = (await menu.locator(":scope > [role='menuitem']").allTextContents()).map(
      (text) => text.replace(/\s+/g, " ").trim(),
    );
    expect(labels).toEqual([
      "Pin",
      "Color",
      "Priority",
      "Edit",
      "Rename",
      "Add flag",
      "Duplicate",
      "Show in graph",
      "Create Subtask",
      "Nest under",
      "Link",
      "Move to",
      "Archive",
      "Delete",
    ]);

    const separators = menu.locator(":scope > [data-slot='context-menu-separator']");
    await expect(separators).toHaveCount(4);
    await menu.getByTestId("task-context-move-to").hover();
    await expect(testPage.getByTestId("task-context-move-step")).toBeVisible();
    await expect(testPage.getByTestId("task-context-change-workflow")).toBeVisible();
    await expect(testPage.getByTestId("task-context-change-workspace")).toBeVisible();
    await prCapture.screenshot("desktop-task-row-menu-grouping", {
      caption: "Desktop task-row actions grouped by purpose",
    });

    const priorityMenu = menu.getByTestId("task-context-priority");
    await expect(priorityMenu.locator(".tabler-icon-list-numbers")).toBeVisible();
    await priorityMenu.hover();
    const lowOption = testPage.getByTestId("task-context-priority-low");
    await expect(lowOption).toBeVisible();
    await lowOption.click();
    await expect.poll(async () => (await apiClient.getTask(task.id)).priority).toBe("low");

    await testPage.setViewportSize({ width: 767, height: 480 });
    expect(await testPage.evaluate(() => matchMedia("(pointer: fine)").matches)).toBe(true);
    await openPhoneTaskSwitcher(testPage, "click");
    const sheet = testPage.getByRole("dialog", { name: "Tasks", exact: true });
    const opener = sheet
      .getByTestId("sidebar-task-item")
      .filter({ hasText: task.title })
      .getByRole("button", { name: "Task actions" });
    const actionBox = await opener.boundingBox();
    expect(actionBox?.width).toBeGreaterThanOrEqual(44);
    expect(actionBox?.height).toBeGreaterThanOrEqual(44);
    await opener.click();
    const phoneActions = testPage.getByTestId("sidebar-task-action-sheet");
    await expect(phoneActions).toBeVisible();
    await phoneActions.getByRole("button", { name: "Close" }).click();
    await expect(phoneActions).toBeHidden();
    await testPage.keyboard.press("Escape");
    await expect(sheet).toBeHidden();

    await testPage.setViewportSize({ width: 768, height: 800 });
    await expect(phoneActions).toBeHidden();
    await session.sidebarTaskItem(task.title).first().click({ button: "right" });
    await expect(menu.getByRole("menuitem", { name: "Priority", exact: true })).toBeVisible();

    // Keep the move fixtures live in the test so the grouping assertion proves
    // both movement entries are admitted, not just the same-workflow branch.
    expect(sameWorkflowStep).toBeTruthy();
    expect(targetStep.id).toBeTruthy();
  });
});
