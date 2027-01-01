import { WORKBENCH_ENV } from "../../helpers/workbench-mode";
import crypto from "node:crypto";
import path from "node:path";
import { devices, expect, type Locator } from "@playwright/test";
import { backendFixture as test } from "../../fixtures/backend";
import {
  TASKS_BOARD_SOURCE,
  applyDraftForApproval,
  createSoloChat,
  createSoloWorkspace,
  openSoloHome,
  readActiveWorkspaceCookie,
  selectSoloWorkspace,
  seedSoloTasks,
  setupSoloAdmin,
  waitForCard,
} from "../../helpers/chat-plugin-solo";
import {
  captureLoadingSidebarEntryScreenshot,
  captureCardPageScreenshots,
  expectPageSidebarEntry,
  saveStartPageScreenshot,
  setCardPageTheme,
  setPageFromChat,
} from "../../helpers/chat-plugin-card-pages";

const ADMIN = {
  email: "chat-card-page-mobile@demo.dev",
  password: "adminpass123",
  displayName: "Card Page Mobile",
};
const TASK_TITLES = ["Write launch notes", "Fix login redirect", "Review billing copy"];

async function expectActivePhonePluginTint(row: Locator) {
  const backgrounds = await row.evaluate((element) => {
    const root = document.documentElement;
    const initialDark = root.classList.contains("dark");
    const initialTransition = element.style.getPropertyValue("transition");
    const initialTransitionPriority = element.style.getPropertyPriority("transition");
    element.style.setProperty("transition", "none", "important");
    const readColors = () => {
      element.setAttribute("aria-current", "page");
      const active = getComputedStyle(element);
      const activeBackground = active.backgroundColor;
      const activeBorder = active.borderColor;
      element.removeAttribute("aria-current");
      const inactive = getComputedStyle(element);
      const inactiveBackground = inactive.backgroundColor;
      const inactiveBorder = inactive.borderColor;
      element.setAttribute("aria-current", "page");
      return { activeBackground, activeBorder, inactiveBackground, inactiveBorder };
    };
    try {
      root.classList.remove("dark");
      const light = readColors();
      root.classList.add("dark");
      const dark = readColors();
      return { light, dark };
    } finally {
      root.classList.toggle("dark", initialDark);
      element.setAttribute("aria-current", "page");
      if (initialTransition) {
        element.style.setProperty("transition", initialTransition, initialTransitionPriority);
      } else {
        element.style.removeProperty("transition");
      }
    }
  });

  for (const theme of ["light", "dark"] as const) {
    expect(
      backgrounds[theme].activeBackground,
      `${theme} active row should tint over the outline background`,
    ).not.toBe(backgrounds[theme].inactiveBackground);
    expect(
      backgrounds[theme].activeBorder,
      `${theme} active row should retain the neutral outline`,
    ).toBe(backgrounds[theme].inactiveBorder);
  }
}

async function openRealHome(page: import("@playwright/test").Page): Promise<void> {
  await page.getByTestId("app-nav-trigger").tap();
  await page
    .getByRole("dialog", { name: "Menu" })
    .getByRole("link", { name: "Home", exact: true })
    .tap();
  await expect(page.getByTestId("workspace-home")).toBeVisible();
}

