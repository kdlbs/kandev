import { test, expect } from "../../fixtures/test-base";
import { routeNavigationResponses } from "../../helpers/navigation-response-hold";
import { dwell } from "../../helpers/causal-waits";
import {
  exposeNavigationStore,
  selectNavigationTask,
  showNavigationFiles,
} from "./task-navigation-helpers";
import {
  exposeDeliveryProfile,
  measureHeldSelection,
  measureInteractiveSelection,
  measureSelection,
  prepareProfileTask,
  profileMachine,
  readAndResetDeliveryProfile,
  readBackendDeliveryProfile,
  sampleMemory,
  saveProfileArtifact,
  seedProfile,
  sendOptionalProfileReads,
  startNotificationPulse,
  summarizeDeliveryProfile,
} from "./task-navigation-profile-helpers";

test.skip(process.env.KANDEV_NAVIGATION_PROFILE !== "1", "opt-in navigation measurement");

type PreparedTask = Awaited<ReturnType<typeof prepareProfileTask>>;
type MixedRoundOptions = {
  page: Parameters<typeof measureInteractiveSelection>[0];
  gate: Parameters<typeof measureInteractiveSelection>[1];
  items: PreparedTask[];
  workspaceId: string;
  iteration: number;
  profile: boolean;
  backend: Parameters<typeof readBackendDeliveryProfile>[1];
  optionalReads: string[];
  browserSamples: unknown[];
  backendSamples: unknown[];
};

async function runMixedRound({
  page,
  gate,
  items,
  workspaceId,
  iteration,
  profile,
  backend,
  optionalReads,
  browserSamples,
  backendSamples,
}: MixedRoundOptions) {
  const holdOptional = iteration % 5 === 0;
  const samples: Array<Record<string, unknown>> = [];
  let heldSelections = 0;
  for (const item of items) {
    if (holdOptional) {
      gate.hold(
        (request) =>
          request.action === "workspace.file.get" ||
          request.action.startsWith("github.pr_") ||
          request.action === "session.cumulative_diff",
      );
      optionalReads.push(...(await sendOptionalProfileReads(page, item, workspaceId)));
    }
    const sample = await measureInteractiveSelection(page, gate, item);
    let heldOptional = 0;
    if (holdOptional) {
      heldOptional = gate.heldCount();
      heldSelections += 1;
      await dwell(
        page,
        100,
        "poll-interval",
        "held synthetic replies are released only after the navigation sample settles",
      );
      gate.release();
    }
    samples.push({ ...sample, heldOptional });
    if (profile && holdOptional) {
      browserSamples.push(...(await readAndResetDeliveryProfile(page)));
      backendSamples.push(...(await readBackendDeliveryProfile(page, backend)));
    }
  }
  return { samples, heldSelections };
}

const scenarios = [
  { debug: false, profile: true },
  { debug: true, profile: true },
  { debug: false, profile: false },
];

