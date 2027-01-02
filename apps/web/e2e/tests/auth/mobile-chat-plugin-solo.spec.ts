import { WORKBENCH_ENV } from "../../helpers/workbench-mode";
import path from "node:path";
import { devices, expect, type Locator, type Page } from "@playwright/test";
import { backendFixture as test } from "../../fixtures/backend";
import { login } from "../../helpers/auth";
import {
  RENDER_CRASH_SOURCE,
  addHomeCard,
  applyDraft,
  assertSeededFakeCompilerOnly,
  captureHomeCardScreenshots,
  expectLocatedTypeDiagnostic,
  brokenCheck,
  cardPost,
  checkSource,
  createSoloChat,
  createSoloWorkspace,
  getCardState,
  openSoloHome,
  sendAgentCommand,
  sendChatMessage,
  setupSoloAdmin,
  waitForCard,
} from "../../helpers/chat-plugin-solo";

const ADMIN = {
  email: "chat-plugin-solo-mobile@demo.dev",
  password: "adminpass123",
  displayName: "Solo Mobile",
};
const FAILED_TEXT = "This card couldn't load. Undo the change, or ask the agent to fix it.";
const RENAMED = "Renamed mobile agent with a longer title";
const LONG_HOME_TITLE = "Phone card title long enough to check the full label in the narrow layout";

async function choosePhoneCardAction(page: Page, panel: Locator, name: "Undo" | "Remove") {
  await panel.getByRole("button", { name: "Card actions" }).tap();
  await page.getByRole("menuitem", { name }).tap();
}

async function expectPhoneCardMenu(page: Page, panel: Locator, undo: boolean) {
  await panel.getByRole("button", { name: "Card actions" }).tap();
  if (undo) await expect(page.getByRole("menuitem", { name: "Undo" })).toBeVisible();
  else await expect(page.getByRole("menuitem", { name: "Undo" })).toHaveCount(0);
  await expect(page.getByRole("menuitem", { name: "Remove" })).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(page.getByRole("menu")).toHaveCount(0);
}

