import type { Locator, Page } from "@playwright/test";
import { expect } from "../fixtures/test-base";

/**
 * Compact recovery notices keep their secondary actions and technical details
 * in a "More actions" menu. The menu content is portaled to the document body,
 * so its items are found on the page, not inside the notice.
 */
const MENUS = {
  notice: {
    trigger: "recovery-notice-more-actions",
    details: "recovery-technical-details",
  },
  route: {
    trigger: "dynamic-route-more-actions",
    details: "dynamic-route-technical-details",
  },
  quota: {
    trigger: "quota-more-actions",
    details: "quota-technical-details",
  },
} as const;

type RecoveryNoticeMenu = keyof typeof MENUS;

/** The menu trigger that the scope holds, waiting until one of them renders. */
async function resolveMenu(scope: Locator | Page): Promise<RecoveryNoticeMenu> {
  const menus = Object.keys(MENUS) as RecoveryNoticeMenu[];
  const triggers = menus.map((menu) => scope.getByTestId(MENUS[menu].trigger));
  await triggers
    .reduce((union, trigger) => union.or(trigger))
    .first()
    .waitFor();
  for (const menu of menus) {
    if ((await scope.getByTestId(MENUS[menu].trigger).count()) > 0) return menu;
  }
  throw new Error("no recovery notice menu in scope");
}

/** Activates a control the way the active pointer expects. */
async function press(page: Page, target: Locator): Promise<void> {
  const touch = await page.evaluate(() => matchMedia("(pointer: coarse)").matches);
  if (touch) await target.tap();
  else await target.click();
}

/** Waits for a menu's enter motion so measurements use its settled geometry. */
async function waitForMenuSettled(page: Page): Promise<void> {
  const content = page.locator('[data-slot="dropdown-menu-content"]').last();
  await content
    .evaluate(async (element) => {
      const active = element
        .getAnimations({ subtree: true })
        .filter(
          (animation) =>
            animation.playState === "running" &&
            Number.isFinite(animation.effect?.getComputedTiming().iterations),
        );
      await Promise.allSettled(active.map((animation) => animation.finished));
    })
    .catch(() => undefined);
}

/** Opens the notice's menu. Radix toggles on press, so an already open menu is left open. */
async function openMenu(scope: Locator | Page, menu: RecoveryNoticeMenu): Promise<void> {
  const trigger = scope.getByTestId(MENUS[menu].trigger);
  const page =
    typeof (scope as Locator).page === "function" ? (scope as Locator).page() : (scope as Page);
  if ((await trigger.getAttribute("aria-expanded")) !== "true") {
    await expect(page.locator('[data-slot="dropdown-menu-content"]')).toHaveCount(0);
    await expect(trigger).toBeEnabled();
    await press(page, trigger);
  }
  await expect(trigger).toHaveAttribute("aria-expanded", "true");
  await waitForMenuSettled(page);
}

/**
 * Returns the locator for a notice action that is clicked or asserted. An action in
 * the notice's main row is used in place. A moved action is reached through the
 * menu, which is opened first; the menu item is then the returned locator.
 */
export async function recoveryNoticeAction(
  page: Page,
  scope: Locator | Page,
  testId: string,
): Promise<Locator> {
  const inline = scope.getByTestId(testId).last();
  if (await isVisibleNow(inline)) return inline;
  const menuTrigger = await shownMenuTrigger(scope);
  if (!menuTrigger) {
    await expect(inline)
      .toBeVisible({ timeout: 1_000 })
      .catch(() => undefined);
    if (await isVisibleNow(inline)) return inline;
  }
  const menu = menuTrigger ?? (await resolveMenu(scope));
  if (await isVisibleNow(inline)) return inline;
  await openMenu(scope, menu);
  return page.getByTestId(testId);
}

