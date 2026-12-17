import { expect, test } from "../../fixtures/test-base";
import { analyzeArchivedRetention, retentionSettings } from "../../helpers/archived-data-retention";

test("keeps archived retention analysis usable on a phone", async ({ testPage: page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto(retentionSettings);
  const card = page.getByTestId("archived-data-retention-card");
  await expect(card).toBeVisible();
  const analyze = card.getByTestId("archived-data-analyze");
  const box = await analyze.boundingBox();
  expect(box).not.toBeNull();
  expect(box!.height).toBeGreaterThanOrEqual(44);
  await analyzeArchivedRetention(page);
  await expect
    .poll(() => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth))
    .toBe(true);
});
