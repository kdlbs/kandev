import { test, expect, type SeedData } from "../../fixtures/test-base";
import { SessionPage } from "../../pages/session-page";
import type { ApiClient } from "../../helpers/api-client";
import { waitForFiniteAnimations } from "../../helpers/animations";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import { installNewerNegativePRProjectionFixture } from "../../helpers/pr-negative-projection-fixture";
import {
  expectConflictCornerGeometry,
  expectPRAutomationDotGeometry,
  expectPRCornerGeometry,
} from "../../helpers/pr-badge-geometry";
import { publishSelectedPRChecks } from "../../helpers/pr-checks";

const OWNER = "testorg";
const REPO = "testrepo";
const PR_NUMBER = 190;

async function seedSidebarAutomation(
  apiClient: ApiClient,
  seedData: SeedData,
  options: { withApprovalDetails?: boolean } = {},
): Promise<{ navigationTaskId: string; targetTaskId: string }> {
  await apiClient.mockGitHubReset();
  await apiClient.mockGitHubSetUser("test-user");
  const stepOptions = {
    workflow_id: seedData.workflowId,
    workflow_step_id: seedData.startStepId,
  };
  const navigationTask = await apiClient.seedTask(
    seedData.workspaceId,
    "Mobile automation navigation",
    stepOptions,
  );
  const targetTask = await apiClient.seedTask(
    seedData.workspaceId,
    "Mobile automation target",
    stepOptions,
  );
  const headSHA = "mobile-sidebar-workflow-head";
  await apiClient.mockGitHubAssociateTaskPR({
    task_id: targetTask.task_id,
    workspace_id: seedData.workspaceId,
    repository_id: seedData.repositoryId,
    owner: OWNER,
    repo: REPO,
    pr_number: PR_NUMBER,
    pr_url: `https://github.com/${OWNER}/${REPO}/pull/${PR_NUMBER}`,
    pr_title: "Mobile sidebar automation indicators",
    head_branch: "feat/mobile-sidebar-automation-indicators",
    base_branch: "main",
    author_login: "test-user",
    state: "open",
    review_state: options.withApprovalDetails ? "pending" : "approved",
    pending_review_count: options.withApprovalDetails ? 1 : 0,
    required_reviews: options.withApprovalDetails ? 1 : 0,
    checks_state: "success",
    // Keep auto-merge enabled for the indicator while showing approval alone.
    mergeable_state: "clean",
    has_merge_conflicts: false,
    head_sha: headSHA,
    head_repo_owner: "contributor",
    head_repo_name: "demo-fork",
  });
  await publishSelectedPRChecks(apiClient, seedData.workspaceId, {
    owner: OWNER,
    repo: REPO,
    pr_number: PR_NUMBER,
    ...(options.withApprovalDetails
      ? {
          checks: [
            {
              name: "Passing mobile checks",
              source: "check_run",
              status: "completed",
              conclusion: "success",
              html_url: "",
              output: "",
            },
          ],
        }
      : {}),
    workflow_runs: [
      {
        id: 3919001,
        run_attempt: 1,
        workflow_id: 3919,
        name: "Mobile fork checks",
        event: "pull_request",
        status: "completed",
        conclusion: "action_required",
        head_sha: headSHA,
        head_branch: "feat/mobile-sidebar-automation-indicators",
        head_repo_owner: "contributor",
        head_repo_name: "demo-fork",
        html_url: "https://github.com/testorg/testrepo/actions/runs/3919001",
        pull_requests: [
          {
            number: PR_NUMBER,
            head_sha: headSHA,
            head_branch: "feat/mobile-sidebar-automation-indicators",
            head_repo_owner: "contributor",
            head_repo_name: "demo-fork",
          },
        ],
      },
    ],
    workflow_jobs: [{ run_id: 3919001, run_attempt: 1, jobs: [] }],
  });
  await apiClient.updateTaskCIAutomationOptions(targetTask.task_id, {
    repository_id: seedData.repositoryId,
    pr_number: PR_NUMBER,
    auto_fix_enabled: true,
    auto_merge_enabled: true,
  });
  return { navigationTaskId: navigationTask.task_id, targetTaskId: targetTask.task_id };
}

