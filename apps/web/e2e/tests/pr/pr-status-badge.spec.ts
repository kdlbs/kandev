import { test, expect } from "../../fixtures/test-base";
import { KanbanPage } from "../../pages/kanban-page";
import { SessionPage } from "../../pages/session-page";
import {
  expectConflictCornerGeometry,
  expectPRCornerGeometry,
  expectTopbarPRCornerGeometry,
} from "../../helpers/pr-badge-geometry";
import type { ApiClient } from "../../helpers/api-client";
import type { Page } from "@playwright/test";

async function seedBadgeTest(
  apiClient: ApiClient,
  workspaceId: string,
  agentProfileId: string,
  repositoryId: string,
  title: string,
) {
  const workflow = await apiClient.createWorkflow(workspaceId, `${title} Workflow`);
  const inboxStep = await apiClient.createWorkflowStep(workflow.id, "Inbox", 0);
  const workingStep = await apiClient.createWorkflowStep(workflow.id, "Working", 1);
  const doneStep = await apiClient.createWorkflowStep(workflow.id, "Done", 2);

  await apiClient.updateWorkflowStep(workingStep.id, {
    prompt: 'e2e:message("done")\n{{task_prompt}}',
    events: {
      on_enter: [{ type: "auto_start_agent" }],
      on_turn_complete: [{ type: "move_to_step", config: { step_id: doneStep.id } }],
    },
  });

  await apiClient.saveUserSettings({
    workspace_id: workspaceId,
    workflow_filter_id: workflow.id,
    enable_preview_on_click: false,
  });

  await apiClient.mockGitHubReset();
  await apiClient.mockGitHubSetUser("test-user");

  const task = await apiClient.createTask(workspaceId, title, {
    workflow_id: workflow.id,
    workflow_step_id: inboxStep.id,
    agent_profile_id: agentProfileId,
    repository_ids: [repositoryId],
  });

  return { workflow, inboxStep, workingStep, doneStep, task };
}

type TaskPR = NonNullable<Awaited<ReturnType<ApiClient["getTaskPR"]>>>;

function visibleTaskPRSummary(page: Page, number: number) {
  return page
    .locator('[data-slot="tooltip-content"]:not([data-state="closed"])')
    .getByTestId("pr-task-summary-scroll-body")
    .getByTestId("pr-task-status-summary")
    .filter({ hasText: `PR #${number}` })
    .first();
}

async function waitForTaskPRFields(
  apiClient: ApiClient,
  taskId: string,
  expected: Partial<Pick<TaskPR, "state" | "review_state" | "checks_state" | "mergeable_state">> & {
    pending_review_count?: number;
  },
) {
  await expect
    .poll(
      async () => {
        const pr = await apiClient.getTaskPR(taskId);
        if (!pr) return false;
        return Object.entries(expected).every(([key, value]) => pr[key as keyof TaskPR] === value);
      },
      {
        timeout: 15_000,
        message: "Expected backend TaskPR fields to match seeded mock state",
      },
    )
    .toBe(true);
}

async function expectTopbarReadyState(
  page: Page,
  session: SessionPage,
  expected: "true" | "false",
) {
  const button = session.prTopbarButton();
  await button.waitFor({ state: "visible", timeout: 15_000 });

  await button
    .waitFor({ state: "attached", timeout: 1_000 })
    .then(() =>
      expect(button).toHaveAttribute("data-pr-ready-to-merge", expected, { timeout: 5_000 }),
    )
    .catch(async () => {
      // The topbar PR button hydrates from task-pr state that can arrive via a
      // github.task_pr.updated WS event. If the event was missed during task
      // navigation, a reload rehydrates from the backend state asserted above.
      await page.reload();
      await session.waitForLoad();
    });

  await expect(session.prTopbarButton()).toHaveAttribute("data-pr-ready-to-merge", expected, {
    timeout: 15_000,
  });
}

