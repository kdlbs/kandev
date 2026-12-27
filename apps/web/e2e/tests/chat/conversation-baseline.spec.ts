import { mkdir, rm, writeFile } from "node:fs/promises";
import os from "node:os";
import path from "node:path";
import {
  devices,
  type Browser,
  type BrowserContext,
  type Page,
  type StorageState,
} from "@playwright/test";
import { expect, test } from "../../fixtures/test-base";
import { waitForSessionState } from "../../helpers/session";
import {
  attachBaselineTrafficCapture,
  captureConversationPhase,
  createCompletedTimelineTask,
  createRunningTimelineTask,
  installConversationFrameProbe,
  loadTimelineFixture,
  resetConversationFrameProbe,
  seedShortTimeline,
  seedSiblingTimeline,
  seedToolHeavyTimeline,
  waitForConversationStable,
  type BaselineTrafficCapture,
  type ConversationMeasurement,
  type ConversationPhase,
  type TimelineFixture,
  type ToolHeavyRecipe,
} from "./conversation-first-helpers";

type MeasurementPage = {
  context: BrowserContext;
  page: Page;
  traffic: BaselineTrafficCapture;
};

type RunningTask = Awaited<ReturnType<typeof createRunningTimelineTask>>;

async function openMeasurementPage(args: {
  browser: Browser;
  baseURL: string;
  storageState: StorageState;
  fixture: TimelineFixture;
  marker: string;
  sessionId: string;
  phase: string;
}): Promise<MeasurementPage> {
  const context = await args.browser.newContext({
    ...devices["Desktop Chrome"],
    baseURL: args.baseURL,
    storageState: args.storageState,
    viewport: args.fixture.viewport,
  });
  try {
    await installConversationFrameProbe(context, args.marker, args.sessionId, args.phase);
    const page = await context.newPage();
    const traffic = await attachBaselineTrafficCapture(page);
    return { context, page, traffic };
  } catch (error) {
    await context.close();
    throw error;
  }
}

async function closeMeasurementPage(measurement: MeasurementPage): Promise<void> {
  try {
    await measurement.traffic.close();
  } finally {
    await measurement.context.close();
  }
}

async function readBrowserNetworkProfile(page: Page) {
  return page.evaluate(() => {
    const connection = (
      navigator as Navigator & {
        connection?: { effectiveType?: string; downlink?: number; rtt?: number };
      }
    ).connection;
    return {
      effectiveType: connection?.effectiveType ?? null,
      downlinkMbps: connection?.downlink ?? null,
      rttMs: connection?.rtt ?? null,
    };
  });
}

function median(values: Array<number | null>): number | null {
  const samples = values.filter((value): value is number => typeof value === "number");
  if (samples.length !== values.length || samples.length === 0) return null;
  samples.sort((left, right) => left - right);
  const middle = Math.floor(samples.length / 2);
  return samples.length % 2 === 0 ? (samples[middle - 1] + samples[middle]) / 2 : samples[middle];
}

async function measureShortSample(args: {
  browser: Browser;
  baseURL: string;
  storageState: StorageState;
  fixture: TimelineFixture;
  taskId: string;
  sessionId: string;
  marker: string;
  screenshotPath: string;
}): Promise<{
  phase: ConversationPhase;
  networkProfile: Awaited<ReturnType<typeof readBrowserNetworkProfile>>;
}> {
  const measurement = await openMeasurementPage({
    ...args,
    phase: "short-direct",
  });
  try {
    measurement.traffic.beginPhase("short-direct");
    await measurement.page.goto(`/t/${args.taskId}`);
    const phase = await captureConversationPhase(
      measurement.page,
      measurement.traffic,
      args.marker,
    );
    const networkProfile = await readBrowserNetworkProfile(measurement.page);
    await measurement.page.screenshot({ path: args.screenshotPath });
    return { phase, networkProfile };
  } finally {
    await closeMeasurementPage(measurement);
  }
}

