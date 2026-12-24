import { expect, test } from "../../fixtures/test-base";
import { waitForFiniteAnimations } from "../../helpers/pr-capture";
import { paletteThemeJourney, importAndSelectTheme } from "./theme-flow";

test("phone imports and saves a theme without horizontal overflow", async ({
  testPage,
  apiClient,
}, testInfo) => {
  test.setTimeout(120_000);
  const reference = await importAndSelectTheme(testPage);
  try {
    await expect
      .poll(() => testPage.evaluate(() => document.documentElement.scrollWidth <= innerWidth))
      .toBe(true);
    const picker = testPage.locator("#theme");
    const row = testPage.getByTestId("theme-settings-card");
    const bounds = (await picker.boundingBox())!;
    const container = (await row.boundingBox())!;
    expect(bounds.x + bounds.width).toBeLessThanOrEqual(container.x + container.width);
    await picker.tap();
    const selected = testPage.getByRole("option", { name: /Monokai study/ });
    await expect(selected).toBeInViewport();
    await waitForFiniteAnimations(testPage.getByRole("listbox"));
    await expect(selected).toContainText(reference.slice(6).split("/")[0]);
    expect((await selected.boundingBox())!.height).toBeGreaterThanOrEqual(44);
    await selected.tap();
    await expect(testPage.getByRole("listbox")).toBeHidden();
    await testPage.screenshot({ path: testInfo.outputPath("theme-phone.png"), fullPage: true });
  } finally {
    await apiClient
      .rawRequest("DELETE", `/api/plugins/${reference.slice(6).split("/")[0]}`)
      .catch(() => undefined);
  }
});

test("changes a theme by touch", async ({ testPage }) => {
  test.setTimeout(120_000);
  await paletteThemeJourney(testPage, true);
});
