import { checkPreviewWidth } from "../../helpers/markdown-preview-width";
import { test, expect, resetSeedRepositoryCheckout } from "../../fixtures/test-base";
import { GitHelper, makeGitEnv } from "../../helpers/git-helper";
import { SessionPage } from "../../pages/session-page";

const MARKDOWN_FILE = "review-preview.md";

test.describe("Review Markdown preview", () => {
  test.describe.configure({ timeout: 120_000 });

  test("renders changed Markdown in the desktop Review dialog", async ({
    testPage,
    apiClient,
    seedData,
    backend,
    prCapture,
  }) => {
    resetSeedRepositoryCheckout(seedData, backend.tmpDir);
    try {
      const repoDir = seedData.repositoryPath;
      const git = new GitHelper(repoDir, makeGitEnv(backend.tmpDir));
      const middle = "Unchanged paragraph.\n\n".repeat(30);
      git.createFile(MARKDOWN_FILE, "# Original\n\n" + middle + "## End\n");
      git.stageFile(MARKDOWN_FILE);
      git.exec(`git commit --only -m "Seed preview sections" -- "${MARKDOWN_FILE}"`);
      git.modifyFile(MARKDOWN_FILE, "# Review preview\n\n" + middle + "## Updated ending\n");

      const task = await apiClient.createTaskWithAgent(
        seedData.workspaceId,
        "Review Markdown Preview E2E",
        seedData.agentProfileId,
        {
          description: "/e2e:simple-message",
          workflow_id: seedData.workflowId,
          workflow_step_id: seedData.startStepId,
          repository_ids: [seedData.repositoryId],
        },
      );
      await testPage.goto(`/t/${task.id}`);
      const session = new SessionPage(testPage);
      await session.waitForLoad();
      await session.waitForChatIdle();

      git.stageFile(MARKDOWN_FILE);

      const dialog = testPage.getByRole("dialog", { name: "Review Changes" });
      const header = dialog.locator(
        `[data-testid="review-file-header"][data-file-path="${MARKDOWN_FILE}"]`,
      );
      const reopen = async () => {
        await session.clickTab("Changes");
        await expect(session.changes.getByTestId(`file-row-${MARKDOWN_FILE}`)).toBeVisible({
          timeout: 20_000,
        });
        await session.openChangesDiff();
        await testPage.getByRole("button", { name: "Expand review" }).click();

        await expect(header.getByRole("button", { name: "Preview markdown" })).toBeVisible();
        await header.getByRole("button", { name: "Preview markdown" }).click();

        await expect(dialog).toBeVisible();
        await expect(dialog.getByTestId("review-markdown-diff-preview").locator("h2")).toHaveText(
          "Updated ending",
        );
      };
      await reopen();
      const preview = dialog.getByTestId("review-markdown-diff-preview");
      await expect(preview).toBeVisible({ timeout: 15_000 });
      await expect(preview.locator("h1")).toHaveText("Review preview");
      await checkPreviewWidth(preview, apiClient, "review", false, reopen);
      await expect(header.getByRole("button", { name: "Show diff" })).toBeVisible();
      await prCapture.screenshot("rendered-markdown-preview", {
        caption: "Desktop rendered Markdown preview from a review diff",
      });
    } finally {
      resetSeedRepositoryCheckout(seedData, backend.tmpDir);
    }
  });
});
