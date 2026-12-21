import { expect, type CDPSession, type Locator, type Page } from "@playwright/test";
import type { ApiClient, MockRepo } from "./api-client";
import { waitForFiniteAnimations } from "./animations";
import { assertNoDocumentHorizontalOverflow } from "./layout-assertions";
import { openTaskRepositoryPicker } from "./task-repository-picker";
import { KanbanPage } from "../pages/kanban-page";
import { AppSidebarPage } from "../pages/app-sidebar-page";
import { MobileKanbanPage } from "../pages/mobile-kanban-page";
import type { Repository } from "../../lib/types/http";

export type PickerCapture = (name: string, options?: { caption?: string }) => Promise<void>;

type PickerScenario = {
  page: Page;
  apiClient: ApiClient;
  workspaceId: string;
  capture: PickerCapture;
};

export type SavedPickerRepository = {
  repository: Repository;
  fullName: string;
  tasksBefore: number;
};

const OWNER = "mock-user";
const MATCH_QUERY = "shared";
const TOTAL_COUNT = 45;
const MATCH_COUNT = 20;
const LAST_FULL_NAME = `${OWNER}/zz-25`;
const LAST_MATCH_FULL_NAME = `${OWNER}/shared-20`;
const REMOTE_OPTION = "remote-repo-option";
const TASK_REMOTE_OPTION = "task-repository-remote-option";
const REMOTE_INPUT = "remote-repo-input";
const TASK_INPUT = "task-repository-picker-input";
const TASK_RESULTS = "task-repository-picker-results";

function longCatalog(): MockRepo[] {
  const repos: MockRepo[] = [];
  for (let index = 1; index <= MATCH_COUNT; index += 1) {
    const name = `shared-${String(index).padStart(2, "0")}`;
    repos.push({ full_name: `${OWNER}/${name}`, owner: OWNER, name, private: false });
  }
  for (let index = 1; index <= TOTAL_COUNT - MATCH_COUNT; index += 1) {
    const name = `zz-${String(index).padStart(2, "0")}`;
    repos.push({ full_name: `${OWNER}/${name}`, owner: OWNER, name, private: false });
  }
  return repos;
}

export async function seedLongPickerCatalog(apiClient: ApiClient): Promise<void> {
  await apiClient.mockGitHubReset();
  await apiClient.mockGitHubSetUser(OWNER);
  await apiClient.mockGitHubAddRepos(OWNER, longCatalog());
  for (const name of ["zz-25", "shared-20"]) {
    await apiClient.mockGitHubAddBranches(OWNER, name, [{ name: "main" }]);
  }
}

function remoteOptions(page: Page): Locator {
  return page.locator(`[data-testid="${REMOTE_OPTION}"]:visible`);
}

function taskOptions(page: Page): Locator {
  return page.locator(`[data-testid="${TASK_REMOTE_OPTION}"]:visible`);
}

function remoteList(options: Locator): Locator {
  return options.first().locator("..");
}

function taskList(page: Page): Locator {
  return page.locator(`[data-testid="${TASK_RESULTS}"]:visible`);
}

async function requireBox(locator: Locator, label: string) {
  const box = await locator.boundingBox();
  expect(box, `${label} has no bounding box`).not.toBeNull();
  return box!;
}

export async function optionIdentity(option: Locator): Promise<string> {
  const text = await option.innerText();
  const firstLine =
    text
      .split(/\r?\n/)
      .map((line) => line.trim())
      .find(Boolean) ?? "";
  const match = firstLine.match(/[a-z0-9_-]+\/[a-z0-9_-]+/i);
  if (!match) throw new Error(`Picker option has no repository identity: ${text}`);
  return match[0].toLowerCase();
}

