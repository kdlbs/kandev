import { test, expect } from "../../fixtures/test-base";
import { SessionPage } from "../../pages/session-page";
import type { ApiClient } from "../../helpers/api-client";
import { watchWs } from "../../helpers/causal-waits";
import { expectPRCornerGeometry } from "../../helpers/pr-badge-geometry";
import { publishSelectedPRChecks } from "../../helpers/pr-checks";

async function seedReviewEventTask(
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

test.describe("PR review-event approval", () => {
  test.afterEach(async ({ apiClient, seedData }) => {
    await apiClient.saveUserSettings({
      workspace_id: seedData.workspaceId,
      workflow_filter_id: seedData.workflowId,
      enable_preview_on_click: false,
    });
  });

  test("shows the maintainer approval reason for a held review-event run", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);
    const title = "Review event approval hold";
    const { task } = await seedReviewEventTask(
      apiClient,
      seedData.workspaceId,
      seedData.agentProfileId,
      seedData.repositoryId,
      title,
    );
    const headSHA = "review-event-head-1";
    const headBranch = "feat/review-event-approval";
    await apiClient.mockGitHubAssociateTaskPR({
      task_id: task.id,
      workspace_id: seedData.workspaceId,
      repository_id: seedData.repositoryId,
      owner: "testorg",
      repo: "testrepo",
      pr_number: 144,
      pr_url: "https://github.com/testorg/testrepo/pull/144",
      pr_title: title,
      head_branch: headBranch,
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
      owner: "testorg",
      repo: "testrepo",
      pr_number: 144,
      reviews: [
        {
          id: 1,
          author: "reviewer",
          state: "COMMENTED",
          body: "",
          created_at: "2026-12-04T12:00:00Z",
        },
      ],
      requested_reviewers: [{ login: "reviewer", type: "User" }],
      checks: [
        {
          name: "Review gate",
          source: "check_run",
          status: "completed",
          conclusion: "success",
          html_url: "",
          output: "",
        },
      ],
      workflow_runs: [
        {
          id: 48849048254,
          run_attempt: 1,
          workflow_id: 93444456632,
          name: "Claude Code",
          event: "pull_request_review_comment",
          status: "completed",
          conclusion: "action_required",
          head_sha: headSHA,
          head_branch: headBranch,
          head_repo_owner: "contributor",
          head_repo_name: "testrepo-fork",
          html_url: "https://github.com/testorg/testrepo/actions/runs/48849048254",
          pull_requests: [
            {
              number: 144,
              head_sha: headSHA,
              head_branch: headBranch,
              head_repo_owner: "contributor",
              head_repo_name: "testrepo-fork",
            },
          ],
        },
      ],
    });

    const gateway = watchWs(testPage);
    const synced = gateway.waitForResponse("github.task_pr.sync");
    await testPage.goto(`/t/${task.id}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    await synced;
    await expect
      .poll(async () => (await apiClient.listTaskPRs(task.id))[0]?.workflow_attention?.state, {
        timeout: 15_000,
      })
      .toBe("approval_required");
    const topbar = session.prTopbarButton();
    await expect(topbar.getByTestId("pr-ci-bubble-approval-required")).toBeVisible({
      timeout: 15_000,
    });
    await expectPRCornerGeometry(topbar, "pr-ci-bubble-approval-required", 16);
    await expect(topbar.locator("svg.tabler-icon-git-pull-request")).toHaveClass(/text-yellow-500/);
    await expect(topbar).toHaveAttribute("aria-label", /Awaiting maintainer approval/);
    await expect(topbar).toHaveAttribute("aria-label", /Checks passed/);
    await expect(topbar).toHaveAttribute("aria-label", /Pending review/);

    await session.hoverPRTopbar();
    const notice = session.prTopbarPopover().getByTestId("pr-workflow-attention");
    await expect(notice).toContainText("Awaiting maintainer approval");
    await expect(notice).toContainText("Approval lets this workflow run.");
    await expect(session.prCheckGroupCount("passed")).toHaveText("1");

    await testPage.reload();
    await new SessionPage(testPage).waitForLoad();
    const reloaded = new SessionPage(testPage);
    await expect(
      reloaded.prTopbarButton().getByTestId("pr-ci-bubble-approval-required"),
    ).toBeVisible({ timeout: 15_000 });
    await expect(reloaded.prTopbarButton()).toHaveAttribute(
      "aria-label",
      /Awaiting maintainer approval/,
    );
  });
});
