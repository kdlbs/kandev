import fs from "node:fs";
import path from "node:path";
import { expect, type Locator, type Page } from "@playwright/test";
import type { BackendContext } from "../fixtures/backend";
import { getCardState, sendAgentCommand, waitForCard, type SoloChat } from "./chat-plugin-solo";

const SCREENSHOT_DIR = "/root/.cache/kdev-control/runs/workbench/page-view/real";

async function traceCaptureStep<T>(label: string, action: () => Promise<T>): Promise<T> {
  console.info(`[card-page-capture] before ${label}`);
  try {
    const result = await action();
    console.info(`[card-page-capture] after ${label}`);
    return result;
  } catch (error) {
    console.info(`[card-page-capture] failed ${label}`);
    throw error;
  }
}

export function homeCard(page: Page, title: string) {
  return page.getByTestId("chat-card-panel").filter({ hasText: title }).first();
}

export async function setPageFromChat(
  page: Page,
  backend: BackendContext,
  chat: SoloChat,
  enabled: boolean,
): Promise<void> {
  const beforeUrl = page.url();
  const state = await getCardState(page.context(), backend, chat.workspaceId);
  const entry = state.cards?.find((card) => card.id === chat.draftId);
  if (!entry) throw new Error(`card ${chat.draftId} is missing from its journal`);
  if (Boolean(entry.page) === enabled) return;
  await sendAgentCommand(page, backend, chat, "set_home_card_page_kandev", {
    requestId: `e2e-page-${crypto.randomUUID()}`,
    id: chat.draftId,
    baseSelection: entry.revision,
    page: enabled,
  });
  await waitForCard(
    page.context(),
    backend,
    chat.workspaceId,
    (next) => {
      const current = next.cards?.find((card) => card.id === chat.draftId);
      return Boolean(current && Boolean(current.page) === enabled);
    },
    `card page should become ${enabled ? "available" : "removed"}`,
  );
  expect(page.url()).toBe(beforeUrl);
}

async function openHomeMenu(page: Page, title: string, phone: boolean): Promise<void> {
  const card = homeCard(page, title);
  const row = page.getByTestId("chat-card-row").filter({ hasText: title });
  const compact = phone || (page.viewportSize()?.width ?? 1440) <= 1280;
  if (compact) {
    await traceCaptureStep("wait for live compact Home card", () => expect(row).toBeVisible());
  } else {
    await traceCaptureStep("wait for live Home card", async () => {
      await expect(row).toHaveCount(0);
      await expect(card).toBeVisible();
      await expect(card.getByText("Offline", { exact: true })).toHaveCount(0, { timeout: 30_000 });
    });
  }
  if (compact) {
    await traceCaptureStep("open compact Home card full view", async () => {
      if (phone) await row.tap();
      else await row.click();
      await expect(page.getByTestId("chat-card-full-view")).toBeVisible();
      const actions = page
        .getByTestId("chat-card-full-view")
        .getByRole("button", { name: "Card actions" });
      if (phone) await actions.tap();
      else await actions.click();
    });
  } else {
    await traceCaptureStep("open desktop Home card menu", () =>
      card.getByRole("button", { name: "Card actions" }).click(),
    );
  }
  await traceCaptureStep("wait for enabled card menu", async () => {
    await expect(page.getByRole("menu")).toBeVisible();
    await expect(page.getByRole("menuitem", { name: "Open as page" })).toBeEnabled();
  });
}

async function openPageSidebar(page: Page, cardId: string, phone: boolean): Promise<void> {
  const sidebar = phone ? page.getByTestId("app-nav-sheet") : page.getByTestId("app-sidebar");
  if (phone) await page.getByTestId("app-nav-trigger").tap();
  await expect(sidebar).toBeVisible();
  const canvases = sidebar.getByRole("button", { name: "Canvases", exact: true });
  await expect(canvases).toBeVisible();
  if ((await canvases.getAttribute("aria-expanded")) !== "true") {
    if (phone) await canvases.tap();
    else await canvases.click();
  }
  const item = sidebar.getByTestId(`${phone ? "mobile-" : ""}plugin-nav-item-${cardId}`);
  await expect(item).toBeVisible();
  const canvasesPrecedesPage = await canvases.evaluate(
    (element, target) =>
      Boolean(element.compareDocumentPosition(target as Node) & Node.DOCUMENT_POSITION_FOLLOWING),
    await item.elementHandle(),
  );
  expect(canvasesPrecedesPage).toBe(true);
  await item.scrollIntoViewIfNeeded();
  await expect(canvases).toBeVisible();
}

async function save(page: Page, filename: string): Promise<void> {
  await traceCaptureStep(`save ${filename}`, async () => {
    fs.mkdirSync(SCREENSHOT_DIR, { recursive: true });
    await page.screenshot({ path: path.join(SCREENSHOT_DIR, filename), animations: "disabled" });
  });
}