function optionBounds(
  page: Page,
  listBox: NonNullable<Awaited<ReturnType<Locator["boundingBox"]>>>,
  optionBox: NonNullable<Awaited<ReturnType<Locator["boundingBox"]>>>,
) {
  const viewport = page.viewportSize();
  if (!viewport) return false;
  const tolerance = 1;
  const inList =
    optionBox.y >= listBox.y - tolerance &&
    optionBox.y + optionBox.height <= listBox.y + listBox.height + tolerance;
  const inViewport =
    optionBox.y >= -tolerance && optionBox.y + optionBox.height <= viewport.height + tolerance;
  return inList && inViewport;
}

async function isOptionHitTestable(option: Locator): Promise<boolean> {
  return option.evaluate((element) => {
    const rect = element.getBoundingClientRect();
    const x = Math.min(Math.max(rect.left + rect.width / 2, 1), window.innerWidth - 1);
    const y = Math.min(Math.max(rect.top + rect.height / 2, 1), window.innerHeight - 1);
    const hit = document.elementFromPoint(x, y);
    return Boolean(hit && (hit === element || element.contains(hit)));
  });
}

async function isOptionUnclipped(option: Locator): Promise<boolean> {
  return option.evaluate((element) => {
    const clipAxes = new Set(["auto", "scroll", "hidden", "clip"]);
    const rect = element.getBoundingClientRect();
    const tolerance = 1;
    if (rect.left < -tolerance || rect.right > window.innerWidth + tolerance) return false;
    if (rect.top < -tolerance || rect.bottom > window.innerHeight + tolerance) return false;
    for (let parent = element.parentElement; parent; parent = parent.parentElement) {
      const style = getComputedStyle(parent);
      const box = parent.getBoundingClientRect();
      if (
        clipAxes.has(style.overflowY) &&
        (rect.top < box.top - tolerance || rect.bottom > box.bottom + tolerance)
      ) {
        return false;
      }
      if (
        clipAxes.has(style.overflowX) &&
        (rect.left < box.left - tolerance || rect.right > box.right + tolerance)
      ) {
        return false;
      }
    }
    return true;
  });
}

async function isOptionRevealed(page: Page, list: Locator, option: Locator): Promise<boolean> {
  const [listBox, optionBox] = await Promise.all([list.boundingBox(), option.boundingBox()]);
  if (!listBox || !optionBox || !optionBounds(page, listBox, optionBox)) return false;
  if (!(await isOptionUnclipped(option))) return false;
  return isOptionHitTestable(option);
}

async function expectOptionRevealed(page: Page, list: Locator, option: Locator): Promise<void> {
  await expect.poll(() => isOptionRevealed(page, list, option), { timeout: 5_000 }).toBe(true);
}

export async function expectLastOptionInitiallyHidden(
  list: Locator,
  option: Locator,
): Promise<void> {
  const [listBox, optionBox] = await Promise.all([
    requireBox(list, "results list"),
    requireBox(option, "last option"),
  ]);
  expect(optionBox.y + optionBox.height).toBeGreaterThan(listBox.y + listBox.height + 1);
  expect(await list.evaluate((element) => element.scrollTop)).toBe(0);
}

async function pageScrollSnapshot(page: Page) {
  return page.evaluate(() => {
    const settings = document.querySelector<HTMLElement>(
      '[data-testid="settings-scroll-container"]',
    );
    return {
      windowY: window.scrollY,
      documentTop: document.documentElement.scrollTop,
      bodyTop: document.body.scrollTop,
      settingsTop: settings ? settings.scrollTop : null,
    };
  });
}

function assertSearchStationary(
  before: NonNullable<Awaited<ReturnType<Locator["boundingBox"]>>>,
  after: NonNullable<Awaited<ReturnType<Locator["boundingBox"]>>>,
) {
  expect(Math.abs(after.y - before.y)).toBeLessThanOrEqual(1);
  expect(Math.abs(after.height - before.height)).toBeLessThanOrEqual(1);
}

