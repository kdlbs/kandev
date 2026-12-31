// Filename starts with "mobile-" so this runs on the mobile-chrome project.
import { expect, test } from "../../fixtures/test-base";
import { waitForFiniteAnimations } from "../../helpers/animations";
import { watchWs, type WsWatcher } from "../../helpers/causal-waits";
import { assertVerticalCentersAligned } from "../../helpers/layout-assertions";
import { firstSessionId } from "../../helpers/session";
import { SessionPage } from "../../pages/session-page";
import { expectStartTime, readElapsedSeconds } from "./background-work-viewer-helpers";
import { expectLiveJobSurvivesSnapshot } from "./background-work-snapshot.helpers";

test("a live background job survives an older empty snapshot on a phone", async ({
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
const PHONE_COPY_COMMAND = '  npm run build --watch\n  echo "phone command end"  ';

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
      revision: 10,
    });
    await update;
  }
}

async function openBackgroundWorkFromPanels(page: import("@playwright/test").Page) {
  await page.getByTestId("mobile-task-views-trigger").click();
  await page.getByTestId("mobile-background-work-open").click();
  await expect(page.getByTestId("background-work-mobile-panel")).toBeVisible();
}

test.describe("Background work viewer on a phone", () => {
  test("independent Panels entry reaches history with contained commands", async ({
    apiClient,
    seedData,
    testPage,
    prCapture,
  }) => {
    test.setTimeout(120_000);
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Phone background history viewer",
      seedData.agentProfileId,
      {
        description: "phone background history",
        repository_ids: [seedData.repositoryId],
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
      },
    );
    const ws = watchWs(testPage);
    await testPage.emulateMedia({ colorScheme: "dark" });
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
          command: PHONE_COPY_COMMAND,
          state: "unknown",
        },
        { work_id: COMPLETED_ID, title: "Finished job", state: "completed", exit_code: 0 },
      ],
      ws,
    );
    const editor = await session.fillMessage("keep this draft while inspecting history");
    await openBackgroundWorkFromPanels(testPage);

    const overview = testPage.getByTestId("background-work-mobile-overview");
    const activeTab = overview.getByTestId("background-work-tab-active");
    const search = overview.getByTestId("background-work-search");
    await expect(activeTab).toHaveCSS("height", "44px");
    await expect(search).toHaveCSS("height", "36px");
    const searchBounds = (await search.boundingBox())!;
    const tabBounds = (await activeTab.boundingBox())!;
    expect(searchBounds.y + searchBounds.height / 2).toBeCloseTo(
      tabBounds.y + tabBounds.height / 2,
      0,
    );
    await expect(overview).toBeVisible();
    await expect(overview.getByText("Background Work", { exact: true })).toBeVisible();
    await expect(testPage.getByTestId("background-work-tab-history")).toHaveAttribute(
      "data-state",
      "active",
    );
    await expect(testPage.getByTestId(`background-workload-card-${UNKNOWN_ID}`)).toBeVisible();
    await expect(testPage.getByTestId(`background-workload-card-${COMPLETED_ID}`)).toBeVisible();
    await expect(testPage.getByTestId("background-work-chip")).toHaveCount(0);
    await prCapture.screenshot("mobile-background-work-history", {
      caption: "Phone Background Work separates Active and History after Panels opens it",
    });

    // The complete command remains available in the focused detail, with one
    // vertical scroller and no horizontal overflow.
    const row = overview.getByTestId(`background-workload-card-${UNKNOWN_ID}`);
    await row.getByTestId(`background-workload-title-${UNKNOWN_ID}`).tap();
    const detail = testPage.getByTestId("background-work-drawer-detail");
    await expect(detail).toBeVisible();
    expect(
      await testPage
        .getByTestId("background-work-detail-command")
        .evaluate((element) => element.textContent),
    ).toBe(PHONE_COPY_COMMAND);
    const viewport = testPage.viewportSize();
    const detailBox = await detail.boundingBox();
    expect(detailBox).not.toBeNull();
    // The independent Panels entry fills the mobile content area between the
    // fixed top bar and bottom navigation.
    expect(detailBox!.height).toBeGreaterThanOrEqual((viewport?.height ?? 0) * 0.8);

    const overflow = await testPage.evaluate(() => {
      const documentOverflow =
        document.documentElement.scrollWidth - document.documentElement.clientWidth;
      const surface = document.querySelector<HTMLElement>(
        '[data-testid="background-work-mobile-surface"]',
      );
      const surfaceOverflow = surface ? surface.scrollWidth - surface.clientWidth : 0;
      return Math.max(documentOverflow, surfaceOverflow);
    });
    expect(overflow).toBeLessThanOrEqual(0);

    const back = testPage.getByTestId("background-work-drawer-back");
    const backBox = await back.boundingBox();
    expect(backBox!.height).toBeGreaterThanOrEqual(44);
    expect(backBox!.width).toBeGreaterThanOrEqual(44);
    await testPage.context().grantPermissions(["clipboard-read", "clipboard-write"]);
    const copyCommand = detail.getByRole("button", { name: "Copy command" });
    const copyBox = await copyCommand.boundingBox();
    expect(copyBox).not.toBeNull();
    expect(copyBox!.height).toBeGreaterThanOrEqual(44);
    expect(copyBox!.width).toBeGreaterThanOrEqual(44);
    await copyCommand.tap();
    await expect
      .poll(() => testPage.evaluate(() => navigator.clipboard.readText()))
      .toBe(PHONE_COPY_COMMAND);
    await expect(detail.getByRole("status")).toHaveText("Command copied");
    await prCapture.screenshot("mobile-background-work-command-copy", {
      caption: "Phone detail keeps the full wrapped command beside a touch-sized copy action",
    });
    await back.click();
    await expect(overview).toBeVisible();
    await expect(row.getByRole("button")).toBeFocused();
    await expect(testPage.getByTestId("background-work-tab-history")).toHaveAttribute(
      "data-state",
      "active",
    );

    await testPage.getByTestId("background-work-search").fill("missing");
    await expect(testPage.getByTestId("background-work-empty")).toHaveText(
      "No matching background work.",
    );
    await testPage.getByTestId("background-work-search").fill("");

    await testPage.getByTestId("background-work-overview-close").click();
    await expect(testPage.getByTestId("background-work-mobile-panel")).toHaveCount(0);
    await expect(editor).toHaveText("keep this draft while inspecting history");
  });

  // @covers AC-AGENTS-BACKGROUND-WORK-TIMING-001.1, AC-AGENTS-BACKGROUND-WORK-TIMING-001.2
  // @covers AC-AGENTS-BACKGROUND-WORK-TIMING-001.3, AC-AGENTS-BACKGROUND-WORK-TIMING-001.6
  test("phone rows and details show when jobs started and how long they ran", async ({
    apiClient,
    seedData,
    testPage,
    prCapture,
  }) => {
    test.setTimeout(120_000);
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Phone background timing",
      seedData.agentProfileId,
      {
        description: "phone background timing",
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
    const runningStart = new Date(Date.now() - 134_000).toISOString();
    const finishedStart = "2026-12-01T09:00:00Z";
    for (const job of [
      { work_id: RUNNING_ID, title: LONG_COMMAND, state: "running", started_at: runningStart },
      {
        work_id: COMPLETED_ID,
        title: "Finished job",
        state: "completed",
        exit_code: 0,
        started_at: finishedStart,
        finished_at: "2026-12-01T09:03:05Z",
      },
    ]) {
      const update = ws.waitForEvent("session.background_work.updated");
      await apiClient.recordBackgroundWorkload(sessionId, {
        ...job,
        run_id: job.work_id,
        kind: "shell",
        capabilities: {
          discovery: "snapshot",
          output: "stream",
          transcript: false,
          parentage: false,
          reasoning_summary: false,
          attributable_usage: false,
          actions: { stop: { supported: true, available: true } },
        },
        revision: 10,
      });
      await update;
    }
    await openBackgroundWorkFromPanels(testPage);

    const surface = testPage.getByTestId("background-work-mobile-surface");
    const detail = testPage.getByTestId("background-work-drawer-detail");
    const card = (workId: string) => surface.getByTestId(`background-workload-card-${workId}`);
    const expectContained = async () => {
      const overflow = await surface.evaluate((element) =>
        Math.max(
          document.documentElement.scrollWidth - document.documentElement.clientWidth,
          element.scrollWidth - element.clientWidth,
        ),
      );
      expect(overflow).toBeLessThanOrEqual(0);
    };
    const expectTouchTargets = async (...testIds: string[]) => {
      for (const testId of testIds) {
        const box = await detail.getByTestId(testId).boundingBox();
        expect(box, testId).not.toBeNull();
        expect(box!.height, testId).toBeGreaterThanOrEqual(44);
        expect(box!.width, testId).toBeGreaterThanOrEqual(44);
      }
    };

    await expectStartTime(card(RUNNING_ID), runningStart);
    await expectContained();
    await prCapture.screenshot("mobile-background-work-timing-rows", {
      caption: "Phone job rows show when each job started",
    });
    await card(RUNNING_ID).getByRole("button").tap();
    await expectStartTime(detail, runningStart);
    const elapsed = await readElapsedSeconds(detail);
    expect(elapsed).toBeGreaterThanOrEqual(134);
    await expect.poll(() => readElapsedSeconds(detail)).toBeGreaterThan(elapsed);
    await expectTouchTargets(
      "background-work-drawer-back",
      "background-work-drawer-close",
      "stop-workload-button",
    );
    await expectContained();
    await prCapture.screenshot("mobile-background-work-timing-running-detail", {
      caption: "Phone detail shows the start and live elapsed time above Stop",
    });

    await detail.getByTestId("background-work-drawer-back").tap();
    await surface.getByTestId("background-work-tab-history").tap();
    await expectStartTime(card(COMPLETED_ID), finishedStart);
    await card(COMPLETED_ID).getByRole("button").tap();
    await expectStartTime(detail, finishedStart);
    await expect(detail.getByTestId("background-work-duration")).toHaveText("Duration 3m 5s");
    await expectTouchTargets("background-work-drawer-back", "background-work-drawer-close");
    await expectContained();
    await prCapture.screenshot("mobile-background-work-timing-completed-detail", {
      caption: "Phone detail shows the start and fixed duration of a completed job",
    });
  });

  test("running chip opens a summary and full-height overview, then dismisses with the last running job", async ({
    apiClient,
    seedData,
    testPage,
    prCapture,
  }) => {
    test.setTimeout(120_000);
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Phone running background summary",
      seedData.agentProfileId,
      {
        description: "phone running summary",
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
        { work_id: WAITING_ID, title: LONG_COMMAND, state: "waiting" },
        { work_id: UNKNOWN_ID, title: "Unknown poller", state: "unknown" },
      ],
      ws,
    );

    const editor = await session.fillMessage("draft survives the running summary");
    const chip = testPage.getByTestId("background-work-chip");
    await expect(chip).toBeVisible({ timeout: 30_000 });
    await expect(chip).toHaveAccessibleName("1 background");
    await expect(chip).toHaveText("1 background");
    await prCapture.screenshot("composer-background-pill", {
      caption: "Running job count above the composer",
    });
    await chip.tap();

    const drawer = testPage.getByTestId("background-work-drawer-content");
    await expect(drawer).toBeHidden();
    const summaryDrawer = testPage.getByTestId("background-work-summary-drawer");
    const summary = testPage.getByTestId("background-work-summary-list");
    await expect(summaryDrawer).toBeVisible();
    await expect(summary).toBeVisible();
    await expect(chip).toBeVisible();
    await expect(summary.getByTestId(`background-work-summary-item-${RUNNING_ID}`)).toBeVisible();
    await expect(summary.getByTestId(`background-work-summary-item-${WAITING_ID}`)).toHaveCount(0);
    await expect(summary.getByTestId(`background-work-summary-item-${UNKNOWN_ID}`)).toHaveCount(0);
    await prCapture.screenshot("mobile-background-work-summary", {
      caption: "Phone inset bottom drawer shows one touch-sized action per running workload",
    });

    const runningAction = summary.getByTestId(`background-work-open-button-${RUNNING_ID}`);
    await testPage.setViewportSize({ width: 568, height: 320 });
    await expect(summary.getByTestId("background-work-summary-close")).toBeInViewport();
    await runningAction.scrollIntoViewIfNeeded();
    await expect(runningAction).toBeInViewport({ ratio: 1 });
    await testPage.setViewportSize({ width: 390, height: 844 });
    await runningAction.scrollIntoViewIfNeeded();
    const runningActionBox = await runningAction.boundingBox();
    expect(runningActionBox).not.toBeNull();
    expect(runningActionBox!.height).toBeGreaterThanOrEqual(44);
    await testPage.touchscreen.tap(
      runningActionBox!.x + runningActionBox!.width - 3,
      runningActionBox!.y + runningActionBox!.height / 2,
    );
    const detail = testPage.getByTestId("background-work-drawer-detail");
    await expect(detail).toBeVisible();
    await expect(summaryDrawer).toHaveCount(0);
    await expect(testPage.getByTestId("background-work-drawer-back")).toBeVisible();
    await testPage.getByTestId("background-work-drawer-back").tap();
    await expect(summaryDrawer).toBeVisible();
    await expect(summary).toBeVisible();
    await expect(runningAction).toBeFocused();
    await expect(editor).toHaveText("draft survives the running summary");

    await summary.getByTestId("background-work-view-all-button").tap();
    const overview = testPage.getByTestId("background-work-mobile-overview");
    await expect(overview).toBeVisible();
    await expect(testPage.getByTestId("background-work-tab-active")).toContainText("Active (2)");
    await expect(testPage.getByTestId("background-work-tab-history")).toContainText("History (1)");
    await waitForFiniteAnimations(drawer);
    const running = overview.getByTestId(`background-workload-card-${RUNNING_ID}`);
    const badge = running.getByTestId(`background-work-state-${RUNNING_ID}`);
    await expect(badge).toHaveText("Running");
    await expect(running.getByText("Output unavailable", { exact: true })).toBeVisible();
    await assertVerticalCentersAligned(
      running.getByText("Shell", { exact: true }),
      badge,
      "Shell and status",
    );
    const drawerBox = await drawer.boundingBox();
    expect(drawerBox).not.toBeNull();
    expect(drawerBox!.height).toBeGreaterThanOrEqual((testPage.viewportSize()?.height ?? 0) * 0.85);
    await prCapture.screenshot("mobile-background-work-overview", {
      caption:
        "Phone Background Work overview with tappable rows and an output availability notice",
    });

    const overviewRow = running.getByRole("button");
    await overviewRow.tap();
    await expect(detail).toBeVisible();
    await testPage.getByTestId("background-work-drawer-back").tap();
    await expect(overviewRow).toBeFocused();

    await testPage.getByTestId("background-work-tab-history").tap();
    await expect(testPage.getByTestId(`background-work-state-${UNKNOWN_ID}`)).toHaveText("Unknown");
    await testPage.getByTestId("background-work-tab-active").tap();
    await expect(testPage.getByTestId(`background-work-state-${WAITING_ID}`)).toHaveText("Waiting");

    // Keep the full row touchable at the narrowest supported phone width.
    await testPage.setViewportSize({ width: 320, height: 720 });
    const waiting = overview.getByTestId(`background-workload-card-${WAITING_ID}`);
    await expect(waiting.getByRole("button")).toBeVisible();
    await expect(waiting.getByTestId(`background-work-state-${WAITING_ID}`)).toBeVisible();
    const rowBox = await waiting.getByRole("button").boundingBox();
    expect(rowBox!.height).toBeGreaterThanOrEqual(44);
    const narrowOverflow = await testPage.evaluate(
      () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
    );
    expect(narrowOverflow).toBeLessThanOrEqual(0);

    // The last running job leaves while the overview is open. An overview the
    // user opened is not dismissed by a background update: membership moves to
    // History, the chip disappears, and the draft remains.
    await apiClient.recordBackgroundWorkload(sessionId, {
      work_id: RUNNING_ID,
      run_id: RUNNING_ID,
      kind: "shell",
      title: "",
      state: "completed",
      exit_code: 0,
      revision: 11,
    });
    await expect(testPage.getByTestId("background-work-tab-active")).toContainText("Active (1)");
    await expect(testPage.getByTestId("background-work-tab-history")).toContainText("History (2)");
    await expect(drawer).toBeVisible();
    await expect(chip).toHaveCount(0);
    await expect(editor).toHaveText("draft survives the running summary");

    await testPage.getByTestId("background-work-overview-close").tap();
    await expect(drawer).toBeHidden();
  });

  test("phone running summary identifies monitors as row actions", async ({
    apiClient,
    seedData,
    testPage,
    prCapture,
  }) => {
    test.setTimeout(120_000);
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Phone compact background rows",
      seedData.agentProfileId,
      {
        description: "phone compact background rows",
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
          work_id: "phone-shell-35",
          title: "timeout 35 sprite exec -- bash -lc 'echo phone job'",
          state: "running",
        },
        {
          work_id: "phone-shell-65",
          title: "timeout 65s sprite exec -- bash -lc 'echo second phone job'",
          state: "running",
        },
        {
          work_id: "phone-monitor",
          title: "Claude Monitor",
          kind: "monitor",
          state: "running",
        },
        { work_id: WAITING_ID, title: LONG_COMMAND, state: "waiting" },
        { work_id: UNKNOWN_ID, title: "Unknown poller", state: "unknown" },
      ],
      ws,
    );

    const chip = testPage.getByTestId("background-work-chip");
    await expect(chip).toBeVisible();
    await expect(chip).toHaveAccessibleName("3 background");
    await chip.tap();
    const summary = testPage.getByTestId("background-work-summary-list");
    await expect(summary).toBeVisible();
    for (const workId of ["phone-shell-35", "phone-shell-65", "phone-monitor"]) {
      const row = summary.getByTestId(`background-work-summary-item-${workId}`);
      const action = row.getByTestId(`background-work-open-button-${workId}`);
      await expect(row).toBeVisible();
      await expect(row.locator("button")).toHaveCount(1);
      const box = await action.boundingBox();
      expect(box).not.toBeNull();
      expect(box!.height).toBeGreaterThanOrEqual(44);
    }
    const monitorRow = summary.getByTestId("background-work-summary-item-phone-monitor");
    const monitorAction = monitorRow.getByTestId("background-work-open-button-phone-monitor");
    await expect(monitorRow.getByText("Monitor", { exact: true })).toBeVisible();
    await expect(summary.getByTestId(`background-work-summary-item-${WAITING_ID}`)).toHaveCount(0);
    await expect(summary.getByTestId(`background-work-summary-item-${UNKNOWN_ID}`)).toHaveCount(0);
    await prCapture.screenshot("mobile-background-work-summary-with-monitor", {
      caption: "Phone running summary uses one touch-sized action per job, including Monitor",
    });

    await monitorAction.scrollIntoViewIfNeeded();
    const monitorBox = await monitorAction.boundingBox();
    expect(monitorBox).not.toBeNull();
    await testPage.touchscreen.tap(
      monitorBox!.x + monitorBox!.width - 3,
      monitorBox!.y + monitorBox!.height / 2,
    );
    await expect(testPage.getByTestId("background-work-drawer-detail")).toBeVisible();
    await expect(testPage.getByTestId("background-work-detail-command")).toHaveText(
      "Claude Monitor",
    );
    await testPage.getByTestId("background-work-drawer-back").tap();
    await expect(summary).toBeVisible();
    await expect(monitorAction).toBeFocused();
  });

  test("an open summary dismisses with the last running job and restores composer focus", async ({
    apiClient,
    seedData,
    testPage,
  }) => {
    test.setTimeout(120_000);
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Phone background summary dismissal",
      seedData.agentProfileId,
      {
        description: "phone summary dismissal",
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
    const editor = await session.fillMessage("draft survives summary dismissal");
    const chip = testPage.getByTestId("background-work-chip");
    await expect(chip).toBeVisible({ timeout: 30_000 });
    await chip.tap();

    const summary = testPage.getByTestId("background-work-summary-list");
    await expect(summary).toBeVisible();

    await apiClient.recordBackgroundWorkload(sessionId, {
      work_id: RUNNING_ID,
      run_id: RUNNING_ID,
      kind: "shell",
      title: LONG_COMMAND,
      state: "completed",
      exit_code: 0,
      revision: 11,
    });

    await expect(summary).toBeHidden();
    await expect(chip).toHaveCount(0);
    await expect(editor).toHaveText("draft survives summary dismissal");
    await expect(editor).toBeFocused();
  });

  test("a successor command starts without previous phone copy feedback", async ({
    apiClient,
    seedData,
    testPage,
    prCapture,
  }) => {
    test.setTimeout(120_000);
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Phone successor command controls",
      seedData.agentProfileId,
      {
        description: "phone successor command controls",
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
    const firstCommand = "  printf '%s' 'first phone inventory'  ";
    const successorCommand = "  printf '%s' 'successor phone inventory'  ";
    const workId = "phone-command-state";

    const firstEvent = ws.waitForEvent("session.background_work.updated");
    await apiClient.recordBackgroundWorkload(sessionId, {
      work_id: workId,
      run_id: "phone-command-first-run",
      kind: "shell",
      state: "running",
      title: "First phone inventory",
      command: firstCommand,
      revision: 1,
    });
    await firstEvent;
    await testPage.getByTestId("background-work-chip").tap();
    const summary = testPage.getByTestId("background-work-summary-list");
    await summary.getByTestId(`background-work-open-button-${workId}`).tap();
    const detail = testPage.getByTestId("background-work-drawer-detail");
    await testPage.context().grantPermissions(["clipboard-read", "clipboard-write"]);
    const copy = detail.getByRole("button", { name: "Copy command" });
    await copy.tap();
    await expect
      .poll(() => testPage.evaluate(() => navigator.clipboard.readText()))
      .toBe(firstCommand);
    await expect(detail.getByRole("status")).toHaveText("Command copied");

    const commandlessEvent = ws.waitForEvent("session.background_work.updated");
    await apiClient.recordBackgroundWorkload(sessionId, {
      work_id: workId,
      run_id: "phone-command-successor-run",
      kind: "shell",
      state: "running",
      title: "Successor without command",
      revision: 2,
    });
    await commandlessEvent;
    await expect(detail.getByTestId("background-work-detail-title")).toHaveText(
      "Successor without command",
    );
    await expect(copy).toHaveCount(0);
    await expect(detail.getByRole("status")).toHaveCount(0);

    const successorEvent = ws.waitForEvent("session.background_work.updated");
    await apiClient.recordBackgroundWorkload(sessionId, {
      work_id: workId,
      run_id: "phone-command-successor-run",
      kind: "shell",
      state: "running",
      title: "Successor command ready",
      command: successorCommand,
      revision: 3,
    });
    await successorEvent;
    await expect(detail.getByTestId("background-work-detail-command")).toHaveText(successorCommand);
    await expect(copy).toBeVisible();
    await expect(detail.getByRole("status")).toHaveCount(0);
    await prCapture.screenshot("mobile-background-work-successor-command-before-copy", {
      caption: "A successor run starts with its own command and no prior copy feedback",
    });

    await copy.tap();
    await expect
      .poll(() => testPage.evaluate(() => navigator.clipboard.readText()))
      .toBe(successorCommand);
    await expect(detail.getByRole("status")).toHaveText("Command copied");
  });
});