async function waitForCenteredPageMessage(page: Page): Promise<void> {
  await expect
    .poll(async () => {
      const content = await page.getByTestId("chat-card-page-content").boundingBox();
      const message = await page.getByTestId("chat-card-page-message").boundingBox();
      if (!content || !message) return Number.POSITIVE_INFINITY;
      const contentCenter = content.y + content.height / 2;
      const messageCenter = message.y + message.height / 2;
      return Math.abs(contentCenter - messageCenter);
    })
    .toBeLessThan(2);
}

type ScreenshotTheme = "light" | "dark";

async function setTheme(page: Page, theme: ScreenshotTheme): Promise<void> {
  await traceCaptureStep(`set ${theme} theme`, async () => {
    const wantsDark = theme === "dark";
    const isPhone = (page.viewportSize()?.width ?? 1024) <= 600;
    const isDark = await page.evaluate(() => document.documentElement.classList.contains("dark"));
    if (isDark !== wantsDark) {
      const targetLabel = wantsDark ? "Switch to Dark Mode" : "Switch to Light Mode";
      if (isPhone) {
        await page.getByTestId("app-nav-trigger").tap();
        const toggle = page.getByTestId("app-nav-sheet").getByRole("button", {
          name: targetLabel,
          exact: true,
        });
        await expect(toggle).toBeVisible();
        await toggle.tap();
        await page.keyboard.press("Escape");
      } else {
        const toggle = page.getByRole("button", { name: targetLabel, exact: true });
        await expect(toggle).toBeVisible();
        await toggle.click();
      }
    }
    await page.waitForFunction(
      (requestedTheme) =>
        document.documentElement.classList.contains("dark") === (requestedTheme === "dark"),
      theme,
    );
    await page.evaluate(
      () =>
        new Promise<void>((resolve) => requestAnimationFrame(() => requestAnimationFrame(resolve))),
    );
    await page.waitForFunction(
      (requestedTheme) =>
        document.documentElement.classList.contains("dark") === (requestedTheme === "dark"),
      theme,
    );
  });
}

async function activate(page: Page, locator: Locator, phone: boolean) {
  if (phone) await locator.tap();
  else await locator.click();
}

async function openPageFromHome(page: Page, cardId: string, phone: boolean): Promise<void> {
  const openAsPage = page.getByRole("menuitem", { name: "Open as page" });
  await traceCaptureStep("open card as page", async () => {
    await expect(openAsPage).toBeVisible();
    if (phone) await openAsPage.tap();
    else await openAsPage.click();
    await expect(page).toHaveURL(new RegExp(`/pages/${cardId}$`));
    await expect(page.getByText("Write launch notes", { exact: true })).toBeVisible();
  });
}

async function openPageSidebarEntry(page: Page, cardId: string, phone: boolean): Promise<void> {
  await traceCaptureStep("open sidebar page entry", async () => {
    await page.goBack();
    await expect(page.getByTestId("workspace-home")).toBeVisible();
    await openPageSidebar(page, cardId, phone);
    const item = page.getByTestId(`${phone ? "mobile-" : ""}plugin-nav-item-${cardId}`);
    await activate(page, item, phone);
    await expect(page).toHaveURL(new RegExp(`/pages/${cardId}$`));
    await expect(page.getByText("Write launch notes", { exact: true })).toBeVisible();
    await openPageSidebar(page, cardId, phone);
    if (!phone) {
      const sidebar = page.getByTestId("app-sidebar");
      await expect(sidebar.getByTestId(`plugin-nav-item-${cardId}`)).toHaveAttribute(
        "aria-current",
        "page",
      );
      await expect(sidebar.getByRole("link", { name: "Home", exact: true })).not.toHaveAttribute(
        "aria-current",
        "page",
      );
    }
  });
}

async function capturePageMenu(
  page: Page,
  phone: boolean,
  filename: string,
  capture: boolean,
): Promise<void> {
  const pageActions = page.getByRole("button", { name: "Card actions" });
  await traceCaptureStep("open page menu", async () => {
    await activate(page, pageActions, phone);
    await expect(page.getByRole("menuitem", { name: "Remove page" })).toBeVisible();
  });
  if (capture) await save(page, filename);
  await traceCaptureStep("close page menu", () => page.keyboard.press("Escape"));
}

async function removePageAndCapture(
  page: Page,
  phone: boolean,
  filename: string,
  last: boolean,
): Promise<void> {
  const pageActions = page.getByRole("button", { name: "Card actions" });
  await traceCaptureStep("remove page", async () => {
    await activate(page, pageActions, phone);
    const removePage = page.getByRole("menuitem", { name: "Remove page" });
    if (phone) await removePage.tap();
    else await removePage.click();
    await expect(page.getByText("Page removed. The card is still on Home.")).toBeVisible();
  });
  await waitForCenteredPageMessage(page);
  await save(page, filename);
  const undo = page.getByRole("button", { name: "Undo" });
  await traceCaptureStep("undo page removal", async () => {
    if (phone) await undo.tap();
    else await undo.click();
    await expect(page.getByText("Write launch notes", { exact: true })).toBeVisible();
  });
  if (last) return;
  await traceCaptureStep("remove page and return Home", async () => {
    await activate(page, pageActions, phone);
    const removeAgain = page.getByRole("menuitem", { name: "Remove page" });
    if (phone) await removeAgain.tap();
    else await removeAgain.click();
    await page.getByRole("link", { name: "Back to Home" }).click();
    await expect(page.getByTestId("workspace-home")).toBeVisible();
  });
}

