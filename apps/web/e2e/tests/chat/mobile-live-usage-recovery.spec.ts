import { expect, test } from "../../fixtures/test-base";
import { waitForFiniteAnimations } from "../../helpers/pr-capture";
import { openLiveUsageRecoveryTask } from "./conversation-usage-helpers";

test("captures simulated loading, partial pricing and refreshed phone usage visuals", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}) => {
  test.setTimeout(90_000);
  const { controller } = await openLiveUsageRecoveryTask(
    testPage,
    apiClient,
    seedData,
    "Live usage recovery phone",
  );
  await testPage.getByTestId("app-nav-trigger").tap();
  const menu = testPage.getByTestId("app-nav-sheet");
  const trigger = menu.getByTestId("conversation-usage-trigger");
  await expect(trigger).toBeVisible({ timeout: 15_000 });
  await waitForFiniteAnimations(menu);
  const box = await trigger.boundingBox();
  expect(box).not.toBeNull();
  expect(box!.width).toBeGreaterThanOrEqual(44);
  expect(box!.height).toBeGreaterThanOrEqual(44);
  await trigger.tap();
  const drawer = testPage.getByTestId("conversation-usage-drawer");
  await expect(drawer).toBeVisible();
  await expect(drawer).toContainText("Usage pending");
  await waitForFiniteAnimations(drawer);
  await prCapture.screenshot("live-usage-phone-loading", {
    caption:
      "Simulated phone visual: usage drawer while the initial committed projection is loading",
  });

  controller.setStage("partial");
  controller.releaseLoading();
  await expect(drawer).toContainText("Partial usage", { timeout: 15_000 });
  await expect(drawer.getByTestId("usage-turn-summary")).toContainText("1,200");
  await waitForFiniteAnimations(drawer);
  await prCapture.screenshot("live-usage-phone-partial", {
    caption: "Simulated phone visual: usage drawer with known partial pricing",
  });

  controller.setStage("refreshed");
  await testPage.reload();
  await testPage.getByTestId("app-nav-trigger").tap();
  await expect(trigger).toBeVisible({ timeout: 15_000 });
  await trigger.tap();
  const refreshed = testPage.getByTestId("conversation-usage-drawer");
  await expect(refreshed).toContainText("Estimated cost");
  await expect(refreshed).toContainText("$1.23");
  await expect(refreshed).not.toContainText("Partial usage");
  await waitForFiniteAnimations(refreshed);
  await prCapture.screenshot("live-usage-phone-refreshed", {
    caption:
      "Simulated phone visual: usage drawer refreshed from the committed projection after reload",
  });
  const hasHorizontalOverflow = await testPage.evaluate(() => {
    const root = document.scrollingElement ?? document.documentElement;
    return root.scrollWidth > root.clientWidth + 1;
  });
  expect(hasHorizontalOverflow).toBe(false);
});
