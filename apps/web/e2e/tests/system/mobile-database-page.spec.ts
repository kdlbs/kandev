import { test, expect } from "../../fixtures/test-base";
import {
  DATABASE_SETTINGS_ROUTE,
  expectDatabaseControls,
  openDatabaseDetails,
  routeDatabaseStatsSequence,
} from "../../helpers/database-stats";

test.describe("Mobile System Database page", () => {
  // @covers AC-SYSTEM-PAGE-DATABASE-STATS-SNAPSHOT-001.5 AC-SYSTEM-PAGE-DATABASE-STATS-SNAPSHOT-002.4
  test("renders database stats and maintenance controls", async ({ testPage }) => {
    await testPage.goto("/settings/system/data-storage?tab=database");

    await expect(testPage.getByTestId("system-page-title")).toHaveText("Data & Logs");
    await expect(testPage.getByTestId("system-database-card")).toBeVisible();

    // Maintenance buttons are only rendered for SQLite; this spec assumes a SQLite backend.
    for (const id of [
      "system-vacuum-button",
      "system-optimize-button",
      "system-factory-reset-button",
    ]) {
      await expect(testPage.getByTestId(id)).toBeVisible();
    }
    const details = await openDatabaseDetails(testPage);
    for (const id of ["system-db-driver", "system-db-size", "system-db-schema-version"]) {
      await expect(details.getByTestId(id)).toBeVisible();
    }
    const drawer = testPage.getByTestId("database-cleanup-details-drawer");
    await expect(drawer).toBeVisible();
    await testPage.keyboard.press("Escape");
  });

  // @covers AC-SYSTEM-PAGE-DATABASE-STATS-SNAPSHOT-002.3 AC-SYSTEM-PAGE-DATABASE-STATS-SNAPSHOT-002.4
  test("shows stale measurements, keeps maintenance reachable, and retries after reload on a phone", async ({
    testPage: page,
  }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    const scenario = await routeDatabaseStatsSequence(page);
    try {
      await page.goto(DATABASE_SETTINGS_ROUTE);
      let details = await openDatabaseDetails(page);
      await expect(details.getByTestId("system-db-logical-stats-status")).toContainText(
        "Measuring logical totals",
      );
      await expectDatabaseControls(page);
      await page.keyboard.press("Escape");

      scenario.showRefreshing();
      await page.reload();
      details = await openDatabaseDetails(page);
      await expect(details.getByTestId("system-db-logical-stats-status")).toContainText("Updating");

      scenario.showStale();
      await page.reload();
      details = await openDatabaseDetails(page);
      await expect(details.getByTestId("system-db-logical-stats-status")).toContainText(
        "These values may be stale",
      );
      await expect(details.getByTestId("system-db-metadata-stale")).toBeVisible();

      scenario.recover();
      const retry = details.getByTestId("system-db-logical-stats-retry");
      const box = await retry.boundingBox();
      expect(box?.height ?? 0).toBeGreaterThanOrEqual(44);
      const retryRequest = page.waitForRequest(
        (request) =>
          request.url().includes("/api/v1/system/database/refresh") && request.method() === "POST",
      );
      await retry.tap();
      await retryRequest;
      await expect(details.getByTestId("system-db-logical-stats-status")).toContainText(
        "Logical totals measured at",
      );
      await expect(page.getByTestId("system-database-card")).toBeVisible();
      expect(
        await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth),
      ).toBe(true);
    } finally {
      await scenario.remove();
    }
  });
});