async function measureToolReload(args: {
  browser: Browser;
  baseURL: string;
  storageState: StorageState;
  fixture: TimelineFixture;
  taskId: string;
  sessionId: string;
  marker: string;
  screenshotPath: string;
}): Promise<ConversationPhase> {
  const measurement = await openMeasurementPage({
    ...args,
    phase: "tool-reload",
  });
  try {
    await measurement.page.goto(`/t/${args.taskId}`);
    await measurement.page.waitForFunction(
      (marker) => document.body.textContent?.includes(marker),
      args.marker,
      { timeout: 60_000 },
    );
    await waitForConversationStable(measurement.page);
    measurement.traffic.beginPhase("tool-reload");
    await resetConversationFrameProbe(measurement.page, args.marker, args.sessionId, "tool-reload");
    await measurement.page.reload({ waitUntil: "domcontentloaded" });
    const phase = await captureConversationPhase(
      measurement.page,
      measurement.traffic,
      args.marker,
    );
    await measurement.page.screenshot({ path: args.screenshotPath });
    return phase;
  } finally {
    await closeMeasurementPage(measurement);
  }
}

async function measureToolSwitch(args: {
  browser: Browser;
  baseURL: string;
  storageState: StorageState;
  fixture: TimelineFixture;
  target: RunningTask;
  sibling: RunningTask;
  targetMarker: string;
  siblingMarker: string;
  screenshotPrefix: string;
}): Promise<{ switchAway: ConversationPhase; switchReturn: ConversationPhase }> {
  const targetSessionId = args.target.session_id!;
  const siblingSessionId = args.sibling.session_id!;
  const measurement = await openMeasurementPage({
    browser: args.browser,
    baseURL: args.baseURL,
    storageState: args.storageState,
    fixture: args.fixture,
    marker: args.targetMarker,
    sessionId: targetSessionId,
    phase: "switch-setup",
  });
  try {
    await measurement.page.goto(`/t/${args.target.id}`);
    await measurement.page.waitForFunction(
      (marker) => document.body.textContent?.includes(marker),
      args.targetMarker,
      { timeout: 60_000 },
    );
    await waitForConversationStable(measurement.page);

    const siblingRow = measurement.page.locator(`[data-task-row-id="${args.sibling.id}"]`);
    const targetRow = measurement.page.locator(`[data-task-row-id="${args.target.id}"]`);
    await expect(siblingRow).toBeVisible({ timeout: 30_000 });
    await expect(targetRow).toBeVisible({ timeout: 30_000 });

    measurement.traffic.beginPhase("switch-away");
    await resetConversationFrameProbe(
      measurement.page,
      args.siblingMarker,
      siblingSessionId,
      "switch-away",
    );
    await siblingRow.click();
    await expect(measurement.page).toHaveURL(new RegExp(`/t/${args.sibling.id}(?:\\?|$)`));
    const switchAway = await captureConversationPhase(
      measurement.page,
      measurement.traffic,
      args.siblingMarker,
    );
    await measurement.page.screenshot({ path: `${args.screenshotPrefix}-switch-away.png` });

    measurement.traffic.beginPhase("switch-return");
    await resetConversationFrameProbe(
      measurement.page,
      args.targetMarker,
      targetSessionId,
      "switch-return",
    );
    await targetRow.click();
    await expect(measurement.page).toHaveURL(new RegExp(`/t/${args.target.id}(?:\\?|$)`));
    const switchReturn = await captureConversationPhase(
      measurement.page,
      measurement.traffic,
      args.targetMarker,
    );
    await measurement.page.screenshot({ path: `${args.screenshotPrefix}-switch-return.png` });
    return { switchAway, switchReturn };
  } finally {
    await closeMeasurementPage(measurement);
  }
}

