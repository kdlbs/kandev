import { expect, test } from "../../fixtures/test-base";
import { WORKBENCH_ENV } from "../../helpers/workbench-mode";
import { KanbanPage } from "../../pages/kanban-page";
import {
  capture,
  HOME,
  homePath,
  readWorkspace,
  setKanban,
  settingsPath,
  SWITCH,
  workspaceApi,
} from "./workspace-apps-kanban-helpers";

export function workspaceAppsOffJourneys(mobile: boolean) {
  // @covers AC-UI-WORKSPACE-APPS-001.4
  test("keeps the normal board and settings, and restores saved switches when turned on", async ({
    testPage,
    apiClient,
    backend,
    seedData,
  }, info) => {
    test.setTimeout(150_000);
    const id = seedData.workspaceId;
    const cardPage = "saved-card";
    const release = await backend.useEnv(WORKBENCH_ENV);
    await setKanban(testPage, id, false);
    const { settings } = await apiClient.getUserSettings();
    const layout = settings.sidebar_layouts_by_workspace?.[id];
    await apiClient.saveUserSettings({
      sidebar_layout_state: {
        workspace_id: id,
        expected_revision: layout?.revision ?? 0,
        layout: {
          version: 1,
          revision: 0,
          start_page_id: cardPage,
          nodes: [
            { id: "home", kind: "builtin", destination_id: "home", visible: true },
            { id: "new-task", kind: "builtin", destination_id: "new_task", visible: true },
            {
              id: `plugin:kandev-card-page:${cardPage}`,
              kind: "plugin",
              destination_id: `plugin:kandev-card-page:${cardPage}`,
              visible: true,
            },
          ],
        },
      },
    });
    await release();

    await test.step("a workspace with Kanban saved off still opens its board", async () => {
      expect((await readWorkspace(testPage, id)).app_preferences).toBeUndefined();
      await testPage.goto(homePath(id));
      await expect(new KanbanPage(testPage).board).toBeVisible();
      await expect(testPage.getByTestId(HOME)).toHaveCount(0);
      expect(new URL(testPage.url()).pathname).toBe("/");
      await capture(testPage, info, "board.png");
      if (mobile) {
        await testPage.getByTestId("app-nav-trigger").tap();
        await expect(testPage.getByRole("dialog", { name: "Menu" })).toBeVisible();
      }
      await expect(testPage.locator('[href^="/pages/"]')).toHaveCount(0);
      await capture(testPage, info, "navigation.png");
    });

    await test.step("a card page link opens the board", async () => {
      await testPage.goto(`/pages/${cardPage}`);
      await expect(new KanbanPage(testPage).board).toBeVisible();
    });

    await test.step("settings have no app switches or app pages", async () => {
      await testPage.goto(settingsPath(id));
      await expect(testPage.getByRole("textbox", { name: "Name", exact: true })).toBeVisible();
      await expect(testPage.getByTestId(SWITCH)).toHaveCount(0);
      await capture(testPage, info, "workspace-settings.png");
      await testPage.goto("/settings/apps/kanban");
      await expect(testPage).toHaveURL(/\/settings\/preferences\/appearance$/);
      await expect(testPage.getByTestId("settings-section-apps")).toHaveCount(0);
    });

    await test.step("the server refuses a switch", async () => {
      const before = await readWorkspace(testPage, id);
      const response = await testPage.request.patch(workspaceApi(id), {
        data: {
          expected_updated_at: before.updated_at,
          app_preferences: { enabled: { kanban: false } },
        },
      });
      expect(response.status()).toBe(400);
    });

    await test.step("turning the feature on brings the saved choice back", async () => {
      const releaseAgain = await backend.useEnv(WORKBENCH_ENV);
      try {
        expect((await readWorkspace(testPage, id)).app_preferences?.enabled?.kanban).toBe(false);
        await setKanban(testPage, id, true);
      } finally {
        await releaseAgain();
      }
    });
  });
}
