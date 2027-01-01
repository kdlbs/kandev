import { writeFile } from "node:fs/promises";
import { expect, test } from "../../fixtures/test-base";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import { dwell } from "../../helpers/causal-waits";
import { useRegularMode } from "../../helpers/regular-mode";
import { withNativeBrowserZoom } from "../../helpers/native-browser-zoom";
import {
  captureAppStatusBarSettings,
  restoreAppStatusBarSettings,
  setAppStatusBarEnabled,
  type AppStatusBarSettingsBaseline,
} from "../../helpers/app-status-bar-settings";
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

test.use({ viewport: { width: 1440, height: 900 } });

test.describe("Remote task metrics", () => {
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
      await writeFile(testInfo.outputPath("remote-03-desktop-events-socket-partial.json"), trace);
      await testInfo.attach("remote-03-desktop-events.json", {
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

  // @covers AC-PLATFORM-REMOTE-METRICS-001.1, AC-PLATFORM-REMOTE-METRICS-001.2, AC-PLATFORM-REMOTE-METRICS-001.3
  test("follows host and remote selections, rejects replaced data, and scopes machine facts", async ({
    testPage,
    apiClient,
    seedData,
    backend,
  }, testInfo) => {
    test.setTimeout(180_000);
    const local = await createMetricsTask(apiClient, seedData, "Remote metrics local fixture");
    const remote = await createMetricsTask(apiClient, seedData, "Remote metrics Sprites fixture");
    const originalExecutionId = "metrics-execution-original";
    const remoteEnvironment: RemoteEnvironmentFixture = {
      ...remote,
      executionId: originalExecutionId,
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
    await installRemoteSessionStateResponse(
      testPage,
      remoteEnvironment,
      originalExecutionId,
      () => {
        socket.events.push({
          at: new Date().toISOString(),
          type: "scoped-session-response",
          label: "controlled remote task session fixture",
          scopeIdentity: {
            taskId: remoteEnvironment.taskId,
            sessionId: remoteEnvironment.sessionId,
            executionId: originalExecutionId,
          },
        });
      },
    );

    await testPage.goto(`/t/${local.taskId}`);
    await socket.waitForConnection();
    await selectMetricsSession(testPage, local, "standalone", "metrics-execution-local");
    socket.mark("local task selected");
    await socket.publish("local-host-selection", makeHostMetrics());
    const status = testPage.getByTestId("app-status-metrics");
    await expect(
      testPage.getByTestId("app-status-metrics").getByLabel("Host metrics"),
    ).toBeVisible();
    await expect(status.getByLabel("CPU 42%")).toBeVisible();
    await expect(status.getByLabel("Memory 64%")).toBeVisible();
    socket.mark("host values visible");
    await testPage.screenshot({
      animations: "disabled",
      path: testInfo.outputPath("remote-03-desktop-host.png"),
    });

    socket.setRemoteRuntime(remote.sessionId, originalExecutionId);
    await testPage.goto(`/t/${remote.taskId}`);
    await expect(testPage.getByTestId("chat-input-area")).toBeVisible();
    await selectMetricsSession(testPage, remote, "sprites", originalExecutionId);
    socket.mark("remote task selected before first sample");
    const remoteBadge = status.getByTestId("remote-metrics-source");
    await expect(remoteBadge).toBeVisible();
    await expect(remoteBadge).toHaveAttribute("aria-label", "Remote environment metrics");
    await expect(status.getByLabel("CPU -")).toBeVisible();
    await expect(status.getByLabel("CPU 42%")).toHaveCount(0);
    socket.mark("remote placeholders visible without host fallback");
    await testPage.screenshot({
      animations: "disabled",
      path: testInfo.outputPath("remote-03-desktop-waiting.png"),
    });

    const fullMachine = {
      processor_model: "Controlled AMD EPYC",
      cpu_family: "Family 25",
      architecture: "x86_64",
      operating_system: "Controlled Linux 1.0",
      logical_cpu_count: 8,
      cpu_quota_equivalents: 3.5,
    };
    let remoteSample = makeRemoteMetrics(remote, originalExecutionId, {
      cpu: 0,
    });
    remoteEnvironment.remoteMetrics = scopedRemoteSnapshot(
      remote,
      originalExecutionId,
      remoteSample,
      fullMachine,
    );
    await socket.publish("remote-selected-session", remoteSample);
    await expect(status.getByLabel("CPU 0%")).toBeVisible();
    await expect(status.getByLabel("Memory 58%")).toBeVisible();
    await expect(status.getByLabel("Disk 5%")).toBeVisible();
    await expect(status.getByLabel("Host metrics")).toHaveCount(0);
    await expect(status.getByText("Controlled remote fixture")).toHaveCount(0);
    socket.mark("selected remote zero and memory values visible");
    await testPage.screenshot({
      animations: "disabled",
      path: testInfo.outputPath("remote-03-desktop-remote-values.png"),
    });

    await testPage.setViewportSize({ width: 960, height: 900 });
    await expect.poll(() => testPage.evaluate(() => window.innerWidth)).toBe(960);
    await expect(status.getByLabel("CPU 0%")).toBeVisible();
    await expect(status.getByLabel("Memory 58%")).toBeVisible();
    await expect(status.getByLabel("Disk 5%")).toHaveCount(0);
    socket.mark("compact desktop bar preserves CPU and memory while the panel retains disk");
    await testPage.screenshot({
      animations: "disabled",
      path: testInfo.outputPath("remote-03-desktop-compact.png"),
    });
    await testPage.setViewportSize({ width: 1440, height: 900 });
    await expect(status.getByLabel("Disk 5%")).toBeVisible();

    const executorButton = testPage.getByTestId("executor-settings-button");
    await executorButton.click();
    const disclosure = testPage.getByTestId("executor-settings-popover");
    await expect(disclosure).toBeVisible();
    const resourceMetrics = disclosure.getByTestId("remote-resource-metrics");
    await expect(
      resourceMetrics.getByTestId("remote-resource-usage").getByText("CPU", { exact: true }),
    ).toBeVisible();
    await expect(resourceMetrics.getByText(/9\.1.+15\.6/)).toBeVisible();
    await expect(resourceMetrics.getByText(/4\.7.+98/)).toBeVisible();
    const machine = disclosure.getByTestId("remote-machine-specifications");
    await expect(machine).toContainText("Controlled AMD EPYC");
    await expect(machine).toContainText("Family 25");
    await expect(machine).toContainText("x86_64");
    await expect(machine).toContainText("Controlled Linux 1.0");
    await expect(machine).toContainText("8 logical CPUs");
    await expect(machine).toContainText("3.5 CPU equivalents");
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
    socket.mark("expanded environment shows continuity, usage, then machine facts");

    await dwell(
      testPage,
      1_700,
      "clock-separation",
      "a later remote sample must have a distinct timestamp while the disclosure stays open",
    );
    for (const cpu of [31, 32, 33]) {
      remoteSample = makeRemoteMetrics(remote, originalExecutionId, { cpu });
      remoteEnvironment.remoteMetrics = scopedRemoteSnapshot(
        remote,
        originalExecutionId,
        remoteSample,
        fullMachine,
      );
      await socket.publish(`same-execution-cpu-${cpu}`, remoteSample);
      await expect(status.getByLabel(`CPU ${cpu}%`)).toBeVisible();
      await expect(machine).toContainText("Controlled AMD EPYC");
      socket.mark(`same execution fresh CPU ${cpu}% remains visible while details are open`);
      if (cpu !== 33) {
        await dwell(
          testPage,
          1_700,
          "clock-separation",
          "successive remote metrics ticks need distinct timestamps without closing details",
        );
      }
    }
    await testPage.screenshot({
      animations: "disabled",
      path: testInfo.outputPath("remote-03-desktop-machine-specs.png"),
    });

    await executorButton.click();
    await expect(disclosure).toBeHidden();
    await testPage.setViewportSize({ width: 720, height: 450 });
    await expect.poll(() => testPage.evaluate(() => window.innerWidth)).toBe(720);
    socket.mark("200% zoom-equivalent viewport simulation at half CSS width");
    const zoomButton = testPage.locator('[data-testid="executor-settings-button"]:visible');
    await expect(zoomButton).toHaveCount(1);
    await zoomButton.click();
    const zoomDisclosure = testPage.getByTestId("executor-settings-popover");
    await expect(zoomDisclosure).toBeVisible();
    const zoomMachine = zoomDisclosure.getByTestId("remote-machine-specifications");
    await expect(zoomMachine).toContainText("Controlled AMD EPYC");
    await zoomMachine.scrollIntoViewIfNeeded();
    await expect(zoomMachine).toBeInViewport({ ratio: 1 });
    await assertNoDocumentHorizontalOverflow(testPage);
    await testPage.screenshot({
      animations: "disabled",
      path: testInfo.outputPath("remote-03-desktop-200-percent-viewport-simulation-machine.png"),
    });
    const zoomReset = zoomDisclosure.getByTestId("executor-settings-reset");
    await zoomReset.scrollIntoViewIfNeeded();
    await expect(zoomReset).toBeInViewport({ ratio: 1 });
    await assertNoDocumentHorizontalOverflow(testPage);
    socket.mark("reset remains reachable in the 200% zoom-equivalent viewport simulation");
    await testPage.screenshot({
      animations: "disabled",
      path: testInfo.outputPath("remote-03-desktop-200-percent-viewport-simulation-reset.png"),
    });
    await zoomButton.click();
    await expect(zoomDisclosure).toBeHidden();
    await testPage.setViewportSize({ width: 1440, height: 900 });

    await testPage.mouse.move(0, 0);
    await expect(disclosure).toBeHidden();
    await executorButton.focus();
    await expect(executorButton).toBeFocused();
    await testPage.keyboard.press("Enter");
    await expect(disclosure).toBeVisible();
    socket.mark("keyboard opened the environment disclosure from its visible opener");

    socket.mark("waiting for remote readings to expire after two intervals");
    await expect(status.getByLabel("CPU -")).toBeVisible({ timeout: 15_000 });
    await expect(machine).toHaveCount(0);
    await testPage.keyboard.press("Escape");
    await expect(disclosure).toBeHidden();
    await status.getByLabel("CPU -").click();
    await expect(testPage.getByTestId("machine-metrics-popover")).toContainText(
      "This sample expired. Waiting for a fresh reading.",
    );
    socket.mark("two-interval-old remote readings are hidden and explained");
    await testPage.screenshot({
      animations: "disabled",
      path: testInfo.outputPath("remote-03-desktop-stale.png"),
    });
    remoteSample = makeRemoteMetrics(remote, originalExecutionId, { cpu: 0 });
    remoteEnvironment.remoteMetrics = scopedRemoteSnapshot(
      remote,
      originalExecutionId,
      remoteSample,
      fullMachine,
    );
    await socket.publish("fresh-zero-restored-after-stale", remoteSample);
    await expect(status.getByLabel("CPU 0%")).toBeVisible();
    socket.mark("fresh valid zero restores after stale state");
    await testPage.screenshot({
      animations: "disabled",
      path: testInfo.outputPath("remote-03-desktop-fresh-zero-restored.png"),
    });

    const replacementExecutionId = "metrics-execution-replacement";
    await selectMetricsSession(testPage, remote, "sprites", replacementExecutionId);
    socket.mark("replacement execution selected");
    await socket.publish("old-execution-after-replacement", remoteSample);
    await expect(status.getByLabel("CPU -")).toBeVisible();
    await expect(status.getByLabel("CPU 0%")).toHaveCount(0);
    await expect(machine).toHaveCount(0);
    socket.mark("old execution metrics and machine facts rejected");
    await testPage.screenshot({
      animations: "disabled",
      path: testInfo.outputPath("remote-03-desktop-replacement-waiting.png"),
    });

    remoteEnvironment.executionId = replacementExecutionId;
    remoteSample = makeRemoteMetrics(remote, replacementExecutionId, {
      cpu: 0,
    });
    remoteEnvironment.remoteMetrics = scopedRemoteSnapshot(
      remote,
      replacementExecutionId,
      remoteSample,
      undefined,
    );
    await socket.publish("replacement-execution-zero", remoteSample);
    await expect(status.getByLabel("CPU 0%")).toBeVisible();
    await expect(machine).toHaveCount(0);
    socket.mark("legacy replacement sample restores zero without unavailable machine facts");
    await testPage.screenshot({
      animations: "disabled",
      path: testInfo.outputPath("remote-03-desktop-legacy-machine.png"),
    });

    const duplicateSample = makeRemoteMetrics(remote, replacementExecutionId, {
      duplicate: true,
    });
    await socket.publish("duplicate-source", duplicateSample);
    await expect(status.getByLabel("CPU -")).toBeVisible();
    await status.getByLabel("CPU -").click();
    await expect(testPage.getByTestId("machine-metrics-popover")).toContainText(
      "Several matching samples were received, so readings are hidden.",
    );
    socket.mark("duplicate selected source is hidden");
    await testPage.screenshot({
      animations: "disabled",
      path: testInfo.outputPath("remote-03-desktop-ambiguous.png"),
    });

    const disabledSample = makeRemoteMetrics(remote, replacementExecutionId, {
      collectExecution: false,
    });
    await socket.publish("collection-disabled", disabledSample);
    await expect(status.getByLabel("CPU -")).toBeVisible();
    await status.getByLabel("CPU -").click();
    await expect(testPage.getByTestId("machine-metrics-popover")).toContainText(
      "Remote metrics collection is turned off in Appearance settings.",
    );
    socket.mark("collection-disabled remote placeholder is explained");
    await testPage.screenshot({
      animations: "disabled",
      path: testInfo.outputPath("remote-03-desktop-collection-disabled.png"),
    });

    await testPage.setViewportSize({ width: 900, height: 450 });
    await expect.poll(() => testPage.evaluate(() => window.innerWidth)).toBe(900);
    await executorButton.click();
    await expect(disclosure).toBeVisible();
    const reset = disclosure.getByTestId("executor-settings-reset");
    await reset.scrollIntoViewIfNeeded();
    await expect(reset).toBeVisible();
    await assertNoDocumentHorizontalOverflow(testPage);
    socket.mark("narrow viewport keeps reset reachable without horizontal overflow");
    await testPage.screenshot({
      animations: "disabled",
      path: testInfo.outputPath("remote-03-desktop-narrow-panel.png"),
    });

    await withNativeBrowserZoom(
      backend.frontendUrl,
      String(backend.port),
      2,
      testInfo,
      async (zoomPage, captureNativeScreenshot) => {
        const zoomEnvironment: RemoteEnvironmentFixture = {
          ...remote,
          executionId: originalExecutionId,
          remoteMetrics: null,
        };
        await installMetricsDomTrace(zoomPage);
        const zoomSocket = await installControlledMetricsSocket(zoomPage);
        await installRemoteEnvironmentResponse(zoomPage, zoomEnvironment, (response) => {
          zoomSocket.events.push({
            at: new Date().toISOString(),
            type: "scoped-environment-response",
            label: "native zoom scoped environment fixture",
            scopeIdentity: {
              taskId: zoomEnvironment.taskId,
              sessionId: zoomEnvironment.sessionId,
              executionId: response.remote_metrics?.agent_execution_id,
            },
            scopedMachineFacts: Boolean(response.remote_metrics?.source.machine),
          });
        });
        await installRemoteSessionStateResponse(zoomPage, zoomEnvironment, originalExecutionId);
        zoomSocket.setRemoteRuntime(remote.sessionId, originalExecutionId);
        await zoomPage.goto(`/t/${remote.taskId}`);
        await zoomSocket.waitForConnection();
        await selectMetricsSession(zoomPage, remote, "sprites", originalExecutionId);
        const zoomMetrics = makeRemoteMetrics(remote, originalExecutionId, { cpu: 0 });
        zoomEnvironment.remoteMetrics = scopedRemoteSnapshot(
          remote,
          originalExecutionId,
          zoomMetrics,
          fullMachine,
        );
        await zoomSocket.publish("native-browser-zoom-remote-sample", zoomMetrics);
        await expect
          .poll(() => zoomPage.evaluate(() => window.innerWidth))
          .toBeLessThanOrEqual(768);

        const opener = zoomPage.getByTestId("executor-settings-button");
        await expect(opener).toBeVisible();
        await opener.click();
        const disclosure = zoomPage.getByTestId("executor-settings-popover");
        await expect(disclosure).toBeVisible();
        await expect(disclosure).toHaveAttribute("data-state", "open");
        const resourceMetrics = disclosure.getByTestId("remote-resource-metrics");
        const cpu = resourceMetrics.getByLabel("CPU 0%");
        const memory = resourceMetrics.getByLabel("Memory 58%");
        const disk = resourceMetrics.getByLabel("Disk 5%");
        await expect(cpu).toBeVisible();
        await expect(memory).toBeVisible();
        await expect(disk).toBeVisible();
        const machine = disclosure.getByTestId("remote-machine-specifications");
        await expect(machine).toContainText("Controlled AMD EPYC");
        await resourceMetrics.getByTestId("remote-resource-usage").scrollIntoViewIfNeeded();
        await cpu.hover();
        await expect(disclosure).toHaveAttribute("data-state", "open");
        await expect(cpu).toBeInViewport({ ratio: 1 });
        await expect(memory).toBeInViewport({ ratio: 1 });
        await expect(disk).toBeInViewport({ ratio: 1 });
        await captureNativeScreenshot(
          testInfo.outputPath("remote-03-desktop-native-200-percent-resource-use-cdp-capture.png"),
        );
        await machine.scrollIntoViewIfNeeded();
        await machine.hover();
        await expect(disclosure).toBeVisible();
        await expect(disclosure).toHaveAttribute("data-state", "open");
        await expect(machine).toBeVisible();
        await expect(machine).toBeInViewport({ ratio: 1 });
        await assertNoDocumentHorizontalOverflow(zoomPage);
        await captureNativeScreenshot(
          testInfo.outputPath("remote-03-desktop-native-200-percent-machine-cdp-capture.png"),
        );
        const reset = disclosure.getByTestId("executor-settings-reset");
        await reset.scrollIntoViewIfNeeded();
        await reset.hover();
        await expect(disclosure).toBeVisible();
        await expect(disclosure).toHaveAttribute("data-state", "open");
        await expect(reset).toBeVisible();
        await expect(reset).toBeInViewport({ ratio: 1 });
        await assertNoDocumentHorizontalOverflow(zoomPage);
        await disclosure.hover({ position: { x: 20, y: 24 } });
        await expect(disclosure).toHaveAttribute("data-state", "open");
        zoomSocket.mark("machine facts and reset are reachable at native 200% browser zoom");
        await captureNativeScreenshot(
          testInfo.outputPath("remote-03-desktop-native-200-percent-reset-cdp-capture.png"),
        );
        const scopedFacts = zoomSocket.events.filter(
          (event) => event.type === "scoped-environment-response" && event.scopedMachineFacts,
        );
        expect(scopedFacts.length).toBeGreaterThan(0);
        expect(
          scopedFacts.every(
            (event) =>
              event.scopeIdentity?.taskId === remote.taskId &&
              event.scopeIdentity.sessionId === remote.sessionId &&
              event.scopeIdentity.executionId === originalExecutionId,
          ),
        ).toBe(true);
        const dom = await readMetricsDomTrace(zoomPage);
        await writeFile(
          testInfo.outputPath("remote-03-desktop-native-browser-zoom-events.json"),
          JSON.stringify({ socket: zoomSocket.events, dom }, null, 2),
        );
      },
    );

    const partialRemote = await createMetricsTask(
      apiClient,
      seedData,
      "Remote metrics partial machine fixture",
    );
    const partialExecutionId = "metrics-execution-partial-machine";
    const partialMachine = {
      processor_model: "Controlled AMD EPYC partial",
      architecture: "x86_64",
      operating_system: "Controlled Linux 1.0",
      logical_cpu_count: 8,
    };
    const partialEnvironment: RemoteEnvironmentFixture = {
      ...partialRemote,
      executionId: partialExecutionId,
      remoteMetrics: null,
    };
    await installRemoteEnvironmentResponse(testPage, partialEnvironment);
    await installRemoteSessionStateResponse(testPage, partialEnvironment, partialExecutionId);
    socket.setRemoteRuntime(partialRemote.sessionId, partialExecutionId);
    await testPage.goto(`/t/${partialRemote.taskId}`);
    await socket.waitForConnection();
    await selectMetricsSession(testPage, partialRemote, "sprites", partialExecutionId);
    // Build the sample immediately before publishing it. Navigation and session
    // selection can outlast two metrics intervals under CI load, which would
    // make an earlier timestamp stale before the UI ever sees it.
    const partialSample = makeRemoteMetrics(partialRemote, partialExecutionId, { cpu: 0 });
    partialEnvironment.remoteMetrics = scopedRemoteSnapshot(
      partialRemote,
      partialExecutionId,
      partialSample,
      partialMachine,
    );
    await socket.publish("desktop-partial-machine-selected", partialSample);
    await expect(status.getByLabel("CPU 0%")).toBeVisible();
    const partialButton = testPage.getByTestId("executor-settings-button");
    await partialButton.click();
    const partialDisclosure = testPage.getByTestId("executor-settings-popover");
    await expect(partialDisclosure).toBeVisible();
    const partialResourceMetrics = partialDisclosure.getByTestId("remote-resource-metrics");
    await expect(partialResourceMetrics.getByLabel("CPU 0%")).toBeVisible();
    await expect(partialResourceMetrics.getByLabel("Memory 58%")).toBeVisible();
    const partialMachineFacts = partialResourceMetrics.getByTestId("remote-machine-specifications");
    await expect(partialMachineFacts).toContainText("Controlled AMD EPYC partial");
    await expect(partialMachineFacts).toContainText("x86_64");
    await expect(partialMachineFacts.getByText("Family 25")).toHaveCount(0);
    await expect(partialMachineFacts.getByText("8 logical CPUs")).toBeVisible();
    await expect(partialMachineFacts.getByText(/CPU equivalents/)).toHaveCount(0);
    await partialMachineFacts.scrollIntoViewIfNeeded();
    await expect(partialMachineFacts).toBeInViewport({ ratio: 1 });
    await assertNoDocumentHorizontalOverflow(testPage);
    socket.mark("partial desktop machine facts preserve valid readings");
    await testPage.screenshot({
      animations: "disabled",
      path: testInfo.outputPath("remote-03-desktop-partial-machine.png"),
    });

    await testPage.goto(`/t/${local.taskId}`);
    await selectMetricsSession(testPage, local, "standalone", "metrics-execution-local");
    socket.mark("local task selected after remote states");
    await socket.publish("restore-local-host", makeHostMetrics());
    await expect(status.getByLabel("Host metrics")).toBeVisible();
    await expect(status.getByLabel("CPU 42%")).toBeVisible();
    socket.mark("host readings restored on local task");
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
          event.scopeIdentity.executionId === originalExecutionId,
      ),
    ).toBe(true);
    const domTrace = await readMetricsDomTrace(testPage);
    const remoteWindowStart = socket.events.find(
      (event) =>
        event.type === "ui-transition" &&
        event.label === "remote placeholders visible without host fallback",
    )?.at;
    const remoteWindowEnd = socket.events.find(
      (event) => event.type === "snapshot" && event.label === "remote-selected-session",
    )?.at;
    expect(remoteWindowStart).toBeTruthy();
    expect(remoteWindowEnd).toBeTruthy();
    expect(
      domTrace.some(
        (event) =>
          event.surface === "app-status-metrics" &&
          event.at >= remoteWindowStart! &&
          event.at <= remoteWindowEnd! &&
          event.labels.includes("CPU 42%"),
      ),
    ).toBe(false);
    const replacementStart = socket.events.find(
      (event) => event.type === "ui-transition" && event.label === "replacement execution selected",
    )?.at;
    const replacementRejectedAt = socket.events.find(
      (event) =>
        event.type === "ui-transition" &&
        event.label === "old execution metrics and machine facts rejected",
    )?.at;
    expect(replacementStart).toBeTruthy();
    expect(replacementRejectedAt).toBeTruthy();
    expect(
      domTrace.some(
        (event) =>
          event.at >= replacementStart! &&
          event.at <= replacementRejectedAt! &&
          (event.surface === "app-status-metrics"
            ? event.labels.includes("CPU 0%")
            : event.surface === "remote-resource-metrics" &&
              event.text.includes("Controlled AMD EPYC")),
      ),
    ).toBe(false);
    const trace = Buffer.from(JSON.stringify({ socket: socket.events, dom: domTrace }, null, 2));
    await writeFile(testInfo.outputPath("remote-03-desktop-events.json"), trace);
    await testInfo.attach("remote-03-desktop-events.json", {
      body: trace,
      contentType: "application/json",
    });
  });
});