export async function wheelResultsToEnd(options: {
  page: Page;
  list: Locator;
  hoverOption: Locator;
  lastOption: Locator;
}): Promise<void> {
  const { page, list, hoverOption, lastOption } = options;
  const beforePage = await pageScrollSnapshot(page);
  const beforeList = await requireBox(list, "results list");
  const hoverBox = await requireBox(hoverOption, "visible result row");
  await page.mouse.move(hoverBox.x + hoverBox.width / 2, hoverBox.y + hoverBox.height / 2);
  let previous = await list.evaluate((element) => element.scrollTop);
  expect(previous).toBe(0);
  for (let step = 0; step < 8; step += 1) {
    await page.mouse.wheel(0, 1600);
    await expect
      .poll(() => list.evaluate((element) => element.scrollTop), { timeout: 3_000 })
      .toBeGreaterThan(previous);
    previous = await list.evaluate((element) => element.scrollTop);
    if (await isOptionRevealed(page, list, lastOption)) break;
  }
  await expectOptionRevealed(page, list, lastOption);
  const afterList = await requireBox(list, "results list");
  expect(Math.abs(afterList.y - beforeList.y)).toBeLessThanOrEqual(1);
  expect(await pageScrollSnapshot(page)).toEqual(beforePage);
}

async function visibleTouchBox(list: Locator) {
  return list.evaluate((element) => {
    const clipAxes = new Set(["auto", "scroll", "hidden", "clip"]);
    const rect = element.getBoundingClientRect();
    let left = Math.max(rect.left, 0);
    let right = Math.min(rect.right, window.innerWidth);
    let top = Math.max(rect.top, 0);
    let bottom = Math.min(rect.bottom, window.innerHeight);
    for (let parent = element.parentElement; parent; parent = parent.parentElement) {
      const style = getComputedStyle(parent);
      const box = parent.getBoundingClientRect();
      if (clipAxes.has(style.overflowY)) {
        top = Math.max(top, box.top);
        bottom = Math.min(bottom, box.bottom);
      }
      if (clipAxes.has(style.overflowX)) {
        left = Math.max(left, box.left);
        right = Math.min(right, box.right);
      }
    }
    return { x: left, y: top, width: Math.max(0, right - left), height: Math.max(0, bottom - top) };
  });
}

async function touchSwipeUp(
  client: CDPSession,
  listBox: { x: number; y: number; width: number; height: number },
) {
  const x = listBox.x + listBox.width / 2;
  const startY = listBox.y + listBox.height - 4;
  const endY = Math.max(listBox.y - 80, 4);
  await client.send("Input.dispatchTouchEvent", {
    type: "touchStart",
    touchPoints: [{ x, y: startY, id: 1 }],
  });
  try {
    for (let step = 1; step <= 8; step += 1) {
      await client.send("Input.dispatchTouchEvent", {
        type: "touchMove",
        touchPoints: [{ x, y: startY + ((endY - startY) * step) / 8, id: 1 }],
      });
    }
  } finally {
    await client.send("Input.dispatchTouchEvent", { type: "touchEnd", touchPoints: [] });
  }
}

