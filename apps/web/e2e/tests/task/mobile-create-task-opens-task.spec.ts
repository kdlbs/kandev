import { expect, test } from "../../fixtures/test-base";
import { waitForHttp } from "../../helpers/causal-waits";
import { phoneTaskCreationAction } from "../../helpers/create-task-dialog";
import { useRegularMode } from "../../helpers/regular-mode";
import { openPhoneList } from "./mobile-list-helpers";

useRegularMode();

async function openMobileCreateDialog(page: Parameters<typeof openPhoneList>[0], title: string) {
  await page.getByTestId("mobile-fab").tap();
  const dialog = page.getByTestId("create-task-dialog");
  await expect(dialog).toBeVisible();
  await dialog.getByTestId("task-title-input").fill(title);
  await dialog.getByTestId("task-description-input").fill("/e2e:simple-message");
  return dialog;
}

test("starts a task from the phone List and opens it once", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}) => {
  test.setTimeout(120_000);
  const { settings: baseline } = await apiClient.getUserSettings();
  const titlePrefix = `Phone List open task ${Date.now()}`;
  try {
    await apiClient.saveUserSettings({
      auto_focus_new_tasks: true,
      agent_generated_task_titles: false,
    });
    await openPhoneList(testPage);
    const listUrl = testPage.url();

    const title = `${titlePrefix} normal`;
    const dialog = await openMobileCreateDialog(testPage, title);
    const created = waitForHttp(testPage, "POST", /^\/api\/v1\/tasks$/);
    await dialog.getByTestId("submit-start-agent").tap();
    const response = await created;
    expect(response.ok()).toBe(true);
    const task = await response.json();
    await expect(dialog).toBeHidden();
    await expect(testPage).toHaveURL(new RegExp(`/t/${task.id}(?:\\?.*)?$`));

    await testPage.goBack();
    await expect(testPage).toHaveURL(listUrl);
    await expect(dialog).toBeHidden();
    const startedRow = testPage
      .getByTestId("mobile-tasks-list-scroll")
      .locator(`[data-task-row-id="${task.id}"]`);
    await expect(startedRow).toBeVisible();
    if (prCapture.capturing) {
      await startedRow.scrollIntoViewIfNeeded();
      await prCapture.screenshot("phone-list-started-task-row", {
        caption: "Phone List after returning from the newly started task",
        locator: startedRow,
      });
    }
    expect((await apiClient.listTasks(seedData.workspaceId)).tasks).toContainEqual(
      expect.objectContaining({ id: task.id, title }),
    );

    const planTitle = `${titlePrefix} plan`;
    const planDialog = await openMobileCreateDialog(testPage, planTitle);
    const planRequest = waitForHttp(testPage, "POST", /^\/api\/v1\/tasks$/);
    const planAction = await phoneTaskCreationAction(planDialog, "plan", "tap");
    await planAction.tap();
    const planResponse = await planRequest;
    expect(planResponse.ok()).toBe(true);
    const planTask = await planResponse.json();
    await expect(planDialog).toBeHidden();
    await expect(testPage).toHaveURL(new RegExp(`/t/${planTask.id}.*layout=plan`));

    await testPage.goBack();
    await expect(testPage).toHaveURL(listUrl);
    await expect(planDialog).toBeHidden();
    expect((await apiClient.listTasks(seedData.workspaceId)).tasks).toContainEqual(
      expect.objectContaining({ id: planTask.id, title: planTitle }),
    );
  } finally {
    const { tasks } = await apiClient.listTasks(seedData.workspaceId);
    for (const task of tasks.filter((candidate) => candidate.title.startsWith(titlePrefix))) {
      await apiClient.deleteTask(task.id);
    }
    await apiClient.saveUserSettings({
      auto_focus_new_tasks: baseline.auto_focus_new_tasks as boolean,
      agent_generated_task_titles: baseline.agent_generated_task_titles ?? true,
    });
  }
});

test("creates a phone List task without starting an agent in place", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}) => {
  const { settings: baseline } = await apiClient.getUserSettings();
  const title = `Phone List create only ${Date.now()}`;
  try {
    await apiClient.saveUserSettings({
      auto_focus_new_tasks: true,
      agent_generated_task_titles: false,
    });
    await openPhoneList(testPage);
    const listUrl = testPage.url();
    const dialog = await openMobileCreateDialog(testPage, title);
    const created = waitForHttp(testPage, "POST", /^\/api\/v1\/tasks$/);
    const createOnly = await phoneTaskCreationAction(dialog, "create-only", "tap");
    await createOnly.tap();
    const response = await created;
    expect(response.ok()).toBe(true);
    await expect(dialog).toBeHidden();
    await expect(testPage).toHaveURL(listUrl);
    await expect(testPage.getByText(title, { exact: true }).first()).toBeVisible();
    if (prCapture.capturing) {
      await prCapture.screenshot("phone-list-create-only-stays", {
        caption: "Phone List stays in place after creating a task without starting an agent",
      });
    }
  } finally {
    const { tasks } = await apiClient.listTasks(seedData.workspaceId);
    for (const task of tasks.filter((candidate) => candidate.title === title)) {
      await apiClient.deleteTask(task.id);
    }
    await apiClient.saveUserSettings({
      auto_focus_new_tasks: baseline.auto_focus_new_tasks as boolean,
      agent_generated_task_titles: baseline.agent_generated_task_titles ?? true,
    });
  }
});
