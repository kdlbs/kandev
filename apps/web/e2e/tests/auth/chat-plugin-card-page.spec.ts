import { WORKBENCH_ENV } from "../../helpers/workbench-mode";
import crypto from "node:crypto";
import path from "node:path";
import { expect } from "@playwright/test";
import { backendFixture as test } from "../../fixtures/backend";
import {
  TASKS_BOARD_SOURCE,
  PAGE_TEXT_SOURCE,
  applyDraft,
  applyDraftForApproval,
  createSoloChat,
  createSoloWorkspace,
  getCardState,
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
  homeCard,
  saveStartPageScreenshot,
  setCardPageTheme,
  setPageFromChat,
} from "../../helpers/chat-plugin-card-pages";

const ADMIN = {
  email: "chat-card-page-desktop@demo.dev",
  password: "adminpass123",
  displayName: "Card Page Owner",
};
const TASK_TITLES = ["Write launch notes", "Fix login redirect", "Review billing copy"];
const NOTE_TITLE = "Retained note card";

async function openCardPageFromHome(page: import("@playwright/test").Page, cardId: string) {
  const panel = homeCard(page, "Task board");
  await panel.getByRole("button", { name: "Card actions" }).click();
  await page.getByRole("menuitem", { name: /^Open( as)? page$/ }).click();
  await expect(page).toHaveURL(new RegExp(`/pages/${cardId}$`));
  await expect(page.getByText(TASK_TITLES[0]!, { exact: true })).toBeVisible({ timeout: 30_000 });
}

async function openRealHome(page: import("@playwright/test").Page): Promise<void> {
  await page.getByTestId("app-sidebar").getByRole("link", { name: "Home", exact: true }).click();
  await expect(page.getByTestId("workspace-home")).toBeVisible();
}

async function openWorkspaceLogo(page: import("@playwright/test").Page): Promise<void> {
  await page.getByRole("link", { name: "Kandev home", exact: true }).click();
}

async function assertPageEntryRestored(
  page: import("@playwright/test").Page,
  backend: import("../../fixtures/backend").BackendContext,
  workspaceId: string,
  cardId: string,
) {
  const restored = await waitForCard(
    page.context(),
    backend,
    workspaceId,
    (state) => {
      const card = state.cards?.find((entry) => entry.id === cardId);
      return Boolean(card?.card && card.page && !card.pending);
    },
    "Undo should restore the task card and its page",
  );
  expect(restored.cards?.find((entry) => entry.id === cardId)?.page).toBe(true);
}

