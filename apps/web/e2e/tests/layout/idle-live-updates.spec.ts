import type { Locator, Page } from "@playwright/test";
import { test, expect } from "../../fixtures/test-base";
import type { SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import {
  attachIdleRequestCounter,
  expectNoAutomationOrCanvasReads,
  expectNoAutomationReads,
  formatIdleRequestReport,
  type IdleRequestCounter,
} from "../../helpers/idle-requests";
import { watchWs, type WsWatcher } from "../../helpers/causal-waits";
import { attachGatewayTrafficCapture } from "../../helpers/ws-traffic";
import {
  PINNED_AUTOMATION_TEST_ID,
  PINNED_CANVAS_TEST_ID,
  createLiveAutomation,
  expectPinnedNavigationReady,
  installPinFlashMonitor,
  seedIdleSurfaceFixture,
  type IdleSurfaceFixture,
} from "../../helpers/idle-live-updates-fixture";

const IDLE_WINDOW_MS = 60_000;
const MISSING_READ_WINDOW_MS = 12_000;
const UI_UPDATE_TIMEOUT_MS = 2_000;

async function openDesktopNavigation(page: Page, workspaceId: string): Promise<Locator> {
  await page.goto(`/?workspaceId=${encodeURIComponent(workspaceId)}`);
  await expect(page.getByTestId("kanban-board")).toBeVisible({ timeout: 20_000 });
  const sidebar = page.getByTestId("app-sidebar");
  await expect(sidebar).toBeVisible();
  const automationsHeader = sidebar.getByRole("button", { name: /^automations/i });
  await expect(automationsHeader).toBeVisible({ timeout: 15_000 });
  if ((await automationsHeader.getAttribute("aria-expanded")) !== "true") {
    await automationsHeader.click();
  }
  await expect(automationsHeader).toHaveAttribute("aria-expanded", "true");
  return sidebar;
}

async function expectDesktopAutomationRow(
  sidebar: Locator,
  automationId: string,
  expectedText: string,
): Promise<void> {
  const row = sidebar.getByTestId(`sidebar-automation-${automationId}`);
  await expect(row).toBeVisible({ timeout: UI_UPDATE_TIMEOUT_MS });
  await expect(row).toContainText(expectedText, { timeout: UI_UPDATE_TIMEOUT_MS });
}

async function createRenameAndRunDesktopAutomation(
  sidebar: Locator,
  apiClient: ApiClient,
  seedData: SeedData,
  liveAutomationIds: string[],
): Promise<string> {
  const createdId = await createLiveAutomation(apiClient, seedData, "Live automation");
  liveAutomationIds.push(createdId);
  await expectDesktopAutomationRow(sidebar, createdId, "Live automation");

  await apiClient.wsRequest("automation.update", {
    id: createdId,
    name: "Renamed automation",
  });
  await expectDesktopAutomationRow(sidebar, createdId, "Renamed automation");

  await apiClient.seedAutomationRun(createdId, "triggered");
  const row = sidebar.getByTestId(`sidebar-automation-${createdId}`);
  await expect(row.getByTestId(`sidebar-automation-running-${createdId}`)).toBeVisible({
    timeout: UI_UPDATE_TIMEOUT_MS,
  });
  return createdId;
}

type DetailDeleteOptions = {
  page: Page;
  sidebar: Locator;
  apiClient: ApiClient;
  ws: WsWatcher;
  counter: IdleRequestCounter;
  createdId: string;
  liveAutomationIds: string[];
};

async function deleteAutomationOnDetailAndExpectQuiet(options: DetailDeleteOptions): Promise<void> {
  const { page, sidebar, apiClient, ws, counter, createdId, liveAutomationIds } = options;
  const row = sidebar.getByTestId(`sidebar-automation-${createdId}`);
  await row.click();
  await expect(page.getByTestId("runs-rail")).toBeVisible({ timeout: 15_000 });

  const listAfterDelete = ws.waitForResponse("automation.list", {
    where: (rows) =>
      rows === null ||
      (Array.isArray(rows) && rows.every((entry) => (entry as { id?: string }).id !== createdId)),
  });
  const summariesAfterDelete = ws.waitForResponse("automation.summaries");
  await apiClient.wsRequest("automation.delete", { id: createdId });
  liveAutomationIds.length = 0;

  await expect(page.getByTestId("automation-missing")).toBeVisible({
    timeout: UI_UPDATE_TIMEOUT_MS,
  });
  await expect(page.getByTestId("automation-error")).toHaveCount(0);
  await expect(row).toHaveCount(0, { timeout: UI_UPDATE_TIMEOUT_MS });
  await Promise.all([listAfterDelete, summariesAfterDelete]);

  const report = await counter.measure(
    MISSING_READ_WINDOW_MS,
    "after a deleted automation is reported missing, no event announces a read that should not happen",
  );
  expectNoAutomationReads(report);
  await expect(page.getByTestId("automation-missing")).toBeVisible();
}

async function deleteLiveAutomations(
  apiClient: ApiClient,
  liveAutomationIds: readonly string[],
): Promise<void> {
  for (const id of liveAutomationIds) {
    await apiClient.wsRequest("automation.delete", { id }).catch(() => undefined);
  }
}

test.describe("idle live updates", () => {
  // @covers AC-PLATFORM-IDLE-LIVE-UPDATES-001.1 AC-PLATFORM-IDLE-LIVE-UPDATES-002.1 AC-PLATFORM-IDLE-LIVE-UPDATES-003.1 AC-PLATFORM-IDLE-LIVE-UPDATES-003.2
  test("an idle desktop navigation surface stays quiet and updates from API changes", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(240_000);
    const fixture: IdleSurfaceFixture = await seedIdleSurfaceFixture(testPage, apiClient, seedData);
    const liveAutomationIds: string[] = [];
    try {
      const counter = attachIdleRequestCounter(testPage);
      const ws = watchWs(testPage);
      const sidebar = await openDesktopNavigation(testPage, seedData.workspaceId);
      await expectPinnedNavigationReady(sidebar, fixture.target);
      const monitor = await installPinFlashMonitor(testPage, {
        scopeTestId: "app-sidebar",
        canvasTestId: PINNED_CANVAS_TEST_ID,
        automationTestId: PINNED_AUTOMATION_TEST_ID,
        expected: {
          canvasTitle: fixture.target.canvasTitle,
          canvasHref: fixture.target.canvasHref,
          automationName: fixture.target.automationName,
        },
      });

      const idleReport = await counter.measure(
        IDLE_WINDOW_MS,
        "an idle connected navigation surface has no event for an absent request; the absence is the assertion",
      );
      expectNoAutomationOrCanvasReads(idleReport);

      const createdId = await createRenameAndRunDesktopAutomation(
        sidebar,
        apiClient,
        seedData,
        liveAutomationIds,
      );
      await deleteAutomationOnDetailAndExpectQuiet({
        page: testPage,
        sidebar,
        apiClient,
        ws,
        counter,
        createdId,
        liveAutomationIds,
      });
      const violations = await monitor.stop();
      expect(
        violations,
        `Pinned desktop navigation flashed unavailable or unknown:\n${violations.join("\n")}\n${formatIdleRequestReport(idleReport)}`,
      ).toEqual([]);
      await expectPinnedNavigationReady(sidebar, fixture.target);
    } finally {
      await deleteLiveAutomations(apiClient, liveAutomationIds);
      await fixture.cleanup();
    }
  });

  // @covers AC-PLATFORM-IDLE-LIVE-UPDATES-003.5
  test("an idle automation pin shows running when its finished task is restarted", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);
    const fixture = await seedIdleSurfaceFixture(testPage, apiClient, seedData);
    try {
      const ws = watchWs(testPage);
      const traffic = attachGatewayTrafficCapture(testPage);
      const task = await apiClient.createTaskWithAgent(
        seedData.workspaceId,
        "Restarted automation task",
        seedData.agentProfileId,
        {
          description: "/e2e:simple-message",
          workflow_id: seedData.workflowId,
          workflow_step_id: seedData.startStepId,
          repository_ids: [seedData.repositoryId],
        },
      );
      expect(task.session_id).toBeTruthy();
      const sessionId = task.session_id;
      await expect
        .poll(
          async () =>
            (await apiClient.listTaskSessions(task.id)).sessions.find(
              (session) => session.id === sessionId,
            )?.state,
          { message: "Waiting for the task session to finish its first turn", timeout: 30_000 },
        )
        .toBe("WAITING_FOR_INPUT");
      await apiClient.stopSession({ session_id: sessionId, force: true });
      await expect
        .poll(async () => (await apiClient.getTaskSession(sessionId)).session.state, {
          message: "Waiting for the task session to be cancelled",
          timeout: 30_000,
        })
        .toBe("CANCELLED");
      await apiClient.seedAutomationRun(fixture.pinnedAutomation.id, "task_created", task.id, {
        sessionId,
      });

      const sidebar = await openDesktopNavigation(testPage, seedData.workspaceId);
      await expectPinnedNavigationReady(sidebar, fixture.target);
      const indicator = sidebar
        .getByTestId(PINNED_AUTOMATION_TEST_ID)
        .getByTestId("sidebar-shortcut-activity-indicator");
      await expect(indicator).toHaveAttribute("data-state", "idle");
      const settledFrameCount = traffic.frames.length;

      const changed = ws.waitForEvent("automation.changed", {
        where: (payload) =>
          payload.workspace_id === seedData.workspaceId &&
          payload.automation_id === fixture.pinnedAutomation.id,
        timeout: UI_UPDATE_TIMEOUT_MS,
      });
      await apiClient.launchSession({
        task_id: task.id,
        session_id: sessionId,
        intent: "resume",
      });
      await changed;
      await expect(indicator).toHaveAttribute("data-state", "running", {
        timeout: UI_UPDATE_TIMEOUT_MS,
      });

      const changedIndex = traffic.frames.findIndex(
        (frame, index) =>
          index >= settledFrameCount &&
          frame.direction === "received" &&
          frame.action === "automation.changed",
      );
      expect(changedIndex).toBeGreaterThanOrEqual(settledFrameCount);
      const timerReadsBeforeEvent = traffic.frames
        .slice(settledFrameCount, changedIndex)
        .filter((frame) => frame.direction === "sent" && frame.action === "automation.summaries");
      expect(timerReadsBeforeEvent).toEqual([]);
    } finally {
      await fixture.cleanup();
    }
  });
});
