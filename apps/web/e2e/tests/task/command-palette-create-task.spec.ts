import { expect, test } from "../../fixtures/test-base";
import { useRegularMode } from "../../helpers/regular-mode";

useRegularMode();

// @covers AC-TASKS-KEYBOARD-ACTIONS-002.6
test("opens independent task creation from Dockview with the sidebar collapsed", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  const task = await apiClient.createTask(seedData.workspaceId, "Dockview palette source", {
    workflow_id: seedData.workflowId,
    workflow_step_id: seedData.startStepId,
    repository_ids: [seedData.repositoryId],
  });
  await testPage.goto(`/t/${task.id}`);
  await expect(testPage.getByTestId("dockview-task-layout")).toBeVisible();
  const sidebar = testPage.getByTestId("app-sidebar");
  if ((await sidebar.getAttribute("data-collapsed")) !== "true") {
    await sidebar.locator("[data-sidebar-toggle]").click();
  }
  await expect(sidebar).toHaveAttribute("data-collapsed", "true");
  const taskIds = async () =>
    (await apiClient.listTasks(seedData.workspaceId)).tasks.map(({ id }) => id).sort();
  const originalTaskIds = await taskIds();

  await testPage.keyboard.press(process.platform === "darwin" ? "Meta+k" : "Control+k");
  const palette = testPage.getByRole("dialog", { name: "Command Palette", exact: true });
  await expect(palette).toBeVisible();
  const command = palette.getByRole("option").filter({
    has: testPage.getByText("Create New Task", { exact: true }),
  });
  await expect(command).toHaveCount(1);
  const input = palette.getByRole("combobox");
  await input.fill("create task");
  await expect(command).toHaveAttribute("aria-selected", "true");
  await input.press("Enter");

  await expect(palette).toBeHidden();
  const form = testPage.getByTestId("create-task-dialog");
  await expect(form).toHaveCount(1);
  await expect(form).toBeVisible();
  await expect
    .poll(() => form.evaluate((node) => node.contains(document.activeElement)))
    .toBe(true);
  await form.getByRole("button", { name: "Cancel", exact: true }).click();
  await expect(form).toBeHidden();
  await expect(testPage).toHaveURL(new RegExp(`/t/${task.id}$`));
  expect(await taskIds()).toEqual(originalTaskIds);
});
