import fs from "node:fs";
import path from "node:path";
import { expect, type Locator, type Page, type Route, type TestInfo } from "@playwright/test";
import { defaultSidebarLayout, toApiSidebarLayout } from "../../lib/sidebar/layout-types";
import type { SidebarLayoutApi } from "../../lib/types/http-user-settings";
import type { BackendContext } from "../fixtures/backend";
import { getCardState, sendAgentCommand, waitForCard, type SoloChat } from "./chat-plugin-solo";

function screenshotDirectory(testInfo: TestInfo): string {
  return process.env.KANDEV_E2E_SCREENSHOT_DIR || testInfo.outputPath();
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
}

export async function expectPageSidebarEntry(
  page: Page,
  cardId: string,
  phone: boolean,
  expectedVisible: boolean,
): Promise<void> {
  const sidebar = phone ? page.getByTestId("app-nav-sheet") : page.getByTestId("app-sidebar");
  if (phone && !(await sidebar.isVisible())) await page.getByTestId("app-nav-trigger").tap();
  await expect(sidebar).toBeVisible();
  const item = sidebar.getByTestId(`${phone ? "mobile-" : ""}plugin-nav-item-${cardId}`);
  if (expectedVisible) await expect(item).toBeVisible();
  else await expect(item).toHaveCount(0);
  if (phone) {
    await page.keyboard.press("Escape");
    await expect(sidebar).toBeHidden();
  }
}

async function openHomeMenu(page: Page, title: string, phone: boolean): Promise<void> {
  const card = homeCard(page, title);
  const row = page.getByTestId("chat-card-row").filter({ hasText: title });
  const compact = phone || (page.viewportSize()?.width ?? 1440) <= 1280;
  if (compact) {
    await expect(row).toBeVisible();
  } else {
    await expect(row).toHaveCount(0);
    await expect(card).toBeVisible();
    await expect(card.getByText("Offline", { exact: true })).toHaveCount(0, { timeout: 30_000 });
  }
  if (compact) {
    if (phone) await row.tap();
    else await row.click();
    await expect(page.getByTestId("chat-card-full-view")).toBeVisible();
    const actions = page
      .getByTestId("chat-card-full-view")
      .getByRole("button", { name: "Card actions" });
    if (phone) await actions.tap();
    else await actions.click();
  } else {
    await card.getByRole("button", { name: "Card actions" }).click();
  }
  await expect(page.getByRole("menu")).toBeVisible();
  await expect(page.getByRole("menuitem", { name: "Open as page" })).toBeEnabled();
}

