import { test, expect } from "../../fixtures/test-base";
import { expandDisplaySettingsGroup } from "../../helpers/display-settings";
import { KanbanPage } from "../../pages/kanban-page";

const RICH_TASK_TITLE = "Portable rich task";
const RICH_TASK_DESCRIPTION = "Rich rows retain this useful task context.";
const SEEDED_REPOSITORY_LABEL = "E2E Repo";

test.describe("Task listing display preferences", () => {
  test("restores Pipeline and List from the device-local view preference", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    await apiClient.createTask(seedData.workspaceId, "View restoration task", {
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
    });
    await testPage.goto("/");
    const kanban = new KanbanPage(testPage);
    await expect(kanban.board).toBeVisible();

    await kanban.viewTogglePipeline.click();
    await expect(kanban.viewTogglePipeline).toHaveAttribute("data-state", "on");
    await testPage.reload();
    await expect(kanban.viewTogglePipeline).toHaveAttribute("data-state", "on");

    await kanban.viewToggleKanban.click();
    await expect(kanban.viewToggleKanban).toHaveAttribute("data-state", "on");
    await testPage.getByTestId("task-listing-view-list").click();
    await expect(testPage).toHaveURL(/\/tasks/);
    await expect(testPage.getByTestId("tasks-list")).toBeVisible();

    await testPage.goto("/");
    await expect(testPage).toHaveURL(/\/tasks/);
    await expect(testPage.getByTestId("tasks-list")).toBeVisible();
  });

  test("persists rich List rows through the backend setting", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const task = await apiClient.createTask(seedData.workspaceId, RICH_TASK_TITLE, {
      description: RICH_TASK_DESCRIPTION,
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    });
    await apiClient.mockGitHubAssociateTaskPR({
      task_id: task.id,
      owner: "kandev",
      repo: "e2e-repo",
      pr_number: 42,
      pr_url: "https://github.com/kandev/e2e-repo/pull/42",
      pr_title: "Portable details",
      head_branch: "details",
      base_branch: "main",
      author_login: "e2e",
      state: "open",
      checks_state: "success",
      mergeable_state: "clean",
    });

    // This test's first assertion is about the default presentation. Set and
    // observe the backend value after seeding so an earlier settings update
    // cannot win a race with the page's initial boot payload.
    await apiClient.saveUserSettings({
      workspace_id: seedData.workspaceId,
      tasks_list_show_details: false,
    });
    await expect
      .poll(async () => (await apiClient.getUserSettings()).settings.tasks_list_show_details)
      .toBe(false);

    await testPage.goto("/tasks");
    const row = testPage.getByTestId("tasks-list-row").filter({ hasText: RICH_TASK_TITLE });
    await expect(row).toBeVisible();
    await expect(row).not.toContainText(RICH_TASK_DESCRIPTION);

    await testPage.getByTestId("task-listing-display-button").click();
    await expandDisplaySettingsGroup(testPage, "list-rows");
    await testPage.getByText("Show task details", { exact: true }).click();
    await expect(row).toContainText(SEEDED_REPOSITORY_LABEL);
    await expect(row).toContainText(RICH_TASK_DESCRIPTION);
    await expect(row.getByTestId(`pr-task-icon-${task.id}`)).toBeVisible();

    await expect
      .poll(async () => (await apiClient.getUserSettings()).settings.tasks_list_show_details)
      .toBe(true);
    await testPage.reload();
    await expect(row).toContainText(SEEDED_REPOSITORY_LABEL);
    await expect(row).toContainText(RICH_TASK_DESCRIPTION);
    await expect(row.getByTestId(`pr-task-icon-${task.id}`)).toBeVisible();
    await expect
      .poll(async () => (await apiClient.getUserSettings()).settings.tasks_list_show_details)
      .toBe(true);
  });

  test("carries search and supported scope when switching between Board and List", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const title = "Scope carries between task views";
    await apiClient.createTask(seedData.workspaceId, title, {
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    });
    await apiClient.saveUserSettings({
      workspace_id: seedData.workspaceId,
      workflow_filter_id: seedData.workflowId,
      repository_ids: [seedData.repositoryId],
    });

    await testPage.goto(
      `/?home=overview&workspaceId=${seedData.workspaceId}&workflowId=${seedData.workflowId}&q=${encodeURIComponent(title)}`,
    );
    const kanban = new KanbanPage(testPage);
    await expect(kanban.taskCardByTitle(title)).toBeVisible();
    await expect(testPage.getByPlaceholder("Search tasks...").first()).toHaveValue(title);

    await testPage.getByTestId("task-listing-view-list").click();
    await expect(testPage.getByTestId("tasks-list")).toBeVisible();
    await expect(testPage).toHaveURL((url) => {
      return (
        url.pathname === "/tasks" &&
        url.searchParams.get("q") === title &&
        url.searchParams.get("workflow") === seedData.workflowId &&
        url.searchParams.get("repository") === seedData.repositoryId
      );
    });
    await expect(testPage.getByTestId("tasks-list-row-title")).toContainText(title);

    await testPage.getByTestId("task-listing-view-board").click();
    await expect(kanban.board).toBeVisible();
    await expect(testPage).toHaveURL((url) => {
      return (
        url.pathname === "/" &&
        url.searchParams.get("q") === title &&
        url.searchParams.get("workspaceId") === seedData.workspaceId &&
        url.searchParams.get("workflowId") === seedData.workflowId
      );
    });
    await expect(kanban.taskCardByTitle(title)).toBeVisible();
    await expect(testPage.getByPlaceholder("Search tasks...").first()).toHaveValue(title);
    await expect
      .poll(async () => (await apiClient.getUserSettings()).settings.repository_ids)
      .toEqual([seedData.repositoryId]);
  });

  test("carries a repository from a direct List link to Board", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const linkedTitle = "Task from the linked repository";
    const unrelatedTitle = "Task outside the linked repository";
    const scope = {
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
    };
    await apiClient.createTask(seedData.workspaceId, linkedTitle, {
      ...scope,
      repository_ids: [seedData.repositoryId],
    });
    await apiClient.createTask(seedData.workspaceId, unrelatedTitle, scope);
    await apiClient.saveUserSettings({ workspace_id: seedData.workspaceId, repository_ids: [] });

    await testPage.goto(
      `/tasks?workspace=${seedData.workspaceId}&workflow=${seedData.workflowId}&repository=${seedData.repositoryId}`,
    );
    await expect(testPage.getByTestId("tasks-list-row-title")).toHaveText([linkedTitle]);
    await testPage.getByTestId("task-listing-view-board").click();

    const board = new KanbanPage(testPage);
    await expect(board.taskCardByTitle(linkedTitle)).toBeVisible();
    await expect(board.taskCardByTitle(unrelatedTitle)).toHaveCount(0);
    await expect
      .poll(async () => (await apiClient.getUserSettings()).settings.repository_ids)
      .toEqual([seedData.repositoryId]);
  });
});
