import { expect, test, resetSeedRepositoryCheckout } from "../../fixtures/test-base";
import {
  expectBoundedTimeline,
  LARGE_CHANGES_FILE_COUNT,
  largeChangesFileTestId,
  scrollChangesToEnd,
  seedLargeWorkingTree,
} from "./large-changes-helpers";
import { expectContiguousTimeline } from "./changes-commit-spacing-helpers";
import {
  BASE_FILE,
  BUTTON_COMMIT_MESSAGE,
  changesFileRowTestId,
  COMMIT_FILE,
  createFixtureTask,
  NON_MATCHING_FILE,
  openDesktopChangesPanel,
  OTHER_COMMIT_MESSAGE,
  seedChangesFileFilterFixture,
  STAGED_FILE,
  UNTRACKED_BUTTON_FILE,
} from "./changes-file-filter-helpers";

const SEARCH_FILES = "Search files";
const SEARCH_PLACEHOLDER = "Search files...";
const CLOSE_SEARCH = "Close search";
const NO_MATCH_TEXT = "No files match the search";

async function openChangesSearch(session: Parameters<typeof openDesktopChangesPanel>[0]) {
  const searchButton = session.changes.getByRole("button", { name: SEARCH_FILES, exact: true });
  await expect(searchButton).toBeVisible();
  await searchButton.click();
  const input = session.changes.getByPlaceholder(SEARCH_PLACEHOLDER);
  await expect(input).toBeVisible();
  await expect(input).toBeFocused();
  return { searchButton, input };
}

test.describe("Changes file filter", () => {
  let initialLayout: string | undefined;

  test.beforeEach(async ({ backend, seedData, apiClient }) => {
    initialLayout = (await apiClient.getUserSettings()).settings.changes_panel_layout as
      | string
      | undefined;
    resetSeedRepositoryCheckout(seedData, backend.tmpDir);
  });

  test.afterEach(async ({ apiClient }) => {
    if (initialLayout) await apiClient.saveUserSettings({ changes_panel_layout: initialLayout });
  });

  test("filters working tree, staged, and commit files and restores the header", async ({
    testPage,
    apiClient,
    seedData,
    backend,
    prCapture,
  }) => {
    await apiClient.saveUserSettings({ changes_panel_layout: "tree" });
    const fixture = await seedChangesFileFilterFixture(
      testPage,
      { apiClient, seedData, backend },
      "Changes file filter",
    );
    const { session } = fixture;
    await openDesktopChangesPanel(session);
    await session.expandChangesSection("staged-files-section");

    const searchButton = session.changes.getByRole("button", {
      name: SEARCH_FILES,
      exact: true,
    });
    await expect(searchButton).toBeVisible();
    await searchButton.hover();
    await expect(testPage.getByRole("tooltip")).toContainText(SEARCH_FILES);

    await searchButton.click();
    const input = session.changes.getByPlaceholder(SEARCH_PLACEHOLDER);
    await expect(input).toBeVisible();
    await expect(input).toBeFocused();
    await expect(session.changes.getByRole("button", { name: "Review", exact: true })).toHaveCount(
      0,
    );

    await input.fill("WEB/BUTTON");

    await expect(session.changes.getByTestId(changesFileRowTestId(BASE_FILE))).toBeVisible();
    await expect(
      session.changes.getByTestId(changesFileRowTestId(UNTRACKED_BUTTON_FILE)),
    ).toBeVisible();
    await expect(session.changes.getByTestId(changesFileRowTestId(STAGED_FILE))).toBeVisible();
    await expect(session.changes.getByTestId(changesFileRowTestId(NON_MATCHING_FILE))).toHaveCount(
      0,
    );
    await expect(
      session.changes
        .getByTestId("unstaged-files-section")
        .locator('[data-changes-tree-directory="apps/web"]'),
    ).toBeVisible();

    await session.expandCommitsSection();
    const buttonCommit = session.changes.getByTestId(
      `commit-row-${fixture.buttonCommitSha.slice(0, 7)}`,
    );
    const otherCommit = session.changes.getByTestId(
      `commit-row-${fixture.otherCommitSha.slice(0, 7)}`,
    );
    await expect(buttonCommit).toContainText(BUTTON_COMMIT_MESSAGE);
    await expect(otherCommit).toContainText(OTHER_COMMIT_MESSAGE);
    await prCapture.screenshot("changes-file-filter-desktop", {
      caption: "Desktop Changes filters unstaged, staged, and commit files by a partial path.",
    });

    await buttonCommit.getByTestId("commit-toggle").click();
    await expect(
      session.changes.getByTestId(`commit-file-${COMMIT_FILE.replace(/\//g, "-")}`),
    ).toBeVisible();
    await otherCommit.getByTestId("commit-toggle").click();
    await expect(session.changes.getByText(NO_MATCH_TEXT)).toBeVisible();

    await session.changes.getByRole("button", { name: CLOSE_SEARCH }).click();
    await expect(input).toHaveCount(0);
    await expect(searchButton).toBeVisible();
    await expect(searchButton).toBeFocused();
    await expect(
      session.changes.getByTestId(changesFileRowTestId(NON_MATCHING_FILE)),
    ).toBeVisible();

    const reopened = await openChangesSearch(session);
    await expect(reopened.input).toHaveValue("");
    await reopened.input.fill("card");
    await reopened.input.press("Escape");
    await expect(reopened.input).toHaveCount(0);
    await expect(searchButton).toBeFocused();
  });

  test("shows the no-match empty state when no commit exists", async ({
    testPage,
    apiClient,
    seedData,
    backend,
  }) => {
    const { session } = await seedChangesFileFilterFixture(
      testPage,
      { apiClient, seedData, backend },
      "Changes filter empty state",
      { commits: false },
    );
    await openDesktopChangesPanel(session);

    const { input } = await openChangesSearch(session);
    await input.fill("zzz");

    await expect(session.changes.getByText('No files match "zzz"')).toBeVisible();
    await expect(input).toBeVisible();
  });

  test("keeps typing responsive and filtered rows contiguous with 50,000 files", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(180_000);
    await apiClient.saveUserSettings({ changes_panel_layout: "flat" });
    const session = await createFixtureTask(
      testPage,
      apiClient,
      seedData,
      "Changes filter large collection",
      "Changes Filter Large Profile",
    );
    await session.clickTab("Changes");
    await expect(session.changes).toBeVisible({ timeout: 15_000 });
    await expect(testPage.getByTestId("changes-panel-scroll-owner")).toBeVisible();
    await seedLargeWorkingTree(testPage, "flat");
    await expect(testPage.getByTestId(largeChangesFileTestId(0))).toBeVisible({
      timeout: 30_000,
    });

    const { input } = await openChangesSearch(session);
    await input.pressSequentially("LARGE-CHANGE-499", { delay: 5 });
    await expect(input).toHaveValue("LARGE-CHANGE-499");
    await scrollChangesToEnd(testPage, largeChangesFileTestId(LARGE_CHANGES_FILE_COUNT - 1));
    await expect(testPage.getByTestId(largeChangesFileTestId(0))).toHaveCount(0);
    await expectBoundedTimeline(testPage);
    await expectContiguousTimeline(testPage);
  });
});