function summarizePhase(phase: ConversationPhase) {
  return {
    phase: phase.traffic.phase,
    firstCorrectMs: phase.frame.firstCorrectMs,
    maxDisplacement: phase.frame.maxDisplacement,
    httpRequests: phase.traffic.httpHistory.length,
    websocketRequests: phase.traffic.websocketHistory.length,
    cursorRequests: [...phase.traffic.httpHistory, ...phase.traffic.websocketHistory].filter(
      (request) => request.kind !== "latest-window",
    ).length,
    sentinelEvents: phase.traffic.sentinelEvents.length,
    historyPayloadBytes: phase.traffic.historyPayloadBytes,
    networkSettled: phase.traffic.networkSettled,
  };
}

function checkCapture({ traffic, frame }: ConversationPhase) {
  expect(frame.firstPaint).not.toBeNull();
  expect(frame.firstCorrectMs).not.toBeNull();
  expect(frame.scrollInputEvents).toHaveLength(0);
  expect(traffic.pendingRequests).toEqual([]);
  expect(traffic.responseCaptureErrors).toEqual([]);
  for (const request of [...traffic.httpHistory, ...traffic.websocketHistory]) {
    expect(request.responseError).toBeUndefined();
    expect(request.sessionId).toBeTruthy();
    expect(request.rowCount).toEqual(expect.any(Number));
    if (request.hasMore) expect(request.nextCursor).toBeTruthy();
    expect(request.trigger).not.toBe("unattributed");
  }
  for (const request of traffic.httpHistory) {
    expect(request.initiatorStack.length).toBeGreaterThan(0);
    if (request.before) expect(request.sentinel?.eventId).toBeGreaterThan(0);
  }
}

