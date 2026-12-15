import { expect, type Locator, type Page } from "@playwright/test";

async function pressViewControl(page: Page, control: Locator) {
  if (await page.evaluate(() => navigator.maxTouchPoints > 0)) await control.tap();
  else await control.click();
}

export async function openMobileTaskViews(page: Page) {
  const trigger = page.getByTestId("mobile-task-views-trigger");
  const sheet = page.getByTestId("mobile-task-views-sheet");
  if (!(await sheet.isVisible())) await pressViewControl(page, trigger);
  await expect(sheet).toBeVisible();
  return sheet;
}

export async function switchMobileTaskView(page: Page, name: string | RegExp) {
  const sheet = await openMobileTaskViews(page);
  await pressViewControl(page, sheet.getByRole("button", { name, exact: true }));
  await expect(sheet).toBeHidden();
}
