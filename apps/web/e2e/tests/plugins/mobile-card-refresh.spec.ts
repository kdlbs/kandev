import { WORKBENCH_ENV } from "../../helpers/workbench-mode";
import fs from "node:fs";
import path from "node:path";
import { devices, expect, type Locator, type Page } from "@playwright/test";
import { backendFixture as test } from "../../fixtures/backend";
import {
  formatRefreshFakeDailyTime,
  formatRefreshFakeTime,
  installFakeRefreshApi,
  type FakeRefreshRef,
} from "../../helpers/chat-card-refresh-fake";
import {
  applyDraft,
  applyDraftForApproval,
  createSoloChat,
  createSoloWorkspace,
  openSoloHome,
  seedSoloTasks,
  setupSoloAdmin,
  waitForCard,
} from "../../helpers/chat-plugin-solo";
import { setPageFromChat } from "../../helpers/chat-plugin-card-pages";
import type { ChatCardRefresh } from "../../../lib/plugins/chat-card-types";

const ADMIN = {
  email: "mobile-card-refresh@demo.dev",
  password: "adminpass123",
  displayName: "Mobile card refresh owner",
};

const FIXTURE_NOW = Date.now();
const NEXT_AT = new Date(FIXTURE_NOW + 60 * 60 * 1000).toISOString();
const UPDATED_AT = new Date(FIXTURE_NOW - 60 * 60 * 1000).toISOString();
const FAILED_NEXT_AT = new Date(FIXTURE_NOW + 30 * 60 * 1000).toISOString();
const DAILY_DATE = new Date(FIXTURE_NOW);
DAILY_DATE.setHours(8, 0, 0, 0);
if (DAILY_DATE.getTime() <= FIXTURE_NOW) DAILY_DATE.setDate(DAILY_DATE.getDate() + 1);
const DAILY_NEXT_AT = DAILY_DATE.toISOString();
const DAILY_UPDATED_AT = new Date(
  DAILY_DATE.getTime() - 24 * 60 * 60 * 1000 + 2 * 60 * 1000,
).toISOString();
const NEXT_TIME = formatRefreshFakeTime(NEXT_AT);
const UPDATED_TIME = formatRefreshFakeTime(UPDATED_AT);
const STATES: Array<{ name: string; refresh?: ChatCardRefresh; status?: string }> = [
  { name: "no-schedule" },
  {
    name: "scheduled",
    refresh: {
      everyMinutes: 120,
      nextAt: NEXT_AT,
      updatedAt: UPDATED_AT,
      running: false,
      paused: false,
    },
    status: `Updates every 2 h · Updated ${UPDATED_TIME}`,
  },
  {
    name: "daily",
    refresh: {
      dailyAt: "08:00",
      timezone: Intl.DateTimeFormat().resolvedOptions().timeZone,
      nextAt: DAILY_NEXT_AT,
      updatedAt: DAILY_UPDATED_AT,
      running: false,
      paused: false,
    },
    status: `Updates daily at ${formatRefreshFakeDailyTime(DAILY_NEXT_AT)} · Updated ${formatRefreshFakeTime(DAILY_UPDATED_AT)}`,
  },
  {
    name: "never-updated",
    refresh: { everyMinutes: 60, nextAt: NEXT_AT, running: false, paused: false },
    status: `Updates every 1 h · First update ${NEXT_TIME}`,
  },
  {
    name: "updating",
    refresh: { everyMinutes: 60, nextAt: NEXT_AT, running: true, paused: false },
    status: "Updating now",
  },
  {
    name: "paused",
    refresh: {
      everyMinutes: 60,
      nextAt: NEXT_AT,
      running: false,
      paused: true,
      pauseReason: "user",
    },
    status: "Updates paused",
  },
  {
    name: "failed",
    refresh: {
      everyMinutes: 60,
      nextAt: FAILED_NEXT_AT,
      running: false,
      paused: false,
      error: "send",
    },
    status: `Last update failed · Next try ${formatRefreshFakeTime(FAILED_NEXT_AT)}`,
  },
  {
    name: "paused-after-failures",
    refresh: {
      everyMinutes: 60,
      nextAt: NEXT_AT,
      running: false,
      paused: true,
      pauseReason: "failures",
    },
    status: "Paused after 3 failed updates",
  },
  {
    name: "chat-gone",
    refresh: {
      everyMinutes: 60,
      nextAt: NEXT_AT,
      running: false,
      paused: true,
      pauseReason: "chat_gone",
    },
    status: "The chat that updated this card is gone. Ask a chat to set it up again.",
  },
];

