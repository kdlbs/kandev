import path from "node:path";
import { devices, expect } from "@playwright/test";
import { backendFixture as test } from "../../fixtures/backend";
import { login } from "../../helpers/auth";
import {
  RENDER_CRASH_SOURCE,
  applyDraft,
  assertSeededFakeCompilerOnly,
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

test.describe.serial("private chat card solo phone", () => {
  test.beforeAll(async ({ backend }) => {
    await backend.restart({
      KANDEV_FEATURES_AUTH: "true",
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
      ...devices["Pixel 5"],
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
      await expect(panel.getByRole("button", { name: "Undo" })).toBeVisible();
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
      await expect(panel.getByRole("button", { name: "Undo" })).toBeVisible();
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
      await expect(panel.getByRole("button", { name: "Undo" })).toBeVisible();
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
      await expect(panel.getByRole("button", { name: "Undo" })).toBeVisible();
      await expect(panel.getByText("Open chat", { exact: true })).toHaveCount(0);
      const undoTarget = await getCardState(context, backend, workspace.workspaceId);
      await panel.getByRole("button", { name: "Undo" }).tap();
      const restored = await waitForCard(
        context,
        backend,
        workspace.workspaceId,
        (state) =>
          !state.pending && state.card?.title === RENAMED && state.last?.status === "restored",
        "undo must restore the previous phone card after a render crash",
      );
      expect(restored.canUndo).toBe(false);
      expect(restored.revision).toBe(undoTarget.revision + 1);
      await expect(page.getByTestId("chat-card-full-view")).toHaveCount(0, { timeout: 30_000 });
      await expect(row).toContainText(RENAMED, { timeout: 30_000 });
      await row.tap();
      await expect(panel.getByText(RENAMED, { exact: true })).toBeVisible();
      await expect(panel.getByText("Crashing phone card", { exact: true })).toHaveCount(0);
      await expect(panel.getByRole("button", { name: "Open chat" })).toBeVisible();
      await expect(panel.getByRole("button", { name: "Undo" })).toHaveCount(0);
      await expect(panel.getByRole("button", { name: "Back" })).toBeVisible();

      const repeatUndo = await cardPost(context, backend, "undo", {
        workspaceId: workspace.workspaceId,
        revision: restored.revision,
        requestId: `e2e-phone-repeat-${Date.now()}`,
      });
      expect(repeatUndo.status).toBe(409);
      expect(repeatUndo.body).toContain("conflict");
      const unchanged = await getCardState(context, backend, workspace.workspaceId);
      expect(unchanged.card?.title).toBe(RENAMED);
      expect(unchanged.canUndo).toBe(false);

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

  test("removes the only phone card back to Home and focuses the composer", async ({
    browser,
    backend,
  }) => {
    test.setTimeout(120_000);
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
      await panel.getByRole("button", { name: "Undo" }).tap();
      const removed = await waitForCard(
        context,
        backend,
        workspace.workspaceId,
        (state) => !state.pending && !state.card && state.last?.status === "removed",
        "undo must remove the only phone card",
      );
      expect(removed.canUndo).toBe(false);
      await expect(panel).toHaveCount(0, { timeout: 30_000 });
      await expect(page.getByTestId("workspace-home-composer")).toBeVisible();
      await expect(page.locator("[data-home-column]")).toHaveClass(/max-w-2xl/);
      await expect
        .poll(() =>
          page.evaluate(() =>
            Boolean(document.activeElement?.closest('[data-testid="workspace-home-composer"]')),
          ),
        )
        .toBe(true);

      const otherPage = await context.newPage();
      await otherPage.goto(`${backend.frontendUrl}/?workspaceId=${workspace.workspaceId}`);
      await expect(otherPage.getByTestId("workspace-home")).toBeVisible({ timeout: 30_000 });
      const otherPanel = otherPage.getByTestId("chat-card-panel");
      await expect(otherPanel.getByText("Card removed", { exact: true })).toBeVisible({
        timeout: 30_000,
      });
      await otherPage.close();
      assertSeededFakeCompilerOnly(backend);
    } finally {
      await context.close();
    }
  });
});
