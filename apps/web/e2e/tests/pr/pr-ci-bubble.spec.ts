import { test, expect } from "../../fixtures/test-base";
import { KanbanPage } from "../../pages/kanban-page";
import { SessionPage } from "../../pages/session-page";
import type { ApiClient } from "../../helpers/api-client";
import type { Page } from "@playwright/test";
import {
  expectFailingPRRing,
  expectConflictCornerGeometry,
  expectPRAutomationDotGeometry,
  expectPRCornerGeometry,
  expectPRProgressRing,
  expectTopbarPRCornerGeometry,
} from "../../helpers/pr-badge-geometry";
import { makePRCheckRun, mixedPRChecks, publishSelectedPRChecks } from "../../helpers/pr-checks";
import { PrAssetCapture } from "../../helpers/pr-asset-capture";

async function seedCITest(
  apiClient: ApiClient,
  workspaceId: string,
  agentProfileId: string,
  repositoryId: string,
  title: string,
) {
  const workflow = await apiClient.createWorkflow(workspaceId, `${title} Workflow`);
  const inboxStep = await apiClient.createWorkflowStep(workflow.id, "Inbox", 0);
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
  return { workflow, inboxStep, task };
}

function basePR(taskId: string, workspaceId: string, repositoryId: string, number: number) {
  return {
    task_id: taskId,
    workspace_id: workspaceId,
    repository_id: repositoryId,
    owner: "testorg",
    repo: "testrepo",
    pr_number: number,
    pr_url: `https://github.com/testorg/testrepo/pull/${number}`,
    pr_title: "CI bubble",
    head_branch: "feat/ci-bubble",
    base_branch: "main",
    author_login: "test-user",
    state: "open",
    head_sha: `head-${number}`,
  } as const;
}

async function seedCheck(
  apiClient: ApiClient,
  prNumber: number,
  conclusion: "success" | "failure" | "skipped",
) {
  await apiClient.mockGitHubSeedPRFeedback({
    owner: "testorg",
    repo: "testrepo",
    pr_number: prNumber,
    checks: [
      {
        name: `ci-${conclusion}`,
        source: "check_run",
        status: "completed",
        conclusion,
        html_url: "",
        output: "",
      },
    ],
  });
}

async function waitForCIState(
  apiClient: ApiClient,
  workspaceId: string,
  taskId: string,
  expected: string,
) {
  await expect
    .poll(
      async () => {
        const response = await apiClient.listTasks(workspaceId);
        return response.tasks.find((candidate) => candidate.id === taskId)?.status_summary
          ?.pull_request?.ci_state;
      },
      { timeout: 15_000, message: "Expected the compact CI projection to converge" },
    )
    .toBe(expected);
}

async function waitForCornerProgress(
  apiClient: ApiClient,
  workspaceId: string,
  taskId: string,
  expected: boolean,
) {
  await expect
    .poll(
      async () => {
        const response = await apiClient.listTasks(workspaceId);
        return (
          response.tasks.find((candidate) => candidate.id === taskId)?.status_summary?.pull_request
            ?.corner_has_progress === true
        );
      },
      { timeout: 15_000, message: "Expected the compact corner progress to converge" },
    )
    .toBe(expected);
}

function sidebarIcon(page: Page, taskId: string, title: string) {
  return page
    .getByTestId("app-sidebar")
    .getByTestId("sidebar-task-item")
    .filter({ hasText: title })
    .getByTestId(`pr-task-icon-${taskId}`);
}

