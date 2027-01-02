import { test, expect } from "../../fixtures/test-base";
import { MobileKanbanPage } from "../../pages/mobile-kanban-page";

/**
 * Mobile reachability for `/stats`. The route's only entry points used to be the
 * desktop-only sidebar footer (`hidden md:block`) and a keyboard-only command
 * palette entry, so on a phone the page could only be reached by typing the URL.
 * It is now a navigation-manifest destination (`lib/navigation/core-destinations.ts`),
 * which puts it in the hamburger sheet's utility group.
 */
test.describe("Stats on mobile", () => {
  test("exposes Stats in the hamburger sheet and navigates", async ({ testPage }) => {
    const kanban = new MobileKanbanPage(testPage);
    await kanban.goto();

    await kanban.mobileMenuButton.click();

    // Scope to the open menu sheet so we never match the display:none desktop
    // sidebar, which carries the same "Stats" accessible name.
    const sheet = testPage.getByRole("dialog");
    const statsLink = sheet.getByRole("link", { name: "Stats" });
    await expect(statsLink).toBeVisible({ timeout: 10_000 });
    expect(await statsLink.getAttribute("href")).toBe("/stats");

    await statsLink.click();

    await expect(testPage).toHaveURL(/\/stats$/);
    await expect(sheet).toBeHidden();
    // Assert content unique to the rendered stats page. The "Statistics" topbar
    // title also renders for the no-workspace and error states, so it would pass
    // on a page that never loaded.
    const actions = testPage.getByTestId("stats-actions-menu-trigger");
    await expect(actions).toBeVisible({ timeout: 15_000 });
    await actions.tap();
    await expect(testPage.getByRole("menuitem", { name: "Copy", exact: true })).toBeVisible();
    await testPage.keyboard.press("Escape");

    const tokenUsageTab = testPage.getByRole("tab", { name: "Token usage", exact: true });
    await expect(tokenUsageTab).toBeVisible();
    await tokenUsageTab.tap();
    await expect(testPage).toHaveURL(/\/stats\/token-usage$/);
    await expect(testPage.getByTestId("token-usage-topbar")).toBeVisible();
    const range = testPage.getByTestId("stats-range-menu-trigger");
    const tokenActions = testPage.getByTestId("stats-actions-menu-trigger");
    const actionBox = await tokenActions.boundingBox();
    const rangeBox = await range.boundingBox();
    const viewport = testPage.viewportSize();
    if (!actionBox || !viewport) throw new Error("token usage mobile topbar geometry unavailable");
    if (!rangeBox) throw new Error("token usage mobile range geometry unavailable");
    expect(actionBox.x).toBeGreaterThanOrEqual(0);
    expect(actionBox.x + actionBox.width).toBeLessThanOrEqual(viewport.width + 1);
    expect(actionBox.width).toBeGreaterThanOrEqual(44);
    expect(actionBox.height).toBeGreaterThanOrEqual(44);
    expect(rangeBox.x).toBeGreaterThanOrEqual(0);
    expect(rangeBox.x + rangeBox.width).toBeLessThanOrEqual(viewport.width + 1);
    expect(rangeBox.width).toBeGreaterThanOrEqual(44);
    expect(rangeBox.height).toBeGreaterThanOrEqual(44);

    await testPage.setViewportSize({ width: 900, height: 900 });
    await expect(range).toBeVisible();
    await expect(tokenActions).toBeVisible();
    const tabletRange = await range.boundingBox();
    const tabletActions = await tokenActions.boundingBox();
    expect(tabletRange?.width).toBeGreaterThanOrEqual(44);
    expect(tabletRange?.height).toBeGreaterThanOrEqual(44);
    expect(tabletActions?.width).toBeGreaterThanOrEqual(44);
    expect(tabletActions?.height).toBeGreaterThanOrEqual(44);
    expect(await testPage.evaluate(() => document.documentElement.scrollWidth)).toBe(
      await testPage.evaluate(() => document.documentElement.clientWidth),
    );
  });
});
