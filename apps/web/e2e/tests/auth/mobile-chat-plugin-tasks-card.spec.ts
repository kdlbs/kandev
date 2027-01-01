import { WORKBENCH_ENV } from "../../helpers/workbench-mode";
import path from "node:path";
import { devices, expect } from "@playwright/test";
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
  email: "tasks-card-mobile@demo.dev",
  password: "adminpass123",
  displayName: "Tasks Mobile",
};
const TASK_TITLES = ["Write launch notes", "Fix login redirect", "Review billing copy"];
const RENAMED_TASK = "Write launch notes today";

test.describe.serial("tasks chat card solo phone", () => {
  test.beforeAll(async ({ backend }) => {
    await backend.restart({
      KANDEV_FEATURES_AUTH: "true",
      ...WORKBENCH_ENV,
      KANDEV_DATABASE_PATH: path.join(backend.tmpDir, "chat-plugin-tasks-mobile.db"),
    });
  });

  test.afterAll(async ({ backend }) => {
    await backend.restart();
  });

  test("approves, updates live and undoes a tasks board card on phone", async ({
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
      const workspace = await createSoloWorkspace(context, backend, "Tasks mobile");
      const seeded = await seedSoloTasks(context, backend, workspace.workspaceId, TASK_TITLES);
      const chat = await createSoloChat(
        context,
        backend,
        workspace.workspaceId,
        workspace.profileId,
        { recipe: "tasks", title: "Phone task board" },
      );
      const page = await openSoloHome(context, backend, workspace.workspaceId);
      const row = page.getByTestId("chat-card-row");
      const panel = page.getByTestId("chat-card-panel");
      const dataUrl = `${backend.baseUrl}/api/plugins/${chat.draftId}/data/v1/tasks?workspace_id=${encodeURIComponent(workspace.workspaceId)}&view=open`;

      await applyDraftForApproval(page, backend, chat, "Phone task board", TASKS_BOARD_SOURCE);
      await expect(panel).toBeVisible({ timeout: 30_000 });
      expect(await panel.getAttribute("data-variant")).toBe("phone");
      await expect(panel.getByText("Phone task board", { exact: true })).toBeVisible();
      await expect(
        panel.getByText("Read your tasks and workflows in this workspace."),
      ).toBeVisible();
      const allow = panel.getByRole("button", { name: "Allow" });
      const notNow = panel.getByRole("button", { name: "Not now" });
      await expect(allow).toBeVisible();
      await expect(notNow).toBeVisible();
      expect((await allow.boundingBox())!.height).toBeGreaterThanOrEqual(44);
      expect((await notNow.boundingBox())!.height).toBeGreaterThanOrEqual(44);
      await expectCardMenu(page, panel, false);
      await expect(panel.getByRole("button", { name: "Open larger" })).toHaveCount(0);
      await expect(page.getByTestId("chat-card-full-view")).toHaveCount(0);
      await expect(row).toHaveCount(0);
      const waiting = await getCardState(context, backend, workspace.workspaceId);
      expect(waiting.pending?.needsApproval).toBe(true);
      expect((await context.request.get(dataUrl)).status()).toBe(403);

      await allow.tap();
      await waitForCard(
        context,
        backend,
        workspace.workspaceId,
        (state) =>
          !state.pending &&
          state.card?.title === "Phone task board" &&
          state.card?.data === "tasks" &&
          state.last?.status === "applied",
        "phone board should go live after Allow",
      );
      await expect(row).toBeVisible({ timeout: 30_000 });
      await expect(row).toContainText("Phone task board");
      expect((await context.request.get(dataUrl)).status()).toBe(200);
      await row.tap();
      await expect(page.getByTestId("chat-card-full-view")).toBeVisible();
      await expect(panel).toBeVisible();
      await expect(panel.getByText("Phone task board", { exact: true })).toBeVisible();
      await expect(panel.getByText(TASK_TITLES[0]!, { exact: true })).toBeVisible({
        timeout: 30_000,
      });
      await expect(panel.getByRole("button", { name: "Open larger" })).toHaveCount(0);

      await updateSoloTaskTitle(context, backend, seeded.tasks[0]!.id, RENAMED_TASK);
      await expect(panel.getByText(RENAMED_TASK, { exact: true })).toBeVisible({ timeout: 30_000 });
      await expect(panel.getByText(TASK_TITLES[0]!, { exact: true })).toHaveCount(0);
      await page.getByRole("button", { name: "Back" }).tap();
      await expect(page.getByTestId("chat-card-full-view")).toHaveCount(0);

      await applyDraft(page, backend, chat, "Phone task board updated", TASKS_BOARD_SOURCE);
      await expect(row).toContainText("Phone task board updated", { timeout: 30_000 });
      await expect(panel.getByText("Allow", { exact: true })).toHaveCount(0);
      await row.tap();
      await expect(panel.getByText("Phone task board updated", { exact: true })).toBeVisible();
      await expect(panel.getByText(RENAMED_TASK, { exact: true })).toBeVisible();
      await expectCardMenu(page, panel, true);

      await chooseCardAction(page, panel, "Undo");
      await waitForCard(
        context,
        backend,
        workspace.workspaceId,
        (state) =>
          !state.pending &&
          state.card?.title === "Phone task board" &&
          state.last?.status === "restored",
        "undo should restore the first phone board",
      );
      await expect(page.getByTestId("chat-card-full-view")).toHaveCount(0, { timeout: 30_000 });
      await expect(row).toBeVisible({ timeout: 30_000 });
      await expect(row).toContainText("Phone task board");
      await expect(row).not.toContainText("updated");
      assertSeededFakeCompilerOnly(backend);
    } finally {
      await context.close();
    }
  });
});
