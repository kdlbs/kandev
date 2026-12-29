import { expect, test } from "../../fixtures/test-base";
import {
  captureAppStatusBarSettings,
  restoreAppStatusBarSettings,
  setAppStatusBarEnabled,
  type AppStatusBarSettingsBaseline,
} from "../../helpers/app-status-bar-settings";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import { setConnectionIssueSeverity } from "../../helpers/connection-issue";

test.describe("Mobile WebSocket connectivity warning", () => {
  let baseline: AppStatusBarSettingsBaseline | undefined;

  test.beforeEach(async ({ apiClient }) => {
    baseline = await captureAppStatusBarSettings(apiClient);
    await setAppStatusBarEnabled(apiClient, true);
  });

  test.afterEach(async ({ apiClient }) => {
    await restoreAppStatusBarSettings(apiClient, baseline);
  });

  test("opens a touch-sized connection-only Status drawer while the preference is disabled", async ({
    testPage,
    apiClient,
    prCapture,
  }) => {
    await setAppStatusBarEnabled(apiClient, false);
    await testPage.goto("/stats");
    await setConnectionIssueSeverity(testPage, "lost");
    const notice = testPage.getByTestId("connection-lost-notice");
    await expect(notice).toContainText("What you see may be out of date.");
    await assertNoDocumentHorizontalOverflow(testPage, "mobile connection notice");
    await prCapture.screenshot("connection-lost-mobile", {
      caption: "Phone notice after the connection is lost",
    });

    await expect(testPage.getByTestId("app-status-bar")).toHaveCount(0);
    const trigger = testPage.getByTestId("app-status-drawer-trigger");
    await expect(trigger).toHaveAttribute(
      "aria-label",
      "Connection lost for at least 10 seconds. Live updates may be stale.",
    );
    await expect(trigger).toHaveAttribute("data-connection-severity", "lost");
    expect((await trigger.boundingBox())?.height).toBeGreaterThanOrEqual(44);

    await trigger.click();
    const drawer = testPage.getByTestId("app-status-drawer");
    await expect(drawer).toBeVisible();
    await expect(drawer.locator("[data-status-item-id]")).toHaveCount(1);
    await expect(drawer.getByTestId("app-status-connection")).toHaveAttribute(
      "aria-label",
      "Connection lost for at least 10 seconds. Live updates may be stale.",
    );
    await prCapture.screenshot("mobile-warning-drawer", {
      caption: "Mobile connection-only WebSocket warning drawer",
    });
    expect(await testPage.evaluate(() => document.documentElement.scrollWidth)).toBe(
      await testPage.evaluate(() => document.documentElement.clientWidth),
    );

    await testPage.keyboard.press("Escape");
    await expect(drawer).toBeHidden();
    await expect(trigger).toBeFocused();

    await setConnectionIssueSeverity(testPage, "none");
    await expect(trigger).toHaveCount(0);
    await expect(notice).toHaveCount(0);
  });

  test("keeps the connection-only trigger visible on a coarse-pointer tablet", async ({
    testPage,
    apiClient,
  }) => {
    await testPage.setViewportSize({ width: 900, height: 900 });
    await setAppStatusBarEnabled(apiClient, false);
    await testPage.goto("/stats");
    await setConnectionIssueSeverity(testPage, "unstable");

    const trigger = testPage.getByTestId("app-status-drawer-trigger");
    await expect(trigger).toBeVisible();
    await trigger.tap();
    await expect(testPage.getByTestId("app-status-drawer")).toBeVisible();
  });
});