for (const scenario of scenarios) {
  test(`profile repeated task navigation with debug=${scenario.debug} deliveryProfile=${scenario.profile}`, async ({
    testPage,
    apiClient,
    seedData,
    backend,
  }, testInfo) => {
    test.setTimeout(420_000);
    const restoreEnv = await backend.useEnv({
      KANDEV_DEBUG_DEV_MODE: String(scenario.debug),
      KANDEV_DEBUG_PPROF_ENABLED: String(scenario.debug),
      KANDEV_LOG_LEVEL: "info",
      KANDEV_WS_DELIVERY_PROFILE: scenario.profile ? "1" : "0",
    });
    try {
      const tasks = await seedProfile(apiClient, seedData, backend);
      const gate = await routeNavigationResponses(testPage);
      await exposeNavigationStore(testPage);
      if (scenario.profile) await exposeDeliveryProfile(testPage);
      const a = await prepareProfileTask(testPage, apiClient, tasks[0], backend, true);
      const b = await prepareProfileTask(testPage, apiClient, tasks[1], backend, false);
      const bootDebug = await testPage.evaluate(
        () => (window as Window & { __KANDEV_DEBUG?: boolean }).__KANDEV_DEBUG === true,
      );
      await testPage.evaluate((value) => {
        (window as Window & { __KANDEV_DEBUG?: boolean }).__KANDEV_DEBUG = value;
      }, scenario.debug);
      await measureSelection(testPage, gate, a);
      await measureSelection(testPage, gate, b);
      const cdp = await testPage.context().newCDPSession(testPage);
      await cdp.send("Performance.enable");
      const before = await sampleMemory(testPage, cdp, backend, testInfo, "before");
      const performanceBefore = await cdp.send("Performance.getMetrics");
      await testPage.evaluate(() => {
        const win = window as Window & { __navigationLongTasks?: number[] };
        win.__navigationLongTasks = [];
        new PerformanceObserver((list) => {
          for (const entry of list.getEntries()) win.__navigationLongTasks!.push(entry.duration);
        }).observe({ type: "longtask" });
      });
      const selections = [];
      for (let i = 0; i < 10; i++)
        for (const item of [a, b]) selections.push(await measureSelection(testPage, gate, item));

      const browserSamples: unknown[] = [];
      const backendSamples: unknown[] = [];
      const mixedSelections: Array<Record<string, unknown>> = [];
      const optionalReads: string[] = [];
      let heldSelections = 0;
      let notificationCount = 0;
      const stopPulse = startNotificationPulse(gate);
      try {
        for (let iteration = 0; iteration < 50; iteration++) {
          const round = await runMixedRound({
            page: testPage,
            gate,
            items: [a, b],
            workspaceId: seedData.workspaceId,
            iteration,
            profile: scenario.profile,
            backend,
            optionalReads,
            browserSamples,
            backendSamples,
          });
          mixedSelections.push(...round.samples);
          heldSelections += round.heldSelections;
        }
      } finally {
        notificationCount = stopPulse();
        gate.release();
      }
      const heldControl = await measureHeldSelection(testPage, gate, a);
      expect(heldControl.held).toBeGreaterThan(0);
      expect(heldControl.hiddenWhileHeld).toBe(true);
      if (scenario.profile) {
        browserSamples.push(...(await readAndResetDeliveryProfile(testPage)));
        backendSamples.push(...(await readBackendDeliveryProfile(testPage, backend)));
      }
      const performanceAfter = await cdp.send("Performance.getMetrics");
      const longTasks = await testPage.evaluate(
        () => (window as Window & { __navigationLongTasks?: number[] }).__navigationLongTasks,
      );
      const after = await sampleMemory(testPage, cdp, backend, testInfo, "after");
      // Capture CPU attribution separately from normal timing samples.
      await cdp.send("Profiler.enable");
      await cdp.send("Profiler.start");
      await selectNavigationTask(testPage, a.task.title);
      await showNavigationFiles(testPage, false, a.task.session_id!);
      await expect(
        testPage.locator(`[data-testid="file-tree-node"][data-path="${a.marker}"]:visible`),
      ).toBeVisible();
      const trace = await cdp.send("Profiler.stop");
      await saveProfileArtifact(testInfo, "navigation-cpu-profile", JSON.stringify(trace.profile));
      await saveProfileArtifact(
        testInfo,
        "navigation-profile",
        JSON.stringify(
          {
            machine: profileMachine(),
            browser: await testPage.context().browser()!.version(),
            debug: scenario.debug,
            deliveryProfileEnabled: scenario.profile,
            bootDebug,
            fixture: {
              tasks: 32,
              folders: 21,
              baseTreeFiles: 630,
              seededMessagesPerActiveSession: 200,
              actualMessageCounts: [a.messageCount, b.messageCount],
              changedFiles: [a.changedFiles, b.changedFiles],
            },
            timingDefinition:
              "Driver action start to URL/DOM visibility, a delivered message.list and message.queue.get for the selected session, the 200th seeded conversation marker, and two requestAnimationFrame callbacks. Paint opportunity is not a compositor measurement. No CPU profiler runs in timed selections.",
            before,
            after,
            performanceBefore,
            performanceAfter,
            longTasks,
            selections,
            mixedWorkload: {
              interactiveSelections: mixedSelections.length,
              heldSelections,
              selections: mixedSelections,
              heldControl,
              notificationCount,
              optionalReads,
              latestHistoryWindow:
                "message.list + message.queue.get replies and the session-specific 200th seeded marker",
            },
            deliveryProfile: {
              browser: summarizeDeliveryProfile(browserSamples),
              backend: browserSamples.length > 0 ? backendSamples.length : 0,
              browserSamples,
              backendSamples,
            },
            missingResponses: gate.requests.filter((request) => request.receivedAt === undefined)
              .length,
            heldAtEnd: gate.heldCount(),
          },
          null,
          2,
        ),
      );
      await cdp.detach();
    } finally {
      await restoreEnv();
    }
  });
}
