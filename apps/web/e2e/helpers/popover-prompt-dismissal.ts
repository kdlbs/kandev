import type { Locator, Page } from "@playwright/test";
import { expect } from "../fixtures/test-base";

/**
 * Clicks a visible prompt to dismiss an open popover and waits until Radix's
 * focus-scope unmount callback has completed before checking where focus landed.
 */
export async function expectPromptKeepsFocusAfterOutsideDismissal({
  page,
  prompt,
  popover,
  trigger,
}: {
  page: Page;
  prompt: Locator;
  popover: Locator;
  trigger: Locator;
}) {
  await expect(popover).toBeVisible();
  await popover.evaluate((element) => {
    document.documentElement.dataset.dismissedPopoverUnmount = "pending";
    element.addEventListener(
      "focusScope.autoFocusOnUnmount",
      () => {
        document.documentElement.dataset.dismissedPopoverUnmount = "done";
      },
      { once: true },
    );
  });
  const promptBox = await prompt.boundingBox();
  if (!promptBox) throw new Error("prompt bounds missing");
  await prompt.click({ position: { x: promptBox.width - 22, y: 29 } });
  await expect(popover).toBeHidden();
  await page.waitForFunction(
    () => document.documentElement.dataset.dismissedPopoverUnmount === "done",
  );
  await page.evaluate(() => delete document.documentElement.dataset.dismissedPopoverUnmount);
  await expect(prompt).toBeFocused();
  await expect(trigger).not.toBeFocused();
}