function screenshotDirectory(): string {
  const directory = path.resolve(process.env.KANDEV_E2E_SCREENSHOT_DIR ?? test.info().outputPath());
  fs.mkdirSync(directory, { recursive: true });
  return directory;
}

async function setTheme(page: Page, theme: "light" | "dark"): Promise<void> {
  await page.evaluate((requested) => {
    localStorage.setItem("theme", requested);
    document.documentElement.classList.toggle("dark", requested === "dark");
  }, theme);
  await page.evaluate(
    () =>
      new Promise<void>((resolve) => requestAnimationFrame(() => requestAnimationFrame(resolve))),
  );
}

async function openHomeCard(page: Page, title: string): Promise<Locator> {
  const full = page.getByTestId("chat-card-full-view");
  if (await full.isVisible()) {
    const current = full.getByTestId("chat-card-panel").filter({ hasText: title }).first();
    if (await current.isVisible()) return current;
    await full.getByRole("button", { name: "Back", exact: true }).tap();
  }
  await page.getByTestId("chat-card-row").filter({ hasText: title }).tap();
  await expect(full).toBeVisible();
  const card = full.getByTestId("chat-card-panel").filter({ hasText: title }).first();
  await expect(card).toBeVisible();
  return card;
}

async function capture(
  page: Page,
  target: Locator,
  surface: "home" | "page",
  state: string,
): Promise<void> {
  for (const theme of ["light", "dark"] as const) {
    await setTheme(page, theme);
    await target.scrollIntoViewIfNeeded();
    await target.screenshot({
      path: path.join(screenshotDirectory(), `390-${theme}-${surface}-${state}.png`),
      animations: "disabled",
      scale: "css",
    });
  }
}

async function captureWindow(page: Page, name: string): Promise<void> {
  for (const theme of ["light", "dark"] as const) {
    await setTheme(page, theme);
    await page.screenshot({
      path: path.join(screenshotDirectory(), `390-${theme}-${name}-window.png`),
      animations: "disabled",
      scale: "css",
    });
  }
}

async function captureOpenMenu(page: Page, card: Locator, surface: "home" | "page"): Promise<void> {
  for (const theme of ["light", "dark"] as const) {
    await setTheme(page, theme);
    await expect(page.getByRole("menuitem", { name: "Pause updates" })).toHaveCount(0);
    const localTrigger = card.getByRole("button", { name: "Card actions" });
    if (await localTrigger.count()) await localTrigger.tap();
    else await page.getByRole("button", { name: "Card actions" }).tap();
    await expect(page.getByRole("menuitem", { name: "Pause updates" })).toBeVisible();
    await page.screenshot({
      path: path.join(screenshotDirectory(), `390-${theme}-${surface}-menu.png`),
      animations: "disabled",
      scale: "css",
    });
    await page.keyboard.press("Escape");
    await expect(page.getByRole("menuitem", { name: "Pause updates" })).toHaveCount(0);
  }
}

async function expectTouchHeight(control: Locator, label: string): Promise<number> {
  const height = () => control.evaluate((element) => element.getBoundingClientRect().height);
  await expect
    .poll(height, { message: `${label} should have a 44px touch target` })
    .toBeGreaterThanOrEqual(44);
  return height();
}

