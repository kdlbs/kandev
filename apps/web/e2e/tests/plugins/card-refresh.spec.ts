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
  applyDraft,
  createSoloChat,
  createSoloWorkspace,
  openSoloHome,
  setupSoloAdmin,
  type SoloChat,
} from "../../helpers/chat-plugin-solo";
import { setPageFromChat } from "../../helpers/chat-plugin-card-pages";
import type { ChatCardRefresh, ChatCardState } from "../../../lib/plugins/chat-card-types";

const ADMIN = {
  email: "card-refresh-browser@demo.dev",
  password: "adminpass123",
  displayName: "Card refresh owner",
};

type RefreshRef = { value: ChatCardRefresh | undefined };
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
  refresh: RefreshRef;
};

type Theme = "light" | "dark";
type Surface = "home" | "page";

const NEXT_AT = "2027-01-02T09:30:00Z";
const STATES: Array<{ name: string; refresh: ChatCardRefresh; status?: string }> = [
  {
    name: "scheduled",
    refresh: {
      everyMinutes: 60,
      nextAt: NEXT_AT,
      updatedAt: "2027-01-02T08:30:00Z",
      running: false,
      paused: false,
    },
  },
  {
    name: "never-updated",
    refresh: { everyMinutes: 60, nextAt: NEXT_AT, running: false, paused: false },
    status: "Not updated yet",
  },
  {
    name: "updating",
    refresh: { everyMinutes: 60, nextAt: NEXT_AT, running: true, paused: false },
    status: "Updating",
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
    status: "Paused",
  },
  {
    name: "failed",
    refresh: {
      everyMinutes: 60,
      nextAt: NEXT_AT,
      running: false,
      paused: false,
      error: "send",
    },
    status: "Last update failed",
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
    status: "The chat that updates this card is gone. Ask a chat to set it again.",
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

async function installFakeRefreshApi(
  context: BrowserContext,
  backend: BackendContext,
  workspaceId: string,
  cardId: string,
  refresh: RefreshRef,
): Promise<void> {
  let latest: ChatCardState | undefined;
  const setRefresh = (state: ChatCardState, value: ChatCardRefresh | undefined): void => {
    const entry = state.cards?.find((candidate) => candidate.id === cardId);
    if (!entry) throw new Error(`card ${cardId} missing from fake API response`);
    if (value) entry.refresh = value;
    else delete entry.refresh;
  };

  await context.route("**/api/plugins/chat-card/v1/state**", async (route) => {
    const response = await route.fetch();
    if (!response.ok()) {
      await route.fulfill({ response });
      return;
    }
    const body = (await response.json()) as { value: ChatCardState };
    setRefresh(body.value, refresh.value);
    latest = structuredClone(body.value);
    await route.fulfill({ response, json: body });
  });

  await context.route("**/api/plugins/chat-card/v1/refresh", async (route) => {
    const request = route.request().postDataJSON() as {
      workspaceId: string;
      id: string;
      action: "pause" | "resume" | "stop";
    };
    expect(request).toMatchObject({ workspaceId, id: cardId });
    if (!latest) throw new Error("refresh request arrived before card state was read");

    if (request.action === "pause" && refresh.value) {
      refresh.value = { ...refresh.value, paused: true, pauseReason: "user" };
    } else if (request.action === "resume" && refresh.value) {
      const { pauseReason: _pauseReason, ...resumed } = refresh.value;
      refresh.value = { ...resumed, paused: false };
    } else if (request.action === "stop") {
      refresh.value = undefined;
    }

    const state = structuredClone(latest);
    setRefresh(state, refresh.value);
    latest = structuredClone(state);
    await route.fulfill({ status: 200, json: { value: state } });
  });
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
    { recipe: "todo", title: "Daily to-dos" },
  );
  const desktopHome = await openSoloHome(desktopContext, backend, workspace.workspaceId);
  desktopHome.setDefaultTimeout(5_000);
  desktopHome.setDefaultNavigationTimeout(15_000);
  await applyDraft(desktopHome, backend, chat, "Daily to-dos", chat.source);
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

  const refresh: RefreshRef = {
    value: {
      everyMinutes: 60,
      nextAt: NEXT_AT,
      running: false,
      paused: false,
    },
  };
  await Promise.all(
    [desktopContext, phoneContext].map((context) =>
      installFakeRefreshApi(context, backend, workspace.workspaceId, chat.draftId, refresh),
    ),
  );
  await desktopHome.reload();
  await phoneHome.reload();
  await expect(cardPanel(desktopHome, "Daily to-dos")).toBeVisible();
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

    for (const item of STATES) {
      state.refresh.value = item.refresh;
      await state.desktopHome.reload();
      await state.phoneHome.reload();
      await state.desktopPage.reload();
      await state.phonePage.reload();
      await expect(cardPanel(state.desktopHome, "Daily to-dos")).toBeVisible();
      await expect(state.desktopPage.getByTestId("chat-card-page-frame")).toBeVisible();
      const desktopHomeCard = cardPanel(state.desktopHome, "Daily to-dos");
      const phoneHomeCard = await openPhoneHomeCard(state.phoneHome, "Daily to-dos");
      const desktopPageCard = state.desktopPage.getByTestId("chat-card-page-frame");
      const phonePageCard = state.phonePage.getByTestId("chat-card-page-frame");
      for (const card of [desktopHomeCard, phoneHomeCard, desktopPageCard, phonePageCard]) {
        if (item.status) await expect(card.getByText(item.status, { exact: true })).toBeVisible();
        await expect(card.getByRole("button", { name: "Stop updates" })).toBeVisible();
      }

      await capture(state.desktopHome, desktopHomeCard, "1440", "home", item.name);
      await capture(state.phoneHome, phoneHomeCard, "390", "home", item.name);
      await capture(state.desktopPage, desktopPageCard, "1440", "page", item.name);
      await capture(state.phonePage, phonePageCard, "390", "page", item.name);
    }

    state.refresh.value = STATES[0].refresh;
    await state.desktopHome.reload();
    const panel = cardPanel(state.desktopHome, "Daily to-dos");
    await expect(panel.getByRole("button", { name: "Pause" })).toBeEnabled();
    await panel.getByRole("button", { name: "Pause" }).click();
    await expect(panel.getByText("Paused", { exact: true })).toBeVisible();
    await panel.getByRole("button", { name: "Resume" }).click();
    await expect(panel.getByRole("button", { name: "Pause" })).toBeVisible();
    await panel.getByRole("button", { name: "Stop updates" }).click();
    await expect(panel.getByRole("button", { name: "Stop updates" })).toHaveCount(0);
    await expect(
      state.phoneHome.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth),
    ).resolves.toBe(true);
  });
});
