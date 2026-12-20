import { watchWs } from "../../helpers/causal-waits";
import { expect, test } from "../../fixtures/test-base";
import {
  captureTheme,
  openThemeList,
  paletteThemeJourney,
  importAndSelectTheme,
} from "./theme-flow";

test("imports, previews, saves and recovers an unavailable theme", async ({
  testPage,
  apiClient,
}, testInfo) => {
  test.setTimeout(120_000);
  const reference = await importAndSelectTheme(testPage);
  const id = reference.slice(6).split("/")[0];
  try {
    await testPage.screenshot({
      path: testInfo.outputPath("theme-appearance.png"),
      fullPage: true,
    });
    await apiClient.rawRequest("POST", `/api/plugins/${id}/disable`, {});
    await expect(
      testPage.getByRole("status").filter({ hasText: "Saved theme unavailable" }),
    ).toBeVisible();
    await expect
      .poll(() =>
        testPage.evaluate(() => document.documentElement.style.getPropertyValue("--background")),
      )
      .toBe("");
    const animations = testPage.getByRole("switch", { name: "Chat animations" });
    const wasChecked = await animations.isChecked();
    await animations.click();
    const save = testPage.getByRole("button", { name: "Save changes", exact: true });
    await save.click();
    await expect(animations).toHaveAttribute("data-settings-dirty", "false");
    await testPage.reload();
    await expect(animations).toBeChecked({ checked: !wasChecked });
    expect(await testPage.evaluate(() => localStorage.getItem("theme"))).toBe(reference);
    await apiClient.rawRequest("POST", `/api/plugins/${id}/enable`, {});
    await expect
      .poll(() =>
        testPage.evaluate(() => document.documentElement.style.getPropertyValue("--background")),
      )
      .toBe("#272822");
  } finally {
    await apiClient.rawRequest("DELETE", `/api/plugins/${id}`).catch(() => undefined);
  }
});

test("changes a theme by keyboard and returns to System", async ({ testPage: page }) => {
  test.setTimeout(120_000);
  await paletteThemeJourney(page, false);
  await page.emulateMedia({ colorScheme: "dark" });
  await expect(page.locator("html")).toHaveClass(/dark/);
  await page.emulateMedia({ colorScheme: "light" });
  await expect(page.locator("html")).toHaveClass(/light/);
  await captureTheme(page, "desktop-system");
  await page.keyboard.press("ControlOrMeta+k");
  await page.getByRole("dialog").getByRole("combobox").fill("Switch to Dark Mode");
  await page.getByRole("option", { name: "Switch to Dark Mode" }).click();
  await expect.poll(() => page.evaluate(() => localStorage.getItem("theme"))).toBe("dark");
});

// @covers AC-UI-APP-THEMES-003.5
test("keeps an Appearance preview and unrelated edits safe", async ({ testPage: page }) => {
  watchWs(page);
  await page.goto("/settings/preferences/appearance");
  const picker = page.locator("#theme");
  await expect(picker).toBeVisible();
  const saved = await picker.innerText();
  const choice = saved === "Light" ? "Dark" : "Light";
  const animations = page.getByRole("switch", { name: "Chat animations" });
  const reset = page.getByRole("button", { name: "Reset", exact: true });
  await animations.click();
  await picker.click();
  await page.getByRole("option", { name: choice, exact: true }).click();
  const panel = await openThemeList(page);
  await panel.getByRole("option", { name: /System/ }).click();
  await expect(page.getByText("Save or discard your theme preview in Appearance.")).toBeVisible();
  await expect(picker).toContainText(choice);
  await expect(animations).toHaveAttribute("data-settings-dirty", "true");
  await captureTheme(page, "desktop-preview-conflict");
  await reset.click();
  await expect(picker).toContainText(saved);
  await animations.click();
  await openThemeList(page);
  await panel.getByRole("option", { name: choice, exact: true }).click();
  await expect(picker).toContainText(choice);
  await expect(picker).toHaveAttribute("data-settings-dirty", "false");
  await expect(animations).toHaveAttribute("data-settings-dirty", "true");
  await captureTheme(page, "desktop-dirty-setting");
  await reset.click();
  await expect(picker).toContainText(choice);
});

test("fits theme commands on either side of the phone breakpoint", async ({ testPage: page }) => {
  watchWs(page);
  await page.goto("/settings/preferences/appearance");
  await expect(page.locator("#theme")).toBeVisible();
  for (const width of [767, 768]) {
    await page.setViewportSize({ width, height: 800 });
    const panel = await openThemeList(page);
    const option = panel.getByRole("option", { name: /^Light/ });
    const height = (await option.boundingBox())!.height;
    if (width === 767) expect(height).toBeGreaterThanOrEqual(44);
    else expect(height).toBeLessThan(44);
    await captureTheme(page, width === 767 ? "narrow-767-choices" : "desktop-768-choices");
    await page.keyboard.press("Escape");
    await page.keyboard.press("Escape");
    await expect(panel).toBeHidden();
  }
});
