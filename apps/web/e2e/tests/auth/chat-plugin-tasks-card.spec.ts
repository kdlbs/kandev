import { WORKBENCH_ENV } from "../../helpers/workbench-mode";
import path from "node:path";
import { expect } from "@playwright/test";
import { backendFixture as test } from "../../fixtures/backend";
import {
  TASKS_BOARD_SOURCE,
  applyDraft,
  applyDraftForApproval,
  assertSeededFakeCompilerOnly,
  chooseCardAction,
  createSoloChat,
  createSoloWorkspace,
  expectCardMenu,
  getCardState,
  openSoloHome,
  seedSoloTasks,
  setupSoloAdmin,
  updateSoloTaskTitle,
  waitForCard,
} from "../../helpers/chat-plugin-solo";

const ADMIN = {
  email: "tasks-card-desktop@demo.dev",
  password: "adminpass123",
  displayName: "Tasks Owner",
};
const TASK_TITLES = ["Write launch notes", "Fix login redirect", "Review billing copy"];
const RENAMED_TASK = "Write launch notes today";

test.describe.serial("tasks chat card solo desktop", () => {
  test.beforeAll(async ({ backend }) => {
    await backend.restart({
      KANDEV_FEATURES_AUTH: "true",
      ...WORKBENCH_ENV,
      KANDEV_DATABASE_PATH: path.join(backend.tmpDir, "chat-plugin-tasks-desktop.db"),
    });
  });

  test.afterAll(async ({ backend }) => {
    await backend.restart();
  });

  test("asks approval, shows live tasks and opens the board larger", async ({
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
      const workspace = await createSoloWorkspace(context, backend, "Tasks desktop");
      const seeded = await seedSoloTasks(context, backend, workspace.workspaceId, TASK_TITLES);
      const chat = await createSoloChat(
        context,
        backend,
        workspace.workspaceId,
        workspace.profileId,
        { recipe: "tasks", title: "Task board" },
      );
      const page = await openSoloHome(context, backend, workspace.workspaceId);
      const panel = page.getByTestId("chat-card-panel");
      const dataUrl = `${backend.baseUrl}/api/plugins/${chat.draftId}/data/v1/tasks?workspace_id=${encodeURIComponent(workspace.workspaceId)}&view=open`;

      await applyDraftForApproval(page, backend, chat, "Task board", TASKS_BOARD_SOURCE);
      await expect(panel).toBeVisible({ timeout: 30_000 });
      await expect(panel.getByText("Task board", { exact: true })).toBeVisible();
      await expect(
        panel.getByText("Read your tasks and workflows in this workspace."),
      ).toBeVisible();
      await expect(panel.getByRole("button", { name: "Allow" })).toBeVisible();
      await expect(panel.getByRole("button", { name: "Not now" })).toBeVisible();
      await expectCardMenu(page, panel, false);
      await expect(panel.getByRole("button", { name: "Open larger" })).toHaveCount(0);
      const waiting = await getCardState(context, backend, workspace.workspaceId);
      expect(waiting.pending?.needsApproval).toBe(true);
      expect(waiting.pending?.claimed).toBe(false);
      expect((await context.request.get(dataUrl)).status()).toBe(403);

      await panel.getByRole("button", { name: "Allow" }).click();
      const live = await waitForCard(
        context,
        backend,
        workspace.workspaceId,
        (state) =>
          !state.pending &&
          state.card?.title === "Task board" &&
          state.card?.data === "tasks" &&
          state.last?.status === "applied",
        "board should go live after Allow",
      );
      expect(live.canUndo).toBe(true);
      const allowed = await context.request.get(dataUrl);
      expect(allowed.status()).toBe(200);
      expect(await allowed.text()).toContain(TASK_TITLES[0]);
      for (const title of TASK_TITLES) {
        await expect(panel.getByText(title, { exact: true })).toBeVisible({ timeout: 30_000 });
      }
      await expect(panel.getByRole("button", { name: "Open larger" })).toBeVisible();
      await expectCardMenu(page, panel, true);
      const panelHeadings = panel.getByRole("heading", { level: 3 });
      expect(await panelHeadings.count()).toBe(3);
      await expect(panel.getByText("No tasks", { exact: true })).toHaveCount(0);
      const narrowFirst = await panelHeadings.nth(0).boundingBox();
      const narrowSecond = await panelHeadings.nth(1).boundingBox();
      expect(Math.abs(narrowSecond!.x - narrowFirst!.x)).toBeLessThan(4);
      expect(narrowSecond!.y).toBeGreaterThan(narrowFirst!.y);

      await panel.getByRole("button", { name: "Open larger" }).click();
      const dialog = page.getByRole("dialog");
      await expect(dialog).toBeVisible();
      await expect(dialog.getByRole("heading", { name: "Task board" })).toBeVisible();
      const wideHeadings = dialog.getByRole("heading", { level: 3 });
      await expect(wideHeadings).toHaveCount(3);
      const wideFirst = await wideHeadings.nth(0).boundingBox();
      const wideSecond = await wideHeadings.nth(1).boundingBox();
      expect(Math.abs(wideSecond!.y - wideFirst!.y)).toBeLessThan(4);
      expect(wideSecond!.x).toBeGreaterThan(wideFirst!.x);
      await expect(dialog.getByText(TASK_TITLES[0], { exact: true })).toBeVisible();
      await dialog.getByRole("button", { name: "Close" }).click();
      await expect(page.getByRole("dialog")).toHaveCount(0);

      await page.evaluate(() => {
        (window as unknown as { __tasksBoardNoReload?: boolean }).__tasksBoardNoReload = true;
      });
      await updateSoloTaskTitle(context, backend, seeded.tasks[0]!.id, RENAMED_TASK);
      await expect(panel.getByText(RENAMED_TASK, { exact: true })).toBeVisible({ timeout: 30_000 });
      await expect(panel.getByText(TASK_TITLES[0]!, { exact: true })).toHaveCount(0);
      expect(
        await page.evaluate(
          () => (window as unknown as { __tasksBoardNoReload?: boolean }).__tasksBoardNoReload,
        ),
      ).toBe(true);

      await applyDraft(page, backend, chat, "Task board updated", TASKS_BOARD_SOURCE);
      await expect(panel.getByText("Task board updated", { exact: true })).toBeVisible({
        timeout: 30_000,
      });
      await expect(panel.getByText("Allow", { exact: true })).toHaveCount(0);
      await expect(panel.getByText(RENAMED_TASK, { exact: true })).toBeVisible();

      await chooseCardAction(page, panel, "Undo");
      await waitForCard(
        context,
        backend,
        workspace.workspaceId,
        (state) =>
          !state.pending && state.card?.title === "Task board" && state.last?.status === "restored",
        "undo should restore the first board",
      );
      await expect(panel.getByText("Task board", { exact: true })).toBeVisible({
        timeout: 30_000,
      });
      await expect(panel.getByText(RENAMED_TASK, { exact: true })).toBeVisible();
      await expectCardMenu(page, panel, false);
      assertSeededFakeCompilerOnly(backend);
    } finally {
      await context.close();
    }
  });
});
