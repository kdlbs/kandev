import { test, expect } from "../../fixtures/test-base";
import {
  GITLAB_HOST,
  GITLAB_PROJECT,
  seedGitLabMRData,
  tagRepositoryAsGitLab,
} from "../../helpers/gitlab";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import { KanbanPage } from "../../pages/kanban-page";

test.describe("mobile GitLab review watch link", () => {
  // @covers AC-INTEGRATIONS-GITLAB-WATCH-LINK-001.1
  test("shows the triggering merge request on the created task", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    test.setTimeout(120_000);
    await apiClient.configureGitLab(seedData.workspaceId, GITLAB_HOST);
    await tagRepositoryAsGitLab(apiClient, seedData.repositoryId);
    await seedGitLabMRData(apiClient, seedData.workspaceId, 93, "Mobile watch link MR");
    await apiClient.createGitLabReviewWatch({
      workspace_id: seedData.workspaceId,
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      agent_profile_id: seedData.agentProfileId,
      executor_profile_id: seedData.worktreeExecutorProfileId,
      repository_id: seedData.repositoryId,
      projects: [{ path: GITLAB_PROJECT }],
    });

    const kanban = new KanbanPage(testPage);
    await kanban.goto();
    const card = kanban.taskCardByTitle(`[${GITLAB_PROJECT}!93] Mobile watch link MR`);
    await expect(card).toHaveCount(1, { timeout: 45_000 });
    const badge = card.getByTestId(/^mr-task-icon-/);
    await expect(badge).toBeVisible({ timeout: 15_000 });
    await expect(badge).toHaveAttribute("data-mr-count", "1");
    await prCapture.screenshot("watch-link-mobile", { caption: "Watch task with its MR badge" });
    await assertNoDocumentHorizontalOverflow(testPage, "mobile board with a watch-created task");
  });
});
