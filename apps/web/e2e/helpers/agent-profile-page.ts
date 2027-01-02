import { expect, type Page } from "@playwright/test";

type Gesture = { touch?: boolean };

/** Opens a rarely changed profile setting; its editor is hidden while closed. */
export async function openProfileRow(page: Page, testId: string, { touch }: Gesture = {}) {
  const trigger = page.getByTestId(testId).locator("button[aria-expanded]").first();
  await expect(trigger).toBeVisible({ timeout: 15_000 });
  if ((await trigger.getAttribute("aria-expanded")) !== "true") {
    await (touch ? trigger.tap() : trigger.click());
  }
  await expect(trigger).toHaveAttribute("aria-expanded", "true");
}

/** Opens the profile heading menu and chooses Delete. */
export async function chooseProfileDelete(page: Page, { touch }: Gesture = {}) {
  const menu = page.getByTestId("profile-actions-menu");
  await (touch ? menu.tap() : menu.click());
  const item = page.getByTestId("profile-delete-trigger");
  await (touch ? item.tap() : item.click());
}

/** Picks the "If the model is unavailable" option by its visible name. */
export async function chooseUnavailableModel(page: Page, name: string, { touch }: Gesture = {}) {
  const trigger = page.getByTestId("profile-unavailable-choice");
  await (touch ? trigger.tap() : trigger.click());
  const option = page.getByRole("option", { name, exact: true });
  await (touch ? option.tap() : option.click());
  await expect(trigger).toContainText(name);
}

/** Confirms the open Duplicate dialog. */
export async function confirmProfileDuplicate(page: Page, { touch }: Gesture = {}) {
  const dialog = page.getByTestId("profile-duplicate-dialog");
  await expect(dialog).toBeVisible();
  const confirm = dialog.getByTestId("profile-duplicate-confirm");
  await (touch ? confirm.tap() : confirm.click());
}
