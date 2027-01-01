import { WORKBENCH_ENV } from "../../helpers/workbench-mode";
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
import {
  formatRefreshFakeDailyTime,
  formatRefreshFakeTime,
  installFakeRefreshApi,
  type FakeRefreshRef,
} from "../../helpers/chat-card-refresh-fake";
import {
  applyDraft,
  createSoloChat,
  createSoloWorkspace,
  openSoloHome,
  setupSoloAdmin,
  waitForCard,
  type SoloChat,
} from "../../helpers/chat-plugin-solo";
import { setPageFromChat } from "../../helpers/chat-plugin-card-pages";
import type { ChatCardRefresh } from "../../../lib/plugins/chat-card-types";

const ADMIN = {
  email: "card-refresh-browser@demo.dev",
  password: "adminpass123",
  displayName: "Card refresh owner",
};

type BrowserState = {
  backend: BackendContext;
  desktopContext: BrowserContext;
  phoneContext: BrowserContext;
  desktopHome: Page;
  phoneHome: Page;
  desktopPage: Page;
  phonePage: Page;
  workspaceId: string;
  chat: SoloChat;
  refresh: FakeRefreshRef;
};

type Theme = "light" | "dark";
type Surface = "home" | "page";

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

let shared: BrowserState | undefined;

function screenshotDirectory(): string {
  const directory = path.resolve(process.env.KANDEV_E2E_SCREENSHOT_DIR ?? test.info().outputPath());
  fs.mkdirSync(directory, { recursive: true });
  return directory;
}

function cardPanel(page: Page, title: string): Locator {
  return page.getByTestId("chat-card-panel").filter({ hasText: title }).first();
}

async function setTheme(page: Page, theme: Theme): Promise<void> {
  await page.evaluate((requested) => {
    localStorage.setItem("theme", requested);
    document.documentElement.classList.toggle("dark", requested === "dark");
  }, theme);
  await page.evaluate(
    () =>
      new Promise<void>((resolve) => requestAnimationFrame(() => requestAnimationFrame(resolve))),
  );
}

async function prepareState(browser: Browser, backend: BackendContext): Promise<BrowserState> {
  await backend.restart({
    KANDEV_FEATURES_AUTH: "true",
    ...WORKBENCH_ENV,
    KANDEV_DATABASE_PATH: path.join(backend.tmpDir, "card-refresh-browser.db"),
  });
  const desktopContext = await browser.newContext({ viewport: { width: 1440, height: 900 } });
  await desktopContext.addInitScript(() => {
    localStorage.setItem("kandev.onboarding.completed", "true");
    localStorage.setItem("theme", "light");
  });
  await setupSoloAdmin(desktopContext, backend, ADMIN);
  const workspace = await createSoloWorkspace(desktopContext, backend, "Card refresh browser");
  const chat = await createSoloChat(
    desktopContext,
    backend,
    workspace.workspaceId,
    workspace.profileId,
    { recipe: "notes", title: "Daily summary" },
  );
  const desktopHome = await openSoloHome(desktopContext, backend, workspace.workspaceId);
  desktopHome.setDefaultTimeout(5_000);
  desktopHome.setDefaultNavigationTimeout(15_000);
  await applyDraft(desktopHome, backend, chat, "Daily summary", chat.source);
  const summary = cardPanel(desktopHome, "Daily summary");
  const summaryText =
    "Three open tasks: review the launch plan, confirm the release date, and share the notes.";
  await summary.getByRole("textbox", { name: "Notes" }).fill(summaryText);
  await waitForCard(
    desktopContext,
    backend,
    workspace.workspaceId,
    (state) =>
      state.cards?.find((entry) => entry.id === chat.draftId)?.saved?.["notes.text"] ===
      summaryText,
    "the scheduled summary text should be saved",
  );
  await setPageFromChat(desktopHome, backend, chat, true);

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
  const phoneHome = await phoneContext.newPage();
  const desktopPage = await desktopContext.newPage();
  const phonePage = await phoneContext.newPage();
  for (const page of [phoneHome, desktopPage, phonePage]) {
    page.setDefaultTimeout(5_000);
    page.setDefaultNavigationTimeout(15_000);
  }
  await phoneHome.goto(`${backend.frontendUrl}/?workspaceId=${workspace.workspaceId}`);
  await expect(phoneHome.getByTestId("workspace-home")).toBeVisible({ timeout: 30_000 });

  const refresh: FakeRefreshRef = {
    value: {
      everyMinutes: 60,
      nextAt: NEXT_AT,
      running: false,
      paused: false,
    },
  };
  await Promise.all(
    [desktopContext, phoneContext].map((context) =>
      installFakeRefreshApi(context, workspace.workspaceId, chat.draftId, refresh),
    ),
  );
  await desktopHome.reload();
  await phoneHome.reload();
  await expect(cardPanel(desktopHome, "Daily summary")).toBeVisible();
  await expect(phoneHome.getByTestId("workspace-home")).toBeVisible();
  await desktopPage.goto(`${backend.frontendUrl}/pages/${chat.draftId}`);
  await phonePage.goto(`${backend.frontendUrl}/pages/${chat.draftId}`);
  await expect(desktopPage.getByTestId("chat-card-page-frame")).toBeVisible();
  await expect(phonePage.getByTestId("chat-card-page-frame")).toBeVisible();
  return {
    backend,
    desktopContext,
    phoneContext,
    desktopHome,
    phoneHome,
    desktopPage,
    phonePage,
    workspaceId: workspace.workspaceId,
    chat,
    refresh,
  };
}

