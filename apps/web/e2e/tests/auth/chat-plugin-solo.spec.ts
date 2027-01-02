import { WORKBENCH_ENV } from "../../helpers/workbench-mode";
import path from "node:path";
import { expect } from "@playwright/test";
import { backendFixture as test } from "../../fixtures/backend";
import { login } from "../../helpers/auth";
import {
  RENDER_CRASH_SOURCE,
  TASKS_BOARD_SOURCE,
  addHomeCard,
  applyDraft,
  applyDraftForApproval,
  assertSeededFakeCompilerOnly,
  captureHomeCardScreenshots,
  expectLocatedTypeDiagnostic,
  brokenCheck,
  cardPost,
  chooseCardAction,
  checkSource,
  createSoloChat,
  createSoloWorkspace,
  expectCardMenu,
  getCardState,
  openSoloHome,
  sendAgentCommand,
  sendChatMessage,
  setupSoloAdmin,
  waitForCard,
} from "../../helpers/chat-plugin-solo";

const ADMIN = {
  email: "chat-plugin-solo-desktop@demo.dev",
  password: "adminpass123",
  displayName: "Solo Owner",
};
const FAILED_TEXT = "This card couldn't load. Undo the change, or ask the agent to fix it.";
const RENAMED = "Renamed agent with a longer name";
const LONG_HOME_TITLE =
  "A very long Home card title to verify truncation in the compact card column";

