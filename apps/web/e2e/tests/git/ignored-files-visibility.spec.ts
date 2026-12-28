import { expect, test } from "../../fixtures/test-base";
import { changesFileRowTestId } from "./changes-file-filter-helpers";
import {
  CHANGED_FILE,
  IGNORED_IMAGE,
  seedIgnoredFilesTask,
  stagedPaths,
  writeIgnoredImageDuringTurn,
} from "./ignored-files-visibility-helpers";

const SHOW_IGNORED = "Show ignored files";

test.describe("Ignored files visibility", () => {
  test.afterEach(async ({ apiClient }) => {
    await apiClient.saveUserSettings({
      changes_panel_show_ignored: false,
      files_panel_show_ignored: true,
    });
  });

  // @covers AC-UI-IGNORED-FILES-VISIBILITY-001.1, 001.3, 002.1, 002.2, 002.5, 003.3, 004.1
  test("shows an image written to an ignored folder during a turn", async ({
    testPage,
    apiClient,
    seedData,
    backend,
    prCapture,
  }) => {
    test.setTimeout(150_000);
    const { session, git } = await seedIgnoredFilesTask(
      testPage,
      { apiClient, seedData, backend },
      "Ignored files desktop",
    );
    await session.clickTab("Changes");
    await session.expandChangesSection("unstaged-files-section");
    await expect(session.changes.getByTestId(changesFileRowTestId(CHANGED_FILE))).toBeVisible({
      timeout: 20_000,
    });

    await session.changes.getByTestId("changes-view-settings").click();
    const changesChoice = testPage.getByRole("menuitemcheckbox", { name: SHOW_IGNORED });
    await expect(changesChoice).toHaveAttribute("aria-checked", "false");
    await prCapture.screenshot("ignored-files-changes-menu", { caption: "Changes view settings" });
    await changesChoice.click();
    await expect(changesChoice).toHaveAttribute("aria-checked", "true");
    await testPage.keyboard.press("Escape");

    await writeIgnoredImageDuringTurn(session, git, backend.tmpDir, (script) =>
      session.sendMessage(script),
    );

    const folder = session.changes.getByTestId("ignored-dir-.e2e-shots");
    await expect(folder).toBeVisible({ timeout: 20_000 });
    await folder.click();
    const image = session.changes.getByTestId("ignored-file-.e2e-shots-mockup.png");
    await expect(image).toBeVisible();
    await expect(
      session.changes.getByTestId("unstaged-files-section-collapse-toggle"),
    ).toContainText("(1)");
    await prCapture.screenshot("ignored-files-changes", { caption: "Ignored files in Changes" });
    await image.click();
    await expect(testPage.locator(".dv-default-tab", { hasText: "mockup.png" })).toBeVisible();

    await session.clickTab("Changes");
    await session.changes.getByTestId("repo-group-action").first().click();
    await expect.poll(() => stagedPaths(git)).toEqual([CHANGED_FILE]);

    // The restored layout can keep the image tab in front of the chat.
    await testPage.reload();
    await session.clickTab("Changes");
    await expect(folder).toBeVisible({ timeout: 20_000 });

    await session.clickTab("Files");
    const imageResult = session.files.locator(
      `[data-testid="file-search-result"][data-path="${IGNORED_IMAGE}"]`,
    );
    const ignoredNode = session.fileTreeNode(".e2e-shots");
    const search = async () => {
      await session.files.getByRole("button", { name: "Search files", exact: true }).click();
      await session.files.getByPlaceholder("Search files...").fill("mockup");
    };
    const closeSearch = () => session.files.getByRole("button", { name: "Close search" }).click();
    const toggleFilesChoice = async (capture = false) => {
      await session.files.getByTestId("files-workspace-actions").click();
      const choice = testPage.getByRole("menuitemcheckbox", { name: SHOW_IGNORED });
      await expect(choice).toBeVisible();
      if (capture)
        await prCapture.screenshot("ignored-files-files-menu", { caption: "Files view settings" });
      await choice.click();
      await testPage.keyboard.press("Escape");
    };

    await expect(ignoredNode).toBeVisible({ timeout: 20_000 });
    await search();
    await expect(imageResult).toBeVisible({ timeout: 20_000 });
    await closeSearch();

    await toggleFilesChoice(true);
    await expect(ignoredNode).toHaveCount(0);
    await prCapture.screenshot("ignored-files-files-off", {
      caption: "Files with ignored files hidden",
    });
    await search();
    await expect(session.files.getByText("No files found")).toBeVisible({ timeout: 20_000 });
    await expect(imageResult).toHaveCount(0);
    await closeSearch();

    await toggleFilesChoice();
    await expect(ignoredNode).toBeVisible();
  });
});