test.describe.serial("chat card page desktop", () => {
  test.beforeAll(async ({ backend }) => {
    await backend.restart({
      KANDEV_FEATURES_AUTH: "true",
      ...WORKBENCH_ENV,
      KANDEV_FEATURES_CANVASES: "true",
      KANDEV_DATABASE_PATH: path.join(
        backend.tmpDir,
        `chat-card-page-desktop-${crypto.randomUUID()}.db`,
      ),
    });
  });

  test.afterAll(async ({ backend }) => {
    await backend.restart();
  });

  test("navigates, reloads and restores a tasks card page on desktop", async ({
    browser,
    backend,
  }) => {
    test.setTimeout(300_000);
    const context = await browser.newContext({
      baseURL: backend.frontendUrl,
      viewport: { width: 1440, height: 900 },
    });
    await context.addInitScript(() => localStorage.setItem("kandev.onboarding.completed", "true"));
    const stateReads: Array<{ status?: number; failure?: string; url?: string }> = [];
    try {
      await setupSoloAdmin(context, backend, ADMIN);
      const workspace = await createSoloWorkspace(context, backend, "Card page desktop");
      const otherWorkspace = await createSoloWorkspace(
        context,
        backend,
        "Card page other workspace",
      );
      const seeded = await seedSoloTasks(context, backend, workspace.workspaceId, TASK_TITLES);
      const boardChat = await createSoloChat(
        context,
        backend,
        workspace.workspaceId,
        workspace.profileId,
        { recipe: "tasks", title: "Task board" },
      );
      const noteChat = await createSoloChat(
        context,
        backend,
        workspace.workspaceId,
        workspace.profileId,
        { title: NOTE_TITLE },
      );
      const page = await openSoloHome(context, backend, workspace.workspaceId);
      page.setDefaultTimeout(15_000);
      await selectSoloWorkspace(page, backend, otherWorkspace.workspaceId);
      await page.reload();
      await expect(page.getByTestId("workspace-home")).toBeVisible();
      await selectSoloWorkspace(page, backend, workspace.workspaceId);
      page.on("response", (response) => {
        if (response.url().includes("/api/plugins/chat-card/v1/state")) {
          stateReads.push({ status: response.status(), url: response.url() });
        }
      });
      page.on("requestfailed", (request) => {
        if (request.url().includes("/api/plugins/chat-card/v1/state")) {
          stateReads.push({ failure: request.failure()?.errorText ?? "request failed" });
        }
      });
      await applyDraftForApproval(page, backend, boardChat, "Task board", TASKS_BOARD_SOURCE);
      await homeCard(page, "Task board").getByRole("button", { name: "Allow" }).click();
      await waitForCard(
        context,
        backend,
        workspace.workspaceId,
        (state) => Boolean(state.cards?.find((entry) => entry.id === boardChat.draftId)?.card),
        "task board should go live",
      );
      await applyDraft(page, backend, noteChat, NOTE_TITLE, PAGE_TEXT_SOURCE);
      const noteInput = homeCard(page, NOTE_TITLE).getByTestId("card-page-note");
      await expect(noteInput).toBeVisible();
      await noteInput.fill("This text stays with the card");
      const homeUrl = page.url();
      await setPageFromChat(page, backend, noteChat, true);
      await expectPageSidebarEntry(page, noteChat.draftId, false, true);
      expect(page.url()).toBe(homeUrl);
      await expect(noteInput).toHaveValue("This text stays with the card");
      await setPageFromChat(page, backend, noteChat, false);
      await expectPageSidebarEntry(page, noteChat.draftId, false, false);
      expect(page.url()).toBe(homeUrl);
      await expect(noteInput).toHaveValue("This text stays with the card");
      await openCardPageFromHome(page, boardChat.draftId);
      await page.goBack();
      await expect(page.getByTestId("workspace-home")).toBeVisible();
      let firstRead = stateReads.length;
      await page.reload();
      await expect(page.getByTestId("workspace-home")).toBeVisible();
      expect(await readActiveWorkspaceCookie(page, backend)).toBe(workspace.workspaceId);
      await expect(page.getByTestId("sidebar-workspace-trigger")).toContainText(
        "Card page desktop",
      );
      await expect
        .poll(() => stateReads.slice(firstRead).some((entry) => entry.status === 200))
        .toBe(true);
      await expect(homeCard(page, "Task board").getByText("Offline", { exact: true })).toHaveCount(
        0,
        { timeout: 30_000 },
      );
      await expect(page.getByText(TASK_TITLES[0]!, { exact: true })).toBeVisible();
      const sidebarEntry = page.getByTestId(`plugin-nav-item-${boardChat.draftId}`);
      await expect(sidebarEntry).toBeVisible();
      await sidebarEntry.click();
      await expect(page).toHaveURL(new RegExp(`/pages/${boardChat.draftId}$`));
      firstRead = stateReads.length;
      await captureLoadingSidebarEntryScreenshot({
        page,
        backend,
        chat: boardChat,
        testInfo: test.info(),
        phone: false,
        viewport: { width: 1440, height: 900, label: "1440x900" },
      });
      expect(await readActiveWorkspaceCookie(page, backend)).toBe(workspace.workspaceId);
      await expect(page.getByTestId("sidebar-workspace-trigger")).toContainText(
        "Card page desktop",
      );
      await expect(page.getByText(TASK_TITLES[0]!, { exact: true })).toBeVisible({
        timeout: 30_000,
      });
      await expect(page.getByText(TASK_TITLES[1]!, { exact: true })).toBeVisible();
      await expect
        .poll(() => stateReads.slice(firstRead).some((entry) => entry.status === 200))
        .toBe(true);
      await expect(sidebarEntry).toHaveAttribute("aria-current", "page");
      await expect(
        page.getByTestId("app-sidebar").getByRole("link", { name: "Home", exact: true }),
      ).not.toHaveAttribute("aria-current", "page");

      await page.getByRole("button", { name: "Card actions" }).click();
      await page.getByRole("menuitem", { name: "Remove page" }).click();
      await expect(page.getByText("Page removed. The card is still on Home.")).toBeVisible();
      const bothLive = await getCardState(context, backend, workspace.workspaceId);
      expect(bothLive.cards?.find((entry) => entry.id === noteChat.draftId)?.card).toBeTruthy();
      await page.getByRole("button", { name: "Undo" }).click();
      await assertPageEntryRestored(page, backend, workspace.workspaceId, boardChat.draftId);
      await expect(page.getByText(TASK_TITLES[0]!, { exact: true })).toBeVisible();

      await page
        .getByTestId("app-sidebar")
        .getByRole("link", { name: "Home", exact: true })
        .click();
      await expect(page.getByTestId("workspace-home")).toBeVisible();
      await expect(homeCard(page, "Task board").getByText("Offline", { exact: true })).toHaveCount(
        0,
        { timeout: 30_000 },
      );

      await homeCard(page, "Task board").getByRole("button", { name: "Card actions" }).click();
      await page.getByRole("menuitem", { name: "Remove", exact: true }).click();
      const removedPanel = page.getByTestId("chat-card-panel").filter({ hasText: "Card removed" });
      await expect(removedPanel.getByText("Card removed")).toBeVisible({ timeout: 30_000 });
      await expect(sidebarEntry).toHaveCount(0);
      await removedPanel.getByRole("button", { name: "Undo" }).click();
      await expect(
        homeCard(page, "Task board").getByRole("button", { name: "Card actions" }),
      ).toBeVisible();
      await assertPageEntryRestored(page, backend, workspace.workspaceId, boardChat.draftId);
      await expect(page.getByTestId(`plugin-nav-item-${boardChat.draftId}`)).toBeVisible();

      await captureCardPageScreenshots({
        page,
        backend,
        chat: boardChat,
        testInfo: test.info(),
        title: "Task board",
        phone: false,
        viewports: [
          { width: 1280, height: 900, label: "1280x900" },
          { width: 1440, height: 900, label: "1440x900" },
        ],
      });

      await page
        .getByTestId("app-sidebar")
        .getByRole("link", { name: "Home", exact: true })
        .click();
      await expect(page.getByTestId("workspace-home")).toBeVisible();
      await setPageFromChat(page, backend, boardChat, true);
      await expectPageSidebarEntry(page, boardChat.draftId, false, true);
      await selectSoloWorkspace(page, backend, otherWorkspace.workspaceId);
      await expectPageSidebarEntry(page, boardChat.draftId, false, false);
      await page.reload();
      await expect(page.getByTestId("workspace-home")).toBeVisible();
      await selectSoloWorkspace(page, backend, workspace.workspaceId);
      await expectPageSidebarEntry(page, boardChat.draftId, false, true);

      await openCardPageFromHome(page, boardChat.draftId);
      await page.getByRole("button", { name: "Card actions" }).click();
      await page.getByRole("menuitem", { name: "Use as start page" }).click();
      await expect
        .poll(async () => {
          const response = await page.request.get(`${backend.baseUrl}/api/v1/user/settings`);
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
        await setCardPageTheme(page, theme);
        await page.getByRole("button", { name: "Card actions" }).click();
        await expect(
          page.getByRole("menuitem", { name: "Stop using as start page" }),
        ).toBeVisible();
        await saveStartPageScreenshot(
          page,
          test.info(),
          `start-page-desktop-1440x900-${theme}-menu.png`,
        );
        await page.keyboard.press("Escape");
      }

      await page.getByRole("button", { name: "Card actions" }).click();
      await page.getByRole("menuitem", { name: "Stop using as start page" }).click();
      await expect
        .poll(async () => {
          const response = await page.request.get(`${backend.baseUrl}/api/v1/user/settings`);
          const result = (await response.json()) as {
            settings: {
              sidebar_layouts_by_workspace?: Record<string, { start_page_id?: string }>;
            };
          };
          return result.settings.sidebar_layouts_by_workspace?.[workspace.workspaceId]
            ?.start_page_id;
        })
        .toBeUndefined();
      await page.getByRole("button", { name: "Card actions" }).click();
      await page.getByRole("menuitem", { name: "Use as start page" }).click();
      await expect
        .poll(async () => {
          const response = await page.request.get(`${backend.baseUrl}/api/v1/user/settings`);
          const result = (await response.json()) as {
            settings: {
              sidebar_layouts_by_workspace?: Record<string, { start_page_id?: string }>;
            };
          };
          return result.settings.sidebar_layouts_by_workspace?.[workspace.workspaceId]
            ?.start_page_id;
        })
        .toBe(boardChat.draftId);

      await page.goto(`/?workspaceId=${encodeURIComponent(workspace.workspaceId)}`);
      await expect(page).toHaveURL(
        new RegExp(`/pages/${encodeURIComponent(boardChat.draftId)}\\?workspaceStart=1$`),
      );
      await openRealHome(page);
      await expect(page.getByTestId("workspace-home")).toBeVisible();
      await openWorkspaceLogo(page);
      await expect(page).toHaveURL(
        new RegExp(`/pages/${encodeURIComponent(boardChat.draftId)}\\?workspaceStart=1$`),
      );
      for (const theme of ["light", "dark"] as const) {
        await setCardPageTheme(page, theme);
        await page.reload();
        await expect(page.getByText(TASK_TITLES[0]!, { exact: true })).toBeVisible({
          timeout: 30_000,
        });
        await saveStartPageScreenshot(
          page,
          test.info(),
          `start-page-desktop-1440x900-${theme}-after-reload.png`,
        );
      }
      await selectSoloWorkspace(page, backend, otherWorkspace.workspaceId);
      await selectSoloWorkspace(page, backend, workspace.workspaceId, false, boardChat.draftId);
      await expect(page.getByText(TASK_TITLES[0]!, { exact: true })).toBeVisible();

      await page.getByRole("button", { name: "Card actions" }).click();
      await page.getByRole("menuitem", { name: "Remove page" }).click();
      await expect(page.getByTestId("workspace-home")).toBeVisible();
      await expect(page.getByText("Page removed. The card is still on Home.")).toHaveCount(0);
      await homeCard(page, "Task board").getByRole("button", { name: "Card actions" }).click();
      await page.getByRole("menuitem", { name: "Undo" }).click();
      await assertPageEntryRestored(page, backend, workspace.workspaceId, boardChat.draftId);
      await openWorkspaceLogo(page);
      await expect(page).toHaveURL(
        new RegExp(`/pages/${encodeURIComponent(boardChat.draftId)}\\?workspaceStart=1$`),
      );

      await openRealHome(page);
      await homeCard(page, "Task board").getByRole("button", { name: "Card actions" }).click();
      await page.getByRole("menuitem", { name: "Remove", exact: true }).click();
      const startRemovedPanel = page
        .getByTestId("chat-card-panel")
        .filter({ hasText: "Card removed" });
      await expect(startRemovedPanel.getByText("Card removed")).toBeVisible({ timeout: 30_000 });
      await openWorkspaceLogo(page);
      await expect(page.getByTestId("workspace-home")).toBeVisible();
      await expect(page.getByText("This page is not available.")).toHaveCount(0);
      await startRemovedPanel.getByRole("button", { name: "Undo" }).click();
      await assertPageEntryRestored(page, backend, workspace.workspaceId, boardChat.draftId);
      await openWorkspaceLogo(page);
      await expect(page).toHaveURL(
        new RegExp(`/pages/${encodeURIComponent(boardChat.draftId)}\\?workspaceStart=1$`),
      );
      expect(seeded.tasks).toHaveLength(3);
    } finally {
      await test.info().attach("chat-card-state-reads.json", {
        body: JSON.stringify(stateReads, null, 2),
        contentType: "application/json",
      });
      await context.close();
    }
  });
});
