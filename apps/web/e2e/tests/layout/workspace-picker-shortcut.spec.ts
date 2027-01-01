import { test, expect } from "../../fixtures/test-base";
import type { WebSocketRoute } from "@playwright/test";
import type { Page, Response } from "@playwright/test";
import type { ApiClient } from "../../helpers/api-client";
import { useCoordinatorParentLevel } from "../../helpers/coordinator-level";
import {
  expectRunningCountPulse,
  expectStillRunningCountUnderReducedMotion,
} from "../../helpers/workspace-running-count-pulse";
import type { Workspace } from "../../../lib/types/http";

// WORKSPACE_PICKER (Cmd/Ctrl+E by default) opens the sidebar-header
// workspace switcher with focus already inside the menu, so a workspace can be
// picked with arrows + Enter alone. The shortcut runs on the global app-root
// listener (useAppShortcuts) and drives the picker through the store flag, so
// it also works while the sidebar is collapsed — the rail expands first.

const MODIFIER = process.platform === "darwin" ? "Meta" : "Control";
const WORKSPACE_ITEM_SELECTOR = '[data-testid^="sidebar-workspace-item-"]';

/** Clear focus so the shortcut isn't suppressed by a page-autofocused input. */
async function pressWorkspacePickerShortcut(page: Page): Promise<void> {
  await page.evaluate(() => (document.activeElement as HTMLElement | null)?.blur());
  await page.keyboard.press(`${MODIFIER}+e`);
}

/** Workspace ids in the order the open menu lists them. */
async function listedWorkspaceIds(page: Page): Promise<string[]> {
  const testIds = await page
    .locator(WORKSPACE_ITEM_SELECTOR)
    .evaluateAll((nodes) => nodes.map((node) => node.getAttribute("data-testid") ?? ""));
  return testIds.map((testId) => testId.replace("sidebar-workspace-item-", ""));
}

async function withDisposableWorkspace(
  apiClient: ApiClient,
  name: string,
  run: (workspace: Workspace) => Promise<void>,
): Promise<void> {
  const workspace = await apiClient.createWorkspace(name);
  try {
    await run(workspace);
  } finally {
    await apiClient.deleteWorkspace(workspace.id, workspace.name);
  }
}

