import fs from "node:fs";
import path from "node:path";
import {
  expect,
  type Browser,
  type BrowserContext,
  type Locator,
  type Page,
} from "@playwright/test";
import { backendFixture as test } from "../../fixtures/backend";
import type { BackendContext } from "../../fixtures/backend";
import { WORKBENCH_ENV } from "../../helpers/workbench-mode";
import {
  applyDraftForApproval,
  createSoloChat,
  createSoloWorkspace,
  getCardState,
  openSoloHome,
  seedSoloTasks,
  setupSoloAdmin,
  waitForCard,
  type SoloChat,
  type SoloTasks,
} from "../../helpers/chat-plugin-solo";
import { setPageFromChat } from "../../helpers/chat-plugin-card-pages";

const ADMIN = {
  email: "card-larger-browser@demo.dev",
  password: "adminpass123",
  displayName: "Card Larger Owner",
};
const TITLE = "Task board";
const TASK_TITLES = [
  "Review the release notes",
  "Update the onboarding guide",
  "Check the deployment plan",
  "Confirm the support handoff",
  "Review the accessibility fixes",
  "Prepare the weekly report",
];

type CardLargerState = {
  backend: BackendContext;
  desktopContext: BrowserContext;
  phoneContext: BrowserContext;
  desktopPage: Page;
  phonePage: Page;
  workspaceId: string;
  workflow: SoloTasks;
  board: SoloChat;
};

let shared: CardLargerState | undefined;

async function newBrowserState(
  browser: Browser,
  backend: BackendContext,
): Promise<CardLargerState> {
  await backend.restart({
    KANDEV_FEATURES_AUTH: "true",
    ...WORKBENCH_ENV,
    KANDEV_DATABASE_PATH: path.join(backend.tmpDir, "card-larger-browser.db"),
  });
  const desktopContext = await browser.newContext({ viewport: { width: 1440, height: 900 } });
  await desktopContext.addInitScript(() => {
    localStorage.setItem("kandev.onboarding.completed", "true");
    localStorage.setItem("theme", "light");
  });
  await setupSoloAdmin(desktopContext, backend, ADMIN);
  const workspace = await createSoloWorkspace(desktopContext, backend, "Card larger browser");
  const workflow = await seedSoloTasks(desktopContext, backend, workspace.workspaceId, []);
  const backlog = workflow.steps.find((step) => step.name === "Backlog");
  if (backlog) {
    const updated = await desktopContext.request.put(
      `${backend.baseUrl}/api/v1/workflow/steps/${backlog.id}`,
      { data: { id: backlog.id, is_start_step: true } },
    );
    expect(updated.ok(), await updated.text()).toBeTruthy();
  }
  const board = await createSoloChat(
    desktopContext,
    backend,
    workspace.workspaceId,
    workspace.profileId,
    { recipe: "board", title: TITLE },
  );
  const desktopPage = await openSoloHome(desktopContext, backend, workspace.workspaceId);
  desktopPage.setDefaultTimeout(5_000);
  const phoneContext = await browser.newContext({
    viewport: { width: 390, height: 844 },
    deviceScaleFactor: 2,
    isMobile: true,
    hasTouch: true,
    storageState: await desktopContext.storageState(),
  });
  await phoneContext.addInitScript(() => {
    localStorage.setItem("kandev.onboarding.completed", "true");
    localStorage.setItem("theme", "light");
  });
  const phonePage = await phoneContext.newPage();
  await phonePage.goto(`${backend.frontendUrl}/?workspaceId=${workspace.workspaceId}`);
  await expect(phonePage.getByTestId("workspace-home")).toBeVisible({ timeout: 30_000 });
  phonePage.setDefaultTimeout(5_000);
  await applyDraftForApproval(desktopPage, backend, board, TITLE, board.source);
  const desktopPanel = cardPanel(desktopPage, TITLE);
  await desktopPanel.getByRole("button", { name: "Allow", exact: true }).click();
  await waitForCard(
    desktopContext,
    backend,
    workspace.workspaceId,
    (state) => {
      const card = state.cards?.find((entry) => entry.id === board.draftId);
      return Boolean(card?.card && !card.pending);
    },
    "task board should become live after Allow",
  );
  return {
    backend,
    desktopContext,
    phoneContext,
    desktopPage,
    phonePage,
    workspaceId: workspace.workspaceId,
    workflow,
    board,
  };
}

function cardPanel(page: Page, title: string): Locator {
  return page.getByTestId("chat-card-panel").filter({ hasText: title }).first();
}

async function setTheme(page: Page, theme: "light" | "dark"): Promise<void> {
  await page.evaluate((requested) => {
    localStorage.setItem("theme", requested);
    document.documentElement.classList.toggle("dark", requested === "dark");
  }, theme);
  await page.waitForFunction(
    (requested) => document.documentElement.classList.contains("dark") === (requested === "dark"),
    theme,
  );
  await page.evaluate(
    () =>
      new Promise<void>((resolve) => requestAnimationFrame(() => requestAnimationFrame(resolve))),
  );
}

async function capture(page: Page, name: string, theme: "light" | "dark"): Promise<void> {
  const directory = process.env.KANDEV_E2E_SCREENSHOT_DIR ?? test.info().outputPath();
  fs.mkdirSync(directory, { recursive: true });
  await setTheme(page, theme);
  const width = page.viewportSize()?.width ?? 1440;
  await page.screenshot({
    path: path.join(directory, `${width}-${theme}-${name}.png`),
    animations: "disabled",
    scale: "css",
  });
}