test.describe("PR status badge", () => {
  // seedBadgeTest selects a temporary workflow and changes preview behavior.
  // Restore the fixture defaults so those changes do not leak between tests.
  test.afterEach(async ({ apiClient, seedData }) => {
    await apiClient.saveUserSettings({
      workspace_id: seedData.workspaceId,
      workflow_filter_id: seedData.workflowId,
      enable_preview_on_click: false,
    });
  });

  test("shows and clears conflict priority across surfaces, restoring failed CI", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);
    const title = "Cross-surface PR conflict";
    const { workflow, task, inboxStep } = await seedBadgeTest(
      apiClient,
      seedData.workspaceId,
      seedData.agentProfileId,
      seedData.repositoryId,
      title,
    );
    const pr = {
      task_id: task.id,
      workspace_id: seedData.workspaceId,
      repository_id: seedData.repositoryId,
      owner: "testorg",
      repo: "testrepo",
      pr_number: 191,
      pr_url: "https://github.com/testorg/testrepo/pull/191",
      pr_title: "Conflicted checks",
      head_branch: "feat/conflicted-checks",
      base_branch: "main",
      author_login: "test-user",
      state: "open",
      review_state: "changes_requested",
      checks_state: "failure",
      mergeable_state: "dirty",
      has_merge_conflicts: true,
    };
    await apiClient.mockGitHubAssociateTaskPR(pr);
    await expect
      .poll(async () => {
        const response = await apiClient.listTasks(seedData.workspaceId);
        return (
          response.tasks.find((candidate) => candidate.id === task.id)?.status_summary
            ?.pull_request ?? null
        );
      })
      .toMatchObject({ has_merge_conflicts: true });

    await testPage.goto("/tasks");
    const sidebar = testPage.getByTestId("app-sidebar");
    const sidebarIcon = sidebar
      .getByTestId("sidebar-task-item")
      .filter({ hasText: title })
      .getByTestId(`pr-task-icon-${task.id}`);
    await expect(sidebarIcon.getByTestId("pr-merge-conflict-warning")).toBeVisible();
    await expect(sidebarIcon).toHaveAttribute("aria-label", /Conflicts/);
    await expectConflictCornerGeometry(sidebarIcon, 14);

    const kanban = new KanbanPage(testPage);
    // This test navigated through /tasks; explicitly select this workflow so
    // remembered listing preferences cannot redirect Home back to the task list.
    await testPage.goto(`/?workflowId=${encodeURIComponent(workflow.id)}`);
    await kanban.board.waitFor({ state: "visible" });
    const cardIcon = kanban
      .taskCardInColumn(title, inboxStep.id)
      .getByTestId(`pr-task-icon-${task.id}`);
    await expect(cardIcon.getByTestId("pr-merge-conflict-warning")).toBeVisible();
    await expectConflictCornerGeometry(cardIcon, 14);
    await kanban.switchToPipelineView();
    const pipelineIcon = kanban.pipelineTask(task.id).getByTestId(`pr-task-icon-${task.id}`);
    await expect(pipelineIcon.getByTestId("pr-merge-conflict-warning")).toBeVisible();
    await expectConflictCornerGeometry(pipelineIcon, 14);

    await apiClient.mockGitHubAssociateTaskPR({
      ...pr,
      mergeable_state: "clean",
      has_merge_conflicts: false,
    });
    await expect
      .poll(async () => {
        const response = await apiClient.listTasks(seedData.workspaceId);
        const pullRequest = response.tasks.find((candidate) => candidate.id === task.id)
          ?.status_summary?.pull_request;
        return pullRequest &&
          pullRequest.number === pr.pr_number &&
          pullRequest.has_merge_conflicts !== true
          ? pullRequest
          : null;
      })
      .toMatchObject({ number: pr.pr_number });
    await expect(sidebarIcon).toBeVisible();
    await expect(pipelineIcon).toBeVisible();
    await expect(sidebarIcon.getByTestId("pr-merge-conflict-warning")).toHaveCount(0);
    await expect(pipelineIcon.getByTestId("pr-merge-conflict-warning")).toHaveCount(0);
    await expect(sidebarIcon.getByTestId("pr-ci-bubble-failed")).toBeVisible();
    await expect(pipelineIcon.getByTestId("pr-ci-bubble-failed")).toBeVisible();
    await kanban.viewToggleKanban.first().click();
    await expect(cardIcon).toBeVisible();
    await expect(cardIcon.getByTestId("pr-merge-conflict-warning")).toHaveCount(0);
    await expect(cardIcon.getByTestId("pr-ci-bubble-failed")).toBeVisible();
  });

  test("hydrates the sidebar PR badge on /tasks when details are off", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);
    const baselineShowDetails =
      (await apiClient.getUserSettings()).settings.tasks_list_show_details ?? false;

    try {
      const { task } = await seedBadgeTest(
        apiClient,
        seedData.workspaceId,
        seedData.agentProfileId,
        seedData.repositoryId,
        "Direct tasks sidebar PR badge",
      );
      await apiClient.saveUserSettings({ tasks_list_show_details: false });
      await apiClient.mockGitHubAssociateTaskPR({
        task_id: task.id,
        owner: "testorg",
        repo: "testrepo",
        pr_number: 100,
        pr_url: "https://github.com/testorg/testrepo/pull/100",
        pr_title: "Hydrate sidebar badge on direct tasks load",
        head_branch: "fix/direct-tasks-hydration",
        base_branch: "main",
        author_login: "test-user",
        state: "open",
        review_state: "approved",
        checks_state: "success",
        mergeable_state: "clean",
      });
      await waitForTaskPRFields(apiClient, task.id, {
        state: "open",
        review_state: "approved",
        checks_state: "success",
        mergeable_state: "clean",
      });

      await testPage.goto("/tasks");
      await expect(testPage.getByTestId("tasks-list")).toBeVisible();

      const sidebar = testPage.getByTestId("app-sidebar");
      const taskRow = sidebar.getByTestId("sidebar-task-item").filter({ hasText: task.title });
      const icon = taskRow.getByTestId(`pr-task-icon-${task.id}`);
      await expect(icon).toBeVisible();
      await expect(icon).toHaveAttribute("data-pr-count", "1");
      await expect(icon).toHaveAttribute("data-pr-state", "open");
      await expect(icon).toHaveAttribute("data-pr-ready-to-merge", "true");
    } finally {
      await apiClient.saveUserSettings({ tasks_list_show_details: baselineShowDetails });
    }
  });

  test("shows sidebar automation indicators and refreshes them for active PRs", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    test.setTimeout(120_000);

    const { task } = await seedBadgeTest(
      apiClient,
      seedData.workspaceId,
      seedData.agentProfileId,
      seedData.repositoryId,
      "Sidebar automation indicators",
    );
    const activePRNumber = 188;
    const mergedPRNumber = 189;
    const basePR = {
      task_id: task.id,
      workspace_id: seedData.workspaceId,
      repository_id: seedData.repositoryId,
      owner: "testorg",
      repo: "testrepo",
      pr_url: "",
      pr_title: "Sidebar automation indicator PR",
      head_branch: "feat/sidebar-automation-indicators",
      base_branch: "main",
      author_login: "test-user",
      review_state: "approved",
      checks_state: "success",
      mergeable_state: "clean",
    } as const;

    await apiClient.mockGitHubAssociateTaskPR({
      ...basePR,
      pr_number: activePRNumber,
      pr_url: `https://github.com/testorg/testrepo/pull/${activePRNumber}`,
      state: "open",
    });
    await apiClient.mockGitHubAssociateTaskPR({
      ...basePR,
      pr_number: mergedPRNumber,
      pr_url: `https://github.com/testorg/testrepo/pull/${mergedPRNumber}`,
      state: "merged",
    });
    await apiClient.updateTaskCIAutomationOptions(task.id, {
      repository_id: seedData.repositoryId,
      pr_number: activePRNumber,
      auto_fix_enabled: true,
      auto_merge_enabled: false,
    });
    await apiClient.updateTaskCIAutomationOptions(task.id, {
      repository_id: seedData.repositoryId,
      pr_number: mergedPRNumber,
      auto_fix_enabled: false,
      auto_merge_enabled: true,
    });

    await expect
      .poll(async () => {
        const response = await apiClient.listTasks(seedData.workspaceId);
        const pullRequest = response.tasks.find((candidate) => candidate.id === task.id)
          ?.status_summary?.pull_request;
        return {
          auto_fix_enabled: pullRequest?.auto_fix_enabled ?? false,
          auto_merge_enabled: pullRequest?.auto_merge_enabled ?? false,
        };
      })
      .toMatchObject({
        auto_fix_enabled: true,
        auto_merge_enabled: false,
      });

    await testPage.goto("/tasks");
    await expect(testPage.getByTestId("tasks-list")).toBeVisible();
    const sidebar = testPage.getByTestId("app-sidebar");
    const taskRow = sidebar.getByTestId("sidebar-task-item").filter({ hasText: task.title });
    const icon = taskRow.getByTestId(`pr-task-icon-${task.id}`);
    await expect(icon).toBeVisible();
    await expect(icon.getByTestId("pr-task-automation-auto-fix")).toBeVisible();
    await expect(icon.getByTestId("pr-task-automation-auto-merge")).toHaveCount(0);
    await expect(icon).toHaveAttribute("aria-label", /auto-fix enabled/);

    await icon.hover();
    const tooltip = testPage.locator('div[data-slot="tooltip-content"]:not([data-state="closed"])');
    const automationDetails = tooltip
      .getByTestId("pr-task-summary-scroll-body")
      .getByTestId("pr-task-automation-details");
    await expect(automationDetails).toBeVisible();
    await expect(
      automationDetails.getByText(`testorg/testrepo PR #${activePRNumber}`),
    ).toBeVisible();
    await expect(automationDetails.getByText(`testorg/testrepo PR #${mergedPRNumber}`)).toHaveCount(
      0,
    );
    await prCapture.screenshot("sidebar-automation-indicators-desktop", {
      caption: "Task sidebar PR icon shows independent active automation indicators.",
    });

    await apiClient.updateTaskCIAutomationOptions(task.id, {
      repository_id: seedData.repositoryId,
      pr_number: activePRNumber,
      auto_merge_enabled: true,
    });
    await expect
      .poll(async () => {
        const response = await apiClient.listTasks(seedData.workspaceId);
        const pullRequest = response.tasks.find((candidate) => candidate.id === task.id)
          ?.status_summary?.pull_request;
        return pullRequest?.auto_merge_enabled === true;
      })
      .toBe(true);
    await expect(icon.getByTestId("pr-task-automation-auto-merge")).toBeVisible();

    await apiClient.mockGitHubAssociateTaskPR({
      ...basePR,
      pr_number: activePRNumber,
      pr_url: `https://github.com/testorg/testrepo/pull/${activePRNumber}`,
      state: "closed",
    });
    await expect
      .poll(async () => {
        const response = await apiClient.listTasks(seedData.workspaceId);
        const pullRequest = response.tasks.find((candidate) => candidate.id === task.id)
          ?.status_summary?.pull_request;
        return pullRequest?.auto_fix_enabled === true || pullRequest?.auto_merge_enabled === true;
      })
      .toBe(false);
    await expect(icon.getByTestId("pr-task-automation-auto-fix")).toHaveCount(0);
    await expect(icon.getByTestId("pr-task-automation-auto-merge")).toHaveCount(0);
  });

  /**
   * Regression for the "CI pending" bug: GitHub reports all checks passed
   * (one skipped, many successful). We used to compute "pending" because
   * skipped checks weren't classified explicitly. The badge must now show
   * the success colour.
   */
  test("renders success when all checks passed with some skipped", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);

    const { workflow, workingStep, doneStep, task } = await seedBadgeTest(
      apiClient,
      seedData.workspaceId,
      seedData.agentProfileId,
      seedData.repositoryId,
      "CI Skipped Task",
    );

    const kanban = new KanbanPage(testPage);
    await kanban.goto();
    await apiClient.moveTask(task.id, workflow.id, workingStep.id);

    // Seed task PR directly with checks_state=success (post-fix behaviour
    // when 20 success + 1 skipped checks flow through computeOverallCheckStatus).
    // Associating after moveTask is intentional: the task may already reach Done
    // before this call, and the mock controller's github.task_pr.updated event
    // is what refreshes the badge on the already-rendered kanban card. Don't
    // reorder before moveTask without preserving that event flow.
    await apiClient.mockGitHubAssociateTaskPR({
      task_id: task.id,
      owner: "testorg",
      repo: "testrepo",
      pr_number: 101,
      pr_url: "https://github.com/testorg/testrepo/pull/101",
      pr_title: "Skipped checks",
      head_branch: "feat/skipped",
      base_branch: "main",
      author_login: "test-user",
      state: "open",
      checks_state: "success",
    });
    await waitForTaskPRFields(apiClient, task.id, { state: "open", checks_state: "success" });

    await expect(kanban.taskCardInColumn("CI Skipped Task", doneStep.id)).toBeVisible({
      timeout: 45_000,
    });

    // The global AppSidebar also renders a PRTaskIcon per task, so scope to the
    // kanban board to target the card icon this test asserts on.
    const icon = kanban.board.getByTestId(`pr-task-icon-${task.id}`);
    await expect(icon).toBeVisible({ timeout: 15_000 });

    // No reviews, so ready-to-merge must be false; badge should not be yellow.
    await expect(icon).toHaveAttribute("data-pr-ready-to-merge", "false");
    await expect(icon).not.toHaveClass(/text-yellow-500/);

    // Open the task to verify topbar button mirrors the state.
    await kanban.taskCardInColumn("CI Skipped Task", doneStep.id).click();
    await expect(testPage).toHaveURL(/\/[st]\//, { timeout: 15_000 });
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    await expectTopbarReadyState(testPage, session, "false");
  });

  test("keeps pending CI yellow on Kanban reload", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    test.setTimeout(120_000);

    const { task, inboxStep } = await seedBadgeTest(
      apiClient,
      seedData.workspaceId,
      seedData.agentProfileId,
      seedData.repositoryId,
      "Pending CI Reload Task",
    );
    await apiClient.mockGitHubAssociateTaskPR({
      task_id: task.id,
      owner: "testorg",
      repo: "testrepo",
      pr_number: 105,
      pr_url: "https://github.com/testorg/testrepo/pull/105",
      pr_title: "Pending CI with blocked mergeability",
      head_branch: "fix/pending-ci-reload",
      base_branch: "main",
      author_login: "test-user",
      state: "open",
      review_state: "approved",
      checks_state: "pending",
      mergeable_state: "blocked",
      checks_total: 2,
      checks_passing: 1,
    });
    await waitForTaskPRFields(apiClient, task.id, {
      state: "open",
      review_state: "approved",
      checks_state: "pending",
      mergeable_state: "blocked",
    });

    const kanban = new KanbanPage(testPage);
    await kanban.goto();
    const card = kanban.taskCardInColumn(task.title, inboxStep.id);
    await expect(card).toBeVisible();
    const icon = kanban.board.getByTestId(`pr-task-icon-${task.id}`);
    await expect(icon).toHaveAttribute("aria-label", /pending/i);
    await expect(icon).toHaveClass(/text-yellow-500/);

    let releaseWorkspacePRs = () => undefined;
    const workspacePRsHeld = new Promise<void>((resolve) => {
      releaseWorkspacePRs = resolve;
    });
    let markWorkspacePRsRequested = () => undefined;
    const workspacePRsRequested = new Promise<void>((resolve) => {
      markWorkspacePRsRequested = resolve;
    });
    let markWorkspacePRsSettled = () => undefined;
    const workspacePRsSettled = new Promise<void>((resolve) => {
      markWorkspacePRsSettled = resolve;
    });
    await testPage.route("**/api/v1/github/task-prs?workspace_id=*", async (route) => {
      markWorkspacePRsRequested();
      const response = await route.fetch();
      await workspacePRsHeld;
      await route.fulfill({ response });
      markWorkspacePRsSettled();
    });

    try {
      await testPage.reload();
      await kanban.board.waitFor({ state: "visible" });
      await workspacePRsRequested;
      await expect(card).toBeVisible();
      await expect(icon).toHaveClass(/text-yellow-500/);
      await prCapture.screenshot("desktop-kanban-pending-ci-reloaded", {
        caption: "Desktop Kanban card keeps pending CI yellow after reload",
      });
    } finally {
      releaseWorkspacePRs();
    }

    await workspacePRsSettled;
    await expect(icon).toHaveClass(/text-yellow-500/);
  });

  test("explains a jobless fork workflow approval and recovers after refresh", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    test.setTimeout(120_000);

    const { workflow, inboxStep, task } = await seedBadgeTest(
      apiClient,
      seedData.workspaceId,
      seedData.agentProfileId,
      seedData.repositoryId,
      "Workflow approval attention",
    );
    const headSHA = "workflow-head-143";
    await apiClient.mockGitHubAssociateTaskPR({
      task_id: task.id,
      owner: "testorg",
      repo: "testrepo",
      pr_number: 143,
      pr_url: "https://github.com/testorg/testrepo/pull/143",
      pr_title: "Workflow approval attention",
      head_branch: "feat/workflow-approval",
      base_branch: "main",
      author_login: "test-user",
      state: "open",
      head_sha: headSHA,
      head_repo_owner: "contributor",
      head_repo_name: "testrepo-fork",
      review_state: "approved",
      mergeable_state: "clean",
    });
    await apiClient.mockGitHubSeedPRFeedback({
      owner: "testorg",
      repo: "testrepo",
      pr_number: 143,
      workflow_runs: [
        {
          id: 34494307522,
          run_attempt: 1,
          workflow_id: 93444456632,
          name: "Run tests",
          event: "pull_request",
          status: "completed",
          conclusion: "action_required",
          head_sha: headSHA,
          head_branch: "feat/workflow-approval",
          head_repo_owner: "contributor",
          head_repo_name: "testrepo-fork",
          html_url: "https://github.com/testorg/testrepo/actions/runs/34494307522",
          pull_requests: [
            {
              number: 143,
              head_sha: headSHA,
              head_branch: "feat/workflow-approval",
              head_repo_owner: "contributor",
              head_repo_name: "testrepo-fork",
            },
          ],
        },
      ],
    });

    await testPage.goto(`/t/${task.id}`);
    const refreshSession = new SessionPage(testPage);
    await refreshSession.waitForLoad();
    await refreshSession.hoverPRTopbar();
    await expect(
      refreshSession.prTopbarPopover().getByTestId("pr-workflow-attention"),
    ).toContainText("Awaiting maintainer approval");
    await expect
      .poll(async () => (await apiClient.listTaskPRs(task.id))[0]?.workflow_attention?.state, {
        timeout: 15_000,
      })
      .toBe("approval_required");
    await expect
      .poll(
        async () => {
          const response = await apiClient.listTasks(seedData.workspaceId);
          return response.tasks.find((candidate) => candidate.id === task.id)?.status_summary
            ?.pull_request;
        },
        { timeout: 15_000 },
      )
      .toMatchObject({ workflow_approval_required: true });

    await testPage.goto("/tasks");
    await testPage.evaluate(() => localStorage.setItem("theme", "light"));
    await testPage.reload();
    await expect(testPage.getByTestId("tasks-list")).toBeVisible();
    const sidebar = testPage.getByTestId("app-sidebar");
    const taskRow = sidebar.getByTestId("sidebar-task-item").filter({ hasText: task.title });
    const sidebarIcon = taskRow.getByTestId(`pr-task-icon-${task.id}`);
    const approvalWarning = sidebarIcon.getByTestId("pr-ci-bubble-approval-required");
    await expectPRCornerGeometry(sidebarIcon, "pr-ci-bubble-approval-required", 14);
    await expect(sidebarIcon).toHaveAttribute("aria-label", /Awaiting maintainer approval/);
    const lightWarningColor = await approvalWarning.evaluate(
      (element) => getComputedStyle(element).color,
    );
    expect(lightWarningColor).toBe("rgb(217, 119, 6)");
    await prCapture.screenshot("desktop-workflow-approval-badge-light", {
      caption: "Task sidebar shows the amber lock before opening PR details",
    });

    await testPage.evaluate(() => localStorage.setItem("theme", "dark"));
    await testPage.reload();
    await expect(testPage.locator("html")).toHaveClass(/\bdark\b/);
    const darkSidebarIcon = testPage
      .getByTestId("app-sidebar")
      .getByTestId("sidebar-task-item")
      .filter({ hasText: task.title })
      .getByTestId(`pr-task-icon-${task.id}`);
    const darkApprovalWarning = darkSidebarIcon.getByTestId("pr-ci-bubble-approval-required");
    await expect(darkApprovalWarning).toBeVisible();
    const darkWarningColor = await darkApprovalWarning.evaluate(
      (element) => getComputedStyle(element).color,
    );
    expect(darkWarningColor).toBe("rgb(251, 191, 36)");
    await prCapture.screenshot("desktop-workflow-approval-badge-dark", {
      caption: "Task sidebar shows the amber lock in dark mode",
    });

    await testPage.setViewportSize({ width: 900, height: 760 });
    expect(await testPage.evaluate(() => matchMedia("(pointer: fine)").matches)).toBe(true);
    const narrowRowBox = await testPage
      .getByTestId("app-sidebar")
      .getByTestId("sidebar-task-item")
      .filter({ hasText: task.title })
      .boundingBox();
    const narrowWarningBox = await darkApprovalWarning.boundingBox();
    expect(narrowRowBox).not.toBeNull();
    expect(narrowWarningBox).not.toBeNull();
    expect(narrowWarningBox!.x).toBeGreaterThanOrEqual(narrowRowBox!.x - 1);
    expect(narrowWarningBox!.y).toBeGreaterThanOrEqual(narrowRowBox!.y - 1);
    expect(narrowWarningBox!.x + narrowWarningBox!.width).toBeLessThanOrEqual(
      narrowRowBox!.x + narrowRowBox!.width + 1,
    );
    expect(narrowWarningBox!.y + narrowWarningBox!.height).toBeLessThanOrEqual(
      narrowRowBox!.y + narrowRowBox!.height + 1,
    );
    await expect
      .poll(async () =>
        testPage.evaluate(
          () => document.documentElement.scrollWidth <= document.documentElement.clientWidth,
        ),
      )
      .toBe(true);

    await darkSidebarIcon.hover();
    await expect(visibleTaskPRSummary(testPage, 143)).toContainText("Awaiting maintainer approval");
    await testPage.goto(`/?workflowId=${encodeURIComponent(workflow.id)}`);
    const kanban = new KanbanPage(testPage);
    await kanban.board.waitFor({ state: "visible" });
    const kanbanIcon = kanban
      .taskCardInColumn(task.title, inboxStep.id)
      .getByTestId(`pr-task-icon-${task.id}`);
    await expect(kanbanIcon.getByTestId("pr-ci-bubble-approval-required")).toBeVisible();

    await testPage.goto(`/t/${task.id}`);
    let session = new SessionPage(testPage);
    await session.waitForLoad();
    await session.hoverPRTopbar();
    const notice = session.prTopbarPopover().getByTestId("pr-workflow-attention");
    await expect(notice).toContainText("Awaiting maintainer approval");
    await expectTopbarPRCornerGeometry(
      session.prTopbarButton(),
      "pr-ci-bubble-approval-required",
      "#143",
    );
    await expect(notice).toContainText("Run tests");
    await expect(notice.getByTestId("pr-workflow-attention-link")).toHaveAttribute(
      "href",
      "https://github.com/testorg/testrepo/actions/runs/34494307522",
    );
    await expect
      .poll(async () => (await apiClient.listTaskPRs(task.id))[0]?.workflow_attention?.state)
      .toBe("approval_required");
    await prCapture.screenshot("desktop-workflow-approval-attention", {
      caption: "Desktop PR popover explains a workflow approval gate",
    });

    await testPage.reload();
    session = new SessionPage(testPage);
    await session.waitForLoad();
    await session.hoverPRTopbar();
    await expect(session.prTopbarPopover().getByTestId("pr-workflow-attention")).toContainText(
      "Awaiting maintainer approval",
    );

    await apiClient.mockGitHubSeedPRFeedback({
      owner: "testorg",
      repo: "testrepo",
      pr_number: 143,
      workflow_runs: [],
    });
    await testPage.reload();
    session = new SessionPage(testPage);
    await session.waitForLoad();
    await session.hoverPRTopbar();
    await expect
      .poll(async () => (await apiClient.listTaskPRs(task.id))[0]?.workflow_attention?.state)
      .toBe("none");
    await expect(session.prTopbarPopover().getByTestId("pr-workflow-attention")).toHaveCount(0);

    await expect
      .poll(async () => {
        const response = await apiClient.listTasks(seedData.workspaceId);
        return response.tasks.find((candidate) => candidate.id === task.id)?.status_summary
          ?.pull_request?.workflow_approval_required;
      })
      .toBe(false);
    await testPage.goto("/tasks");
    await expect(testPage.getByTestId("tasks-list")).toBeVisible();
    const clearedIcon = testPage
      .getByTestId("app-sidebar")
      .getByTestId("sidebar-task-item")
      .filter({ hasText: task.title })
      .getByTestId(`pr-task-icon-${task.id}`);
    await expect(clearedIcon.getByTestId("pr-ci-bubble-approval-required")).toHaveCount(0);
  });

  /**
   * When reviewers approved, CI passes, and GitHub's mergeable_state is clean,
   * the badge must show the ready-to-merge state so the user knows the PR
   * is ready to merge.
   */
  test("renders ready-to-merge when approved + clean + checks pass", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);

    const { workflow, workingStep, doneStep, task } = await seedBadgeTest(
      apiClient,
      seedData.workspaceId,
      seedData.agentProfileId,
      seedData.repositoryId,
      "Ready To Merge Task",
    );

    const kanban = new KanbanPage(testPage);
    await kanban.goto();
    await apiClient.moveTask(task.id, workflow.id, workingStep.id);

    await apiClient.mockGitHubAssociateTaskPR({
      task_id: task.id,
      owner: "testorg",
      repo: "testrepo",
      pr_number: 102,
      pr_url: "https://github.com/testorg/testrepo/pull/102",
      pr_title: "Ready to ship",
      head_branch: "feat/ready",
      base_branch: "main",
      author_login: "test-user",
      state: "open",
      review_state: "approved",
      checks_state: "success",
      mergeable_state: "clean",
    });
    await waitForTaskPRFields(apiClient, task.id, {
      state: "open",
      review_state: "approved",
      checks_state: "success",
      mergeable_state: "clean",
    });

    await expect(kanban.taskCardInColumn("Ready To Merge Task", doneStep.id)).toBeVisible({
      timeout: 45_000,
    });

    // The global AppSidebar also renders a PRTaskIcon per task, so scope to the
    // kanban board to target the card icon this test asserts on.
    const icon = kanban.board.getByTestId(`pr-task-icon-${task.id}`);
    await expect(icon).toBeVisible({ timeout: 15_000 });
    await expect(icon).toHaveAttribute("data-pr-ready-to-merge", "true");

    await kanban.taskCardInColumn("Ready To Merge Task", doneStep.id).click();
    await expect(testPage).toHaveURL(/\/[st]\//, { timeout: 15_000 });
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    await expectTopbarReadyState(testPage, session, "true");
  });

  /**
   * Guard against false positives: reviewers approved and CI is green, but
   * GitHub reports mergeable_state=blocked (e.g., CODEOWNERS not satisfied).
   * Badge must stay at the plain approved-success state, not ready-to-merge.
   */
  test("does not render ready-to-merge when mergeable_state is blocked", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);

    const { workflow, workingStep, doneStep, task } = await seedBadgeTest(
      apiClient,
      seedData.workspaceId,
      seedData.agentProfileId,
      seedData.repositoryId,
      "Blocked Task",
    );

    const kanban = new KanbanPage(testPage);
    await kanban.goto();
    await apiClient.moveTask(task.id, workflow.id, workingStep.id);

    await apiClient.mockGitHubAssociateTaskPR({
      task_id: task.id,
      owner: "testorg",
      repo: "testrepo",
      pr_number: 103,
      pr_url: "https://github.com/testorg/testrepo/pull/103",
      pr_title: "Blocked by CODEOWNERS",
      head_branch: "feat/blocked",
      base_branch: "main",
      author_login: "test-user",
      state: "open",
      review_state: "approved",
      checks_state: "success",
      mergeable_state: "blocked",
    });
    await waitForTaskPRFields(apiClient, task.id, {
      state: "open",
      review_state: "approved",
      checks_state: "success",
      mergeable_state: "blocked",
    });

    await expect(kanban.taskCardInColumn("Blocked Task", doneStep.id)).toBeVisible({
      timeout: 45_000,
    });

    // The global AppSidebar also renders a PRTaskIcon per task, so scope to the
    // kanban board to target the card icon this test asserts on.
    const icon = kanban.board.getByTestId(`pr-task-icon-${task.id}`);
    await expect(icon).toBeVisible({ timeout: 15_000 });
    await expect(icon).toHaveAttribute("data-pr-ready-to-merge", "false");
    // Plain-green approved state, not the ready-to-merge emerald.
    await expect(icon).not.toHaveClass(/text-emerald-400/);
  });

  /**
   * GitHub's review_state="approved" only means at least one reviewer approved.
   * When branch protection requires more approvals, the PR is still blocked
   * and pending_review_count > 0. The badge must read as "awaiting review"
   * (sky-400) rather than fully approved (green-500) or ready-to-merge
   * (emerald-400).
   */
  test("renders awaiting-review when approved with pending reviewers", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);

    const { workflow, workingStep, doneStep, task } = await seedBadgeTest(
      apiClient,
      seedData.workspaceId,
      seedData.agentProfileId,
      seedData.repositoryId,
      "Awaiting Review Task",
    );

    const kanban = new KanbanPage(testPage);
    await kanban.goto();
    await apiClient.moveTask(task.id, workflow.id, workingStep.id);

    await apiClient.mockGitHubAssociateTaskPR({
      task_id: task.id,
      owner: "testorg",
      repo: "testrepo",
      pr_number: 104,
      pr_url: "https://github.com/testorg/testrepo/pull/104",
      pr_title: "1 of 2 approvals",
      head_branch: "feat/partial-approval",
      base_branch: "main",
      author_login: "test-user",
      state: "open",
      review_state: "approved",
      checks_state: "success",
      mergeable_state: "blocked",
      pending_review_count: 1,
    });
    await waitForTaskPRFields(apiClient, task.id, {
      state: "open",
      review_state: "approved",
      checks_state: "success",
      mergeable_state: "blocked",
      pending_review_count: 1,
    });

    await expect(kanban.taskCardInColumn("Awaiting Review Task", doneStep.id)).toBeVisible({
      timeout: 45_000,
    });

    // The global AppSidebar also renders a PRTaskIcon per task, so scope to the
    // kanban board to target the card icon this test asserts on.
    const icon = kanban.board.getByTestId(`pr-task-icon-${task.id}`);
    await expect(icon).toBeVisible({ timeout: 15_000 });
    await expect(icon).toHaveAttribute("data-pr-ready-to-merge", "false");
    await expect(icon).toHaveClass(/text-sky-400/);
    await expect(icon).not.toHaveClass(/text-emerald-400/);
    await expect(icon).not.toHaveClass(/text-green-500/);
  });

  test("renders readable task PR summary and compact trailing actions", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    test.setTimeout(120_000);

    const taskTitle = "Readable PR Summary Task";
    const prTitle =
      "Improve pull request status readability with a clear title and separate review, CI, and merge rows";
    const { task } = await seedBadgeTest(
      apiClient,
      seedData.workspaceId,
      seedData.agentProfileId,
      seedData.repositoryId,
      taskTitle,
    );
    const settings = await apiClient.getUserSettings();
    const sidebarViews = settings.settings.sidebar_views_by_workspace[seedData.workspaceId]
      .views as Array<Record<string, unknown>>;
    await apiClient.saveUserSettings({
      sidebar_view_state: {
        workspace_id: seedData.workspaceId,
        views: sidebarViews.map((view) => ({
          ...view,
          task_row: {
            details_enabled: true,
            detail_order: ["relative_time", "repository", "pull_request_number"],
            visible_details: ["relative_time", "repository", "pull_request_number"],
            trailing: "change_request_status",
          },
        })),
      },
    });

    const kanban = new KanbanPage(testPage);
    await kanban.goto();
    await apiClient.mockGitHubAssociateTaskPR({
      task_id: task.id,
      owner: "testorg",
      repo: "testrepo",
      pr_number: 2966,
      pr_url: "https://github.com/testorg/testrepo/pull/2966",
      pr_title: prTitle,
      head_branch: "feat/readable-pr-summary",
      base_branch: "main",
      head_sha: "readable-pr-summary-head",
      author_login: "test-user",
      state: "open",
      review_state: "approved",
      checks_state: "success",
      mergeable_state: "clean",
    });
    await apiClient.mockGitHubSeedPRFeedback({
      owner: "testorg",
      repo: "testrepo",
      pr_number: 2966,
      checks: [{ name: "CI", source: "check_run", status: "completed", conclusion: "success" }],
      reviews: [{ id: 2966, author: "reviewer", state: "approved" }],
    });
    await waitForTaskPRFields(apiClient, task.id, {
      state: "open",
      review_state: "approved",
      checks_state: "success",
      mergeable_state: "clean",
    });

    const taskRow = testPage.getByTestId("sidebar-task-item").filter({ hasText: taskTitle });
    await expect(taskRow).toBeVisible({ timeout: 15_000 });
    const trailingStatus = taskRow.getByTestId("sidebar-task-change-request-status");
    await expect(trailingStatus).toBeVisible();
    const trailingActions = taskRow.getByTestId("sidebar-task-change-request-actions");
    const [rowBox, statusBox, actionsBox] = await Promise.all([
      taskRow.boundingBox(),
      trailingStatus.boundingBox(),
      trailingActions.boundingBox(),
    ]);
    expect(rowBox).not.toBeNull();
    expect(statusBox).not.toBeNull();
    expect(actionsBox).not.toBeNull();
    expect(Math.abs(actionsBox!.width - statusBox!.width)).toBeLessThanOrEqual(1);
    expect(
      Math.abs(statusBox!.x + statusBox!.width - (rowBox!.x + rowBox!.width - 8)),
    ).toBeLessThanOrEqual(1);
    const icon = taskRow.getByTestId(`pr-task-icon-${task.id}`);
    await expect(icon).toHaveAttribute("data-pr-ready-to-merge", "true");
    const taskActions = taskRow.getByRole("button", { name: "Task actions" });
    // The title stays clear of the trailing actions while their slot expands.
    await taskRow.getByText(taskTitle, { exact: true }).hover();
    await expect(taskActions).toBeVisible();
    const menuSlot = taskRow.getByTestId("sidebar-task-change-request-menu-slot");
    await expect(trailingActions).toHaveCSS("gap", "4px");
    await expect(menuSlot).toHaveCSS("width", "24px");
    await expect(taskActions).toHaveCSS("width", "24px");
    const expandedStatusBox = await trailingStatus.boundingBox();
    const taskActionsBox = await taskActions.boundingBox();
    expect(expandedStatusBox).not.toBeNull();
    expect(taskActionsBox).not.toBeNull();
    expect(taskActionsBox!.x).toBeGreaterThanOrEqual(
      expandedStatusBox!.x + expandedStatusBox!.width - 1,
    );
    await icon.hover();

    const summary = visibleTaskPRSummary(testPage, 2966);
    await expect(summary).toBeVisible();
    await expect(summary.getByTestId("pr-task-status-number")).toHaveText("PR #2966");
    const title = summary.getByTestId("pr-task-status-title");
    await expect(title).toHaveText(prTitle);

    const reviewRow = summary.getByTestId("pr-task-status-review");
    await expect(reviewRow).toContainText("Review");
    await expect(reviewRow).toContainText("Approved");
    const ciRow = summary.getByTestId("pr-task-status-ci");
    await expect(ciRow).toContainText("CI");
    await expect(ciRow).toContainText("Passed");
    const mergeRow = summary.getByTestId("pr-task-status-merge");
    await expect(mergeRow).toContainText("Merge");
    await expect(mergeRow).toContainText("Ready to merge");
    await prCapture.screenshot("readable-task-pr-summary", {
      caption: "Structured pull request summary in the task sidebar",
    });

    const [summaryBox, titleBox] = await Promise.all([summary.boundingBox(), title.boundingBox()]);
    expect(summaryBox).not.toBeNull();
    expect(titleBox).not.toBeNull();
    expect(titleBox!.height).toBeGreaterThan(24);
    const viewport = testPage.viewportSize();
    expect(viewport).not.toBeNull();
    expect(summaryBox!.x).toBeGreaterThanOrEqual(0);
    expect(summaryBox!.y).toBeGreaterThanOrEqual(0);
    expect(summaryBox!.x + summaryBox!.width).toBeLessThanOrEqual(viewport!.width);
    expect(summaryBox!.y + summaryBox!.height).toBeLessThanOrEqual(viewport!.height);
    expect(
      await testPage.evaluate(
        () => document.documentElement.scrollWidth <= document.documentElement.clientWidth,
      ),
    ).toBe(true);

    await taskRow.focus();
    // The sidebar no longer mounts the task-title preview, so the first tab
    // after the row reaches the PR badge.
    await testPage.keyboard.press("Tab");
    await expect(icon).toBeFocused();
    const focusedSummary = visibleTaskPRSummary(testPage, 2966);
    await expect(focusedSummary).toBeVisible();
    await expect(focusedSummary.getByTestId("pr-task-status-title")).toHaveText(prTitle);

    await testPage.mouse.move(viewport!.width - 1, viewport!.height - 1);
    await expect(focusedSummary).toBeVisible();
    await testPage.keyboard.press("Escape");
    await expect(focusedSummary).toBeHidden();
    await apiClient.mockGitHubAssociateTaskPR({
      workspace_id: seedData.workspaceId,
      task_id: task.id,
      owner: "testorg",
      repo: "api",
      pr_number: 2967,
      pr_url: "https://github.com/testorg/api/pull/2967",
      pr_title: "Resolve the failing API checks",
      head_branch: "fix/api-checks",
      base_branch: "main",
      author_login: "test-user",
      state: "open",
      review_state: "changes_requested",
      checks_state: "failure",
      mergeable_state: "dirty",
    });
    await expect(icon).toHaveAttribute("data-pr-count", "2", { timeout: 15_000 });
    await taskRow.hover();
    await expect(taskActions).toBeVisible();
    await expect(menuSlot).toHaveCSS("width", "24px");
    // Escape leaves the icon focused and the controlled tooltip dismissed. Move
    // focus through the row so the updated icon receives a real focus event.
    // This avoids relying on a synthetic hover after the association rerender.
    await taskRow.focus();
    await testPage.keyboard.press("Tab");
    await expect(icon).toBeFocused();

    const multiSummary = visibleTaskPRSummary(testPage, 2966);
    // The second association updates the icon while the disclosure is closed.
    // Wait for the keyboard-reopened tooltip before querying its refreshed rows.
    await expect(multiSummary).toBeVisible({ timeout: 15_000 });
    const entries = multiSummary.getByTestId("pr-task-status-entry");
    await expect(entries).toHaveCount(2, { timeout: 15_000 });
    await expect(entries.nth(0).getByTestId("pr-task-status-number")).toHaveText("PR #2966");
    await expect(entries.nth(1).getByTestId("pr-task-status-number")).toHaveText("PR #2967", {
      timeout: 15_000,
    });
    await expect(entries.nth(1).getByTestId("pr-task-status-title")).toHaveText(
      "Resolve the failing API checks",
      { timeout: 15_000 },
    );
  });

  // @covers AC-UI-PR-TASK-STATUS-SUMMARY-001.20
  test("keeps a draft PR icon muted when CI fails", async ({ testPage, apiClient, seedData }) => {
    test.setTimeout(120_000);

    const taskTitle = "Draft PR with failing CI";
    const { task } = await seedBadgeTest(
      apiClient,
      seedData.workspaceId,
      seedData.agentProfileId,
      seedData.repositoryId,
      taskTitle,
    );
    const kanban = new KanbanPage(testPage);
    await kanban.goto();

    await apiClient.mockGitHubAssociateTaskPR({
      task_id: task.id,
      owner: "testorg",
      repo: "testrepo",
      pr_number: 2968,
      pr_url: "https://github.com/testorg/testrepo/pull/2968",
      pr_title: taskTitle,
      head_branch: "feat/draft-with-failing-ci",
      base_branch: "main",
      author_login: "test-user",
      state: "open",
      review_state: "approved",
      checks_state: "failure",
      mergeable_state: "draft",
    });
    await waitForTaskPRFields(apiClient, task.id, {
      state: "open",
      checks_state: "failure",
      mergeable_state: "draft",
    });

    const taskRow = testPage.getByTestId("sidebar-task-item").filter({ hasText: taskTitle });
    await expect(taskRow).toBeVisible({ timeout: 15_000 });
    const icon = taskRow.getByTestId(`pr-task-icon-${task.id}`);
    await expect(icon).toBeVisible({ timeout: 15_000 });
    await expect(icon).toHaveClass(/text-muted-foreground/);
    await expect(icon).not.toHaveClass(/text-red-500/);
    await expect(icon.getByTestId("pr-ci-bubble-failed")).toBeVisible();
  });
});