/** Whether one match of the locator is rendered and visible right now. */
async function isVisibleNow(locator: Locator): Promise<boolean> {
  const count = await locator.count();
  for (let index = 0; index < count; index += 1) {
    if (
      await locator
        .nth(index)
        .isVisible()
        .catch(() => false)
    )
      return true;
  }
  return false;
}

/** A visible recovery menu trigger in scope, if the surface owns one. */
async function shownMenuTrigger(scope: Locator | Page): Promise<RecoveryNoticeMenu | null> {
  for (const menu of Object.keys(MENUS) as RecoveryNoticeMenu[]) {
    const trigger = scope.getByTestId(MENUS[menu].trigger);
    if (await isVisibleNow(trigger)) return menu;
  }
  return null;
}

/** Opens the menu and shows the technical details that the notice keeps there. */
export async function openRecoveryTechnicalDetails(
  page: Page,
  scope: Locator | Page,
): Promise<void> {
  const menu = await resolveMenu(scope);
  await openMenu(scope, menu);
  await press(page, page.getByTestId(MENUS[menu].details).last());
}

/** Asserts that the notice offers collapsed technical details in its menu. */
export async function expectRecoveryTechnicalDetailsAvailable(
  page: Page,
  scope: Locator | Page,
): Promise<void> {
  const menu = await resolveMenu(scope);
  const trigger = scope.getByTestId(MENUS[menu].trigger);
  const wasOpen = (await trigger.getAttribute("aria-expanded")) === "true";
  await openMenu(scope, menu);
  await expect(page.getByTestId(MENUS[menu].details)).toBeVisible();
  if (!wasOpen) await closeMenu(page, trigger);
  await expect(scope.locator("details")).toHaveCount(0);
}

/**
 * Runs an assertion against a notice action wherever it currently lives, and
 * closes the menu again when the check had to open it.
 */
export async function checkRecoveryNoticeAction(
  page: Page,
  scope: Locator | Page,
  testId: string,
  check: (action: Locator) => Promise<void>,
): Promise<void> {
  const inline = scope.getByTestId(testId);
  if (await isVisibleNow(inline)) {
    await check(inline);
    return;
  }
  const shown = await shownMenuTrigger(scope);
  if (!shown) {
    await expect(inline)
      .toBeVisible({ timeout: 1_000 })
      .catch(() => undefined);
    if (await isVisibleNow(inline)) {
      await check(inline);
      return;
    }
  }
  const menu = shown ?? (await resolveMenu(scope));
  if (await isVisibleNow(inline)) {
    await check(inline);
    return;
  }
  const trigger = scope.getByTestId(MENUS[menu].trigger);
  const wasOpen = (await trigger.getAttribute("aria-expanded")) === "true";
  await openMenu(scope, menu);
  await check(page.getByTestId(testId));
  if (!wasOpen) await closeMenu(page, trigger);
}

/** Asserts that a notice offers the action neither in its main row nor in its menu. */
export async function expectRecoveryNoticeActionAbsent(
  page: Page,
  scope: Locator | Page,
  testId: string,
): Promise<void> {
  await expect(scope.getByTestId(testId)).toHaveCount(0);
  const hasMenu = await scope
    .getByTestId(MENUS.notice.trigger)
    .or(scope.getByTestId(MENUS.route.trigger))
    .or(scope.getByTestId(MENUS.quota.trigger))
    .count();
  if (hasMenu === 0) return;
  const menu = await resolveMenu(scope);
  const trigger = scope.getByTestId(MENUS[menu].trigger);
  const wasOpen = (await trigger.getAttribute("aria-expanded")) === "true";
  await openMenu(scope, menu);
  await expect(page.getByTestId(testId)).toHaveCount(0);
  if (!wasOpen) await closeMenu(page, trigger);
}

async function closeMenu(page: Page, trigger: Locator): Promise<void> {
  await page.keyboard.press("Escape");
  await expect(trigger).toHaveAttribute("aria-expanded", "false");
  await expect(page.locator('[data-slot="dropdown-menu-content"]')).toHaveCount(0);
}
