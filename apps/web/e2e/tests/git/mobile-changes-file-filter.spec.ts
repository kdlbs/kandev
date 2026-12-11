import { expect, test, resetSeedRepositoryCheckout } from "../../fixtures/test-base";
import { largeChangesFileTestId, seedLargeWorkingTree } from "./large-changes-helpers";
import {
  openMobileChangesPanel,
  seedChangesFileFilterFixture,
} from "./changes-file-filter-helpers";

const SEARCH_FILES = "Search files";
const SEARCH_PLACEHOLDER = "Search files...";
const CLOSE_SEARCH = "Close search";
const MIN_TOUCH_TARGET = 44;

async function expectTouchTarget(locator: import("@playwright/test").Locator, label: string) {
  const box = await locator.boundingBox();
  expect(box, `${label} must be rendered`).not.toBeNull();
  expect(box!.width, `${label} width`).toBeGreaterThanOrEqual(MIN_TOUCH_TARGET);
  expect(box!.height, `${label} height`).toBeGreaterThanOrEqual(MIN_TOUCH_TARGET);
}

test.describe("Mobile Changes file filter", () => {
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

  test("filters with touch targets and a fixed bar over one content scroller", async ({
    testPage,
    apiClient,
    seedData,
    backend,
    prCapture,
  }) => {
    test.setTimeout(180_000);
    await apiClient.saveUserSettings({ changes_panel_layout: "tree" });
    await seedChangesFileFilterFixture(
      testPage,
      { apiClient, seedData, backend },
      "Mobile Changes file filter",
      { commits: false },
    );
    await openMobileChangesPanel(testPage);
    const mobileChanges = testPage.getByTestId("mobile-changes-panel");
    await seedLargeWorkingTree(testPage, "flat", 200);
    const firstFile = testPage.getByTestId(largeChangesFileTestId(0));
    await expect(firstFile).toBeVisible({ timeout: 30_000 });
    const nonMatchingFile = testPage.getByTestId(
      "file-row-generated-bucket-0199-large-change-49999-with-a-long-mobile-friendly-filename.ts",
    );
    const scrollOwner = mobileChanges.getByTestId("changes-panel-scroll-owner");
    await scrollOwner.evaluate((element) => {
      element.scrollTop = element.scrollHeight;
      element.dispatchEvent(new Event("scroll"));
    });
    await expect(nonMatchingFile).toBeVisible();
    await scrollOwner.evaluate((element) => {
      element.scrollTop = 0;
      element.dispatchEvent(new Event("scroll"));
    });
    await expect(firstFile).toBeVisible();

    const searchButton = mobileChanges.getByRole("button", {
      name: SEARCH_FILES,
      exact: true,
    });
    await expect(searchButton).toBeVisible();
    await expect(mobileChanges.getByTestId("panel-header-overflow")).toHaveCount(0);
    await expectTouchTarget(searchButton, SEARCH_FILES);

    await searchButton.tap();
    const input = mobileChanges.getByPlaceholder(SEARCH_PLACEHOLDER);
    await expect(input).toBeVisible();
    await expect(input).toBeFocused();
    await expectTouchTarget(
      mobileChanges.getByRole("button", { name: CLOSE_SEARCH }),
      CLOSE_SEARCH,
    );
    await expect(mobileChanges.getByTestId("changes-panel-scroll-owner")).toHaveCount(1);

    const header = mobileChanges.locator("[data-panel-header]:visible").first();
    const headerBefore = await header.boundingBox();
    await input.fill("LARGE-CHANGE-000");
    await expect(firstFile).toBeVisible({ timeout: 30_000 });
    await expect(nonMatchingFile).toHaveCount(0);
    await prCapture.screenshot("changes-file-filter-mobile", {
      caption: "Phone Changes keeps the search bar fixed while filtering a large change set.",
    });
    await mobileChanges.getByTestId("changes-panel-scroll-owner").evaluate((element) => {
      element.scrollTop = element.scrollHeight;
      element.dispatchEvent(new Event("scroll"));
    });
    await expect(input).toBeVisible();
    const headerAfter = await header.boundingBox();
    expect(Math.abs(headerAfter!.y - headerBefore!.y)).toBeLessThanOrEqual(1);

    await input.press("Escape");
    await expect(input).toHaveCount(0);
    await expect(searchButton).toBeVisible();
    await expect(searchButton).toBeFocused();

    await searchButton.tap();
    const reopened = mobileChanges.getByPlaceholder(SEARCH_PLACEHOLDER);
    await expect(reopened).toHaveValue("");
    await reopened.fill("zzz");
    await expect(mobileChanges.getByText('No files match "zzz"')).toBeVisible();
  });
});