test.describe.serial("private chat card solo phone", () => {
  test.beforeAll(async ({ backend }) => {
    await backend.restart({
      KANDEV_FEATURES_AUTH: "true",
      ...WORKBENCH_ENV,
      KANDEV_DATABASE_PATH: path.join(backend.tmpDir, "chat-plugin-solo-mobile.db"),
    });
  });

  test.afterAll(async ({ backend }) => {
    await backend.restart();
  });

  test("edits, recovers from failures, undoes and reloads the phone card", async ({
    browser,
    backend,
  }) => {
    test.setTimeout(180_000);
    const context = await browser.newContext({
      deviceScaleFactor: 1,
      hasTouch: true,
      isMobile: true,
      viewport: { width: 390, height: 844 },
      baseURL: backend.frontendUrl,
    });
    await context.addInitScript(() => {
      localStorage.setItem("kandev.onboarding.completed", "true");
    });
    try {
      await setupSoloAdmin(context, backend, ADMIN);
      const workspace = await createSoloWorkspace(context, backend, "Solo mobile");
      const chat = await createSoloChat(
        context,
        backend,
        workspace.workspaceId,
        workspace.profileId,
      );
      const page = await openSoloHome(context, backend, workspace.workspaceId);
      const row = page.getByTestId("chat-card-row");
      const panel = page.getByTestId("chat-card-panel");

      await applyDraft(page, backend, chat, "My agent", chat.source);
      await expect(row).toBeVisible({ timeout: 30_000 });
      await expect(row).toContainText("My agent");
      await row.tap();
      await expect(panel).toBeVisible({ timeout: 30_000 });
      await expect(panel.getByText("My agent", { exact: true })).toBeVisible();
      await expect(panel.getByText("mock-fast", { exact: true })).toBeVisible();
      await expect(panel.getByText(/Waiting for input|Idle|Completed/).first()).toBeVisible();
      await expect(panel.getByRole("button", { name: "Open chat" })).toBeVisible();
      await expect(panel.getByRole("button", { name: "Card actions" })).toBeVisible();
      await expect(panel.locator('[data-slot="card"]')).toHaveCount(0);
      await expect(page.getByRole("button", { name: "Back" })).toBeVisible();
      await expect(page.getByTestId("chat-card-full-view")).toBeVisible();
      await page.getByRole("button", { name: "Back" }).tap();
      await expect(page.getByTestId("chat-card-full-view")).toHaveCount(0);
      const initial = await getCardState(context, backend, workspace.workspaceId);
      expect(initial.card?.title).toBe("My agent");
      expect(initial.last?.status).toBe("applied");

      await applyDraft(page, backend, chat, RENAMED, chat.source);
      await expect(row).toContainText(RENAMED, { timeout: 30_000 });
      await row.tap();
      await expect(panel.getByText(RENAMED, { exact: true })).toBeVisible({ timeout: 30_000 });
      await expect(panel.getByText("My agent", { exact: true })).toHaveCount(0);
      await expect(panel.getByRole("button", { name: "Card actions" })).toBeVisible();
      await page.getByRole("button", { name: "Back" }).tap();
      const renamed = await getCardState(context, backend, workspace.workspaceId);
      expect(renamed.card?.title).toBe(RENAMED);
      expect(renamed.canUndo).toBe(true);

      const broken = await brokenCheck(
        page,
        backend,
        chat,
        RENAMED,
        chat.source.replace('<Badge variant="secondary">', '<Badge variant="loud">'),
      );
      expect(broken.ok).toBe(false);
      expect(broken.diagnostics?.length ?? 0).toBeGreaterThan(0);
      expectLocatedTypeDiagnostic(broken.diagnostics);
      const afterBroken = await getCardState(context, backend, workspace.workspaceId);
      expect(afterBroken.card?.title).toBe(RENAMED);
      expect(afterBroken.card?.digest).toBe(renamed.card?.digest);
      await expect(row).toContainText(RENAMED);
      await row.tap();
      await expect(panel.getByRole("button", { name: "Open chat" })).toBeVisible();
      await page.getByRole("button", { name: "Back" }).tap();

      await page.route(/\/api\/plugins\/chat-card\/v1\/module\//, (route) =>
        route.fulfill({
          status: 503,
          contentType: "application/json",
          body: JSON.stringify({ code: "unavailable" }),
        }),
      );
      await page.reload();
      await expect(page.getByTestId("workspace-home")).toBeVisible({ timeout: 30_000 });
      await expect(panel).toBeVisible({ timeout: 30_000 });
      await expect(panel.getByText(RENAMED, { exact: true })).toBeVisible();
      await expect(panel.getByText(FAILED_TEXT, { exact: true })).toBeVisible();
      await expect(panel.getByRole("button", { name: "Card actions" })).toBeVisible();
      await expect(row).toHaveCount(0);
      await page.unroute(/\/api\/plugins\/chat-card\/v1\/module\//);
      await page.reload();
      await expect(page.getByTestId("workspace-home")).toBeVisible({ timeout: 30_000 });
      await expect(row).toContainText(RENAMED, { timeout: 30_000 });
      await row.tap();
      await expect(panel.getByText(RENAMED, { exact: true })).toBeVisible({ timeout: 30_000 });
      await expect(panel.getByText("mock-fast", { exact: true })).toBeVisible();
      await page.getByRole("button", { name: "Back" }).tap();

      const beforeCrash = await getCardState(context, backend, workspace.workspaceId);
      const crashCheck = await checkSource(
        page,
        backend,
        chat,
        "Crashing phone card",
        RENDER_CRASH_SOURCE,
      );
      expect(crashCheck.ok).toBe(true);
      const crashApply = (await sendAgentCommand(page, backend, chat, "apply_home_card_kandev", {
        requestId: `e2e-phone-crash-${Date.now()}`,
        id: chat.draftId,
        draft: crashCheck.revision,
        digest: crashCheck.digest,
        baseSelection: beforeCrash.revision,
      })) as { pending?: unknown };
      expect(crashApply.pending).toBeTruthy();
      const crashed = await waitForCard(
        context,
        backend,
        workspace.workspaceId,
        (state) =>
          !state.pending &&
          state.card?.title === "Crashing phone card" &&
          state.card?.digest === crashCheck.digest &&
          state.last?.status === "applied",
        "crashing phone candidate should become the card and be caught by the boundary",
      );
      expect(crashed.canUndo).toBe(true);
      await expect(row).toContainText("Crashing phone card", { timeout: 30_000 });
      await row.tap();
      await expect(panel.getByText("Crashing phone card", { exact: true })).toBeVisible();
      await expect(panel.getByText(FAILED_TEXT, { exact: true })).toBeVisible();
      await expect(panel.getByRole("button", { name: "Card actions" })).toBeVisible();
      await expect(panel.getByRole("link", { name: "Open chat" })).toBeVisible();
      const undoTarget = await getCardState(context, backend, workspace.workspaceId);
      await choosePhoneCardAction(page, panel, "Undo");
      const restored = await waitForCard(
        context,
        backend,
        workspace.workspaceId,
        (state) =>
          !state.pending && state.card?.title === RENAMED && state.last?.status === "restored",
        "undo must restore the previous phone card after a render crash",
      );
      expect(restored.canUndo).toBe(true);
      expect(restored.revision).toBe(undoTarget.revision + 1);
      await expect(page.getByTestId("chat-card-full-view")).toHaveCount(0, { timeout: 30_000 });
      await expect(row).toContainText(RENAMED, { timeout: 30_000 });
      await row.tap();
      await expect(panel.getByText(RENAMED, { exact: true })).toBeVisible();
      await expect(panel.getByText("Crashing phone card", { exact: true })).toHaveCount(0);
      await expect(panel.getByRole("button", { name: "Open chat" })).toBeVisible();
      await expectPhoneCardMenu(page, panel, true);
      await expect(panel.getByRole("button", { name: "Back" })).toBeVisible();

      const repeatUndo = await cardPost(context, backend, "undo", {
        workspaceId: workspace.workspaceId,
        revision: undoTarget.revision,
        requestId: `e2e-phone-repeat-${Date.now()}`,
      });
      expect(repeatUndo.status).toBe(409);
      expect(repeatUndo.body).toContain("conflict");
      const unchanged = await getCardState(context, backend, workspace.workspaceId);
      expect(unchanged.card?.title).toBe(RENAMED);
      expect(unchanged.canUndo).toBe(true);

      await panel.getByRole("button", { name: "Open chat" }).tap();
      const dialog = page.getByRole("dialog");
      await expect(dialog).toBeVisible({ timeout: 15_000 });
      await sendChatMessage(dialog, page, 'e2e:message("Phone chat still works")');
      await expect(dialog.getByText("Phone chat still works").first()).toBeVisible({
        timeout: 30_000,
      });
      await page.keyboard.press("Escape");
      await expect(page.getByRole("dialog")).toHaveCount(0, { timeout: 15_000 });
      await expect(page.getByTestId("chat-card-full-view")).toBeVisible();
      await expect(panel.getByText(RENAMED, { exact: true })).toBeVisible();
      await page.getByRole("button", { name: "Back" }).tap();
      await expect(row).toContainText(RENAMED);

      await page.evaluate(() => localStorage.setItem("theme", "dark"));
      await page.reload();
      await expect(page.getByTestId("workspace-home")).toBeVisible({ timeout: 30_000 });
      await expect(row).toContainText(RENAMED, { timeout: 30_000 });
      await row.tap();
      await expect(panel.getByText("mock-fast", { exact: true })).toBeVisible();
      await expect(panel.getByRole("button", { name: "Open chat" })).toBeVisible();
      await expect(page.locator("html")).toHaveClass(/dark/);
      await page.getByRole("button", { name: "Back" }).tap();
      assertSeededFakeCompilerOnly(backend);
    } finally {
      await context.close();
    }
  });

  test("removes the phone card from its menu, undoes it and hides the removed row on reload", async ({
    browser,
    backend,
  }) => {
    test.setTimeout(180_000);
    const context = await browser.newContext({
      ...devices["Pixel 5"],
      baseURL: backend.frontendUrl,
    });
    await context.addInitScript(() => {
      localStorage.setItem("kandev.onboarding.completed", "true");
    });
    try {
      await login(context, backend.baseUrl, ADMIN);
      const workspace = await createSoloWorkspace(context, backend, "Solo mobile removal");
      const chat = await createSoloChat(
        context,
        backend,
        workspace.workspaceId,
        workspace.profileId,
      );
      const page = await openSoloHome(context, backend, workspace.workspaceId);
      const row = page.getByTestId("chat-card-row");
      await applyDraft(page, backend, chat, "Only phone card", chat.source);
      await expect(row).toContainText("Only phone card", { timeout: 30_000 });
      await row.tap();
      const panel = page.getByTestId("chat-card-panel");
      await expect(panel.getByText("Only phone card", { exact: true })).toBeVisible();
      await expectPhoneCardMenu(page, panel, true);
      await choosePhoneCardAction(page, panel, "Remove");
      const removed = await waitForCard(
        context,
        backend,
        workspace.workspaceId,
        (state) =>
          !state.pending &&
          !state.card &&
          state.last?.kind === "remove" &&
          state.last?.status === "removed",
        "the phone card menu Remove must take the only card off Home",
      );
      expect(removed.canUndo).toBe(true);
      await expect(page.getByTestId("chat-card-full-view")).toHaveCount(0, { timeout: 30_000 });
      const removedPanel = page.getByTestId("chat-card-panel");
      await expect(removedPanel.getByText("Card removed", { exact: true })).toBeVisible();
      await expect(page.locator('[data-testid="chat-card-panel"][data-slot="card"]')).toBeVisible();
      const undo = removedPanel.getByRole("button", { name: "Undo" });
      await expect(undo).toBeVisible();
      const undoBox = await undo.boundingBox();
      expect(undoBox!.height).toBeGreaterThanOrEqual(44);
      await undo.tap();
      const restored = await waitForCard(
        context,
        backend,
        workspace.workspaceId,
        (state) =>
          !state.pending &&
          state.card?.title === "Only phone card" &&
          state.last?.status === "restored",
        "Undo on the removed phone row must restore the card through its browser trial",
      );
      // createSoloChat publishes in one call before applyDraft replaces it, so History retains it.
      expect(restored.canUndo).toBe(true);
      await expect(row).toContainText("Only phone card", { timeout: 30_000 });

      await row.tap();
      await expect(panel.getByText("Only phone card", { exact: true })).toBeVisible();
      await choosePhoneCardAction(page, panel, "Remove");
      const removedAgain = await waitForCard(
        context,
        backend,
        workspace.workspaceId,
        (state) => !state.pending && !state.card && state.last?.status === "removed",
        "Remove works again after the phone card returned",
      );
      expect(removedAgain.canUndo).toBe(true);
      await expect(page.getByText("Card removed", { exact: true })).toBeVisible();
      await page.reload();
      await expect(page.getByTestId("workspace-home")).toBeVisible({ timeout: 30_000 });
      await expect(page.getByTestId("chat-card-panel")).toHaveCount(0, { timeout: 30_000 });
      await expect(row).toHaveCount(0);
      await expect(page.locator("[data-home-column]")).toHaveClass(/max-w-2xl/);

      const chatUndo = (await sendAgentCommand(page, backend, chat, "undo_home_card_kandev", {
        requestId: `e2e-phone-chat-undo-${Date.now()}`,
        id: chat.draftId,
        baseSelection: removedAgain.revision,
      })) as { pending?: unknown };
      expect(chatUndo.pending).toBeTruthy();
      await waitForCard(
        context,
        backend,
        workspace.workspaceId,
        (state) =>
          !state.pending &&
          state.card?.title === "Only phone card" &&
          state.last?.status === "restored",
        "chat undo must restore the removed phone card through the open browser",
      );
      await expect(row).toContainText("Only phone card", { timeout: 30_000 });
      assertSeededFakeCompilerOnly(backend);
    } finally {
      await context.close();
    }
  });

  test("keeps failed phone cards between live rows and opens the selected card", async ({
    browser,
    backend,
  }) => {
    test.setTimeout(180_000);
    const context = await browser.newContext({
      deviceScaleFactor: 1,
      hasTouch: true,
      isMobile: true,
      viewport: { width: 390, height: 844 },
      baseURL: backend.frontendUrl,
    });
    await context.addInitScript(() => {
      localStorage.setItem("kandev.onboarding.completed", "true");
    });
    try {
      await login(context, backend.baseUrl, ADMIN);
      const workspace = await createSoloWorkspace(context, backend, "Solo mobile several");
      const chat = await createSoloChat(
        context,
        backend,
        workspace.workspaceId,
        workspace.profileId,
      );
      const page = await openSoloHome(context, backend, workspace.workspaceId);
      await applyDraft(page, backend, chat, LONG_HOME_TITLE, chat.source);
      await captureHomeCardScreenshots(page, "phone-long-title", test.info(), async () => {
        await expect(page.getByTestId("chat-card-row")).toContainText(LONG_HOME_TITLE);
      });
      const phoneTwoId = await addHomeCard(page, backend, chat, "Phone two");
      await addHomeCard(page, backend, chat, "Phone three");
      const stateBeforeFailure = await getCardState(context, backend, workspace.workspaceId);
      const failedDigest = stateBeforeFailure.cards?.find((card) => card.id === phoneTwoId)?.card
        ?.digest;
      expect(failedDigest).toBeTruthy();
      const failSecondModule = (url: URL) => url.pathname.endsWith(`/module/${failedDigest}`);
      await page.route(failSecondModule, (route) =>
        route.fulfill({
          status: 503,
          contentType: "application/json",
          body: JSON.stringify({ code: "unavailable" }),
        }),
      );
      await page.reload();
      await expect(page.getByTestId("workspace-home")).toBeVisible({ timeout: 30_000 });
      const rows = page.getByTestId("chat-card-row");
      await expect(rows).toHaveCount(2, { timeout: 30_000 });
      await expect(rows.nth(0)).toContainText(LONG_HOME_TITLE);
      await expect(rows.nth(1)).toContainText("Phone three");
      const failedPanel = page.getByTestId("chat-card-panel").filter({ hasText: FAILED_TEXT });
      await expect(failedPanel).toBeVisible();
      const [firstRowBox, failedBox, lastRowBox] = await Promise.all([
        rows.nth(0).boundingBox(),
        failedPanel.boundingBox(),
        rows.nth(1).boundingBox(),
      ]);
      expect(failedBox!.y).toBeGreaterThan(firstRowBox!.y + firstRowBox!.height);
      expect(lastRowBox!.y).toBeGreaterThan(failedBox!.y + failedBox!.height);
      await captureHomeCardScreenshots(page, "phone-failed-between", test.info(), async () => {
        await expect(page.getByTestId("chat-card-row")).toHaveCount(2);
        const screenshotFailedPanel = page
          .getByTestId("chat-card-panel")
          .filter({ hasText: FAILED_TEXT });
        await expect(screenshotFailedPanel).toBeVisible();
        const retry = screenshotFailedPanel.getByRole("button", { name: "Try again" });
        await expect(retry).toBeVisible();
        const retryBox = await retry.boundingBox();
        expect(retryBox!.height).toBeGreaterThanOrEqual(44);
      });
      await rows.nth(1).tap();
      const panel = page.getByTestId("chat-card-full-view").getByTestId("chat-card-panel");
      await expect(panel.getByText("Phone three", { exact: true })).toBeVisible();
      await page.getByRole("button", { name: "Back" }).tap();
      await expect(page.getByTestId("chat-card-full-view")).toHaveCount(0);
      await page.unroute(failSecondModule);
      await page.reload();
      await expect(page.getByTestId("workspace-home")).toBeVisible({ timeout: 30_000 });
      await expect(rows).toHaveCount(3, { timeout: 30_000 });
      await expect(rows.filter({ hasText: "Phone two" })).toBeVisible();
      const state = await getCardState(context, backend, workspace.workspaceId);
      expect(state.cards?.filter((card) => card.card && !card.removed)).toHaveLength(3);
      const [scrollWidth, clientWidth] = await page
        .locator("html")
        .evaluate((element) => [element.scrollWidth, element.clientWidth]);
      expect(scrollWidth).toBeLessThanOrEqual(clientWidth);
      assertSeededFakeCompilerOnly(backend);
    } finally {
      await context.close();
    }
  });
});
