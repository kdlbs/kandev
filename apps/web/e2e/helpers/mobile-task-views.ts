import { expect, type Locator, type Page } from "@playwright/test";
import { waitForFiniteAnimations } from "./animations";

export function mobileTaskHeader(page: Page) {
  return page
    .getByTestId("mobile-task-layout")
    .locator(":scope > .fixed")
    .filter({ has: page.getByTestId("mobile-task-identity") });
}

async function pressViewControl(page: Page, control: Locator) {
  await expect(control).toBeVisible();
  if (await page.evaluate(() => navigator.maxTouchPoints > 0)) {
    await control.tap({ timeout: 10_000 });
  } else {
    await control.click({ timeout: 10_000 });
  }
}

export async function openMobileTaskViews(page: Page) {
  const trigger = page.getByTestId("mobile-task-views-trigger");
  const sheet = page.getByTestId("mobile-task-views-sheet");
  const drawer = sheet.locator("xpath=ancestor::*[@data-slot='drawer-content'][1]");
  const drawerMounted = (await drawer.count()) > 0;
  if (drawerMounted && (await drawer.getAttribute("data-state")) === "closed") {
    await expect(drawer).toBeHidden();
  }
  if (!drawerMounted || !(await drawer.isVisible())) await pressViewControl(page, trigger);
  await expect(drawer).toHaveAttribute("data-state", "open");
  await expect(sheet).toBeVisible();
  // Vaul marks the drawer open before its slide-in finishes. Wait for the
  // moving ancestor so a touch lands on the requested row after reload.
  await waitForFiniteAnimations(drawer);
  return sheet;
}

export async function switchMobileTaskView(page: Page, name: string | RegExp) {
  const sheet = await openMobileTaskViews(page);
  await pressViewControl(page, sheet.getByRole("button", { name, exact: true }));
  await expect(sheet).toBeHidden();
}
