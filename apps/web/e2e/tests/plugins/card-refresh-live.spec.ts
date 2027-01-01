import { WORKBENCH_ENV } from "../../helpers/workbench-mode";
import fs from "node:fs";
import path from "node:path";
import { expect, type BrowserContext, type Page } from "@playwright/test";
import { backendFixture as test } from "../../fixtures/backend";
import type { BackendContext } from "../../fixtures/backend";
import { setPageFromChat } from "../../helpers/chat-plugin-card-pages";
import {
  applyDraft,
  createSoloChat,
  createSoloWorkspace,
  getCardState,
  openSoloHome,
  sendAgentCommand,
  setupSoloAdmin,
  waitForCard,
  type SoloChat,
} from "../../helpers/chat-plugin-solo";

const ADMIN = {
  email: "card-refresh-live@demo.dev",
  password: "adminpass123",
  displayName: "Card refresh live owner",
};

const TITLE = "Daily summary";
const SUMMARY =
  "Three open tasks: review the launch plan, confirm the release date, and share the notes.";

function cardPanel(page: Page) {
  return page.getByTestId("chat-card-panel").filter({ hasText: TITLE }).first();
}

async function waitForRefresh(
  context: BrowserContext,
  backend: BackendContext,
  chat: SoloChat,
  predicate: (refresh: NonNullable<ReturnType<typeof refreshForCard>>) => boolean,
  message: string,
): Promise<void> {
  await expect
    .poll(
      async () => {
        const state = await getCardState(context, backend, chat.workspaceId);
        const refresh = refreshForCard(state, chat.draftId);
        return refresh ? predicate(refresh) : false;
      },
      { timeout: 15_000, message },
    )
    .toBe(true);
}

function refreshForCard(state: Awaited<ReturnType<typeof getCardState>>, id: string) {
  return state.cards?.find((card) => card.id === id)?.refresh;
}

function setPersistedRefreshNextAt(backend: BackendContext, id: string, nextAt: string): void {
  const cardsRoot = path.join(backend.tmpDir, ".kandev", "plugins", ".cards");
  for (const owner of fs.readdirSync(cardsRoot, { withFileTypes: true })) {
    if (!owner.isDirectory()) continue;
    const refreshPath = path.join(cardsRoot, owner.name, "refresh.json");
    if (!fs.existsSync(refreshPath)) continue;
    const file = JSON.parse(fs.readFileSync(refreshPath, "utf8")) as {
      cards?: Record<string, { nextAt: string }>;
    };
    const schedule = file.cards?.[id];
    if (!schedule) continue;
    schedule.nextAt = nextAt;
    fs.writeFileSync(refreshPath, `${JSON.stringify(file)}\n`);
    return;
  }
  throw new Error(`Could not find persisted refresh schedule for card ${id}`);
}

