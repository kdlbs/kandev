import { expect, type Locator, type Page } from "@playwright/test";

export type MenuOpenOptions = {
  touch?: boolean;
  keyboard?: boolean;
};

function visibleMenu(page: Page): Locator {
  return page.locator('[data-slot="dropdown-menu-content"]:visible').last();
}

async function activate(locator: Locator, options?: MenuOpenOptions) {
  if (options?.keyboard) {
    await locator.focus();
    await locator.press("Enter");
    return;
  }
  if (options?.touch) {
    await locator.tap();
    return;
  }
  await locator.click();
}

export function agentsPageMenuTrigger(page: Page): Locator {
  return page.getByTestId("agents-page-menu-trigger");
}

export function agentMenuTrigger(page: Page, agentName: string): Locator {
  return page.getByTestId(`agent-menu-trigger-${agentName}`);
}

export async function openAgentsPageMenu(page: Page, options?: MenuOpenOptions): Promise<Locator> {
  const trigger = agentsPageMenuTrigger(page);
  await expect(trigger).toBeVisible();
  await activate(trigger, options);
  const menu = visibleMenu(page);
  await expect(menu).toBeVisible();
  return menu;
}

export async function selectAgentsPageMenuItem(
  page: Page,
  itemTestId: string,
  options?: MenuOpenOptions,
): Promise<void> {
  const menu = await openAgentsPageMenu(page, options);
  const item = menu.getByTestId(itemTestId);
  await expect(item).toBeVisible();
  await activate(item, options);
}

export async function openAgentMenu(
  page: Page,
  agentName: string,
  options?: MenuOpenOptions,
): Promise<Locator> {
  const trigger = agentMenuTrigger(page, agentName);
  await expect(trigger).toBeVisible();
  await activate(trigger, options);
  const menu = visibleMenu(page);
  await expect(menu).toBeVisible();
  return menu;
}

export async function selectAgentMenuItem(
  page: Page,
  agentName: string,
  itemTestId: string,
  options?: MenuOpenOptions,
): Promise<void> {
  const menu = await openAgentMenu(page, agentName, options);
  const item = menu.getByTestId(itemTestId);
  await expect(item).toBeVisible();
  await activate(item, options);
}

export async function openProfileMenu(
  row: Locator,
  profileId: string,
  options?: MenuOpenOptions,
): Promise<Locator> {
  const trigger = row.getByTestId(`profile-actions-menu-${profileId}`);
  await expect(trigger).toBeVisible();
  await activate(trigger, options);
  const menu = visibleMenu(row.page());
  await expect(menu).toBeVisible();
  return menu;
}

export async function selectProfileMenuItem(
  row: Locator,
  profileId: string,
  itemTestId: string,
  options?: MenuOpenOptions,
): Promise<void> {
  const menu = await openProfileMenu(row, profileId, options);
  const item = menu.getByTestId(itemTestId);
  await expect(item).toBeVisible();
  await activate(item, options);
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
