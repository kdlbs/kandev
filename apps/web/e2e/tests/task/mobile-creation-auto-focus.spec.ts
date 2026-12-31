import { test, expect } from "../../fixtures/test-base";
import { useRegularMode } from "../../helpers/regular-mode";
import { verifyCreationAutoFocus } from "./creation-auto-focus-helpers";
import { MobileKanbanPage } from "../../pages/mobile-kanban-page";
import { phoneTaskCreationAction } from "../../helpers/create-task-dialog";

useRegularMode();
test.setTimeout(180_000);
test("keeps mobile creation in context with a saved touch-accessible preference", async ({
  testPage,
  apiClient,
  seedData,
}, testInfo) => {
  expect(testPage.viewportSize()).toEqual(testInfo.project.use.viewport);
  expect(await testPage.evaluate(() => navigator.maxTouchPoints)).toBeGreaterThan(0);
  expect(await testPage.evaluate(() => matchMedia("(pointer: coarse)").matches)).toBe(true);
  await verifyCreationAutoFocus(testPage, apiClient, seedData.workspaceId, true);
});

test("follows a focused task's board step and leaves manual selection alone", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  const { settings: baseline } = await apiClient.getUserSettings();
  const { steps } = await apiClient.listWorkflowSteps(seedData.workflowId);
  const alternateStep = steps.find((step) => step.id !== seedData.startStepId);
  expect(alternateStep, "the E2E workflow needs a second step").toBeTruthy();
  if (!alternateStep) return;
  await apiClient.createTask(seedData.workspaceId, "Existing alternate step task", {
    workflow_id: seedData.workflowId,
    workflow_step_id: alternateStep.id,
  });

  const board = new MobileKanbanPage(testPage);
  const createOnBoard = async (title: string) => {
    await board.mobileFab.click();
    const dialog = testPage.getByTestId("create-task-dialog");
    await expect(dialog).toBeVisible();
    await dialog.getByTestId("task-title-input").fill(title);
    await dialog.getByTestId("task-description-input").fill("Follow the task's workflow step.");
    await phoneTaskCreationAction(dialog, "create-only", "click").then((submit) => submit.click());
    await expect(dialog).toBeHidden();
    return expect
      .poll(async () =>
        (await apiClient.listTasks(seedData.workspaceId)).tasks.find(
          (task) => task.title === title,
        ),
      )
      .toMatchObject({ workflow_step_id: seedData.startStepId });
  };
  const selectStep = async (name: string) => {
    await board.boardNavigator.tap();
    const drawer = testPage.getByTestId("mobile-board-navigator-drawer");
    const option = drawer.locator('[data-testid^="column-tab-"]').filter({ hasText: name });
    await expect(option).toHaveCount(1);
    await option.tap();
    await expect(board.boardNavigator).toContainText(name);
  };

  try {
    await apiClient.saveUserSettings({
      auto_focus_new_tasks: true,
      agent_generated_task_titles: false,
    });
    await board.goto();
    await selectStep(alternateStep.name);
    await createOnBoard("Focused board task");
    await expect(board.boardNavigator).toContainText(
      steps.find((step) => step.id === seedData.startStepId)!.name,
    );
    await expect(board.taskCardByTitle("Focused board task")).toBeInViewport();

    await apiClient.saveUserSettings({ auto_focus_new_tasks: false });
    await selectStep(alternateStep.name);
    await createOnBoard("Unfocused board task");
    await expect(board.boardNavigator).toContainText(alternateStep.name);
    // Every column stays mounted, so the new card exists but sits off screen.
    await expect(board.taskCardByTitle("Unfocused board task")).toHaveCount(1);
    await expect(board.taskCardByTitle("Unfocused board task")).not.toBeInViewport();
  } finally {
    await apiClient.saveUserSettings({
      auto_focus_new_tasks: baseline.auto_focus_new_tasks as boolean,
      agent_generated_task_titles: baseline.agent_generated_task_titles ?? true,
    });
  }
});
