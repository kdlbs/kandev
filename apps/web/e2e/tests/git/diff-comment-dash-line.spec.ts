import { test, expect } from "../../fixtures/test-base";
import { watchWs } from "../../helpers/causal-waits";
import { GitHelper, makeGitEnv } from "../../helpers/git-helper";
import { waitForWorkspacePath } from "../../helpers/session";
import { SessionPage } from "../../pages/session-page";

const COMMENT = "Keep this note, the importer looks for it.";

test.describe("Diff comment on a line that starts with dashes", () => {
  test("quotes the removed SQL comment in the message to the agent", async ({
    testPage,
    apiClient,
    seedData,
    backend,
    prCapture,
  }) => {
    test.setTimeout(120_000);
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Comment on a removed SQL comment",
      seedData.agentProfileId,
      {
        description: "/e2e:simple-message",
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
        executor_profile_id: seedData.worktreeExecutorProfileId,
      },
    );
    if (!task.session_id) throw new Error("SQL diff task has no session");
    const ws = watchWs(testPage);
    await testPage.goto(`/t/${task.id}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    await session.waitForChatIdle({ timeout: 45_000 });

    const workspacePath = await waitForWorkspacePath(apiClient, task.id, task.session_id);
    const git = new GitHelper(workspacePath, makeGitEnv(backend.tmpDir));
    git.createFile("seed.sql", "SELECT 1;\n-- seed data\nSELECT 2;\n");
    git.stageFile("seed.sql");
    git.commit("add seed.sql");
    git.modifyFile("seed.sql", "SELECT 1;\nSELECT 2;\n");

    await session.clickTab("Changes");
    await testPage.getByTestId("file-row-seed.sql").click();

    const removedLine = testPage
      .locator('diffs-container [data-line-type="change-deletion"][data-column-number]')
      .first();
    await expect(removedLine).toBeVisible({ timeout: 30_000 });
    await removedLine.click();
    const commentBox = testPage.getByPlaceholder("Add a comment...");
    await commentBox.fill(COMMENT);
    await commentBox.press("ControlOrMeta+Enter");
    await expect(commentBox).toBeHidden();

    await session.sessionTabBySessionId(task.session_id).click();
    const turnCompleted = ws.waitForEvent("session.turn.completed", {
      timeout: 30_000,
      where: (payload) => payload.session_id === task.session_id,
    });
    await session.sendMessage("Please look at my comment.");
    await turnCompleted;
    // Once in the sent message and once in the reply, where the mock agent
    // repeats the prompt that it received.
    await expect(session.chat.getByText("-- seed data", { exact: true })).toHaveCount(2);
    await prCapture.screenshot("diff-comment-dash-line", {
      caption: "A review comment on a removed SQL comment quotes that line",
      locator: session.chat,
    });
  });
});