test.describe("scheduled card live API journey", () => {
  test("schedules from chat and controls the live server state across card surfaces", async ({
    browser,
    backend,
  }) => {
    test.setTimeout(180_000);

    const backendEnv = {
      KANDEV_FEATURES_AUTH: "true",
      ...WORKBENCH_ENV,
      KANDEV_DATABASE_PATH: path.join(backend.tmpDir, "card-refresh-live-browser.db"),
    };
    await backend.restart(backendEnv);

    let desktopContext: BrowserContext | undefined;
    let phoneContext: BrowserContext | undefined;
    try {
      desktopContext = await browser.newContext({ viewport: { width: 1440, height: 900 } });
      await desktopContext.addInitScript(() => {
        localStorage.setItem("kandev.onboarding.completed", "true");
        localStorage.setItem("theme", "light");
      });
      await setupSoloAdmin(desktopContext, backend, ADMIN);
      const workspace = await createSoloWorkspace(
        desktopContext,
        backend,
        "Card refresh live browser",
      );
      const chat = await createSoloChat(
        desktopContext,
        backend,
        workspace.workspaceId,
        workspace.profileId,
        {
          recipe: "notes",
          title: TITLE,
        },
      );
      const home = await openSoloHome(desktopContext, backend, workspace.workspaceId);
      home.setDefaultTimeout(5_000);
      home.setDefaultNavigationTimeout(15_000);

      await applyDraft(home, backend, chat, TITLE, chat.source);
      const homeCard = cardPanel(home);
      const notes = homeCard.getByRole("textbox", { name: "Notes" });
      await notes.fill(SUMMARY);
      await waitForCard(
        desktopContext,
        backend,
        workspace.workspaceId,
        (state) =>
          state.cards?.find((card) => card.id === chat.draftId)?.saved?.["notes.text"] === SUMMARY,
        "saved summary content should be present before scheduling",
      );

      await sendAgentCommand(home, backend, chat, "set_home_card_refresh_kandev", {
        id: chat.draftId,
        everyMinutes: 30,
        instruction: "Refresh the saved summary from the current open tasks.",
      });
      await waitForRefresh(
        desktopContext,
        backend,
        chat,
        (refresh) => refresh.everyMinutes === 30 && !refresh.paused,
        "the real refresh schedule should be active",
      );

      const timezoneRead = home.waitForRequest((request) => {
        const url = new URL(request.url());
        return (
          request.method() === "GET" &&
          url.pathname === "/api/plugins/chat-card/v1/state" &&
          url.searchParams.get("workspace_id") === workspace.workspaceId &&
          Boolean(url.searchParams.get("timezone"))
        );
      });
      await home.reload();
      const readRequest = await timezoneRead;
      expect(new URL(readRequest.url()).searchParams.get("timezone")).toBeTruthy();
      await expect(home.getByTestId("workspace-home")).toBeVisible({ timeout: 30_000 });
      await expect(cardPanel(home).getByRole("status")).toContainText("Updates every 30 min");
      await expect(cardPanel(home).getByRole("status")).toContainText("First update");
      await expect(cardPanel(home).getByRole("textbox", { name: "Notes" })).toHaveValue(SUMMARY);

      await cardPanel(home).getByRole("button", { name: "Card actions" }).click();
      await home.getByRole("menuitem", { name: "Pause updates" }).click();
      await expect(cardPanel(home).getByRole("status")).toContainText("Updates paused");
      const inlineResume = cardPanel(home).getByRole("button", { name: "Resume" });
      await expect(inlineResume).toBeVisible();
      await waitForRefresh(
        desktopContext,
        backend,
        chat,
        (refresh) => refresh.paused && refresh.pauseReason === "user",
        "the live schedule should persist its paused state",
      );

      setPersistedRefreshNextAt(backend, chat.draftId, new Date(Date.now() - 60_000).toISOString());
      await backend.restart(backendEnv);
      await home.reload();
      await expect(home.getByTestId("workspace-home")).toBeVisible({ timeout: 30_000 });
      await expect(cardPanel(home).getByRole("status")).toContainText("Updates paused");
      await cardPanel(home).getByRole("button", { name: "Resume" }).click();
      await expect(cardPanel(home).getByRole("status")).toContainText("Updates every 30 min");
      await waitForRefresh(
        desktopContext,
        backend,
        chat,
        (refresh) => !refresh.paused && Date.parse(refresh.nextAt) > Date.now(),
        "resuming a past-due schedule should move its next update into the future",
      );
      const resumedState = await getCardState(desktopContext, backend, workspace.workspaceId);
      expect(refreshForCard(resumedState, chat.draftId)?.updatedAt).toBeUndefined();
      expect(
        resumedState.cards?.find((card) => card.id === chat.draftId)?.saved?.["notes.text"],
      ).toBe(SUMMARY);

      phoneContext = await browser.newContext({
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
      const phone = await phoneContext.newPage();
      phone.setDefaultTimeout(5_000);
      phone.setDefaultNavigationTimeout(15_000);
      await phone.goto(`${backend.frontendUrl}/?workspaceId=${workspace.workspaceId}`);
      await expect(phone.getByTestId("workspace-home")).toBeVisible({ timeout: 30_000 });
      await phone.getByTestId("chat-card-row").filter({ hasText: TITLE }).tap();
      const fullView = phone.getByTestId("chat-card-full-view");
      await expect(fullView).toBeVisible();
      const phoneCard = fullView.getByTestId("chat-card-panel").filter({ hasText: TITLE }).first();
      await expect(phoneCard.getByRole("status")).toContainText("Updates every 30 min");
      await phoneCard.getByRole("button", { name: "Card actions" }).tap();
      await phone.getByRole("menuitem", { name: "Pause updates" }).tap();
      await expect(phoneCard.getByRole("status")).toContainText("Updates paused");
      await expect(phoneCard.getByRole("button", { name: "Resume" })).toBeVisible();
      await phoneCard.getByRole("button", { name: "Card actions" }).tap();
      await phone.getByRole("menuitem", { name: "Resume updates" }).tap();
      await expect(phoneCard.getByRole("status")).toContainText("Updates every 30 min");
      await waitForRefresh(
        phoneContext,
        backend,
        chat,
        (refresh) => !refresh.paused && !refresh.error,
        "the phone action should resume the real schedule",
      );

      await setPageFromChat(home, backend, chat, true);
      await home.goto(`${backend.frontendUrl}/pages/${chat.draftId}`);
      const pageFrame = home.getByTestId("chat-card-page-frame");
      await expect(pageFrame).toBeVisible({ timeout: 30_000 });
      await expect(pageFrame.getByRole("status")).toContainText("Updates every 30 min");
      await home.getByRole("button", { name: "Card actions" }).click();
      await home.getByRole("menuitem", { name: "Stop updates" }).click();
      await expect(pageFrame.getByRole("status")).toHaveCount(0);
      await expect
        .poll(() =>
          getCardState(desktopContext!, backend, workspace.workspaceId).then((state) =>
            refreshForCard(state, chat.draftId),
          ),
        )
        .toBeUndefined();
    } finally {
      await phoneContext?.close();
      await desktopContext?.close();
      await backend.restart();
    }
  });
});