test.describe("PR CI bubble", () => {
  test.afterEach(async ({ apiClient, seedData }) => {
    await apiClient.saveUserSettings({
      workspace_id: seedData.workspaceId,
      workflow_filter_id: seedData.workflowId,
      enable_preview_on_click: false,
    });
  });

  test("fits the PR count inside the task glyph", async ({
    testPage,
    apiClient,
    seedData,
  }, testInfo) => {
    await testPage.addInitScript(() => localStorage.setItem("theme", "dark"));
    await testPage.setViewportSize({ width: 1280, height: 960 });
    const title = "Reduce required PR approvals";
    const { task, workflow, inboxStep } = await seedCITest(
      apiClient,
      seedData.workspaceId,
      seedData.agentProfileId,
      seedData.repositoryId,
      title,
    );
    const idleTitle = "Update release notes";
    const rows = [
      { title: idleTitle, count: 2 },
      { title: "Refresh project docs", count: 1 },
      { title: "Review dependency updates", count: 10 },
    ];
    let number = 609;
    const link = async (id: string, count: number) => {
      for (let i = 0; i < count; i++) {
        number++;
        const pending = id === task.id && i === 0;
        await apiClient.mockGitHubAssociateTaskPR({
          ...basePR(id, seedData.workspaceId, seedData.repositoryId, number),
          head_branch: `feat/change-${number}`,
          checks_state: pending ? "pending" : "success",
          mergeable_state: "clean",
        });
        await apiClient.mockGitHubSeedPRFeedback({
          owner: "testorg",
          repo: "testrepo",
          pr_number: number,
          checks: [
            pending
              ? { name: "CI", status: "in_progress" }
              : { name: "CI", status: "completed", conclusion: "success" },
          ],
        });
      }
    };
    await link(task.id, 2);
    const indicators = [];
    for (const row of rows) {
      const item = await apiClient.createTask(seedData.workspaceId, row.title, {
        workflow_id: workflow.id,
        workflow_step_id: inboxStep.id,
        agent_profile_id: seedData.agentProfileId,
        repository_ids: [seedData.repositoryId],
      });
      await link(item.id, row.count);
      const indicator = sidebarIcon(testPage, item.id, row.title);
      indicators.push({ indicator, count: row.count });
    }
    await testPage.goto("/tasks");
    const icon = sidebarIcon(testPage, task.id, title);
    await expect(icon).toHaveAttribute("data-pr-count", "2");
    await expect(icon).toHaveCSS("width", "21px");
    await expect(icon.getByText("2", { exact: true })).toBeVisible();
    for (const { indicator, count } of indicators) {
      await expect(indicator).toHaveAttribute("data-pr-count", String(count));
      await expect(indicator).toHaveCSS("width", "21px");
      await expect(indicator).toHaveText(count === 2 ? "2" : "");
    }
    const ring = icon.getByTestId("pr-ci-bubble-in-progress");
    await expect(ring).toBeVisible();
    const halo = await ring.boundingBox();
    const digit = await icon.getByText("2", { exact: true }).boundingBox();
    expect(digit!.y).toBeGreaterThanOrEqual(halo!.y + halo!.height);
    expect(digit!.x + digit!.width / 2).toBeCloseTo(halo!.x + halo!.width / 2, 0);
    const capture = new PrAssetCapture(testPage, testInfo.file, { captureKey: "count" });
    await capture.screenshot("compact-pr-count", {
      caption: "Two linked PRs share the existing task icon width.",
    });
    capture.flush();
    await icon.focus();
    await expect(icon).toHaveAttribute("aria-label", /2 pull request statuses/);
    await expect(testPage.getByTestId("pr-task-summary-scroll-body")).toContainText(
      "2 pull requests",
    );
    await expect(icon).toHaveCSS("width", "21px");
  });

  test("shows failed checks while CI runs and updates both signals", async ({
    testPage,
    apiClient,
    seedData,
  }, testInfo) => {
    test.setTimeout(120_000);
    await testPage.emulateMedia({ reducedMotion: "reduce" });
    await testPage.addInitScript(() => localStorage.setItem("theme", "light"));
    const title = "Mixed CI status";
    const { task } = await seedCITest(
      apiClient,
      seedData.workspaceId,
      seedData.agentProfileId,
      seedData.repositoryId,
      title,
    );
    const pr = basePR(task.id, seedData.workspaceId, seedData.repositoryId, 608);
    await apiClient.mockGitHubAssociateTaskPR({ ...pr, mergeable_state: "clean" });
    const publish = (checks: typeof mixedPRChecks) =>
      publishSelectedPRChecks(apiClient, seedData.workspaceId, {
        owner: pr.owner,
        repo: pr.repo,
        pr_number: pr.pr_number,
        checks,
      });
    await publish(mixedPRChecks);

    await testPage.goto("/tasks");
    const icon = sidebarIcon(testPage, task.id, title);
    const mixedBadge = "pr-ci-bubble-failed-in-progress";
    await expect(icon.getByTestId(mixedBadge)).toBeVisible();
    await expect(icon.getByTestId("pr-ci-bubble-failed")).toHaveCount(0);
    await expect(icon).toHaveAttribute("aria-label", /Checks failed\. CI is still in progress\./);
    await expectPRProgressRing(icon, "static");
    await expectFailingPRRing(icon.getByTestId(mixedBadge));
    await expectPRCornerGeometry(icon, mixedBadge, 14);
    await icon.focus();
    const tooltip = testPage.locator('[data-slot="tooltip-content"]:not([data-state="closed"])');
    const ciRow = tooltip.getByTestId(/^pr-task-status-ci(?:-ci-state)?$/);
    await expect(ciRow).toHaveCount(1);
    await expect(ciRow).toContainText("Checks failed. CI is still in progress.");
    await testPage.keyboard.press("Escape");
    await icon.hover();
    await expect(ciRow).toContainText("Checks failed. CI is still in progress.");

    await testPage.goto(`/t/${task.id}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    const topbar = session.prTopbarButton();
    const composer = session.prStatusChip();
    const prLabel = `#${pr.pr_number}`;
    await expectTopbarPRCornerGeometry(topbar, mixedBadge, prLabel);
    const label = topbar.getByText(prLabel, { exact: true });
    const labelX = await label.evaluate((node) => node.getBoundingClientRect().x);
    await expectPRProgressRing(topbar, "static");
    await expectFailingPRRing(topbar.getByTestId(mixedBadge));
    const composerMark = composer.getByTestId(mixedBadge);
    await expectPRProgressRing(composerMark, "static");
    await expectFailingPRRing(composerMark);
    await expect(composer).toHaveAttribute(
      "aria-label",
      /Checks failed\. CI is still in progress\./,
    );
    const capture = new PrAssetCapture(testPage, testInfo.file, { captureKey: "mixed" });
    if (capture.capturing) {
      await sidebarIcon(testPage, task.id, title).hover();
      await expect(ciRow).toContainText("Checks failed. CI is still in progress.");
    }
    await capture.screenshot("desktop-combined-ci", {
      caption:
        "The desktop task row and composer show a red CI spinner, with both CI states in the task row tooltip.",
    });
    capture.flush();

    await testPage.emulateMedia({ reducedMotion: "no-preference" });
    await expectPRProgressRing(topbar, "animated");
    await publish([
      mixedPRChecks[0],
      { ...mixedPRChecks[1], status: "completed", conclusion: "success" },
    ]);
    await expectTopbarPRCornerGeometry(topbar, "pr-ci-bubble-failed", prLabel);
    await expect(composer.getByTestId(mixedBadge)).toHaveCount(0);
    await publish(mixedPRChecks);
    await expect(composer.getByTestId(mixedBadge)).toBeVisible();
    await publish([{ ...mixedPRChecks[0], conclusion: "success" }, mixedPRChecks[1]]);
    await expectTopbarPRCornerGeometry(topbar, "pr-ci-bubble-in-progress", prLabel);
    expect(await label.evaluate((node) => node.getBoundingClientRect().x)).toBeCloseTo(labelX, 1);
    await expectPRProgressRing(topbar, "animated");
    await expect(composer).toHaveAttribute("data-status", "in_progress");
  });

  test("keeps approval and running checks in one combined badge across reload", async ({
    testPage,
    apiClient,
    seedData,
  }, testInfo) => {
    test.setTimeout(120_000);
    await testPage.emulateMedia({ reducedMotion: "reduce" });
    await testPage.addInitScript(() => localStorage.setItem("theme", "dark"));
    const title = "Combined approval and progress";
    const { task } = await seedCITest(
      apiClient,
      seedData.workspaceId,
      seedData.agentProfileId,
      seedData.repositoryId,
      title,
    );
    const prNumber = 703;
    const headSHA = `head-${prNumber}`;
    const pr = {
      ...basePR(task.id, seedData.workspaceId, seedData.repositoryId, prNumber),
      head_sha: headSHA,
      mergeable_state: "clean",
      review_state: "pending",
      pending_review_count: 1,
      head_repo_owner: "contributor",
      head_repo_name: "testrepo-fork",
    };
    await apiClient.mockGitHubAssociateTaskPR(pr);
    const workflowRun = (id: number, conclusion: "action_required" | "success") => ({
      id,
      run_attempt: 1,
      workflow_id: 93444456632,
      name: "Claude Code",
      event: "pull_request_review_comment",
      status: "completed",
      conclusion,
      head_sha: headSHA,
      head_branch: pr.head_branch,
      head_repo_owner: "contributor",
      head_repo_name: "testrepo-fork",
      html_url: `https://github.com/testorg/testrepo/actions/runs/${id}`,
      created_at: "2026-12-04T12:00:00Z",
      updated_at: "2026-12-04T12:10:00Z",
      pull_requests: [
        {
          number: prNumber,
          head_sha: headSHA,
          head_branch: pr.head_branch,
          head_repo_owner: "contributor",
          head_repo_name: "testrepo-fork",
        },
      ],
    });
    const runningChecks = [
      makePRCheckRun({
        id: 1,
        suiteId: 101,
        name: "Lint",
        status: "completed",
        conclusion: "success",
        htmlUrl: "",
      }),
      makePRCheckRun({
        id: 2,
        suiteId: 102,
        name: "Integration",
        status: "in_progress",
        htmlUrl: "",
      }),
    ];
    const publish = (
      checks: typeof runningChecks,
      runs = [workflowRun(48849048999, "action_required")],
    ) =>
      publishSelectedPRChecks(apiClient, seedData.workspaceId, {
        owner: pr.owner,
        repo: pr.repo,
        pr_number: pr.pr_number,
        checks,
        workflow_runs: runs,
      });

    await publish(runningChecks);
    await waitForCIState(apiClient, seedData.workspaceId, task.id, "approval_required");
    await waitForCornerProgress(apiClient, seedData.workspaceId, task.id, true);

    await testPage.goto("/tasks");
    const icon = sidebarIcon(testPage, task.id, title);
    const combinedBadge = "pr-ci-bubble-approval-required";
    await expect(icon.getByTestId(combinedBadge)).toBeVisible({ timeout: 15_000 });
    await expect(icon.getByTestId(combinedBadge)).toHaveAttribute("data-combined", "true");
    await expectPRCornerGeometry(icon, combinedBadge, 14);
    await expectPRProgressRing(icon, "static");
    await expect(icon).toHaveAttribute("aria-label", /Awaiting maintainer approval/);
    await expect(icon).toHaveAttribute("aria-label", /Checks running/);
    await icon.focus();
    const tooltip = testPage.locator('[data-slot="tooltip-content"]:not([data-state="closed"])');
    await expect(tooltip.getByTestId("pr-workflow-approval-explanation")).toContainText(
      "Approval lets this workflow run.",
    );
    await expect(tooltip.getByTestId("pr-task-status-ci-workflow-attention")).toContainText(
      "Awaiting maintainer approval",
    );
    const ciRow = tooltip.getByTestId(/^pr-task-status-ci(?:-ci-state)?$/);
    await expect(ciRow).toHaveCount(1);
    await expect(ciRow).toContainText("In progress");
    await testPage.keyboard.press("Escape");

    await testPage.reload();
    await expect(icon.getByTestId(combinedBadge)).toHaveAttribute("data-combined", "true");
    await expect(icon).toHaveAttribute("aria-label", /Checks running/);

    await testPage.goto(`/t/${task.id}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    const topbar = session.prTopbarButton();
    await expectTopbarPRCornerGeometry(topbar, combinedBadge, `#${prNumber}`);
    await expectPRProgressRing(topbar, "static");
    await expect(topbar).toHaveAttribute("aria-label", /Checks running/);
    await expect(topbar).toHaveAttribute("aria-label", /Awaiting maintainer approval/);
    const capture = new PrAssetCapture(testPage, testInfo.file, { captureKey: "approval" });
    await capture.screenshot("desktop-combined-approval", {
      caption:
        "The desktop task row and top bar show an amber spinner above the approval lock with both conditions named.",
    });
    capture.flush();
  });

  test("shows a draft CI failure before hover and clears on success", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    test.setTimeout(120_000);
    const title = "Draft CI bubble";
    const { task } = await seedCITest(
      apiClient,
      seedData.workspaceId,
      seedData.agentProfileId,
      seedData.repositoryId,
      title,
    );
    await apiClient.mockGitHubAssociateTaskPR({
      ...basePR(task.id, seedData.workspaceId, seedData.repositoryId, 601),
      checks_state: "failure",
      mergeable_state: "draft",
    });
    await seedCheck(apiClient, 601, "failure");
    await waitForCIState(apiClient, seedData.workspaceId, task.id, "failed");

    await testPage.goto("/tasks");
    const icon = sidebarIcon(testPage, task.id, title);
    await expect(icon).toBeVisible({ timeout: 15_000 });
    await expect(icon).toHaveClass(/text-muted-foreground/);
    await expect(icon.getByTestId("pr-ci-bubble-failed")).toBeVisible();
    await expect(icon).toHaveAttribute("aria-label", /Checks failed/);
    await prCapture.screenshot("desktop-draft-ci-failure-bubble", {
      caption: "Draft task keeps the muted PR glyph and shows a separate red CI bubble.",
    });

    await icon.hover();
    const summary = testPage
      .locator('[data-slot="tooltip-content"]:not([data-state="closed"])')
      .getByTestId("pr-task-summary-scroll-body")
      .getByTestId("pr-task-status-summary")
      .filter({ hasText: "PR #601" })
      .first();
    await expect(summary.getByTestId("pr-task-status-ci")).toContainText("Failed");

    await apiClient.mockGitHubAssociateTaskPR({
      ...basePR(task.id, seedData.workspaceId, seedData.repositoryId, 601),
      checks_state: "success",
      mergeable_state: "draft",
    });
    await seedCheck(apiClient, 601, "success");
    await waitForCIState(apiClient, seedData.workspaceId, task.id, "none");
    await expect(icon.getByTestId("pr-ci-bubble-failed")).toHaveCount(0);
    await expect(icon).toHaveClass(/text-muted-foreground/);
  });

  test("prioritizes conflict in the badge while keeping CI details and automation", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    test.setTimeout(120_000);
    const title = "Conflicted CI bubble";
    const { task } = await seedCITest(
      apiClient,
      seedData.workspaceId,
      seedData.agentProfileId,
      seedData.repositoryId,
      title,
    );
    const pr = basePR(task.id, seedData.workspaceId, seedData.repositoryId, 602);
    await apiClient.mockGitHubAssociateTaskPR({
      ...pr,
      checks_state: "failure",
      mergeable_state: "dirty",
      has_merge_conflicts: true,
    });
    await publishSelectedPRChecks(apiClient, seedData.workspaceId, {
      owner: pr.owner,
      repo: pr.repo,
      pr_number: pr.pr_number,
      checks: mixedPRChecks,
    });
    await apiClient.updateTaskCIAutomationOptions(task.id, {
      repository_id: seedData.repositoryId,
      pr_number: 602,
      auto_fix_enabled: true,
      auto_merge_enabled: true,
    });
    await waitForCIState(apiClient, seedData.workspaceId, task.id, "failed");
    await expect
      .poll(async () => {
        const response = await apiClient.listTasks(seedData.workspaceId);
        const pullRequest = response.tasks.find((candidate) => candidate.id === task.id)
          ?.status_summary?.pull_request;
        return {
          conflicts: pullRequest?.has_merge_conflicts === true,
          autoFix: pullRequest?.auto_fix_enabled === true,
          autoMerge: pullRequest?.auto_merge_enabled === true,
        };
      })
      .toMatchObject({ conflicts: true, autoFix: true, autoMerge: true });

    await testPage.goto("/tasks");
    const icon = sidebarIcon(testPage, task.id, title);
    await expect(icon).toBeVisible({ timeout: 15_000 });
    await expect(icon).toHaveClass(/text-red-500/);
    await expect(icon.getByTestId("pr-ci-bubble-failed-in-progress")).toHaveCount(0);
    await expect(icon.getByTestId("pr-merge-conflict-warning")).toBeVisible();
    await expectPRAutomationDotGeometry(icon);
    await expect(icon).toHaveAttribute("aria-label", /Checks failed\. CI is still in progress\./);
    await expect(icon).toHaveAttribute("aria-label", /Conflicts/);

    await expectConflictCornerGeometry(icon, 14);
    await prCapture.screenshot("desktop-ci-conflict-automation", {
      caption: "The conflict triangle takes the corner while CI details and automation remain.",
    });

    await icon.hover();
    const summary = testPage
      .locator('[data-slot="tooltip-content"]:not([data-state="closed"])')
      .getByTestId("pr-task-summary-scroll-body")
      .getByTestId("pr-task-status-summary")
      .filter({ hasText: "PR #602" })
      .first();
    const ciRow = summary.getByTestId(/^pr-task-status-ci(?:-ci-state)?$/);
    await expect(ciRow).toHaveCount(1);
    await expect(ciRow).toContainText("Checks failed. CI is still in progress.");
    await expect(summary.getByTestId("pr-task-status-merge")).toContainText("Conflicts");

    await testPage.goto(`/t/${task.id}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    const topbar = session.prTopbarButton();
    await expect(topbar.locator("svg.tabler-icon-git-pull-request")).toHaveClass(/text-red-500/);
    await expectConflictCornerGeometry(topbar, 16);
  });

  test("explains all-skipped checks without a bubble or a passed claim", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);
    const title = "All skipped CI";
    const { task } = await seedCITest(
      apiClient,
      seedData.workspaceId,
      seedData.agentProfileId,
      seedData.repositoryId,
      title,
    );
    const pr = basePR(task.id, seedData.workspaceId, seedData.repositoryId, 603);
    await apiClient.mockGitHubAssociateTaskPR(pr);
    await apiClient.mockGitHubSeedPRFeedback({
      owner: "testorg",
      repo: "testrepo",
      pr_number: 603,
      checks: [
        {
          name: "docs",
          source: "check_run",
          status: "completed",
          conclusion: "skipped",
          html_url: "",
          output: "",
        },
        {
          name: "lint",
          source: "check_run",
          status: "completed",
          conclusion: "skipped",
          html_url: "",
          output: "",
        },
      ],
    });
    await waitForCIState(apiClient, seedData.workspaceId, task.id, "none");

    await testPage.goto(`/t/${task.id}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    await session.hoverPRTopbar();
    await expect
      .poll(async () => (await apiClient.listTaskPRs(task.id))[0]?.check_summary?.skipped ?? 0, {
        timeout: 30_000,
        message: "Expected selected skipped checks to persist",
      })
      .toBe(2);

    await testPage.goto("/tasks");
    const icon = sidebarIcon(testPage, task.id, title);
    await expect(icon).toBeVisible({ timeout: 15_000 });
    await expect(icon.getByTestId("pr-ci-bubble-failed")).toHaveCount(0);
    await expect(icon.getByTestId("pr-ci-bubble-in-progress")).toHaveCount(0);

    await icon.hover();
    const summary = testPage
      .locator('[data-slot="tooltip-content"]:not([data-state="closed"])')
      .getByTestId("pr-task-summary-scroll-body")
      .getByTestId("pr-task-status-summary")
      .filter({ hasText: "PR #603" })
      .first();
    const ciRow = summary.getByTestId("pr-task-status-ci");
    await expect(ciRow).toContainText("All checks skipped");
    await expect(ciRow).not.toContainText("Passed");
    await expect(ciRow).toContainText("Last detailed observation");
  });

  test("PR check indicator stays stable across same-head refreshes", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    test.setTimeout(120_000);
    const title = "Running CI stability";
    await testPage.emulateMedia({ reducedMotion: "reduce" });
    const { task } = await seedCITest(
      apiClient,
      seedData.workspaceId,
      seedData.agentProfileId,
      seedData.repositoryId,
      title,
    );
    const pr = basePR(task.id, seedData.workspaceId, seedData.repositoryId, 606);
    await apiClient.mockGitHubAssociateTaskPR({
      ...pr,
      checks_state: "failure",
      checks_total: 3,
      checks_passing: 1,
    });
    const runningChecks = [
      {
        name: "build",
        source: "check_run",
        status: "completed",
        conclusion: "success",
        html_url: "",
        output: "",
      },
      {
        name: "integration",
        source: "check_run",
        status: "in_progress",
        conclusion: "",
        html_url: "",
        output: "",
      },
      {
        name: "deploy",
        source: "check_run",
        status: "completed",
        conclusion: "cancelled",
        html_url: "",
        output: "",
      },
    ];
    await apiClient.mockGitHubSeedPRFeedback({
      owner: "testorg",
      repo: "testrepo",
      pr_number: 606,
      checks: runningChecks,
    });
    const batchRefresh = () =>
      apiClient.mockGitHubRefreshTaskPRBatch({
        task_id: task.id,
        owner: "testorg",
        repo: "testrepo",
        pr_number: 606,
        pr_url: pr.pr_url,
        pr_title: pr.pr_title,
        head_branch: pr.head_branch,
        base_branch: pr.base_branch,
        head_sha: pr.head_sha,
        rollup_state: "FAILURE",
        check_run_counts: [
          { state: "SUCCESS", count: 1 },
          { state: "IN_PROGRESS", count: 1 },
          { state: "CANCELLED", count: 1 },
        ],
      });

    // The indicator is amber before the disclosure opens.
    await batchRefresh();
    await waitForCIState(apiClient, seedData.workspaceId, task.id, "in_progress");
    await testPage.goto("/tasks");
    const icon = sidebarIcon(testPage, task.id, title);
    await expect(icon).toBeVisible({ timeout: 15_000 });
    await expectPRProgressRing(icon.getByTestId("pr-ci-bubble-in-progress"), "static");
    const halo = await expectPRCornerGeometry(icon, "pr-ci-bubble-in-progress", 14);
    const trigger = await icon.boundingBox();
    if (!trigger) throw new Error("Expected sidebar PR trigger bounds");
    expect(halo.x + halo.width).toBeLessThanOrEqual(trigger.x + trigger.width);
    await expect(icon.getByTestId("pr-ci-bubble-failed")).toHaveCount(0);
    await prCapture.screenshot("github-pr-ci-stable-desktop", {
      caption: "Desktop task row keeps the amber CI indicator before disclosure.",
    });

    await icon.hover();
    const tooltip = testPage.locator('[data-slot="tooltip-content"]:not([data-state="closed"])');
    await expect(tooltip.getByTestId(/^pr-task-status-ci/).first()).toContainText("In progress", {
      timeout: 15_000,
    });
    await testPage.mouse.move(0, 0);
    await expect(tooltip).toBeHidden();

    const before = await apiClient.listTaskPRs(task.id);
    const beforeObservedAt = before[0]?.check_summary?.display?.observed_at;
    if (!beforeObservedAt) throw new Error("Expected an initial display observation");
    await batchRefresh();
    await expect
      .poll(
        async () => {
          const refreshed = (await apiClient.listTaskPRs(task.id))[0];
          const summary = refreshed?.check_summary;
          const display = summary?.display;
          if (
            !refreshed?.head_sha ||
            summary?.head_sha !== refreshed.head_sha ||
            !display?.observed_at
          ) {
            return false;
          }
          return Date.parse(display.observed_at) > Date.parse(beforeObservedAt);
        },
        {
          timeout: 30_000,
          message: "Expected a causally confirmed later batch to advance the display observation",
        },
      )
      .toBe(true);
    await waitForCIState(apiClient, seedData.workspaceId, task.id, "in_progress");
    await expect(icon.getByTestId("pr-ci-bubble-in-progress")).toBeVisible();
    await expect(icon.getByTestId("pr-ci-bubble-failed")).toHaveCount(0);
    await prCapture.screenshot("github-pr-ci-stable-desktop-refreshed", {
      caption: "Desktop task row retains the amber CI indicator after a later batch.",
    });

    await icon.hover();
    const refreshedTooltip = testPage.locator(
      '[data-slot="tooltip-content"]:not([data-state="closed"])',
    );
    await expect(refreshedTooltip.getByTestId(/^pr-task-status-ci/).first()).toContainText(
      "In progress",
      { timeout: 15_000 },
    );
  });

  test("uses the conflict corner badge in the task topbar and retains failed CI", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);
    const title = "Topbar draft CI bubble";
    const { task } = await seedCITest(
      apiClient,
      seedData.workspaceId,
      seedData.agentProfileId,
      seedData.repositoryId,
      title,
    );
    await apiClient.mockGitHubAssociateTaskPR({
      ...basePR(task.id, seedData.workspaceId, seedData.repositoryId, 604),
      checks_state: "failure",
      mergeable_state: "dirty",
      has_merge_conflicts: true,
    });
    await seedCheck(apiClient, 604, "failure");
    await waitForCIState(apiClient, seedData.workspaceId, task.id, "failed");

    await testPage.goto(`/t/${task.id}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    const button = session.prTopbarButton();
    await expect(button).toBeVisible({ timeout: 15_000 });
    await expect(button.getByTestId("pr-ci-bubble-failed")).toHaveCount(0);
    await expect(button.getByTestId("pr-merge-conflict-warning")).toBeVisible();
    await expect(button).toHaveAttribute("aria-label", /Checks failed/);
    await expect(button).toHaveAttribute("aria-label", /Conflicts/);
    await expectTopbarPRCornerGeometry(button, "pr-merge-conflict-warning", "#604");
  });
});

test.describe("PR CI bubble on Kanban", () => {
  test("keeps a passing draft card free of bubbles", async ({ testPage, apiClient, seedData }) => {
    test.setTimeout(120_000);
    const title = "Passing draft CI";
    const { task } = await seedCITest(
      apiClient,
      seedData.workspaceId,
      seedData.agentProfileId,
      seedData.repositoryId,
      title,
    );
    await apiClient.mockGitHubAssociateTaskPR({
      ...basePR(task.id, seedData.workspaceId, seedData.repositoryId, 605),
      checks_state: "success",
      mergeable_state: "draft",
    });
    await seedCheck(apiClient, 605, "success");
    await waitForCIState(apiClient, seedData.workspaceId, task.id, "none");

    const kanban = new KanbanPage(testPage);
    await kanban.goto();
    const card = kanban.board.getByTestId(`pr-task-icon-${task.id}`);
    await expect(card).toBeVisible({ timeout: 15_000 });
    await expect(card.getByTestId("pr-ci-bubble-failed")).toHaveCount(0);
    await expect(card.getByTestId("pr-ci-bubble-in-progress")).toHaveCount(0);
  });
});
