import crypto from "node:crypto";
import fs from "node:fs";
import path from "node:path";
import { expect, type Page, type TestInfo } from "@playwright/test";
import { backendFixture as test } from "../../fixtures/backend";
import { WORKBENCH_ENV } from "../../helpers/workbench-mode";
import {
  PAGE_TEXT_SOURCE,
  applyDraft,
  createSoloChat,
  createSoloWorkspace,
  openSoloHome,
  setupSoloAdmin,
  waitForCard,
} from "../../helpers/chat-plugin-solo";
import { homeCard, setCardPageTheme } from "../../helpers/chat-plugin-card-pages";

const ADMIN = {
  email: "card-organise@demo.dev",
  password: "adminpass123",
  displayName: "Card Organise Owner",
};

async function saveShot(page: Page, testInfo: TestInfo, name: string): Promise<void> {
  const shotDir = process.env.KANDEV_E2E_SCREENSHOT_DIR || testInfo.outputPath("screenshots");
  fs.mkdirSync(shotDir, { recursive: true });
  await page.screenshot({
    path: path.join(shotDir, name),
    fullPage: false,
    animations: "disabled",
  });
}

test.describe.serial("chat card organise", () => {
  test.beforeAll(async ({ backend }) => {
    await backend.restart({
      KANDEV_FEATURES_AUTH: "true",
      ...WORKBENCH_ENV,
      KANDEV_FEATURES_CANVASES: "true",
      KANDEV_DATABASE_PATH: path.join(backend.tmpDir, `card-organise-${crypto.randomUUID()}.db`),
    });
  });

  test.afterAll(async ({ backend }) => {
    await backend.restart();
  });

  test("reorders cards and hides a page card from Home on desktop and phone", async ({
    browser,
    backend,
  }, testInfo) => {
    test.setTimeout(240_000);
    const context = await browser.newContext({
      baseURL: backend.frontendUrl,
      viewport: { width: 1440, height: 900 },
      hasTouch: true,
    });
    await context.addInitScript(() => localStorage.setItem("kandev.onboarding.completed", "true"));
    try {
      await setupSoloAdmin(context, backend, ADMIN);
      const workspace = await createSoloWorkspace(context, backend, "Card organise");
      const firstChat = await createSoloChat(
        context,
        backend,
        workspace.workspaceId,
        workspace.profileId,
        { recipe: "notes", title: "First card" },
      );
      const secondChat = await createSoloChat(
        context,
        backend,
        workspace.workspaceId,
        workspace.profileId,
        { recipe: "notes", title: "Second card" },
      );

      const page = await openSoloHome(context, backend, workspace.workspaceId);
      await applyDraft(page, backend, firstChat, "First card", PAGE_TEXT_SOURCE);
      await applyDraft(page, backend, secondChat, "Second card", PAGE_TEXT_SOURCE);

      await waitForCard(
        context,
        backend,
        workspace.workspaceId,
        (state) =>
          Boolean(
            state.cards?.some((c) => c.id === firstChat.draftId && c.card && !c.pending) &&
            state.cards?.some((c) => c.id === secondChat.draftId && c.card && !c.pending),
          ),
        "both cards should be live",
      );

      await expect(homeCard(page, "First card")).toBeVisible({ timeout: 30_000 });
      await expect(homeCard(page, "Second card")).toBeVisible({ timeout: 30_000 });

      await setCardPageTheme(page, "light");
      await saveShot(page, testInfo, "desktop-1440-light-initial.png");

      // Open Second card menu and move it up.
      const secondPanel = homeCard(page, "Second card");
      await secondPanel.getByRole("button", { name: "Card actions" }).click();
      const moveUp = page.getByRole("menuitem", { name: "Move up" });
      const moveDown = page.getByRole("menuitem", { name: "Move down" });
      await expect(moveUp).toBeEnabled();
      await expect(moveDown).toBeDisabled();
      await saveShot(page, testInfo, "desktop-1440-light-menu.png");
      await moveUp.click();

      await waitForCard(
        context,
        backend,
        workspace.workspaceId,
        (state) => state.cards?.[0]?.id === secondChat.draftId,
        "second card should move to index 0",
      );

      await page.reload();
      await expect(page.getByTestId("chat-card-panel").first()).toContainText("Second card");

      // Promote Second card to a page and hide it from Home.
      await homeCard(page, "Second card").getByRole("button", { name: "Card actions" }).click();
      await page.getByRole("menuitem", { name: "Open as page" }).click();
      await expect(page).toHaveURL(new RegExp(`/pages/${secondChat.draftId}$`));
      await page.getByRole("button", { name: "Card actions" }).click();
      await page.getByRole("menuitem", { name: "Hide from Home" }).click();

      await waitForCard(
        context,
        backend,
        workspace.workspaceId,
        (state) => state.cards?.find((c) => c.id === secondChat.draftId)?.homeHidden === true,
        "second card should be hidden from Home",
      );

      await setCardPageTheme(page, "dark");
      await page.getByRole("button", { name: "Card actions" }).click();
      await expect(page.getByRole("menuitem", { name: "Show on Home" })).toBeVisible();
      await saveShot(page, testInfo, "desktop-1440-dark-page-menu.png");
      await page.keyboard.press("Escape");

      // Back to Home: only First card should be shown.
      await page
        .getByTestId("app-sidebar")
        .getByRole("link", { name: "Home", exact: true })
        .click();
      await expect(homeCard(page, "First card")).toBeVisible();
      await expect(homeCard(page, "Second card")).toHaveCount(0);
      await saveShot(page, testInfo, "desktop-1440-dark-home-hidden.png");

      // Show Second card back on Home from its page.
      await page.goto(`/pages/${encodeURIComponent(secondChat.draftId)}`);
      await page.getByRole("button", { name: "Card actions" }).click();
      await page.getByRole("menuitem", { name: "Show on Home" }).click();
      await waitForCard(
        context,
        backend,
        workspace.workspaceId,
        (state) => !state.cards?.find((c) => c.id === secondChat.draftId)?.homeHidden,
        "second card should be shown on Home again",
      );

      // Phone viewport (390x844): verify real taps & 44px touch targets.
      await page.setViewportSize({ width: 390, height: 844 });
      await setCardPageTheme(page, "light");
      await page.goto(`${backend.frontendUrl}/?workspaceId=${workspace.workspaceId}`);
      await expect(page.getByTestId("workspace-home")).toBeVisible({ timeout: 30_000 });
      const secondRow = page.getByTestId("chat-card-row").filter({ hasText: "Second card" });
      await expect(secondRow).toBeVisible();
      await secondRow.click();
      const fullView = page.getByTestId("chat-card-full-view");
      await expect(fullView).toBeVisible();
      await fullView.getByRole("button", { name: "Card actions" }).click();
      const phoneMoveDown = page.getByRole("menuitem", { name: "Move down" });
      await expect(phoneMoveDown).toBeEnabled();
      await expect
        .poll(async () => (await phoneMoveDown.boundingBox())?.height ?? 0)
        .toBeGreaterThanOrEqual(44);
      await saveShot(page, testInfo, "phone-390-light-menu.png");
      await phoneMoveDown.click();

      await waitForCard(
        context,
        backend,
        workspace.workspaceId,
        (state) => state.cards?.[0]?.id === firstChat.draftId,
        "first card should return to index 0 after moving second down on phone",
      );

      await fullView.getByRole("button", { name: "Back", exact: true }).click();
      await setCardPageTheme(page, "dark");
      await page.getByTestId("chat-card-row").filter({ hasText: "Second card" }).click();
      await expect(fullView).toBeVisible();
      await fullView.getByRole("button", { name: "Card actions" }).click();
      await saveShot(page, testInfo, "phone-390-dark-menu.png");
    } finally {
      await context.close();
    }
  });
});