export async function touchResultsToEnd(options: {
  page: Page;
  list: Locator;
  lastOption: Locator;
}): Promise<void> {
  const { page, list, lastOption } = options;
  const beforePage = await pageScrollSnapshot(page);
  const listBox = await requireBox(list, "results list");
  const swipeBox = await visibleTouchBox(list);
  const viewport = page.viewportSize();
  expect(viewport).not.toBeNull();
  expect(listBox.x).toBeGreaterThanOrEqual(-1);
  expect(listBox.x + listBox.width).toBeLessThanOrEqual(viewport!.width + 1);
  const client = await page.context().newCDPSession(page);
  try {
    let previous = await list.evaluate((element) => element.scrollTop);
    expect(previous).toBe(0);
    await touchSwipeUp(client, swipeBox);
    await expect
      .poll(() => list.evaluate((element) => element.scrollTop), { timeout: 3_000 })
      .toBeGreaterThan(previous);
    previous = await list.evaluate((element) => element.scrollTop);
    for (let step = 0; step < 40; step += 1) {
      if (await isOptionRevealed(page, list, lastOption)) break;
      await touchSwipeUp(client, swipeBox);
      await expect
        .poll(() => list.evaluate((element) => element.scrollTop), { timeout: 3_000 })
        .toBeGreaterThan(previous);
      previous = await list.evaluate((element) => element.scrollTop);
    }
  } finally {
    await client.detach();
  }
  await expectOptionRevealed(page, list, lastOption);
  await expect
    .poll(
      () =>
        list.evaluate(
          (element) => element.scrollTop + element.clientHeight >= element.scrollHeight - 1,
        ),
      { timeout: 2_000 },
    )
    .toBe(true);
  expect(await pageScrollSnapshot(page)).toEqual(beforePage);
  await assertNoDocumentHorizontalOverflow(page, "repository picker");
  await expectSheetContained(page);
}

export async function expectTabsReachable(page: Page): Promise<void> {
  const options = page.getByTestId("workspace-source-menu-options");
  await expect(options).toBeVisible();
  const unreachable = await options.getByRole("tab").evaluateAll((tabs) =>
    tabs.flatMap((tab) => {
      const rect = tab.getBoundingClientRect();
      const hit = document.elementFromPoint(rect.left + rect.width / 2, rect.top + rect.height / 2);
      const inside =
        rect.left >= -1 &&
        rect.top >= -1 &&
        rect.right <= window.innerWidth + 1 &&
        rect.bottom <= window.innerHeight + 1;
      const hitTab = Boolean(hit && (hit === tab || tab.contains(hit)));
      return inside && hitTab ? [] : [tab.textContent ?? ""];
    }),
  );
  expect(unreachable).toEqual([]);
}

async function expectSheetContained(page: Page): Promise<void> {
  const viewport = page.viewportSize();
  expect(viewport).not.toBeNull();
  const drawer = page.locator('[data-slot="drawer-content"][data-state="open"]').last();
  if (!(await drawer.isVisible().catch(() => false))) return;
  const box = await requireBox(drawer, "open drawer");
  expect(box.x).toBeGreaterThanOrEqual(-1);
  expect(box.x + box.width).toBeLessThanOrEqual(viewport!.width + 1);
  expect(box.y).toBeGreaterThanOrEqual(-1);
  expect(box.y + box.height).toBeLessThanOrEqual(viewport!.height + 1);
}

export async function fillFilter(
  input: Locator,
  options: Locator,
  query: string,
  count: number,
): Promise<void> {
  await input.fill(query);
  await expect(options).toHaveCount(count, { timeout: 5_000 });
}

export async function keyboardReachFinalOption(args: {
  page: Page;
  input: Locator;
  options: Locator;
  list: Locator;
  count: number;
}): Promise<Locator> {
  const { page, input, options, list, count } = args;
  await expect(input).toBeFocused();
  await page.keyboard.press("ArrowDown");
  await expect(options.first()).toBeFocused();
  await page.keyboard.press("ArrowUp");
  await expect(input).toBeFocused();
  for (let index = 0; index < count; index += 1) {
    await page.keyboard.press("ArrowDown");
    const option = options.nth(index);
    await expect(option).toBeFocused();
    await expect.poll(() => isOptionRevealed(page, list, option), { timeout: 2_000 }).toBe(true);
  }
  const lastOption = options.last();
  await expectOptionRevealed(page, list, lastOption);
  return lastOption;
}

