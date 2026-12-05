import { expect, test } from "../../fixtures/test-base";
import {
  gotoFeatureToggles,
  saveAcpV2RestartOverride,
  stubFeatureToggles,
} from "./feature-toggles-restart-helpers";

test.describe("Mobile Feature Toggles restart action", () => {
  test("saves the ACP v2 opt-in using touch", async ({ testPage }) => {
    await saveAcpV2RestartOverride(testPage, true);
  });

  test("describes OpenCode plugin compatibility", async ({ testPage }) => {
    const settings = await gotoFeatureToggles(testPage);
    const card = settings.getByTestId("feature-toggle-features.opencodePlugin");

    await card.scrollIntoViewIfNeeded();
    await expect(card).toBeVisible();
    await expect(
      card.getByText(/observes native shell terminal facts through a private loopback callback/),
    ).toBeVisible();
    await expect(
      card.getByText(/Ineligible versions and failed startups keep ordinary ACP/),
    ).toBeVisible();
    await expect(card.getByText(/Enable it only for OpenCode v2 2\.2\.0/)).toHaveCount(0);

    expect(await testPage.evaluate(() => document.documentElement.scrollWidth)).toBe(
      await testPage.evaluate(() => document.documentElement.clientWidth),
    );
  });

  test("shows provider usage limits disabled by default", async ({ testPage }) => {
    const settings = await gotoFeatureToggles(testPage);
    const card = settings.getByTestId("feature-toggle-features.providerUsageLimits");
    await card.scrollIntoViewIfNeeded();
    await expect(card.getByRole("switch")).toBeVisible();
    await expect(card.getByRole("switch")).not.toBeChecked();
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