test.describe.serial("private chat card solo desktop", () => {
  test.beforeAll(async ({ backend }) => {
    await backend.restart({
      KANDEV_FEATURES_AUTH: "true",
      ...WORKBENCH_ENV,
      KANDEV_DATABASE_PATH: path.join(backend.tmpDir, "chat-plugin-solo-desktop.db"),
    });
  });

  test.afterAll(async ({ backend }) => {
    await backend.restart();
  });

  test("edits, recovers from failures, undoes and reloads the private card", async ({
    browser,
    backend,
  }) => {
    test.setTimeout(180_000);
    const context = await browser.newContext({
      baseURL: backend.frontendUrl,
      viewport: { width: 1440, height: 900 },
    });
    await context.addInitScript(() => {
      localStorage.setItem("kandev.onboarding.completed", "true");
    });
    try {
      await setupSoloAdmin(context, backend, ADMIN);
      const workspace = await createSoloWorkspace(context, backend, "Solo desktop");
      const chat = await createSoloChat(
        context,
        backend,
        workspace.workspaceId,
        workspace.profileId,
      );
      const page = await openSoloHome(context, backend, workspace.workspaceId);
      const panel = page.getByTestId("chat-card-panel");

      await applyDraft(page, backend, chat, LONG_HOME_TITLE, chat.source);
      await expect(panel).toBeVisible({ timeout: 30_000 });
      await expect(panel.getByText(LONG_HOME_TITLE, { exact: true })).toBeVisible();
      await expect(panel.getByText("mock-fast", { exact: true })).toBeVisible();
      await expect(panel.getByText(/Waiting for input|Idle|Completed/).first()).toBeVisible();
      await expect(panel.getByRole("button", { name: "Open chat" })).toBeVisible();
      await expectCardMenu(page, panel, true);
      const initial = await getCardState(context, backend, workspace.workspaceId);
      expect(initial.card?.title).toBe(LONG_HOME_TITLE);
      expect(initial.last?.status).toBe("applied");
      expect(initial.canUndo).toBe(true);
      await captureHomeCardScreenshots(page, "desktop-long-title", test.info(), async () => {
        await expect(panel.getByText(LONG_HOME_TITLE, { exact: true })).toBeVisible();
        await expect(panel.getByRole("button", { name: "Open chat" })).toBeVisible();
      });

      await applyDraft(page, backend, chat, RENAMED, chat.source);
      await expect(panel.getByText(RENAMED, { exact: true })).toBeVisible({ timeout: 30_000 });
      await expect(panel.getByText("My agent", { exact: true })).toHaveCount(0);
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
      expect(afterBroken.revision).toBe(renamed.revision);
      await expect(panel.getByText(RENAMED, { exact: true })).toBeVisible();
      await expect(panel.getByRole("button", { name: "Open chat" })).toBeVisible();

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
      await expectCardMenu(page, panel, true);
      await page.unroute(/\/api\/plugins\/chat-card\/v1\/module\//);
      await page.reload();
      await expect(page.getByTestId("workspace-home")).toBeVisible({ timeout: 30_000 });
      await expect(panel.getByText(RENAMED, { exact: true })).toBeVisible({ timeout: 30_000 });
      await expect(panel.getByRole("button", { name: "Open chat" })).toBeVisible();
      await expect(panel.getByText("mock-fast", { exact: true })).toBeVisible();

      const beforeCrash = await getCardState(context, backend, workspace.workspaceId);
      const crashCheck = await checkSource(
        page,
        backend,
        chat,
        "Crashing card",
        RENDER_CRASH_SOURCE,
      );
      expect(crashCheck.ok).toBe(true);
      const crashApply = (await sendAgentCommand(page, backend, chat, "apply_home_card_kandev", {
        requestId: `e2e-crash-${Date.now()}`,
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
          state.card?.title === "Crashing card" &&
          state.card?.digest === crashCheck.digest &&
          state.last?.status === "applied",
        "crashing candidate should become the card and then be caught by the core boundary",
      );
      expect(crashed.canUndo).toBe(true);
      await expect(panel.getByText("Crashing card", { exact: true })).toBeVisible({
        timeout: 30_000,
      });
      await expect(panel.getByText(FAILED_TEXT, { exact: true })).toBeVisible();
      await expect(panel.getByRole("button", { name: "Card actions" })).toBeVisible();
      await expect(panel.getByRole("link", { name: "Open chat" })).toBeVisible();
      await expect(page.getByTestId("workspace-home-composer")).toBeVisible();

      const undoTarget = await getCardState(context, backend, workspace.workspaceId);
      const menuButton = panel.getByRole("button", { name: "Card actions" });
      await menuButton.focus();
      await page.keyboard.press("Enter");
      const undoItem = page.getByRole("menuitem", { name: "Undo" });
      await expect(undoItem).toBeVisible();
      await expect(undoItem).toBeFocused();
      await page.keyboard.press("Enter");
      const restored = await waitForCard(
        context,
        backend,
        workspace.workspaceId,
        (state) =>
          !state.pending && state.card?.title === RENAMED && state.last?.status === "restored",
        "undo must restore the previous card after a render crash",
      );
      expect(restored.canUndo).toBe(true);
      expect(restored.revision).toBe(undoTarget.revision + 1);
      await expect(panel.getByText(RENAMED, { exact: true })).toBeVisible({ timeout: 30_000 });
      await expect(panel.getByText("Crashing card", { exact: true })).toHaveCount(0);
      await expect(panel.getByRole("button", { name: "Open chat" })).toBeVisible();
      await expect(panel.getByRole("button", { name: "Undo" })).toHaveCount(0);

      const repeatUndo = await cardPost(context, backend, "undo", {
        workspaceId: workspace.workspaceId,
        revision: undoTarget.revision,
        requestId: `e2e-repeat-${Date.now()}`,
      });
      expect(repeatUndo.status).toBe(409);
      expect(repeatUndo.body).toContain("conflict");
      const unchanged = await getCardState(context, backend, workspace.workspaceId);
      expect(unchanged.card?.title).toBe(RENAMED);
      expect(unchanged.revision).toBe(restored.revision);
      expect(unchanged.canUndo).toBe(true);

      await panel.getByRole("button", { name: "Open chat" }).click();
      const dialog = page.getByRole("dialog");
      await expect(dialog).toBeVisible({ timeout: 15_000 });
      await sendChatMessage(dialog, page, 'e2e:message("Chat still works")');
      await expect(dialog.getByText("Chat still works").first()).toBeVisible({ timeout: 30_000 });
      await page.keyboard.press("Escape");
      await expect(page.getByRole("dialog")).toHaveCount(0, { timeout: 15_000 });
      await expect(panel.getByText(RENAMED, { exact: true })).toBeVisible();

      await page.evaluate(() => localStorage.setItem("theme", "dark"));
      await page.reload();
      await expect(page.getByTestId("workspace-home")).toBeVisible({ timeout: 30_000 });
      await expect(panel.getByText(RENAMED, { exact: true })).toBeVisible({ timeout: 30_000 });
      await expect(panel.getByRole("button", { name: "Open chat" })).toBeVisible();
      await expect(panel.getByText("mock-fast", { exact: true })).toBeVisible();
      await expect(page.locator("html")).toHaveClass(/dark/);
      assertSeededFakeCompilerOnly(backend);
    } finally {
      await context.close();
    }
  });

  test("keeps a pending Allow panel beside live cards on desktop and below them on phone", async ({
    browser,
    backend,
  }) => {
    test.setTimeout(180_000);
    const context = await browser.newContext({
      baseURL: backend.frontendUrl,
      viewport: { width: 1440, height: 900 },
    });
    await context.addInitScript(() => {
      localStorage.setItem("kandev.onboarding.completed", "true");
    });
    try {
      await login(context, backend.baseUrl, ADMIN);
      const workspace = await createSoloWorkspace(context, backend, "Solo approval siblings");
      const chat = await createSoloChat(
        context,
        backend,
        workspace.workspaceId,
        workspace.profileId,
        { recipe: "tasks", title: "Pending tasks" },
      );
      const page = await openSoloHome(context, backend, workspace.workspaceId);
      await addHomeCard(page, backend, chat, "Live sibling");
      await applyDraftForApproval(
        page,
        backend,
        chat,
        "Tasks waiting approval",
        TASKS_BOARD_SOURCE,
      );
      await page.reload();
      await expect(page.getByTestId("workspace-home")).toBeVisible({ timeout: 30_000 });

      const approvalPanel = page
        .getByTestId("chat-card-panel")
        .filter({ hasText: "Tasks waiting approval" });
      const side = page.getByTestId("chat-card-side");
      const livePanel = side.getByTestId("chat-card-panel").filter({ hasText: "Live sibling" });
      await expect(side.getByTestId("chat-card-panel")).toHaveCount(2);
      await expect(side.getByText("Live sibling", { exact: true })).toBeVisible();
      await expect(livePanel.getByText("mock-fast", { exact: true })).toBeVisible({
        timeout: 30_000,
      });
      await expect(livePanel.getByText(/Waiting for input|Idle|Completed/).first()).toBeVisible();
      await expect(livePanel.getByRole("button", { name: "Open chat" })).toBeVisible();
      await expect(approvalPanel.getByRole("button", { name: "Allow" })).toBeVisible();
      await captureHomeCardScreenshots(page, "desktop-allow-with-live", test.info(), async () => {
        const screenshotSide = page.getByTestId("chat-card-side");
        const screenshotLivePanel = screenshotSide
          .getByTestId("chat-card-panel")
          .filter({ hasText: "Live sibling" });
        await expect(screenshotLivePanel.getByText("mock-fast", { exact: true })).toBeVisible({
          timeout: 30_000,
        });
        await expect(
          screenshotLivePanel.getByText(/Waiting for input|Idle|Completed/).first(),
        ).toBeVisible();
        await expect(screenshotLivePanel.getByRole("button", { name: "Open chat" })).toBeVisible();
        await expect(
          screenshotSide.getByText("Tasks waiting approval", { exact: true }),
        ).toBeVisible();
        await expect(screenshotSide.getByRole("button", { name: "Allow" })).toBeVisible();
        const menuBox = await screenshotLivePanel
          .getByRole("button", { name: "Card actions" })
          .boundingBox();
        expect(menuBox!.height).toBeLessThan(44);
      });

      const phoneContext = await browser.newContext({
        baseURL: backend.frontendUrl,
        viewport: { width: 390, height: 844 },
        deviceScaleFactor: 1,
        isMobile: true,
        hasTouch: true,
      });
      await phoneContext.addInitScript(() => {
        localStorage.setItem("kandev.onboarding.completed", "true");
      });
      try {
        await login(phoneContext, backend.baseUrl, ADMIN);
        const phonePage = await openSoloHome(phoneContext, backend, workspace.workspaceId);
        await phonePage.reload();
        await expect(phonePage.getByTestId("workspace-home")).toBeVisible({ timeout: 30_000 });
        const rows = phonePage.getByTestId("chat-card-row");
        const phoneApprovalPanel = phonePage
          .getByTestId("chat-card-panel")
          .filter({ hasText: "Tasks waiting approval" });
        await expect(rows).toHaveCount(1);
        await expect(rows.first()).toContainText("Live sibling");
        await expect(phoneApprovalPanel.getByRole("button", { name: "Allow" })).toBeVisible();
        await rows.first().tap();
        const phoneLivePanel = phonePage
          .getByTestId("chat-card-full-view")
          .getByTestId("chat-card-panel");
        await expect(phoneLivePanel.getByText("mock-fast", { exact: true })).toBeVisible({
          timeout: 30_000,
        });
        await expect(
          phoneLivePanel.getByText(/Waiting for input|Idle|Completed/).first(),
        ).toBeVisible();
        await expect(phoneLivePanel.getByRole("button", { name: "Open chat" })).toBeVisible();
        await expect(phoneApprovalPanel.getByRole("button", { name: "Allow" })).toBeVisible();
        await phonePage.getByRole("button", { name: "Back" }).tap();
        await captureHomeCardScreenshots(
          phonePage,
          "phone-allow-with-live",
          test.info(),
          async () => {
            await expect(rows.first()).toContainText("Live sibling");
            await expect(phoneApprovalPanel.getByRole("button", { name: "Allow" })).toBeVisible();
          },
        );
        await phoneApprovalPanel.getByRole("button", { name: "Allow" }).tap();
        await waitForCard(
          phoneContext,
          backend,
          workspace.workspaceId,
          (state) => {
            const entry = state.cards?.find((card) => card.id === chat.draftId);
            return Boolean(
              entry?.card?.title === "Tasks waiting approval" &&
              !entry.pending &&
              entry.last?.status === "applied",
            );
          },
          "phone Allow should apply the requested second card before its tab closes",
        );
      } finally {
        await phoneContext.close();
      }
      const applied = await waitForCard(
        context,
        backend,
        workspace.workspaceId,
        (state) => {
          const entry = state.cards?.find((card) => card.id === chat.draftId);
          return Boolean(
            entry?.card?.title === "Tasks waiting approval" &&
            !entry.pending &&
            entry.last?.status === "applied",
          );
        },
        "Allow should apply only the requested second card",
      );
      expect(applied.cards?.find((card) => card.title === "Live sibling")?.card?.title).toBe(
        "Live sibling",
      );
      assertSeededFakeCompilerOnly(backend);
    } finally {
      await context.close();
    }
  });

  test("removes the card from its menu, undoes it once, hides the row on reload and lets chat undo", async ({
    browser,
    backend,
  }) => {
    test.setTimeout(180_000);
    const context = await browser.newContext({
      baseURL: backend.frontendUrl,
      viewport: { width: 1440, height: 900 },
    });
    await context.addInitScript(() => {
      localStorage.setItem("kandev.onboarding.completed", "true");
    });
    try {
      await login(context, backend.baseUrl, ADMIN);
      const workspace = await createSoloWorkspace(context, backend, "Solo desktop removal");
      const chat = await createSoloChat(
        context,
        backend,
        workspace.workspaceId,
        workspace.profileId,
      );
      const page = await openSoloHome(context, backend, workspace.workspaceId);
      const panel = page.getByTestId("chat-card-panel");
      await applyDraft(page, backend, chat, "Only card", chat.source);
      await expect(panel.getByText("Only card", { exact: true })).toBeVisible({ timeout: 30_000 });
      await expect(panel.getByRole("button", { name: "Open chat" })).toBeVisible();

      await chooseCardAction(page, panel, "Remove");
      const removed = await waitForCard(
        context,
        backend,
        workspace.workspaceId,
        (state) =>
          !state.pending &&
          !state.card &&
          state.last?.kind === "remove" &&
          state.last?.status === "removed",
        "the card menu Remove must take the only card off Home",
      );
      expect(removed.canUndo).toBe(true);
      const removedPanel = page.getByTestId("chat-card-panel");
      await expect(removedPanel.getByText("Card removed", { exact: true })).toBeVisible();
      await expect(page.locator('[data-testid="chat-card-panel"][data-slot="card"]')).toBeVisible();
      await expect(removedPanel.getByRole("button", { name: "Undo" })).toBeVisible();
      await expect(removedPanel.getByRole("button", { name: "Card actions" })).toHaveCount(0);

      await removedPanel.getByRole("button", { name: "Undo" }).click();
      const restored = await waitForCard(
        context,
        backend,
        workspace.workspaceId,
        (state) =>
          !state.pending && state.card?.title === "Only card" && state.last?.status === "restored",
        "Undo on the removed row must restore the card through its browser trial",
      );
      expect(restored.canUndo).toBe(false);
      await expect(panel.getByText("Only card", { exact: true })).toBeVisible({ timeout: 30_000 });
      await expect(panel.getByRole("button", { name: "Card actions" })).toBeVisible();
      expect(await panel.evaluate((element) => element.matches(":focus-visible"))).toBe(false);

      await chooseCardAction(page, panel, "Remove");
      const removedAgain = await waitForCard(
        context,
        backend,
        workspace.workspaceId,
        (state) => !state.pending && !state.card && state.last?.status === "removed",
        "Remove works again after the card returned",
      );
      expect(removedAgain.canUndo).toBe(true);
      const keyboardUndo = page
        .getByTestId("chat-card-panel")
        .getByRole("button", { name: "Undo" });
      let undoReachedByTab = false;
      for (let index = 0; index < 80; index += 1) {
        await page.keyboard.press("Tab");
        undoReachedByTab = await keyboardUndo.evaluate(
          (button) => button === document.activeElement,
        );
        if (undoReachedByTab) break;
      }
      expect(undoReachedByTab).toBe(true);
      await page.keyboard.press("Enter");
      const restoredByKeyboard = await waitForCard(
        context,
        backend,
        workspace.workspaceId,
        (state) =>
          !state.pending && state.card?.title === "Only card" && state.last?.status === "restored",
        "keyboard Undo must restore the card through its browser trial",
      );
      expect(restoredByKeyboard.canUndo).toBe(false);
      await expect(panel.getByText("Only card", { exact: true })).toBeVisible({ timeout: 30_000 });
      expect(await panel.evaluate((element) => element.matches(":focus-visible"))).toBe(true);

      await chooseCardAction(page, panel, "Remove");
      const removedForChatUndo = await waitForCard(
        context,
        backend,
        workspace.workspaceId,
        (state) => !state.pending && !state.card && state.last?.status === "removed",
        "the card can be removed again after keyboard Undo",
      );
      expect(removedForChatUndo.canUndo).toBe(true);
      await expect(page.getByText("Card removed", { exact: true })).toBeVisible();
      await page.reload();
      await expect(page.getByTestId("workspace-home")).toBeVisible({ timeout: 30_000 });
      await expect(page.getByTestId("chat-card-panel")).toHaveCount(0, { timeout: 30_000 });
      await expect(page.locator("[data-home-column]")).toHaveClass(/max-w-2xl/);

      const chatUndo = (await sendAgentCommand(page, backend, chat, "undo_home_card_kandev", {
        requestId: `e2e-chat-undo-${Date.now()}`,
        id: chat.draftId,
        baseSelection: removedForChatUndo.revision,
      })) as { pending?: unknown };
      expect(chatUndo.pending).toBeTruthy();
      const restoredByChat = await waitForCard(
        context,
        backend,
        workspace.workspaceId,
        (state) =>
          !state.pending && state.card?.title === "Only card" && state.last?.status === "restored",
        "chat undo must restore the removed card through the open browser",
      );
      expect(restoredByChat.canUndo).toBe(false);
      await expect(panel.getByText("Only card", { exact: true })).toBeVisible({ timeout: 30_000 });
      assertSeededFakeCompilerOnly(backend);
    } finally {
      await context.close();
    }
  });

  test("keeps six cards reachable, isolates failures, and refuses a seventh in chat", async ({
    browser,
    backend,
  }) => {
    test.setTimeout(240_000);
    const context = await browser.newContext({
      baseURL: backend.frontendUrl,
      viewport: { width: 1440, height: 900 },
    });
    await context.addInitScript(() => {
      localStorage.setItem("kandev.onboarding.completed", "true");
    });
    try {
      await login(context, backend.baseUrl, ADMIN);
      const workspace = await createSoloWorkspace(context, backend, "Solo desktop several");
      const chat = await createSoloChat(
        context,
        backend,
        workspace.workspaceId,
        workspace.profileId,
      );
      const page = await openSoloHome(context, backend, workspace.workspaceId);
      const composer = page.getByTestId("workspace-home-composer");
      await expect(composer).toBeVisible();
      const baseline = await composer.boundingBox();
      expect(baseline).not.toBeNull();
      const expectChatStill = async () => {
        const box = await composer.boundingBox();
        expect(Math.abs(box!.y - baseline!.y)).toBeLessThan(2);
        expect(Math.abs(box!.width - baseline!.width)).toBeLessThan(2);
      };
      const expectCardsInWindow = async (count: number) => {
        const side = page.getByTestId("chat-card-side");
        const boxes = await side.getByTestId("chat-card-panel").evaluateAll((elements) =>
          elements.map((element) => {
            const rect = element.getBoundingClientRect();
            return { left: rect.left, right: rect.right };
          }),
        );
        expect(boxes).toHaveLength(count);
        for (const box of boxes) {
          expect(box.left).toBeGreaterThanOrEqual(0);
          expect(box.right).toBeLessThanOrEqual(1440);
        }
        const chatBox = await composer.boundingBox();
        expect(chatBox).not.toBeNull();
        expect(chatBox!.x).toBeGreaterThanOrEqual(0);
        expect(chatBox!.x + chatBox!.width).toBeLessThanOrEqual(1440);
        expect(chatBox!.y).toBeGreaterThanOrEqual(0);
        expect(chatBox!.y + chatBox!.height).toBeLessThanOrEqual(900);
        const widths = await page.evaluate(() => ({
          scrollWidth: document.documentElement.scrollWidth,
          clientWidth: document.documentElement.clientWidth,
        }));
        expect(widths.scrollWidth).toBeLessThanOrEqual(widths.clientWidth);
      };

      await applyDraft(page, backend, chat, "Card one", chat.source);
      await expectChatStill();
      const cardTwoId = await addHomeCard(page, backend, chat, "Card two");
      await expectChatStill();
      const cardTwoPanel = page.getByTestId("chat-card-panel").filter({ hasText: "Card two" });
      await chooseCardAction(page, cardTwoPanel, "Remove");
      await waitForCard(
        context,
        backend,
        workspace.workspaceId,
        (state) => {
          const entry = state.cards?.find((card) => card.id === cardTwoId);
          return Boolean(entry?.removed && !entry.card && entry.last?.status === "removed");
        },
        "removing the second card leaves the first card alone",
      );
      await expectChatStill();
      const removedPanel = page.getByTestId("chat-card-panel").filter({ hasText: "Card removed" });
      await removedPanel.getByRole("button", { name: "Undo" }).click();
      await waitForCard(
        context,
        backend,
        workspace.workspaceId,
        (state) => {
          const entry = state.cards?.find((card) => card.id === cardTwoId);
          return Boolean(entry?.card?.title === "Card two" && entry.last?.status === "restored");
        },
        "Undo restores the second card without changing the others",
      );
      await expectChatStill();
      const twoState = await getCardState(context, backend, workspace.workspaceId);
      const failedDigest = twoState.cards?.find((card) => card.id === cardTwoId)?.card?.digest;
      expect(failedDigest).toBeTruthy();
      expect(twoState.cards?.find((card) => card.id === cardTwoId)?.canUndo).toBe(false);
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
      await addHomeCard(page, backend, chat, "Card three");
      await expectChatStill();
      const side = page.getByTestId("chat-card-side");
      await expectCardsInWindow(3);
      await captureHomeCardScreenshots(page, "desktop-failed-between", test.info(), async () => {
        await expect(side.getByText(FAILED_TEXT, { exact: true })).toBeVisible({ timeout: 30_000 });
        await expect(
          side
            .getByTestId("chat-card-panel")
            .filter({ hasText: "Card one" })
            .getByRole("button", { name: "Open chat" }),
        ).toBeVisible();
        await expect(
          side
            .getByTestId("chat-card-panel")
            .filter({ hasText: "Card three" })
            .getByRole("button", { name: "Open chat" }),
        ).toBeVisible();
      });
      await page.unroute(failSecondModule);
      const failedBetweenPanel = side
        .getByTestId("chat-card-panel")
        .filter({ hasText: FAILED_TEXT });
      await failedBetweenPanel.getByRole("button", { name: "Try again" }).click();
      await expect(side.getByText("Card one", { exact: true })).toBeVisible();
      await expect(side.getByText("Card two", { exact: true })).toBeVisible({ timeout: 30_000 });
      await expect(side.getByText("Card three", { exact: true })).toBeVisible();
      await expect(side.getByText(FAILED_TEXT, { exact: true })).toHaveCount(0);
      for (const title of ["Card four", "Card five", "Card six"]) {
        await addHomeCard(page, backend, chat, title);
        await expectChatStill();
      }
      await expectCardsInWindow(6);
      await expect(side.getByTestId("chat-card-panel")).toHaveCount(6);
      await expect(side.getByText("Card two", { exact: true })).toBeVisible();
      await expect(side.getByText("Card six", { exact: true })).toBeVisible();
      const homeScroll = page.getByTestId("workspace-home");
      const wideScrollMetrics = await homeScroll.evaluate((element) => ({
        scrollHeight: element.scrollHeight,
        clientHeight: element.clientHeight,
      }));
      expect(wideScrollMetrics.scrollHeight).toBeGreaterThan(wideScrollMetrics.clientHeight);
      const lastWidePanel = side.getByTestId("chat-card-panel").nth(5);
      await lastWidePanel.scrollIntoViewIfNeeded();
      await expect(lastWidePanel).toBeInViewport();
      const lastWidePanelBox = await lastWidePanel.boundingBox();
      expect(lastWidePanelBox!.y + lastWidePanelBox!.height).toBeLessThanOrEqual(900);
      expect(await homeScroll.evaluate((element) => element.scrollTop)).toBeGreaterThan(0);

      await page.setViewportSize({ width: 1440, height: 720 });
      const lastWideActions = lastWidePanel.getByRole("button", { name: "Card actions" });
      await lastWideActions.scrollIntoViewIfNeeded();
      await expect(lastWideActions).toBeInViewport();
      const lastWideActionsBox = await lastWideActions.boundingBox();
      expect(lastWideActionsBox!.x + lastWideActionsBox!.width).toBeLessThanOrEqual(1440);

      await page.setViewportSize({ width: 1280, height: 720 });
      const scrollMetrics = await page.evaluate(() => ({
        documentHeight: document.documentElement.scrollHeight,
        documentWidth: document.documentElement.scrollWidth,
        viewportWidth: document.documentElement.clientWidth,
      }));
      expect(scrollMetrics.documentWidth).toBeLessThanOrEqual(scrollMetrics.viewportWidth);
      await homeScroll.evaluate((element) => element.scrollTo({ top: 0, behavior: "instant" }));
      const compactRows = page.getByTestId("chat-card-row");
      await expect(compactRows).toHaveCount(6);
      const lastCompactRow = compactRows.nth(5);
      await lastCompactRow.scrollIntoViewIfNeeded();
      await expect(lastCompactRow).toBeInViewport();
      const lastCompactRowBox = await lastCompactRow.boundingBox();
      expect(lastCompactRowBox!.y + lastCompactRowBox!.height).toBeLessThanOrEqual(720);
      await captureHomeCardScreenshots(page, "desktop-six-end", test.info(), async () => {
        const rows = page.getByTestId("chat-card-row");
        await expect(rows).toHaveCount(6);
        await rows.nth(5).scrollIntoViewIfNeeded();
        await expect(rows.nth(5)).toBeInViewport();
        await rows.nth(5).hover();
      });
      const six = await getCardState(context, backend, workspace.workspaceId);
      expect(six.cards?.filter((card) => card.card && !card.removed)).toHaveLength(6);

      const seventh = (await sendAgentCommand(page, backend, chat, "create_home_card_kandev", {
        requestId: `e2e-create-${crypto.randomUUID()}`,
        title: "Card seven",
        recipe: "status",
        draftOnly: true,
      })) as { id: string; source: string; revision: number };
      const seventhCheck = (await sendAgentCommand(page, backend, chat, "check_home_card_kandev", {
        requestId: `e2e-check-${crypto.randomUUID()}`,
        id: seventh.id,
        baseDraft: seventh.revision,
        title: "Card seven",
        source: seventh.source,
        draftOnly: true,
      })) as { ok: boolean; revision: number; digest: string };
      expect(seventhCheck.ok).toBe(true);
      const refusal = await sendAgentCommand(page, backend, chat, "apply_home_card_kandev", {
        requestId: `e2e-apply-${crypto.randomUUID()}`,
        id: seventh.id,
        draft: seventhCheck.revision,
        digest: seventhCheck.digest,
        baseSelection: 0,
      });
      expect(JSON.stringify(refusal)).toContain("Home already has 6 cards");
      const afterRefusal = await getCardState(context, backend, workspace.workspaceId);
      expect(afterRefusal.cards?.map((card) => card.id)).toEqual(six.cards?.map((card) => card.id));
      await expect(page.getByTestId("chat-card-row")).toHaveCount(6);
      await expect(page.getByTestId("chat-card-row").filter({ hasText: "Card seven" })).toHaveCount(
        0,
      );
      await page.getByTestId("workspace-home-recent-chat").first().click();
      const chatDialog = page.getByRole("dialog");
      await expect(chatDialog).toBeVisible();
      await chatDialog.getByTestId("activity-toggle").last().click();
      await chatDialog.getByTestId("expandable-row").last().getByRole("button").click();
      await expect(chatDialog.getByText(/Home already has 6 cards/)).toBeVisible({
        timeout: 30_000,
      });
      assertSeededFakeCompilerOnly(backend);
    } finally {
      await context.close();
    }
  });
});