async function openPhoneHomeCard(page: Page, title: string): Promise<Locator> {
  const full = page.getByTestId("chat-card-full-view");
  if (!(await full.isVisible())) {
    await page.getByTestId("chat-card-row").filter({ hasText: title }).tap();
  }
  await expect(full).toBeVisible();
  const panel = full.getByTestId("chat-card-panel").filter({ hasText: title }).first();
  await expect(panel).toBeVisible();
  return panel;
}

async function capture(
  page: Page,
  target: Locator,
  device: "1440" | "390",
  surface: Surface,
  state: string,
): Promise<void> {
  const directory = screenshotDirectory();
  for (const theme of ["light", "dark"] as const) {
    await setTheme(page, theme);
    await target.scrollIntoViewIfNeeded();
    await target.screenshot({
      path: path.join(directory, `${device}-${theme}-${surface}-${state}.png`),
      animations: "disabled",
      scale: "css",
    });
  }
}

async function captureWindow(page: Page, device: "1440" | "390", name: string): Promise<void> {
  for (const theme of ["light", "dark"] as const) {
    await setTheme(page, theme);
    await page.screenshot({
      path: path.join(screenshotDirectory(), `${device}-${theme}-${name}-window.png`),
      animations: "disabled",
      scale: "css",
    });
  }
}

async function captureOpenMenu(
  page: Page,
  card: Locator,
  device: "1440" | "390",
  surface: Surface,
): Promise<void> {
  for (const theme of ["light", "dark"] as const) {
    await setTheme(page, theme);
    await expect(page.getByRole("menuitem", { name: "Pause updates" })).toHaveCount(0);
    const localTrigger = card.getByRole("button", { name: "Card actions" });
    if (await localTrigger.count()) await localTrigger.click();
    else await page.getByRole("button", { name: "Card actions" }).click();
    await expect(page.getByRole("menuitem", { name: "Pause updates" })).toBeVisible();
    await page.screenshot({
      path: path.join(screenshotDirectory(), `${device}-${theme}-${surface}-menu.png`),
      animations: "disabled",
      scale: "css",
    });
    await page.keyboard.press("Escape");
    await expect(page.getByRole("menuitem", { name: "Pause updates" })).toHaveCount(0);
  }
}

async function expectRefreshMenu(
  page: Page,
  card: Locator,
  toggle: "Pause updates" | "Resume updates" | null,
): Promise<void> {
  const localTrigger = card.getByRole("button", { name: "Card actions" });
  if (await localTrigger.count()) await localTrigger.click();
  else await page.getByRole("button", { name: "Card actions" }).click();
  if (toggle) await expect(page.getByRole("menuitem", { name: toggle })).toBeVisible();
  else {
    await expect(page.getByRole("menuitem", { name: "Pause updates" })).toHaveCount(0);
    await expect(page.getByRole("menuitem", { name: "Resume updates" })).toHaveCount(0);
  }
  await expect(page.getByRole("menuitem", { name: "Stop updates" })).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(page.getByRole("menu")).toHaveCount(0);
}

function refreshMenuToggle(refresh: ChatCardRefresh): "Pause updates" | "Resume updates" | null {
  if (refresh.pauseReason === "chat_gone") return null;
  return refresh.paused ? "Resume updates" : "Pause updates";
}

