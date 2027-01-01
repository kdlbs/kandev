import { expect, test } from "../../fixtures/test-base";
import { expectCleanupAdopted, retentionSettings } from "../../helpers/archived-data-retention";

test("old history retention target reaches the cleanup workspace on a phone", async ({
  testPage: page,
}) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto(`${retentionSettings}#setting-system-archived-data-retention`);
  await expect(page.getByTestId("database-cleanup-card")).toBeVisible();
  await expect(page.getByTestId("database-cleanup-card")).toHaveAttribute(
    "data-settings-target-highlight",
    "true",
    { timeout: 5_000 },
  );
  await expect(page.getByTestId("archived-data-retention-card")).toHaveCount(0);
  await expect(page.getByTestId("database-cleanup-details-button")).toBeVisible();
  await expectCleanupAdopted(page);
  await expect
    .poll(() => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth))
    .toBe(true);
});
