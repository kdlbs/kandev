import { writeFile } from "node:fs/promises";
import { expect, test } from "../../fixtures/test-base";
import {
  captureAppStatusBarSettings,
  restoreAppStatusBarSettings,
  setAppStatusBarEnabled,
  type AppStatusBarSettingsBaseline,
} from "../../helpers/app-status-bar-settings";
import { useRegularMode } from "../../helpers/regular-mode";
import { dwell } from "../../helpers/causal-waits";
import {
  assertNoDocumentHorizontalOverflow,
  assertNoElementHorizontalOverflow,
} from "../../helpers/layout-assertions";
import type { SystemMetricsGlobalSettings } from "../../../lib/types/system";
import {
  createMetricsTask,
  installMetricsDomTrace,
  installControlledMetricsSocket,
  installRemoteEnvironmentResponse,
  installRemoteSessionStateResponse,
  makeHostMetrics,
  makeRemoteMetrics,
  readMetricsDomTrace,
  scopedRemoteSnapshot,
  selectMetricsSession,
  type ControlledMetricsSocket,
  type RemoteEnvironmentFixture,
} from "./remote-03-metrics-helpers";

useRegularMode();

type SystemMetricsDisplay = { show_in_topbar: boolean; simplified?: boolean };

test.describe("Mobile remote task metrics", () => {
  let displayBaseline: SystemMetricsDisplay;
  let autoStartBaseline: boolean;
  let statusBarBaseline: AppStatusBarSettingsBaseline;
  let globalMetricsBaseline: SystemMetricsGlobalSettings;
  let activeSocket: ControlledMetricsSocket | null = null;

  test.beforeEach(async ({ apiClient, testPage }) => {
    void testPage;
    const userSettings = await apiClient.getUserSettings();
    displayBaseline = userSettings.settings.system_metrics_display as SystemMetricsDisplay;
    autoStartBaseline = userSettings.settings.prevent_auto_start_agent_on_open === true;
    statusBarBaseline = await captureAppStatusBarSettings(apiClient);
    const metricsResponse = await apiClient.rawRequest("GET", "/api/v1/system/metrics/settings");
    expect(metricsResponse.ok).toBe(true);
    globalMetricsBaseline = (
      (await metricsResponse.json()) as { settings: SystemMetricsGlobalSettings }
    ).settings;

    const settingsUpdate = await apiClient.rawRequest("PATCH", "/api/v1/user/settings", {
      system_metrics_display: { show_in_topbar: true, simplified: false },
      prevent_auto_start_agent_on_open: true,
    });
    expect(settingsUpdate.ok).toBe(true);
    await setAppStatusBarEnabled(apiClient, true);
    const metricsUpdate = await apiClient.rawRequest("PATCH", "/api/v1/system/metrics/settings", {
      ...globalMetricsBaseline,
      metrics: ["cpu_percent", "memory_percent", "disk_percent"],
      collect_execution: true,
    });
    expect(metricsUpdate.ok).toBe(true);
  });

  test.afterEach(async ({ apiClient }, testInfo) => {
    if (activeSocket) {
      const trace = JSON.stringify(activeSocket.events, null, 2);
      await writeFile(testInfo.outputPath("remote-03-phone-events-socket-partial.json"), trace);
      await testInfo.attach("remote-03-phone-events.json", {
        body: trace,
        contentType: "application/json",
      });
      activeSocket = null;
    }
    await apiClient.rawRequest("PATCH", "/api/v1/user/settings", {
      system_metrics_display: displayBaseline,
      prevent_auto_start_agent_on_open: autoStartBaseline,
    });
    const metricsRestore = await apiClient.rawRequest(
      "PATCH",
      "/api/v1/system/metrics/settings",
      globalMetricsBaseline,
    );
    expect(metricsRestore.ok).toBe(true);
    await restoreAppStatusBarSettings(apiClient, statusBarBaseline);
  });

  test("keeps remote values, machine facts, and recovery reachable in the phone surfaces", async ({
    testPage,
    apiClient,
    seedData,
  }, testInfo) => {
    test.setTimeout(180_000);
    const remote = await createMetricsTask(apiClient, seedData, "Phone remote metrics fixture");
    const local = await createMetricsTask(apiClient, seedData, "Phone local metrics fixture");
    const executionId = "phone-metrics-execution";
    const remoteEnvironment: RemoteEnvironmentFixture = {
      ...remote,
      executionId,
      remoteMetrics: null,
    };
    await installMetricsDomTrace(testPage);
    const socket = await installControlledMetricsSocket(testPage);
    activeSocket = socket;
    await installRemoteEnvironmentResponse(testPage, remoteEnvironment, (response) => {
      socket.events.push({
        at: new Date().toISOString(),
        type: "scoped-environment-response",
        label: "authorized task environment fixture",
        scopeIdentity: {
          taskId: remoteEnvironment.taskId,
          sessionId: remoteEnvironment.sessionId,
          executionId: response.remote_metrics?.agent_execution_id,
        },
        scopedMachineFacts: Boolean(response.remote_metrics?.source.machine),
      });
    });
    await installRemoteSessionStateResponse(testPage, remoteEnvironment, executionId, () => {
      socket.events.push({
        at: new Date().toISOString(),
        type: "scoped-session-response",
        label: "controlled remote task session fixture",
        scopeIdentity: {
          taskId: remoteEnvironment.taskId,
          sessionId: remoteEnvironment.sessionId,
          executionId,
        },
      });
    });

    socket.setRemoteRuntime(remote.sessionId, executionId);
    await testPage.goto(`/t/${remote.taskId}`);
    await socket.waitForConnection();
    await selectMetricsSession(testPage, remote, "sprites", executionId);
    socket.mark("remote task selected before first sample");
    await expect(testPage.getByTestId("app-status-metrics")).toHaveCount(0);
    await expect.poll(() => socket.countAction("system.metrics.subscribe")).toBeGreaterThan(0);
    const executorButton = testPage.getByTestId("executor-settings-button");
    await executorButton.tap();
    socket.mark("phone touch opened the task environment sheet");
    const disclosure = testPage.getByTestId("executor-settings-drawer");
    await expect(disclosure).toBeVisible();
    const waitingMetrics = disclosure.getByTestId("remote-resource-metrics");
    await expect(waitingMetrics).toBeVisible();

    const armMachine = {
      processor_model: "Controlled ARM controller",
      architecture: "aarch64",
      operating_system: "Controlled Linux ARM 1.0",
      logical_cpu_count: 4,
      cpu_quota_equivalents: 2.5,
    };
    let remoteSample = makeRemoteMetrics(remote, executionId);
    remoteEnvironment.remoteMetrics = scopedRemoteSnapshot(
      remote,
      executionId,
      remoteSample,
      armMachine,
    );
    await socket.publish("phone-remote-selected-session", remoteSample);
    const usage = waitingMetrics.getByTestId("remote-resource-usage");
    await expect(usage.getByText("CPU", { exact: true })).toBeVisible();
    await expect(usage.getByText("Memory", { exact: true })).toBeVisible();
    await expect(usage.getByText("Disk", { exact: true })).toBeVisible();
    const machineSpecifications = waitingMetrics.getByTestId("remote-machine-specifications");
    await expect(machineSpecifications).toContainText("Controlled ARM controller");
    await expect(machineSpecifications).toContainText("aarch64");
    await expect(machineSpecifications).toContainText("4 logical CPUs");
    await expect(machineSpecifications.getByText("Family 25")).toHaveCount(0);
    const disclosureOrderIsCorrect = await disclosure.evaluate((element) => {
      const continuity = element.querySelector('[data-testid="remote-continuity-facts"]');
      const usage = element.querySelector('[data-testid="remote-resource-usage"]');
      const specifications = element.querySelector('[data-testid="remote-machine-specifications"]');
      return Boolean(
        continuity &&
        usage &&
        specifications &&
        continuity.compareDocumentPosition(usage) & Node.DOCUMENT_POSITION_FOLLOWING &&
        usage.compareDocumentPosition(specifications) & Node.DOCUMENT_POSITION_FOLLOWING,
      );
    });
    expect(disclosureOrderIsCorrect).toBe(true);
    socket.mark("phone sheet shows recovery, resource use, then partial machine facts");
    await testPage.screenshot({
      animations: "disabled",
      path: testInfo.outputPath("remote-03-phone-task-sheet-resource-use.png"),
    });
    const cpuQuota = machineSpecifications.getByText("2.5 CPU equivalents");
    await cpuQuota.scrollIntoViewIfNeeded();
    await expect(cpuQuota).toBeInViewport({ ratio: 1 });
    await testPage.screenshot({
      animations: "disabled",
      path: testInfo.outputPath("remote-03-phone-task-sheet-machine-specs.png"),
    });

    const phoneViewport = testPage.viewportSize();
    expect(phoneViewport).not.toBeNull();
    await dwell(
      testPage,
      1_700,
      "clock-separation",
      "a later remote sample must have a distinct timestamp while the task sheet stays open",
    );
    for (const cpu of [31, 32, 33]) {
      const largeCapacity = cpu === 33;
      remoteSample = makeRemoteMetrics(remote, executionId, {
        cpu,
        ...(largeCapacity
          ? {
              memoryUsedBytes: 9 * 1024 ** 5,
              memoryTotalBytes: 16 * 1024 ** 5,
            }
          : {}),
      });
      remoteEnvironment.remoteMetrics = scopedRemoteSnapshot(
        remote,
        executionId,
        remoteSample,
        armMachine,
      );
      await socket.publish(`phone-same-execution-cpu-${cpu}`, remoteSample);
      await expect(usage.getByLabel(`CPU ${cpu}%`)).toBeVisible();
      await expect(machineSpecifications).toContainText("Controlled ARM controller");
      socket.mark(`phone same execution fresh CPU ${cpu}% remains visible in the open sheet`);
      if (cpu !== 33) {
        await dwell(
          testPage,
          1_700,
          "clock-separation",
          "successive phone metrics ticks need distinct timestamps while the sheet stays open",
        );
      }
    }

    await testPage.setViewportSize({ width: 320, height: phoneViewport!.height });
    await expect.poll(() => testPage.evaluate(() => window.innerWidth)).toBe(320);
    await expect(usage.getByText(/9 PiB \/ 16 PiB/)).toBeVisible();
    await expect(usage.getByLabel("CPU 33%")).toBeVisible();
    await assertNoElementHorizontalOverflow(waitingMetrics);
    await assertNoDocumentHorizontalOverflow(testPage);
    socket.mark("320px phone sheet wraps large localized capacities without horizontal overflow");
    await testPage.screenshot({
      animations: "disabled",
      path: testInfo.outputPath("remote-03-phone-task-sheet-320px-large-capacity.png"),
    });
    await testPage.setViewportSize({ width: phoneViewport!.width, height: phoneViewport!.height });
    await expect.poll(() => testPage.evaluate(() => window.innerWidth)).toBe(phoneViewport!.width);

    socket.mark("waiting for phone remote readings to expire after two intervals");
    await expect(usage.getByLabel("CPU -")).toBeVisible({ timeout: 15_000 });
    await expect(machineSpecifications).toHaveCount(0);
    await expect(waitingMetrics).toContainText("This sample expired. Waiting for a fresh reading.");
    socket.mark("expired phone reading clears machine facts while the task sheet stays open");
    await testPage.screenshot({
      animations: "disabled",
      path: testInfo.outputPath("remote-03-phone-task-sheet-expired.png"),
    });

    remoteSample = makeRemoteMetrics(remote, executionId, { cpu: 0 });
    remoteEnvironment.remoteMetrics = scopedRemoteSnapshot(
      remote,
      executionId,
      remoteSample,
      armMachine,
    );
    await socket.publish("phone-fresh-after-task-sheet-expiry", remoteSample);
    await expect(usage.getByLabel("CPU 0%")).toBeVisible();
    await expect(machineSpecifications).toContainText("Controlled ARM controller");
    socket.mark("fresh phone task sample restores readings and machine facts");

    socket.disconnect();
    await testPage.waitForFunction(
      () =>
        (
          window as Window & {
            __KANDEV_E2E_STORE__?: { getState: () => { connection: { status: string } } };
          }
        ).__KANDEV_E2E_STORE__?.getState().connection.status !== "connected",
      undefined,
      { timeout: 15_000 },
    );
    await expect(machineSpecifications).toHaveCount(0);
    await expect(waitingMetrics).toContainText("Waiting for the metrics connection to return.");
    socket.mark("phone disconnect clears scoped machine facts from the still-fresh HTTP response");
    await socket.allowReconnect();
    remoteSample = makeRemoteMetrics(remote, executionId, { cpu: 8 });
    remoteEnvironment.remoteMetrics = scopedRemoteSnapshot(
      remote,
      executionId,
      remoteSample,
      armMachine,
    );
    await socket.publish("phone-fresh-after-task-sheet-reconnect", remoteSample);
    await expect(machineSpecifications).toContainText("Controlled ARM controller");

    const taskSheetDisabled = makeRemoteMetrics(remote, executionId, { collectExecution: false });
    await socket.publish("phone-task-sheet-collection-disabled", taskSheetDisabled);
    await expect(machineSpecifications).toHaveCount(0);
    const taskSheetError = makeRemoteMetrics(remote, executionId, { cpuAvailable: false });
    await socket.publish("phone-task-sheet-metric-error", taskSheetError);
    await expect(usage.getByLabel("CPU -", { exact: true })).toBeVisible();
    await expect(usage.getByLabel("Memory 58%")).toBeVisible();
    await expect(machineSpecifications).toContainText("Controlled ARM controller");
    socket.mark("one unavailable reading preserves other readings and fresh machine facts");

    remoteSample = makeRemoteMetrics(remote, executionId, { cpu: 9 });
    remoteEnvironment.remoteMetrics = scopedRemoteSnapshot(
      remote,
      executionId,
      remoteSample,
      armMachine,
    );
    await socket.publish("phone-fresh-after-metric-error", remoteSample);
    await expect(usage.getByLabel("CPU 9%")).toBeVisible();
    await expect(machineSpecifications).toContainText("Controlled ARM controller");

    const reset = disclosure.getByTestId("executor-settings-reset");
    await reset.scrollIntoViewIfNeeded();
    await expect(reset).toBeInViewport({ ratio: 1 });
    await assertNoElementHorizontalOverflow(disclosure);
    await assertNoDocumentHorizontalOverflow(testPage);
    await testPage.screenshot({
      animations: "disabled",
      path: testInfo.outputPath("remote-03-phone-task-sheet-reset.png"),
    });
    const unsubscribeCountBeforeTaskSheetClose = socket.countAction("system.metrics.unsubscribe");
    await disclosure.getByRole("button", { name: "Close" }).tap();
    await expect(disclosure).toBeHidden();
    await expect
      .poll(() => socket.countAction("system.metrics.unsubscribe"))
      .toBe(unsubscribeCountBeforeTaskSheetClose);
    socket.mark("closing the task sheet preserves metrics interest for the active remote chat");

    await testPage.getByTestId("app-nav-trigger").tap();
    await testPage.getByTestId("mobile-home-status-button").tap();
    socket.mark("phone Status drawer opened");
    const statusDrawer = testPage.getByTestId("app-status-drawer");
    const metrics = statusDrawer.getByTestId("app-status-metrics");
    await expect(metrics.getByTestId("remote-metrics-source")).toBeVisible();
    const unsubscribeCountBeforeStatusDrawerClose = socket.countAction(
      "system.metrics.unsubscribe",
    );
    await expect.poll(() => socket.countAction("system.metrics.subscribe")).toBeGreaterThan(0);
    await socket.publish("phone-remote-status-drawer", remoteSample);
    await expect(metrics.getByLabel("CPU 9%")).toBeVisible();
    await expect(metrics.getByLabel("Memory 58%")).toBeVisible();
    await expect(metrics.getByLabel("Disk 5%")).toBeVisible();
    socket.mark("phone Status drawer shows the selected remote readings");
    await assertNoElementHorizontalOverflow(metrics);
    await assertNoDocumentHorizontalOverflow(testPage);
    await testPage.screenshot({
      animations: "disabled",
      path: testInfo.outputPath("remote-03-phone-status-drawer.png"),
    });

    socket.disconnect();
    await testPage.waitForFunction(
      () =>
        (
          window as Window & {
            __KANDEV_E2E_STORE__?: { getState: () => { connection: { status: string } } };
          }
        ).__KANDEV_E2E_STORE__?.getState().connection.status !== "connected",
      undefined,
      { timeout: 15_000 },
    );
    socket.mark("phone metrics transport dropped");
    await expect(metrics.getByLabel("CPU -")).toBeVisible();
    const disconnectedReason = metrics.getByTestId("remote-metrics-unavailable");
    await expect(disconnectedReason).toHaveText("Waiting for the metrics connection to return.");
    await disconnectedReason.scrollIntoViewIfNeeded();
    await expect(disconnectedReason).toBeInViewport();
    socket.mark("disconnected phone metrics show placeholders and an explanation");
    await testPage.screenshot({
      animations: "disabled",
      path: testInfo.outputPath("remote-03-phone-disconnected.png"),
    });
    await socket.allowReconnect();
    await expect(metrics.getByLabel("CPU -")).toBeVisible();
    socket.mark("reconnected phone metrics wait for a fresh sample");
    await testPage.screenshot({
      animations: "disabled",
      path: testInfo.outputPath("remote-03-phone-reconnected-waiting.png"),
    });
    const restoredSample = makeRemoteMetrics(remote, executionId, { cpu: 0 });
    await socket.publish("phone-fresh-after-reconnect", restoredSample);
    await expect(metrics.getByLabel("CPU 0%")).toBeVisible();
    socket.mark("fresh phone metric sample restores the remote values");
    await testPage.screenshot({
      animations: "disabled",
      path: testInfo.outputPath("remote-03-phone-fresh-after-reconnect.png"),
    });

    const disabledSample = makeRemoteMetrics(remote, executionId, { collectExecution: false });
    await socket.publish("phone-collection-disabled", disabledSample);
    await expect(metrics.getByLabel("CPU -")).toBeVisible();
    const collectionDisabledReason = metrics.getByTestId("remote-metrics-unavailable");
    await expect(collectionDisabledReason).toHaveText(
      "Remote metrics collection is turned off in Appearance settings.",
    );
    await collectionDisabledReason.scrollIntoViewIfNeeded();
    await expect(collectionDisabledReason).toBeInViewport();
    socket.mark("phone collection-disabled placeholder is explained");
    await testPage.screenshot({
      animations: "disabled",
      path: testInfo.outputPath("remote-03-phone-collection-disabled.png"),
    });
    const drawerOverlay = testPage.locator('[data-slot="drawer-overlay"]:visible');
    await expect(drawerOverlay).toHaveCount(1);
    await drawerOverlay.tap();
    await expect(statusDrawer).toBeHidden();
    await expect
      .poll(() => socket.countAction("system.metrics.unsubscribe"))
      .toBe(unsubscribeCountBeforeStatusDrawerClose);
    socket.mark("closing the phone Status drawer preserves active remote chat metrics interest");

    const legacyRemote = await createMetricsTask(
      apiClient,
      seedData,
      "Phone legacy machine metadata fixture",
    );
    const legacyExecutionId = "phone-metrics-execution-legacy";
    const legacySample = makeRemoteMetrics(legacyRemote, legacyExecutionId);
    const legacyEnvironment: RemoteEnvironmentFixture = {
      ...legacyRemote,
      executionId: legacyExecutionId,
      remoteMetrics: scopedRemoteSnapshot(legacyRemote, legacyExecutionId, legacySample, undefined),
    };
    await installRemoteEnvironmentResponse(testPage, legacyEnvironment);
    await installRemoteSessionStateResponse(testPage, legacyEnvironment, legacyExecutionId);
    socket.setRemoteRuntime(legacyRemote.sessionId, legacyExecutionId);
    await testPage.goto(`/t/${legacyRemote.taskId}`);
    await socket.waitForConnection();
    await selectMetricsSession(testPage, legacyRemote, "sprites", legacyExecutionId);
    await socket.publish("phone-legacy-machine-metadata", legacySample);
    const legacyButton = testPage.getByTestId("executor-settings-button");
    await legacyButton.tap();
    const legacyDisclosure = testPage.getByTestId("executor-settings-drawer");
    await expect(legacyDisclosure).toBeVisible();
    const legacyMetrics = legacyDisclosure.getByTestId("remote-resource-metrics");
    await expect(legacyMetrics.getByLabel("CPU 7%")).toBeVisible();
    await expect(legacyMetrics.getByLabel("Memory 58%")).toBeVisible();
    await expect(legacyMetrics.getByLabel("Disk 5%")).toBeVisible();
    await expect(legacyMetrics.getByTestId("remote-machine-specifications")).toHaveCount(0);
    await legacyMetrics.getByLabel("CPU 7%").scrollIntoViewIfNeeded();
    await expect(legacyMetrics.getByLabel("CPU 7%")).toBeInViewport();
    await assertNoElementHorizontalOverflow(legacyMetrics);
    socket.mark("phone legacy environment keeps resource readings without machine metadata");
    await testPage.screenshot({
      animations: "disabled",
      path: testInfo.outputPath("remote-03-phone-task-sheet-legacy-machine.png"),
    });

    await testPage.goto(`/t/${local.taskId}`);
    await selectMetricsSession(testPage, local, "standalone", "phone-metrics-execution-local");
    const subscriptionsBeforeLocalStatus = socket.countAction("system.metrics.subscribe");
    await testPage.getByTestId("app-nav-trigger").tap();
    await testPage.getByTestId("mobile-home-status-button").tap();
    socket.mark("local task selected and phone Status drawer reopened");
    const localStatus = testPage.getByTestId("app-status-drawer").getByTestId("app-status-metrics");
    await socket.publish("phone-local-host-restored", makeHostMetrics());
    await expect(localStatus.getByLabel("Host metrics")).toBeVisible();
    await expect(localStatus.getByLabel("CPU 42%")).toBeVisible();
    await expect(localStatus.getByTestId("remote-metrics-source")).toHaveCount(0);
    // Opening the drawer can send the subscribe plus its active-rate update.
    await expect
      .poll(() => socket.countAction("system.metrics.subscribe"))
      .toBeGreaterThan(subscriptionsBeforeLocalStatus);
    socket.mark("host values return on the local phone task");
    await testPage.screenshot({
      animations: "disabled",
      path: testInfo.outputPath("remote-03-phone-local-host.png"),
    });

    const unsubscribesBeforeClose = socket.countAction("system.metrics.unsubscribe");
    await drawerOverlay.tap();
    await expect(statusDrawer).toBeHidden();
    await expect
      .poll(() => socket.countAction("system.metrics.unsubscribe"))
      .toBe(unsubscribesBeforeClose + 1);

    const displayOff = await apiClient.rawRequest("PATCH", "/api/v1/user/settings", {
      system_metrics_display: { show_in_topbar: false, simplified: false },
    });
    expect(displayOff.ok).toBe(true);
    await testPage.reload();
    await testPage.getByTestId("app-nav-trigger").tap();
    await testPage.getByTestId("mobile-home-status-button").tap();
    await expect(
      testPage.getByTestId("app-status-drawer").getByTestId("app-status-metrics"),
    ).toHaveCount(0);
    socket.mark("display setting hides the phone metrics item after reload");
    await assertNoDocumentHorizontalOverflow(testPage);
    await testPage.screenshot({
      animations: "disabled",
      path: testInfo.outputPath("remote-03-phone-display-off.png"),
    });
    expect(
      socket.events
        .filter((event) => event.type === "snapshot")
        .every((event) => event.globalMachineFacts === false),
    ).toBe(true);
    const scopedMachineResponses = socket.events.filter(
      (event) => event.type === "scoped-environment-response" && event.scopedMachineFacts,
    );
    expect(scopedMachineResponses.length).toBeGreaterThan(0);
    expect(
      scopedMachineResponses.every(
        (event) =>
          event.scopeIdentity?.taskId === remote.taskId &&
          event.scopeIdentity.sessionId === remote.sessionId &&
          event.scopeIdentity.executionId === executionId,
      ),
    ).toBe(true);

    const domTrace = await readMetricsDomTrace(testPage);
    const disconnectedMetricsFrames = domTrace.filter(
      (event) =>
        event.surface === "app-status-metrics" &&
        event.connectionStatus !== null &&
        event.connectionStatus !== "connected",
    );
    expect(disconnectedMetricsFrames.length).toBeGreaterThan(0);
    expect(
      disconnectedMetricsFrames.some(
        (event) =>
          event.labels.includes("CPU 7%") ||
          event.labels.includes("CPU 42%") ||
          event.labels.includes("Memory 58%"),
      ),
    ).toBe(false);
    const trace = Buffer.from(JSON.stringify({ socket: socket.events, dom: domTrace }, null, 2));
    await writeFile(testInfo.outputPath("remote-03-phone-events.json"), trace);
    await testInfo.attach("remote-03-phone-events.json", {
      body: trace,
      contentType: "application/json",
    });
  });
});
