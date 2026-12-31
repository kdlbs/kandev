import { expect, test } from "../../fixtures/test-base";
import { dwell } from "../../helpers/causal-waits";
import { assertNoDocumentHorizontalOverflow, requireBox } from "../../helpers/layout-assertions";
import {
  captureAppStatusBarSettings,
  restoreAppStatusBarSettings,
  setAppStatusBarEnabled,
  type AppStatusBarSettingsBaseline,
} from "../../helpers/app-status-bar-settings";
import { metricsUnavailableWasRendered } from "./metrics-loading-observer";
import type { SystemMetricsGlobalSettings } from "@/lib/types/system";

type SystemMetricsDisplay = {
  show_in_topbar?: boolean;
  simplified?: boolean;
  values?: boolean;
  indicator?: "labels" | "icons" | "none";
  rings?: boolean;
  session_details_trigger?: "click" | "hover";
  collect_all_sessions?: boolean;
  session_visibility?: "active" | "always" | "off";
  labels?: { cpu: string; memory: string; disk: string } | null;
};

function resolvedDisplay(baseline: SystemMetricsDisplay) {
  const simplified = baseline.simplified ?? false;
  return {
    show_in_topbar: baseline.show_in_topbar ?? false,
    simplified,
    indicator: baseline.indicator ?? (simplified ? "icons" : "labels"),
    rings: baseline.rings ?? !simplified,
    values: baseline.values ?? true,
    session_details_trigger: baseline.session_details_trigger ?? "click",
    collect_all_sessions: baseline.collect_all_sessions ?? true,
    session_visibility: baseline.session_visibility ?? "active",
    labels: baseline.labels ?? { cpu: "C", memory: "M", disk: "D" },
  };
}