function refreshMenuToggle(refresh: ChatCardRefresh): "Pause updates" | "Resume updates" | null {
  if (refresh.pauseReason === "chat_gone") return null;
  return refresh.paused ? "Resume updates" : "Pause updates";
}

async function assertMobileRefreshMenu(
  page: Page,
  card: Locator,
  refresh: ChatCardRefresh,
): Promise<void> {
  const localTrigger = card.getByRole("button", { name: "Card actions" });
  if (await localTrigger.count()) await localTrigger.tap();
  else await page.getByRole("button", { name: "Card actions" }).tap();
  const toggle = refreshMenuToggle(refresh);
  if (toggle) {
    const toggleItem = page.getByRole("menuitem", { name: toggle });
    await expect(toggleItem).toBeVisible();
    await expectTouchHeight(toggleItem, toggle);
  } else {
    await expect(page.getByRole("menuitem", { name: "Pause updates" })).toHaveCount(0);
    await expect(page.getByRole("menuitem", { name: "Resume updates" })).toHaveCount(0);
  }
  const stop = page.getByRole("menuitem", { name: "Stop updates" });
  await expect(stop).toBeVisible();
  await expectTouchHeight(stop, "Stop updates");
  await page.keyboard.press("Escape");
  await expect(page.getByRole("menu")).toHaveCount(0);
}

async function captureMobileRefreshState(
  page: Page,
  cardPage: Page,
  refresh: FakeRefreshRef,
  item: (typeof STATES)[number],
): Promise<void> {
  refresh.value = item.refresh;
  await page.reload();
  await cardPage.reload();
  await expect(page.getByTestId("workspace-home")).toBeVisible();
  await expect(cardPage.getByTestId("chat-card-page-frame")).toBeVisible();
  const homeCard = await openHomeCard(page, "Daily summary");
  const pageCard = cardPage.getByTestId("chat-card-page-frame");
  for (const card of [homeCard, pageCard]) {
    if (item.status) await expect(card.getByRole("status")).toContainText(item.status);
    else await expect(card.getByRole("status")).toHaveCount(0);
  }
  if (item.refresh) {
    await assertMobileRefreshMenu(page, homeCard, item.refresh);
    await assertMobileRefreshMenu(cardPage, pageCard, item.refresh);
    if (item.refresh.paused && item.refresh.pauseReason !== "chat_gone") {
      const resume = homeCard.getByRole("button", { name: "Resume" });
      await expect(resume).toBeVisible();
      await expectTouchHeight(resume, "inline Resume");
    } else await expect(homeCard.getByRole("button", { name: "Resume" })).toHaveCount(0);
  }

  await capture(page, homeCard, "home", item.name);
  await capture(cardPage, pageCard, "page", item.name);
  if (item.name === "scheduled") {
    await captureOpenMenu(page, homeCard, "home");
    await captureOpenMenu(cardPage, pageCard, "page");
  }
  if (item.name === "scheduled" || item.name === "no-schedule") {
    await captureWindow(page, `home-${item.name}`);
    await captureWindow(cardPage, `page-${item.name}`);
  }
}

