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
  values?: boolean;
  session_details_trigger?: "click" | "hover";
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

async function showIdleTasks(dialog: import("@playwright/test").Locator) {
  const toggle = dialog.getByRole("switch", { name: "Hide idle" });
  await expect(toggle).toBeVisible();
  if ((await toggle.getAttribute("aria-checked")) === "true") await toggle.click();
}

test.use({ viewport: { width: 1440, height: 900 } });

test.describe("Session resources and Task Manager", () => {
  let displayBaseline: SystemMetricsDisplay;
  let statusBarBaseline: AppStatusBarSettingsBaseline;
  let globalMetricsBaseline: SystemMetricsGlobalSettings;

  test.beforeEach(async ({ apiClient }) => {
    const settings = await apiClient.getUserSettings();
    displayBaseline = settings.settings.system_metrics_display as SystemMetricsDisplay;
    statusBarBaseline = await captureAppStatusBarSettings(apiClient);
    const metricsResponse = await apiClient.rawRequest("GET", "/api/v1/system/metrics/settings");
    expect(metricsResponse.ok).toBe(true);
    globalMetricsBaseline = (
      (await metricsResponse.json()) as { settings: SystemMetricsGlobalSettings }
    ).settings;
    await setAppStatusBarEnabled(apiClient, true);
    const update = await apiClient.rawRequest("PATCH", "/api/v1/user/settings", {
      system_metrics_display: {
        show_in_topbar: true,
        simplified: false,
        indicator: "labels",
        rings: true,
        values: true,
        session_details_trigger: "click",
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

  // @covers AC-PLATFORM-RESOURCES-003.5, AC-PLATFORM-RESOURCES-003.7
  test("saves display presets, custom options and background collection", async ({
    testPage,
    apiClient,
  }) => {
    await testPage.goto("/settings/preferences/appearance");
    const standard = testPage.getByRole("radio", { name: "Standard" });
    await expect(standard).toBeVisible();
    await expect(standard).toHaveAttribute("aria-checked", "true");
    await expect(testPage.getByTestId("meter-sample-standard")).toContainText("42%");

    await testPage.getByRole("radio", { name: "Custom" }).click();
    const ring = testPage.getByRole("checkbox", { name: "Ring" });
    const percentage = testPage.getByRole("checkbox", { name: "Percentage" });
    await expect(ring).toHaveAttribute("data-state", "checked");
    await expect(percentage).toHaveAttribute("data-state", "checked");
    await percentage.click();
    await expect(percentage).toHaveAttribute("data-state", "unchecked");
    await ring.click();
    await expect(ring).toHaveAttribute("data-state", "checked");
    await testPage.getByRole("radio", { name: "Icons" }).click();
    await expect(testPage.getByRole("radio", { name: "Custom" })).toHaveAttribute(
      "aria-checked",
      "true",
    );

    const collectAll = testPage.getByRole("switch", { name: "Measure all running sessions" });
    await expect(collectAll).toHaveAttribute("aria-checked", "true");
    await collectAll.click();
    await expect(collectAll).toHaveAttribute("aria-checked", "false");
    await testPage
      .getByTestId("settings-floating-save")
      .getByRole("button", { name: "Save changes" })
      .click();
    await expect(testPage.getByTestId("settings-floating-save")).not.toBeVisible();
    await testPage.reload();
    await expect(testPage.getByRole("radio", { name: "Custom" })).toHaveAttribute(
      "aria-checked",
      "true",
    );
    await expect(testPage.getByRole("radio", { name: "Icons" })).toHaveAttribute(
      "aria-checked",
      "true",
    );
    await expect(testPage.getByRole("checkbox", { name: "Ring" })).toHaveAttribute(
      "data-state",
      "checked",
    );
    await expect(testPage.getByRole("checkbox", { name: "Percentage" })).toHaveAttribute(
      "data-state",
      "unchecked",
    );
    await expect(
      testPage.getByRole("switch", { name: "Measure all running sessions" }),
    ).toHaveAttribute("aria-checked", "false");

    const response = await apiClient.rawRequest("PATCH", "/api/v1/user/settings", {
      system_metrics_display: { collect_all_sessions: true },
    });
    expect(response.ok).toBe(true);
  });

  // @covers AC-PLATFORM-RESOURCES-003.6, AC-PLATFORM-RESOURCES-004.1
  test("opens Task Manager from machine readings in hover mode and restores focus without reopening details", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);
    const task = await createMetricsTask(apiClient, seedData, "Hover machine fixture");
    const update = await apiClient.rawRequest("PATCH", "/api/v1/user/settings", {
      system_metrics_display: { show_in_topbar: true, session_details_trigger: "hover" },
    });
    expect(update.ok).toBe(true);
    await testPage.goto(`/t/${task.taskId}?sessionId=${task.sessionId}`);
    await expect(testPage.getByTestId("chat-input-area")).toBeVisible();
    const metrics = testPage.getByTestId("app-status-metrics");
    await expect(metrics).toBeVisible();

    await metrics.hover();
    const popover = testPage.getByTestId("machine-metrics-popover");
    await expect(popover).toBeVisible();
    await metrics.click();
    const dialog = testPage.getByTestId("task-manager-dialog");
    await expect(dialog).toBeVisible();
    await expect(popover).toHaveCount(0);
    await expect(dialog.getByRole("tab", { name: "Tasks" })).toHaveAttribute(
      "aria-selected",
      "true",
    );
    await dialog.getByTestId("task-manager-close").click();
    await expect(dialog).toBeHidden();
    await expect(metrics).toBeFocused();
    await expect(popover).toHaveCount(0);

    await metrics.focus();
    await testPage.keyboard.press("Enter");
    await expect(dialog).toBeVisible();
    await expect(popover).toHaveCount(0);
    await dialog.getByTestId("task-manager-close").click();
    await expect(dialog).toBeHidden();
    await expect(metrics).toBeFocused();
    await expect(popover).toHaveCount(0);
  });

  test("opens Task Manager from status and the native shortcut", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);
    const task = await createMetricsTask(apiClient, seedData, "Resource manager fixture");
    await testPage.goto(`/t/${task.taskId}?sessionId=${task.sessionId}`);
    await expect(testPage.getByTestId("chat-input-area")).toBeVisible();

    const metrics = testPage.getByTestId("app-status-metrics");
    await expect(metrics).toBeVisible();
    await metrics.click();
    const popover = testPage.getByTestId("machine-metrics-popover");
    await expect(popover).toBeVisible();
    await popover.getByTestId("machine-metrics-task-manager").click();
    const dialog = testPage.getByTestId("task-manager-dialog");
    await expect(dialog).toBeVisible();
    await expect(dialog.getByRole("tab", { name: "Tasks" })).toHaveAttribute(
      "aria-selected",
      "true",
    );
    await showIdleTasks(dialog);
    await expect(dialog.getByTestId(`task-manager-row-${task.sessionId}`)).toBeVisible({
      timeout: 15_000,
    });
    await expect(dialog.getByRole("columnheader", { name: /Executor/ })).toBeVisible();
    await expectTaskManagerCellsInsideDialog(dialog, task.sessionId);
    await expect(dialog.getByTestId("task-manager-search")).toHaveCount(0);
    await dialog.getByTestId("task-manager-search-button").click();
    await dialog.getByTestId("task-manager-search").fill("Resource manager");
    await expect(dialog.getByTestId(`task-manager-row-${task.sessionId}`)).toBeVisible();
    await dialog.getByTestId("task-manager-search").press("Escape");
    await expect(dialog).toBeVisible();
    await expect(dialog.getByTestId("task-manager-search")).toHaveCount(0);
    await dialog.getByTestId("task-manager-close").click();
    await expect(dialog).toBeHidden();

    await testPage.keyboard.press("Control+Shift+Escape");
    await expect(dialog).toBeVisible();
    await showIdleTasks(dialog);
    await expect(dialog.getByTestId(`task-manager-row-${task.sessionId}`)).toBeVisible({
      timeout: 15_000,
    });
    await dialog.getByRole("tab", { name: "Processes" }).click();
    await dialog.getByRole("combobox", { name: "Choose a session" }).selectOption(task.sessionId);
    await expect(dialog.getByRole("tab", { name: "Processes" })).toHaveAttribute(
      "aria-selected",
      "true",
    );
    await dialog.getByRole("tab", { name: "Performance" }).click();
    await expect(dialog.getByTestId("task-manager-performance")).toBeVisible();
    await expect(dialog.getByRole("button", { name: "5 min", exact: true })).toBeVisible();
    await assertNoDocumentHorizontalOverflow(testPage);
    await dialog.getByTestId("task-manager-close").click();
    await expect(dialog).toBeHidden();
  });

  test("keeps status readings and Task Manager usable at tablet width", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);
    await testPage.setViewportSize({ width: 820, height: 1180 });
    const task = await createMetricsTask(apiClient, seedData, "Resource tablet fixture");
    await testPage.goto(`/t/${task.taskId}?sessionId=${task.sessionId}`);
    await expect(testPage.getByTestId("chat-input-area")).toBeVisible();
    const metrics = testPage.getByTestId("app-status-metrics");
    await expect(metrics).toBeVisible();
    await metrics.click();
    const popover = testPage.getByTestId("machine-metrics-popover");
    await expect(popover).toBeVisible();
    await popover.getByTestId("machine-metrics-task-manager").click();
    const dialog = testPage.getByTestId("task-manager-dialog");
    await expect(dialog).toBeVisible();
    await showIdleTasks(dialog);
    await expect(dialog.getByTestId(`task-manager-row-${task.sessionId}`)).toBeVisible({
      timeout: 15_000,
    });
    await expectTaskManagerCellsInsideDialog(dialog, task.sessionId);
    await assertNoDocumentHorizontalOverflow(testPage);
    await dialog.getByTestId("task-manager-close").click();
    await expect(dialog).toBeHidden();
  });

  test("keeps Task Manager working with passive display and remote collection off", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);
    const task = await createMetricsTask(apiClient, seedData, "Resource passive off fixture");
    const userUpdate = await apiClient.rawRequest("PATCH", "/api/v1/user/settings", {
      system_metrics_display: {
        show_in_topbar: false,
        session_visibility: "off",
        collect_all_sessions: false,
      },
    });
    expect(userUpdate.ok).toBe(true);
    const metricsUpdate = await apiClient.rawRequest("PATCH", "/api/v1/system/metrics/settings", {
      ...globalMetricsBaseline,
      collect_execution: false,
    });
    expect(metricsUpdate.ok).toBe(true);

    await testPage.goto(`/t/${task.taskId}?sessionId=${task.sessionId}`);
    await expect(testPage.getByTestId("chat-input-area")).toBeVisible();
    await expect(testPage.getByTestId("session-resources")).toHaveCount(0);
    await testPage.keyboard.press("Control+Shift+Escape");
    const dialog = testPage.getByTestId("task-manager-dialog");
    await expect(dialog).toBeVisible();
    await showIdleTasks(dialog);
    await expect(dialog.getByTestId(`task-manager-row-${task.sessionId}`)).toBeVisible({
      timeout: 15_000,
    });
    await dialog.getByRole("button", { name: /Resource passive off fixture/ }).click();
    await dialog.getByRole("button", { name: "Processes" }).click();
    await expect(dialog.getByRole("tab", { name: "Processes" })).toHaveAttribute(
      "aria-selected",
      "true",
    );
    await expect(dialog.getByRole("combobox", { name: "Choose a session" })).toHaveValue(
      task.sessionId,
    );
    await dialog.getByRole("tab", { name: "Performance" }).click();
    await expect(dialog.getByTestId("task-manager-performance")).toBeVisible();
    await dialog.getByTestId("task-manager-close").click();

    const afterSettings = await apiClient.getUserSettings();
    const afterDisplay = afterSettings.settings.system_metrics_display as SystemMetricsDisplay;
    expect(afterDisplay.show_in_topbar).toBe(false);
    expect(afterDisplay.session_visibility).toBe("off");
    expect(afterDisplay.collect_all_sessions).toBe(false);
    const afterMetrics = await apiClient.rawRequest("GET", "/api/v1/system/metrics/settings");
    expect(
      ((await afterMetrics.json()) as { settings: SystemMetricsGlobalSettings }).settings
        .collect_execution,
    ).toBe(false);
  });
});
