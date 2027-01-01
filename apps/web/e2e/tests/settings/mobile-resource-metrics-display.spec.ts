import { expect, test } from "../../fixtures/test-base";
import { waitForFiniteAnimations } from "../../helpers/animations";
import {
  assertNoDocumentHorizontalOverflow,
  assertNoElementHorizontalOverflow,
  requireBox,
} from "../../helpers/layout-assertions";
import {
  captureAppStatusBarSettings,
  restoreAppStatusBarSettings,
  setAppStatusBarEnabled,
  type AppStatusBarSettingsBaseline,
} from "../../helpers/app-status-bar-settings";
import {
  metricsUnavailableWasRendered,
  observeMetricsUnavailable,
} from "./metrics-loading-observer";
import type { SystemMetricId, SystemMetricsGlobalSettings } from "@/lib/types/system";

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

const ALL_HOST_METRICS = [
  "cpu_percent",
  "memory_percent",
  "disk_percent",
  "cpu_temp",
  "io_load",
] satisfies SystemMetricId[];

test.describe("Mobile resource metrics display", () => {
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
    const globalMetricsResponse = await apiClient.rawRequest(
      "GET",
      "/api/v1/system/metrics/settings",
    );
    expect(globalMetricsResponse.ok).toBe(true);
    const globalMetrics = (await globalMetricsResponse.json()) as {
      settings: SystemMetricsGlobalSettings;
    };
    globalMetricsBaseline = globalMetrics.settings;
    await setAppStatusBarEnabled(apiClient, true);
  });

  test.afterEach(async ({ apiClient }) => {
    await apiClient.rawRequest("PATCH", "/api/v1/user/settings", {
      system_metrics_display: resolvedDisplay(baseline),
    });
    const globalMetricsRestore = await apiClient.rawRequest(
      "PATCH",
      "/api/v1/system/metrics/settings",
      globalMetricsBaseline,
    );
    expect(globalMetricsRestore.ok).toBe(true);
    await restoreAppStatusBarSettings(apiClient, statusBarBaseline);
  });

  test("aligns all enabled metrics inside the Status drawer", async ({ testPage, apiClient }) => {
    const globalMetricsUpdate = await apiClient.rawRequest(
      "PATCH",
      "/api/v1/system/metrics/settings",
      { ...globalMetricsBaseline, metrics: ALL_HOST_METRICS },
    );
    expect(globalMetricsUpdate.ok).toBe(true);
    const displayUpdate = await apiClient.rawRequest("PATCH", "/api/v1/user/settings", {
      system_metrics_display: { show_in_topbar: true, simplified: false },
    });
    expect(displayUpdate.ok).toBe(true);

    await testPage.goto("/");
    await testPage.getByTestId("app-nav-trigger").tap();
    await testPage.getByTestId("mobile-home-status-button").tap();

    const drawer = testPage.getByTestId("app-status-drawer");
    const metrics = drawer.getByTestId("app-status-metrics");
    await expect(metrics.getByLabel(/^CPU (?!temperature)/)).toBeVisible();
    await waitForFiniteAnimations(testPage.getByRole("dialog", { name: "Status", exact: true }));
    const geometry = await metrics.evaluate((element) => {
      const indicators = Array.from(
        element.querySelectorAll<HTMLElement>('span[aria-label]:not([aria-label="Host metrics"])'),
      );
      const values = indicators[0]?.parentElement;
      const valuesRect = values?.getBoundingClientRect();
      const indicatorRects = indicators.map((indicator) => indicator.getBoundingClientRect());
      const rowTops: number[] = [];
      for (const rect of indicatorRects) {
        if (!rowTops.some((top) => Math.abs(top - rect.top) <= 1)) rowTops.push(rect.top);
      }
      const firstRowTop = rowTops[0];
      return {
        count: indicators.length,
        firstRowCount: indicatorRects.filter(
          (rect) => firstRowTop !== undefined && Math.abs(rect.top - firstRowTop) <= 1,
        ).length,
        rowCount: rowTops.length,
        valuesClientWidth: values?.clientWidth ?? 0,
        valuesScrollWidth: values?.scrollWidth ?? 0,
        contained:
          valuesRect !== undefined &&
          indicatorRects.every(
            (rect) => rect.left >= valuesRect.left - 1 && rect.right <= valuesRect.right + 1,
          ),
      };
    });

    expect(geometry.rowCount).toBe(2);
    expect(geometry.firstRowCount).toBe(3);
    expect(geometry.count).toBe(5);
    expect(geometry.contained).toBe(true);
    expect(geometry.valuesScrollWidth).toBeLessThanOrEqual(geometry.valuesClientWidth + 1);
    for (const label of ["CPU", "Memory", "Disk", "CPU temperature", "System load (1 min)"]) {
      const reading = metrics.getByText(label, { exact: true });
      await reading.scrollIntoViewIfNeeded();
      await expect(reading).toBeInViewport();
    }
    expect(await drawer.locator("[class*='overflow-y-auto']").count()).toBe(1);
    expect(await testPage.evaluate(() => document.documentElement.scrollWidth)).toBe(
      await testPage.evaluate(() => document.documentElement.clientWidth),
    );
  });

  test("groups the default readings in one compact card in the phone menu", async ({
    testPage,
    apiClient,
    prCapture,
  }) => {
    await setAppStatusBarEnabled(apiClient, false);
    const globalUpdate = await apiClient.rawRequest("PATCH", "/api/v1/system/metrics/settings", {
      ...globalMetricsBaseline,
      metrics: ALL_HOST_METRICS.slice(0, 3),
    });
    expect(globalUpdate.ok).toBe(true);
    const displayUpdate = await apiClient.rawRequest("PATCH", "/api/v1/user/settings", {
      system_metrics_display: { show_in_topbar: true, simplified: false },
    });
    expect(displayUpdate.ok).toBe(true);
    await testPage.emulateMedia({ colorScheme: "dark" });
    await testPage.goto("/");

    for (const width of [393, 320, 767]) {
      await testPage.setViewportSize({ width, height: 851 });
      await expect.poll(() => testPage.evaluate(() => window.innerWidth)).toBe(width);
      const trigger = testPage.getByTestId("app-nav-trigger");
      await trigger.tap();
      const menu = testPage.getByTestId("app-nav-sheet");
      const metrics = menu.getByTestId("app-status-metrics");
      await expect(metrics.getByLabel(/^CPU /)).toBeVisible();
      await metrics.scrollIntoViewIfNeeded();
      await waitForFiniteAnimations(menu);
      const heading = await requireBox(metrics.getByRole("heading"), "metrics heading");
      const host = await requireBox(metrics.getByLabel("Host metrics"), "host badge");
      expect(
        Math.abs(heading.y + heading.height / 2 - host.y - host.height / 2),
      ).toBeLessThanOrEqual(1);
      for (const label of ["CPU", "Memory", "Disk"]) {
        await expect(metrics.getByText(label, { exact: true })).toBeVisible();
        const reading = metrics.getByLabel(new RegExp(`^${label} `));
        await assertNoElementHorizontalOverflow(reading, label);
      }
      const boxes = await metrics.evaluate((element) => {
        const labels = ["CPU", "Memory", "Disk"];
        return labels.map((label) => {
          const reading = Array.from(
            element.querySelectorAll<HTMLElement>("span[aria-label]"),
          ).filter((candidate) => {
            const ariaLabel = candidate.getAttribute("aria-label") ?? "";
            return label === "CPU"
              ? ariaLabel.startsWith("CPU ") && !ariaLabel.startsWith("CPU temperature ")
              : ariaLabel.startsWith(`${label} `);
          })[0];
          if (!reading) throw new Error(`Missing ${label} metric`);
          const { x, y, width, height } = reading.getBoundingClientRect();
          return { label, x, y, width, height };
        });
      });
      for (const box of boxes) {
        expect(box.y, `${box.label} y at ${width}px`).toBeCloseTo(boxes[0].y, 0);
        expect(box.width, `${box.label} width at ${width}px`).toBeCloseTo(boxes[0].width, 0);
        expect(box.height, `${box.label} height at ${width}px`).toBeGreaterThanOrEqual(44);
      }
      await assertNoElementHorizontalOverflow(metrics);
      await assertNoDocumentHorizontalOverflow(testPage);
      await expect(menu.locator("nav.overflow-y-auto")).toHaveCount(1);
      if (width === 393) {
        if (prCapture.capturing) await expect(testPage.getByTestId("toast-message")).toHaveCount(0);
        await prCapture.screenshot("system-metrics-menu-mobile", {
          caption: "CPU, memory, and disk grouped in the phone menu's built-in System metrics card",
        });
      }
      await testPage.keyboard.press("Escape");
      await expect(menu).toBeHidden();
      await expect(trigger).toBeFocused();
    }
    await testPage.setViewportSize({ width: 768, height: 851 });
    await expect(testPage.getByTestId("app-nav-trigger")).toBeHidden();
    const metrics = testPage.getByTestId("app-status-metrics");
    await expect(metrics.getByLabel(/^CPU /)).toBeVisible();
    await expect(metrics).toHaveCSS("display", "flex");
    await expect(metrics.getByRole("heading")).toHaveCount(0);
    await assertNoDocumentHorizontalOverflow(testPage);
  });

  // @covers AC-PLATFORM-RESOURCES-003.5, AC-PLATFORM-RESOURCES-003.7
  test("saves the Numbers preset and renders its icons and percentages in the Status drawer", async ({
    testPage,
    prCapture,
  }) => {
    await testPage.goto("/settings");
    await testPage.getByTestId("settings-index").getByRole("link", { name: "Appearance" }).click();

    const showUsage = testPage.getByRole("switch", { name: "Show this computer's usage" });
    await expect(showUsage).toBeVisible();
    await showUsage.scrollIntoViewIfNeeded();
    await expect(showUsage).toBeInViewport();
    if ((await showUsage.getAttribute("aria-checked")) !== "true") await showUsage.tap();
    const numbers = testPage.getByRole("radio", { name: "Numbers" });
    await expect(numbers).toBeVisible();
    await numbers.scrollIntoViewIfNeeded();
    await expect(numbers).toBeInViewport();
    if (prCapture.capturing) {
      await prCapture.screenshot("appearance-resource-metrics-options-mobile", {
        caption: "Appearance presets and live samples remain readable on phone",
      });
    }
    await numbers.tap();
    await expect(numbers).toHaveAttribute("aria-checked", "true");

    const floatingSave = testPage.getByTestId("settings-floating-save");
    await floatingSave.getByRole("button", { name: "Save changes" }).click();
    await expect(floatingSave).not.toBeVisible();
    await testPage.reload();
    await expect(testPage.getByRole("radio", { name: "Numbers" })).toHaveAttribute(
      "aria-checked",
      "true",
    );

    await observeMetricsUnavailable(testPage);
    await testPage.goto("/");
    await testPage.getByTestId("app-nav-trigger").click();
    await testPage.getByTestId("mobile-home-status-button").click();

    const drawer = testPage.getByTestId("app-status-drawer");
    const metrics = drawer.getByTestId("app-status-metrics");
    await expect(metrics.getByLabel(/^CPU /)).toBeVisible();
    expect(await metricsUnavailableWasRendered(testPage)).toBe(false);
    await expect(metrics.getByLabel("Host metrics")).toBeVisible();
    await expect(metrics.getByTestId("system-metric-meter")).toHaveCount(0);
    expect(await metrics.innerText()).toContain("%");

    const metricsRow = drawer.locator('[data-status-item-id="builtin:metrics"]');
    const metricsRowHandle = await metricsRow.elementHandle();
    if (!metricsRowHandle) throw new Error("Status drawer metrics row unavailable");
    const geometry = await drawer.evaluate((element, row) => {
      const drawerRect = element.getBoundingClientRect();
      const rowRect = row.getBoundingClientRect();
      return {
        drawerBottom: drawerRect.bottom,
        drawerTop: drawerRect.top,
        rowHeight: rowRect.height,
      };
    }, metricsRowHandle);
    expect(geometry.rowHeight).toBeGreaterThanOrEqual(44);
    expect(geometry.drawerTop).toBeGreaterThanOrEqual(0);
    const dialog = testPage.getByRole("dialog", { name: "Status" });
    await expect(dialog).toHaveAttribute("data-state", "open");
    const viewportHeight = await testPage.evaluate(() => window.innerHeight);
    await expect
      .poll(() => dialog.evaluate((element) => element.getBoundingClientRect().bottom))
      .toBeLessThanOrEqual(viewportHeight);
    expect(await drawer.locator("[class*='overflow-y-auto']").count()).toBe(1);
    expect(await testPage.evaluate(() => document.documentElement.scrollWidth)).toBe(
      await testPage.evaluate(() => document.documentElement.clientWidth),
    );
  });

  // @covers AC-PLATFORM-RESOURCES-003.5
  test("hides percentages in the Status drawer when values is off but keeps ringless readings", async ({
    testPage,
    apiClient,
  }) => {
    const globalUpdate = await apiClient.rawRequest("PATCH", "/api/v1/system/metrics/settings", {
      ...globalMetricsBaseline,
      metrics: ALL_HOST_METRICS,
    });
    expect(globalUpdate.ok).toBe(true);
    const displayUpdate = await apiClient.rawRequest("PATCH", "/api/v1/user/settings", {
      system_metrics_display: {
        show_in_topbar: true,
        simplified: false,
        indicator: "labels",
        rings: true,
        values: false,
      },
    });
    expect(displayUpdate.ok).toBe(true);

    await testPage.goto("/");
    await testPage.getByTestId("app-nav-trigger").tap();
    await testPage.getByTestId("mobile-home-status-button").tap();
    const drawer = testPage.getByTestId("app-status-drawer");
    const metrics = drawer.getByTestId("app-status-metrics");
    await expect(metrics.getByLabel(/^CPU (?!temperature)/)).toBeVisible();
    await expect(metrics.getByTestId("system-metric-meter")).toHaveCount(3);
    expect(await metrics.innerText()).not.toContain("%");
    await expect(metrics.getByText("CPU temperature", { exact: true })).toBeVisible();
    await expect(metrics.getByLabel(/^CPU temperature \S/)).toBeVisible();
    await expect(metrics.getByText("System load (1 min)", { exact: true })).toBeVisible();
    await expect(metrics.getByLabel(/^System load \(1 min\) \S/)).toBeVisible();
    await assertNoDocumentHorizontalOverflow(testPage);
  });
});
