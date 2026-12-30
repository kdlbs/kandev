import { expect, type Locator, type Page } from "@playwright/test";

export type MenuOpenOptions = {
  touch?: boolean;
  keyboard?: boolean;
};

const MAX_ARROW_STEPS = 30;

/**
 * Resolves the menu a trigger controls through aria-controls. It asserts that
 * exactly one dropdown menu is visible, so a duplicated portal fails the test.
 */
async function menuControlledBy(trigger: Locator): Promise<Locator> {
  await expect(trigger).toHaveAttribute("aria-controls", /.+/);
  const menuId = await trigger.getAttribute("aria-controls");
  if (!menuId) throw new Error("Menu trigger has no aria-controls after opening");
  const page = trigger.page();
  await expect(page.locator('[data-slot="dropdown-menu-content"]:visible')).toHaveCount(1);
  const menu = page.locator(`[id="${menuId}"]`);
  await expect(menu).toBeVisible();
  return menu;
}

async function openFromTrigger(trigger: Locator, options?: MenuOpenOptions): Promise<Locator> {
  await expect(trigger).toBeVisible();
  if (options?.keyboard) {
    await trigger.focus();
    await trigger.press("Enter");
  } else if (options?.touch) {
    await trigger.tap();
  } else {
    await trigger.click();
  }
  return menuControlledBy(trigger);
}

/** Moves focus onto the item with ArrowDown, as a keyboard user does, and asserts it landed. */
async function focusItemWithArrows(page: Page, item: Locator): Promise<void> {
  for (let step = 0; step < MAX_ARROW_STEPS; step += 1) {
    if (await item.evaluate((el) => el === el.ownerDocument.activeElement)) break;
    await page.keyboard.press("ArrowDown");
  }
  await expect(item).toBeFocused();
}

async function activateItem(
  menu: Locator,
  item: Locator,
  options?: MenuOpenOptions,
): Promise<void> {
  await expect(item).toBeVisible();
  if (options?.keyboard) {
    await focusItemWithArrows(menu.page(), item);
    await item.press("Enter");
    return;
  }
  if (options?.touch) {
    await item.tap();
    return;
  }
  await item.click();
}

export function agentsPageMenuTrigger(page: Page): Locator {
  return page.getByTestId("agents-page-menu-trigger");
}

export function agentMenuTrigger(page: Page, agentName: string): Locator {
  return page.getByTestId(`agent-menu-trigger-${agentName}`);
}

export async function openAgentsPageMenu(page: Page, options?: MenuOpenOptions): Promise<Locator> {
  return openFromTrigger(agentsPageMenuTrigger(page), options);
}

export async function selectAgentsPageMenuItem(
  page: Page,
  itemTestId: string,
  options?: MenuOpenOptions,
): Promise<void> {
  const menu = await openAgentsPageMenu(page, options);
  await activateItem(menu, menu.getByTestId(itemTestId), options);
}

export async function openAgentMenu(
  page: Page,
  agentName: string,
  options?: MenuOpenOptions,
): Promise<Locator> {
  return openFromTrigger(agentMenuTrigger(page, agentName), options);
}

export async function selectAgentMenuItem(
  page: Page,
  agentName: string,
  itemTestId: string,
  options?: MenuOpenOptions,
): Promise<void> {
  const menu = await openAgentMenu(page, agentName, options);
  await activateItem(menu, menu.getByTestId(itemTestId), options);
}

export async function openProfileMenu(
  row: Locator,
  profileId: string,
  options?: MenuOpenOptions,
): Promise<Locator> {
  return openFromTrigger(row.getByTestId(`profile-actions-menu-${profileId}`), options);
}

export async function selectProfileMenuItem(
  row: Locator,
  profileId: string,
  itemTestId: string,
  options?: MenuOpenOptions,
): Promise<void> {
  const menu = await openProfileMenu(row, profileId, options);
  await activateItem(menu, menu.getByTestId(itemTestId), options);
}

export async function openRuntimeUpdates(page: Page, options?: MenuOpenOptions): Promise<void> {
  await selectAgentsPageMenuItem(page, "runtime-updates-button", options);
}

export async function openAgentRuntimeDetails(
  page: Page,
  agentName: string,
  options?: MenuOpenOptions,
): Promise<void> {
  await selectAgentMenuItem(page, agentName, `agent-runtime-info-${agentName}`, options);
}

export async function openAgentRuntimeUpdate(
  page: Page,
  agentName: string,
  options?: MenuOpenOptions,
): Promise<void> {
  await selectAgentMenuItem(page, agentName, `agent-update-trigger-${agentName}`, options);
}
