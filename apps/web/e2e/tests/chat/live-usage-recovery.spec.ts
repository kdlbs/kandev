import { expect, test } from "../../fixtures/test-base";
import { waitForFiniteAnimations } from "../../helpers/pr-capture";
import { openLiveUsageRecoveryTask } from "./conversation-usage-helpers";

test("captures simulated loading, partial pricing and refreshed desktop usage visuals", async ({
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
    "Live usage recovery desktop",
  );
  const trigger = testPage.getByTestId("chat-status-bar").getByTestId("conversation-usage-trigger");
  await expect(trigger).toBeVisible({ timeout: 15_000 });
  await expect(trigger).toHaveAccessibleName("Usage");
  await trigger.click();
  const popover = testPage.getByTestId("conversation-usage-popover");
  await expect(popover).toBeVisible();
  await expect(popover).toContainText("Usage pending");
  await waitForFiniteAnimations(popover);
  await prCapture.screenshot("live-usage-desktop-loading", {
    caption:
      "Simulated desktop visual: usage popover while the initial committed projection is loading",
  });

  controller.setStage("partial");
  controller.releaseLoading();
  await expect(popover).toContainText("Partial usage", { timeout: 15_000 });
  await expect(popover.getByTestId("usage-turn-summary")).toContainText("1,200");
  await waitForFiniteAnimations(popover);
  await prCapture.screenshot("live-usage-desktop-partial", {
    caption: "Simulated desktop visual: usage popover with known partial pricing",
  });

  controller.setStage("refreshed");
  await testPage.reload();
  const reloadedTrigger = testPage
    .getByTestId("chat-status-bar")
    .getByTestId("conversation-usage-trigger");
  await expect(reloadedTrigger).toBeVisible({ timeout: 15_000 });
  await reloadedTrigger.click();
  const refreshed = testPage.getByTestId("conversation-usage-popover");
  await expect(refreshed).toContainText("Estimated cost");
  await expect(refreshed).toContainText("$1.23");
  await expect(refreshed).not.toContainText("Partial usage");
  await waitForFiniteAnimations(refreshed);
  await prCapture.screenshot("live-usage-desktop-refreshed", {
    caption:
      "Simulated desktop visual: usage popover refreshed from the committed projection after reload",
  });
});
