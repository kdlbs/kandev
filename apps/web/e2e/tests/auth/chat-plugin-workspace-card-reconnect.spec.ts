import { WORKBENCH_ENV } from "../../helpers/workbench-mode";
import path from "node:path";
import { expect } from "@playwright/test";
import { backendFixture as test } from "../../fixtures/backend";
import {
  TASKS_BOARD_SOURCE,
  applyDraftForApproval,
  createSoloChat,
  createSoloWorkspace,
  openSoloHome,
  seedSoloTasks,
  setupSoloAdmin,
  waitForCard,
} from "../../helpers/chat-plugin-solo";

const ADMIN = {
  email: "chat-card-workspace-reconnect@demo.dev",
  password: "adminpass123",
  displayName: "Card Workspace Owner",
};
const TASK_TITLES = ["Write launch notes", "Fix login redirect", "Review billing copy"];

test.describe.serial("chat card workspace reconnect", () => {
  test.beforeAll(async ({ backend }) => {
    await backend.restart({
      KANDEV_FEATURES_AUTH: "true",
      ...WORKBENCH_ENV,
      KANDEV_DATABASE_PATH: path.join(backend.tmpDir, "chat-card-workspace-reconnect.db"),
    });
  });

  test.afterAll(async ({ backend }) => {
    await backend.restart();
  });

  test("loads a live card again after switching workspaces without reloading", async ({
    browser,
    backend,
  }) => {
    const context = await browser.newContext({ baseURL: backend.frontendUrl });
    await context.addInitScript(() => localStorage.setItem("kandev.onboarding.completed", "true"));
    try {
      await setupSoloAdmin(context, backend, ADMIN);
      const workspace = await createSoloWorkspace(context, backend, "Card reconnect workspace");
      const otherWorkspace = await createSoloWorkspace(
        context,
        backend,
        "Other reconnect workspace",
      );
      await seedSoloTasks(context, backend, workspace.workspaceId, TASK_TITLES);
      const chat = await createSoloChat(
        context,
        backend,
        workspace.workspaceId,
        workspace.profileId,
        { recipe: "tasks", title: "Reconnect board" },
      );
      const page = await openSoloHome(context, backend, workspace.workspaceId);
      await applyDraftForApproval(page, backend, chat, "Reconnect board", TASKS_BOARD_SOURCE);
      await page.getByRole("button", { name: "Allow" }).click();
      await waitForCard(
        context,
        backend,
        workspace.workspaceId,
        (state) => Boolean(state.cards?.find((entry) => entry.id === chat.draftId)?.card),
        "board should go live before switching workspaces",
      );

      const documentTimeOrigin = await page.evaluate(() => performance.timeOrigin);
      await page.getByTestId("sidebar-workspace-trigger").click();
      await page.getByTestId(`sidebar-workspace-item-${otherWorkspace.workspaceId}`).click();
      await expect(page).toHaveURL(new RegExp(`workspaceId=${otherWorkspace.workspaceId}`));
      // The URL changes before the dropdown's exit animation finishes. Wait for
      // the popup to leave before reopening the trigger so its click is not
      // interpreted as closing the still-mounted menu.
      await expect(page.getByRole("menu")).toBeHidden();
      await page.getByTestId("sidebar-workspace-trigger").click();
      await page.getByTestId(`sidebar-workspace-item-${workspace.workspaceId}`).click();
      await expect(page).toHaveURL(new RegExp(`workspaceId=${workspace.workspaceId}`));

      await page.getByRole("button", { name: "Open card Reconnect board" }).click();
      const card = page.getByTestId("chat-card-panel").filter({ hasText: "Reconnect board" });
      await expect(card.getByText("Offline", { exact: true })).toHaveCount(0, { timeout: 30_000 });
      await expect(page.getByText(TASK_TITLES[0]!, { exact: true })).toBeVisible();
      expect(await page.evaluate(() => performance.timeOrigin)).toBe(documentTimeOrigin);
    } finally {
      await context.close();
    }
  });
});
