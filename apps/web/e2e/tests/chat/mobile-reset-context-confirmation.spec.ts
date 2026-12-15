import { test, expect } from "../../fixtures/test-base";
import { routeSessionEntryRecovery } from "../../helpers/session-entry-recovery";
import {
  seedResetContextSession,
  seedStaleContextWindow,
} from "./reset-context-confirmation-helpers";
import { waitForFiniteAnimations } from "../../helpers/animations";

test.describe.configure({ timeout: 120_000 });

test("mobile reset context opens a sheet and preserves composer controls", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}) => {
  const proxy = await routeSessionEntryRecovery(testPage);
  const session = await seedResetContextSession(
    testPage,
    apiClient,
    seedData,
    "Mobile Reset Context Confirmation",
  );
  const more = testPage.getByTestId("phone-composer-more");
  await more.tap();
  await session.resetContextButton().tap();
  const inlineConfirmation = testPage.getByTestId("mobile-action-confirmation");
  const warning = inlineConfirmation.getByText(
    "This will clear the agent's conversation history and start a fresh context. Your workspace, files, and git state will be preserved.",
    { exact: true },
  );
  await expect(inlineConfirmation).toBeVisible();
  await expect(warning).toBeVisible();
  await expect(testPage.getByRole("alertdialog")).toHaveCount(0);
  await expect(testPage.getByRole("dialog")).toHaveAttribute("data-slot", "drawer-content");
  await expect(session.resetContextButton()).toBeAttached();
  await expect(testPage.getByTestId("submit-message-button")).toBeAttached();
  await waitForFiniteAnimations(testPage.getByRole("dialog"));
  await warning.scrollIntoViewIfNeeded();
  await prCapture.screenshot("mobile-reset-context-confirmation", {
    caption: "Mobile context reset preserves the composer behind its compact sheet",
  });

  const confirmBox = await inlineConfirmation.getByTestId("reset-context-confirm").boundingBox();
  expect(confirmBox).not.toBeNull();
  expect(confirmBox!.height).toBeGreaterThanOrEqual(44);
  const [warningBox, viewportWidth] = await Promise.all([
    warning.boundingBox(),
    testPage.evaluate(() => window.innerWidth),
  ]);
  expect(warningBox).not.toBeNull();
  expect(warningBox!.x).toBeGreaterThanOrEqual(0);
  expect(warningBox!.x + warningBox!.width).toBeLessThanOrEqual(viewportWidth);
  const warningIsTopmost = await warning.evaluate((element) => {
    const rect = element.getBoundingClientRect();
    const y = rect.top + Math.min(8, Math.max(1, rect.height / 2));
    return [0.25, 0.5, 0.75].every((ratio) => {
      const hit = document.elementFromPoint(rect.left + rect.width * ratio, y);
      return hit === element || element.contains(hit);
    });
  });
  expect(warningIsTopmost).toBe(true);
  const confirmationBackground = await testPage
    .getByRole("dialog")
    .evaluate((element) => getComputedStyle(element, "::before").backgroundColor);
  expect(confirmationBackground).not.toBe("rgba(0, 0, 0, 0)");

  await inlineConfirmation.getByRole("button", { name: "Cancel" }).tap();
  await expect(inlineConfirmation).toHaveCount(0);
  await expect(session.resetContextButton()).toBeFocused();
  await testPage.keyboard.press("Escape");
  await expect(more).toBeFocused();
  // Seed usage after the initial session data has loaded.
  await seedStaleContextWindow(testPage);

  const contextRing = testPage.getByRole("button", { name: "Context window: 95% used" });
  await expect(contextRing).toBeVisible();
  const ringBox = (await contextRing.boundingBox())!;
  expect(Math.min(ringBox.height, ringBox.width)).toBeGreaterThanOrEqual(44);
  await more.tap();
  await expect(session.contextResetDivider()).toHaveCount(0);

  await session.resetContextButton().tap();
  await expect(inlineConfirmation).toBeVisible();
  await testPage.keyboard.press("Escape");
  await expect(inlineConfirmation).toHaveCount(0);
  await expect(session.resetContextButton()).toBeFocused();

  await session.resetContextButton().tap();
  await expect(inlineConfirmation).toBeVisible();
  const action = "session.reset_context";
  proxy.holdResponses(action);
  await inlineConfirmation.getByTestId("reset-context-confirm").tap();
  await expect.poll(() => proxy.heldResponseCount(action)).toBe(1);
  await expect(session.resetContextButton()).toBeDisabled();
  await testPage.getByTestId("chat-context-button").tap();
  await expect(session.resetContextButton()).toHaveCount(0);
  await testPage.getByRole("dialog").getByRole("button", { name: "Close", exact: true }).tap();
  await more.tap();
  await expect(session.resetContextButton()).toBeDisabled();
  proxy.releaseHeldResponses(action);

  await expect(session.contextResetDivider()).toBeVisible();
  await expect(session.resetContextButton()).toBeEnabled();

  const hasHorizontalOverflow = await testPage.evaluate(() => {
    const root = document.scrollingElement ?? document.documentElement;
    return root.scrollWidth > root.clientWidth + 1;
  });
  expect(hasHorizontalOverflow).toBe(false);
});