async function addBoardTasks(state: CardLargerState): Promise<void> {
  const steps = state.workflow.steps.filter((step) => step.name !== "Done");
  for (const [index, title] of TASK_TITLES.entries()) {
    const step = steps[index % steps.length];
    if (!step) throw new Error("task workflow has no open steps");
    const response = await state.desktopContext.request.post(
      `${state.backend.baseUrl}/api/v1/tasks`,
      {
        data: {
          workspace_id: state.workspaceId,
          title,
          workflow_id: state.workflow.workflowId,
          workflow_step_id: step.id,
        },
      },
    );
    expect(response.ok(), await response.text()).toBeTruthy();
  }
}

async function verifyDialogGeometry(dialog: Locator): Promise<void> {
  // Wait for the dialog open zoom/fade animation to finish before measuring boxes.
  await dialog.evaluate((element) =>
    Promise.allSettled(
      element.getAnimations({ subtree: true }).map((animation) => animation.finished),
    ),
  );
  const frame = dialog.getByTestId("tasks-frame-scroll");
  const styles = await frame.evaluate((element) => {
    const style = getComputedStyle(element);
    return { maxHeight: style.maxHeight, overflowY: style.overflowY };
  });
  expect(styles).toEqual({ maxHeight: "none", overflowY: "visible" });
  const frameBox = await frame.boundingBox();
  expect(frameBox).not.toBeNull();
  const columns = frame.locator("section");
  expect(await columns.count()).toBeGreaterThan(1);
  for (let index = 0; index < (await columns.count()); index += 1) {
    const columnBox = await columns.nth(index).boundingBox();
    expect(columnBox).not.toBeNull();
    expect(columnBox!.x).toBeGreaterThanOrEqual(frameBox!.x - 1);
    expect(columnBox!.x + columnBox!.width).toBeLessThanOrEqual(frameBox!.x + frameBox!.width + 1);
  }
}

test.describe.serial("larger task card views", () => {
  test.beforeAll(async ({ browser, backend }) => {
    test.setTimeout(180_000);
    shared = await newBrowserState(browser, backend);
  });

  test.afterAll(async () => {
    if (!shared) return;
    await shared.desktopContext.close();
    await shared.phoneContext.close();
    await shared.backend.restart();
    shared = undefined;
  });

  test("fits task columns in the dialog and keeps the card page full width", async () => {
    test.setTimeout(180_000);
    const state = shared;
    expect(state).toBeTruthy();
    const current = await getCardState(state!.desktopContext, state!.backend, state!.workspaceId);
    expect(current.cards?.find((entry) => entry.id === state!.board.draftId)?.card?.data).toBe(
      "tasks tasks.write",
    );

    const desktopPanel = cardPanel(state!.desktopPage, TITLE);
    await expect(desktopPanel.getByText("No open tasks", { exact: true })).toBeVisible();
    await capture(state!.desktopPage, "empty-board", "light");
    await capture(state!.desktopPage, "empty-board", "dark");

    const phoneRow = state!.phonePage.getByTestId("chat-card-row").filter({ hasText: TITLE });
    await expect(phoneRow).toBeVisible();
    await phoneRow.tap();
    const phoneFullView = state!.phonePage.getByTestId("chat-card-full-view");
    const phonePanel = cardPanel(phoneFullView, TITLE);
    await expect(phonePanel.getByText("No open tasks", { exact: true })).toBeVisible();
    await expect(phonePanel.getByRole("button", { name: "Open larger" })).toHaveCount(0);
    await capture(state!.phonePage, "empty-board", "light");
    await capture(state!.phonePage, "empty-board", "dark");

    await addBoardTasks(state!);
    for (const title of TASK_TITLES) {
      await expect(desktopPanel.getByText(title, { exact: true })).toBeVisible();
    }
    await expect(desktopPanel.getByRole("button", { name: "Open larger" })).toBeVisible();
    await desktopPanel.getByRole("button", { name: "Open larger" }).click();
    const dialog = state!.desktopPage.getByTestId("chat-card-expand-dialog");
    await expect(dialog).toBeVisible();
    await verifyDialogGeometry(dialog);
    await capture(state!.desktopPage, "dialog", "light");
    await capture(state!.desktopPage, "dialog", "dark");
    await dialog.getByRole("button", { name: "Close" }).click();

    await setPageFromChat(state!.desktopPage, state!.backend, state!.board, true);
    const desktopPage = await state!.desktopContext.newPage();
    await desktopPage.setViewportSize({ width: 1440, height: 900 });
    await desktopPage.goto(`${state!.backend.frontendUrl}/pages/${state!.board.draftId}`);
    const desktopFrame = desktopPage.getByTestId("chat-card-page-frame");
    await expect(desktopFrame).toHaveClass(/max-w-none/);
    await expect(desktopPage.getByText(TASK_TITLES[0]!, { exact: true })).toBeVisible();
    await capture(desktopPage, "page", "light");
    await capture(desktopPage, "page", "dark");

    const phonePage = await state!.phoneContext.newPage();
    await phonePage.goto(`${state!.backend.frontendUrl}/pages/${state!.board.draftId}`);
    const phonePageFrame = phonePage.getByTestId("chat-card-page-frame");
    await expect(phonePageFrame).toHaveClass(/max-w-none/);
    await expect(phonePage.getByText(TASK_TITLES[0]!, { exact: true })).toBeVisible();
    await expect
      .poll(() => phonePage.evaluate(() => document.documentElement.scrollWidth <= innerWidth))
      .toBe(true);
    await capture(phonePage, "page", "light");
    await capture(phonePage, "page", "dark");
    await desktopPage.close();
    await phonePage.close();
  });
});
