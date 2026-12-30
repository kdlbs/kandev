import { expect, test } from "../../fixtures/test-base";
import type { Locator } from "@playwright/test";
import type { StoreApi } from "zustand";
import type { AppState } from "@/lib/state/store";
import { watchWs, type WsWatcher } from "../../helpers/causal-waits";
import { resizeColumnViaSplitview } from "../../helpers/dockview-resize";
import { assertVerticalCentersAligned } from "../../helpers/layout-assertions";
import { firstSessionId } from "../../helpers/session";
import { SessionPage } from "../../pages/session-page";
import { expectPausedOutputStaysInPlace } from "./background-work-paused-output.helpers";
import { expectNewestOutputAfterTabReturn } from "./background-work-output-following.helpers";
import { expectLiveJobSurvivesSnapshot } from "./background-work-snapshot.helpers";
import {
  expectStartTime,
  measureCommandActions,
  moveWorkloadPanelToRightDock,
  readElapsedSeconds,
} from "./background-work-viewer-helpers";

test("a live background job survives an older empty snapshot", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  await expectLiveJobSurvivesSnapshot(testPage, apiClient, seedData);
});

const RUNNING_ID = "bg-running";
const WAITING_ID = "bg-waiting";
const UNKNOWN_ID = "bg-unknown";
const COMPLETED_ID = "bg-completed";
const LONG_COMMAND =
  "npm run build --watch --filter=@kandev/a-very-long-unbroken-package-name-with-no-separators";
const LONG_DETAIL_COMMAND =
  Array.from({ length: 40 }, (_, index) => `echo line-${index}-${"x".repeat(80)}`).join("\n") +
  "\nCOMMAND-END-MARKER";
const RAW_COPY_COMMAND = '  printf "first line"\n  echo "last line"  ';
const COMPACT_35_ID = "compact-timeout-35";
const COMPACT_65_ID = "compact-timeout-65";
const DISTINCT_BUILD_ID = "compact-timeout-build";
const DISTINCT_TEST_ID = "compact-timeout-test";
const FLAGGED_SUBCOMMAND_ID = "compact-timeout-flagged-subcommand";
const NARROW_COPY_ID = "copy-feedback-narrow";

async function openBackgroundWorkFromPanelMenu(page: import("@playwright/test").Page) {
  await page.getByTestId("dockview-add-panel-btn").first().click();
  await page.getByTestId("add-panel-background-work").click();
  await expect(page.getByTestId("background-work-overview")).toBeVisible();
}

async function seedWorkloads(
  apiClient: import("../../helpers/api-client").ApiClient,
  sessionId: string,
  rows: Array<{
    work_id: string;
    title?: string;
    command?: string;
    kind?: string;
    state: string;
    exit_code?: number;
    output?: string;
    started_at?: string;
    finished_at?: string;
  }>,
  ws?: WsWatcher,
) {
  for (const row of rows) {
    const update = ws?.waitForEvent("session.background_work.updated");
    await apiClient.recordBackgroundWorkload(sessionId, {
      work_id: row.work_id,
      run_id: row.work_id,
      kind: row.kind ?? "shell",
      title: row.title ?? row.work_id,
      command: row.command,
      state: row.state,
      exit_code: row.exit_code,
      output: row.output,
      started_at: row.started_at,
      finished_at: row.finished_at,
      revision: 10,
    });
    await update;
  }
}

async function measureOutputActions(detail: Locator) {
  return detail.evaluate((panel) => {
    const scroll = panel.querySelector<HTMLElement>(
      '[data-testid="background-work-detail-scroll"]',
    )!;
    const autoScroll = panel.querySelector<HTMLElement>(
      '[data-testid="background-work-output-auto-scroll"]',
    )!;
    const clear = panel.querySelector<HTMLElement>('[data-testid="background-work-output-clear"]')!;
    const pane = scroll.getBoundingClientRect();
    const describe = (element: HTMLElement) => {
      const box = element.getBoundingClientRect();
      const target = document.elementFromPoint(box.x + box.width / 2, box.y + box.height / 2);
      return {
        left: box.left,
        right: box.right,
        height: box.height,
        center: { x: box.x + box.width / 2, y: box.y + box.height / 2 },
        centerReceivesPointer: target !== null && element.contains(target),
      };
    };

    return {
      left: pane.left,
      right: pane.right,
      autoScroll: describe(autoScroll),
      clear: describe(clear),
    };
  });
}

