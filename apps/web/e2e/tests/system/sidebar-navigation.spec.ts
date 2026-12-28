import { test, expect } from "../../fixtures/test-base";

const SYSTEM_ENTRIES: Array<{ href: string; label: string; title: string }> = [
  { href: "/settings/system/status", label: "Status", title: "Status" },
  { href: "/settings/system/data-storage", label: "Data & Logs", title: "Data & Logs" },
  { href: "/settings/system/storage", label: "Storage", title: "Storage" },
  { href: "/settings/system/feature-toggles", label: "Feature Toggles", title: "Feature Toggles" },
  { href: "/settings/system/updates", label: "Updates", title: "Updates" },
  { href: "/settings/changelog", label: "Changelog", title: "Changelog" },
  { href: "/settings/system/about", label: "About", title: "About" },
];

test.describe("System sidebar navigation", () => {
  test("System pages and Changelog are reachable from the sidebar", async ({ testPage }) => {
    test.setTimeout(120_000);

    // In the unified AppSidebar the settings nav is a gear-gated takeover; the
    // menu is static, so every System row is visible from any settings page.
    await testPage.goto("/settings/system/status");
    await expect(testPage.getByTestId("app-sidebar-settings-mode")).toBeVisible();

    // Each row is present in the settings sidebar.
    for (const entry of SYSTEM_ENTRIES) {
      const link = testPage.locator(`a[href="${entry.href}"]`).first();
      await expect(link).toBeVisible();
    }

    // @covers AC-UI-SETTINGS-COMPOSITION-001.7
    const icon = (href: string, name: string) =>
      testPage.locator(`a[href="${href}"]`).first().locator(`.tabler-icon-${name}`);
    await expect(icon("/settings/system/updates", "refresh")).toBeVisible();
    await expect(icon("/settings/changelog", "sparkles")).toBeVisible();
    await testPage.locator('a[href="/settings/changelog"]').first().scrollIntoViewIfNeeded();
    await testPage
      .getByTestId("app-sidebar-settings-mode")
      .screenshot({ path: test.info().outputPath("settings-menu.png") });

    // The old standalone pages are absent after they were consolidated.
    for (const gone of [
      "/settings/system/database",
      "/settings/system/backups",
      "/settings/system/logs",
      "/settings/system/licenses",
    ]) {
      await expect(testPage.locator(`a[href="${gone}"]`)).toHaveCount(0);
    }

    // Click each entry and confirm the URL + page title.
    for (const entry of SYSTEM_ENTRIES) {
      await testPage.locator(`a[href="${entry.href}"]`).first().click();
      await expect(testPage).toHaveURL((url) => new URL(url).pathname === entry.href, {
        timeout: 10_000,
      });
      await expect(testPage.getByTestId("system-page-title")).toHaveText(entry.title, {
        timeout: 10_000,
      });
    }
  });
});
