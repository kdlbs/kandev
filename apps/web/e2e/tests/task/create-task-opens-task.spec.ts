import { expect, test } from "../../fixtures/test-base";
import { waitForHttp } from "../../helpers/causal-waits";
import { useRegularMode } from "../../helpers/regular-mode";
import { KanbanPage } from "../../pages/kanban-page";

useRegularMode();

async function openBoardCreateDialog(board: KanbanPage, title: string) {
  const page = board.createTaskButton.page();
  await page.keyboard.press("Control+k");
  const palette = page.getByRole("dialog").filter({ has: page.getByRole("combobox") });
  const search = palette.getByRole("combobox");
  await search.fill("Create New Task");
  const createTaskCommand = palette.locator('[role="option"][data-value="task-create"]');
  await expect(createTaskCommand).toBeVisible();
  await createTaskCommand.click();

  const dialog = page.getByTestId("create-task-dialog");
  await expect(dialog).toBeVisible();
  await dialog.getByTestId("task-title-input").fill(title);
  await dialog.getByTestId("task-description-input").fill("/e2e:simple-message");
  return dialog;
}

test("opens a Board task once for agent start and plan mode", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}) => {
  test.setTimeout(120_000);
  const { settings: baseline } = await apiClient.getUserSettings();
  const titlePrefix = `Board open task ${Date.now()}`;
  try {
    await apiClient.saveUserSettings({
      auto_focus_new_tasks: true,
      agent_generated_task_titles: false,
    });
    const board = new KanbanPage(testPage);
    await board.goto(seedData.workflowId);
    const boardUrl = testPage.url();

    const title = `${titlePrefix} normal`;
    const dialog = await openBoardCreateDialog(board, title);
    await prCapture.screenshot("desktop-board-create-task-dialog", {
      caption: "Desktop Board create dialog with the selected executor label visible",
    });
    await expect(dialog.getByTestId("submit-start-agent")).toBeEnabled({ timeout: 30_000 });
    const created = waitForHttp(testPage, "POST", /^\/api\/v1\/tasks$/);
    await dialog.getByTestId("submit-start-agent").click();
    const response = await created;
    expect(response.ok()).toBe(true);
    const task = await response.json();
    await expect(dialog).toBeHidden();
    await expect(testPage).toHaveURL(new RegExp(`/t/${task.id}(?:\\?.*)?$`));

    await testPage.goBack();
    await expect(testPage).toHaveURL(boardUrl);
    await expect(dialog).toBeHidden();
    await expect(board.taskCardByTitle(title)).toBeVisible();
    await prCapture.screenshot("desktop-board-started-task-row", {
      caption: "Desktop Board after returning from the newly started task",
    });

    const planTitle = `${titlePrefix} plan`;
    const planDialog = await openBoardCreateDialog(board, planTitle);
    await expect(planDialog.getByTestId("submit-start-agent")).toBeEnabled({ timeout: 30_000 });
    await planDialog.getByTestId("submit-start-agent-chevron").click();
    const planMode = planDialog.getByTestId("submit-plan-mode");
    await expect(planMode).toBeVisible();
    const planRequest = waitForHttp(testPage, "POST", /^\/api\/v1\/tasks$/);
    await planMode.click();
    const planResponse = await planRequest;
    expect(planResponse.ok()).toBe(true);
    const planTask = await planResponse.json();
    await expect(planDialog).toBeHidden();
    await expect(testPage).toHaveURL(new RegExp(`/t/${planTask.id}.*layout=plan`));

    await testPage.goBack();
    await expect(testPage).toHaveURL(boardUrl);
    await expect(planDialog).toBeHidden();
    await expect(board.taskCardByTitle(planTitle)).toBeVisible();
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

test("keeps Board creation in place when focus is off", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}) => {
  const { settings: baseline } = await apiClient.getUserSettings();
  const title = `Board no focus ${Date.now()}`;
  const noAgentTitle = `Board create only ${Date.now()}`;
  try {
    await apiClient.saveUserSettings({
      auto_focus_new_tasks: false,
      agent_generated_task_titles: false,
    });
    const board = new KanbanPage(testPage);
    await board.goto(seedData.workflowId);
    const boardUrl = testPage.url();
    const dialog = await openBoardCreateDialog(board, title);
    await expect(dialog.getByTestId("submit-start-agent")).toBeEnabled({ timeout: 30_000 });
    const created = waitForHttp(testPage, "POST", /^\/api\/v1\/tasks$/);
    await dialog.getByTestId("submit-start-agent").click();
    expect((await created).ok()).toBe(true);
    await expect(dialog).toBeHidden();
    await expect(testPage).toHaveURL(boardUrl);
    await expect(board.taskCardByTitle(title)).toBeVisible();
    await prCapture.screenshot("desktop-board-no-focus-stays", {
      caption: "Desktop Board stays in place after starting a task with auto-focus disabled",
    });

    await apiClient.saveUserSettings({ auto_focus_new_tasks: true });
    await testPage.reload();
    await board.board.waitFor({ state: "visible" });
    const noAgentDialog = await openBoardCreateDialog(board, noAgentTitle);
    const noAgentRequest = waitForHttp(testPage, "POST", /^\/api\/v1\/tasks$/);
    await noAgentDialog.getByTestId("submit-start-agent-chevron").click();
    const createOnly = noAgentDialog.getByTestId("submit-create-without-agent");
    await expect(createOnly).toBeVisible();
    await createOnly.click();
    expect((await noAgentRequest).ok()).toBe(true);
    await expect(noAgentDialog).toBeHidden();
    await expect(testPage).toHaveURL(boardUrl);
    await expect(board.taskCardByTitle(noAgentTitle)).toBeVisible();
  } finally {
    const { tasks } = await apiClient.listTasks(seedData.workspaceId);
    for (const task of tasks.filter(
      (candidate) => candidate.title === title || candidate.title === noAgentTitle,
    )) {
      await apiClient.deleteTask(task.id);
    }
    await apiClient.saveUserSettings({
      auto_focus_new_tasks: baseline.auto_focus_new_tasks as boolean,
      agent_generated_task_titles: baseline.agent_generated_task_titles ?? true,
    });
  }
});
