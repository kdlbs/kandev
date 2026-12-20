import { expect, type Locator, type Page } from "@playwright/test";
import type { ApiClient } from "./api-client";
import { waitForFiniteAnimations } from "./animations";
import { openTaskRepositoryPicker } from "./task-repository-picker";
import {
  expectLastOptionInitiallyHidden,
  expectTabsReachable,
  keyboardReachFinalOption,
  openMobileCreateDialog,
  openMobileManagement,
  optionIdentity,
  seedLongPickerCatalog,
  touchResultsToEnd,
  type PickerCapture,
} from "./repository-picker-navigation";

type Viewport = { width: number; height: number };

type PickerBox = { x: number; y: number; width: number; height: number };

const TOTAL_COUNT = 45;
const REMOTE_OPTIONS = '[data-testid="task-repository-remote-option"]:visible';
const LOCAL_OPTIONS = '[data-testid="task-repository-local-option"]:visible';
const CREATE_ACTION = '[data-testid="create-local-repository-button"]:visible';

async function requireBox(locator: Locator, label: string): Promise<PickerBox> {
  const box = await locator.boundingBox();
  expect(box, `${label} has no bounding box`).not.toBeNull();
  return box!;
}

async function openCompactPicker(args: {
  page: Page;
  apiClient: ApiClient;
  workspaceId: string;
  viewport: Viewport;
  provider?: string;
}) {
  const { page, apiClient, workspaceId, viewport, provider } = args;
  await page.setViewportSize(viewport);
  await seedLongPickerCatalog(apiClient);
  const tasksBefore = (await apiClient.listTasks(workspaceId)).tasks.length;
  await openMobileCreateDialog(page);
  await openTaskRepositoryPicker(page, { mobile: true, provider });
  const drawer = page.locator('[data-slot="drawer-content"][data-state="open"]').last();
  await expect(drawer).toBeVisible();
  await waitForFiniteAnimations(drawer);
  const options = page.locator(REMOTE_OPTIONS);
  await expect(options).toHaveCount(TOTAL_COUNT, { timeout: 15_000 });
  return { tasksBefore, options };
}

function compactControls(page: Page) {
  return {
    search: page.getByTestId("task-repository-picker-input"),
    tabs: page.getByTestId("workspace-source-menu-options"),
    create: page.locator(CREATE_ACTION),
  };
}

async function snapshotControls(page: Page) {
  const controls = compactControls(page);
  return {
    search: await requireBox(controls.search, "search input"),
    tabs: await requireBox(controls.tabs, "source tabs"),
    create: await requireBox(controls.create, "create repository action"),
  };
}

async function locatorIsHitTestable(locator: Locator): Promise<boolean> {
  return locator.evaluate((element) => {
    const rect = element.getBoundingClientRect();
    const hit = document.elementFromPoint(rect.left + rect.width / 2, rect.top + rect.height / 2);
    return Boolean(hit && (hit === element || element.contains(hit)));
  });
}

async function expectControlsStationary(
  page: Page,
  before: Awaited<ReturnType<typeof snapshotControls>>,
) {
  const controls = compactControls(page);
  const after = {
    search: await requireBox(controls.search, "search input"),
    tabs: await requireBox(controls.tabs, "source tabs"),
    create: await requireBox(controls.create, "create repository action"),
  };
  for (const key of ["search", "tabs", "create"] as const) {
    expect(Math.abs(after[key].x - before[key].x), `${key} x moved`).toBeLessThanOrEqual(1);
    expect(Math.abs(after[key].y - before[key].y), `${key} y moved`).toBeLessThanOrEqual(1);
    expect(
      Math.abs(after[key].height - before[key].height),
      `${key} height changed`,
    ).toBeLessThanOrEqual(1);
    expect(await locatorIsHitTestable(controls[key]), `${key} remains hit-testable`).toBe(true);
  }
}

async function expectOnlyResultsScroll(page: Page) {
  const sheet = page.getByTestId("mobile-repository-sheet-content");
  const metrics = await sheet.evaluate((element) => ({
    scrollTop: element.scrollTop,
    clientHeight: element.clientHeight,
    scrollHeight: element.scrollHeight,
  }));
  expect(metrics.scrollTop, "sheet body stays unscrolled").toBe(0);
  expect(metrics.scrollHeight, "repository tab fits the sheet body").toBeLessThanOrEqual(
    metrics.clientHeight + 1,
  );
}

async function clippingAncestorFailures(option: Locator) {
  return option.evaluate((element) => {
    const clipAxes = new Set(["auto", "scroll", "hidden", "clip"]);
    const rect = element.getBoundingClientRect();
    const tolerance = 1;
    const failures: string[] = [];
    for (let parent = element.parentElement; parent; parent = parent.parentElement) {
      const style = getComputedStyle(parent);
      const box = parent.getBoundingClientRect();
      const name = parent.getAttribute("data-testid") || parent.tagName.toLowerCase();
      if (
        clipAxes.has(style.overflowY) &&
        (rect.top < box.top - tolerance || rect.bottom > box.bottom + tolerance)
      ) {
        failures.push(`${name}:y ${rect.top}-${rect.bottom} vs ${box.top}-${box.bottom}`);
      }
      if (
        clipAxes.has(style.overflowX) &&
        (rect.left < box.left - tolerance || rect.right > box.right + tolerance)
      ) {
        failures.push(`${name}:x ${rect.left}-${rect.right} vs ${box.left}-${box.right}`);
      }
    }
    return failures;
  });
}