test.describe("conversation-first reload baseline", () => {
  test.setTimeout(600_000);

  test("short direct loads preserve the latest target", async ({
    browser,
    backend,
    rawTestPage,
    apiClient,
    seedData,
  }) => {
    const baseSha = process.env.KANDEV_BASE_SHA ?? "";
    const fixture = loadTimelineFixture();
    const storageState = await rawTestPage.context.storageState();
    const measurements: ConversationMeasurement[] = [];
    const seedSummary: Record<string, unknown> = {};
    let networkProfile: Awaited<ReturnType<typeof readBrowserNetworkProfile>> | null = null;

    for (const recipe of fixture.short) {
      const task = await createCompletedTimelineTask(
        apiClient,
        seedData,
        `Baseline ${recipe.id}`,
        recipe.createdAt,
      );
      const sessionId = task.session_id!;
      const seeded = await seedShortTimeline(apiClient, sessionId, recipe);
      await waitForSessionState(apiClient, {
        taskId: task.id,
        sessionId,
        expectedState: "COMPLETED",
        message: `${recipe.id} prose-only session should be complete`,
        timeout: 5_000,
      });
      const persisted = await apiClient.listSessionMessages(sessionId);
      expect(persisted.messages, `${recipe.id} persisted rows`).toHaveLength(recipe.rowCount);
      expect(persisted.messages[0]?.content).toBe(recipe.promptMarker);
      expect(persisted.messages[persisted.messages.length - 1]?.content).toBe(recipe.latestMarker);
      const turns = await apiClient.listSessionTurns(sessionId);
      expect(turns.turns).toHaveLength(1);
      expect(turns.turns[0]?.completed_at).toBeTruthy();
      seedSummary[recipe.id] = {
        taskId: task.id,
        sessionId,
        persistedRowCount: persisted.messages.length,
        messageIds: Object.fromEntries(
          seeded.messageIds.map((messageId, index) => [`row-${index + 1}`, messageId]),
        ),
        completedTurnId: seeded.turnId,
      };

      for (let run = 1; run <= 5; run += 1) {
        const measured = await measureShortSample({
          browser,
          baseURL: backend.frontendUrl,
          storageState,
          fixture,
          taskId: task.id,
          sessionId,
          marker: recipe.latestMarker,
          screenshotPath: test.info().outputPath(`${recipe.id}-run-${run}.png`),
        });
        networkProfile ??= measured.networkProfile;
        measurements.push({
          kind: "short-direct",
          fixtureId: recipe.id,
          taskId: task.id,
          sessionId,
          latestMarker: recipe.latestMarker,
          persistedRowCount: persisted.messages.length,
          frame: measured.phase.frame,
          traffic: measured.phase.traffic,
        });
      }
    }

    const shortSummary = fixture.short.map((recipe) => {
      const samples = measurements
        .filter((measurement) => measurement.fixtureId === recipe.id)
        .map((measurement) => measurement.frame.firstCorrectMs);
      return {
        fixtureId: recipe.id,
        rawTimingsMs: samples,
        medianMs: median(samples),
        validCorrectPaints: samples.filter((sample) => sample !== null).length,
        bootRowCounts: measurements
          .filter((measurement) => measurement.fixtureId === recipe.id)
          .map((measurement) => measurement.frame.bootRowCount),
      };
    });
    const report = {
      baseSha,
      browser: { name: "Chromium", version: browser.version() },
      viewport: fixture.viewport,
      build: {
        runner: "pnpm e2e:run --host --reuse-build",
        reuseBuild: "checked",
      },
      conditions: {
        freshBrowserContextPerSample: true,
        diskCacheDisabled: true,
        artificialNetworkDelayMs: 0,
        cpu: { architecture: os.arch(), logicalCores: os.cpus().length, loadAverage: os.loadavg() },
        network: {
          backend: "managed-host-local",
          throttling: "none",
          browserProfile: networkProfile,
        },
      },
      seedSummary,
      shortSummary,
      measurements,
    };
    await writeFile(test.info().outputPath("short-before.json"), JSON.stringify(report, null, 2));

    expect(measurements).toHaveLength(10);
    for (const recipe of fixture.short) {
      const group = measurements.filter((measurement) => measurement.fixtureId === recipe.id);
      expect(group).toHaveLength(5);
      expect(group.map((measurement) => measurement.frame.bootRowCount)).toEqual(
        Array(5).fill(Math.min(recipe.rowCount, fixture.bootWindowRows)),
      );
      group.forEach(checkCapture);
      for (const { frame } of group) expect(frame.maxDisplacement).toBeLessThanOrEqual(1);
    }
  });

  test("tool-heavy reload and task switching preserve caller evidence", async ({
    browser,
    backend,
    rawTestPage,
    apiClient,
    seedData,
  }) => {
    const baseSha = process.env.KANDEV_BASE_SHA ?? "";
    const fixture = loadTimelineFixture();
    const storageState = await rawTestPage.context.storageState();
    const measurements: ConversationMeasurement[] = [];
    const seedSummary: Record<string, unknown> = {};

    for (const recipe of fixture.toolHeavy) {
      const releaseFile = test.info().outputPath(`${recipe.id}.release`);
      await mkdir(path.dirname(releaseFile), { recursive: true });
      await rm(releaseFile, { force: true });
      let target: RunningTask | undefined;
      try {
        const runningMarker = recipe.runningMarker;
        target = await createRunningTimelineTask(
          apiClient,
          seedData,
          `Baseline ${recipe.id}`,
          recipe,
          releaseFile,
        );
        const sessionId = target.session_id!;
        await waitForSessionState(apiClient, {
          taskId: target.id,
          sessionId,
          expectedState: "RUNNING",
          message: `${recipe.id} should remain actively running during capture`,
          timeout: 60_000,
        });
        await expect
          .poll(
            async () => {
              const { messages } = await apiClient.listSessionMessages(sessionId);
              return messages.some(
                (message) => message.author_type === "agent" && message.content === runningMarker,
              );
            },
            { message: `${recipe.id} mock agent should reach its hold gate`, timeout: 60_000 },
          )
          .toBe(true);

        const seeded = await seedToolHeavyTimeline(apiClient, sessionId, recipe, fixture);
        const persisted = await apiClient.listSessionMessages(sessionId);
        const toolIds = new Set(seeded.toolMessageIds);
        const fixtureIds = new Set([
          ...seeded.initialMessageIds,
          ...Object.values(seeded.messageIds),
        ]);
        const toolRows = persisted.messages.filter((message) => toolIds.has(message.id));
        const fixtureRows = persisted.messages.filter((message) => fixtureIds.has(message.id));
        expect(fixtureRows).toHaveLength(seeded.expectedPersistedRows);
        expect(persisted.messages.length).toBeGreaterThanOrEqual(seeded.expectedPersistedRows);
        expect(toolRows).toHaveLength(recipe.operationCount);
        expect(toolRows.every((message) => message.turn_id === seeded.turnId)).toBe(true);
        expect(toolRows.filter((message) => message.metadata?.status === "running")).toHaveLength(
          1,
        );
        expect(toolRows[toolRows.length - 1]?.metadata?.status).toBe("running");
        expect(
          persisted.messages.some(
            (message) =>
              message.id === seeded.messageIds[`${recipe.id}-latest`] &&
              message.content === recipe.latestMarker,
          ),
        ).toBe(true);
        await waitForSessionState(apiClient, {
          taskId: target.id,
          sessionId,
          expectedState: "RUNNING",
          message: `${recipe.id} should still be running after seed`,
          timeout: 30_000,
        });

        const sibling = await createCompletedTimelineTask(
          apiClient,
          seedData,
          `Baseline ${recipe.id} sibling`,
        );
        const siblingMarker = `BASELINE-${recipe.id}-SIBLING-LATEST`;
        const siblingSeed = await seedSiblingTimeline(
          apiClient,
          sibling.session_id!,
          siblingMarker,
        );
        await waitForSessionState(apiClient, {
          taskId: sibling.id,
          sessionId: sibling.session_id!,
          expectedState: "COMPLETED",
          message: `${recipe.id} sibling should be complete`,
          timeout: 5_000,
        });
        const siblingRows = await apiClient.listSessionMessages(sibling.session_id!);
        expect(siblingRows.messages).toHaveLength(siblingSeed.expectedRowCount);
        const seededIds = new Set([
          ...seeded.initialMessageIds,
          ...Object.values(seeded.messageIds),
        ]);
        const runtimeMessages = persisted.messages
          .filter((message) => !seededIds.has(message.id))
          .map((message) => ({
            id: message.id,
            type: message.type ?? null,
            authorType: message.author_type,
            turnId: message.turn_id ?? null,
            content: message.content,
            createdAt: message.created_at ?? null,
          }));
        seedSummary[recipe.id] = {
          taskId: target.id,
          sessionId,
          sessionState: "RUNNING",
          persistedRowCount: persisted.messages.length,
          fixtureRowCount: seeded.expectedPersistedRows,
          runtimeMessagesDuringSeed: runtimeMessages,
          promptMessageId: seeded.promptMessageId,
          runningMessageId: seeded.runningMessageId,
          runId: seeded.run.id,
          operationCount: seeded.toolMessageCount,
          hiddenMessageIds: seeded.hiddenMessageIds,
          messageIds: seeded.messageIds,
          siblingTaskId: sibling.id,
          siblingSessionId: sibling.session_id,
          siblingMessageIds: siblingSeed.messageIds,
        };

        const samples = await measureToolSamples({
          browser,
          baseURL: backend.frontendUrl,
          storageState,
          fixture,
          target,
          sibling,
          recipe,
          siblingMarker,
          persistedRowCount: persisted.messages.length,
          outputDirectory: test.info().outputDir,
        });
        measurements.push(...samples);
      } finally {
        await writeFile(releaseFile, "release");
        try {
          if (target?.session_id) {
            await waitForSessionState(apiClient, {
              taskId: target.id,
              sessionId: target.session_id,
              expectedState: "WAITING_FOR_INPUT",
              message: `${recipe.id} mock agent should stop after release`,
              timeout: 30_000,
            });
          }
        } finally {
          await rm(releaseFile, { force: true });
        }
      }
    }

    const summary = fixture.toolHeavy.map((recipe) => {
      const group = measurements.filter((measurement) => measurement.fixtureId === recipe.id);
      return {
        fixtureId: recipe.id,
        operationCount: recipe.operationCount,
        reloads: group
          .filter((measurement) => measurement.kind === "tool-reload")
          .map(summarizePhase),
        switchReturns: group
          .filter((measurement) => measurement.kind === "tool-switch")
          .map((measurement) => ({
            ...summarizePhase(measurement),
            switchAway: measurement.switchAway ? summarizePhase(measurement.switchAway) : null,
          })),
      };
    });
    const report = {
      baseSha,
      browser: { name: "Chromium", version: browser.version() },
      viewport: fixture.viewport,
      build: {
        runner: "pnpm e2e:run --host --reuse-build",
        reuseBuild: "checked",
      },
      conditions: {
        freshBrowserContextPerSample: true,
        diskCacheDisabled: true,
        artificialNetworkDelayMs: 0,
        cpu: { architecture: os.arch(), logicalCores: os.cpus().length, loadAverage: os.loadavg() },
        network: { backend: "managed-host-local", throttling: "none" },
      },
      seedSummary,
      summary,
      measurements,
    };
    await writeFile(test.info().outputPath("before-reload.json"), JSON.stringify(report, null, 2));

    expect(measurements).toHaveLength(20);
    for (const measurement of measurements) {
      const projected = measurement.traffic.websocketHistory.some(
        (read) => read.payload.projection === "timeline_v1",
      );
      const expectedBoot = projected ? 0 : fixture.bootWindowRows;
      expect(measurement.frame.bootRowCount).toBe(
        measurement.kind === "tool-reload" ? expectedBoot : null,
      );
      if (projected) {
        expect(measurement.traffic.httpHistory.filter((request) => request.before)).toHaveLength(0);
        expect(measurement.frame.maxDisplacement).toBeLessThanOrEqual(1);
      }
      checkCapture(measurement);
      if (measurement.switchAway) checkCapture(measurement.switchAway);
    }
  });
});

