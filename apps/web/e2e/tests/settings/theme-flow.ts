import { expect, test, type Page } from "@playwright/test";
import { watchWs } from "../../helpers/causal-waits";
import { waitForFiniteAnimations } from "../../helpers/pr-capture";

export const monokaiFixture = {
  name: "Monokai study",
  type: "dark",
  colors: {
    "editor.background": "#272822",
    "editor.foreground": "#f8f8f2",
    "sideBar.background": "#272822",
    "terminal.background": "#272822",
    "terminal.ansiGreen": "#a6e22e",
  },
  tokenColors: [
    { settings: { foreground: "#eeeeee", background: "#222222", fontStyle: "italic" } },
    { scope: ["keyword", "storage.type"], settings: { foreground: "#f92672" } },
    { scope: "string", settings: { foreground: "#e6db74" } },
  ],
};
async function openFileReview(page: Page) {
  await page.getByTestId("theme-import-trigger").click();
  await page.getByTestId("theme-import-file").setInputFiles({
    name: "monokai-study.json",
    mimeType: "application/json",
    buffer: Buffer.from(JSON.stringify(monokaiFixture)),
  });
  await page.getByTestId("theme-review").click();
  await expect(page.getByTestId("theme-review-content")).toContainText("Monokai study");
}

async function installTheme(page: Page, phone = page.viewportSize()!.width < 768) {
  watchWs(page);
  await page.goto("/settings/plugins?tab=themes");
  const inventory = async () => (await page.request.get("/api/plugins/themes")).json();
  const before = await inventory();
  await openFileReview(page);
  if (process.env.CAPTURE_PR_ASSETS)
    await page.screenshot({
      path: test.info().outputPath("file-review.png"),
      animations: "disabled",
    });
  await page
    .getByRole("dialog")
    .getByRole("button", { name: "Close", exact: true })
    .first()
    .click();
  await expect(page.getByRole("dialog")).toHaveCount(0);
  expect(await inventory()).toEqual(before);
  await openFileReview(page);
  const confirm = page.getByTestId("theme-confirm");
  const bounds = await confirm.boundingBox();
  if (phone) {
    expect(bounds?.height).toBeGreaterThanOrEqual(44);
  } else {
    expect(bounds?.height).toBeCloseTo(28, 0);
  }
  const dialog = await page.getByRole("dialog").boundingBox();
  expect(dialog!.height).toBeLessThanOrEqual((await page.evaluate(() => innerHeight)) + 1);
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  await page.getByTestId("theme-confirm").click();
  await expect(page.getByTestId("theme-installed")).toBeVisible();
}

export async function importAndSelectTheme(page: Page) {
  await installTheme(page);
  await page.getByRole("dialog").getByRole("link", { name: "Appearance", exact: true }).click();
  await page.locator("#theme").click();
  await page.getByRole("option", { name: /Monokai study/ }).click();
  await expect
    .poll(() =>
      page.evaluate(() =>
        getComputedStyle(document.documentElement).getPropertyValue("--background").trim(),
      ),
    )
    .toBe("#272822");
  await page.getByRole("button", { name: "Save changes", exact: true }).click();
  await expect
    .poll(() => page.evaluate(() => localStorage.getItem("theme")))
    .toMatch(/^theme:imported-/);
  await page.reload();
  await expect(page.locator("#theme")).toContainText(monokaiFixture.name);
  await expect
    .poll(() =>
      page.evaluate(() =>
        getComputedStyle(document.documentElement).getPropertyValue("--background").trim(),
      ),
    )
    .toBe("#272822");
  return page.evaluate(() => localStorage.getItem("theme")!);
}

export async function captureTheme(page: Page, name: string) {
  await page.screenshot({ path: test.info().outputPath(name + ".png"), animations: "disabled" });
}

export async function openThemeList(page: Page, phone = false) {
  const panel = page.getByRole("dialog", { name: "Command Palette", exact: true });
  if (phone) {
    await page.getByTestId("app-nav-trigger").tap();
    await page.getByTestId("app-nav-sheet").getByRole("button", { name: "Search tasks" }).tap();
    await panel.getByRole("tab", { name: "Commands" }).tap();
  } else {
    await page.keyboard.press("ControlOrMeta+k");
  }
  const input = panel.getByRole("combobox");
  await input.fill("Change theme");
  await expect(panel.getByRole("option", { name: "Change theme", exact: true })).toBeVisible();
  await waitForFiniteAnimations(panel);
  await captureTheme(page, phone ? "phone-command" : "desktop-command");
  if (phone) await panel.getByRole("option", { name: "Change theme", exact: true }).tap();
  else await input.press("Enter");
  await expect(panel.getByRole("button", { name: "Back" })).toBeVisible();
  await expect(input).toHaveAttribute("placeholder", /Search themes/);
  return panel;
}