test.describe("Mobile sidebar PR automation indicators", () => {
  test("shows pending settings then omits disabled automation in the drawer", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    const { navigationTaskId, targetTaskId } = await seedSidebarAutomation(apiClient, seedData);
    await apiClient.updateTaskCIAutomationOptions(targetTaskId, {
      repository_id: seedData.repositoryId,
      pr_number: PR_NUMBER,
      auto_fix_enabled: false,
      auto_merge_enabled: false,
    });
    await testPage.goto(`/t/${navigationTaskId}`);
    await new SessionPage(testPage).waitForLoad();

    let releaseOptions!: () => void;
    const pendingOptions = new Promise<void>((resolve) => {
      releaseOptions = resolve;
    });
    await testPage.route(`**/api/v1/github/tasks/${targetTaskId}/ci-options`, async (route) => {
      const response = await route.fetch();
      await pendingOptions;
      await route.fulfill({ response });
    });
    try {
      await testPage.getByTestId("mobile-task-picker-trigger").tap();
      const picker = testPage.getByRole("dialog", { name: "Tasks" });
      const row = picker.locator(`[data-task-row-id="${targetTaskId}"]`);
      await row.getByTestId(`pr-task-icon-${targetTaskId}`).tap();
      const drawer = testPage.getByTestId(`pr-task-automation-drawer-${targetTaskId}`);
      await expect(drawer).toBeVisible();
      const automation = drawer.getByTestId("pr-task-automation-details");
      await expect(automation).toContainText("Loading pull request details");
      await waitForFiniteAnimations(drawer);
      await prCapture.screenshot("sidebar-pr-automation-loading-mobile", {
        caption:
          "Phone PR drawer shows pending automation settings before hiding disabled actions.",
      });
      releaseOptions();
      await expect(drawer.getByTestId("pr-task-status-number")).toHaveText(`PR #${PR_NUMBER}`);
      await expect(automation).toHaveCount(0);
    } finally {
      releaseOptions();
      await testPage.unrouteAll({ behavior: "wait" });
    }
  });

  // @covers AC-UI-PR-TASK-STATUS-SUMMARY-001.2/.3/.17/.24
  // @covers AC-INTEGRATIONS-GITHUB-WORKFLOW-ATTENTION-003.4/.8
  test("shows merged PR details in the drawer after a newer negative approval projection", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    test.setTimeout(120_000);
    const stepOptions = {
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
    };
    const navigationTask = await apiClient.seedTask(
      seedData.workspaceId,
      "Mobile negative projection navigation",
      stepOptions,
    );
    const targetTask = await apiClient.seedTask(
      seedData.workspaceId,
      "Mobile merged negative projection target",
      { ...stepOptions, state: "IN_PROGRESS" },
    );
    await apiClient.seedTaskSession(navigationTask.task_id, {
      state: "WAITING_FOR_INPUT",
      agentProfileId: seedData.agentProfileId,
    });
    await apiClient.seedTaskSession(targetTask.task_id, {
      state: "WAITING_FOR_INPUT",
      agentProfileId: seedData.agentProfileId,
    });
    await apiClient.mockGitHubReset();
    await apiClient.mockGitHubSetUser("test-user");
    await apiClient.mockGitHubAssociateTaskPR({
      workspace_id: seedData.workspaceId,
      repository_id: seedData.repositoryId,
      task_id: targetTask.task_id,
      owner: OWNER,
      repo: REPO,
      pr_number: PR_NUMBER,
      pr_url: `https://github.com/${OWNER}/${REPO}/pull/${PR_NUMBER}`,
      pr_title: "Mobile merged negative approval fixture",
      head_branch: "feature/mobile-negative-approval",
      base_branch: "main",
      author_login: "negative-author",
      state: "merged",
      review_state: "approved",
      checks_state: "success",
      mergeable_state: "clean",
    });
    const assertProjectionTimestamps = await installNewerNegativePRProjectionFixture(
      testPage,
      targetTask.task_id,
      PR_NUMBER,
    );

    await testPage.goto(`/t/${navigationTask.task_id}`);
    await new SessionPage(testPage).waitForLoad();
    const navigationURL = testPage.url();
    await testPage.getByTestId("mobile-task-picker-trigger").tap();
    const sheet = testPage.getByRole("dialog", { name: "Tasks" });
    await waitForFiniteAnimations(sheet);
    const targetRow = sheet.locator(`[data-task-row-id="${targetTask.task_id}"]`);
    const icon = targetRow.getByTestId(`pr-task-icon-${targetTask.task_id}`);
    await expect(icon).toBeVisible();
    await icon.tap();

    const drawer = testPage.getByTestId(`pr-task-automation-drawer-${targetTask.task_id}`);
    await expect(drawer).toBeVisible();
    await waitForFiniteAnimations(drawer);
    await assertProjectionTimestamps();

    const summary = drawer.getByTestId("pr-task-status-summary");
    await expect(summary.getByTestId("pr-task-status-number")).toHaveText(`PR #${PR_NUMBER}`);
    await expect(summary.getByTestId("pr-task-status-title")).toHaveText(
      "Mobile merged negative approval fixture",
    );
    await expect(summary.getByTestId("pr-task-status-title-author")).toHaveText(
      "by negative-author",
    );
    await expect(summary.getByTestId("pr-task-status-state-value")).toContainText("Merged");
    await expect(drawer).not.toContainText("Awaiting maintainer approval");
    const drawerBounds = await drawer.boundingBox();
    const viewport = testPage.viewportSize();
    expect(drawerBounds).not.toBeNull();
    expect(viewport).not.toBeNull();
    expect(drawerBounds!.x).toBeGreaterThanOrEqual(0);
    expect(drawerBounds!.y).toBeGreaterThanOrEqual(0);
    expect(drawerBounds!.x + drawerBounds!.width).toBeLessThanOrEqual(viewport!.width);
    expect(drawerBounds!.y + drawerBounds!.height).toBeLessThanOrEqual(viewport!.height);
    await assertNoDocumentHorizontalOverflow(testPage);
    await prCapture.screenshot("sidebar-negative-projection-merged-mobile", {
      caption: "Phone PR drawer retains the merged PR after approval clears.",
    });

    await testPage.keyboard.press("Escape");
    await expect(drawer).toHaveCount(0);
    await expect(icon).toBeFocused();
    await expect(testPage).toHaveURL(navigationURL);
  });

  test("explains approval beside passing checks in the phone PR drawer", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);
    const { navigationTaskId, targetTaskId } = await seedSidebarAutomation(apiClient, seedData, {
      withApprovalDetails: true,
    });

    await testPage.goto(`/t/${navigationTaskId}`);
    await new SessionPage(testPage).waitForLoad();
    await testPage.getByTestId("mobile-task-picker-trigger").tap();
    const sheet = testPage.getByRole("dialog", { name: "Tasks" });
    await waitForFiniteAnimations(sheet);
    const targetRow = sheet.locator(`[data-task-row-id="${targetTaskId}"]`);
    const icon = targetRow.getByTestId(`pr-task-icon-${targetTaskId}`);
    await expect(icon).toBeVisible();
    await expectPRCornerGeometry(icon, "pr-ci-bubble-approval-required", 14);
    await expect(icon).toHaveAttribute("aria-label", /Awaiting maintainer approval/);
    await icon.tap();
    const drawer = testPage.getByTestId(`pr-task-automation-drawer-${targetTaskId}`);
    await expect(drawer).toBeVisible();
    await expect(drawer.getByTestId("pr-workflow-approval-explanation")).toContainText(
      "Approval lets this workflow run.",
    );
    await expect(drawer.getByTestId("pr-task-status-ci-workflow-attention")).toContainText(
      "Awaiting maintainer approval",
    );
    await expect(drawer.getByTestId(/^pr-task-status-ci(?:-ci-state)?$/)).toContainText("Passed");
    await testPage.keyboard.press("Escape");
    await expect(drawer).toBeHidden();
    await expect(icon).toBeFocused();
    await assertNoDocumentHorizontalOverflow(testPage);
  });

  test("shows touch indicators, details, and terminal-state cleanup", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    test.setTimeout(120_000);
    const { navigationTaskId, targetTaskId } = await seedSidebarAutomation(apiClient, seedData);
    await apiClient.seedTaskSession(targetTaskId, {
      state: "WAITING_FOR_INPUT",
      agentProfileId: seedData.agentProfileId,
    });

    await testPage.goto(`/t/${targetTaskId}`);
    const targetSession = new SessionPage(testPage);
    await targetSession.waitForLoad();
    await targetSession.tapPRStatusChip();
    const workflowNotice = targetSession
      .prStatusChipPopoverInner()
      .getByTestId("pr-workflow-attention");
    await expect(workflowNotice).toContainText("Awaiting maintainer approval");
    await expect
      .poll(
        async () => {
          const pullRequests = await apiClient.listTaskPRs(targetTaskId);
          const approvalPR = pullRequests.find(
            (pullRequest) => pullRequest.pr_number === PR_NUMBER,
          );
          return {
            has_merge_conflicts: approvalPR?.has_merge_conflicts === true,
            workflow_attention: approvalPR?.workflow_attention?.state,
          };
        },
        { timeout: 15_000 },
      )
      .toMatchObject({
        has_merge_conflicts: false,
        workflow_attention: "approval_required",
      });

    await apiClient.mockGitHubAssociateTaskPR({
      task_id: targetTaskId,
      workspace_id: seedData.workspaceId,
      repository_id: seedData.repositoryId,
      owner: OWNER,
      repo: REPO,
      pr_number: PR_NUMBER + 1,
      pr_url: `https://github.com/${OWNER}/${REPO}/pull/${PR_NUMBER + 1}`,
      pr_title: "Mobile sidebar second pull request",
      head_branch: "feat/mobile-sidebar-second-pr",
      base_branch: "main",
      author_login: "test-user",
      state: "open",
      review_state: "approved",
      checks_state: "success",
      mergeable_state: "clean",
      head_sha: "mobile-sidebar-second-head",
    });

    await expect
      .poll(
        async () => {
          const response = await apiClient.listTasks(seedData.workspaceId);
          const pullRequest = response.tasks.find((task) => task.id === targetTaskId)
            ?.status_summary?.pull_request;
          return {
            auto_fix_enabled: pullRequest?.auto_fix_enabled,
            auto_merge_enabled: pullRequest?.auto_merge_enabled,
            has_merge_conflicts: pullRequest?.has_merge_conflicts === true,
            workflow_approval_required: pullRequest?.workflow_approval_required,
          };
        },
        { timeout: 15_000 },
      )
      .toMatchObject({
        auto_fix_enabled: true,
        auto_merge_enabled: true,
        has_merge_conflicts: false,
        workflow_approval_required: true,
      });

    await testPage.goto(`/t/${navigationTaskId}`);
    await new SessionPage(testPage).waitForLoad();
    await testPage.reload();
    await new SessionPage(testPage).waitForLoad();
    await testPage.getByTestId("mobile-task-picker-trigger").tap();

    const sheet = testPage.getByRole("dialog", { name: "Tasks" });
    await waitForFiniteAnimations(sheet);
    const targetRow = sheet.locator(`[data-task-row-id="${targetTaskId}"]`);
    await expect(targetRow).toBeVisible();
    const icon = targetRow.getByTestId(`pr-task-icon-${targetTaskId}`);
    await expect(icon).toBeVisible();
    await expectPRAutomationDotGeometry(icon);
    await expect(icon).toHaveAttribute("aria-label", /Awaiting maintainer approval/);
    await expect(icon).not.toHaveAttribute("aria-label", /Conflicts/);
    await expectPRCornerGeometry(icon, "pr-ci-bubble-approval-required", 14);
    await expect(icon.getByTestId("pr-merge-conflict-warning")).toHaveCount(0);
    const approvalContainment = await targetRow.evaluate((row) => {
      const warning = row.querySelector<HTMLElement>(
        '[data-testid="pr-ci-bubble-approval-required"]',
      );
      if (!warning) return null;
      const rowBox = row.getBoundingClientRect();
      const warningBox = warning.getBoundingClientRect();
      return {
        row: { left: rowBox.left, top: rowBox.top, right: rowBox.right, bottom: rowBox.bottom },
        warning: {
          left: warningBox.left,
          top: warningBox.top,
          right: warningBox.right,
          bottom: warningBox.bottom,
        },
      };
    });
    expect(approvalContainment).not.toBeNull();
    expect(approvalContainment!.warning.left).toBeGreaterThanOrEqual(
      approvalContainment!.row.left - 1,
    );
    expect(approvalContainment!.warning.top).toBeGreaterThanOrEqual(
      approvalContainment!.row.top - 1,
    );
    expect(approvalContainment!.warning.right).toBeLessThanOrEqual(
      approvalContainment!.row.right + 1,
    );
    expect(approvalContainment!.warning.bottom).toBeLessThanOrEqual(
      approvalContainment!.row.bottom + 1,
    );
    await assertNoDocumentHorizontalOverflow(testPage);
    await prCapture.screenshot("sidebar-workflow-approval-only-badge-mobile", {
      caption: "Phone task picker shows the amber approval lock with automation indicators.",
    });

    const navigationURL = testPage.url();
    await icon.tap();
    const drawer = testPage.getByTestId(`pr-task-automation-drawer-${targetTaskId}`);
    await expect(drawer).toBeVisible();
    await waitForFiniteAnimations(drawer);
    const automationDetails = drawer.getByTestId("pr-task-automation-details");
    await expect(automationDetails).toBeVisible();
    await expect(automationDetails.getByText(`PR #${PR_NUMBER}`)).toBeVisible();
    await expect(automationDetails.getByText("Auto-fix")).toBeVisible();
    await expect(automationDetails.getByText("Auto-merge")).toBeVisible();
    const statusSummary = drawer.getByTestId("pr-task-status-summary");
    const approvalEntry = statusSummary
      .getByTestId("pr-task-status-entry")
      .filter({ hasText: `PR #${PR_NUMBER}` });
    await expect(approvalEntry.getByText("Awaiting maintainer approval")).toBeVisible();
    await expect(approvalEntry.getByText("Conflicts", { exact: true })).toHaveCount(0);
    await expect(statusSummary.getByTestId("pr-task-status-entry")).toHaveCount(2);
    await assertNoDocumentHorizontalOverflow(testPage);
    await prCapture.screenshot("sidebar-workflow-approval-only-details-mobile", {
      caption: "Phone PR details show approval and automation without leaving the task.",
    });

    await testPage.keyboard.press("Escape");
    await expect(drawer).toHaveCount(0);
    await expect(icon).toBeFocused();
    await expect(testPage).toHaveURL(navigationURL);

    await apiClient.mockGitHubAddPRs([
      {
        number: PR_NUMBER,
        title: "Mobile sidebar automation indicators",
        state: "open",
        head_branch: "feat/mobile-sidebar-automation-indicators",
        head_sha: "mobile-sidebar-workflow-head",
        base_branch: "main",
        author_login: "test-user",
        repo_owner: OWNER,
        repo_name: REPO,
        head_repo_owner: "contributor",
        head_repo_name: "demo-fork",
        mergeable_state: "dirty",
      },
    ]);
    await apiClient.mockGitHubAssociateTaskPR({
      task_id: targetTaskId,
      workspace_id: seedData.workspaceId,
      repository_id: seedData.repositoryId,
      owner: OWNER,
      repo: REPO,
      pr_number: PR_NUMBER,
      pr_url: `https://github.com/${OWNER}/${REPO}/pull/${PR_NUMBER}`,
      pr_title: "Mobile sidebar automation indicators",
      head_branch: "feat/mobile-sidebar-automation-indicators",
      base_branch: "main",
      author_login: "test-user",
      state: "open",
      review_state: "approved",
      checks_state: "success",
      mergeable_state: "dirty",
      has_merge_conflicts: true,
      head_sha: "mobile-sidebar-workflow-head",
      head_repo_owner: "contributor",
      head_repo_name: "demo-fork",
    });
    await expect
      .poll(
        async () => {
          const response = await apiClient.listTasks(seedData.workspaceId);
          const pullRequest = response.tasks.find((task) => task.id === targetTaskId)
            ?.status_summary?.pull_request;
          return {
            hasMergeConflicts: pullRequest?.has_merge_conflicts === true,
            workflowApprovalRequired: pullRequest?.workflow_approval_required === true,
          };
        },
        { timeout: 15_000 },
      )
      .toEqual({ hasMergeConflicts: true, workflowApprovalRequired: true });

    await expect(icon.getByTestId("pr-ci-bubble-approval-required")).toHaveCount(0);
    await expect(icon.getByTestId("pr-merge-conflict-warning")).toBeVisible();
    await expect(icon).toHaveAttribute("aria-label", /Conflicts/);
    await expect(icon).toHaveAttribute("aria-label", /Awaiting maintainer approval/);
    await expectConflictCornerGeometry(icon, 14);
    await prCapture.screenshot("sidebar-workflow-conflict-and-approval-badge-mobile", {
      caption: "Phone task picker gives the corner to conflicts while retaining approval details.",
    });

    await icon.tap();
    const conflictDrawer = testPage.getByTestId(`pr-task-automation-drawer-${targetTaskId}`);
    await expect(conflictDrawer).toBeVisible();
    await waitForFiniteAnimations(conflictDrawer);
    const conflictSummary = conflictDrawer.getByTestId("pr-task-status-summary");
    const conflictEntry = conflictSummary
      .getByTestId("pr-task-status-entry")
      .filter({ hasText: `PR #${PR_NUMBER}` });
    await expect(conflictEntry.getByText("Awaiting maintainer approval")).toBeVisible();
    await expect(conflictEntry.getByText("Conflicts", { exact: true })).toBeVisible();
    await expect(conflictSummary.getByTestId("pr-task-status-entry")).toHaveCount(2);
    await assertNoDocumentHorizontalOverflow(testPage);
    await prCapture.screenshot("sidebar-workflow-conflict-priority-details-mobile", {
      caption: "Phone PR details retain both approval and conflict explanations.",
    });

    await testPage.keyboard.press("Escape");
    await expect(conflictDrawer).toHaveCount(0);
    await expect(icon).toBeFocused();
    await expect(testPage).toHaveURL(navigationURL);

    await apiClient.mockGitHubAssociateTaskPR({
      task_id: targetTaskId,
      workspace_id: seedData.workspaceId,
      repository_id: seedData.repositoryId,
      owner: OWNER,
      repo: REPO,
      pr_number: PR_NUMBER,
      pr_url: `https://github.com/${OWNER}/${REPO}/pull/${PR_NUMBER}`,
      pr_title: "Mobile sidebar automation indicators",
      head_branch: "feat/mobile-sidebar-automation-indicators",
      base_branch: "main",
      author_login: "test-user",
      state: "closed",
      review_state: "approved",
      checks_state: "success",
      mergeable_state: "clean",
      has_merge_conflicts: false,
    });
    await expect
      .poll(async () => {
        const response = await apiClient.listTasks(seedData.workspaceId);
        const pullRequest = response.tasks.find((task) => task.id === targetTaskId)?.status_summary
          ?.pull_request;
        return {
          automationEnabled:
            pullRequest?.auto_fix_enabled === true || pullRequest?.auto_merge_enabled === true,
          workflowApprovalRequired: pullRequest?.workflow_approval_required === true,
        };
      })
      .toEqual({ automationEnabled: false, workflowApprovalRequired: false });
    await expect(icon.getByTestId("pr-task-automation-auto-fix")).toHaveCount(0);
    await expect(icon.getByTestId("pr-task-automation-auto-merge")).toHaveCount(0);
    await expect(icon.getByTestId("pr-merge-conflict-warning")).toHaveCount(0);
    await expect(icon.getByTestId("pr-ci-bubble-approval-required")).toHaveCount(0);
  });

  // @covers AC-UI-PR-TASK-STATUS-SUMMARY-001.23
  test("reaches the final PR and automation details inside the mobile drawer", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    test.setTimeout(120_000);
    const { navigationTaskId, targetTaskId } = await seedSidebarAutomation(apiClient, seedData);
    for (let number = PR_NUMBER + 1; number <= PR_NUMBER + 4; number += 1) {
      await apiClient.mockGitHubAssociateTaskPR({
        task_id: targetTaskId,
        workspace_id: seedData.workspaceId,
        repository_id: seedData.repositoryId,
        owner: OWNER,
        repo: REPO,
        pr_number: number,
        pr_url: `https://github.com/${OWNER}/${REPO}/pull/${number}`,
        pr_title: `Mobile sidebar overflow fixture ${number}: a long pull request title that wraps across multiple lines in the status drawer`,
        head_branch: `feat/mobile-sidebar-overflow-${number}`,
        base_branch: "main",
        author_login: "test-user",
        state: "open",
        review_state: "approved",
        checks_state: "success",
        mergeable_state: "dirty",
        has_merge_conflicts: true,
      });
    }

    await expect.poll(async () => (await apiClient.listTaskPRs(targetTaskId)).length).toBe(5);
    await testPage.goto(`/t/${navigationTaskId}`);
    await new SessionPage(testPage).waitForLoad();
    await testPage.getByTestId("mobile-task-picker-trigger").tap();

    const sheet = testPage.getByRole("dialog", { name: "Tasks" });
    const targetRow = sheet.locator(`[data-task-row-id="${targetTaskId}"]`);
    const icon = targetRow.getByTestId(`pr-task-icon-${targetTaskId}`);
    await icon.tap();

    const drawer = testPage.getByTestId(`pr-task-automation-drawer-${targetTaskId}`);
    await expect(drawer).toBeVisible();
    await waitForFiniteAnimations(drawer);
    const scrollBody = drawer.locator("[data-vaul-no-drag]");
    const entries = scrollBody.getByTestId("pr-task-status-entry");
    await expect(entries).toHaveCount(5, { timeout: 15_000 });
    const lastEntry = entries.last();
    const automation = scrollBody.getByTestId("pr-task-automation-details");
    const viewport = testPage.viewportSize();
    const drawerBox = await drawer.boundingBox();
    const headerBox = await drawer.locator('[data-slot="drawer-header"]').boundingBox();
    expect(viewport).not.toBeNull();
    expect(drawerBox).not.toBeNull();
    expect(headerBox).not.toBeNull();
    expect(drawerBox!.y).toBeGreaterThanOrEqual(0);
    expect(drawerBox!.y + drawerBox!.height).toBeLessThanOrEqual(viewport!.height);
    expect(await scrollBody.evaluate((element) => element.scrollHeight)).toBeGreaterThan(
      await scrollBody.evaluate((element) => element.clientHeight),
    );

    await lastEntry.scrollIntoViewIfNeeded();
    await expect.poll(() => scrollBody.evaluate((element) => element.scrollTop)).toBeGreaterThan(0);
    await expect(lastEntry).toBeInViewport({ ratio: 0.5 });
    await automation.scrollIntoViewIfNeeded();
    await expect(automation).toBeInViewport({ ratio: 0.5 });
    const scrolledHeaderBox = await drawer.locator('[data-slot="drawer-header"]').boundingBox();
    expect(scrolledHeaderBox).not.toBeNull();
    expect(Math.abs(scrolledHeaderBox!.y - headerBox!.y)).toBeLessThanOrEqual(1);
    expect(
      await testPage.evaluate(
        () => document.documentElement.scrollWidth <= document.documentElement.clientWidth,
      ),
    ).toBe(true);
    await prCapture.screenshot("sidebar-pr-summary-overflow-mobile", {
      caption:
        "Mobile PR drawer keeps its header fixed while long PR and automation details scroll",
    });
  });
});