async function measureToolSamples(args: {
  browser: Browser;
  baseURL: string;
  storageState: StorageState;
  fixture: TimelineFixture;
  target: RunningTask;
  sibling: RunningTask;
  recipe: ToolHeavyRecipe;
  siblingMarker: string;
  persistedRowCount: number;
  outputDirectory: string;
}): Promise<ConversationMeasurement[]> {
  const result: ConversationMeasurement[] = [];
  const sessionId = args.target.session_id!;
  for (let run = 1; run <= 5; run += 1) {
    const reload = await measureToolReload({
      browser: args.browser,
      baseURL: args.baseURL,
      storageState: args.storageState,
      fixture: args.fixture,
      taskId: args.target.id,
      sessionId,
      marker: args.recipe.latestMarker,
      screenshotPath: path.join(args.outputDirectory, `${args.recipe.id}-reload-${run}.png`),
    });
    result.push({
      kind: "tool-reload",
      fixtureId: args.recipe.id,
      taskId: args.target.id,
      sessionId,
      latestMarker: args.recipe.latestMarker,
      persistedRowCount: args.persistedRowCount,
      frame: reload.frame,
      traffic: reload.traffic,
    });
    const switching = await measureToolSwitch({
      browser: args.browser,
      baseURL: args.baseURL,
      storageState: args.storageState,
      fixture: args.fixture,
      target: args.target,
      sibling: args.sibling,
      targetMarker: args.recipe.latestMarker,
      siblingMarker: args.siblingMarker,
      screenshotPrefix: path.join(args.outputDirectory, `${args.recipe.id}-switch-${run}`),
    });
    result.push({
      kind: "tool-switch",
      fixtureId: args.recipe.id,
      taskId: args.target.id,
      sessionId,
      latestMarker: args.recipe.latestMarker,
      persistedRowCount: args.persistedRowCount,
      frame: switching.switchReturn.frame,
      traffic: switching.switchReturn.traffic,
      switchAway: {
        ...switching.switchAway,
        taskId: args.sibling.id,
        sessionId: args.sibling.session_id!,
      },
    });
  }
  return result;
}