async function assertFooter(card: Locator, status?: string): Promise<void> {
  const footer = card.getByRole("status");
  if (status) await expect(footer).toContainText(status);
  else await expect(footer).toHaveCount(0);
}

async function captureRefreshState(
  state: BrowserState,
  item: (typeof STATES)[number],
): Promise<void> {
  state.refresh.value = item.refresh;
  await Promise.all([
    state.desktopHome.reload(),
    state.phoneHome.reload(),
    state.desktopPage.reload(),
    state.phonePage.reload(),
  ]);
  await expect(cardPanel(state.desktopHome, "Daily summary")).toBeVisible();
  await expect(state.desktopPage.getByTestId("chat-card-page-frame")).toBeVisible();
  const desktopHomeCard = cardPanel(state.desktopHome, "Daily summary");
  const phoneHomeCard = await openPhoneHomeCard(state.phoneHome, "Daily summary");
  const desktopPageCard = state.desktopPage.getByTestId("chat-card-page-frame");
  const phonePageCard = state.phonePage.getByTestId("chat-card-page-frame");
  const surfaces = [
    [state.desktopHome, desktopHomeCard],
    [state.phoneHome, phoneHomeCard],
    [state.desktopPage, desktopPageCard],
    [state.phonePage, phonePageCard],
  ] as const;
  for (const [, card] of surfaces) await assertFooter(card, item.status);

  if (
    item.refresh &&
    ["scheduled", "paused", "paused-after-failures", "chat-gone"].includes(item.name)
  ) {
    const toggle = refreshMenuToggle(item.refresh);
    for (const [page, card] of surfaces) await expectRefreshMenu(page, card, toggle);
  }

  await capture(state.desktopHome, desktopHomeCard, "1440", "home", item.name);
  await capture(state.phoneHome, phoneHomeCard, "390", "home", item.name);
  await capture(state.desktopPage, desktopPageCard, "1440", "page", item.name);
  await capture(state.phonePage, phonePageCard, "390", "page", item.name);

  if (item.name === "scheduled") {
    await captureOpenMenu(state.desktopHome, desktopHomeCard, "1440", "home");
    await captureOpenMenu(state.phoneHome, phoneHomeCard, "390", "home");
    await captureOpenMenu(state.desktopPage, desktopPageCard, "1440", "page");
    await captureOpenMenu(state.phonePage, phonePageCard, "390", "page");
  }
  if (item.name === "scheduled" || item.name === "no-schedule") {
    await captureWindow(state.desktopHome, "1440", `home-${item.name}`);
    await captureWindow(state.phoneHome, "390", `home-${item.name}`);
    await captureWindow(state.desktopPage, "1440", `page-${item.name}`);
    await captureWindow(state.phonePage, "390", `page-${item.name}`);
  }
}

function requiredState(): BrowserState {
  if (!shared) throw new Error("card refresh browser state was not initialized");
  return shared;
}

test.describe.serial("scheduled card footer", () => {
  test.beforeAll(async ({ browser, backend }) => {
    test.setTimeout(180_000);
    shared = await prepareState(browser, backend);
  });

  test.afterAll(async () => {
    if (!shared) return;
    await shared.desktopContext.close();
    await shared.phoneContext.close();
    await shared.backend.restart();
    shared = undefined;
  });

  test("shows every refresh state on Home and the card page, and handles fake actions", async () => {
    test.setTimeout(180_000);
    const state = requiredState();

    for (const item of STATES) await captureRefreshState(state, item);

    state.refresh.value = {
      everyMinutes: 60,
      nextAt: NEXT_AT,
      running: false,
      paused: false,
    };
    await state.desktopHome.reload();
    const panel = cardPanel(state.desktopHome, "Daily summary");
    await panel.getByRole("button", { name: "Card actions" }).click();
    await state.desktopHome.getByRole("menuitem", { name: "Pause updates" }).click();
    await expect(panel.getByRole("status")).toContainText("Updates paused");
    await panel.getByRole("button", { name: "Resume" }).click();
    await expect(panel.getByRole("status")).toContainText("Updates every 1 h");
    await panel.getByRole("button", { name: "Card actions" }).click();
    await state.desktopHome.getByRole("menuitem", { name: "Stop updates" }).click();
    await expect(panel.getByRole("status")).toHaveCount(0);
    await expect(
      state.phoneHome.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth),
    ).resolves.toBe(true);
  });
});
