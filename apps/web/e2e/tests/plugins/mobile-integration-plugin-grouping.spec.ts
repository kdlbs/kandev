import { expect, test } from "../../fixtures/test-base";
import { installFixturePlugin, uninstallFixturePlugin } from "../../helpers/plugin-fixture";
import {
  INTEGRATION_LINK,
  navigateInApp,
  publishIntegrationState,
  setHideDisabledIntegrationPreference,
  setIntegrationVisibility,
} from "../../helpers/integration-plugin-layout";

test.afterEach(async ({ apiClient }) => {
  await uninstallFixturePlugin(apiClient);
});

// @covers AC-UI-SIDEBAR-CUSTOMIZATION-001.10, AC-UI-SIDEBAR-CUSTOMIZATION-001.11, AC-UI-SIDEBAR-CUSTOMIZATION-005.2, AC-UI-SIDEBAR-CUSTOMIZATION-005.3
test("opens integration plugins from the phone disclosure and restores visibility", async ({
  testPage: page,
  apiClient,
  seedData,
  prCapture,
}) => {
  test.setTimeout(120_000);
  await installFixturePlugin(page);
  await page.goto("/");
  await page.getByTestId("app-nav-trigger").click();
  const menu = page.getByTestId("app-nav-sheet");
  const toggle = menu.getByRole("button", { name: "Integrations", exact: true });
  await expect(toggle).toHaveAttribute("aria-expanded", "false");
  await expect(menu.getByTestId(INTEGRATION_LINK)).toHaveCount(0);
  await toggle.tap();
  const link = menu.getByTestId(INTEGRATION_LINK);
  await expect(link).toBeVisible();
  await expect(menu.getByRole("link", { name: "E2E Integration", exact: true })).toHaveCount(1);
  const box = (await link.boundingBox())!;
  const bounds = (await menu.boundingBox())!;
  expect(box.height).toBeGreaterThanOrEqual(44);
  expect(box.x).toBeGreaterThanOrEqual(bounds.x);
  expect(box.x + box.width).toBeLessThanOrEqual(bounds.x + bounds.width);
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  await prCapture.screenshot("mobile-integration-plugin-grouping", {
    caption: "Phone navigation groups plugin links inside the Integrations disclosure",
  });
  await link.tap();
  await expect(page).toHaveURL(/\/plugins\/e2e-hello$/);
  await expect(menu).toBeHidden();
  await setIntegrationVisibility(apiClient, seedData.workspaceId, false);
  await page.goto("/");
  await page.reload();
  await page.getByTestId("app-nav-trigger").click();
  await toggle.tap();
  await expect(menu.getByRole("link", { name: "E2E Integration", exact: true })).toHaveCount(0);
  await expect(menu.getByTestId("mobile-integration-settings")).toBeVisible();
});

// @covers AC-PLUGINS-INTEGRATION-NAVIGATION-001.2 AC-PLUGINS-INTEGRATION-NAVIGATION-001.3 AC-PLUGINS-INTEGRATION-NAVIGATION-001.4
test("follows workspace integration state in the phone navigation menu", async ({
  testPage: page,
  apiClient,
  seedData,
  prCapture,
}) => {
  test.setTimeout(180_000);
  const workspaceB = await apiClient.createWorkspace("Phone integration nav B");

  await installFixturePlugin(page);
  await publishIntegrationState(page, seedData.workspaceId, true);
  await setHideDisabledIntegrationPreference(page, true);

  await navigateInApp(page, "/");
  await page.getByTestId("app-nav-trigger").click();
  const menu = page.getByTestId("app-nav-sheet");
  await menu.getByRole("button", { name: "Integrations", exact: true }).tap();
  await expect(menu.getByTestId(INTEGRATION_LINK)).toBeVisible();
  await menu.getByTestId(INTEGRATION_LINK).tap();
  await expect(page).toHaveURL(/\/plugins\/e2e-hello$/);
  await expect(menu).toBeHidden();

  await page.getByTestId("app-nav-trigger").tap();
  await page.getByTestId("mobile-workspace-trigger").tap();
  await page.getByTestId(`mobile-workspace-item-${workspaceB.id}`).tap();
  await expect(page).toHaveURL(new RegExp(`workspace(?:Id)?=${workspaceB.id}`));

  await page.getByTestId("app-nav-trigger").tap();
  const enabledMenu = page.getByTestId("app-nav-sheet");
  await enabledMenu.getByRole("button", { name: "Integrations", exact: true }).tap();
  await expect(enabledMenu.getByTestId(INTEGRATION_LINK)).toBeVisible();
  await enabledMenu.getByTestId(INTEGRATION_LINK).scrollIntoViewIfNeeded();
  await prCapture.screenshot("mobile-integration-workspace-enabled", {
    caption: "Phone menu keeps an enabled integration link in the active workspace",
  });
  await enabledMenu.getByTestId(INTEGRATION_LINK).tap();
  await expect(page).toHaveURL(/\/plugins\/e2e-hello$/);
  await expect(enabledMenu).toBeHidden();

  await publishIntegrationState(page, workspaceB.id, false);
  await navigateInApp(page, "/");
  await page.getByTestId("app-nav-trigger").tap();
  const disabledMenu = page.getByTestId("app-nav-sheet");
  await disabledMenu.getByRole("button", { name: "Integrations", exact: true }).tap();
  await expect(disabledMenu.getByTestId(INTEGRATION_LINK)).toHaveCount(0);
  await expect(disabledMenu.getByTestId("mobile-integration-settings")).toBeVisible();
  await disabledMenu.getByTestId("mobile-integration-settings").scrollIntoViewIfNeeded();
  await prCapture.screenshot("mobile-integration-workspace-disabled", {
    caption: "Phone menu hides the disabled integration in the active workspace",
  });
  await page.keyboard.press("Escape");
  await expect(disabledMenu).toBeHidden();

  await publishIntegrationState(page, workspaceB.id, true);
  await navigateInApp(page, "/");
  await page.getByTestId("app-nav-trigger").tap();
  const restoredMenu = page.getByTestId("app-nav-sheet");
  await restoredMenu.getByRole("button", { name: "Integrations", exact: true }).tap();
  await expect(restoredMenu.getByTestId(INTEGRATION_LINK)).toBeVisible();
  await restoredMenu.getByTestId(INTEGRATION_LINK).tap();
  await expect(page).toHaveURL(/\/plugins\/e2e-hello$/);
});