test.describe("Background work viewer", () => {
  test("running-only summary and Active/History separation", async ({
    apiClient,
    seedData,
    testPage,
    prCapture,
  }) => {
    test.setTimeout(120_000);
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Background work viewer",
      seedData.agentProfileId,
      {
        description: "background work viewer",
        repository_ids: [seedData.repositoryId],
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
      },
    );
    const ws = watchWs(testPage);
    await testPage.goto(`/t/${task.id}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    const sessionId = await firstSessionId(apiClient, task.id);

    await seedWorkloads(
      apiClient,
      sessionId,
      [
        { work_id: RUNNING_ID, title: "", state: "running" },
        {
          work_id: WAITING_ID,
          title: "Waiting subagent",
          kind: "subagent",
          state: "waiting",
          output: "Inspection is ready",
        },
        { work_id: UNKNOWN_ID, title: "Unknown poller", state: "unknown" },
        { work_id: COMPLETED_ID, title: "Finished job", state: "completed", exit_code: 0 },
      ],
      ws,
    );

    const chip = testPage.getByTestId("background-work-chip");
    await expect(chip).toBeVisible();
    await expect(chip).toHaveAccessibleName("1 agent · 1 background");
    await expect(chip).toHaveText("1 agent · 1 background");
    await expect(chip).toHaveAttribute("aria-expanded", "false");
    const chipBoxBefore = await chip.boundingBox();
    const statusBarBoxBefore = await testPage.getByTestId("chat-status-bar").boundingBox();
    expect(chipBoxBefore).not.toBeNull();
    expect(statusBarBoxBefore).not.toBeNull();
    await prCapture.screenshot("composer-background-pill", {
      caption: "Running job count above the composer",
    });

    await chip.click();
    const popover = testPage.getByTestId("background-work-popover");
    const summary = testPage.getByTestId("background-work-summary-list");
    await expect(popover).toBeVisible();
    await expect(summary).toBeVisible();
    await expect(chip).toBeVisible();
    await expect(chip).toHaveAttribute("aria-expanded", "true");
    await expect(summary.getByTestId("background-work-summary-close")).toHaveCount(0);
    const chipBoxAfter = await chip.boundingBox();
    const statusBarBoxAfter = await testPage.getByTestId("chat-status-bar").boundingBox();
    const popoverBox = await popover.boundingBox();
    expect(chipBoxAfter).not.toBeNull();
    expect(statusBarBoxAfter).not.toBeNull();
    expect(popoverBox).not.toBeNull();
    expect(Math.abs(chipBoxAfter!.y - chipBoxBefore!.y)).toBeLessThanOrEqual(1);
    expect(Math.abs(chipBoxAfter!.width - chipBoxBefore!.width)).toBeLessThanOrEqual(1);
    expect(Math.abs(statusBarBoxAfter!.height - statusBarBoxBefore!.height)).toBeLessThanOrEqual(1);
    expect(popoverBox!.y + popoverBox!.height).toBeLessThanOrEqual(chipBoxAfter!.y + 2);
    await expect(summary.getByTestId(`background-work-summary-item-${RUNNING_ID}`)).toBeVisible();
    const agentsSection = summary.getByTestId("background-work-agents-section");
    await expect(agentsSection).toBeVisible();
    const waitingAgent = agentsSection
      .locator('[data-testid^="agent-list-item-"]')
      .filter({ hasText: "Waiting subagent" });
    await expect(waitingAgent).toBeVisible();
    await expect(waitingAgent).toContainText("Waiting for you");
    const backgroundSection = summary.getByTestId("background-work-background-section");
    await expect(backgroundSection).not.toContainText("Waiting subagent");
    await expect(summary.getByTestId(`background-work-summary-item-${WAITING_ID}`)).toHaveCount(0);
    await expect(summary.getByTestId(`background-work-summary-item-${UNKNOWN_ID}`)).toHaveCount(0);
    await expect(summary).not.toContainText("Unknown poller");
    await prCapture.screenshot("background-work-running-summary", {
      caption: "Toggleable floating popover above the chip with one row per running job",
    });

    // Clicking the chip again toggles the popover closed without shifting layout.
    await chip.click();
    await expect(summary).toBeHidden();
    await expect(chip).toHaveAttribute("aria-expanded", "false");
    await chip.click();
    await expect(summary).toBeVisible();

    await summary.getByTestId("background-work-view-all-button").click();
    const overview = testPage.getByTestId("background-work-overview");
    await expect(overview).toBeVisible();
    await expect(overview.getByText("Background Work", { exact: true })).toHaveCount(0);
    await expect(testPage.getByTestId("background-work-tab-active")).toContainText("Active (1)");
    await expect(testPage.getByTestId("background-work-tab-history")).toContainText("History (2)");
    const running = overview.getByTestId(`background-workload-card-${RUNNING_ID}`);
    const badge = running.getByTestId(`background-work-state-${RUNNING_ID}`);
    await expect(badge).toHaveText("Running");
    await expect(running.getByText("Output unavailable", { exact: true })).toBeVisible();
    await expect(running.getByRole("button")).toHaveAccessibleName(
      /Shell.*Running.*Output unavailable/,
    );
    await assertVerticalCentersAligned(
      running.getByText("Shell", { exact: true }),
      badge,
      "Shell and status",
    );
    await expect(testPage.getByTestId(`background-workload-card-${WAITING_ID}`)).toHaveCount(0);
    await expect(testPage.getByTestId(`background-workload-card-${UNKNOWN_ID}`)).toHaveCount(0);
    await prCapture.screenshot("background-work-desktop-overview", {
      caption:
        "Desktop Background Work tab with clickable job rows and an output availability notice",
    });

    await testPage.getByTestId("background-work-tab-history").click();
    await expect(testPage.getByTestId(`background-workload-card-${UNKNOWN_ID}`)).toBeVisible();
    await expect(testPage.getByTestId(`background-work-state-${UNKNOWN_ID}`)).toHaveText("Unknown");
    await expect(testPage.getByTestId(`background-work-state-${COMPLETED_ID}`)).toHaveText(
      "Completed",
    );

    // Counts stay independent from the query, and an empty search keeps the
    // selected History tab instead of resetting to Active.
    await testPage.getByTestId("background-work-search").fill("missing");
    await expect(testPage.getByTestId("background-work-empty")).toHaveText(
      "No matching background work.",
    );
    await expect(testPage.getByTestId("background-work-tab-history")).toContainText("History (2)");
    await testPage.getByTestId("background-work-search").fill("");

    // A live transition never closes the open overview or changes its tab.
    await apiClient.recordBackgroundWorkload(sessionId, {
      work_id: RUNNING_ID,
      run_id: RUNNING_ID,
      kind: "shell",
      title: "",
      state: "completed",
      exit_code: 0,
      revision: 11,
    });
    await expect(testPage.getByTestId("background-work-tab-active")).toContainText("Active (0)");
    await expect(testPage.getByTestId("background-work-tab-history")).toContainText("History (3)");
    await expect(testPage.getByTestId("background-work-tab-history")).toHaveAttribute(
      "data-state",
      "active",
    );
    await expect(chip).toHaveAttribute("aria-label", "1 agent");
    await session.clickSessionChatTab();
    await expect(chip).toBeVisible();
    await expect(chip).toHaveAccessibleName("1 agent");
  });

  test("running summary presents one compact, accessible action per job", async ({
    apiClient,
    seedData,
    testPage,
    prCapture,
  }) => {
    test.setTimeout(120_000);
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Compact background job row",
      seedData.agentProfileId,
      {
        description: "compact background job row",
        repository_ids: [seedData.repositoryId],
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
      },
    );
    const ws = watchWs(testPage);
    await testPage.goto(`/t/${task.id}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    const sessionId = await firstSessionId(apiClient, task.id);
    const rawTitle = "timeout 35 sprite exec -- bash -lc 'echo compact label'";
    await seedWorkloads(
      apiClient,
      sessionId,
      [
        { work_id: "compact-row-job", title: rawTitle, kind: "shell", state: "running" },
        {
          work_id: "compact-row-second-job",
          title: "Inspect recent changes",
          kind: "shell",
          state: "running",
        },
        {
          work_id: "compact-row-monitor",
          title: "Claude Monitor",
          kind: "monitor",
          state: "running",
        },
      ],
      ws,
    );

    const chip = testPage.getByTestId("background-work-chip");
    await expect(chip).toBeVisible();
    await chip.click();
    const summary = testPage.getByTestId("background-work-summary-list");
    const row = summary.getByTestId("background-work-summary-item-compact-row-job");
    await expect(row).toBeVisible();
    const action = row.getByTestId("background-work-open-button-compact-row-job");
    await expect(action).toHaveRole("button");
    await expect(action).toContainText("sprite exec (35s limit)");
    await expect(row.getByText("Running", { exact: true })).toHaveCount(0);
    await expect(row.locator("button")).toHaveCount(1);
    await expect(action).toHaveAccessibleName(new RegExp(`Open Shell ${rawTitle}`));
    await expect(summary).toHaveAccessibleName("3 Background Jobs");
    const monitorRow = summary.getByTestId("background-work-summary-item-compact-row-monitor");
    await expect(monitorRow.getByText("Monitor", { exact: true })).toBeVisible();
    await expect(monitorRow.locator("button")).toHaveCount(1);
    await prCapture.screenshot("background-work-running-summary-with-monitor", {
      caption: "One row action per running job, with Monitor identified in text",
    });

    for (let remaining = 8; remaining > 0; remaining--) {
      if (await action.evaluate((element) => element === document.activeElement)) break;
      await testPage.keyboard.press("Tab");
    }
    await expect(action).toBeFocused();
    await testPage.keyboard.press("Enter");
    await expect(testPage.getByTestId("background-work-detail-compact-row-job")).toBeVisible();
  });

  test("keeps compact job tabs distinct and closable through narrow split overflow", async ({
    apiClient,
    seedData,
    testPage,
    prCapture,
  }) => {
    test.setTimeout(180_000);
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Compact background job tabs",
      seedData.agentProfileId,
      {
        description: "compact background job tabs",
        repository_ids: [seedData.repositoryId],
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
      },
    );
    const ws = watchWs(testPage);
    await testPage.goto(`/t/${task.id}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    const sessionId = await firstSessionId(apiClient, task.id);
    await seedWorkloads(
      apiClient,
      sessionId,
      [
        {
          work_id: COMPACT_35_ID,
          title: "timeout 35 sprite exec -- bash -lc 'echo first job'",
          state: "running",
        },
        {
          work_id: COMPACT_65_ID,
          title: "timeout 65s sprite exec -- bash -lc 'echo second job'",
          state: "running",
        },
        {
          work_id: DISTINCT_BUILD_ID,
          title: "timeout 60 npm run build",
          state: "running",
        },
        {
          work_id: DISTINCT_TEST_ID,
          title: "timeout 60 npm run test",
          state: "running",
        },
        {
          work_id: FLAGGED_SUBCOMMAND_ID,
          title: "timeout 30 git -C /repo status",
          state: "running",
        },
      ],
      ws,
    );

    await session.addPanelButton().click();
    await testPage.getByRole("menuitem", { name: "Plan", exact: true }).click();
    await session.clickSessionChatTab();

    const openRunningJob = async (workId: string) => {
      await session.clickSessionChatTab();
      await testPage.getByTestId("background-work-chip").click();
      await testPage.getByTestId(`background-work-open-button-${workId}`).click();
      await expect(testPage.getByTestId(`background-work-detail-${workId}`)).toBeVisible();
    };

    await openRunningJob(COMPACT_35_ID);
    await openRunningJob(COMPACT_65_ID);
    await openRunningJob(COMPACT_35_ID);

    await openRunningJob(DISTINCT_BUILD_ID);
    await openRunningJob(DISTINCT_TEST_ID);
    const buildTab = testPage.locator(`.dv-tab:has([data-workload-id="${DISTINCT_BUILD_ID}"])`);
    const testTab = testPage.locator(`.dv-tab:has([data-workload-id="${DISTINCT_TEST_ID}"])`);
    await expect(buildTab.locator(".dv-default-tab-content")).toHaveText(
      "npm run build (60s limit)",
    );
    await expect(testTab.locator(".dv-default-tab-content")).toHaveText("npm run test (60s limit)");
    await openRunningJob(FLAGGED_SUBCOMMAND_ID);
    const flaggedTab = testPage.locator(
      `.dv-tab:has([data-workload-id="${FLAGGED_SUBCOMMAND_ID}"])`,
    );
    await expect(flaggedTab.locator(".dv-default-tab-content")).toHaveText(
      "git /repo status (30s limit)",
    );
    const flaggedTabBox = await flaggedTab.boundingBox();
    expect(flaggedTabBox).not.toBeNull();
    expect(flaggedTabBox!.width).toBeLessThanOrEqual(180);
    await prCapture.screenshot("background-work-same-timeout-tab-labels", {
      caption: "Same-timeout commands and a leading flag retain distinct compact tab names",
    });
    await flaggedTab.hover();
    await flaggedTab.locator(".dv-default-tab-action").click();
    const [buildTabBox, testTabBox] = await Promise.all([
      buildTab.boundingBox(),
      testTab.boundingBox(),
    ]);
    expect(buildTabBox).not.toBeNull();
    expect(testTabBox).not.toBeNull();
    expect(buildTabBox!.width).toBeLessThanOrEqual(180);
    expect(testTabBox!.width).toBeLessThanOrEqual(180);
    await buildTab.hover();
    await buildTab.locator(".dv-default-tab-action").click();
    await testTab.hover();
    await testTab.locator(".dv-default-tab-action").click();

    const tab35 = testPage.locator(`.dv-tab:has([data-workload-id="${COMPACT_35_ID}"])`);
    const tab65 = testPage.locator(`.dv-tab:has([data-workload-id="${COMPACT_65_ID}"])`);
    await expect(tab35).toHaveCount(1);
    await expect(tab65).toHaveCount(1);
    await expect(tab35.locator(".dv-default-tab-content")).toHaveText("sprite exec (35s limit)");
    await expect(tab65.locator(".dv-default-tab-content")).toHaveText("sprite exec (65s limit)");

    const [tab35Box, tab65Box, close35Box, close65Box] = await Promise.all([
      tab35.boundingBox(),
      tab65.boundingBox(),
      tab35.locator(".dv-default-tab-action").boundingBox(),
      tab65.locator(".dv-default-tab-action").boundingBox(),
    ]);
    expect(tab35Box).not.toBeNull();
    expect(tab65Box).not.toBeNull();
    expect(close35Box).not.toBeNull();
    expect(close65Box).not.toBeNull();
    expect(tab35Box!.width).toBeLessThanOrEqual(180);
    expect(tab65Box!.width).toBeLessThanOrEqual(180);
    expect(close35Box!.width).toBeGreaterThan(0);
    expect(close65Box!.width).toBeGreaterThan(0);
    await prCapture.screenshot("background-work-compact-tabs-wide", {
      caption: "Distinct 35-second and 65-second job tabs retain their close controls",
    });

    await session.clickSessionChatTab();
    await testPage.getByTestId("background-work-chip").click();
    await testPage.getByTestId("background-work-view-all-button").click();
    await expect(testPage.getByTestId("background-work-overview")).toBeVisible();

    await testPage.evaluate(
      ({ sessionId, workIds }) => {
        type DockApi = {
          activePanel?: { id: string };
          getPanel: (id: string) => unknown;
          addPanel: (options: {
            id: string;
            component: string;
            title: string;
            position: { referencePanel: string; direction: "right" };
          }) => unknown;
        };
        const api = (window as Window & { __dockviewApi__?: DockApi }).__dockviewApi__;
        if (!api) throw new Error("dockview api not exposed");
        let files = api.getPanel("files") as { group: { id: string } } | undefined;
        if (!files) {
          const referencePanelId = api.activePanel?.id;
          if (!referencePanelId) throw new Error("no active panel to split beside");
          api.addPanel({
            id: "files",
            component: "files",
            title: "Files",
            position: { referencePanel: referencePanelId, direction: "right" },
          });
          files = api.getPanel("files") as { group: { id: string } } | undefined;
        }
        if (!files) throw new Error("files panel was not created");
        const targetGroup = files.group;
        for (const workId of workIds) {
          const panel = api.getPanel(`background-work:${sessionId}:${workId}`) as
            | { api: { moveTo: (options: { group: unknown; position: "center" }) => void } }
            | undefined;
          if (!panel) throw new Error(`job panel ${workId} was not created`);
          panel.api.moveTo({ group: targetGroup, position: "center" });
        }
      },
      { sessionId, workIds: [COMPACT_35_ID, COMPACT_65_ID] },
    );
    expect(await resizeColumnViaSplitview(testPage, "right", 200)).toBe(200);

    const strip = testPage.locator(
      `.dv-tabs-and-actions-container:has([data-workload-id="${COMPACT_35_ID}"])`,
    );
    const tabsRow = strip.locator(".dv-tabs-container");
    await expect
      .poll(() => tabsRow.evaluate((element) => element.scrollWidth - element.clientWidth))
      .toBeGreaterThan(0);
    const overflowButton = strip.locator(".dv-tabs-overflow-dropdown-default");
    await expect(overflowButton).toBeVisible();
    await prCapture.screenshot("background-work-compact-tabs-narrow", {
      caption: "Narrow split keeps a visible overflow control beside compact job tabs",
    });

    await overflowButton.click();
    const overflowTarget = testPage
      .locator(".dv-tabs-overflow-container .dv-default-tab-content")
      .filter({ hasText: "sprite exec (65s limit)" });
    await expect(overflowTarget).toBeVisible();
    await prCapture.screenshot("background-work-compact-tabs-overflow-menu", {
      caption: "The compact job labels remain readable in the narrow split overflow menu",
    });
    await overflowTarget.click();
    await expect(tab65).toHaveClass(/dv-active-tab/);
    await tab65.locator(".dv-default-tab-action").click();
    await expect(tab65).toHaveCount(0);

    await session.clickSessionChatTab();
    await testPage.getByTestId("background-work-chip").click();
    await expect(
      testPage.getByTestId(`background-work-summary-item-${COMPACT_65_ID}`),
    ).toBeVisible();
  });

  test("restores a raw-title job tab within the cap before its workload snapshot resolves", async ({
    apiClient,
    seedData,
    testPage,
    prCapture,
  }) => {
    test.setTimeout(120_000);
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Restore compact background tab",
      seedData.agentProfileId,
      {
        description: "restore compact background tab",
        repository_ids: [seedData.repositoryId],
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
      },
    );
    await testPage.goto(`/t/${task.id}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    await session.waitForDockviewReady();
    const sessionId = await firstSessionId(apiClient, task.id);
    const workId = "restore-raw-command-tab";
    const panelId = `background-work:${sessionId}:${workId}`;
    const rawTitle =
      "timeout 35 sprite exec -- bash -lc 'echo old title remains saved until the job loads'";
    await apiClient.recordBackgroundWorkload(sessionId, {
      work_id: workId,
      run_id: workId,
      kind: "shell",
      title: rawTitle,
      state: "running",
      revision: 10,
    });
    await openBackgroundWorkFromPanelMenu(testPage);
    await testPage.getByTestId(`background-workload-title-${workId}`).click();

    const tab = testPage.locator(`.dv-tab:has([data-workload-id="${workId}"])`);
    await expect(tab).toHaveCount(1);
    await expect(tab.locator(".dv-default-tab-content")).toHaveText("sprite exec (35s limit)");

    await testPage.evaluate(
      ({ id, title }) => {
        type DockApi = {
          getPanel: (panelId: string) => { api: { setTitle: (value: string) => void } } | undefined;
        };
        const w = window as Window & {
          __dockviewApi__?: DockApi;
          __persistDockviewLayout__?: () => void;
        };
        const panel = w.__dockviewApi__?.getPanel(id);
        if (!panel) throw new Error(`panel ${id} not found`);
        if (typeof w.__persistDockviewLayout__ !== "function") {
          throw new Error("dockview layout persistence helper not exposed");
        }
        panel.api.setTitle(title);
        w.__persistDockviewLayout__();
      },
      { id: panelId, title: rawTitle },
    );
    await expect(tab.locator(".dv-default-tab-content")).toHaveText(rawTitle);

    let releaseSnapshot!: () => void;
    let markSnapshotStarted!: () => void;
    const released = new Promise<void>((resolve) => (releaseSnapshot = resolve));
    const snapshotStarted = new Promise<void>((resolve) => (markSnapshotStarted = resolve));
    await testPage.route(`**/api/v1/task-sessions/${sessionId}/background-work`, async (route) => {
      const response = await route.fetch();
      markSnapshotStarted();
      await released;
      await route.fulfill({ response });
    });

    try {
      await testPage.reload();
      const restoredSession = new SessionPage(testPage);
      await restoredSession.waitForDockviewReady();
      await snapshotStarted;
      const restoredTab = testPage.locator(`.dv-tab:has([data-workload-id="${workId}"])`);
      await expect(restoredTab).toHaveCount(1);
      await expect(restoredTab.locator(".dv-default-tab-content")).toHaveText(rawTitle);
      const [tabBox, closeBox] = await Promise.all([
        restoredTab.boundingBox(),
        restoredTab.locator(".dv-default-tab-action").boundingBox(),
      ]);
      expect(tabBox).not.toBeNull();
      expect(closeBox).not.toBeNull();
      expect(tabBox!.width).toBeLessThanOrEqual(180);
      expect(closeBox!.width).toBeGreaterThan(0);
      await prCapture.screenshot("background-work-restored-tab-pending", {
        caption: "A restored raw command title stays capped while the workload read is pending",
      });

      releaseSnapshot();
      await testPage.waitForFunction((id) => {
        const store = (window as Window & { __KANDEV_E2E_STORE__: StoreApi<AppState> })
          .__KANDEV_E2E_STORE__;
        return store.getState().backgroundWork.loadingBySessionId[id] === false;
      }, sessionId);
      await expect(restoredTab.locator(".dv-default-tab-content")).toHaveText(
        "sprite exec (35s limit)",
      );
      await expect(testPage.getByTestId(`background-work-detail-${workId}`)).toBeVisible();
      await prCapture.screenshot("background-work-restored-tab-hydrated", {
        caption: "The restored tab resolves to the workload's compact label after loading",
      });
    } finally {
      releaseSnapshot();
    }
  });

  // @covers AC-AGENTS-BACKGROUND-WORK-TIMING-001.1, AC-AGENTS-BACKGROUND-WORK-TIMING-001.2
  // @covers AC-AGENTS-BACKGROUND-WORK-TIMING-001.3, AC-AGENTS-BACKGROUND-WORK-TIMING-001.4
  test("shows when jobs started and how long they ran", async ({
    apiClient,
    seedData,
    testPage,
    prCapture,
  }) => {
    test.setTimeout(120_000);
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Background work timing",
      seedData.agentProfileId,
      {
        description: "background work timing",
        repository_ids: [seedData.repositoryId],
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
      },
    );
    const ws = watchWs(testPage);
    await testPage.goto(`/t/${task.id}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    const sessionId = await firstSessionId(apiClient, task.id);
    const endedId = "bg-ended";
    const runningStart = new Date(Date.now() - 134_000).toISOString();
    const finishedStart = "2026-12-01T09:00:00Z";
    const finishedAt = "2026-12-01T09:03:05Z";
    await seedWorkloads(
      apiClient,
      sessionId,
      [
        {
          work_id: RUNNING_ID,
          title: "Watch the build",
          state: "running",
          output: Array.from({ length: 200 }, (_, index) => `line ${index}`).join("\n"),
          started_at: runningStart,
        },
        {
          work_id: COMPLETED_ID,
          title: "Finished job",
          state: "completed",
          exit_code: 0,
          started_at: finishedStart,
          finished_at: finishedAt,
        },
        {
          work_id: endedId,
          title: "Ended job",
          state: "ended",
          started_at: finishedStart,
          finished_at: finishedAt,
        },
        { work_id: UNKNOWN_ID, title: "Unknown poller", state: "unknown" },
      ],
      ws,
    );

    const card = (workId: string) => testPage.getByTestId(`background-workload-card-${workId}`);
    const openJob = async (tab: "active" | "history", workId: string) => {
      await openBackgroundWorkFromPanelMenu(testPage);
      await testPage.getByTestId(`background-work-tab-${tab}`).click();
      await card(workId).getByRole("button").click();
      const detail = testPage.getByTestId(`background-work-detail-${workId}`);
      await expect(detail).toBeVisible();
      return detail;
    };

    await openBackgroundWorkFromPanelMenu(testPage);
    await expectStartTime(card(RUNNING_ID), runningStart);
    await prCapture.screenshot("background-work-timing-active-rows", {
      caption: "Active job rows show when each job started",
    });
    await testPage.getByTestId("background-work-tab-history").click();
    await expectStartTime(card(COMPLETED_ID), finishedStart);
    await expectStartTime(card(endedId), finishedStart);
    await expect(card(UNKNOWN_ID)).toBeVisible();
    await expect(card(UNKNOWN_ID).getByTestId("background-work-started-at")).toHaveCount(0);
    await prCapture.screenshot("background-work-timing-history-rows", {
      caption: "History rows show the start and omit it when it is unknown",
    });

    const running = await openJob("active", RUNNING_ID);
    await expectStartTime(running, runningStart);
    const output = running.getByTestId("background-work-detail-scroll");
    const scrolled = await output.evaluate((element) => {
      element.scrollTop = Math.floor((element.scrollHeight - element.clientHeight) / 2);
      return element.scrollTop;
    });
    expect(scrolled).toBeGreaterThan(0);
    const elapsed = await readElapsedSeconds(running);
    expect(elapsed).toBeGreaterThanOrEqual(134);
    await expect.poll(() => readElapsedSeconds(running)).toBeGreaterThan(elapsed + 1);
    expect(await output.evaluate((element) => element.scrollTop)).toBe(scrolled);
    // Assistive technology must not announce every tick.
    await expect(
      running
        .getByTestId("background-work-timing")
        .locator("xpath=ancestor-or-self::*[@aria-live or @role='status' or @role='timer']"),
    ).toHaveCount(0);
    await prCapture.screenshot("background-work-timing-running-detail", {
      caption: "A running job shows its start and live elapsed time",
    });

    const unknown = await openJob("history", UNKNOWN_ID);
    await expect(unknown.getByTestId("background-work-timing")).toHaveCount(0);

    const expectFinishedDetails = async () => {
      const ended = await openJob("history", endedId);
      await expectStartTime(ended, finishedStart);
      await expect(ended.getByTestId("background-work-timing")).not.toContainText(
        /Elapsed|Duration/,
      );
      const completed = await openJob("history", COMPLETED_ID);
      await expectStartTime(completed, finishedStart);
      await expect(completed.getByTestId("background-work-duration")).toHaveText("Duration 3m 5s");
    };
    await expectFinishedDetails();
    await prCapture.screenshot("background-work-timing-completed-detail", {
      caption: "A completed job shows its start and fixed duration",
    });

    // The open job tab, not the chat, is the one restored in front.
    await testPage.reload();
    await expect(testPage.getByTestId(`background-work-detail-${COMPLETED_ID}`)).toBeVisible();
    await expectFinishedDetails();
  });

  test("independent entry reaches history without a chip and contains long commands", async ({
    apiClient,
    seedData,
    testPage,
    prCapture,
  }) => {
    test.setTimeout(120_000);
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Background work history entry",
      seedData.agentProfileId,
      {
        description: "background work history",
        repository_ids: [seedData.repositoryId],
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
      },
    );
    const ws = watchWs(testPage);
    await testPage.goto(`/t/${task.id}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    const sessionId = await firstSessionId(apiClient, task.id);

    await seedWorkloads(
      apiClient,
      sessionId,
      [
        {
          work_id: UNKNOWN_ID,
          title: "Capture build output",
          command: LONG_COMMAND,
          state: "unknown",
        },
        { work_id: COMPLETED_ID, title: "Finished job", state: "completed", exit_code: 0 },
      ],
      ws,
    );

    await testPage.getByTestId("dockview-add-panel-btn").first().press("Enter");
    const menuItem = testPage.getByTestId("add-panel-background-work");
    await expect(menuItem).toBeVisible();
    await testPage.keyboard.type("background");
    await expect(menuItem).toBeFocused();
    await testPage.keyboard.press("Enter");
    await expect(testPage.getByTestId("background-work-tab-history")).toHaveAttribute(
      "data-state",
      "active",
    );
    await expect(testPage.getByTestId(`background-workload-card-${UNKNOWN_ID}`)).toBeVisible();
    await expect(testPage.getByTestId(`background-workload-card-${COMPLETED_ID}`)).toBeVisible();
    await expect(testPage.getByTestId("background-work-chip")).toHaveCount(0);

    const row = testPage.getByTestId(`background-workload-card-${UNKNOWN_ID}`).getByRole("button");
    for (let tabsRemaining = 25; tabsRemaining > 0; tabsRemaining--) {
      if (await row.evaluate((element) => element.matches(":focus"))) break;
      await testPage.keyboard.press("Tab");
    }
    await expect(row).toBeFocused();
    await testPage.keyboard.press("Enter");
    const detail = testPage.getByTestId(`background-work-detail-${UNKNOWN_ID}`);
    await expect(detail).toBeVisible();
    await expect(testPage.getByTestId("background-work-detail-command-preview")).toContainText(
      LONG_COMMAND,
    );
    await expect(
      detail.getByText("Output is not available for this job", { exact: true }),
    ).toBeVisible();
    await prCapture.screenshot("background-work-detail-output-unavailable", {
      caption: "A shell command remains inspectable when the workload has no readable output",
    });

    const overflow = await testPage.evaluate(() => {
      const documentOverflow =
        document.documentElement.scrollWidth - document.documentElement.clientWidth;
      const panel = document.querySelector<HTMLElement>('[data-testid^="background-work-detail-"]');
      const panelOverflow = panel ? panel.scrollWidth - panel.clientWidth : 0;
      return Math.max(documentOverflow, panelOverflow);
    });
    expect(overflow).toBeLessThanOrEqual(0);
  });

  test("narrow fine-pointer viewport keeps touch-sized running inspection", async ({
    apiClient,
    seedData,
    testPage,
    prCapture,
  }) => {
    test.setTimeout(120_000);
    await testPage.setViewportSize({ width: 320, height: 720 });
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Narrow fine-pointer background work",
      seedData.agentProfileId,
      {
        description: "narrow fine-pointer background work",
        repository_ids: [seedData.repositoryId],
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
      },
    );
    const ws = watchWs(testPage);
    await testPage.goto(`/t/${task.id}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    const sessionId = await firstSessionId(apiClient, task.id);

    await seedWorkloads(
      apiClient,
      sessionId,
      [{ work_id: RUNNING_ID, title: LONG_COMMAND, state: "running" }],
      ws,
    );

    const chip = testPage.getByTestId("background-work-chip");
    await expect(chip).toBeVisible();
    const chipBox = await chip.boundingBox();
    expect(chipBox).not.toBeNull();
    expect(chipBox!.height).toBeGreaterThanOrEqual(44);
    expect(chipBox!.width).toBeGreaterThanOrEqual(44);

    await chip.click();
    const summary = testPage.getByTestId("background-work-summary-list");
    await expect(summary).toBeVisible();
    const open = summary.getByTestId(`background-work-open-button-${RUNNING_ID}`);
    const openBox = await open.boundingBox();
    expect(openBox).not.toBeNull();
    expect(openBox!.height).toBeGreaterThanOrEqual(44);
    expect(openBox!.width).toBeGreaterThanOrEqual(44);

    const overflow = await testPage.evaluate(
      () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
    );
    expect(overflow).toBeLessThanOrEqual(0);
    await prCapture.screenshot("background-work-narrow-320-summary", {
      caption: "The running summary remains contained in a 320px fine-pointer viewport",
    });
  });

  test("keeps a command taller than the detail viewport reachable while scrolling", async ({
    apiClient,
    seedData,
    testPage,
    prCapture,
  }) => {
    test.setTimeout(120_000);
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Tall background command",
      seedData.agentProfileId,
      {
        description: "tall background command",
        repository_ids: [seedData.repositoryId],
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
      },
    );
    await testPage.goto(`/t/${task.id}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    const sessionId = await firstSessionId(apiClient, task.id);

    await apiClient.recordBackgroundWorkload(sessionId, {
      work_id: UNKNOWN_ID,
      run_id: UNKNOWN_ID,
      kind: "shell",
      title: "Inspect the full build command",
      command: LONG_DETAIL_COMMAND,
      state: "unknown",
      output: "OUTPUT-END-MARKER",
      capabilities: {
        discovery: "snapshot",
        output: "stream",
        transcript: false,
        parentage: false,
        reasoning_summary: false,
        attributable_usage: false,
      },
      revision: 10,
    });

    await openBackgroundWorkFromPanelMenu(testPage);
    await testPage.getByTestId(`background-workload-title-${UNKNOWN_ID}`).click();
    const detail = testPage.getByTestId(`background-work-detail-${UNKNOWN_ID}`);
    await expect(detail).toBeVisible();
    const toolbar = testPage.getByTestId("background-work-detail-toolbar");
    await expect(toolbar).toBeVisible();
    await expect(toolbar.getByPlaceholder("Search output...")).toBeVisible();
    await expect(toolbar.getByRole("button", { name: "Auto-scroll: on" })).toBeVisible();
    await expect(toolbar.getByRole("button", { name: "Clear view" })).toBeVisible();
    const toolbarState = toolbar.getByTestId(`background-work-state-${UNKNOWN_ID}`);
    await expect(toolbarState).toBeVisible();
    await expect(testPage.getByTestId("background-work-detail-header")).toHaveCount(0);
    const toolbarCenters = await Promise.all(
      [
        toolbarState,
        toolbar.getByPlaceholder("Search output..."),
        toolbar.getByRole("button", { name: "Auto-scroll: on" }),
        toolbar.getByRole("button", { name: "Clear view" }),
      ].map(async (control) => {
        const box = await control.boundingBox();
        expect(box).not.toBeNull();
        return box!.y + box!.height / 2;
      }),
    );
    expect(Math.max(...toolbarCenters) - Math.min(...toolbarCenters)).toBeLessThanOrEqual(3);
    await prCapture.screenshot("background-work-detail-collapsed", {
      caption:
        "Desktop detail combines status and output controls above a one-line command preview",
    });

    const scroll = testPage.getByTestId("background-work-detail-scroll");
    const preview = testPage.getByTestId("background-work-detail-command-preview");
    expect(await preview.evaluate((element) => getComputedStyle(element).whiteSpace)).toBe(
      "nowrap",
    );
    await testPage.getByRole("button", { name: "Show command" }).click();
    const metrics = await scroll.evaluate((element) => ({
      scrollHeight: element.scrollHeight,
      clientHeight: element.clientHeight,
    }));
    expect(metrics.scrollHeight).toBeGreaterThan(metrics.clientHeight);
    const command = testPage.getByTestId("background-work-detail-command");
    await expect(command).toContainText("COMMAND-END-MARKER");
    await prCapture.screenshot("background-work-detail-expanded", {
      caption: "Expanded multiline shell command wraps above logs in the same detail scroller",
    });
    await command.evaluate((element) => element.scrollIntoView({ block: "end" }));
    const [commandBox, scrollBox] = await Promise.all([
      command.boundingBox(),
      scroll.boundingBox(),
    ]);
    expect(commandBox).not.toBeNull();
    expect(scrollBox).not.toBeNull();
    expect(commandBox!.y + commandBox!.height).toBeLessThanOrEqual(
      scrollBox!.y + scrollBox!.height + 1,
    );
    expect(commandBox!.y + commandBox!.height).toBeGreaterThanOrEqual(scrollBox!.y);

    await expect(detail.getByTestId(`background-work-state-${UNKNOWN_ID}`)).toBeVisible();
    await expect(detail.getByTestId("background-work-actions-unavailable")).toBeVisible();

    await resizeColumnViaSplitview(testPage, "right", 400);
    const narrowToolbar = testPage.getByTestId("background-work-detail-toolbar");
    const narrowBounds = await narrowToolbar.evaluate((element) => {
      const rect = element.getBoundingClientRect();
      return {
        left: rect.left,
        right: rect.right,
        width: rect.width,
        clientWidth: element.clientWidth,
        scrollWidth: element.scrollWidth,
        controls: Array.from(element.querySelectorAll<HTMLElement>("button, input")).map(
          (control) => {
            const box = control.getBoundingClientRect();
            return { left: box.left, right: box.right };
          },
        ),
      };
    });
    expect(narrowBounds.width).toBeLessThan(600);
    expect(narrowBounds.scrollWidth).toBeLessThanOrEqual(narrowBounds.clientWidth);
    for (const control of narrowBounds.controls) {
      expect(control.left).toBeGreaterThanOrEqual(narrowBounds.left - 1);
      expect(control.right).toBeLessThanOrEqual(narrowBounds.right + 1);
    }
    await prCapture.screenshot("background-work-detail-narrow", {
      caption: "Status, search and output actions stay inside the narrow detail panel",
    });

    await scroll.evaluate((element) => {
      element.scrollTop = element.scrollHeight;
    });
    await expect(scroll.getByText(/OUTPUT-END-MARKER/)).toBeVisible();

    const overflow = await testPage.evaluate(
      () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
    );
    expect(overflow).toBeLessThanOrEqual(0);
  });

  test("keeps paused job output in place while the window rolls", async ({
    apiClient,
    seedData,
    testPage,
    prCapture,
  }) => {
    test.setTimeout(120_000);
    await expectPausedOutputStaysInPlace({ apiClient, seedData, page: testPage, prCapture });
  });

  test("shows the newest job output after returning to its tab", async ({
    apiClient,
    seedData,
    testPage,
    prCapture,
  }) => {
    test.setTimeout(120_000);
    await expectNewestOutputAfterTabReturn({ apiClient, seedData, page: testPage, prCapture });
  });

  test("copies the exact raw shell command in collapsed and expanded states", async ({
    apiClient,
    seedData,
    testPage,
    prCapture,
  }) => {
    test.setTimeout(120_000);
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Copy background command",
      seedData.agentProfileId,
      {
        description: "copy background command",
        repository_ids: [seedData.repositoryId],
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
      },
    );
    await testPage.goto(`/t/${task.id}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    const sessionId = await firstSessionId(apiClient, task.id);
    await apiClient.recordBackgroundWorkload(sessionId, {
      work_id: UNKNOWN_ID,
      run_id: UNKNOWN_ID,
      kind: "shell",
      title: "Capture build output",
      command: RAW_COPY_COMMAND,
      state: "unknown",
      revision: 10,
    });

    await testPage.context().grantPermissions(["clipboard-read", "clipboard-write"]);
    await openBackgroundWorkFromPanelMenu(testPage);
    await testPage.getByTestId(`background-workload-title-${UNKNOWN_ID}`).click();
    const detail = testPage.getByTestId(`background-work-detail-${UNKNOWN_ID}`);
    await expect(detail).toBeVisible();
    await expect(
      detail.getByText("Output is not available for this job", { exact: true }),
    ).toBeVisible();
    await expect(detail.getByTestId("background-work-actions-unavailable")).toBeVisible();
    await expect(testPage.getByTestId("background-work-detail-command-preview")).toBeVisible();

    await detail.getByRole("button", { name: "Copy command" }).click();
    await expect
      .poll(() => testPage.evaluate(() => navigator.clipboard.readText()))
      .toBe(RAW_COPY_COMMAND);
    await expect(detail.getByRole("status")).toHaveText("Command copied");
    await prCapture.screenshot("background-work-command-copied", {
      caption: "Collapsed desktop shell command has exact-copy feedback",
    });

    await detail.getByRole("button", { name: "Show command" }).click();
    await testPage.evaluate(async () => navigator.clipboard.writeText(""));
    expect(
      await testPage
        .getByTestId("background-work-detail-command")
        .evaluate((element) => element.textContent),
    ).toBe(RAW_COPY_COMMAND);
    await detail.getByRole("button", { name: "Copy command" }).click();
    await expect
      .poll(() => testPage.evaluate(() => navigator.clipboard.readText()))
      .toBe(RAW_COPY_COMMAND);
    await expect(detail.getByRole("status")).toHaveText("Command copied");
  });

  test("keeps copy feedback and command actions reachable in a narrow right dock", async ({
    apiClient,
    seedData,
    testPage,
    prCapture,
  }) => {
    test.setTimeout(120_000);
    await testPage.setViewportSize({ width: 1440, height: 900 });
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Narrow background command copy",
      seedData.agentProfileId,
      {
        description: "copy a shell command from a narrow dock",
        repository_ids: [seedData.repositoryId],
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
      },
    );
    const ws = watchWs(testPage);
    await testPage.goto(`/t/${task.id}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    await session.waitForDockviewReady();
    const sessionId = await firstSessionId(apiClient, task.id);
    const workloadUpdate = ws.waitForEvent("session.background_work.updated");
    await apiClient.recordBackgroundWorkload(sessionId, {
      work_id: NARROW_COPY_ID,
      run_id: NARROW_COPY_ID,
      kind: "shell",
      title: "Capture build output",
      command: RAW_COPY_COMMAND,
      state: "running",
      output: "ready for inspection",
      capabilities: {
        discovery: "snapshot",
        output: "stream",
        transcript: false,
        parentage: false,
        reasoning_summary: false,
        attributable_usage: false,
      },
      revision: 10,
    });
    await workloadUpdate;

    await openBackgroundWorkFromPanelMenu(testPage);
    await testPage.getByTestId(`background-workload-title-${NARROW_COPY_ID}`).click();
    const detail = testPage.getByTestId(`background-work-detail-${NARROW_COPY_ID}`);
    await expect(detail).toBeVisible();
    await expect(detail.getByText("ready for inspection", { exact: true })).toBeVisible();
    await expect(detail.getByTestId("background-work-detail-command-preview")).toBeVisible();

    const panelId = `background-work:${sessionId}:${NARROW_COPY_ID}`;
    await moveWorkloadPanelToRightDock(testPage, panelId, NARROW_COPY_ID);
    expect(await resizeColumnViaSplitview(testPage, "right", 252)).toBe(252);
    await expect(detail).toBeVisible();

    await testPage.context().grantPermissions(["clipboard-read", "clipboard-write"]);
    await detail.getByTestId("background-work-copy-command").click();
    await expect(detail.getByRole("status")).toHaveText("Command copied");
    await expect
      .poll(() => testPage.evaluate(() => navigator.clipboard.readText()))
      .toBe(RAW_COPY_COMMAND);
    const after = await measureCommandActions(detail);
    await prCapture.screenshot("background-work-narrow-copy-feedback", {
      caption: "Both command actions fit after copy feedback in a 252px detail pane",
    });

    expect(after.show.right).toBeLessThanOrEqual(after.right + 1);
    expect(after.copy.right).toBeLessThanOrEqual(after.right + 1);
    expect(after.contentWidth).toBeLessThanOrEqual(after.innerWidth);
    expect(after.show.centerReceivesPointer).toBe(true);
    expect(after.copy.centerReceivesPointer).toBe(true);

    await testPage.evaluate(() => navigator.clipboard.writeText(""));
    await testPage.mouse.click(after.copy.center.x, after.copy.center.y);
    await expect
      .poll(() => testPage.evaluate(() => navigator.clipboard.readText()))
      .toBe(RAW_COPY_COMMAND);
    await testPage.mouse.click(after.show.center.x, after.show.center.y);
    await expect(detail.getByTestId("background-work-detail-command")).toContainText("last line");
  });

  test("keeps command actions touch-sized in a coarse-pointer desktop dock", async ({
    apiClient,
    seedData,
    coarseDesktopTestPage: page,
    prCapture,
  }) => {
    test.setTimeout(120_000);
    await page.setViewportSize({ width: 1440, height: 900 });
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Coarse desktop background command",
      seedData.agentProfileId,
      {
        description: "use command actions on a coarse desktop pointer",
        repository_ids: [seedData.repositoryId],
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
      },
    );
    const ws = watchWs(page);
    await page.goto(`/t/${task.id}`);
    const session = new SessionPage(page);
    await session.waitForLoad();
    await session.waitForDockviewReady();
    const sessionId = await firstSessionId(apiClient, task.id);
    const workloadUpdate = ws.waitForEvent("session.background_work.updated");
    await apiClient.recordBackgroundWorkload(sessionId, {
      work_id: "coarse-pointer-copy",
      run_id: "coarse-pointer-copy",
      kind: "shell",
      title: "Capture build output",
      command: RAW_COPY_COMMAND,
      state: "running",
      output: "ready for touch inspection",
      capabilities: {
        discovery: "snapshot",
        output: "stream",
        transcript: false,
        parentage: false,
        reasoning_summary: false,
        attributable_usage: false,
      },
      revision: 10,
    });
    await workloadUpdate;

    await openBackgroundWorkFromPanelMenu(page);
    await page.getByTestId("background-workload-title-coarse-pointer-copy").click();
    const detail = page.getByTestId("background-work-detail-coarse-pointer-copy");
    await expect(detail).toBeVisible();
    await moveWorkloadPanelToRightDock(
      page,
      `background-work:${sessionId}:coarse-pointer-copy`,
      "coarse-pointer-copy",
    );
    expect(await resizeColumnViaSplitview(page, "right", 180)).toBe(180);
    expect(await page.evaluate(() => matchMedia("(pointer: coarse)").matches)).toBe(true);

    const autoScroll = detail.getByTestId("background-work-output-auto-scroll");
    const clear = detail.getByTestId("background-work-output-clear");
    await expect(clear).toHaveText("Clear view");
    const outputActions = await measureOutputActions(detail);
    for (const action of [outputActions.autoScroll, outputActions.clear]) {
      expect(action.height).toBeGreaterThanOrEqual(44);
      expect(action.left).toBeGreaterThanOrEqual(outputActions.left - 1);
      expect(action.right).toBeLessThanOrEqual(outputActions.right + 1);
      expect(action.centerReceivesPointer).toBe(true);
    }
    await page.touchscreen.tap(
      outputActions.autoScroll.center.x,
      outputActions.autoScroll.center.y,
    );
    await expect(autoScroll).toHaveText("Auto-scroll: off");
    const autoScrollOff = await measureOutputActions(detail);
    expect(autoScrollOff.autoScroll.height).toBeGreaterThanOrEqual(44);
    expect(autoScrollOff.autoScroll.right).toBeLessThanOrEqual(autoScrollOff.right + 1);
    expect(autoScrollOff.autoScroll.centerReceivesPointer).toBe(true);
    await page.touchscreen.tap(
      autoScrollOff.autoScroll.center.x,
      autoScrollOff.autoScroll.center.y,
    );
    await expect(autoScroll).toHaveText("Auto-scroll: on");
    const beforeClear = await measureOutputActions(detail);
    expect(beforeClear.clear.height).toBeGreaterThanOrEqual(44);
    expect(beforeClear.clear.centerReceivesPointer).toBe(true);
    await page.touchscreen.tap(beforeClear.clear.center.x, beforeClear.clear.center.y);
    await expect(detail.getByText("ready for touch inspection", { exact: true })).toHaveCount(0);

    await page.context().grantPermissions(["clipboard-read", "clipboard-write"]);
    const copy = detail.getByTestId("background-work-copy-command");
    const initial = await measureCommandActions(detail);
    expect(initial.copy.height).toBeGreaterThanOrEqual(44);
    expect(initial.show.height).toBeGreaterThanOrEqual(44);
    expect(initial.copy.centerReceivesPointer).toBe(true);
    expect(initial.show.centerReceivesPointer).toBe(true);
    const copyBounds = await copy.boundingBox();
    expect(copyBounds).not.toBeNull();
    await page.touchscreen.tap(
      copyBounds!.x + copyBounds!.width / 2,
      copyBounds!.y + copyBounds!.height / 2,
    );
    await expect(detail.getByRole("status")).toHaveText("Command copied");
    await expect
      .poll(() => page.evaluate(() => navigator.clipboard.readText()))
      .toBe(RAW_COPY_COMMAND);

    const afterFeedback = await measureCommandActions(detail);
    expect(afterFeedback.copy.height).toBeGreaterThanOrEqual(44);
    expect(afterFeedback.show.height).toBeGreaterThanOrEqual(44);
    expect(afterFeedback.copy.right).toBeLessThanOrEqual(afterFeedback.right + 1);
    expect(afterFeedback.show.right).toBeLessThanOrEqual(afterFeedback.right + 1);
    expect(afterFeedback.copy.centerReceivesPointer).toBe(true);
    expect(afterFeedback.show.centerReceivesPointer).toBe(true);
    await prCapture.screenshot("background-work-coarse-pointer-copy-feedback", {
      caption: "Copy and Show remain touch-sized and contained in a 180px desktop dock",
      page,
    });

    await page.evaluate(() => navigator.clipboard.writeText(""));
    await page.touchscreen.tap(afterFeedback.copy.center.x, afterFeedback.copy.center.y);
    await expect
      .poll(() => page.evaluate(() => navigator.clipboard.readText()))
      .toBe(RAW_COPY_COMMAND);
    await page.touchscreen.tap(afterFeedback.show.center.x, afterFeedback.show.center.y);
    await expect(detail.getByTestId("background-work-detail-command")).toContainText("last line");
  });
});
