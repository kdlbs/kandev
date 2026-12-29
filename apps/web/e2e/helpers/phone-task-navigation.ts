import { type Page, expect } from "@playwright/test";
import { waitForFiniteAnimations } from "./animations";

type PointerAction = "tap" | "click";

export async function openPhoneTaskContext(page: Page, action: PointerAction = "tap") {
  const drawer = page.getByTestId("mobile-task-context-drawer");
  await page.getByTestId("mobile-task-picker-trigger")[action]();
  await expect(drawer).toBeVisible();
  await waitForFiniteAnimations(drawer);
  return drawer;
}

export async function openPhoneTaskSwitcher(page: Page, action: PointerAction = "tap") {
  const context = await openPhoneTaskContext(page, action);
  await context.getByTestId("mobile-context-switch-task")[action]();
  const switcher = page.getByRole("dialog", { name: "Tasks", exact: true });
  await expect(switcher).toBeVisible();
  await waitForFiniteAnimations(switcher);
  return switcher;
}