async function openSettingsRemoteDialog(page: Page, workspaceId: string, mobile: boolean) {
  const activate = (target: Locator) => (mobile ? target.tap() : target.click());
  await page.goto(`/settings/workspaces/${workspaceId}/repositories`);
  await activate(page.getByRole("button", { name: "Add repository" }));
  await activate(page.getByRole("menuitem", { name: "Remote repository" }));
  const dialog = page.getByRole("dialog", { name: "Add Remote Repository" });
  await expect(dialog).toBeVisible();
  await waitForFiniteAnimations(dialog);
  return dialog;
}

async function openSettingsPicker(page: Page, dialog: Locator, mobile: boolean) {
  const trigger = dialog.getByTestId("remote-repo-chip-trigger");
  if (mobile) await trigger.tap();
  else await trigger.click();
  await expect(page.getByTestId("remote-repo-popover-content")).toBeVisible();
  if (mobile) {
    const drawer = page.locator('[data-slot="drawer-content"][data-state="open"]').last();
    await waitForFiniteAnimations(drawer);
  } else {
    await waitForFiniteAnimations(page.getByTestId("remote-repo-popover-content"));
  }
  const options = remoteOptions(page);
  await expect(options).toHaveCount(TOTAL_COUNT, { timeout: 15_000 });
  return options;
}

async function confirmSettingsRegistration(
  page: Page,
  workspaceId: string,
  dialog: Locator,
  mobile: boolean,
) {
  const confirm = dialog.getByRole("button", { name: "Add to workspace" });
  await expect(confirm).toBeEnabled();
  if (mobile) {
    await expect(confirm).toHaveCSS("height", "44px");
    await expect(dialog.getByRole("button", { name: "Cancel", exact: true })).toHaveCSS(
      "height",
      "44px",
    );
  }
  const responsePromise = page.waitForResponse(
    (response) =>
      response.url().endsWith(`/api/v1/workspaces/${workspaceId}/repositories/remote`) &&
      response.request().method() === "POST" &&
      response.ok(),
  );
  if (mobile) await confirm.tap();
  else await confirm.click();
  const response = await responsePromise;
  expect(response.status()).toBe(201);
  await expect(dialog).toBeHidden();
  return (await response.json()) as Repository;
}

export async function runSettingsWheelRegistration(
  scenario: PickerScenario,
): Promise<SavedPickerRepository> {
  const { page, apiClient, workspaceId, capture } = scenario;
  await page.setViewportSize({ width: 1024, height: 500 });
  await seedLongPickerCatalog(apiClient);
  const tasksBefore = (await apiClient.listTasks(workspaceId)).tasks.length;
  const dialog = await openSettingsRemoteDialog(page, workspaceId, false);
  const options = await openSettingsPicker(page, dialog, false);
  const list = remoteList(options);
  const lastOption = options.last();
  const input = page.getByTestId(REMOTE_INPUT);
  await expect(input).toBeFocused();
  const fullName = await optionIdentity(lastOption);
  expect(fullName).toBe(LAST_FULL_NAME);
  await expectLastOptionInitiallyHidden(list, lastOption);
  const inputBefore = await requireBox(input, "repository search");
  await capture("desktop-open", {
    caption: "Settings remote repository picker before scrolling a long list.",
  });
  await wheelResultsToEnd({ page, list, hoverOption: options.first(), lastOption });
  assertSearchStationary(inputBefore, await requireBox(input, "repository search"));
  await capture("desktop-scrolled", {
    caption: "The final provider repository is fully visible after one wheel gesture.",
  });
  await lastOption.click();
  await expect(page.getByTestId("remote-repo-popover-content")).toBeHidden();
  const branch = dialog.getByTestId("remote-branch-chip-trigger");
  await expect(branch).toContainText("main", { timeout: 10_000 });
  await capture("desktop-selected", {
    caption: "The scroll-selected repository and its branch are ready to register.",
  });
  const repository = await confirmSettingsRegistration(page, workspaceId, dialog, false);
  return { repository, fullName, tasksBefore };
}