async function captureUnknownPage(
  page: Page,
  backend: BackendContext,
  phone: boolean,
  viewports: PageScreenshotOptions["viewports"],
): Promise<void> {
  await traceCaptureStep("open unavailable page", () =>
    page.goto(`${backend.frontendUrl}/pages/page-view-unknown`),
  );
  await expect(page.getByText("This page is not available.")).toBeVisible();
  for (const viewport of viewports) {
    await traceCaptureStep(`set unavailable viewport ${viewport.label}`, () =>
      page.setViewportSize({ width: viewport.width, height: viewport.height }),
    );
    for (const theme of ["light", "dark"] as const) {
      await setTheme(page, theme);
      await waitForCenteredPageMessage(page);
      await save(page, `${phone ? "phone" : "desktop"}-${viewport.label}-${theme}-unavailable.png`);
    }
  }
}

export type PageScreenshotOptions = {
  page: Page;
  backend: BackendContext;
  chat: SoloChat;
  title: string;
  phone: boolean;
  viewports: Array<{ width: number; height: number; label: string }>;
};

async function captureHomeTheme({
  page,
  chat,
  title,
  phone,
  viewport,
  theme,
  isLastTheme,
}: Pick<PageScreenshotOptions, "page" | "chat" | "title" | "phone"> & {
  viewport: PageScreenshotOptions["viewports"][number];
  theme: ScreenshotTheme;
  isLastTheme: boolean;
}): Promise<void> {
  const prefix = `${phone ? "phone" : "desktop"}-${viewport.label}-${theme}`;
  await traceCaptureStep("wait for Home", () =>
    expect(page.getByTestId("workspace-home")).toBeVisible({ timeout: 30_000 }),
  );
  await setTheme(page, theme);
  await openHomeMenu(page, title, phone);
  if (!phone) await save(page, `${prefix}-card-menu.png`);
  await openPageFromHome(page, chat.draftId, phone);
  await openPageSidebarEntry(page, chat.draftId, phone);
  await save(page, `${prefix}-sidebar-entry.png`);
  if (phone) {
    await traceCaptureStep("close phone sidebar", async () => {
      await page.keyboard.press("Escape");
      await expect(page.getByTestId("app-nav-sheet")).toBeHidden();
    });
  }
  if (!phone) await save(page, `${prefix}-page.png`);
  await capturePageMenu(page, phone, `${prefix}-page-menu.png`, !phone);
  await removePageAndCapture(page, phone, `${prefix}-page-removed.png`, isLastTheme);
}

function assertScreenshotThemePairs(
  phone: boolean,
  viewports: PageScreenshotOptions["viewports"],
): void {
  const states = ["card-menu", "page", "page-menu", "sidebar-entry", "page-removed", "unavailable"];
  for (const viewport of viewports) {
    for (const state of states) {
      const prefix = `${phone ? "phone" : "desktop"}-${viewport.label}`;
      const light = fs.readFileSync(path.join(SCREENSHOT_DIR, `${prefix}-light-${state}.png`));
      const dark = fs.readFileSync(path.join(SCREENSHOT_DIR, `${prefix}-dark-${state}.png`));
      expect(
        light.equals(dark),
        `${prefix} ${state} light and dark screenshots should differ`,
      ).toBe(false);
    }
  }
}

export async function captureCardPageScreenshots(options: PageScreenshotOptions): Promise<void> {
  const { page, backend, chat, title, phone, viewports } = options;
  await traceCaptureStep("set page off for Home screenshot", () =>
    setPageFromChat(page, backend, chat, false),
  );
  for (const viewport of viewports) {
    await traceCaptureStep(`set viewport ${viewport.label}`, () =>
      page.setViewportSize({ width: viewport.width, height: viewport.height }),
    );
    for (const [index, theme] of (["light", "dark"] as const).entries()) {
      const lastTheme = viewport === viewports[viewports.length - 1] && index === 1;
      await captureHomeTheme({
        page,
        chat,
        title,
        phone,
        viewport,
        theme,
        isLastTheme: lastTheme,
      });
    }
  }
  await traceCaptureStep("remove available page before unknown URL screenshot", () =>
    setPageFromChat(page, backend, chat, false),
  );
  await captureUnknownPage(page, backend, phone, viewports);
  assertScreenshotThemePairs(phone, viewports);
}
