import { test, expect, type SeedData } from "../../fixtures/test-base";
import { SessionPage } from "../../pages/session-page";
import type { ApiClient } from "../../helpers/api-client";
import { waitForFiniteAnimations } from "../../helpers/animations";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import {
  expectFailingPRRing,
  expectConflictCornerGeometry,
  expectPRCornerGeometry,
  expectPRProgressRing,
} from "../../helpers/pr-badge-geometry";
import { makePRCheckRun, mixedPRChecks, publishSelectedPRChecks } from "../../helpers/pr-checks";
import { PrAssetCapture } from "../../helpers/pr-asset-capture";

const OWNER = "testorg";
const REPO = "testrepo";
const PR_NUMBER = 611;

async function seedMobileCI(
  apiClient: ApiClient,
  seedData: SeedData,
  conflicted = true,
): Promise<{ navigationTaskId: string; targetTaskId: string }> {
  await apiClient.mockGitHubReset();
  await apiClient.mockGitHubSetUser("test-user");
  const stepOptions = {
    workflow_id: seedData.workflowId,
    workflow_step_id: seedData.startStepId,
  };
  const navigationTask = await apiClient.seedTask(
    seedData.workspaceId,
    "Mobile CI navigation",
    stepOptions,
  );
  const targetTask = await apiClient.seedTask(
    seedData.workspaceId,
    "Mobile CI target",
    stepOptions,
  );
  await apiClient.mockGitHubAssociateTaskPR({
    task_id: targetTask.task_id,
    workspace_id: seedData.workspaceId,
    repository_id: seedData.repositoryId,
    owner: OWNER,
    repo: REPO,
    pr_number: PR_NUMBER,
    pr_url: `https://github.com/${OWNER}/${REPO}/pull/${PR_NUMBER}`,
    pr_title: "Mobile draft CI",
    head_branch: "feat/mobile-ci-bubble",
    base_branch: "main",
    author_login: "test-user",
    state: "open",
    head_sha: "mobile-ci-head",
    checks_state: "failure",
    mergeable_state: conflicted ? "draft" : "clean",
    has_merge_conflicts: conflicted,
  });
  await apiClient.mockGitHubSeedPRFeedback({
    owner: OWNER,
    repo: REPO,
    pr_number: PR_NUMBER,
    checks: [{ name: "CI", status: "completed", conclusion: "failure" }],
  });
  await expect
    .poll(async () => {
      const response = await apiClient.listTasks(seedData.workspaceId);
      const pullRequest = response.tasks.find((task) => task.id === targetTask.task_id)
        ?.status_summary?.pull_request;
      return {
        ci_state: pullRequest?.ci_state,
        conflicts: pullRequest?.has_merge_conflicts === true,
      };
    })
    .toMatchObject({ ci_state: "failed", conflicts: conflicted });
  return { navigationTaskId: navigationTask.task_id, targetTaskId: targetTask.task_id };
}