test.describe.serial("mobile scheduled card footer", () => {
  test.beforeAll(async ({ backend }) => {
    await backend.restart({
      KANDEV_FEATURES_AUTH: "true",
      ...WORKBENCH_ENV,
      KANDEV_DATABASE_PATH: path.join(backend.tmpDir, "mobile-card-refresh-browser.db"),
    });
  });

  test.afterAll(async ({ backend }) => {
    await backend.restart();
  });

  test("captures every footer state and checks real phone touch targets", async ({
    backend,
    browser,
  }) => {
    test.setTimeout(180_000);
    const setupContext = await browser.newContext({ viewport: { width: 1440, height: 900 } });
    await setupContext.addInitScript(() => {
      localStorage.setItem("kandev.onboarding.completed", "true");
      localStorage.setItem("theme", "light");
    });
    await setupSoloAdmin(setupContext, backend, ADMIN);
    const workspace = await createSoloWorkspace(setupContext, backend, "Mobile card refresh");
    await seedSoloTasks(setupContext, backend, workspace.workspaceId, ["Touch target task"]);
    const summary = await createSoloChat(
      setupContext,
      backend,
      workspace.workspaceId,
      workspace.profileId,
      { recipe: "notes", title: "Daily summary" },
    );
    const setupPage = await openSoloHome(setupContext, backend, workspace.workspaceId);
    await applyDraft(setupPage, backend, summary, "Daily summary", summary.source);
    const summaryText =
      "Three open tasks: review the launch plan, confirm the release date, and share the notes.";
    const summaryCard = setupPage
      .getByTestId("chat-card-panel")
      .filter({ hasText: "Daily summary" })
      .first();
    await summaryCard.getByRole("textbox", { name: "Notes" }).fill(summaryText);
    await waitForCard(
      setupContext,
      backend,
      workspace.workspaceId,
      (state) =>
        state.cards?.find((entry) => entry.id === summary.draftId)?.saved?.["notes.text"] ===
        summaryText,
      "the scheduled summary text should be saved",
    );
    const board = await createSoloChat(
      setupContext,
      backend,
      workspace.workspaceId,
      workspace.profileId,
      { recipe: "board", title: "Task board" },
    );
    await applyDraftForApproval(setupPage, backend, board, "Task board", board.source);
    const boardCard = setupPage
      .getByTestId("chat-card-panel")
      .filter({ hasText: "Task board" })
      .first();
    await boardCard.getByRole("button", { name: "Allow", exact: true }).click();
    await waitForCard(
      setupContext,
      backend,
      workspace.workspaceId,
      (state) => Boolean(state.cards?.find((entry) => entry.id === board.draftId)?.card),
      "task board should become live after Allow",
    );
    await setPageFromChat(setupPage, backend, summary, true);

    const context = await browser.newContext({
      ...devices["Pixel 5"],
      viewport: { width: 390, height: 844 },
      storageState: await setupContext.storageState(),
    });
    await context.addInitScript(() => {
      localStorage.setItem("kandev.onboarding.completed", "true");
      localStorage.setItem("theme", "light");
    });
    const page = await context.newPage();
    await page.goto(`${backend.frontendUrl}/?workspaceId=${workspace.workspaceId}`);
    await expect(page.getByTestId("workspace-home")).toBeVisible({ timeout: 30_000 });
    await setupContext.close();

    const refresh: FakeRefreshRef = {
      value: { everyMinutes: 60, nextAt: NEXT_AT, running: false, paused: false },
    };
    await installFakeRefreshApi(context, workspace.workspaceId, summary.draftId, refresh);
    await page.reload();
    await expect(page.getByTestId("workspace-home")).toBeVisible();
    const cardPage = await context.newPage();
    await cardPage.setViewportSize({ width: 390, height: 844 });
    await cardPage.goto(`${backend.frontendUrl}/pages/${summary.draftId}`);
    await expect(cardPage.getByTestId("chat-card-page-frame")).toBeVisible();

    for (const item of STATES) await captureMobileRefreshState(page, cardPage, refresh, item);

    refresh.value = undefined;
    await page.reload();
    const taskBoardRow = page.getByTestId("chat-card-row").filter({ hasText: "Task board" });
    await taskBoardRow.tap();
    const liveBoard = await openHomeCard(page, "Task board");
    const addTask = liveBoard.getByRole("button", { name: "Add task", exact: true });
    const nextStep = liveBoard.getByRole("button", { name: "Next step", exact: true }).first();
    const addHeight = await expectTouchHeight(addTask, "Add task");
    const nextHeight = await expectTouchHeight(nextStep, "Next step");
    console.info(
      `Mobile task board touch targets: Add task=${addHeight}px, Next step=${nextHeight}px`,
    );
    await context.close();
  });
});