export async function runSettingsFilteredKeyboard(
  page: Page,
  apiClient: ApiClient,
  workspaceId: string,
  capture: PickerCapture,
): Promise<void> {
  await page.setViewportSize({ width: 1024, height: 500 });
  await seedLongPickerCatalog(apiClient);
  const dialog = await openSettingsRemoteDialog(page, workspaceId, false);
  const options = await openSettingsPicker(page, dialog, false);
  const input = page.getByTestId(REMOTE_INPUT);
  await fillFilter(input, options, "no-such-repository", 0);
  await fillFilter(input, options, MATCH_QUERY, MATCH_COUNT);
  const lastOption = options.last();
  const fullName = await optionIdentity(lastOption);
  expect(fullName).toBe(LAST_MATCH_FULL_NAME);
  await keyboardReachFinalOption({
    page,
    input,
    options,
    list: remoteList(options),
    count: MATCH_COUNT,
  });
  await capture("desktop-filtered-focus", {
    caption: "The final filtered repository has visible keyboard focus before Enter.",
  });
  let registrations = 0;
  const countRegistration = (request: { url: () => string; method: () => string }) => {
    if (request.method() === "POST" && request.url().endsWith("/repositories/remote"))
      registrations += 1;
  };
  page.on("request", countRegistration);
  try {
    await page.keyboard.press("Enter");
    await expect(page.getByTestId("remote-repo-popover-content")).toBeHidden();
    await expect(dialog).toBeVisible();
    await expect(dialog.getByTestId("remote-repo-chip-trigger")).toContainText(fullName);
    await expect(dialog.getByRole("button", { name: "Add to workspace" })).toBeEnabled();
    expect(registrations).toBe(0);
    await dialog.getByRole("button", { name: "Cancel", exact: true }).click();
    await expect(dialog).toBeHidden();
    expect(registrations).toBe(0);
  } finally {
    page.off("request", countRegistration);
  }
}

export async function runSettingsTouchRegistration(
  scenario: PickerScenario,
): Promise<SavedPickerRepository> {
  const { page, apiClient, workspaceId, capture } = scenario;
  await page.setViewportSize({ width: 390, height: 844 });
  await seedLongPickerCatalog(apiClient);
  const tasksBefore = (await apiClient.listTasks(workspaceId)).tasks.length;
  const dialog = await openSettingsRemoteDialog(page, workspaceId, true);
  const options = await openSettingsPicker(page, dialog, true);
  const list = remoteList(options);
  const lastOption = options.last();
  const fullName = await optionIdentity(lastOption);
  expect(fullName).toBe(LAST_FULL_NAME);
  await expectLastOptionInitiallyHidden(list, lastOption);
  const input = page.getByTestId(REMOTE_INPUT);
  const inputBefore = await requireBox(input, "repository search");
  await touchResultsToEnd({ page, list, lastOption });
  assertSearchStationary(inputBefore, await requireBox(input, "repository search"));
  await capture("phone-sheet", {
    caption: "The phone repository sheet exposes the final repository after touch scrolling.",
  });
  await lastOption.tap();
  await expect(page.getByTestId("remote-repo-popover-content")).toBeHidden();
  const branch = dialog.getByTestId("remote-branch-chip-trigger");
  await expect(branch).toContainText("main", { timeout: 10_000 });
  await capture("phone-selected", {
    caption: "The touch-selected repository returns to the registration dialog.",
  });
  const repository = await confirmSettingsRegistration(page, workspaceId, dialog, true);
  return { repository, fullName, tasksBefore };
}

async function openDesktopCreateDialog(page: Page) {
  const kanban = new KanbanPage(page);
  await kanban.goto();
  await new AppSidebarPage(page).expandNavigationIfCollapsed();
  await kanban.createTaskButton.first().click();
  await expect(page.getByTestId("create-task-dialog")).toBeVisible();
}

export async function openMobileCreateDialog(page: Page) {
  const mobile = new MobileKanbanPage(page);
  await mobile.goto();
  await mobile.mobileFab.tap();
  await expect(page.getByTestId("create-task-dialog")).toBeVisible();
}