test.describe("Mobile PR CI bubble", () => {
  test("fits the PR count inside the task glyph", async ({
    testPage,
    apiClient,
    seedData,
  }, testInfo) => {
    await testPage.addInitScript(() => localStorage.setItem("theme", "dark"));
    const { navigationTaskId, targetTaskId } = await seedMobileCI(apiClient, seedData, false);
    await apiClient.mockGitHubAssociateTaskPR({
      task_id: targetTaskId,
      workspace_id: seedData.workspaceId,
      repository_id: seedData.repositoryId,
      owner: OWNER,
      repo: REPO,
      pr_number: 612,
      pr_url: "https://github.com/testorg/testrepo/pull/612",
      pr_title: "Release notes",
      head_branch: "feat/notes",
      base_branch: "main",
      author_login: "test-user",
      state: "open",
      checks_state: "success",
      mergeable_state: "clean",
    });
    await testPage.goto(`/t/${navigationTaskId}`);
    await new SessionPage(testPage).waitForLoad();
    await testPage.getByTestId("mobile-task-picker-trigger").tap();
    const icon = testPage
      .getByRole("dialog", { name: "Tasks" })
      .getByTestId(`pr-task-icon-${targetTaskId}`);
    await expect(icon).toHaveAttribute("data-pr-count", "2");
    await expect(icon).toHaveCSS("width", "21px");
    await expect(icon.getByText("2", { exact: true })).toBeVisible();
    const capture = new PrAssetCapture(testPage, testInfo.file, { captureKey: "count" });
    await capture.screenshot("compact-pr-count", {
      caption: "Two linked PRs share the existing task icon width.",
    });
    capture.flush();
    await icon.tap();
    await expect(testPage.getByTestId(`pr-task-automation-drawer-${targetTaskId}`)).toContainText(
      "2 pull requests",
    );
  });

  test("shows failed checks while CI runs in the task picker and composer", async ({
    testPage,
    apiClient,
    seedData,
  }, testInfo) => {
    test.setTimeout(120_000);
    await testPage.emulateMedia({ reducedMotion: "reduce" });
    await testPage.addInitScript(() => localStorage.setItem("theme", "dark"));
    const { navigationTaskId, targetTaskId } = await seedMobileCI(apiClient, seedData, false);
    await publishSelectedPRChecks(apiClient, seedData.workspaceId, {
      owner: OWNER,
      repo: REPO,
      pr_number: PR_NUMBER,
      checks: mixedPRChecks,
    });

    await testPage.goto(`/t/${navigationTaskId}`);
    await new SessionPage(testPage).waitForLoad();
    await testPage.getByTestId("mobile-task-picker-trigger").tap();
    const icon = testPage
      .getByRole("dialog", { name: "Tasks" })
      .getByTestId(`pr-task-icon-${targetTaskId}`);
    const mixedBadge = "pr-ci-bubble-failed-in-progress";
    await expectPRCornerGeometry(icon, mixedBadge, 14);
    await expect(icon).toHaveAttribute("aria-label", /Checks failed\. CI is still in progress\./);
    await expectPRProgressRing(icon, "static");
    await expectFailingPRRing(icon.getByTestId(mixedBadge));
    const capture = new PrAssetCapture(testPage, testInfo.file, { captureKey: "mixed" });
    await capture.screenshot("phone-combined-ci-picker", {
      caption: "The phone task picker shows a red CI spinner.",
    });
    await testPage.emulateMedia({ reducedMotion: "no-preference" });
    await expectPRProgressRing(icon, "animated");
    await testPage.emulateMedia({ reducedMotion: "reduce" });
    const originalURL = testPage.url();
    await icon.tap();
    const summary = testPage.getByTestId(`pr-task-automation-drawer-${targetTaskId}`);
    const ciRow = summary.getByTestId(/^pr-task-status-ci(?:-ci-state)?$/);
    await expect(ciRow).toHaveCount(1);
    await expect(ciRow).toContainText("Checks failed. CI is still in progress.");
    expect(testPage.url()).toBe(originalURL);
    await testPage.keyboard.press("Escape");
    await expect(summary).toBeHidden();
    await expect(icon).toBeFocused();

    await testPage.goto(`/t/${targetTaskId}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    const composerMark = session.prStatusChip().getByTestId(mixedBadge);
    await expectPRProgressRing(composerMark, "static");
    await expectFailingPRRing(composerMark);
    await session.tapPRStatusChip();
    const drawer = session.prStatusChipDrawer();
    await expect(
      drawer.locator("[data-testid='pr-check-group'][data-kind='failed']"),
    ).toContainText("Lint");
    await expect(
      drawer.locator("[data-testid='pr-check-group'][data-kind='in_progress']"),
    ).toContainText("Integration");
    await assertNoDocumentHorizontalOverflow(testPage);
    await capture.screenshot("phone-combined-ci", {
      caption: "The phone PR drawer shows failed and in-progress checks for the same pull request.",
    });
    capture.flush();
  });

  test("shows approval below the progress arc and explains both in the phone drawer", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    test.setTimeout(120_000);
    await testPage.emulateMedia({ reducedMotion: "reduce" });
    await testPage.addInitScript(() => localStorage.setItem("theme", "dark"));
    await apiClient.mockGitHubReset();
    await apiClient.mockGitHubSetUser("test-user");
    const stepOptions = {
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
    };
    const navigationTask = await apiClient.seedTask(
      seedData.workspaceId,
      "Mobile combined navigation",
      stepOptions,
    );
    const targetTask = await apiClient.seedTask(
      seedData.workspaceId,
      "Mobile combined target",
      stepOptions,
    );
    const prNumber = 612;
    const headSHA = "mobile-combined-head";
    await apiClient.mockGitHubAssociateTaskPR({
      task_id: targetTask.task_id,
      workspace_id: seedData.workspaceId,
      repository_id: seedData.repositoryId,
      owner: OWNER,
      repo: REPO,
      pr_number: prNumber,
      pr_url: `https://github.com/${OWNER}/${REPO}/pull/${prNumber}`,
      pr_title: "Mobile combined CI",
      head_branch: "feat/mobile-combined-ci",
      base_branch: "main",
      author_login: "test-user",
      state: "open",
      head_sha: headSHA,
      head_repo_owner: "contributor",
      head_repo_name: "testrepo-fork",
      review_state: "pending",
      pending_review_count: 1,
      required_reviews: 1,
      mergeable_state: "clean",
    });
    await publishSelectedPRChecks(apiClient, seedData.workspaceId, {
      owner: OWNER,
      repo: REPO,
      pr_number: prNumber,
      checks: [
        makePRCheckRun({
          id: 1,
          suiteId: 101,
          name: "Mobile lint",
          status: "completed",
          conclusion: "success",
          htmlUrl: "",
        }),
        makePRCheckRun({
          id: 2,
          suiteId: 102,
          name: "Mobile integration",
          status: "in_progress",
          htmlUrl: "",
        }),
      ],
      workflow_runs: [
        {
          id: 48849049999,
          run_attempt: 1,
          workflow_id: 93444456632,
          name: "Claude Code",
          event: "pull_request_review_comment",
          status: "completed",
          conclusion: "action_required",
          head_sha: headSHA,
          head_branch: "feat/mobile-combined-ci",
          head_repo_owner: "contributor",
          head_repo_name: "testrepo-fork",
          html_url: "https://github.com/testorg/testrepo/actions/runs/48849049999",
          pull_requests: [
            {
              number: prNumber,
              head_sha: headSHA,
              head_branch: "feat/mobile-combined-ci",
              head_repo_owner: "contributor",
              head_repo_name: "testrepo-fork",
            },
          ],
        },
      ],
    });
    await expect
      .poll(async () => {
        const response = await apiClient.listTasks(seedData.workspaceId);
        const pullRequest = response.tasks.find((task) => task.id === targetTask.task_id)
          ?.status_summary?.pull_request;
        return {
          ci_state: pullRequest?.ci_state,
          corner_has_progress: pullRequest?.corner_has_progress === true,
        };
      })
      .toMatchObject({ ci_state: "approval_required", corner_has_progress: true });

    await testPage.goto(`/t/${navigationTask.task_id}`);
    await new SessionPage(testPage).waitForLoad();
    await testPage.getByTestId("mobile-task-picker-trigger").tap();
    const sheet = testPage.getByRole("dialog", { name: "Tasks" });
    await waitForFiniteAnimations(sheet);
    const icon = sheet
      .locator(`[data-task-row-id="${targetTask.task_id}"]`)
      .getByTestId(`pr-task-icon-${targetTask.task_id}`);
    const badge = icon.getByTestId("pr-ci-bubble-approval-required");
    await expect(badge).toBeVisible({ timeout: 15_000 });
    await expect(badge).toHaveAttribute("data-combined", "true");
    await expectPRCornerGeometry(icon, "pr-ci-bubble-approval-required", 14);
    await expectPRProgressRing(icon, "static");
    await expect(icon).toHaveAttribute("aria-label", /Awaiting maintainer approval/);
    await expect(icon).toHaveAttribute("aria-label", /Checks running/);

    await testPage.reload();
    await new SessionPage(testPage).waitForLoad();
    await testPage.getByTestId("mobile-task-picker-trigger").tap();
    const reloadedSheet = testPage.getByRole("dialog", { name: "Tasks" });
    await waitForFiniteAnimations(reloadedSheet);
    const reloadedIcon = reloadedSheet
      .locator(`[data-task-row-id="${targetTask.task_id}"]`)
      .getByTestId(`pr-task-icon-${targetTask.task_id}`);
    await expect(reloadedIcon.getByTestId("pr-ci-bubble-approval-required")).toHaveAttribute(
      "data-combined",
      "true",
    );
    await reloadedIcon.tap();
    const drawer = testPage.getByTestId(`pr-task-automation-drawer-${targetTask.task_id}`);
    await expect(drawer).toBeVisible();
    await expect(drawer.getByTestId("pr-workflow-approval-explanation")).toContainText(
      "Approval lets this workflow run.",
    );
    const drawerCIRow = drawer.getByTestId(/^pr-task-status-ci(?:-ci-state)?$/);
    await expect(drawerCIRow).toHaveCount(1);
    await expect(drawerCIRow).toContainText("In progress");
    await prCapture.screenshot("phone-combined-approval", {
      caption:
        "The phone PR drawer explains the approval hold while showing running checks in the same combined badge.",
    });
    await assertNoDocumentHorizontalOverflow(testPage);
  });

  test("shows the bubble before tap and opens the existing PR drawer from the wide hitbox", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    test.setTimeout(120_000);
    const { navigationTaskId, targetTaskId } = await seedMobileCI(apiClient, seedData);

    await testPage.goto(`/t/${navigationTaskId}`);
    await new SessionPage(testPage).waitForLoad();
    await testPage.getByTestId("mobile-task-picker-trigger").tap();
    const sheet = testPage.getByRole("dialog", { name: "Tasks" });
    await waitForFiniteAnimations(sheet);
    const row = sheet.locator(`[data-task-row-id="${targetTaskId}"]`);
    await expect(row).toBeVisible();
    const icon = row.getByTestId(`pr-task-icon-${targetTaskId}`);
    await expect(icon).toBeVisible();
    await expect(icon.getByTestId("pr-ci-bubble-failed")).toHaveCount(0);
    await expect(icon.getByTestId("pr-merge-conflict-warning")).toBeVisible();
    await expect(icon).toHaveAttribute("aria-label", /Checks failed/);
    await expect(icon).toHaveAttribute("aria-label", /Conflicts/);
    await expectConflictCornerGeometry(icon, 14);
    const touchTarget = await icon.evaluate((element) => {
      const style = getComputedStyle(element, "::after");
      const box = element.getBoundingClientRect();
      return {
        width: box.width - Number.parseFloat(style.left) - Number.parseFloat(style.right),
        height: box.height - Number.parseFloat(style.top) - Number.parseFloat(style.bottom),
      };
    });
    expect(touchTarget.width).toBeGreaterThanOrEqual(44);
    expect(touchTarget.height).toBeGreaterThanOrEqual(44);
    await assertNoDocumentHorizontalOverflow(testPage);
    await prCapture.screenshot("mobile-ci-bubble-before-tap", {
      caption: "Phone task row gives the corner to conflicts while retaining failed CI details.",
    });

    const rowURL = testPage.url();
    const box = await icon.boundingBox();
    expect(box).not.toBeNull();
    // The coarse-pointer hitbox extends 15px beyond the 14px glyph, so a tap
    // near its outer edge still opens the disclosure.
    await testPage.touchscreen.tap(box!.x + box!.width / 2 + 15, box!.y + box!.height / 2);

    const drawer = testPage.getByTestId(`pr-task-automation-drawer-${targetTaskId}`);
    await expect(drawer).toBeVisible({ timeout: 15_000 });
    await waitForFiniteAnimations(drawer);
    await expect(drawer.getByTestId("pr-task-status-ci")).toContainText("Failed");
    await expect(drawer.getByTestId("pr-task-status-merge")).toContainText("Conflicts");
    expect(testPage.url()).toBe(rowURL);
    await assertNoDocumentHorizontalOverflow(testPage);
    await prCapture.screenshot("mobile-ci-drawer", {
      caption: "Phone PR drawer keeps the CI and conflict explanations in one scrolling body.",
    });

    await testPage.keyboard.press("Escape");
    await expect(drawer).toBeHidden();
    await expect(icon).toBeFocused();
  });

  test("PR check indicator stays stable across same-head refreshes", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    test.setTimeout(120_000);
    await apiClient.mockGitHubReset();
    await apiClient.mockGitHubSetUser("test-user");
    const stepOptions = {
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
    };
    const navigationTask = await apiClient.seedTask(
      seedData.workspaceId,
      "Mobile CI stability navigation",
      stepOptions,
    );
    const targetTask = await apiClient.seedTask(
      seedData.workspaceId,
      "Mobile CI stability target",
      stepOptions,
    );
    await apiClient.mockGitHubAssociateTaskPR({
      task_id: targetTask.task_id,
      workspace_id: seedData.workspaceId,
      repository_id: seedData.repositoryId,
      owner: OWNER,
      repo: REPO,
      pr_number: 612,
      pr_url: `https://github.com/${OWNER}/${REPO}/pull/612`,
      pr_title: "Mobile running CI",
      head_branch: "feat/mobile-running-ci",
      base_branch: "main",
      author_login: "test-user",
      state: "open",
      head_sha: "mobile-running-head",
      checks_state: "failure",
      checks_total: 2,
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
    ];
    await apiClient.mockGitHubSeedPRFeedback({
      owner: OWNER,
      repo: REPO,
      pr_number: 612,
      checks: runningChecks,
    });
    const batchRefresh = () =>
      apiClient.mockGitHubRefreshTaskPRBatch({
        task_id: targetTask.task_id,
        owner: OWNER,
        repo: REPO,
        pr_number: 612,
        pr_url: `https://github.com/${OWNER}/${REPO}/pull/612`,
        pr_title: "Mobile running CI",
        head_branch: "feat/mobile-running-ci",
        base_branch: "main",
        head_sha: "mobile-running-head",
        rollup_state: "FAILURE",
        check_run_counts: [
          { state: "SUCCESS", count: 1 },
          { state: "IN_PROGRESS", count: 1 },
        ],
      });

    await batchRefresh();
    await expect
      .poll(async () => {
        const response = await apiClient.listTasks(seedData.workspaceId);
        return response.tasks.find((task) => task.id === targetTask.task_id)?.status_summary
          ?.pull_request?.ci_state;
      })
      .toBe("in_progress");

    await testPage.goto(`/t/${targetTask.task_id}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    await expect(session.prStatusChip()).toHaveAttribute("data-status", "in_progress", {
      timeout: 30_000,
    });
    await session.tapPRStatusChip();
    const drawer = session.prStatusChipDrawer();
    await waitForFiniteAnimations(drawer);
    await expect(
      drawer.locator("[data-testid='pr-check-group'][data-kind='in_progress']"),
    ).toContainText("integration", { timeout: 30_000 });
    await prCapture.screenshot("github-pr-ci-stable-mobile-drawer", {
      caption: "Phone PR drawer shows the running check for the same head.",
    });
    await session.prStatusChipDrawerClose().tap();
    await expect(drawer).toBeHidden();

    const before = await apiClient.listTaskPRs(targetTask.task_id);
    const beforeObservedAt = before[0]?.check_summary?.display?.observed_at;
    if (!beforeObservedAt) throw new Error("Expected an initial display observation");
    await batchRefresh();
    await expect
      .poll(
        async () => {
          const refreshed = (await apiClient.listTaskPRs(targetTask.task_id))[0];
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
    await expect(session.prStatusChip()).toHaveAttribute("data-status", "in_progress", {
      timeout: 15_000,
    });

    await testPage.goto(`/t/${navigationTask.task_id}`);
    await new SessionPage(testPage).waitForLoad();
    await testPage.getByTestId("mobile-task-picker-trigger").tap();
    const sheet = testPage.getByRole("dialog", { name: "Tasks" });
    await waitForFiniteAnimations(sheet);
    const row = sheet.locator(`[data-task-row-id="${targetTask.task_id}"]`);
    const icon = row.getByTestId(`pr-task-icon-${targetTask.task_id}`);
    await expectPRCornerGeometry(icon, "pr-ci-bubble-in-progress", 14);
    await expect(icon.getByTestId("pr-ci-bubble-failed")).toHaveCount(0);
    await prCapture.screenshot("github-pr-ci-stable-mobile", {
      caption: "Phone task row keeps the amber CI indicator before opening the PR drawer.",
    });
  });
});
