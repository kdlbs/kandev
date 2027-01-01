import { WORKBENCH_ENV } from "../../helpers/workbench-mode";
import fs from "node:fs";
import path from "node:path";
import { devices, expect, type Locator, type Page } from "@playwright/test";
import { backendFixture as test } from "../../fixtures/backend";
import { installFakeRefreshApi, type FakeRefreshRef } from "../../helpers/chat-card-refresh-fake";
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

const NEXT_AT = "2027-01-02T09:30:00Z";
const STATES: Array<{ name: string; refresh?: ChatCardRefresh; status?: string }> = [
  { name: "no-schedule" },
  {
    name: "scheduled",
    refresh: {
      everyMinutes: 120,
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

async function expectTouchHeight(control: Locator, label: string): Promise<number> {
  const height = await control.evaluate((element) => element.getBoundingClientRect().height);
  expect(height, `${label} should have a 44px touch target`).toBeGreaterThanOrEqual(44);
  return height;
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
    const todo = await createSoloChat(
      setupContext,
      backend,
      workspace.workspaceId,
      workspace.profileId,
      { recipe: "todo", title: "Daily to-dos" },
    );
    const setupPage = await openSoloHome(setupContext, backend, workspace.workspaceId);
    await applyDraft(setupPage, backend, todo, "Daily to-dos", todo.source);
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
    await setPageFromChat(setupPage, backend, todo, true);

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
    await installFakeRefreshApi(context, workspace.workspaceId, todo.draftId, refresh);
    await page.reload();
    await expect(page.getByTestId("workspace-home")).toBeVisible();
    const cardPage = await context.newPage();
    await cardPage.setViewportSize({ width: 390, height: 844 });
    await cardPage.goto(`${backend.frontendUrl}/pages/${todo.draftId}`);
    await expect(cardPage.getByTestId("chat-card-page-frame")).toBeVisible();

    for (const item of STATES) {
      refresh.value = item.refresh;
      await page.reload();
      await cardPage.reload();
      await expect(page.getByTestId("workspace-home")).toBeVisible();
      await expect(cardPage.getByTestId("chat-card-page-frame")).toBeVisible();
      const homeCard = await openHomeCard(page, "Daily to-dos");
      const pageCard = cardPage.getByTestId("chat-card-page-frame");
      for (const card of [homeCard, pageCard]) {
        if (item.status) await expect(card.getByText(item.status, { exact: true })).toBeVisible();
        const stop = card.getByRole("button", { name: "Stop updates" });
        if (item.refresh) await expect(stop).toBeVisible();
        else await expect(stop).toHaveCount(0);
      }
      if (item.refresh) {
        await expectTouchHeight(homeCard.getByRole("button", { name: /Pause|Resume/ }), "Pause");
        await expectTouchHeight(
          homeCard.getByRole("button", { name: "Stop updates" }),
          "Stop updates",
        );
      }
      await capture(page, homeCard, "home", item.name);
      await capture(cardPage, pageCard, "page", item.name);
    }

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