async function openRemoteRowPicker(
  page: Page,
  trigger: Locator,
  mobile: boolean,
): Promise<Locator> {
  if (mobile) await trigger.tap();
  else await trigger.click();
  const content = page.getByTestId("remote-repo-popover-content");
  await expect(content).toBeVisible();
  if (mobile) {
    await waitForFiniteAnimations(
      page.locator('[data-slot="drawer-content"][data-state="open"]').last(),
    );
  } else {
    await waitForFiniteAnimations(content);
  }
  const options = remoteOptions(page);
  await expect(options).toHaveCount(TOTAL_COUNT, { timeout: 10_000 });
  return options;
}

export async function openMobileManagement(page: Page) {
  const sheet = page.getByTestId("mobile-repository-sheet-content");
  if (
    !(await page
      .getByTestId("mobile-repository-management")
      .isVisible()
      .catch(() => false))
  ) {
    await expect.poll(() => sheet.isVisible().catch(() => false), { timeout: 10_000 }).toBe(false);
    await page.getByTestId("mobile-repository-manager").tap();
  }
  const management = page.getByTestId("mobile-repository-management");
  await expect(management).toBeVisible();
  return sheet;
}

async function expectDraftRows(page: Page) {
  await expect(page.getByTestId("remote-repo-chip")).toHaveCount(1);
  await expect(page.getByTestId("repo-chip")).toHaveCount(1);
}

export async function runDesktopTaskPickerScenario(scenario: PickerScenario): Promise<void> {
  const { page, apiClient, workspaceId, capture } = scenario;
  await page.setViewportSize({ width: 1024, height: 500 });
  await seedLongPickerCatalog(apiClient);
  const tasksBefore = (await apiClient.listTasks(workspaceId)).tasks.length;
  await openDesktopCreateDialog(page);
  await openTaskRepositoryPicker(page, { provider: "github" });
  await waitForFiniteAnimations(page.getByTestId("workspace-source-menu"));
  const options = taskOptions(page);
  await expect(options).toHaveCount(TOTAL_COUNT, { timeout: 15_000 });
  const list = taskList(page);
  const lastOption = options.last();
  const input = page.getByTestId(TASK_INPUT);
  await expect(input).toBeFocused();
  const firstIdentity = await optionIdentity(lastOption);
  await expectLastOptionInitiallyHidden(list, lastOption);
  const inputBefore = await requireBox(input, "task repository search");
  await wheelResultsToEnd({ page, list, hoverOption: options.first(), lastOption });
  assertSearchStationary(inputBefore, await requireBox(input, "task repository search"));
  await expectTabsReachable(page);
  await capture("desktop-task-add", {
    caption:
      "New Task Add menu reaches the last GitHub repository while tabs and search stay fixed.",
  });
  await lastOption.click();
  // The closing Add menu restores focus and can dismiss a newly opened row picker.
  await expect(page.getByTestId("add-repository")).toBeFocused();
  const trigger = page.getByTestId("remote-repo-chip-trigger");
  await expect(trigger).toContainText(firstIdentity);
  let remoteOptions = await openRemoteRowPicker(page, trigger, false);
  const remoteInput = page.getByTestId(REMOTE_INPUT);
  await fillFilter(remoteInput, remoteOptions, MATCH_QUERY, MATCH_COUNT);
  await page.keyboard.press("Escape");
  await expect(page.getByTestId("remote-repo-popover-content")).toBeHidden();
  await expect(trigger).toBeFocused();
  await expectDraftRows(page);
  remoteOptions = await openRemoteRowPicker(page, trigger, false);
  await fillFilter(remoteInput, remoteOptions, MATCH_QUERY, MATCH_COUNT);
  const lastMatch = await keyboardReachFinalOption({
    page,
    input: remoteInput,
    options: remoteOptions,
    list: remoteList(remoteOptions),
    count: MATCH_COUNT,
  });
  const replacement = await optionIdentity(lastMatch);
  expect(replacement).not.toBe(firstIdentity);
  await capture("desktop-task-replace", {
    caption: "The remote row picker focuses the final filtered match before keyboard replacement.",
  });
  await page.keyboard.press("Enter");
  await expect(trigger).toContainText(replacement);
  await expect(trigger).not.toContainText(firstIdentity);
  await expectDraftRows(page);
  await expect(page.getByTestId("create-task-dialog")).toBeVisible();
  expect((await apiClient.listTasks(workspaceId)).tasks.length).toBe(tasksBefore);
  expect(new URL(page.url()).pathname.startsWith("/t/")).toBe(false);
}

