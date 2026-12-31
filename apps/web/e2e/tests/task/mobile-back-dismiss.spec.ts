import { test, expect } from "../../fixtures/test-base";
import { MobileKanbanPage } from "../../pages/mobile-kanban-page";

async function expectNoOverlayHistory(testPage: import("@playwright/test").Page) {
  await expect
    .poll(() =>
      testPage.evaluate(() => {
        const state = window.history.state as Record<string, unknown> | null;
        return Boolean(state && "__kandevPhoneOverlay" in state);
      }),
    )
    .toBe(false);
}

async function openTaskFromBoard(
  testPage: import("@playwright/test").Page,
  mobile: MobileKanbanPage,
  taskId: string,
) {
  await mobile.goto();
  await mobile.taskCard(taskId).tap();
  await expect(testPage).toHaveURL(new RegExp(`/t/${taskId}(?:\\?|$)`));
}

test("Back closes task and navigation overlays without leaving a stale entry", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  const task = await apiClient.seedTask(seedData.workspaceId, "Back dismiss task", {
    workflow_id: seedData.workflowId,
    workflow_step_id: seedData.startStepId,
  });
  const mobile = new MobileKanbanPage(testPage);
  await openTaskFromBoard(testPage, mobile, task.task_id);

  await testPage.getByTestId("mobile-task-picker-trigger").tap();
  const context = testPage.getByTestId("mobile-task-context-drawer");
  await expect(context).toBeVisible();
  await testPage.goBack();
  await expect(context).toBeHidden();
  await expect(testPage).toHaveURL(new RegExp(`/t/${task.task_id}(?:\\?|$)`));

  const navigationTrigger = testPage.getByTestId("app-nav-trigger");
  await navigationTrigger.tap();
  const navigation = testPage.getByTestId("app-nav-sheet");
  await expect(navigation).toBeVisible();
  await testPage.getByRole("button", { name: "Close", exact: true }).tap();
  await expect(navigation).toBeHidden();
  await expectNoOverlayHistory(testPage);
  await testPage.goBack();
  await expect.poll(() => testPage.evaluate(() => window.location.pathname)).toBe("/");
});

test("Back closes task creation and a later Back returns to the previous route", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  const task = await apiClient.seedTask(seedData.workspaceId, "Back dismiss creation", {
    workflow_id: seedData.workflowId,
    workflow_step_id: seedData.startStepId,
  });
  const mobile = new MobileKanbanPage(testPage);
  await openTaskFromBoard(testPage, mobile, task.task_id);

  await testPage.getByTestId("app-nav-trigger").tap();
  await testPage.getByTestId("mobile-new-task-button").tap();
  const dialog = testPage.getByTestId("create-task-dialog");
  await expect(dialog).toBeVisible();
  await testPage.goBack();
  await expect(dialog).toBeHidden();
  await expect(testPage).toHaveURL(new RegExp(`/t/${task.task_id}(?:\\?|$)`));
  await expectNoOverlayHistory(testPage);
  await testPage.goBack();
  await expect.poll(() => testPage.evaluate(() => window.location.pathname)).toBe("/");
});

test("switching tasks from the context drawer leaves a clean Back route", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  const first = await apiClient.seedTask(seedData.workspaceId, "Back switch first task", {
    workflow_id: seedData.workflowId,
    workflow_step_id: seedData.startStepId,
  });
  const second = await apiClient.seedTask(seedData.workspaceId, "Back switch second task", {
    workflow_id: seedData.workflowId,
    workflow_step_id: seedData.startStepId,
  });
  const mobile = new MobileKanbanPage(testPage);
  await openTaskFromBoard(testPage, mobile, first.task_id);

  await testPage.getByTestId("mobile-task-picker-trigger").tap();
  const context = testPage.getByTestId("mobile-task-context-drawer");
  await context.getByTestId("mobile-context-switch-task").tap();
  const picker = testPage.getByRole("dialog", { name: "Tasks", exact: true });
  await expect(picker).toBeVisible();
  await picker.locator(`[data-task-row-id="${second.task_id}"]`).tap();
  await expect(testPage).toHaveURL(new RegExp(`/t/${second.task_id}(?:\\?|$)`));

  await testPage.goBack();
  await expect(testPage).toHaveURL(new RegExp(`/t/${first.task_id}(?:\\?|$)`));
  await expect(testPage.getByTestId("mobile-task-context-drawer")).toBeHidden();
  await expect(testPage.getByRole("dialog", { name: "Tasks", exact: true })).toBeHidden();
});
