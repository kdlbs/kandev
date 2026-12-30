import { expect, test } from "../../fixtures/test-base";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import {
  captureAppStatusBarSettings,
  restoreAppStatusBarSettings,
  setAppStatusBarEnabled,
  type AppStatusBarSettingsBaseline,
} from "../../helpers/app-status-bar-settings";
import type { SystemMetricsGlobalSettings } from "../../../lib/types/system";
import { createMetricsTask } from "./remote-03-metrics-helpers";

type SystemMetricsDisplay = {
  show_in_topbar?: boolean;
  simplified?: boolean;
  session_visibility?: "active" | "always" | "off";
  indicator?: "labels" | "icons" | "none";
  rings?: boolean;
  collect_all_sessions?: boolean;
};

async function expectTaskManagerCellsInsideDialog(
  dialog: import("@playwright/test").Locator,
  sessionId: string,
) {
  const dialogBox = await dialog.boundingBox();
  expect(dialogBox).not.toBeNull();
  for (const metric of ["cpu", "ram", "disk"]) {
    const cell = dialog.getByTestId(`task-manager-${metric}-${sessionId}`);
    await expect(cell).toBeVisible();
    const cellBox = await cell.boundingBox();
    expect(cellBox).not.toBeNull();
    expect(cellBox!.x).toBeGreaterThanOrEqual(dialogBox!.x - 0.5);
    expect(cellBox!.x + cellBox!.width).toBeLessThanOrEqual(dialogBox!.x + dialogBox!.width + 0.5);
    expect(cellBox!.y).toBeGreaterThanOrEqual(dialogBox!.y - 0.5);
    expect(cellBox!.y + cellBox!.height).toBeLessThanOrEqual(
      dialogBox!.y + dialogBox!.height + 0.5,
    );
  }
}

test.describe("Mobile session resources and Task Manager", () => {
  let displayBaseline: SystemMetricsDisplay;
  let statusBarBaseline: AppStatusBarSettingsBaseline;
  let globalMetricsBaseline: SystemMetricsGlobalSettings;

  test.beforeEach(async ({ apiClient }) => {
    const settings = await apiClient.getUserSettings();
    displayBaseline = settings.settings.system_metrics_display as SystemMetricsDisplay;
    statusBarBaseline = await captureAppStatusBarSettings(apiClient);
    const response = await apiClient.rawRequest("GET", "/api/v1/system/metrics/settings");
    expect(response.ok).toBe(true);
    globalMetricsBaseline = ((await response.json()) as { settings: SystemMetricsGlobalSettings })
      .settings;
    await setAppStatusBarEnabled(apiClient, true);
    const update = await apiClient.rawRequest("PATCH", "/api/v1/user/settings", {
      system_metrics_display: {
        show_in_topbar: true,
        simplified: false,
        indicator: "labels",
        rings: true,
        session_visibility: "always",
        collect_all_sessions: true,
      },
    });
    expect(update.ok).toBe(true);
  });

  test.afterEach(async ({ apiClient }) => {
    await apiClient.rawRequest("PATCH", "/api/v1/user/settings", {
      system_metrics_display: displayBaseline,
    });
    const restore = await apiClient.rawRequest(
      "PATCH",
      "/api/v1/system/metrics/settings",
      globalMetricsBaseline,
    );
    expect(restore.ok).toBe(true);
    await restoreAppStatusBarSettings(apiClient, statusBarBaseline);
  });

  test("opens Task Manager from phone Status without overflow", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const task = await createMetricsTask(apiClient, seedData, "Mobile Task Manager fixture");
    await testPage.goto("/");
    await expect(testPage.getByText("Mobile Task Manager fixture").first()).toBeVisible({
      timeout: 15_000,
    });
    await testPage.getByTestId("app-nav-trigger").tap();
    await testPage.getByTestId("mobile-home-status-button").tap();
    const drawer = testPage.getByTestId("app-status-drawer");
    await expect(drawer).toBeVisible();
    const taskManager = drawer.getByTestId("status-drawer-task-manager");
    await expect(taskManager).toBeVisible();
    await taskManager.tap();
    const dialog = testPage.getByTestId("task-manager-dialog");
    await expect(dialog).toBeVisible();
    await expect(dialog.getByRole("tab", { name: "Tasks" })).toBeVisible();
    await expect(dialog.getByRole("tab", { name: "Processes" })).toBeVisible();
    await expect(dialog.getByRole("tab", { name: "Performance" })).toBeVisible();
    const hideIdle = dialog.getByRole("switch", { name: "Hide idle" });
    await expect(hideIdle).toBeVisible();
    if ((await hideIdle.getAttribute("aria-checked")) === "true") await hideIdle.tap();
    await expect(dialog.getByTestId(`task-manager-row-${task.sessionId}`)).toBeVisible({
      timeout: 15_000,
    });
    await expectTaskManagerCellsInsideDialog(dialog, task.sessionId);
    await assertNoDocumentHorizontalOverflow(testPage);
    await dialog.getByTestId("task-manager-close").tap();
    await expect(dialog).toBeHidden();
    await assertNoDocumentHorizontalOverflow(testPage);
  });

  test("shows the resource preview and display controls on phone settings", async ({
    testPage,
  }) => {
    await testPage.goto("/settings");
    await testPage.getByTestId("settings-index").getByRole("link", { name: "Appearance" }).tap();
    const preview = testPage.getByTestId("system-metrics-preview");
    await preview.scrollIntoViewIfNeeded();
    await expect(preview).toBeVisible();
    const indicator = testPage.getByRole("combobox", { name: "Beside values" });
    await expect(indicator).toBeVisible();
    await expect(testPage.getByRole("switch", { name: "Rings" })).toBeVisible();
    await expect(
      testPage.getByRole("switch", { name: "Collect all running sessions" }),
    ).toBeVisible();
    await assertNoDocumentHorizontalOverflow(testPage);
  });
});