async function openPageSidebar(page: Page, itemId: string, phone: boolean): Promise<void> {
  const sidebar = phone ? page.getByTestId("app-nav-sheet") : page.getByTestId("app-sidebar");
  if (phone) await page.getByTestId("app-nav-trigger").tap();
  await expect(sidebar).toBeVisible();
  const canvases = sidebar.getByRole("button", { name: "Canvases", exact: true });
  await expect(canvases).toBeVisible();
  if ((await canvases.getAttribute("aria-expanded")) !== "true") {
    if (phone) await canvases.tap();
    else await canvases.click();
  }
  const item = sidebar.getByTestId(`${phone ? "mobile-" : ""}plugin-nav-item-${itemId}`);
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

async function save(page: Page, directory: string, filename: string): Promise<void> {
  await page.screenshot({ path: path.join(directory, filename), animations: "disabled" });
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

export async function setCardPageTheme(page: Page, theme: ScreenshotTheme): Promise<void> {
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
}

export async function saveStartPageScreenshot(
  page: Page,
  testInfo: TestInfo,
  filename: string,
): Promise<void> {
  const directory = screenshotDirectory(testInfo);
  fs.mkdirSync(directory, { recursive: true });
  await page.screenshot({
    path: path.join(directory, filename),
    fullPage: true,
    animations: "disabled",
    scale: "css",
  });
}

async function activate(page: Page, locator: Locator, phone: boolean) {
  if (phone) await locator.tap();
  else await locator.click();
}

async function openPageFromHome(page: Page, cardId: string, phone: boolean): Promise<void> {
  const openAsPage = page.getByRole("menuitem", { name: "Open as page" });
  await expect(openAsPage).toBeVisible();
  if (phone) await openAsPage.tap();
  else await openAsPage.click();
  await expect(page).toHaveURL(new RegExp(`/pages/${cardId}$`));
  await expect(page.getByText("Write launch notes", { exact: true })).toBeVisible();
}

async function openPageSidebarEntry(page: Page, cardId: string, phone: boolean): Promise<void> {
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
}

async function capturePageMenu(
  page: Page,
  phone: boolean,
  directory: string,
  filename: string,
): Promise<void> {
  const pageActions = page.getByRole("button", { name: "Card actions" });
  await activate(page, pageActions, phone);
  await expect(page.getByRole("menuitem", { name: "Remove page" })).toBeVisible();
  await save(page, directory, filename);
  await page.keyboard.press("Escape");
}

async function removePageAndCapture(
  page: Page,
  phone: boolean,
  directory: string,
  filename: string,
  last: boolean,
): Promise<void> {
  const pageActions = page.getByRole("button", { name: "Card actions" });
  await activate(page, pageActions, phone);
  const removePage = page.getByRole("menuitem", { name: "Remove page" });
  if (phone) await removePage.tap();
  else await removePage.click();
  await expect(page.getByText("Page removed. The card is still on Home.")).toBeVisible();
  await waitForCenteredPageMessage(page);
  await save(page, directory, filename);
  const undo = page.getByRole("button", { name: "Undo" });
  if (phone) await undo.tap();
  else await undo.click();
  await expect(page.getByText("Write launch notes", { exact: true })).toBeVisible();
  if (last) return;
  await activate(page, pageActions, phone);
  const removeAgain = page.getByRole("menuitem", { name: "Remove page" });
  if (phone) await removeAgain.tap();
  else await removeAgain.click();
  await page
    .getByTestId("chat-card-page-message-actions")
    .getByRole("link", { name: "Back to Home" })
    .click();
  await expect(page.getByTestId("workspace-home")).toBeVisible();
}

async function captureUnknownPage(
  page: Page,
  backend: BackendContext,
  phone: boolean,
  directory: string,
  viewports: PageScreenshotOptions["viewports"],
): Promise<void> {
  await page.goto(`${backend.frontendUrl}/pages/page-view-unknown`);
  await expect(page.getByText("This page is not available.")).toBeVisible();
  for (const viewport of viewports) {
    await page.setViewportSize({ width: viewport.width, height: viewport.height });
    for (const theme of ["light", "dark"] as const) {
      await setCardPageTheme(page, theme);
      await waitForCenteredPageMessage(page);
      await save(
        page,
        directory,
        `${phone ? "phone" : "desktop"}-${viewport.label}-${theme}-unavailable.png`,
      );
    }
  }
}

export type PageScreenshotOptions = {
  page: Page;
  backend: BackendContext;
  chat: SoloChat;
  testInfo: TestInfo;
  title: string;
  phone: boolean;
  viewports: Array<{ width: number; height: number; label: string }>;
};

export async function captureLoadingSidebarEntryScreenshot({
  page,
  backend,
  chat,
  testInfo,
  phone,
  viewport,
}: Pick<PageScreenshotOptions, "page" | "backend" | "chat" | "testInfo" | "phone"> & {
  viewport: PageScreenshotOptions["viewports"][number];
}): Promise<void> {
  const directory = screenshotDirectory(testInfo);
  fs.mkdirSync(directory, { recursive: true });
  await setCardPageTheme(page, "light");
  await page.setViewportSize({ width: viewport.width, height: viewport.height });

  const settingsResponse = await page.request.get(`${backend.baseUrl}/api/v1/user/settings`);
  expect(settingsResponse.ok()).toBe(true);
  const settings = (await settingsResponse.json()) as {
    settings: { sidebar_layouts_by_workspace?: Record<string, SidebarLayoutApi> };
  };
  const saved = settings.settings.sidebar_layouts_by_workspace?.[chat.workspaceId];
  const layout = saved ?? toApiSidebarLayout(defaultSidebarLayout());
  const destinationId = `plugin:kandev-card-page:${chat.draftId}`;
  const updatedLayout: SidebarLayoutApi = {
    ...layout,
    nodes: [
      ...layout.nodes.filter((node) => node.destination_id !== destinationId),
      { id: destinationId, kind: "plugin", visible: true, destination_id: destinationId },
    ],
  };
  const saveResponse = await page.request.patch(`${backend.baseUrl}/api/v1/user/settings`, {
    data: {
      sidebar_layout_state: {
        workspace_id: chat.workspaceId,
        expected_revision: saved?.revision ?? 0,
        layout: updatedLayout,
      },
    },
  });
  expect(saveResponse.ok()).toBe(true);

  let releaseStateRequest = () => {};
  const stateRequestReleased = new Promise<void>((resolve) => {
    releaseStateRequest = resolve;
  });
  let markStateRequestHeld = () => {};
  const stateRequestHeld = new Promise<void>((resolve) => {
    markStateRequestHeld = resolve;
  });
  let markStateRequestContinued = () => {};
  const stateRequestContinued = new Promise<void>((resolve) => {
    markStateRequestContinued = resolve;
  });
  let held = false;
  const stateRouteMatcher = (url: URL) =>
    url.pathname === "/api/plugins/chat-card/v1/state" &&
    url.searchParams.get("workspace_id") === chat.workspaceId;
  const holdStateRoute = async (route: Route) => {
    let capturedRequest = false;
    if (!held) {
      held = true;
      capturedRequest = true;
      markStateRequestHeld();
      await stateRequestReleased;
    }
    try {
      await route.continue();
    } catch (error) {
      if (!(error instanceof Error) || !error.message.includes("Route is already handled")) {
        throw error;
      }
    } finally {
      if (capturedRequest) markStateRequestContinued();
    }
  };

  await page.route(stateRouteMatcher, holdStateRoute);
  try {
    await page.reload({ waitUntil: "domcontentloaded" });
    await stateRequestHeld;
    await openPageSidebar(page, destinationId, phone);
    const loadingItem = page.getByTestId(
      `${phone ? "mobile-" : ""}plugin-nav-item-${destinationId}`,
    );
    await expect(loadingItem).toBeVisible();
    await expect(loadingItem).toContainText("Loading…");
    await expect(loadingItem).not.toContainText("Unavailable");
    await save(
      page,
      directory,
      `${phone ? "phone" : "desktop"}-${viewport.label}-light-loading-${phone ? "menu" : "sidebar"}.png`,
    );
  } finally {
    releaseStateRequest();
    if (held) await stateRequestContinued;
    await page.unroute(stateRouteMatcher, holdStateRoute);
  }
  if (phone) {
    await page.keyboard.press("Escape");
    await expect(page.getByTestId("app-nav-sheet")).toBeHidden();
  }
}

async function captureHomeTheme({
  page,
  chat,
  title,
  phone,
  directory,
  viewport,
  theme,
  isLastTheme,
}: Pick<PageScreenshotOptions, "page" | "chat" | "title" | "phone"> & {
  directory: string;
  viewport: PageScreenshotOptions["viewports"][number];
  theme: ScreenshotTheme;
  isLastTheme: boolean;
}): Promise<void> {
  const prefix = `${phone ? "phone" : "desktop"}-${viewport.label}-${theme}`;
  await expect(page.getByTestId("workspace-home")).toBeVisible({ timeout: 30_000 });
  await setCardPageTheme(page, theme);
  await openHomeMenu(page, title, phone);
  await save(page, directory, `${prefix}-card-menu.png`);
  await openPageFromHome(page, chat.draftId, phone);
  await openPageSidebarEntry(page, chat.draftId, phone);
  await save(page, directory, `${prefix}-sidebar-entry.png`);
  if (phone) {
    await page.keyboard.press("Escape");
    await expect(page.getByTestId("app-nav-sheet")).toBeHidden();
  }
  await save(page, directory, `${prefix}-page.png`);
  await capturePageMenu(page, phone, directory, `${prefix}-page-menu.png`);
  await removePageAndCapture(page, phone, directory, `${prefix}-page-removed.png`, isLastTheme);
}

function assertScreenshotThemePairs(
  phone: boolean,
  directory: string,
  viewports: PageScreenshotOptions["viewports"],
): void {
  const states = ["card-menu", "page", "page-menu", "sidebar-entry", "page-removed", "unavailable"];
  for (const viewport of viewports) {
    for (const state of states) {
      const prefix = `${phone ? "phone" : "desktop"}-${viewport.label}`;
      const light = fs.readFileSync(path.join(directory, `${prefix}-light-${state}.png`));
      const dark = fs.readFileSync(path.join(directory, `${prefix}-dark-${state}.png`));
      expect(
        light.equals(dark),
        `${prefix} ${state} light and dark screenshots should differ`,
      ).toBe(false);
    }
  }
}

export async function captureCardPageScreenshots(options: PageScreenshotOptions): Promise<void> {
  const { page, backend, chat, testInfo, title, phone, viewports } = options;
  const directory = screenshotDirectory(testInfo);
  fs.mkdirSync(directory, { recursive: true });
  await setPageFromChat(page, backend, chat, false);
  for (const viewport of viewports) {
    await page.setViewportSize({ width: viewport.width, height: viewport.height });
    for (const [index, theme] of (["light", "dark"] as const).entries()) {
      const lastTheme = viewport === viewports[viewports.length - 1] && index === 1;
      await captureHomeTheme({
        page,
        chat,
        title,
        phone,
        directory,
        viewport,
        theme,
        isLastTheme: lastTheme,
      });
    }
  }
  await setPageFromChat(page, backend, chat, false);
  await captureUnknownPage(page, backend, phone, directory, viewports);
  assertScreenshotThemePairs(phone, directory, viewports);
}
