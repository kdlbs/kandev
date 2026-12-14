import { expect, type Page } from "@playwright/test";

export async function openMobileOfficeBoard(page: Page) {
  const statuses = page.getByTestId("mobile-task-board-status-trigger");
  if (await statuses.isVisible()) return;

  await page.getByTestId("office-task-mobile-view-settings-trigger").tap();
  const settings = page.getByTestId("office-task-mobile-view-settings");
  await settings.getByTestId("task-listing-view-board").tap();
  await page.keyboard.press("Escape");
  await expect(settings).toBeHidden();
  await expect(statuses).toBeVisible();
}

export async function selectMobileOfficeStatus(page: Page, status: string) {
  const trigger = page.getByTestId("mobile-task-board-status-trigger");
  await trigger.tap();
  await page.getByTestId(`mobile-task-board-status-option-${status}`).tap();
  await expect(trigger).toHaveAttribute("data-status", status);
}
