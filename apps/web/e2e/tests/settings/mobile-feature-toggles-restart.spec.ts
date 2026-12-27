import { expect, test } from "../../fixtures/test-base";
import {
  RESTART_REQUIRED_CARD,
  gotoFeatureToggles,
  saveRestartRequiredOverride,
  stubFeatureToggles,
} from "./feature-toggles-restart-helpers";

test.describe("Mobile Feature Toggles restart action", () => {
  test("saves a restart-required override using touch", async ({ testPage }) => {
    await saveRestartRequiredOverride(testPage, true);
  });

  test("omits the retired agent controls on phone", async ({ testPage, prCapture }) => {
    const settings = await gotoFeatureToggles(testPage);

    await expect(settings.getByTestId("feature-toggle-features.acpV2")).toHaveCount(0);
    await expect(settings.getByTestId("feature-toggle-features.opencodePlugin")).toHaveCount(0);
    await expect(settings.getByTestId("feature-toggle-features.agentBackgroundWork")).toHaveCount(
      0,
    );
    const card = settings.getByTestId(RESTART_REQUIRED_CARD);
    await card.scrollIntoViewIfNeeded();
    await expect(card).toBeVisible();

    await prCapture.screenshot("mobile-feature-toggles", {
      caption: "Phone settings omit the retired ACP v2 and OpenCode plugin controls",
    });
    expect(await testPage.evaluate(() => document.documentElement.scrollWidth)).toBe(
      await testPage.evaluate(() => document.documentElement.clientWidth),
    );
  });

  test("keeps the supported restart action reachable", async ({ testPage }) => {
    await stubFeatureToggles(testPage, {
      supported: true,
      mode: "supervisor",
      adapter: "supervisor",
    });
    const settings = await gotoFeatureToggles(testPage);
    const restart = settings.getByRole("button", { name: "Restart", exact: true });

    await expect(restart).toBeVisible();
    await expect(settings.getByText(/terminal or service manager/)).toHaveCount(0);

    const box = await restart.boundingBox();
    expect(box).not.toBeNull();
    expect(box!.height).toBeGreaterThanOrEqual(44);
    expect(await testPage.evaluate(() => document.documentElement.scrollWidth)).toBe(
      await testPage.evaluate(() => document.documentElement.clientWidth),
    );
  });
});
