import { execSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";
import { test, expect } from "../../fixtures/test-base";
import { waitForFiniteAnimations } from "../../helpers/animations";
import type { Locator, Page } from "@playwright/test";
import { selectOnlyListFilterOption } from "../../helpers/display-settings";
import type { WorkflowStep } from "../../../lib/types/http";

const TASK_VISIBLE_TIMEOUT = 10_000;

function findStartStep(steps: WorkflowStep[]): WorkflowStep {
  return steps.find((s) => s.is_start_step) ?? steps[0];
}

async function gotoTasksPage(page: Page): Promise<void> {
  await page.goto("/tasks");
  // Wait for a header landmark instead of networkidle — persistent WebSocket
  // connections can keep the network "active" and make networkidle unreliable.
  await page.getByTestId("task-listing-view-list").waitFor();
}

function taskInList(page: Page, title: string): Locator {
  return page.getByTestId("tasks-list").getByText(title);
}

async function selectWorkflowFilter(page: Page, optionLabel: string): Promise<void> {
  await selectOnlyListFilterOption(page, "tasks-list-workflow-filter", optionLabel);
}

async function selectRepositoryFilter(page: Page, optionLabel: string): Promise<void> {
  await selectOnlyListFilterOption(page, "tasks-list-repository-filter", optionLabel);
}

async function openTaskListFilterPanel(page: Page): Promise<Locator> {
  const panel = page.getByTestId("task-listing-filter-content");
  if (!(await panel.isVisible())) await page.getByTestId("task-listing-filter-button").click();
  await expect(panel).toBeVisible();
  return panel;
}

async function createLocalRepo(tmpDir: string, name: string): Promise<string> {
  const repoDir = path.join(tmpDir, "repos", name);
  fs.mkdirSync(repoDir, { recursive: true });
  const gitEnv = {
    ...process.env,
    HOME: tmpDir,
    GIT_AUTHOR_NAME: "E2E Test",
    GIT_AUTHOR_EMAIL: "e2e@test.local",
    GIT_COMMITTER_NAME: "E2E Test",
    GIT_COMMITTER_EMAIL: "e2e@test.local",
  };
  execSync("git init -b main", { cwd: repoDir, env: gitEnv });
  execSync('git commit --allow-empty -m "init"', { cwd: repoDir, env: gitEnv });
  return repoDir;
}

test.describe("Task list display filters", () => {
  // The testPage fixture resets workflow_filter_id between tests but not
  // repository_ids — clear it so a leftover repo filter doesn't hide tasks
  // in subsequent test files (e.g. task-list.spec.ts).
  test.afterEach(async ({ apiClient, seedData }) => {
    await apiClient.saveUserSettings({
      workspace_id: seedData.workspaceId,
      workflow_filter_id: seedData.workflowId,
      repository_ids: [],
    });
  });

  test("workflow filter narrows the list to the selected workflow", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const workflowB = await apiClient.createWorkflow(seedData.workspaceId, "Workflow B", "simple");
    const stepsB = (await apiClient.listWorkflowSteps(workflowB.id)).steps;
    const startB = findStartStep(stepsB);

    await apiClient.createTask(seedData.workspaceId, "Alpha task", {
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
    });
    await apiClient.createTask(seedData.workspaceId, "Beta task", {
      workflow_id: workflowB.id,
      workflow_step_id: startB.id,
    });

    await gotoTasksPage(testPage);

    // testPage fixture pre-selects seedData.workflowId — only Alpha is visible initially.
    await expect(taskInList(testPage, "Alpha task")).toBeVisible({ timeout: TASK_VISIBLE_TIMEOUT });
    await expect(taskInList(testPage, "Beta task")).not.toBeVisible();

    await selectWorkflowFilter(testPage, "Workflow B");

    await expect(taskInList(testPage, "Beta task")).toBeVisible({ timeout: TASK_VISIBLE_TIMEOUT });
    await expect(taskInList(testPage, "Alpha task")).not.toBeVisible();
  });

  test("'All Workflows' shows tasks from every workflow", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const workflowB = await apiClient.createWorkflow(seedData.workspaceId, "Workflow B", "simple");
    const stepsB = (await apiClient.listWorkflowSteps(workflowB.id)).steps;
    const startB = findStartStep(stepsB);

    await apiClient.createTask(seedData.workspaceId, "Alpha task", {
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
    });
    await apiClient.createTask(seedData.workspaceId, "Beta task", {
      workflow_id: workflowB.id,
      workflow_step_id: startB.id,
    });

    await gotoTasksPage(testPage);
    await expect(taskInList(testPage, "Alpha task")).toBeVisible({ timeout: TASK_VISIBLE_TIMEOUT });
    await expect(taskInList(testPage, "Beta task")).not.toBeVisible();

    await selectWorkflowFilter(testPage, "All Workflows");

    await expect(taskInList(testPage, "Alpha task")).toBeVisible({ timeout: TASK_VISIBLE_TIMEOUT });
    await expect(taskInList(testPage, "Beta task")).toBeVisible({ timeout: TASK_VISIBLE_TIMEOUT });
  });

  test("'All Workflows' is preserved when navigating with workspace query param", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const workflowB = await apiClient.createWorkflow(seedData.workspaceId, "Workflow B", "simple");
    const stepsB = (await apiClient.listWorkflowSteps(workflowB.id)).steps;
    const startB = findStartStep(stepsB);

    await apiClient.createTask(seedData.workspaceId, "Alpha task", {
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
    });
    await apiClient.createTask(seedData.workspaceId, "Beta task", {
      workflow_id: workflowB.id,
      workflow_step_id: startB.id,
    });

    // Persist "All Workflows" (empty workflow_filter_id) before navigating.
    await apiClient.saveUserSettings({
      workspace_id: seedData.workspaceId,
      workflow_filter_id: "",
    });

    // Navigate to /tasks with the workspace query param — the SSR resolver
    // must not silently fall back to the first workflow when "All Workflows"
    // is the saved selection.
    await testPage.goto(`/tasks?workspace=${seedData.workspaceId}`);
    await testPage.getByTestId("task-listing-view-list").waitFor();

    await expect(taskInList(testPage, "Alpha task")).toBeVisible({ timeout: TASK_VISIBLE_TIMEOUT });
    await expect(taskInList(testPage, "Beta task")).toBeVisible({ timeout: TASK_VISIBLE_TIMEOUT });
  });

  test("repository filter narrows the list to the selected repository", async ({
    testPage,
    apiClient,
    seedData,
    backend,
  }) => {
    // Repository names are unique per test because the e2e reset endpoint
    // doesn't clear repositories — they persist across tests in the worker.
    const repoName = "Repo Filter T3";
    const repoPath = await createLocalRepo(backend.tmpDir, "e2e-repo-filter-t3");
    const otherRepo = await apiClient.createRepository(seedData.workspaceId, repoPath, "main", {
      name: repoName,
    });

    await apiClient.createTask(seedData.workspaceId, "Task on seed repo", {
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    });
    await apiClient.createTask(seedData.workspaceId, "Task on other repo", {
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [otherRepo.id],
    });
    await apiClient.createTask(seedData.workspaceId, "Task with no repo", {
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
    });

    await gotoTasksPage(testPage);
    await expect(taskInList(testPage, "Task on seed repo")).toBeVisible({
      timeout: TASK_VISIBLE_TIMEOUT,
    });
    await expect(taskInList(testPage, "Task on other repo")).toBeVisible();
    await expect(taskInList(testPage, "Task with no repo")).toBeVisible();

    await selectRepositoryFilter(testPage, repoName);

    await expect(taskInList(testPage, "Task on other repo")).toBeVisible({
      timeout: TASK_VISIBLE_TIMEOUT,
    });
    await expect(taskInList(testPage, "Task on seed repo")).not.toBeVisible();
    await expect(taskInList(testPage, "Task with no repo")).not.toBeVisible();
  });

  test("'All repositories' restores tasks across all repositories", async ({
    testPage,
    apiClient,
    seedData,
    backend,
  }) => {
    const repoName = "Repo Filter T4";
    const repoPath = await createLocalRepo(backend.tmpDir, "e2e-repo-filter-t4");
    const otherRepo = await apiClient.createRepository(seedData.workspaceId, repoPath, "main", {
      name: repoName,
    });

    await apiClient.createTask(seedData.workspaceId, "Task on seed repo", {
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    });
    await apiClient.createTask(seedData.workspaceId, "Task on other repo", {
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [otherRepo.id],
    });
    await apiClient.createTask(seedData.workspaceId, "Task with no repo", {
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
    });

    await gotoTasksPage(testPage);
    await selectRepositoryFilter(testPage, repoName);
    await expect(taskInList(testPage, "Task on seed repo")).not.toBeVisible();
    await expect(taskInList(testPage, "Task on other repo")).toBeVisible({
      timeout: TASK_VISIBLE_TIMEOUT,
    });

    await selectRepositoryFilter(testPage, "All repositories");

    await expect(taskInList(testPage, "Task on seed repo")).toBeVisible({
      timeout: TASK_VISIBLE_TIMEOUT,
    });
    await expect(taskInList(testPage, "Task on other repo")).toBeVisible();
    await expect(taskInList(testPage, "Task with no repo")).toBeVisible();
  });

  test("a hidden workflow selected on the board shows its rows on /tasks", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const hidden = await apiClient.e2eCreateHiddenWorkflow(seedData.workspaceId, "Hidden Flow");
    const startStep = await apiClient.createWorkflowStep(hidden.id, "Backlog", 0, {
      is_start_step: true,
    });
    await apiClient.createTask(seedData.workspaceId, "Hidden list task", {
      workflow_id: hidden.id,
      workflow_step_id: startStep.id,
    });
    try {
      await apiClient.saveUserSettings({
        workspace_id: seedData.workspaceId,
        workflow_filter_id: hidden.id,
      });
      await testPage.goto("/kanban");
      await testPage.getByTestId("task-listing-filter-button").waitFor();
      await gotoTasksPage(testPage);
      await expect(taskInList(testPage, "Hidden list task")).toBeVisible({
        timeout: TASK_VISIBLE_TIMEOUT,
      });
    } finally {
      await apiClient.deleteWorkflow(hidden.id).catch(() => {});
    }
  });

  test("workflow + repository filters combine", async ({
    testPage,
    apiClient,
    seedData,
    backend,
  }) => {
    const workflowB = await apiClient.createWorkflow(seedData.workspaceId, "Workflow B", "simple");
    const stepsB = (await apiClient.listWorkflowSteps(workflowB.id)).steps;
    const startB = findStartStep(stepsB);
    const repoName = "Repo Filter T5";
    const repoPath = await createLocalRepo(backend.tmpDir, "e2e-repo-filter-t5");
    const otherRepo = await apiClient.createRepository(seedData.workspaceId, repoPath, "main", {
      name: repoName,
    });

    // Only t1 matches workflow=seed AND repo=seed.
    await apiClient.createTask(seedData.workspaceId, "T1 wf-A repo-1", {
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    });
    await apiClient.createTask(seedData.workspaceId, "T2 wf-A repo-2", {
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [otherRepo.id],
    });
    await apiClient.createTask(seedData.workspaceId, "T3 wf-B repo-1", {
      workflow_id: workflowB.id,
      workflow_step_id: startB.id,
      repository_ids: [seedData.repositoryId],
    });

    await gotoTasksPage(testPage);
    // Initial: workflow=seed, repo=all → T1 + T2.
    await expect(taskInList(testPage, "T1 wf-A repo-1")).toBeVisible({
      timeout: TASK_VISIBLE_TIMEOUT,
    });
    await expect(taskInList(testPage, "T2 wf-A repo-2")).toBeVisible();
    await expect(taskInList(testPage, "T3 wf-B repo-1")).not.toBeVisible();

    await selectRepositoryFilter(testPage, "E2E Repo");

    // Workflow=seed AND repo=seed → only T1.
    await expect(taskInList(testPage, "T1 wf-A repo-1")).toBeVisible({
      timeout: TASK_VISIBLE_TIMEOUT,
    });
    await expect(taskInList(testPage, "T2 wf-A repo-2")).not.toBeVisible();
    await expect(taskInList(testPage, "T3 wf-B repo-1")).not.toBeVisible();
  });
  // @covers AC-TASKS-LIST-ARCHIVE-FILTERS-002.2 AC-TASKS-LIST-ARCHIVE-FILTERS-002.4
  test("combines archive, workflow, repository, and text filters and retains mode on clear", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const other = await apiClient.createWorkflow(
      seedData.workspaceId,
      "Archive filter other",
      "simple",
    );
    const { steps } = await apiClient.listWorkflowSteps(other.id);
    for (const [title, workflow, step, repositories] of [
      ["Archive match", seedData.workflowId, seedData.startStepId, [seedData.repositoryId]],
      ["Archive other workflow", other.id, steps[0].id, [seedData.repositoryId]],
      ["Archive without repository", seedData.workflowId, seedData.startStepId, []],
    ] as const) {
      const task = await apiClient.createTask(seedData.workspaceId, title, {
        workflow_id: workflow,
        workflow_step_id: step,
        repository_ids: [...repositories],
      });
      await apiClient.archiveTask(task.id);
    }
    await apiClient.createTask(seedData.workspaceId, "Active match", {
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    });
    await testPage.goto(
      `/tasks?workspace=${seedData.workspaceId}&archive=archived&workflow=all&repository=all&sort=title_asc&group=none`,
    );
    await expect(testPage.getByTestId("tasks-list-row-title")).toHaveCount(3);
    const workflow = (await apiClient.listWorkflows(seedData.workspaceId)).workflows.find(
      (w) => w.id === seedData.workflowId,
    )!;
    await selectWorkflowFilter(testPage, workflow.name);
    await selectRepositoryFilter(testPage, "E2E Repo");
    await testPage.getByTestId("tasks-list-search").fill("match");
    await expect(testPage).toHaveURL((url) => url.searchParams.get("q") === "match");
    await expect(testPage.getByTestId("tasks-list-row-title")).toHaveText(["Archive match"]);
    await (await openTaskListFilterPanel(testPage)).getByTestId("tasks-list-clear-filters").click();
    await expect(testPage.getByTestId("tasks-list-row-title")).toHaveCount(3);
    await expect(testPage.getByTestId("tasks-list-search")).toHaveValue("");
    await expect(testPage).toHaveURL(
      (url) =>
        url.searchParams.get("archive") === "archived" &&
        url.searchParams.get("sort") === "title_asc" &&
        url.searchParams.get("group") === "none",
    );
    for (const [width, height] of [
      [767, null],
      [768, 28],
    ] as const) {
      await testPage.setViewportSize({ width, height: 900 });
      if (width < 768) {
        // Phone List replaces the standalone List archive modes with saved-view tabs.
        await expect(testPage.getByTestId("sidebar-view-chip-row")).toBeVisible();
        await expect(testPage.getByTestId("tasks-list-archive-modes")).toHaveCount(0);
      } else {
        const panel = await openTaskListFilterPanel(testPage);
        await waitForFiniteAnimations(panel);
        const control = panel.getByTestId("tasks-list-archive-archived");
        expect(Math.abs((await control.boundingBox())!.height - height)).toBeLessThanOrEqual(1);
      }
      expect(
        await testPage.evaluate(
          () => document.documentElement.scrollWidth <= document.documentElement.clientWidth,
        ),
      ).toBe(true);
    }
    await testPage.setViewportSize({ width: 1280, height: 900 });
    await testPage.screenshot({ path: "test-results/task-list-desktop-filters.png" });
  });

  // @covers AC-TASKS-LIST-ARCHIVE-FILTERS-004.5
  test("shows an unavailable workflow without broadening the archive", async ({
    testPage,
    seedData,
  }) => {
    await testPage.goto(
      `/tasks?workspace=${seedData.workspaceId}&archive=archived&workflow=unavailable&repository=all`,
    );
    await expect(testPage.getByTestId("tasks-list-error")).toContainText("Workflow unavailable");
    await expect(testPage.getByTestId("tasks-list-row")).toHaveCount(0);
    await testPage
      .getByTestId("tasks-list-error")
      .getByRole("button", { name: "Clear filters" })
      .click();
    await expect(testPage.getByText("No archived tasks", { exact: true })).toBeVisible();
  });
});
