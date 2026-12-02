import { expect, test } from "../../fixtures/test-base";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import { useRegularMode } from "../../helpers/regular-mode";

useRegularMode();

// @covers AC-TASKS-KEYBOARD-ACTIONS-002.6
test("opens independent task creation from the phone palette", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  const task = await apiClient.createTask(seedData.workspaceId, "Phone palette source", {
    workflow_id: seedData.workflowId,
    workflow_step_id: seedData.startStepId,
    repository_ids: [seedData.repositoryId],
  });
  await testPage.goto(`/t/${task.id}`);
  await expect(testPage.getByTestId("mobile-task-picker-trigger")).toBeVisible();
  await testPage.getByTestId("app-nav-trigger").tap();
  await testPage
    .getByTestId("app-nav-sheet")
    .getByRole("button", { name: "Search tasks", exact: true })
    .tap();

  const palette = testPage.getByRole("dialog", { name: "Command Palette", exact: true });
  await palette.getByRole("tab", { name: "Commands", exact: true }).tap();
  await palette.getByRole("combobox").fill("create task");
  const command = palette.getByRole("option", { name: "Create New Task", exact: true });
  await expect(command).toBeVisible();
  expect((await command.boundingBox())!.height).toBeGreaterThanOrEqual(44);
  await command.tap();

  await expect(palette).toBeHidden();
  const form = testPage.getByTestId("create-task-dialog");
  await expect(form).toBeVisible();
  await expect
    .poll(() => form.evaluate((node) => node.contains(document.activeElement)))
    .toBe(true);
  await assertNoDocumentHorizontalOverflow(testPage);
  await form.getByRole("button", { name: "Cancel", exact: true }).tap();
  await expect(form).toBeHidden();
  await expect(testPage).toHaveURL(new RegExp(`/t/${task.id}$`));
});