test.describe("Resource metrics display", () => {
  let baseline: SystemMetricsDisplay;
  let statusBarBaseline: AppStatusBarSettingsBaseline;
  let globalMetricsBaseline: SystemMetricsGlobalSettings;

  test.beforeEach(async ({ apiClient, testPage }) => {
    void testPage;
    const settings = await apiClient.getUserSettings();
    baseline = settings.settings.system_metrics_display as SystemMetricsDisplay;
    const reset = await apiClient.rawRequest("PATCH", "/api/v1/user/settings", {
      system_metrics_display: resolvedDisplay(baseline),
    });
    expect(reset.ok).toBe(true);
    statusBarBaseline = await captureAppStatusBarSettings(apiClient);
    const metricsResponse = await apiClient.rawRequest("GET", "/api/v1/system/metrics/settings");
    expect(metricsResponse.ok).toBe(true);
    globalMetricsBaseline = (
      (await metricsResponse.json()) as { settings: SystemMetricsGlobalSettings }
    ).settings;
    await setAppStatusBarEnabled(apiClient, true);
  });

  test.afterEach(async ({ apiClient }) => {
    await apiClient.rawRequest("PATCH", "/api/v1/user/settings", {
      system_metrics_display: resolvedDisplay(baseline),
    });
    const metricsRestore = await apiClient.rawRequest(
      "PATCH",
      "/api/v1/system/metrics/settings",
      globalMetricsBaseline,
    );
    expect(metricsRestore.ok).toBe(true);
    await restoreAppStatusBarSettings(apiClient, statusBarBaseline);
  });

  test("draws host CPU and memory trends from real samples", async ({ testPage, apiClient }) => {
    test.setTimeout(45_000);
    const displayUpdate = await apiClient.rawRequest("PATCH", "/api/v1/user/settings", {
      system_metrics_display: { show_in_topbar: true, simplified: false },
    });
    expect(displayUpdate.ok).toBe(true);
    const update = await apiClient.rawRequest("PATCH", "/api/v1/system/metrics/settings", {
      ...globalMetricsBaseline,
      metrics: ["cpu_percent", "memory_percent"],
      interval_seconds: 1,
    });
    expect(update.ok).toBe(true);

    await testPage.goto("/");
    const metrics = testPage.getByTestId("app-status-metrics");
    await expect(metrics.getByLabel(/^CPU /)).toBeVisible();
    await metrics.click();

    const popover = testPage.getByTestId("machine-metrics-popover");
    await expect(popover).toBeVisible();
    await expect
      .poll(
        async () => {
          const rows = await popover.locator("svg").count();
          const paths = await popover.locator("svg path").count();
          return rows >= 2 && paths >= 4;
        },
        { timeout: 15_000, intervals: [500] },
      )
      .toBe(true);
  });

  // @covers AC-PLATFORM-RESOURCES-003.6
  test("keeps machine details closed on hover when hover is off and opens them on click or keyboard", async ({
    testPage,
    apiClient,
  }) => {
    const update = await apiClient.rawRequest("PATCH", "/api/v1/user/settings", {
      system_metrics_display: {
        show_in_topbar: true,
        simplified: false,
        session_details_trigger: "click",
      },
    });
    expect(update.ok).toBe(true);
    await testPage.goto("/");
    const metrics = testPage.getByTestId("app-status-metrics");
    await expect(metrics).toBeVisible();
    const popover = testPage.getByTestId("machine-metrics-popover");
    await metrics.hover();
    await dwell(
      testPage,
      300,
      "product-timer",
      "the machine hover delay is 150 ms; verify hover stays closed in click mode",
    );
    await expect(popover).toHaveCount(0);

    await metrics.click();
    await expect(popover).toBeVisible();
    await testPage.keyboard.press("Escape");
    await expect(popover).toHaveCount(0);

    await metrics.focus();
    await testPage.keyboard.press("Enter");
    await expect(popover).toBeVisible();
  });

  test("keeps detailed desktop metrics in a compact inline status bar", async ({
    testPage,
    apiClient,
    prCapture,
  }) => {
    const update = await apiClient.rawRequest("PATCH", "/api/v1/user/settings", {
      system_metrics_display: { show_in_topbar: true, simplified: false },
    });
    expect(update.ok).toBe(true);
    await testPage.emulateMedia({ colorScheme: "dark" });
    await testPage.goto("/");
    const metrics = testPage.getByTestId("app-status-metrics");
    await expect(metrics.getByLabel(/^CPU /)).toBeVisible();
    await expect(metrics.getByRole("heading")).toHaveCount(0);
    const host = await requireBox(metrics.getByLabel("Host metrics"), "host badge");
    const cpu = await requireBox(metrics.getByLabel(/^CPU /), "CPU reading");
    expect(Math.abs(host.y + host.height / 2 - cpu.y - cpu.height / 2)).toBeLessThanOrEqual(1);
    expect((await requireBox(metrics, "desktop metrics")).height).toBeLessThanOrEqual(24);
    await assertNoDocumentHorizontalOverflow(testPage);
    if (prCapture.capturing) await expect(testPage.getByTestId("toast-message")).toHaveCount(0);
    await prCapture.screenshot("system-metrics-desktop", {
      caption: "Desktop retains the compact inline host metrics in the status bar",
    });
  });

  // @covers AC-PLATFORM-RESOURCES-003.5, AC-PLATFORM-RESOURCES-003.7
  test("saves presets and hides percentages when values is off", async ({
    testPage,
    prCapture,
  }) => {
    await testPage.goto("/settings/preferences/appearance");
    const showUsage = testPage.getByRole("switch", { name: "Show this computer's usage" });
    await expect(showUsage).toBeVisible();
    await showUsage.scrollIntoViewIfNeeded();
    await expect(showUsage).toBeInViewport();
    if ((await showUsage.getAttribute("aria-checked")) !== "true") await showUsage.click();

    const standard = testPage.getByRole("radio", { name: "Standard" });
    await expect(standard).toBeVisible();
    await expect(standard).toHaveAttribute("aria-checked", "true");
    await expect(testPage.getByTestId("meter-sample-standard")).toContainText("42%");
    await expect(testPage.getByTestId("meter-sample-minimal")).not.toContainText("%");
    await expect(testPage.getByTestId("meter-sample-numbers")).toContainText("42%");
    await expect(testPage.getByTestId("system-metrics-preview")).toHaveCount(0);

    await testPage.getByRole("radio", { name: "Minimal" }).click();
    await expect(testPage.getByRole("radio", { name: "Minimal" })).toHaveAttribute(
      "aria-checked",
      "true",
    );
    if (prCapture.capturing) {
      await prCapture.screenshot("appearance-resource-metrics-options", {
        caption: "Appearance selects presets with live samples on each row",
      });
    }

    const floatingSave = testPage.getByTestId("settings-floating-save");
    await floatingSave.getByRole("button", { name: "Save changes" }).click();
    await expect(floatingSave).not.toBeVisible();
    await testPage.reload();
    await expect(testPage.getByRole("radio", { name: "Minimal" })).toHaveAttribute(
      "aria-checked",
      "true",
    );
    await expect(
      testPage.getByRole("switch", { name: "Show this computer's usage" }),
    ).toHaveAttribute("aria-checked", "true");

    await testPage.goto("/");
    const metrics = testPage.getByTestId("app-status-metrics");
    await expect(metrics.getByLabel(/^CPU /)).toBeVisible();
    await expect(metrics.getByTestId("system-metric-meter").first()).toBeVisible();
    expect(await metrics.innerText()).not.toContain("%");
    await expect(metrics.getByLabel(/^CPU /)).toHaveAttribute("title", /^CPU \d+%/);
    expect(await metricsUnavailableWasRendered(testPage)).toBe(false);
  });

  test("saves custom meter choices and keeps saved custom letters on Standard", async ({
    testPage,
    prCapture,
  }) => {
    await testPage.goto("/settings/preferences/appearance");
    const showUsage = testPage.getByRole("switch", { name: "Show this computer's usage" });
    await showUsage.scrollIntoViewIfNeeded();
    if ((await showUsage.getAttribute("aria-checked")) !== "true") await showUsage.click();

    await testPage.getByRole("radio", { name: "Custom" }).click();
    const ring = testPage.getByRole("checkbox", { name: "Ring" });
    const percentage = testPage.getByRole("checkbox", { name: "Percentage" });
    await expect(ring).toBeVisible();
    await expect(percentage).toBeVisible();
    await expect(testPage.getByRole("radio", { name: "Letters" })).toHaveAttribute(
      "aria-checked",
      "true",
    );
    const cpuLabel = testPage.getByTestId("metric-label-cpu");
    await cpuLabel.fill("CPU");
    await testPage.getByRole("radio", { name: "Icons" }).click();
    await expect(cpuLabel).toHaveCount(0);
    await ring.click();
    await expect(ring).toHaveAttribute("data-state", "unchecked");
    await expect(percentage).toHaveAttribute("data-state", "checked");
    await percentage.click();
    await expect(percentage).toHaveAttribute("data-state", "checked");
    if (prCapture.capturing) {
      await prCapture.screenshot("appearance-resource-metrics-custom", {
        caption: "Custom expands with ring and percentage kept on",
      });
    }

    const floatingSave = testPage.getByTestId("settings-floating-save");
    await floatingSave.getByRole("button", { name: "Save changes" }).click();
    await expect(floatingSave).not.toBeVisible();
    await testPage.reload();
    await expect(testPage.getByRole("radio", { name: "Numbers" })).toHaveAttribute(
      "aria-checked",
      "true",
    );

    await testPage.goto("/");
    const metrics = testPage.getByTestId("app-status-metrics");
    await expect(metrics.getByLabel(/^CPU /)).toBeVisible();
    await expect(metrics.getByTestId("system-metric-meter")).toHaveCount(0);
    expect(await metrics.innerText()).toContain("%");

    await testPage.goto("/settings/preferences/appearance");
    await testPage.getByRole("radio", { name: "Custom" }).click();
    await testPage.getByRole("radio", { name: "Letters" }).click();
    await testPage.getByTestId("metric-label-cpu").fill("CPU");
    await testPage.getByRole("checkbox", { name: "Ring" }).click();
    await testPage.getByRole("radio", { name: "Icons" }).click();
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
    await testPage.getByRole("radio", { name: "Standard" }).click();
    await testPage
      .getByTestId("settings-floating-save")
      .getByRole("button", { name: "Save changes" })
      .click();
    await expect(testPage.getByTestId("settings-floating-save")).not.toBeVisible();
    await testPage.reload();
    await expect(testPage.getByRole("radio", { name: "Standard" })).toHaveAttribute(
      "aria-checked",
      "true",
    );
    await testPage.goto("/");
    await expect(
      testPage.getByTestId("app-status-metrics").getByText("CPU", { exact: true }),
    ).toBeVisible();
  });
});
