import { expect, test } from "../../fixtures/test-base";
import { analyzeArchivedRetention, retentionSettings } from "../../helpers/archived-data-retention";

test.describe("Archived data retention", () => {
  test("analyzes each target from the settings card", async ({ testPage: page }) => {
    await page.goto(retentionSettings);
    const card = page.getByTestId("archived-data-retention-card");
    await expect(card.getByRole("heading", { name: "History retention" })).toBeVisible();
    await analyzeArchivedRetention(page);
  });
});