test.describe.serial("chat card page phone", () => {
  test.beforeAll(async ({ backend }) => {
    await backend.restart({
      KANDEV_FEATURES_AUTH: "true",
      ...WORKBENCH_ENV,
      KANDEV_FEATURES_CANVASES: "true",
      KANDEV_DATABASE_PATH: path.join(
        backend.tmpDir,
        `chat-card-page-mobile-${crypto.randomUUID()}.db`,
      ),
    });
  });

  test.afterAll(async ({ backend }) => {
    await backend.restart();
  });

  test("opens, reloads and removes a tasks page on phone", async ({ browser, backend }) => {
    test.setTimeout(300_000);
    const context = await browser.newContext({
      ...devices["Pixel 5"],
      deviceScaleFactor: 1,
      baseURL: backend.frontendUrl,
    });
    await context.addInitScript(() => localStorage.setItem("kandev.onboarding.completed", "true"));
    try {
      await setupSoloAdmin(context, backend, ADMIN);
      const workspace = await createSoloWorkspace(context, backend, "Card page phone");
      const otherWorkspace = await createSoloWorkspace(context, backend, "Other phone workspace");
      await seedSoloTasks(context, backend, workspace.workspaceId, TASK_TITLES);
      const boardChat = await createSoloChat(
        context,
        backend,
        workspace.workspaceId,
        workspace.profileId,
        { recipe: "tasks", title: "Phone task board" },
      );
      const home = await openSoloHome(context, backend, workspace.workspaceId);
      home.setDefaultTimeout(15_000);
      await selectSoloWorkspace(home, backend, otherWorkspace.workspaceId, true);
      await home.reload();
      await expect(home.getByTestId("workspace-home")).toBeVisible();
      await selectSoloWorkspace(home, backend, workspace.workspaceId, true);
      await applyDraftForApproval(home, backend, boardChat, "Phone task board", TASKS_BOARD_SOURCE);
      await home.getByTestId("chat-card-panel").getByRole("button", { name: "Allow" }).tap();
      await waitForCard(
        context,
        backend,
        workspace.workspaceId,
        (state) => Boolean(state.cards?.find((entry) => entry.id === boardChat.draftId)?.card),
        "phone task board should go live",
      );

      const row = home.getByTestId("chat-card-row").filter({ hasText: "Phone task board" });
      await expect(row).toBeVisible({ timeout: 30_000 });
      await row.tap();
      const panel = home.getByTestId("chat-card-full-view").getByTestId("chat-card-panel");
      await expect(panel).toBeVisible();
      await panel.getByRole("button", { name: "Card actions" }).tap();
      await home.getByRole("menuitem", { name: /^Open( as)? page$/ }).tap();
      await expect(home).toHaveURL(new RegExp(`/pages/${boardChat.draftId}$`));
      await expect(home.getByText(TASK_TITLES[0]!, { exact: true })).toBeVisible({
        timeout: 30_000,
      });
      await captureLoadingSidebarEntryScreenshot({
        page: home,
        backend,
        chat: boardChat,
        testInfo: test.info(),
        phone: true,
        viewport: { width: 390, height: 844, label: "390x844" },
      });
      expect(await readActiveWorkspaceCookie(home, backend)).toBe(workspace.workspaceId);
      await expect(home.getByText(TASK_TITLES[0]!, { exact: true })).toBeVisible({
        timeout: 30_000,
      });
      await home.getByTestId("app-nav-trigger").tap();
      const menu = home.getByRole("dialog", { name: "Menu" });
      await expect(menu.getByTestId("mobile-workspace-trigger")).toContainText("Card page phone");
      const currentPage = menu.getByTestId(`mobile-plugin-nav-item-${boardChat.draftId}`);
      await expect(currentPage).toHaveAttribute("aria-current", "page");
      await expectActivePhonePluginTint(currentPage);
      await home.keyboard.press("Escape");
      await expect(home.getByText(TASK_TITLES[1]!, { exact: true })).toBeVisible({
        timeout: 30_000,
      });
      await home.goBack();
      await expect(home.getByTestId("workspace-home")).toBeVisible();
      await expect(row).toBeVisible();

      await captureCardPageScreenshots({
        page: home,
        backend,
        chat: boardChat,
        testInfo: test.info(),
        title: "Phone task board",
        phone: true,
        viewports: [{ width: 390, height: 844, label: "390x844" }],
      });

      await home.getByTestId("app-nav-trigger").tap();
      await home.getByRole("link", { name: "Home", exact: true }).tap();
      await expect(home.getByTestId("workspace-home")).toBeVisible();
      await setPageFromChat(home, backend, boardChat, true);
      await expectPageSidebarEntry(home, boardChat.draftId, true, true);
      await selectSoloWorkspace(home, backend, otherWorkspace.workspaceId, true);
      await expectPageSidebarEntry(home, boardChat.draftId, true, false);
      await home.reload();
      await expect(home.getByTestId("workspace-home")).toBeVisible();
      await selectSoloWorkspace(home, backend, workspace.workspaceId, true);
      await expectPageSidebarEntry(home, boardChat.draftId, true, true);

      await row.tap();
      const startPanel = home.getByTestId("chat-card-full-view").getByTestId("chat-card-panel");
      await startPanel.getByRole("button", { name: "Card actions" }).tap();
      await home.getByRole("menuitem", { name: /^Open( as)? page$/ }).tap();
      await expect(home).toHaveURL(new RegExp(`/pages/${boardChat.draftId}$`));
      await home.getByRole("button", { name: "Card actions" }).tap();
      await home.getByRole("menuitem", { name: "Use as start page" }).tap();
      await expect
        .poll(async () => {
          const response = await home.request.get(`${backend.baseUrl}/api/v1/user/settings`);
          const result = (await response.json()) as {
            settings: {
              sidebar_layouts_by_workspace?: Record<string, { start_page_id?: string }>;
            };
          };
          return result.settings.sidebar_layouts_by_workspace?.[workspace.workspaceId]
            ?.start_page_id;
        })
        .toBe(boardChat.draftId);
      for (const theme of ["light", "dark"] as const) {
        await setCardPageTheme(home, theme);
        await home.getByRole("button", { name: "Card actions" }).tap();
        await expect(
          home.getByRole("menuitem", { name: "Stop using as start page" }),
        ).toBeVisible();
        await saveStartPageScreenshot(
          home,
          test.info(),
          `start-page-phone-390x844-${theme}-menu.png`,
        );
        await home.keyboard.press("Escape");
      }

      await home.getByRole("button", { name: "Card actions" }).tap();
      await home.getByRole("menuitem", { name: "Stop using as start page" }).tap();
      await expect
        .poll(async () => {
          const response = await home.request.get(`${backend.baseUrl}/api/v1/user/settings`);
          const result = (await response.json()) as {
            settings: {
              sidebar_layouts_by_workspace?: Record<string, { start_page_id?: string }>;
            };
          };
          return result.settings.sidebar_layouts_by_workspace?.[workspace.workspaceId]
            ?.start_page_id;
        })
        .toBeUndefined();
      await home.getByRole("button", { name: "Card actions" }).tap();
      await home.getByRole("menuitem", { name: "Use as start page" }).tap();
      await expect
        .poll(async () => {
          const response = await home.request.get(`${backend.baseUrl}/api/v1/user/settings`);
          const result = (await response.json()) as {
            settings: {
              sidebar_layouts_by_workspace?: Record<string, { start_page_id?: string }>;
            };
          };
          return result.settings.sidebar_layouts_by_workspace?.[workspace.workspaceId]
            ?.start_page_id;
        })
        .toBe(boardChat.draftId);

      await home.goto(`/?workspaceId=${encodeURIComponent(workspace.workspaceId)}`);
      await expect(home).toHaveURL(
        new RegExp(`/pages/${encodeURIComponent(boardChat.draftId)}\\?workspaceStart=1$`),
      );
      await openRealHome(home);
      await expect(home.getByTestId("workspace-home")).toBeVisible();
      await home.goto(`/?workspaceId=${encodeURIComponent(workspace.workspaceId)}`);
      await expect(home).toHaveURL(
        new RegExp(`/pages/${encodeURIComponent(boardChat.draftId)}\\?workspaceStart=1$`),
      );
      for (const theme of ["light", "dark"] as const) {
        await setCardPageTheme(home, theme);
        await home.reload();
        await expect(home.getByText(TASK_TITLES[0]!, { exact: true })).toBeVisible({
          timeout: 30_000,
        });
        await saveStartPageScreenshot(
          home,
          test.info(),
          `start-page-phone-390x844-${theme}-after-reload.png`,
        );
      }
      await selectSoloWorkspace(home, backend, otherWorkspace.workspaceId, true);
      await selectSoloWorkspace(home, backend, workspace.workspaceId, true, boardChat.draftId);
      await expect(home.getByText(TASK_TITLES[0]!, { exact: true })).toBeVisible();

      await home.getByRole("button", { name: "Card actions" }).tap();
      await home.getByRole("menuitem", { name: "Remove page" }).tap();
      await expect(home.getByTestId("workspace-home")).toBeVisible();
      await expect(home.getByText("Page removed. The card is still on Home.")).toHaveCount(0);
      await row.tap();
      const restorePanel = home.getByTestId("chat-card-full-view").getByTestId("chat-card-panel");
      await restorePanel.getByRole("button", { name: "Card actions" }).tap();
      await home.getByRole("menuitem", { name: "Undo" }).tap();
      await waitForCard(
        context,
        backend,
        workspace.workspaceId,
        (state) => Boolean(state.cards?.find((entry) => entry.id === boardChat.draftId)?.page),
        "Undo should restore the phone start page",
      );
      await home.goto(`/?workspaceId=${encodeURIComponent(workspace.workspaceId)}`);
      await expect(home).toHaveURL(
        new RegExp(`/pages/${encodeURIComponent(boardChat.draftId)}\\?workspaceStart=1$`),
      );
    } finally {
      await context.close();
    }
  });
});