test.describe("Workspace picker shortcut (global)", () => {
  test("opens the picker and switches workspace with arrows and Enter", async ({
    testPage,
    apiClient,
  }) => {
    await withDisposableWorkspace(apiClient, "Picker Shortcut Workspace", async (second) => {
      await testPage.goto("/");
      await expect(testPage.getByTestId("sidebar-workspace-trigger")).toBeVisible({
        timeout: 10_000,
      });

      await pressWorkspacePickerShortcut(testPage);

      await expect(testPage.getByTestId("sidebar-workspace-trigger")).toHaveAttribute(
        "data-state",
        "open",
      );
      const workspaceIds = await listedWorkspaceIds(testPage);
      expect(workspaceIds).toContain(second.id);
      expect(workspaceIds.length).toBeGreaterThanOrEqual(2);

      // The shortcut opens a controlled menu. Wait for Radix's focus handoff
      // before sending navigation keys, otherwise the first ArrowDown can land
      // on the document body on a busy CI runner.
      await expect(testPage.getByRole("menu")).toBeFocused();

      // With two Kanban boards and the E2E default Coordinator level, the
      // navigation entries precede the workspace list: overview, Integrated
      // Control, then the boards.
      await testPage.keyboard.press("ArrowDown");
      await expect(testPage.getByTestId("workspace-picker-workspace-overview")).toBeFocused();
      await testPage.keyboard.press("ArrowDown");
      await expect(testPage.getByTestId("workspace-picker-integrated-control")).toBeFocused();
      await testPage.keyboard.press("ArrowDown");
      await expect(testPage.getByTestId(`sidebar-workspace-item-${workspaceIds[0]}`)).toBeFocused();
      await testPage.keyboard.press("ArrowDown");
      await expect(testPage.getByTestId(`sidebar-workspace-item-${workspaceIds[1]}`)).toBeFocused();

      await testPage.keyboard.press("Enter");

      await expect(testPage).toHaveURL(
        (url) => url.searchParams.get("workspaceId") === workspaceIds[1],
        { timeout: 10_000 },
      );
      await expect(testPage.locator(WORKSPACE_ITEM_SELECTOR).first()).not.toBeVisible();
    });
  });

  test("keeps overview then workspaces when Coordinator is disabled", async ({
    testPage,
    apiClient,
    backend,
  }) => {
    const release = await useCoordinatorParentLevel(backend, "disabled");
    try {
      await withDisposableWorkspace(
        apiClient,
        "Disabled Coordinator Picker Workspace",
        async (second) => {
          await testPage.goto("/");
          await expect(testPage.getByTestId("sidebar-workspace-trigger")).toBeVisible({
            timeout: 10_000,
          });

          await pressWorkspacePickerShortcut(testPage);
          await expect(testPage.getByRole("menu")).toBeFocused();
          const workspaceIds = await listedWorkspaceIds(testPage);
          expect(workspaceIds).toContain(second.id);
          expect(workspaceIds.length).toBeGreaterThanOrEqual(2);
          await expect(testPage.getByTestId("workspace-picker-integrated-control")).toHaveCount(0);

          await testPage.keyboard.press("ArrowDown");
          await expect(testPage.getByTestId("workspace-picker-workspace-overview")).toBeFocused();
          await testPage.keyboard.press("ArrowDown");
          await expect(
            testPage.getByTestId(`sidebar-workspace-item-${workspaceIds[0]}`),
          ).toBeFocused();
          await testPage.keyboard.press("ArrowDown");
          await expect(
            testPage.getByTestId(`sidebar-workspace-item-${workspaceIds[1]}`),
          ).toBeFocused();
          await testPage.keyboard.press("Enter");

          await expect(testPage).toHaveURL(
            (url) => url.searchParams.get("workspaceId") === workspaceIds[1],
            { timeout: 10_000 },
          );
        },
      );
    } finally {
      await release();
    }
  });

  test("expands a collapsed sidebar before opening the picker", async ({ testPage, apiClient }) => {
    await withDisposableWorkspace(apiClient, "Collapsed Picker Workspace", async () => {
      await testPage.goto("/");
      const sidebar = testPage.getByTestId("app-sidebar");
      await expect(sidebar).toBeVisible({ timeout: 10_000 });

      await testPage.getByRole("button", { name: "Collapse sidebar" }).click();
      await expect(sidebar).toHaveAttribute("data-collapsed", "true");

      await pressWorkspacePickerShortcut(testPage);

      await expect(sidebar).toHaveAttribute("data-collapsed", "false");
      await expect(testPage.getByTestId("sidebar-workspace-trigger")).toHaveAttribute(
        "data-state",
        "open",
      );
      await expect(testPage.locator(WORKSPACE_ITEM_SELECTOR).first()).toBeVisible();
    });
  });

  test("Escape closes the picker and leaves the workspace unchanged", async ({
    testPage,
    apiClient,
  }) => {
    await withDisposableWorkspace(apiClient, "Escape Picker Workspace", async () => {
      await testPage.goto("/");
      await expect(testPage.getByTestId("sidebar-workspace-trigger")).toBeVisible({
        timeout: 10_000,
      });
      const urlBefore = testPage.url();

      await pressWorkspacePickerShortcut(testPage);
      await expect(testPage.locator(WORKSPACE_ITEM_SELECTOR).first()).toBeVisible();

      await testPage.keyboard.press("Escape");

      await expect(testPage.locator(WORKSPACE_ITEM_SELECTOR).first()).not.toBeVisible();
      expect(testPage.url()).toBe(urlBefore);

      // The store flag must have cleared on dismiss, or a second press would be
      // a no-op (open -> open).
      await pressWorkspacePickerShortcut(testPage);
      await expect(testPage.locator(WORKSPACE_ITEM_SELECTOR).first()).toBeVisible();
    });
  });

  test("does nothing below the sidebar's md boundary", async ({ testPage, apiClient }) => {
    await withDisposableWorkspace(apiClient, "Narrow Viewport Workspace", async () => {
      // 700px sits in the 640-767px band: the sidebar (and picker trigger) is
      // display:none, but the menu portals to document.body — without the
      // viewport guard it opened detached at the corner with a scroll lock.
      await testPage.setViewportSize({ width: 700, height: 800 });
      await testPage.goto("/");
      await testPage.waitForLoadState("networkidle");

      await pressWorkspacePickerShortcut(testPage);

      await expect(testPage.locator(WORKSPACE_ITEM_SELECTOR).first()).not.toBeVisible();
      await expect(testPage.locator("body")).not.toHaveAttribute("data-scroll-locked", /.+/);
    });
  });

  test("shows live per-workspace running counts without putting one on the closed trigger", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    await withDisposableWorkspace(apiClient, "Running Counts Second", async (second) => {
      const task = await apiClient.seedTask(second.id, "Second workspace running task");
      const session = await apiClient.seedTaskSession(task.task_id, {
        state: "RUNNING",
        sessionId: "workspace-running-counts-second",
      });
      let socket: WebSocketRoute | undefined;
      let connectionCount = 0;
      const heldReplacementMessages: unknown[] = [];
      await testPage.routeWebSocket(/\/ws(?:\?.*)?$/, (route) => {
        socket = route;
        connectionCount += 1;
        const server = route.connectToServer();
        if (connectionCount > 1) {
          // Hold the replacement stream so a replayed summary cannot be the
          // reason the badge updates; only the reconnect read can prove it.
          server.onMessage((message) => {
            heldReplacementMessages.push(message);
          });
        }
      });

      const initialCounts = testPage.waitForResponse(
        (response) =>
          response.request().method() === "GET" &&
          response.url().includes("/api/v1/workspaces/running-task-counts"),
      );
      await testPage.goto("/");
      await initialCounts;
      const trigger = testPage.getByTestId("sidebar-workspace-trigger");
      await expect(trigger).toBeVisible({ timeout: 10_000 });

      const tasksBadge = testPage.getByTestId("tasks-running-task-count");
      const secondBadge = testPage.getByTestId(`workspace-running-task-count-${second.id}`);
      const defaultBadge = testPage.getByTestId(
        `workspace-running-task-count-${seedData.workspaceId}`,
      );
      await expect(tasksBadge).toHaveCount(0);
      await expect(trigger.getByTestId("workspace-running-task-count")).toHaveCount(0);

      await trigger.click();
      await expect(trigger).toHaveAttribute("data-state", "open");
      await expect(defaultBadge).toHaveText("0");
      await expect(secondBadge).toHaveText("1");
      await testPage.getByTestId(`sidebar-workspace-item-${second.id}`).hover();
      await expect(testPage.getByRole("tooltip")).toContainText(
        "1 running task in Running Counts Second",
      );

      await testPage.getByTestId(`sidebar-workspace-item-${second.id}`).click();
      await expect(testPage).toHaveURL((url) => url.searchParams.get("workspaceId") === second.id, {
        timeout: 10_000,
      });
      await expect(tasksBadge).toHaveText("1");
      await expect(tasksBadge.getByTestId("tasks-running-task-count-dot")).toBeVisible();
      await expect(tasksBadge.getByTestId("tasks-running-task-count-halo")).toBeAttached();
      await testPage.emulateMedia({ colorScheme: "light" });
      await expect(testPage.locator("html")).not.toHaveClass(/(^|\s)dark(\s|$)/);
      await expectRunningCountPulse(tasksBadge);
      await testPage.emulateMedia({ colorScheme: "dark" });
      await expect(testPage.locator("html")).toHaveClass(/(^|\s)dark(\s|$)/);
      await expectRunningCountPulse(tasksBadge);
      await expectStillRunningCountUnderReducedMotion(testPage, tasksBadge);
      await testPage.emulateMedia({ reducedMotion: "no-preference", colorScheme: "light" });
      await testPage.getByRole("button", { name: "Tasks", exact: true }).hover();
      await expect(testPage.getByRole("tooltip")).toContainText(
        "1 running task in Running Counts Second",
      );

      // Opening and closing the picker must not disturb the selected badge.
      await trigger.click();
      await expect(trigger).toHaveAttribute("data-state", "open");
      await testPage.keyboard.press("Escape");
      await expect(trigger).toHaveAttribute("data-state", "closed");
      await expect(tasksBadge).toHaveText("1");

      const countRefreshed = testPage.waitForResponse(
        (response) =>
          response.request().method() === "GET" &&
          response.url().includes("/api/v1/workspaces/running-task-counts"),
      );
      await apiClient.seedTaskSession(task.task_id, {
        state: "WAITING_FOR_INPUT",
        sessionId: session.session_id,
      });
      await countRefreshed;
      await expect(tasksBadge).toHaveCount(0);

      await pressWorkspacePickerShortcut(testPage);
      await expect(trigger).toHaveAttribute("data-state", "open");
      await expect(defaultBadge).toHaveText("0");
      await expect(secondBadge).toHaveText("0");
      await testPage.keyboard.press("Escape");
      await expect(trigger).toHaveAttribute("data-state", "closed");

      // A change persisted while the socket is down must be recovered by the
      // reconnect read. Hold the replacement stream so no replayed summary can
      // make the badge pass for the wrong reason.
      await socket!.close({ code: 1012, reason: "Workspace count reconnect regression" });
      await apiClient.seedTaskSession(task.task_id, {
        state: "RUNNING",
        sessionId: session.session_id,
      });
      const reconnectResponse = new Promise<void>((resolve) => {
        const onResponse = (response: Response) => {
          if (
            response.request().method() === "GET" &&
            response.url().includes("/api/v1/workspaces/running-task-counts")
          ) {
            testPage.off("response", onResponse);
            resolve();
          }
        };
        testPage.on("response", onResponse);
      });
      await expect.poll(() => connectionCount > 1, { timeout: 15_000 }).toBe(true);
      await reconnectResponse;
      await expect(tasksBadge).toHaveText("1");
    });
  });
});