async function checkThemeBack(page: Page, phone: boolean) {
  const panel = page.getByRole("dialog", { name: "Command Palette", exact: true });
  const input = panel.getByRole("combobox");
  const option = panel.getByRole("option", { name: /^Monokai study/ });
  await input.fill("Monokai");
  await expect(option).toBeInViewport();
  if (phone) {
    await captureTheme(page, "phone-filtered");
    await panel.getByRole("button", { name: "Back" }).tap();
  } else await input.press("Escape");
  await expect(input).toHaveValue("Change theme");
  expect(await page.evaluate(() => localStorage.getItem("theme"))).toBe("dark");
  const change = panel.getByRole("option", { name: "Change theme", exact: true });
  if (phone) await change.tap();
  else await input.press("Enter");
  await expect(option).toBeVisible();
}

// @covers AC-UI-APP-THEMES-003.1 AC-UI-APP-THEMES-003.2 AC-UI-APP-THEMES-003.3 AC-UI-APP-THEMES-003.4
export async function paletteThemeJourney(page: Page, phone: boolean) {
  await installTheme(page, phone);
  const catalog = await (await page.request.get("/api/plugins/themes")).json();
  const theme = catalog.themes.find(
    (item: { label: string }) => item.label === monokaiFixture.name,
  );
  const reference = "theme:" + theme.package_id + "/" + theme.key;
  const device = phone ? "phone" : "desktop";
  const stored = () => page.evaluate(() => localStorage.getItem("theme"));
  const background = () =>
    page.evaluate(() => document.documentElement.style.getPropertyValue("--background"));
  try {
    await page.evaluate(() => localStorage.setItem("theme", "dark"));
    if (phone) {
      const extra = Array.from({ length: 28 }, (_, index) => ({
        ...theme,
        package_id: "sample",
        package_name: "Sample themes",
        key: "sample-" + index,
        label: "Sample " + index,
      }));
      await page.route("**/api/plugins/themes", (route) =>
        route.fulfill({ json: { ...catalog, themes: [...extra, theme] } }),
      );
    }
    await page.goto("/");
    await expect(page.getByTestId(phone ? "app-nav-trigger" : "kanban-board")).toBeVisible();
    const url = page.url();
    const panel = await openThemeList(page, phone);
    const input = panel.getByRole("combobox");
    const option = panel.getByRole("option", { name: /^Monokai study/ });
    await expect(option).toBeVisible();
    await expect(panel.getByRole("option", { name: /Dark.*Selected/i })).toBeVisible();
    await captureTheme(page, device + "-choices");
    await checkThemeBack(page, phone);
    const definition = "**/api/plugins/themes/" + theme.package_id + "/" + theme.key + "?*";
    await page.route(definition, (route) => route.fulfill({ status: 503, body: "unavailable" }), {
      times: 1,
    });
    for (const retry of [false, true]) {
      if (retry) await openThemeList(page, phone);
      if (phone) {
        await expect(panel.getByRole("option")).toHaveCount(32);
        await option.scrollIntoViewIfNeeded();
        await expect(option).toBeInViewport({ ratio: 0.99 });
        expect((await option.boundingBox())!.height).toBeGreaterThanOrEqual(44);
        expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(
          true,
        );
        await captureTheme(page, "phone-last-row");
      } else await input.fill("Monokai");
      const response = page.waitForResponse(definition);
      if (phone) await option.tap();
      else await input.press("Enter");
      expect((await response).status()).toBe(retry ? 200 : 503);
      await expect(panel).toBeHidden();
      await expect(page).toHaveURL(url);
      if (!retry) {
        await expect(page.getByText("Could not change the theme. Try again.")).toBeVisible();
        expect(await stored()).toBe("dark");
        expect(await background()).toBe("");
        await captureTheme(page, device + "-error");
      }
    }
    await expect.poll(stored).toBe(reference);
    await expect.poll(background).toBe("#272822");
    await expect(page.getByText("Could not change the theme. Try again.")).toBeHidden();
    await captureTheme(page, device + "-retry");
    await page.reload();
    await expect.poll(background).toBe("#272822");
    await openThemeList(page, phone);
    await input.fill("Monokai");
    await expect(panel.getByRole("option", { name: /Monokai study.*Selected/i })).toBeVisible();
    await captureTheme(page, device + "-restored");
    if (!phone) {
      await page.goto("/settings/preferences/appearance");
      await expect(page.locator("#theme")).toContainText(monokaiFixture.name);
      await openThemeList(page);
      await input.fill("System");
      await input.press("Enter");
      await expect.poll(stored).toBe("system");
      await expect(page.locator("#theme")).toContainText("System");
    }
  } finally {
    await page.request.delete("/api/plugins/" + theme.package_id);
  }
}