async function expectLastOptionUnclippedAndHitTestable(option: Locator) {
  await expect.poll(() => clippingAncestorFailures(option), { timeout: 2_000 }).toEqual([]);
  expect(await locatorIsHitTestable(option), "last option hit test").toBe(true);
  const box = await requireBox(option, "last option");
  expect(box.height, "last option rows remain touch-sized").toBeGreaterThanOrEqual(43.9);
}

async function expectResultsViewportFitsRow(list: Locator) {
  const box = await requireBox(list, "results viewport");
  expect(box.height, "results viewport fits a full 44px row").toBeGreaterThanOrEqual(43.9);
}

export async function runCompactTouchTargetScenario(args: {
  page: Page;
  apiClient: ApiClient;
  workspaceId: string;
}): Promise<void> {
  const { page, apiClient, workspaceId } = args;
  await openCompactPicker({ page, apiClient, workspaceId, viewport: { width: 700, height: 390 } });
  const choices = page.locator(`${LOCAL_OPTIONS}, ${REMOTE_OPTIONS}`);
  await expect(page.locator(LOCAL_OPTIONS).first()).toBeVisible();
  const rows = await choices.evaluateAll((elements) =>
    elements.map((element) => ({
      testId: element.getAttribute("data-testid"),
      height: element.getBoundingClientRect().height,
    })),
  );
  expect(rows.length).toBeGreaterThanOrEqual(TOTAL_COUNT + 1);
  const undersized = rows.filter((row) => row.height < 43.9);
  expect(undersized, `undersized touch targets: ${JSON.stringify(undersized)}`).toEqual([]);
}

export async function runCompactTouchScenario(args: {
  page: Page;
  apiClient: ApiClient;
  workspaceId: string;
  viewport: Viewport;
  capture?: PickerCapture;
}): Promise<void> {
  const { page, apiClient, workspaceId, viewport, capture } = args;
  const { tasksBefore, options } = await openCompactPicker({
    page,
    apiClient,
    workspaceId,
    viewport,
    provider: "github",
  });
  const sheet = page.getByTestId("mobile-repository-sheet-content");
  const list = page.getByTestId("task-repository-picker-results");
  const lastOption = options.last();
  const identity = await optionIdentity(lastOption);
  await expectLastOptionInitiallyHidden(list, lastOption);
  const before = await snapshotControls(page);
  await touchResultsToEnd({ page, list, lastOption });
  await expectResultsViewportFitsRow(list);
  await expectLastOptionUnclippedAndHitTestable(lastOption);
  await expectTabsReachable(page);
  await expectControlsStationary(page, before);
  await expectOnlyResultsScroll(page);
  if (capture) {
    await capture("phone-task-add-compact", {
      caption:
        "The short landscape Add sheet keeps tabs, search, and actions visible while results scroll.",
    });
  }
  await lastOption.tap();
  await expect(sheet).toBeHidden();
  await openMobileManagement(page);
  await expect(page.getByTestId("remote-repo-chip-trigger")).toContainText(identity);
  await expect(page.getByTestId("create-task-dialog")).toBeVisible();
  expect((await apiClient.listTasks(workspaceId)).tasks.length).toBe(tasksBefore);
}

export async function runCompactKeyboardScenario(args: {
  page: Page;
  apiClient: ApiClient;
  workspaceId: string;
  viewport?: Viewport;
}): Promise<void> {
  const { page, apiClient, workspaceId } = args;
  const { tasksBefore, options } = await openCompactPicker({
    page,
    apiClient,
    workspaceId,
    viewport: args.viewport ?? { width: 700, height: 390 },
    provider: "github",
  });
  const list = page.getByTestId("task-repository-picker-results");
  const input = page.getByTestId("task-repository-picker-input");
  const lastOption = options.last();
  await expectLastOptionInitiallyHidden(list, lastOption);
  await input.click();
  await expect(input).toBeFocused();
  const before = await snapshotControls(page);
  const reached = await keyboardReachFinalOption({
    page,
    input,
    options,
    list,
    count: TOTAL_COUNT,
  });
  await expect(reached).toBeFocused();
  await expectResultsViewportFitsRow(list);
  await expectLastOptionUnclippedAndHitTestable(reached);
  await expectTabsReachable(page);
  await expectControlsStationary(page, before);
  await expectOnlyResultsScroll(page);
  await expect(page.getByTestId("create-task-dialog")).toBeVisible();
  expect((await apiClient.listTasks(workspaceId)).tasks.length).toBe(tasksBefore);
}
