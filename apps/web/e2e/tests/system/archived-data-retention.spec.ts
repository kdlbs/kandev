import { test, expect } from "../../fixtures/test-base";
import {
  expectCleanupAdopted,
  expectLegacyCleanupConflict,
  retentionSettings,
} from "../../helpers/archived-data-retention";

test.describe("Archived data retention compatibility", () => {
  test("retires the legacy history retention card and links old targets to cleanup", async ({
    testPage: page,
  }) => {
    await page.goto(`${retentionSettings}#setting-system-archived-data-retention`);
    await expect(page.getByTestId("database-cleanup-card")).toBeVisible();
    await expect(page.getByTestId("database-cleanup-card")).toHaveAttribute(
      "data-settings-target-highlight",
      "true",
      { timeout: 5_000 },
    );
    await expect(page.getByTestId("archived-data-retention-card")).toHaveCount(0);
    await expectCleanupAdopted(page);
    await expectLegacyCleanupConflict(page, "archived-data-retention", {
      cleanup_snapshots: { enabled: true, age: { days: 7 } },
      message_metadata: { enabled: true, age: { days: 14 } },
      revision: 0,
    });
    await expectLegacyCleanupConflict(page, "tool-payload-retention", {
      enabled: true,
      age: { value: 3, unit: "months" },
      revision: 0,
      backup_choice: "skip",
    });
  });
});
