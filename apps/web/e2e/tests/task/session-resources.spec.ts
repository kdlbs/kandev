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

  // @covers AC-PLATFORM-RESOURCES-002.3
  test("draws a trend for each of twelve running sessions", async ({ testPage, prCapture }) => {
    test.setTimeout(120_000);
    const sessions = Array.from({ length: 12 }, (_, index) => {
      const suffix = String(index + 1).padStart(2, "0");
      return {
        session_id: `watched-session-${suffix}`,
        task_id: `watched-task-${suffix}`,
        task_title: `Watched task ${suffix}`,
        session_name: `Session ${suffix}`,
        executor_label: "Local",
        executor_type: "local",
        execution_id: `watched-execution-${suffix}`,
      };
    });
    const sessionsById = new Map(sessions.map((session) => [session.session_id, session]));

    await testPage.routeWebSocket(/\/ws(?:\?.*)?$/, (socket) => {
      const server = socket.connectToServer();
      server.onMessage((message) => socket.send(message));
      socket.onMessage((message) => {
        if (typeof message !== "string") {
          server.send(message);
          return;
        }
        for (const part of message.split("\n")) {
          if (!part.trim()) continue;
          let request: {
            id?: string;
            action?: string;
            payload?: { generation?: number; session_ids?: string[] };
          };
          try {
            request = JSON.parse(part) as typeof request;
          } catch {
            server.send(part);
            continue;
          }
          if (request.action === "system.resources.list") {
            socket.send(
              JSON.stringify({
                id: request.id,
                type: "response",
                action: request.action,
                payload: { sessions },
              }),
            );
            continue;
          }
          if (request.action !== "system.resources.replace") {
            server.send(part);
            continue;
          }

          const generation = request.payload?.generation ?? 1;
          const demanded = (request.payload?.session_ids ?? [])
            .map((sessionId) => sessionsById.get(sessionId))
            .filter((session): session is (typeof sessions)[number] => session !== undefined);
          const time = Date.now();
          socket.send(
            JSON.stringify({
              id: request.id,
              type: "response",
              action: request.action,
              payload: {
                success: true,
                histories: demanded.map((session) => ({
                  session_id: session.session_id,
                  execution_id: session.execution_id,
                  interval_seconds: 5,
                  samples: Array.from({ length: 60 }, (_, index) => ({
                    time: time - 295_000 + index * 5_000,
                    cpu: 0.1 + (index % 10) * 0.07,
                    memory: 120_000_000 + index * 100_000,
                  })),
                })),
              },
            }),
          );
          setTimeout(() => {
            for (const session of demanded) {
              const observedAt = new Date(Date.now()).toISOString();
              socket.send(
                JSON.stringify({
                  type: "notification",
                  action: "system.resources.updated",
                  payload: {
                    generation,
                    session_id: session.session_id,
                    task_id: session.task_id,
                    execution_id: session.execution_id,
                    observed_at: observedAt,
                    interval_seconds: 5,
                    available: true,
                    cpu_capacity_cores: 1,
                    memory_limit_bytes: 8 * 1024 ** 3,
                    totals: {
                      cpu_cores: 0.4,
                      memory_bytes: 140_000_000,
                      read_bytes_per_second: 512_000,
                      write_bytes_per_second: 256_000,
                    },
                    workload: {
                      cpu_cores: 0.3,
                      memory_bytes: 100_000_000,
                      read_bytes_per_second: 400_000,
                      write_bytes_per_second: 200_000,
                    },
                  },
                }),
              );
            }
          }, 20);
        }
      });
    });

    await testPage.setViewportSize({ width: 1440, height: 1200 });
    await testPage.goto("/");
    await testPage.keyboard.press("Control+Shift+Escape");
    const dialog = testPage.getByTestId("task-manager-dialog");
    await expect(dialog).toBeVisible();
    await showIdleTasks(dialog);

    for (const session of sessions) {
      await expect(dialog.getByTestId(`task-manager-row-${session.session_id}`)).toBeVisible();
      const line = dialog
        .getByTestId(`task-manager-sparkline-${session.session_id}`)
        .locator('svg path[stroke="currentColor"]');
      await expect(line).toHaveCount(1);
    }
    await prCapture.screenshot("twelve-running-session-trends", {
      caption: "The Task Manager fills its Last 5 min charts with recent CPU history.",
      locator: dialog,
    });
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
    await dialog.getByRole("combobox", { name: "Choose a session" }).click();
    await testPage
      .getByTestId("task-manager-session-picker-content")
      .getByTestId(`task-manager-session-option-${task.sessionId}`)
      .click();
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

  // @covers AC-PLATFORM-RESOURCES-004.2, AC-PLATFORM-RESOURCES-004.3
  test("searches sessions in the toolbar picker and fits Performance cards without scrolling", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);
    const first = await createMetricsTask(apiClient, seedData, "Picker alpha fixture");
    const second = await createMetricsTask(apiClient, seedData, "Picker beta fixture");
    // The Task Manager samples selected sessions immediately; keep its live
    // frames from replacing the deterministic process and chart fixture below.
    await testPage.routeWebSocket(/\/ws(?:\?.*)?$/, (socket) => {
      const server = socket.connectToServer();
      server.onMessage((message) => {
        if (typeof message !== "string") {
          socket.send(message);
          return;
        }
        const kept = message
          .split("\n")
          .filter((part) => {
            if (!part.trim()) return true;
            try {
              const frame = JSON.parse(part) as {
                action?: string;
                payload?: { session_id?: string };
              };
              return !(
                frame.action === "system.resources.updated" &&
                frame.payload?.session_id === second.sessionId
              );
            } catch {
              return true;
            }
          })
          .join("\n");
        if (kept.trim()) socket.send(kept);
      });
    });
    await testPage.goto(`/t/${first.taskId}?sessionId=${first.sessionId}`);
    await expect(testPage.getByTestId("chat-input-area")).toBeVisible();
    await testPage.keyboard.press("Control+Shift+Escape");
    const dialog = testPage.getByTestId("task-manager-dialog");
    await expect(dialog).toBeVisible();
    await dialog.getByRole("tab", { name: "Processes" }).click();
    await expect(dialog.getByRole("tab", { name: "Processes" })).toHaveAttribute(
      "aria-selected",
      "true",
    );
    const picker = dialog.getByRole("combobox", { name: "Choose a session" });
    await expect(picker).toBeVisible();
    const tabsBox = await dialog.getByRole("tablist").boundingBox();
    const pickerBox = await picker.boundingBox();
    expect(tabsBox).not.toBeNull();
    expect(pickerBox).not.toBeNull();
    expect(
      Math.abs(tabsBox!.y + tabsBox!.height / 2 - pickerBox!.y - pickerBox!.height / 2),
    ).toBeLessThanOrEqual(8);

    await picker.click();
    const pickerContent = testPage.getByTestId("task-manager-session-picker-content");
    await expect(pickerContent).toBeVisible();
    const search = pickerContent.getByPlaceholder("Search sessions");
    await expect(search).toBeFocused();
    await expect(
      pickerContent.getByTestId(`task-manager-session-option-${first.sessionId}`),
    ).toBeVisible();
    await expect(
      pickerContent.getByTestId(`task-manager-session-option-${second.sessionId}`),
    ).toBeVisible();
    await search.fill("beta");
    await expect(
      pickerContent.getByTestId(`task-manager-session-option-${second.sessionId}`),
    ).toBeVisible();
    await expect(
      pickerContent.getByTestId(`task-manager-session-option-${first.sessionId}`),
    ).toHaveCount(0);
    await search.press("Escape");
    await expect(pickerContent).toHaveCount(0);
    await expect(dialog).toBeVisible();

    await picker.click();
    await testPage
      .getByTestId("task-manager-session-picker-content")
      .getByTestId(`task-manager-session-option-${second.sessionId}`)
      .click();
    await expect(picker).toContainText("Picker beta fixture");
    await testPage.evaluate((sessionId) => {
      const store = (
        window as Window & {
          __KANDEV_E2E_STORE__?: {
            setState: (
              updater: (state: {
                system: { resources: Record<string, unknown> };
                backgroundWork: { workloadsBySessionId: Record<string, unknown> };
              }) => void,
            ) => void;
          };
        }
      ).__KANDEV_E2E_STORE__;
      if (!store) throw new Error("E2E store bridge is unavailable");
      const processes = [
        {
          pid: 101,
          parent_pid: 0,
          birth: "1",
          name: "claude-agent-acp",
          command: "/opt/agents/acp/bin/claude-agent-acp --config /etc/kandev/agents/acp.json",
          overhead: true,
          cpu_cores: 0.12,
          memory_bytes: 512 * 1024 ** 2,
          age_seconds: 840,
        },
        {
          pid: 102,
          parent_pid: 101,
          birth: "2",
          name: "vitest",
          command: "vitest run --pool=forks",
          cpu_cores: 1.82,
          memory_bytes: 1.9 * 1024 ** 3,
          age_seconds: 120,
        },
        {
          pid: 103,
          parent_pid: 101,
          birth: "3",
          name: "tsc",
          command: "tsc --noEmit -p tsconfig.json",
          cpu_cores: 0.94,
          memory_bytes: 1.3 * 1024 ** 3,
          age_seconds: 48,
        },
        {
          pid: 104,
          parent_pid: 101,
          birth: "4",
          name: "go",
          command: "go test ./internal/system/...",
          cpu_cores: 0.41,
          memory_bytes: 640 * 1024 ** 2,
          age_seconds: 12,
        },
      ];
      store.setState((state) => {
        state.system.resources = {
          ...state.system.resources,
          [sessionId]: {
            receivedAt: Date.now(),
            frame: {
              generation: 1,
              session_id: sessionId,
              execution_id: "exec-picker-fixture",
              observed_at: new Date().toISOString(),
              interval_seconds: 5,
              available: true,
              cpu_capacity_cores: 8,
              memory_limit_bytes: 16 * 1024 ** 3,
              totals: {
                cpu_cores: 3.29,
                memory_bytes: 4.3 * 1024 ** 3,
                read_bytes_per_second: 2.4 * 1024 ** 2,
                write_bytes_per_second: 18 * 1024 ** 2,
              },
              workload: { cpu_cores: 1, memory_bytes: 1024 ** 2 },
              processes,
            },
          },
        };
        state.backgroundWork.workloadsBySessionId = {
          ...state.backgroundWork.workloadsBySessionId,
          [sessionId]: [],
        };
      });
    }, second.sessionId);

    const rootProcess = dialog.getByTestId("task-manager-process-101");
    await expect(rootProcess).toBeVisible();
    await expect(dialog.getByRole("columnheader", { name: "Output" })).toHaveCount(0);
    const rootCommand = dialog.getByTestId("task-manager-process-command-101");
    await expect(rootCommand).toHaveAttribute(
      "title",
      "/opt/agents/acp/bin/claude-agent-acp --config /etc/kandev/agents/acp.json",
    );
    await expect(rootCommand).toContainText("claude-agent-acp");
    await expect(rootCommand).toContainText("--config …/agents/acp.json");
    await expect(rootCommand).not.toContainText("/opt/");
    await expect(rootProcess).toContainText("agent");
    const processesFooter = dialog.getByTestId("task-manager-session-footer");
    await expect(processesFooter).toContainText("4 processes");
    await expect(processesFooter).toContainText("3.29 of 8 cores");
    await expect(processesFooter).toContainText("4.3 GB of 16 GB");

    await dialog.getByRole("tab", { name: "Performance" }).click();
    const panel = dialog.getByTestId("task-manager-performance");
    await expect(panel).toBeVisible();
    await expect(panel.getByText("Picker beta fixture")).toHaveCount(0);
    const range = dialog.getByTestId("task-manager-window-control");
    await expect(range).toBeVisible();
    const rangeBox = await range.boundingBox();
    const perfPickerBox = await picker.boundingBox();
    expect(rangeBox).not.toBeNull();
    expect(perfPickerBox).not.toBeNull();
    expect(rangeBox!.x + rangeBox!.width).toBeLessThanOrEqual(perfPickerBox!.x + 1);
    expect(
      Math.abs(rangeBox!.y + rangeBox!.height / 2 - perfPickerBox!.y - perfPickerBox!.height / 2),
    ).toBeLessThanOrEqual(8);

    const cpuCard = panel.getByTestId("task-manager-trend-cpu");
    await expect(cpuCard).toBeVisible({ timeout: 15_000 });
    const ramCard = panel.getByTestId("task-manager-trend-ram");
    const diskCard = panel.getByTestId("task-manager-trend-disk");
    await expect(ramCard).toBeVisible();
    await expect(diskCard).toBeVisible();
    await expect(cpuCard).toContainText("5 min ago");
    await expect(cpuCard).toContainText("now");
    await expect(diskCard).toContainText("Read");
    await expect(diskCard).toContainText("Write");
    await expect(panel.getByText(/^Read:/)).toHaveCount(0);
    const cardBoxes = await Promise.all(
      [cpuCard, ramCard, diskCard].map(async (card) => {
        const box = await card.boundingBox();
        if (!box) throw new Error("Performance card is missing a box");
        return box;
      }),
    );
    expect(cardBoxes[1].y).toBeGreaterThan(cardBoxes[0].y);
    expect(cardBoxes[2].y).toBeGreaterThan(cardBoxes[1].y);
    const panelBox = await panel.boundingBox();
    expect(panelBox).not.toBeNull();
    for (const box of cardBoxes) {
      expect(box.width).toBeGreaterThanOrEqual(panelBox!.width - 2);
    }
    const scroller = dialog.locator(".overflow-y-auto");
    await expect(scroller).toHaveCount(1);
    const scrollMetrics = await scroller.evaluate((element) => ({
      scrollHeight: element.scrollHeight,
      clientHeight: element.clientHeight,
    }));
    expect(scrollMetrics.scrollHeight).toBeLessThanOrEqual(scrollMetrics.clientHeight + 1);

    await dialog.getByRole("button", { name: "1 min", exact: true }).click();
    await expect(cpuCard).toContainText("1 min ago");
    const footer = dialog.getByTestId("task-manager-session-footer");
    await expect(footer).toBeVisible();
    await expect(footer.getByRole("button", { name: "Open task" })).toBeVisible();
    await footer.getByRole("button", { name: "Open task" }).click();
    await expect(dialog).toBeHidden();
    await expect(testPage).toHaveURL(new RegExp(`/t/${second.taskId}`));
    await assertNoDocumentHorizontalOverflow(testPage);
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
    await expect(dialog.getByRole("combobox", { name: "Choose a session" })).toContainText(
      "Resource passive off fixture",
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
