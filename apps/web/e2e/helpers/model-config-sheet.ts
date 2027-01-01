import { expect, type Page } from "@playwright/test";
import { waitForFiniteAnimations } from "./animations";

/** Waits for the phone model sheet's slide-in transition before touching its controls. */
export async function waitForModelConfigSheetSettled(page: Page): Promise<void> {
  const sheet = page
    .locator('[data-slot="drawer-content"][data-state="open"]')
    .filter({ has: page.getByTestId("model-config-sheet-scroll") });
  await expect(sheet).toBeVisible();
  await waitForFiniteAnimations(sheet);
}

/**
 * Closes the phone model sheet when it is open. Desktop popovers do not render
 * the sheet close control, so callers can use this after any model selection
 * without branching on the project.
 */
export async function closeModelConfigSheetIfOpen(page: Page): Promise<void> {
  const close = page.getByTestId("model-config-sheet-close");
  if ((await close.count()) === 0 || !(await close.isVisible())) return;
  await waitForModelConfigSheetSettled(page);
  await close.tap();
  await expect(close).toBeHidden();
}