export async function runMobileTaskPickerScenario(scenario: PickerScenario): Promise<void> {
  const { page, apiClient, workspaceId, capture } = scenario;
  await page.setViewportSize({ width: 390, height: 844 });
  await seedLongPickerCatalog(apiClient);
  const tasksBefore = (await apiClient.listTasks(workspaceId)).tasks.length;
  await openMobileCreateDialog(page);
  await openTaskRepositoryPicker(page, { mobile: true, provider: "github" });
  const sheet = page.getByTestId("mobile-repository-sheet-content");
  await waitForFiniteAnimations(sheet);
  const options = taskOptions(page);
  await expect(options).toHaveCount(TOTAL_COUNT, { timeout: 15_000 });
  const list = taskList(page);
  const lastOption = options.last();
  const firstIdentity = await optionIdentity(lastOption);
  await expectLastOptionInitiallyHidden(list, lastOption);
  const input = page.getByTestId(TASK_INPUT);
  const inputBefore = await requireBox(input, "task repository search");
  await touchResultsToEnd({ page, list, lastOption });
  assertSearchStationary(inputBefore, await requireBox(input, "task repository search"));
  await expectTabsReachable(page);
  await capture("phone-task-add", {
    caption: "The phone New Task Add sheet exposes the last GitHub repository by touch.",
  });
  await lastOption.tap();
  await expect(sheet).toBeHidden();
  await openMobileManagement(page);
  const trigger = page.getByTestId("remote-repo-chip-trigger");
  await expect(trigger).toContainText(firstIdentity);
  let remoteOptions = await openRemoteRowPicker(page, trigger, true);
  const remoteInput = page.getByTestId(REMOTE_INPUT);
  await fillFilter(remoteInput, remoteOptions, MATCH_QUERY, MATCH_COUNT);
  await page.keyboard.press("Escape");
  await expect(page.getByTestId("remote-repo-popover-content")).toBeHidden();
  await expect(trigger).toBeFocused();
  await expectDraftRows(page);
  remoteOptions = await openRemoteRowPicker(page, trigger, true);
  await fillFilter(remoteInput, remoteOptions, MATCH_QUERY, MATCH_COUNT);
  const lastMatch = remoteOptions.last();
  const replacement = await optionIdentity(lastMatch);
  expect(replacement).not.toBe(firstIdentity);
  await touchResultsToEnd({ page, list: remoteList(remoteOptions), lastOption: lastMatch });
  await capture("phone-task-replace", {
    caption:
      "The phone remote row picker reaches the final filtered match before touch replacement.",
  });
  await lastMatch.tap();
  await expect(page.getByTestId("remote-repo-popover-content")).toBeHidden();
  await expect(trigger).toContainText(replacement);
  await expect(trigger).not.toContainText(firstIdentity);
  await expectDraftRows(page);
  await expect(page.getByTestId("create-task-dialog")).toBeVisible();
  expect((await apiClient.listTasks(workspaceId)).tasks.length).toBe(tasksBefore);
  expect(new URL(page.url()).pathname.startsWith("/t/")).toBe(false);
}
