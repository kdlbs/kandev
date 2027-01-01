import fs from "node:fs";
import type { Page } from "@playwright/test";
import { test, expect } from "../../fixtures/test-base";
import type { StorageMaintenanceSettings } from "../../../lib/types/system";
import {
  confirmStorageReview,
  openAllDiskUsage,
  mockStorageAnalysisBarsOverview,
  mockStorageCleanupResults,
  mockStorageMaintenanceRuns,
  openStorageReview,
  openStorageRule,
  prepareStoragePersistenceDraft,
  requestStorageMaintenanceSettings,
  restoreStorageMaintenanceSettings,
  restoreStorageMaintenanceSettingsAndAdoption,
  seedDetectedGoCache,
  storageBarsSnapshot,
  storageCleanupResultJourney,
  storageMaintenanceHistoryRuns,
  storageMixedPositiveGoCacheRun,
  storageSwitchPaint,
  submitStorageReviewFor,
  storageZeroGoCacheRun,
} from "../../helpers/storage-maintenance";
import { setStoreRole } from "../../helpers/session-store";

const GIB = 1024 ** 3;

async function seedReviewableOverview(testPage: Page) {
  const overview = await mockStorageAnalysisBarsOverview(testPage);
  overview.setSnapshot(
    storageBarsSnapshot({ goCache: 84 * GIB, goCacheCleanupEligible: 84 * GIB }),
  );
}

test.describe("Mobile storage maintenance", () => {
  let baselineSettings: StorageMaintenanceSettings | null = null;

  test.beforeEach(async ({ apiClient, testPage }) => {
    await testPage.setViewportSize({ width: 390, height: 844 });
    baselineSettings = (await requestStorageMaintenanceSettings(apiClient, "GET")).settings;
  });

  test.afterEach(async ({ apiClient }) => {
    if (baselineSettings) {
      await restoreStorageMaintenanceSettings(apiClient, baselineSettings);
      baselineSettings = null;
    }
  });

  test("preset: phone preset choice saves Balanced timing only and reloads", async ({
    testPage,
    apiClient,
    prCapture,
  }) => {
    const baseline = (await requestStorageMaintenanceSettings(apiClient, "GET")).settings;
    const custom = {
      ...baseline,
      enabled: true,
      check_interval_hours: 24,
      idle_for_minutes: 17,
      workspaces: { enabled: false, dependency_cleanup_enabled: false },
      kandev_containers: { enabled: false },
      temporary_artifacts: { enabled: false },
      go_cache: { ...baseline.go_cache, enabled: false, allow_cleanup_while_busy: false },
    };
    await requestStorageMaintenanceSettings(apiClient, "PATCH", custom);
    await testPage.goto("/settings/system/storage");
    const balanced = testPage.getByTestId("storage-preset-balanced");
    const box = await balanced.boundingBox();
    expect(box).not.toBeNull();
    expect(box!.height).toBeGreaterThanOrEqual(44);
    await balanced.tap();
    await balanced.evaluate((element) => element.scrollIntoView({ block: "center" }));
    await prCapture.screenshot("mobile-storage-preset", {
      caption: "Phone Balanced preset choice keeps touch-sized presets and schedule summary",
    });
    await testPage.getByRole("button", { name: "Save changes" }).tap();
    await expect(
      testPage.getByTestId("toast-message").getByText("Storage policy saved", { exact: true }),
    ).toBeVisible();
    const saved = (await requestStorageMaintenanceSettings(apiClient, "GET")).settings;
    expect(saved).toEqual({
      ...custom,
      check_interval_hours: 1,
      idle_for_minutes: 10,
      orphan_grace_hours: 72,
      quarantine_retention_hours: 168,
    });
    await testPage.reload();
    await expect(testPage.getByTestId("storage-preset-balanced")).toHaveAttribute(
      "aria-checked",
      "true",
    );
    const customPreset = testPage.getByTestId("storage-preset-custom");
    await customPreset.scrollIntoViewIfNeeded();
    await customPreset.tap();
    await expect(customPreset).toHaveAttribute("aria-checked", "true");
    await expect(testPage.getByTestId("storage-custom-schedule")).toBeVisible();
    await expect(testPage.getByTestId("storage-check-interval")).toHaveValue("1");
    await expect(testPage.getByTestId("storage-idle-period")).toHaveValue("10");
    expect(
      await testPage.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth),
    ).toBe(true);
  });

  test("rules: phone keeps inset controls, switch tracks and long paths usable", async ({
    testPage,
    prCapture,
  }) => {
    const adopted = "/mnt/shared/toolchain/cache/go-build/with/a/long/managed/path/that/must/wrap";
    const settings = {
      enabled: false,
      check_interval_hours: 24,
      idle_for_minutes: 10,
      orphan_grace_hours: 168,
      quarantine_retention_hours: 168,
      workspaces: { enabled: true, dependency_cleanup_enabled: false },
      kandev_containers: { enabled: true },
      temporary_artifacts: { enabled: false },
      go_cache: {
        enabled: true,
        max_bytes: 60 * GIB,
        adopted_path: adopted,
        allow_cleanup_while_busy: false,
      },
      docker: {
        dedicated_daemon_acknowledged: true,
        build_cache_enabled: true,
        build_cache_keep_bytes: 10 * GIB,
        build_cache_unused_hours: 168,
        unused_images_enabled: true,
        unused_images_hours: 168,
      },
    };
    const capabilities = {
      managed_go_cache_path: adopted,
      go_cache_adoption_available: true,
      temporary_artifacts_available: true,
      docker_available: true,
      docker_host: "",
      host_global_docker_cleanup_allowed: false,
    };
    await testPage.route("**/api/v1/system/storage/settings", (route) =>
      route.fulfill({ json: { settings, capabilities } }),
    );
    await testPage.route("**/api/v1/system/storage", async (route) => {
      if (route.request().method() !== "GET") return route.continue();
      const response = await route.fetch();
      const body = await response.json();
      body.settings = settings;
      body.capabilities = capabilities;
      body.summary = {
        ...body.summary,
        go_cache: {
          path: adopted,
          size_bytes: 84 * GIB,
          cleanup_eligible_size_bytes: 84 * GIB,
          owned: true,
          enabled: true,
        },
      };
      body.analysis = { ...body.analysis, state: "ready", stale: false };
      await route.fulfill({ response, json: body });
    });
    await testPage.goto("/settings/system/storage");
    await openStorageRule(testPage, "go-cache");
    const content = testPage.getByTestId("storage-rule-go-cache-content");
    const phoneAdvancedBox = await content.getByTestId("storage-go-cache-advanced").boundingBox();
    const phoneReviewBox = await content
      .getByTestId("storage-go-cache-review-cleanup")
      .boundingBox();
    expect(phoneAdvancedBox).not.toBeNull();
    expect(phoneReviewBox).not.toBeNull();
    expect(phoneReviewBox!.y).toBeGreaterThan(phoneAdvancedBox!.y);
    await expect(testPage.getByTestId("storage-rule-go-cache-trigger")).toContainText(
      "Clean above 60 GB",
    );
    await expect(content.getByTestId("storage-go-cache-max")).toHaveValue("60");
    await expect(content.getByTestId("storage-go-cache-goal")).toContainText("45 GB");
    await expect(content.getByTestId("storage-go-cache-busy-warning")).toContainText(
      "Active builds may fail. Cache deletion is permanent.",
    );
    const inset = await content.evaluate((element) => {
      const style = window.getComputedStyle(element);
      return {
        border: Number.parseFloat(style.borderInlineStartWidth),
        padding: Number.parseFloat(style.paddingInlineStart),
      };
    });
    expect(inset.border).toBeGreaterThan(0);
    expect(inset.padding).toBeGreaterThan(0);

    const managedSwitch = content.getByTestId("storage-go-cache-enabled");
    const busy = content.getByTestId("storage-go-cache-allow-busy");
    const managedBox = await managedSwitch.boundingBox();
    const busyBox = await busy.boundingBox();
    expect(managedBox).not.toBeNull();
    expect(busyBox).not.toBeNull();
    expect(managedBox!.width).toBeGreaterThanOrEqual(44);
    expect(managedBox!.height).toBeGreaterThanOrEqual(44);
    expect(busyBox!.width).toBeGreaterThanOrEqual(44);
    expect(busyBox!.height).toBeGreaterThanOrEqual(44);
    const managedTrack = await storageSwitchPaint(managedSwitch);
    const busyTrack = await storageSwitchPaint(busy);
    expect(managedTrack.trackWidth).toBe("28px");
    expect(busyTrack.trackWidth).toBe("28px");
    expect(Number.parseFloat(managedTrack.trackHeight)).toBeCloseTo(16.6, 1);
    expect(Number.parseFloat(busyTrack.trackHeight)).toBeCloseTo(16.6, 1);
    expect(managedTrack.rootBackgroundAlpha).toBe(0);
    expect(busyTrack.rootBackgroundAlpha).toBe(0);
    await managedSwitch.tap();
    const managedOffTrack = await storageSwitchPaint(managedSwitch);
    expect(managedOffTrack.trackWidth).toBe(managedTrack.trackWidth);
    expect(managedOffTrack.trackBackground).not.toBe(managedTrack.trackBackground);
    await managedSwitch.tap();
    await busy.tap();
    const busyOnTrack = await storageSwitchPaint(busy);
    expect(busyOnTrack.trackWidth).toBe(busyTrack.trackWidth);
    expect(busyOnTrack.trackHeight).toBe(busyTrack.trackHeight);
    expect(busyOnTrack.trackBackground).not.toBe(busyTrack.trackBackground);
    await busy.tap();

    await content.getByTestId("storage-go-cache-advanced").tap();
    await expect(content.getByTestId("storage-go-cache-adopt-path")).toHaveValue(adopted);
    const maximum = content.getByTestId("storage-go-cache-max");
    await maximum.fill("0");
    await expect(maximum).toHaveAttribute("aria-invalid", "true");
    await expect(content.getByTestId("storage-go-cache-goal")).toHaveCount(0);
    await maximum.fill("20");
    await expect(content.getByTestId("storage-go-cache-goal")).toContainText("15 GB");
    await testPage.setViewportSize({ width: 320, height: 844 });
    await expect
      .poll(() =>
        testPage.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth),
      )
      .toBe(true);
    await expect
      .poll(() => content.evaluate((element) => element.scrollWidth <= element.clientWidth))
      .toBe(true);
    await testPage
      .getByTestId("storage-rule-go-cache-trigger")
      .evaluate((element) => element.scrollIntoView({ block: "start" }));
    await prCapture.screenshot("mobile-storage-rule-long-path-320", {
      caption: "Phone Go cache path and controls remain contained at 320 pixels",
      fullPage: true,
    });
    await testPage.setViewportSize({ width: 820, height: 900 });
    expect(await testPage.evaluate(() => matchMedia("(pointer: coarse)").matches)).toBe(true);
    const tabletManagedBox = await managedSwitch.boundingBox();
    const tabletBusyBox = await busy.boundingBox();
    expect(tabletManagedBox).not.toBeNull();
    expect(tabletBusyBox).not.toBeNull();
    expect(tabletManagedBox!.width).toBeGreaterThanOrEqual(44);
    expect(tabletManagedBox!.height).toBeGreaterThanOrEqual(44);
    expect(tabletBusyBox!.width).toBeGreaterThanOrEqual(44);
    expect(tabletBusyBox!.height).toBeGreaterThanOrEqual(44);
    for (const testId of [
      "storage-go-cache-enabled-help",
      "storage-go-cache-max-help",
      "storage-go-cache-allow-busy-help",
    ]) {
      const helpButton = content.getByTestId(testId);
      await helpButton.evaluate((element) => element.scrollIntoView({ block: "center" }));
      const helpBox = await helpButton.boundingBox();
      expect(helpBox, testId).not.toBeNull();
      expect(helpBox!.width, testId).toBeGreaterThanOrEqual(44);
      expect(helpBox!.height, testId).toBeGreaterThanOrEqual(44);
      const centerTarget = await helpButton.evaluate((element) => {
        const bounds = element.getBoundingClientRect();
        const target = document.elementFromPoint(
          bounds.left + bounds.width / 2,
          bounds.top + bounds.height / 2,
        );
        return {
          clickable: target !== null && (target === element || element.contains(target)),
          tag: target?.tagName ?? null,
          testId: target?.getAttribute("data-testid") ?? null,
          role: target?.getAttribute("role") ?? null,
          className: target instanceof HTMLElement ? target.className : null,
          targetHtml: target?.outerHTML.slice(0, 180) ?? null,
          rect: {
            left: bounds.left,
            top: bounds.top,
            width: bounds.width,
            height: bounds.height,
          },
          viewport: { width: window.innerWidth, height: window.innerHeight },
        };
      });
      expect(centerTarget.clickable, `${testId}: ${JSON.stringify(centerTarget)}`).toBe(true);
      await helpButton.tap();
      await expect(helpButton).toHaveAttribute("aria-expanded", "true");
      const helpDialog = testPage.getByRole("dialog");
      await expect(helpDialog).toBeVisible();
      await helpDialog.getByRole("button", { name: "Close" }).tap();
      await expect(helpButton).toHaveAttribute("aria-expanded", "false");
      await expect(testPage.locator('[data-slot="drawer-overlay"]')).toHaveCount(0);
    }
    const thresholdFieldBox = await content
      .getByTestId("storage-go-cache-max")
      .locator("..")
      .boundingBox();
    const contentBox = await content.boundingBox();
    expect(thresholdFieldBox).not.toBeNull();
    expect(contentBox).not.toBeNull();
    expect(thresholdFieldBox!.width).toBeGreaterThan(contentBox!.width * 0.75);
    await busy.tap();
    await expect(busy).toHaveAttribute("data-state", "checked");
    await busy.tap();
    await expect(busy).toHaveAttribute("data-state", "unchecked");
    await expect
      .poll(() => content.evaluate((element) => element.scrollWidth <= element.clientWidth))
      .toBe(true);
    await prCapture.screenshot("mobile-storage-tablet-touch-820", {
      caption:
        "Tablet touch keeps switches and Go help targets at 44 pixels with a full-width threshold",
      fullPage: true,
    });
    await testPage.setViewportSize({ width: 390, height: 844 });
    await prCapture.screenshot("mobile-go-cache-expanded", {
      caption: "Phone Go cache rule keeps usage, trigger, goal, risk and advanced path reachable",
      fullPage: true,
    });
    await testPage.emulateMedia({ colorScheme: "dark" });
    await prCapture.screenshot("mobile-storage-rule-expanded-dark", {
      caption: "Phone expanded Go cache rule remains readable in the dark theme",
      fullPage: true,
    });
    await testPage.emulateMedia({ colorScheme: "light" });
    await openStorageRule(testPage, "dependencies");
    const folders = testPage.getByTestId("storage-dependency-folders");
    await expect(folders).not.toHaveAttribute("open", "");
    const consent = testPage.getByTestId("storage-workspace-dependencies-enabled");
    await expect(consent).toHaveAttribute("data-state", /^(checked|unchecked)$/);
    const consentState = await consent.getAttribute("data-state");
    await testPage.getByTestId("storage-dependency-folders-trigger").tap();
    await expect(folders).toHaveAttribute("open", "");
    await expect(
      testPage.getByTestId("storage-dependency-allowlist").getByText("node_modules", {
        exact: true,
      }),
    ).toBeVisible();
    await expect(consent).toHaveAttribute("data-state", consentState!);
    await prCapture.screenshot("mobile-storage-dependency-folders", {
      caption: "Phone dependency names remain behind a counted touch disclosure",
      fullPage: true,
    });

    await openStorageRule(testPage, "docker");
    const keepBytes = testPage.getByTestId("storage-docker-build-cache-keep-bytes");
    await keepBytes.fill("20");
    await testPage.getByTestId("storage-rule-docker-trigger").tap();
    await expect(testPage.getByTestId("storage-rule-docker-content")).toHaveCount(0);
    await testPage.getByTestId("storage-rule-docker-trigger").tap();
    await expect(testPage.getByTestId("storage-docker-build-cache-keep-bytes")).toHaveValue("20");
    await prCapture.screenshot("mobile-storage-docker-draft-collapse", {
      caption: "Phone Docker numeric draft remains after collapsing and reopening its rule",
      fullPage: true,
    });
    await testPage.context().addCookies([
      {
        name: "kandev_locale",
        value: "pt-pt",
        url: new URL(testPage.url()).origin,
      },
    ]);
    await testPage.setViewportSize({ width: 320, height: 844 });
    await testPage.reload();
    const translatedSummary = testPage.getByText("Cache de compilação e imagens não usadas", {
      exact: true,
    });
    await expect(translatedSummary).toBeVisible();
    const translatedSummaryLayout = await translatedSummary.evaluate((element) => {
      const wrapper = element.parentElement;
      return {
        wrapperClientWidth: wrapper?.clientWidth ?? 0,
        wrapperScrollWidth: wrapper?.scrollWidth ?? 0,
        summaryClientWidth: element.clientWidth,
        summaryScrollWidth: element.scrollWidth,
        statusHeight: element.getBoundingClientRect().height,
        lineHeight: Number.parseFloat(window.getComputedStyle(element).lineHeight),
      };
    });
    expect(
      translatedSummaryLayout.wrapperScrollWidth,
      JSON.stringify(translatedSummaryLayout),
    ).toBeLessThanOrEqual(translatedSummaryLayout.wrapperClientWidth);
    expect(
      translatedSummaryLayout.summaryScrollWidth,
      JSON.stringify(translatedSummaryLayout),
    ).toBeLessThanOrEqual(translatedSummaryLayout.summaryClientWidth);
    expect(translatedSummaryLayout.statusHeight).toBeGreaterThanOrEqual(
      translatedSummaryLayout.lineHeight,
    );
    await translatedSummary.scrollIntoViewIfNeeded();
    await expect(translatedSummary).toBeInViewport();
    await prCapture.screenshot("mobile-storage-rule-long-translation-320", {
      caption: "Portuguese Docker summary fits or wraps at 320 pixels without clipping",
      fullPage: true,
    });
    await testPage.unrouteAll({ behavior: "wait" });
  });

  test("invalid: phone keeps draft, reveals error focus and leaves Save reachable", async ({
    testPage,
    apiClient,
    prCapture,
  }) => {
    const baseline = (await requestStorageMaintenanceSettings(apiClient, "GET")).settings;
    const custom = {
      ...baseline,
      enabled: true,
      check_interval_hours: 24,
      idle_for_minutes: 17,
    };
    await requestStorageMaintenanceSettings(apiClient, "PATCH", custom);
    await testPage.goto("/settings/system/storage");
    await openStorageRule(testPage, "go-cache");
    await testPage.getByTestId("storage-rule-go-cache-trigger").tap();
    await testPage.getByTestId("storage-check-interval").fill("0");
    await testPage.getByTestId("storage-idle-period").fill("12");
    const save = testPage.getByRole("button", { name: "Save changes" });
    await save.scrollIntoViewIfNeeded();
    const saveBox = await save.boundingBox();
    expect(saveBox).not.toBeNull();
    await save.tap();
    const interval = testPage.getByTestId("storage-check-interval");
    await expect(interval).toBeFocused();
    await expect(interval).toHaveAttribute("aria-invalid", "true");
    await expect(testPage.getByText("Choose 1 to 168 hours.")).toBeVisible();
    await expect(testPage.getByTestId("storage-idle-period")).toHaveValue("12");
    expect(
      await testPage.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth),
    ).toBe(true);
    await prCapture.screenshot("mobile-storage-invalid", {
      caption: "Phone invalid custom interval keeps the draft and reveals the focused error",
      fullPage: true,
    });
    await interval.fill("12");
    await save.tap();
    await expect(
      testPage.getByTestId("toast-message").getByText("Storage policy saved", { exact: true }),
    ).toBeVisible();
    const saved = (await requestStorageMaintenanceSettings(apiClient, "GET")).settings;
    expect(saved.check_interval_hours).toBe(12);
    expect(saved.idle_for_minutes).toBe(12);
  });

  test("no-dispatch: phone review clears selection, cancels with focus return and blocks members", async ({
    testPage,
    prCapture,
  }) => {
    const runRequests: unknown[] = [];
    await seedReviewableOverview(testPage);
    await testPage.route("**/api/v1/system/storage/run", async (route) => {
      runRequests.push(route.request().postDataJSON());
      await route.fulfill({ status: 500, json: { error: "must not dispatch" } });
    });
    await testPage.goto("/settings/system/storage");
    const invoker = testPage.getByTestId("storage-review-open");
    await invoker.scrollIntoViewIfNeeded();
    await invoker.focus();
    await invoker.tap();
    const drawer = testPage.getByTestId("storage-review-drawer");
    await expect(drawer).toBeVisible();
    await drawer.getByTestId("storage-review-option-go_cache").tap();
    await expect(drawer.getByTestId("storage-review-confirm")).toBeDisabled();
    await prCapture.screenshot("mobile-storage-review-no-dispatch", {
      caption: "Phone empty review selection disables Clean selected without dispatching",
    });
    await drawer.getByTestId("storage-review-cancel").tap();
    await expect(drawer).toBeHidden();
    await expect(invoker).toBeFocused();
    await setStoreRole(testPage, "member");
    await expect(invoker).toBeDisabled();
    await setStoreRole(testPage, "admin");
    expect(runRequests).toEqual([]);
  });

  test("scoped: phone review cancels busy force and submits go_cache once in a new attempt", async ({
    testPage,
    prCapture,
  }) => {
    const bodies: unknown[] = [];
    await seedReviewableOverview(testPage);
    let attempt = 0;
    await testPage.route("**/api/v1/system/storage/run", async (route) => {
      attempt += 1;
      bodies.push(route.request().postDataJSON());
      if (attempt === 1) {
        await route.fulfill({
          status: 409,
          json: {
            error: "busy",
            busy_resources: [{ kind: "test_command", label: "A test command is running" }],
            force_available: true,
          },
        });
        return;
      }
      await route.fulfill({ status: 202, json: { job_id: "mobile-scoped-jobs" } });
    });
    await testPage.route("**/api/v1/system/jobs/mobile-scoped-jobs", (route) =>
      route.fulfill({
        json: {
          id: "mobile-scoped-jobs",
          kind: "storage-cleanup",
          state: "succeeded",
          started_at: new Date().toISOString(),
        },
      }),
    );
    await testPage.route("**/api/v1/system/storage/runs**", async (route) => {
      if (route.request().method() !== "GET") return route.continue();
      await route.fulfill({ json: { runs: [] } });
    });
    await testPage.goto("/settings/system/storage");
    await testPage.getByTestId("storage-review-open").scrollIntoViewIfNeeded();
    await testPage.getByTestId("storage-review-open").tap();
    const drawer = testPage.getByTestId("storage-review-drawer");
    await drawer.getByTestId("storage-review-confirm").tap();
    await expect(drawer.getByTestId("storage-review-busy")).toContainText("A test command");
    await expect(drawer.getByTestId("storage-review-option-workspaces")).toBeDisabled();
    await expect(drawer.getByTestId("storage-review-option-go_cache")).toBeChecked();
    await expect(drawer.getByTestId("storage-review-option-go_cache")).toBeDisabled();
    await prCapture.screenshot("mobile-storage-review-busy", {
      caption: "Phone busy review keeps immutable Go selection and explicit force option",
    });
    await drawer.getByTestId("storage-review-cancel").tap();
    await expect(drawer).toBeHidden();
    await testPage.getByTestId("storage-review-open").tap();
    await confirmStorageReview(testPage);
    await expect(drawer.getByTestId("storage-review-result")).toHaveAttribute(
      "data-status",
      "unavailable",
    );
    expect(bodies).toEqual([{ resources: ["go_cache"] }, { resources: ["go_cache"] }]);
  });

  test("zero: phone reports persisted Go zero consistently across outcome, History and overview", async ({
    testPage,
    apiClient,
    prCapture,
  }) => {
    const original = (await requestStorageMaintenanceSettings(apiClient, "GET")).settings;
    const unknownSnapshot = storageBarsSnapshot();
    unknownSnapshot.go_cache = { path: "/data/cache/go-build", owned: true, enabled: true };
    const analysis = await mockStorageAnalysisBarsOverview(testPage);
    analysis.setSnapshot(unknownSnapshot);
    const zeroRun = { ...storageZeroGoCacheRun(), id: "mobile-storage-zero-run" };
    let runs: ReturnType<typeof storageMaintenanceHistoryRuns> = [];
    const bodies: Array<Record<string, unknown>> = [];
    await testPage.route("**/api/v1/system/storage/runs**", async (route) => {
      if (route.request().method() !== "GET") return route.continue();
      await route.fulfill({ json: { runs } });
    });
    await testPage.route("**/api/v1/system/storage/run", async (route) => {
      bodies.push(route.request().postDataJSON());
      runs = [zeroRun, ...storageMaintenanceHistoryRuns()];
      await route.fulfill({ status: 202, json: { job_id: "mobile-storage-zero-run" } });
    });
    await testPage.route("**/api/v1/system/jobs/mobile-storage-zero-run", (route) =>
      route.fulfill({
        json: {
          id: "mobile-storage-zero-run",
          kind: "storage-cleanup",
          state: "succeeded",
          started_at: new Date().toISOString(),
        },
      }),
    );

    await testPage.goto("/settings/system/storage");
    const drawer = testPage.getByTestId("storage-review-drawer");
    await testPage.getByTestId("storage-review-open").scrollIntoViewIfNeeded();
    await testPage.getByTestId("storage-review-open").tap();
    await expect(drawer.getByTestId("storage-review-estimate-go_cache")).toHaveText("Not measured");
    await expect(drawer.getByTestId("storage-review-option-go_cache")).toBeChecked();
    await prCapture.screenshot("mobile-zero-unknown-review", {
      caption: "Phone review keeps Go selectable before a fresh measurement",
      fullPage: true,
    });
    await drawer.getByTestId("storage-review-confirm").tap();
    await expect(drawer.getByTestId("storage-review-result")).toHaveAttribute(
      "data-status",
      "succeeded",
    );
    expect(bodies).toEqual([{ resources: ["go_cache"] }]);

    await expect(testPage.getByTestId("storage-cleanup-outcome")).toContainText(
      "Go cache freed 0 GB",
    );
    await expect(testPage.getByTestId("storage-cleanup-outcome")).toContainText(
      "Measured 24.37 GB. Trigger 25 GB.",
    );
    await expect(
      testPage.getByTestId("storage-cleanup-outcome").locator(".tabler-icon-check"),
    ).toHaveCount(0);
    const startedToast = testPage
      .getByTestId("toast-message")
      .filter({ hasText: "Storage maintenance started" });
    await expect(startedToast).toBeVisible();
    await prCapture.screenshot("mobile-zero-outcome", {
      caption: "Phone outcome reports Go zero and its saved trigger without a success check",
      fullPage: true,
    });

    await drawer.getByTestId("storage-review-view-history").tap();
    const zeroRow = testPage.getByTestId(`storage-run-${zeroRun.id}`);
    await expect(zeroRow.locator("[data-slot='accordion-trigger']")).toHaveAttribute(
      "aria-expanded",
      "true",
    );
    const zeroResult = zeroRow.getByTestId("storage-go-cache-result");
    await expect(zeroResult).toBeVisible();
    await expect(zeroResult).toContainText("Measured 24.37 GB. Trigger 25 GB.");
    await zeroResult.evaluate((element) => element.scrollIntoView({ block: "center" }));
    await prCapture.screenshot("mobile-zero-history", {
      caption: "Phone History shows the same Go measurement and historical trigger",
      fullPage: true,
    });
    const partialRow = testPage.getByTestId("storage-run-history-partial");
    await partialRow.scrollIntoViewIfNeeded();
    await partialRow.locator("[data-slot='accordion-trigger']").tap();
    await expect(partialRow.getByTestId("storage-go-cache-explanation")).toContainText(
      "Some cache entries changed during cleanup.",
    );
    await prCapture.screenshot("mobile-partial-history", {
      caption: "Phone partial cleanup retains its warning beside measured Go facts",
      fullPage: true,
    });

    await openAllDiskUsage(testPage);
    await testPage.getByTestId("storage-resource-go-cache-trigger").tap();
    await expect(testPage.getByTestId("storage-go-cache-inline-result")).toContainText(
      "Measured 24.37 GB. Trigger 25 GB.",
    );
    await prCapture.screenshot("mobile-zero-overview", {
      caption: "Phone All disk usage shows the same Go measurement and historical trigger",
      fullPage: true,
    });

    await requestStorageMaintenanceSettings(apiClient, "PATCH", {
      ...original,
      go_cache: { ...original.go_cache, max_bytes: 40 * GIB },
    });
    await testPage.reload();
    await expect(testPage.getByTestId("storage-cleanup-outcome")).toContainText(
      "Measured 24.37 GB. Trigger 25 GB.",
    );
  });

  // @covers AC-SYSTEM-PAGE-STORAGE-CONTROLS-001.3
  test("outcome: phone labels positive Go reclamation in mixed cleanup", async ({
    testPage,
    prCapture,
  }) => {
    const mixedRun = storageMixedPositiveGoCacheRun();
    await mockStorageMaintenanceRuns(testPage, [mixedRun]);

    await testPage.goto("/settings/system/storage");
    const outcome = testPage.getByTestId("storage-cleanup-outcome");
    await expect(outcome).toContainText("Go build cache: Removed 4 GB");
    await expect(outcome).not.toContainText("Removed 6 GB");
    await prCapture.screenshot("mobile-storage-mixed-positive-outcome", {
      caption: "Phone mixed cleanup labels the 4 GB amount as Go cache reclamation",
      fullPage: true,
    });

    await testPage.getByTestId("storage-cleanup-history-link").tap();
    const row = testPage.getByTestId(`storage-run-${mixedRun.id}`);
    await expect(row.locator("[data-slot='accordion-trigger']")).toHaveAttribute(
      "aria-expanded",
      "true",
    );
    await expect(row.getByTestId("storage-go-cache-result")).toBeVisible();
    await expect(row.getByTestId("storage-go-cache-removed")).toContainText("Removed: 4 GB");
    await expect(row.getByTestId("storage-go-cache-result")).not.toContainText("Removed: 6 GB");
  });

  // @covers AC-SYSTEM-PAGE-STORAGE-CONTROLS-001.3
  test("outcome: phone keeps skipped provider work in the generic zero-byte result", async ({
    testPage,
    prCapture,
  }) => {
    const skippedRun = storageZeroGoCacheRun({ skippedWorkspaces: true });
    await mockStorageMaintenanceRuns(testPage, [skippedRun]);

    await testPage.goto("/settings/system/storage");
    const outcome = testPage.getByTestId("storage-cleanup-outcome");
    await expect(outcome).toContainText("Last cleanup succeeded.");
    await expect(outcome).not.toContainText("Go cache freed 0 GB");
    await expect(outcome).not.toContainText("Measured 19 GB. Trigger 21 GB.");
    await prCapture.screenshot("mobile-storage-zero-skipped-outcome", {
      caption: "Phone zero Go reclamation stays generic when workspace cleanup was skipped",
      fullPage: true,
    });

    await testPage.getByTestId("storage-cleanup-history-link").tap();
    const row = testPage.getByTestId(`storage-run-${skippedRun.id}`);
    await expect(row.locator("[data-slot='accordion-trigger']")).toHaveAttribute(
      "aria-expanded",
      "true",
    );
    const result = row.getByTestId("storage-go-cache-result");
    await expect(result).toBeVisible();
    await expect(result).toContainText("Removed: 0 GB");
    await expect(result).toContainText("Measured 19 GB. Trigger 21 GB.");
    await expect(result).toContainText("Other cleanup was skipped because tasks are active.");
    await result.evaluate((element) => element.scrollIntoView({ block: "center" }));
    await prCapture.screenshot("mobile-storage-zero-skipped-history", {
      caption: "Phone History keeps Go measurements and the skipped workspace reason",
      fullPage: true,
    });
  });

  // @covers AC-SYSTEM-PAGE-STORAGE-CONTROLS-003.3
  test("review: phone refresh removes Go from global and rule selections at the saved trigger", async ({
    testPage,
    apiClient,
    prCapture,
  }) => {
    const original = (await requestStorageMaintenanceSettings(apiClient, "GET")).settings;
    await requestStorageMaintenanceSettings(apiClient, "PATCH", {
      ...original,
      workspaces: { ...original.workspaces, enabled: true },
      go_cache: { ...original.go_cache, enabled: true, max_bytes: 25 * GIB },
    });
    const below = storageBarsSnapshot({ goCache: 26 * GIB, goCacheCleanupEligible: 24.42 * GIB });
    const overview = await mockStorageAnalysisBarsOverview(testPage);
    overview.setSnapshot(below);
    const bodies: Array<Record<string, unknown>> = [];
    await testPage.route("**/api/v1/system/storage/runs**", (route) =>
      route.fulfill({ json: { runs: [] } }),
    );
    await testPage.route("**/api/v1/system/storage/run", async (route) => {
      bodies.push(route.request().postDataJSON());
      await route.fulfill({ status: 202, json: { job_id: "mobile-review-refresh" } });
    });
    await testPage.route("**/api/v1/system/jobs/mobile-review-refresh", (route) =>
      route.fulfill({
        json: {
          id: "mobile-review-refresh",
          kind: "storage-cleanup",
          state: "succeeded",
          started_at: new Date().toISOString(),
        },
      }),
    );

    try {
      await testPage.goto("/settings/system/storage");
      await openStorageReview(testPage);
      let drawer = testPage.getByTestId("storage-review-drawer");
      await expect(drawer.getByTestId("storage-review-option-go_cache")).toBeDisabled();
      await expect(drawer.getByTestId("storage-review-estimate-go_cache")).toHaveText(
        "Estimated 0 GB",
      );
      await expect(drawer.getByTestId("storage-review-row-go_cache")).toContainText(
        "24.42 GB eligible. Trigger 25 GB.",
      );
      await prCapture.screenshot("mobile-storage-review-within-limit", {
        caption: "Phone review disables Go and shows eligible size against the saved trigger",
        fullPage: true,
      });
      await drawer.getByTestId("storage-review-cancel").tap();

      await openStorageRule(testPage, "go-cache");
      await openStorageReview(testPage, "storage-go-cache-review-cleanup");
      drawer = testPage.getByTestId("storage-review-drawer");
      await expect(drawer.getByTestId("storage-review-option-go_cache")).toBeDisabled();
      await drawer.getByTestId("storage-review-cancel").tap();

      const unknown = storageBarsSnapshot();
      unknown.go_cache = { path: "/data/cache/go-build", owned: true, enabled: true };
      overview.setSnapshot(unknown);
      await testPage.reload();
      await openStorageReview(testPage);
      drawer = testPage.getByTestId("storage-review-drawer");
      await expect(drawer.getByTestId("storage-review-estimate-go_cache")).toHaveText(
        "Not measured",
      );
      await expect(drawer.getByTestId("storage-review-option-go_cache")).toBeEnabled();
      await prCapture.screenshot("mobile-storage-review-unknown", {
        caption: "Phone review leaves Go selectable before a fresh measurement",
        fullPage: true,
      });
      await drawer.getByTestId("storage-review-cancel").tap();

      const unowned = storageBarsSnapshot();
      unowned.go_cache = { path: "/data/cache/go-build", owned: false, size_bytes: 30 * GIB };
      overview.setSnapshot(unowned);
      await testPage.reload();
      await openStorageReview(testPage);
      drawer = testPage.getByTestId("storage-review-drawer");
      await expect(drawer.getByTestId("storage-review-option-go_cache")).toBeDisabled();
      await expect(drawer.getByTestId("storage-review-row-go_cache")).toContainText(
        "Only a Kandev-owned Go build cache can be cleaned.",
      );
      await prCapture.screenshot("mobile-storage-review-unowned", {
        caption: "Phone review blocks a fresh ownership denial with its reason",
        fullPage: true,
      });
      await drawer.getByTestId("storage-review-cancel").tap();

      overview.setSnapshot(
        storageBarsSnapshot({ goCache: 84 * GIB, goCacheCleanupEligible: 84 * GIB }),
      );
      await testPage.reload();
      await openStorageReview(testPage);
      drawer = testPage.getByTestId("storage-review-drawer");
      await expect(drawer.getByTestId("storage-review-option-go_cache")).toBeEnabled();
      await expect(drawer.getByTestId("storage-review-estimate-go_cache")).toContainText(
        "Estimated",
      );
      await drawer.getByTestId("storage-review-option-workspaces").tap();
      await prCapture.screenshot("mobile-storage-review-eligible", {
        caption: "Phone review allows the Go estimate above its saved trigger",
        fullPage: true,
      });

      overview.setSnapshot(below);
      await testPage
        .getByTestId("storage-analyze")
        .evaluate((element) => (element as HTMLButtonElement).click());
      await expect(drawer.getByTestId("storage-review-option-go_cache")).toBeDisabled();
      await expect(drawer.getByTestId("storage-review-estimate-go_cache")).toHaveText(
        "Estimated 0 GB",
      );
      await prCapture.screenshot("mobile-storage-review-refreshed", {
        caption: "Fresh below-trigger analysis disables Go while preserving the other selection",
        fullPage: true,
      });
      await drawer.getByTestId("storage-review-confirm").tap();
      await expect(drawer.getByTestId("storage-review-result")).toHaveAttribute(
        "data-status",
        "unavailable",
      );
      expect(bodies).toEqual([{ resources: ["workspaces"] }]);
    } finally {
      await restoreStorageMaintenanceSettings(apiClient, original);
    }
  });

  test("review: phone scheduled refresh reconciles sole and mixed selections", async ({
    testPage,
    apiClient,
    prCapture,
  }) => {
    const original = (await requestStorageMaintenanceSettings(apiClient, "GET")).settings;
    await requestStorageMaintenanceSettings(apiClient, "PATCH", {
      ...original,
      workspaces: { ...original.workspaces, enabled: true },
      go_cache: { ...original.go_cache, enabled: true, max_bytes: 23 * GIB },
    });
    const eligible = storageBarsSnapshot({ goCache: 33 * GIB, goCacheCleanupEligible: 33 * GIB });
    const belowTrigger = storageBarsSnapshot({
      goCache: 33 * GIB,
      goCacheCleanupEligible: 23 * GIB,
    });
    const overview = await mockStorageAnalysisBarsOverview(testPage);
    overview.setSnapshot(eligible);
    overview.setRefreshDueAt(new Date(Date.now() + 15_000).toISOString());
    const bodies: Array<Record<string, unknown>> = [];
    await testPage.route("**/api/v1/system/storage/runs**", (route) =>
      route.fulfill({ json: { runs: [] } }),
    );
    await testPage.route("**/api/v1/system/storage/run", async (route) => {
      bodies.push(route.request().postDataJSON());
      await route.fulfill({ status: 202, json: { job_id: "mobile-storage-live-selection" } });
    });
    await testPage.route("**/api/v1/system/jobs/mobile-storage-live-selection", (route) =>
      route.fulfill({
        json: {
          id: "mobile-storage-live-selection",
          kind: "storage-cleanup",
          state: "succeeded",
          started_at: new Date().toISOString(),
        },
      }),
    );

    try {
      await testPage.goto("/settings/system/storage");
      await openStorageReview(testPage);
      let drawer = testPage.getByTestId("storage-review-drawer");
      let goOption = drawer.getByTestId("storage-review-option-go_cache");
      await expect(goOption).toBeChecked();
      overview.setSnapshot(belowTrigger);
      overview.setRefreshDueAt(null);
      const soleRefresh = overview.holdNextOverviewRefresh();
      await soleRefresh.started;
      soleRefresh.release();
      await expect(goOption).toBeDisabled();
      await expect(goOption).not.toBeChecked();
      await expect(drawer.getByTestId("storage-review-confirm")).toBeDisabled();
      await prCapture.screenshot("mobile-storage-review-live-sole-selection", {
        caption: "A fresh below-trigger result clears the sole Go selection and disables cleanup",
        fullPage: true,
      });
      expect(bodies).toEqual([]);

      overview.setSnapshot(eligible);
      overview.setRefreshDueAt(null);
      await testPage
        .getByTestId("storage-analyze")
        .evaluate((element) => (element as HTMLButtonElement).click());
      await expect(goOption).toBeEnabled();
      await expect(goOption).not.toBeChecked();
      await expect(drawer.getByTestId("storage-review-confirm")).toBeDisabled();
      await drawer.getByTestId("storage-review-cancel").tap();

      const mixedEligible = storageBarsSnapshot({
        goCache: 33 * GIB,
        goCacheCleanupEligible: 33 * GIB,
      });
      overview.setSnapshot(mixedEligible);
      overview.setRefreshDueAt(new Date(Date.now() + 15_000).toISOString());
      await testPage.reload();
      await openStorageReview(testPage);
      drawer = testPage.getByTestId("storage-review-drawer");
      goOption = drawer.getByTestId("storage-review-option-go_cache");
      await expect(goOption).toBeChecked();
      await drawer.getByTestId("storage-review-option-workspaces").tap();
      await expect(goOption).toBeChecked();
      overview.setSnapshot(belowTrigger);
      overview.setRefreshDueAt(null);
      const mixedRefresh = overview.holdNextOverviewRefresh();
      await mixedRefresh.started;
      mixedRefresh.release();
      await expect(goOption).toBeDisabled();
      await expect(goOption).not.toBeChecked();
      await expect(drawer.getByTestId("storage-review-option-workspaces")).toBeChecked();
      await expect(drawer.getByTestId("storage-review-confirm")).toBeEnabled();
      await prCapture.screenshot("mobile-storage-review-live-mixed-selection", {
        caption: "A fresh below-trigger result removes Go and keeps the selected workspace scope",
        fullPage: true,
      });
      await drawer.getByTestId("storage-review-confirm").tap();
      await expect(drawer.getByTestId("storage-review-result")).toHaveAttribute(
        "data-status",
        "unavailable",
      );
      expect(bodies).toEqual([{ resources: ["workspaces"] }]);
    } finally {
      await restoreStorageMaintenanceSettings(apiClient, original);
    }
  });

  // @covers AC-SYSTEM-PAGE-STORAGE-CONTROLS-003.3
  test("review: phone scheduled refresh revokes busy force and restores focus after repeated busy", async ({
    testPage,
    apiClient,
    prCapture,
  }) => {
    const original = (await requestStorageMaintenanceSettings(apiClient, "GET")).settings;
    await requestStorageMaintenanceSettings(apiClient, "PATCH", {
      ...original,
      go_cache: { ...original.go_cache, enabled: true, max_bytes: 23 * GIB },
    });
    const eligible = storageBarsSnapshot({ goCache: 33 * GIB, goCacheCleanupEligible: 33 * GIB });
    const unowned = storageBarsSnapshot();
    unowned.go_cache = { path: "/data/cache/go-build", owned: false, size_bytes: 33 * GIB };
    const overview = await mockStorageAnalysisBarsOverview(testPage);
    overview.setSnapshot(eligible);
    overview.setRefreshDueAt(new Date(Date.now() + 15_000).toISOString());
    const bodies: Array<Record<string, unknown>> = [];
    await testPage.route("**/api/v1/system/storage/runs**", (route) =>
      route.fulfill({ json: { runs: [] } }),
    );
    await testPage.route("**/api/v1/system/storage/run", async (route) => {
      bodies.push(route.request().postDataJSON());
      await route.fulfill({
        status: 409,
        json: {
          error: "busy",
          busy_resources: [{ kind: "test_command", label: "A test command is running" }],
          force_available: true,
        },
      });
    });

    try {
      await testPage.goto("/settings/system/storage");
      const invoker = testPage.getByTestId("storage-review-open");
      await invoker.focus();
      await openStorageReview(testPage);
      const drawer = testPage.getByTestId("storage-review-drawer");
      await drawer.getByTestId("storage-review-confirm").tap();
      await expect(drawer.getByTestId("storage-review-run-anyway")).toBeVisible();
      overview.setSnapshot(unowned);
      overview.setRefreshDueAt(null);
      const refresh = overview.holdNextOverviewRefresh();
      await refresh.started;
      refresh.release();
      await expect(drawer.getByTestId("storage-review-busy")).toHaveCount(0, { timeout: 15_000 });
      await expect(drawer.getByTestId("storage-review-run-anyway")).toHaveCount(0);
      await expect(drawer.getByTestId("storage-review-option-go_cache")).not.toBeChecked();
      await expect(drawer.getByTestId("storage-review-confirm")).toBeDisabled();
      expect(bodies).toEqual([{ resources: ["go_cache"] }]);
      await prCapture.screenshot("mobile-storage-review-busy-denied", {
        caption: "A fresh ownership denial removes the stale busy override and disables cleanup",
        fullPage: true,
      });

      overview.setSnapshot(eligible);
      overview.setRefreshDueAt(null);
      await testPage
        .getByTestId("storage-analyze")
        .evaluate((element) => (element as HTMLButtonElement).click());
      const goOption = drawer.getByTestId("storage-review-option-go_cache");
      await expect(goOption).toBeEnabled();
      await expect(goOption).not.toBeChecked();
      await goOption.tap();
      await drawer.getByTestId("storage-review-confirm").tap();
      await expect(drawer.getByTestId("storage-review-run-anyway")).toBeVisible();
      await prCapture.screenshot("mobile-storage-review-busy-recovered", {
        caption: "Fresh ownership and eligibility allow a new explicit busy confirmation",
        fullPage: true,
      });
      await drawer.getByTestId("storage-review-cancel").tap();
      await expect(drawer).toBeHidden();
      await expect(invoker).toBeFocused();
      expect(bodies).toEqual([{ resources: ["go_cache"] }, { resources: ["go_cache"] }]);
    } finally {
      await restoreStorageMaintenanceSettings(apiClient, original);
    }
  });

  test("storage-journey: phone review submits scoped cleanup and shows history outcome", async ({
    testPage,
    apiClient,
    backend,
    prCapture,
  }) => {
    test.setTimeout(120_000);
    const original = (await requestStorageMaintenanceSettings(apiClient, "GET")).settings;
    const cache = seedDetectedGoCache(backend.tmpDir);
    const releaseGoCacheEnv = await backend.useEnv({ GOCACHE: cache.path, GOENV: "off" });
    const savedBodies: Array<Record<string, unknown>> = [];
    testPage.on("request", (request) => {
      if (request.method() === "POST" && request.url().endsWith("/api/v1/system/storage/run")) {
        savedBodies.push(request.postDataJSON());
      }
    });
    try {
      await testPage.goto("/settings/system/storage");
      await openStorageRule(testPage, "go-cache");
      await expect(testPage.getByTestId("storage-go-cache-path-choice")).toContainText(cache.path);
      const goCacheEnabled = testPage.getByTestId("storage-go-cache-enabled");
      await expect(goCacheEnabled).not.toBeChecked();
      await goCacheEnabled.tap();
      await expect(goCacheEnabled).toBeChecked();
      await expect(goCacheEnabled).toHaveAttribute("data-settings-dirty", "true");
      const goCachePath = testPage.getByTestId("storage-go-cache-path-choice");
      await expect(goCachePath).toContainText(cache.path);
      await expect(goCachePath).toContainText("share this cache");
      await expect(testPage.getByTestId("storage-go-cache-use-separate")).toBeVisible();
      await expect(testPage.getByRole("button", { name: "Save changes" })).toBeVisible();
      await goCacheEnabled.evaluate((element) => element.scrollIntoView({ block: "center" }));
      await expect(goCacheEnabled).toBeInViewport();
      await expect(goCachePath).toBeInViewport();
      await prCapture.screenshot("mobile-storage-overview-detected-cache", {
        caption:
          "Phone detected Go cache is enabled with its path and shared deletion note before save",
        fullPage: true,
      });
      await testPage.getByTestId("storage-preset-balanced").tap();
      await testPage.getByRole("button", { name: "Save changes" }).tap();
      await expect(
        testPage.getByTestId("toast-message").getByText("Storage policy saved", { exact: true }),
      ).toBeVisible();
      const saved = (await requestStorageMaintenanceSettings(apiClient, "GET")).settings;
      expect(saved).toMatchObject({
        check_interval_hours: 1,
        idle_for_minutes: 10,
        orphan_grace_hours: 72,
        quarantine_retention_hours: 168,
        go_cache: { enabled: true, adopted_path: cache.path },
      });
      await expect(testPage.getByTestId("storage-go-cache-use-separate")).toHaveCount(0);
      await openStorageReview(testPage);
      const savedReview = testPage.getByTestId("storage-review-drawer");
      await expect(savedReview.getByTestId("storage-review-option-go_cache")).toBeEnabled();
      await savedReview.getByRole("button", { name: "Cancel" }).tap();
      await testPage.reload();
      await expect(testPage.getByTestId("storage-preset-balanced")).toHaveAttribute(
        "aria-checked",
        "true",
      );
      await testPage.getByTestId("storage-analyze").tap();
      await expect(testPage.getByTestId("storage-analyze")).toHaveAttribute(
        "data-job-state",
        "succeeded",
        { timeout: 30_000 },
      );
      await expect
        .poll(async () => {
          const result = await apiClient.rawRequest("GET", "/api/v1/system/storage");
          const body = await result.json();
          return body.summary?.go_cache?.owned;
        })
        .toBe(true);
      const reviewInvoker = testPage.getByTestId("storage-review-open");
      await reviewInvoker.scrollIntoViewIfNeeded();
      await reviewInvoker.tap();
      const drawer = testPage.getByTestId("storage-review-drawer");
      await expect(drawer.getByTestId("storage-review-option-go_cache")).toBeChecked();
      await expect(drawer.getByTestId("storage-review-estimate-go_cache")).toContainText(
        "Estimated",
      );
      await prCapture.screenshot("mobile-storage-journey-review", {
        caption: "Phone review cleanup shows the scoped Go cache before permanent deletion",
      });
      await drawer.getByTestId("storage-review-confirm").tap();
      await expect(drawer.getByTestId("storage-review-result")).toHaveAttribute(
        "data-status",
        "succeeded",
        { timeout: 30_000 },
      );
      await expect(drawer.getByTestId("storage-review-title")).toBeFocused();
      expect(savedBodies).toEqual([{ resources: ["go_cache"] }]);
      await expect.poll(() => fs.existsSync(cache.artifact)).toBe(false);
      const runsResponse = await apiClient.rawRequest(
        "GET",
        "/api/v1/system/storage/runs?limit=20",
      );
      const { runs } = (await runsResponse.json()) as {
        runs: Array<{ id: string; result: Record<string, unknown>; state: string }>;
      };
      const cleanupRun = runs.find(
        (run) => (run.result as { go_cache?: unknown }).go_cache !== undefined,
      );
      expect(cleanupRun).toBeDefined();
      await testPage.reload();
      await expect(testPage.getByTestId("storage-cleanup-outcome")).toContainText(/Last cleanup/);
      const row = testPage.getByTestId(`storage-run-${cleanupRun!.id}`);
      await row.scrollIntoViewIfNeeded();
      await row.locator("[data-slot='accordion-trigger']").tap();
      await expect(row.getByTestId("storage-go-cache-result")).toContainText("Removed: 16 GB");
      await testPage.getByTestId("storage-cleanup-history-link").tap();

      const simulatedOverview = await mockStorageAnalysisBarsOverview(testPage);
      simulatedOverview.setSnapshot(
        storageBarsSnapshot({ goCache: 84 * GIB, goCacheCleanupEligible: 84 * GIB }),
      );
      await testPage.reload();
      const incompleteJobId = "storage-journey-incomplete-phone";
      await testPage.route("**/api/v1/system/storage/run", (route) =>
        route.fulfill({ status: 202, json: { job_id: incompleteJobId } }),
      );
      await testPage.route(`**/api/v1/system/jobs/${incompleteJobId}`, (route) =>
        route.fulfill({
          json: {
            id: incompleteJobId,
            kind: "storage-cleanup",
            state: "failed",
            result: {
              go_cache: {
                result: {
                  reclaimed_bytes: 30.5 * GIB,
                  bytes_after: 85.7 * GIB,
                  reason: "cleanup_time_limit",
                  can_continue: true,
                },
              },
            },
            started_at: new Date().toISOString(),
          },
        }),
      );
      const resultInvoker = testPage.getByTestId("storage-review-open");
      await resultInvoker.scrollIntoViewIfNeeded();
      await resultInvoker.tap();
      await submitStorageReviewFor(testPage, ["go_cache"], "tap");
      const resultDrawer = testPage.getByTestId("storage-review-drawer");
      const result = resultDrawer.getByTestId("storage-review-result");
      await expect(result).toHaveAttribute("data-status", "incomplete");
      await expect(result.getByTestId("storage-review-outcome")).toContainText(
        "More can be cleaned",
      );
      await expect(result.getByTestId("storage-review-freed")).toHaveText("Freed 30.5 GB");
      await expect(result.getByTestId("storage-go-cache-remaining")).toContainText("85.7 GB");
      await expect(result.getByTestId("storage-go-cache-explanation")).toContainText(
        "Cleanup reached its time limit",
      );
      await expect(resultDrawer.getByTestId("storage-review-option-go_cache")).toHaveCount(0);
      await expect(resultDrawer.getByTestId("storage-review-permanent-notice")).toHaveCount(0);
      await expect(resultDrawer.getByTestId("storage-review-view-history")).toBeVisible();
      await expect(resultDrawer.getByTestId("storage-review-close")).toBeVisible();
      await expect(resultDrawer.getByTestId("storage-review-continue")).toBeVisible();
      const actionLayout = await resultDrawer
        .getByTestId("storage-review-footer")
        .evaluate((footer) => {
          const buttons = Array.from(footer.querySelectorAll("button")).map((button) => {
            const bounds = button.getBoundingClientRect();
            return {
              id: button.getAttribute("data-testid"),
              left: bounds.left,
              right: bounds.right,
              top: bounds.top,
              bottom: bounds.bottom,
            };
          });
          return {
            buttons,
            clientWidth: document.documentElement.clientWidth,
            documentScrollWidth: document.documentElement.scrollWidth,
            viewportHeight: window.innerHeight,
          };
        });
      expect(actionLayout.buttons.map((button) => button.id)).toEqual([
        "storage-review-view-history",
        "storage-review-close",
        "storage-review-continue",
      ]);
      expect(actionLayout.documentScrollWidth).toBeLessThanOrEqual(actionLayout.clientWidth);
      expect(
        actionLayout.buttons.every(
          (button) =>
            button.left >= 0 &&
            button.right <= actionLayout.clientWidth &&
            button.top >= 0 &&
            button.bottom <= actionLayout.viewportHeight,
        ),
      ).toBe(true);
      await result.evaluate(async (element) => {
        await Promise.all(
          element
            .getAnimations({ subtree: true })
            .map((animation) => animation.finished.catch(() => undefined)),
        );
      });
      await testPage
        .getByRole("button", { name: "Dismiss notification" })
        .evaluateAll((buttons) => {
          for (const button of buttons) (button as HTMLButtonElement).click();
        });
      await expect(testPage.getByTestId("toast-message")).toHaveCount(0);
      await prCapture.screenshot("mobile-storage-result-incomplete", {
        caption: "Phone incomplete cleanup result keeps the reason and all next actions in view",
      });
    } finally {
      try {
        await restoreStorageMaintenanceSettingsAndAdoption(apiClient, backend.tmpDir, original);
      } finally {
        await releaseGoCacheEnv();
        if (fs.existsSync(cache.artifact)) fs.rmSync(cache.artifact, { force: true });
      }
    }
  });

  // @covers AC-SYSTEM-PAGE-CLEANUP-RELIABILITY-003.1
  // @covers AC-SYSTEM-PAGE-CLEANUP-RELIABILITY-003.2
  test("result: phone continues an early stop to a finished result and explains a failure", async ({
    testPage,
    apiClient,
    prCapture,
  }) => {
    const current = (await requestStorageMaintenanceSettings(apiClient, "GET")).settings;
    const overview = await mockStorageAnalysisBarsOverview(testPage);
    overview.setSnapshot(
      storageBarsSnapshot({ goCache: 84 * GIB, goCacheCleanupEligible: 84 * GIB }),
    );
    const bodies = await mockStorageCleanupResults(
      testPage,
      { ...current, go_cache: { ...current.go_cache, max_bytes: 25 * GIB } },
      storageCleanupResultJourney(),
    );
    await testPage.goto("/settings/system/storage");
    await testPage.getByTestId("storage-review-open").tap();
    await submitStorageReviewFor(testPage, ["go_cache"], "tap");

    const surface = testPage.getByTestId("storage-review-drawer");
    const result = surface.getByTestId("storage-review-result");
    await expect(surface.getByTestId("storage-review-title")).toHaveText("Cleanup result");
    await expect(surface.getByTestId("storage-review-title")).toBeFocused();
    await expect(surface).not.toContainText("Choose the cleanup scopes");
    await expect(result).toHaveAttribute("data-status", "incomplete");
    await expect(result).toContainText("Freed 30.5 GB");
    await expect(result).toContainText("Go build cache: 85.7 GB left. Cleanup starts above 25 GB.");
    await expect(result).toContainText("1 changed file was kept.");
    await expect(surface.getByTestId("storage-review-continue")).toHaveAttribute(
      "data-variant",
      "default",
    );
    await prCapture.screenshot("mobile-storage-result-more", {
      caption: "Phone early stop shows freed space first and Continue as the main action",
    });

    await surface.getByTestId("storage-review-continue").tap();
    await expect(result).toHaveAttribute("data-status", "succeeded");
    await expect(result).toContainText("Freed 67 GB");
    await expect(result).toContainText("2 changed files were kept.");
    await expect(result).not.toContainText("More can be cleaned");
    await expect(surface.getByTestId("storage-review-continue")).toHaveCount(0);
    expect(bodies).toEqual([{ resources: ["go_cache"] }, { resources: ["go_cache"] }]);
    await prCapture.screenshot("mobile-storage-result-finished", {
      caption: "Phone finished cleanup reports kept files as information",
    });

    await surface.getByTestId("storage-review-view-history").tap();
    await expect(surface).toBeHidden();
    await testPage.getByRole("button", { name: "Dismiss notification" }).evaluateAll((buttons) => {
      for (const button of buttons) (button as HTMLButtonElement).click();
    });
    await expect(testPage.getByTestId("toast-message")).toHaveCount(0);
    const row = testPage.getByTestId("storage-run-result-incomplete");
    await row.locator("[data-slot='accordion-trigger']").tap();
    await expect(row.getByTestId("storage-run-continue-result-incomplete")).toBeVisible();
    await row.evaluate((element) => element.scrollIntoView({ block: "center" }));
    await prCapture.screenshot("mobile-storage-history-continue", {
      caption: "Phone History explains the early stop and offers Continue",
    });

    await testPage.getByTestId("storage-review-open").tap();
    await submitStorageReviewFor(testPage, ["go_cache"], "tap");
    await expect(result).toHaveAttribute("data-status", "failed");
    await expect(result).toContainText("Cleanup failed. Nothing was removed.");
    await expect(result).toContainText("Some cache entries could not be removed.");
    await expect(result).not.toContainText("Remaining");
    await expect(result.getByText("entry_delete_failed").first()).toBeHidden();
    await prCapture.screenshot("mobile-storage-result-failed", {
      caption: "Phone failure states that nothing was removed and keeps raw codes closed",
    });
  });

  test("persistence: phone structured 503 retries once and saves the real policy", async ({
    testPage,
    apiClient,
    prCapture,
  }) => {
    await prepareStoragePersistenceDraft(apiClient, testPage, "tap");
    let attempts = 0;
    let realPatchCount = 0;
    await testPage.route("**/api/v1/system/storage/settings", async (route) => {
      if (route.request().method() !== "PATCH") {
        await route.continue();
        return;
      }
      attempts += 1;
      if (attempts === 1) {
        await route.fulfill({ status: 503, json: { code: "persistence_unavailable" } });
        return;
      }
      realPatchCount += 1;
      const response = await route.fetch();
      await route.fulfill({ response });
    });
    await testPage.clock.install();
    const firstRejection = testPage.waitForResponse(
      (response) =>
        response.url().endsWith("/api/v1/system/storage/settings") &&
        response.request().method() === "PATCH" &&
        response.status() === 503,
    );
    await testPage.getByRole("button", { name: "Save changes" }).tap();
    await firstRejection;
    const retrying = testPage.getByTestId("settings-save-status-message");
    await expect(retrying).toHaveText("Kandev is busy. Still saving…");
    await expect(retrying).toBeInViewport({ ratio: 1 });
    expect(attempts).toBe(1);
    await prCapture.screenshot("mobile-storage-save-retrying", {
      caption: "The first structured persistence rejection keeps the phone save retrying",
    });

    const successfulRetry = testPage.waitForResponse(
      (response) =>
        response.url().endsWith("/api/v1/system/storage/settings") &&
        response.request().method() === "PATCH" &&
        response.ok(),
    );
    await testPage.clock.runFor(1_000);
    await successfulRetry;
    await expect.poll(() => realPatchCount).toBe(1);
    await expect(
      testPage.getByTestId("toast-message").getByText("Storage policy saved", { exact: true }),
    ).toBeVisible();
    await expect(testPage.getByTestId("settings-floating-save")).toHaveAttribute(
      "data-status",
      "saved",
    );
    expect(attempts).toBe(2);
    const saved = (await requestStorageMaintenanceSettings(apiClient, "GET")).settings;
    expect(saved).toMatchObject({
      check_interval_hours: 1,
      idle_for_minutes: 10,
      orphan_grace_hours: 72,
      quarantine_retention_hours: 168,
    });
  });

  test("persistence: phone retry exhaustion keeps the draft and old server value", async ({
    testPage,
    apiClient,
    prCapture,
  }) => {
    const { baseline } = await prepareStoragePersistenceDraft(apiClient, testPage, "tap");
    let attempts = 0;
    const realPatchCount = 0;
    await testPage.route("**/api/v1/system/storage/settings", async (route) => {
      if (route.request().method() !== "PATCH") {
        await route.continue();
        return;
      }
      attempts += 1;
      await route.fulfill({ status: 503, json: { code: "persistence_unavailable" } });
    });
    await testPage.clock.install();
    const firstRejection = testPage.waitForResponse(
      (response) =>
        response.url().endsWith("/api/v1/system/storage/settings") &&
        response.request().method() === "PATCH" &&
        response.status() === 503,
    );
    await testPage.getByRole("button", { name: "Save changes" }).tap();
    await firstRejection;
    await expect(testPage.getByTestId("settings-save-status-message")).toHaveText(
      "Kandev is busy. Still saving…",
    );
    expect(attempts).toBe(1);
    for (const [index, delayMs] of [1_000, 2_000, 4_000, 8_000].entries()) {
      const rejection = testPage.waitForResponse(
        (response) =>
          response.url().endsWith("/api/v1/system/storage/settings") &&
          response.request().method() === "PATCH" &&
          response.status() === 503,
      );
      await testPage.clock.runFor(delayMs);
      await rejection;
      await expect.poll(() => attempts).toBe(index + 2);
    }
    const error = testPage.getByTestId("settings-save-status-message");
    await expect(error).toContainText("Kandev is busy. Your changes are not saved yet.");
    await expect(error).toBeInViewport({ ratio: 1 });
    await expect(testPage.getByTestId("storage-error")).toHaveCount(0);
    await expect(testPage.getByTestId("settings-floating-save")).toHaveAttribute(
      "data-status",
      "error",
    );
    await expect(testPage.getByRole("button", { name: "Retry save" })).toBeEnabled();
    await expect(testPage.getByTestId("storage-preset-balanced")).toHaveAttribute(
      "aria-checked",
      "true",
    );
    await expect(testPage.getByTestId("storage-policy-card")).toHaveAttribute(
      "data-settings-dirty",
      "true",
    );
    expect(attempts).toBe(5);
    expect(realPatchCount).toBe(0);
    expect((await requestStorageMaintenanceSettings(apiClient, "GET")).settings).toEqual(baseline);
    await testPage.getByRole("button", { name: "Dismiss notification" }).evaluateAll((buttons) => {
      for (const button of buttons) (button as HTMLButtonElement).click();
    });
    await expect(testPage.getByTestId("toast-message")).toHaveCount(0);
    await prCapture.screenshot("mobile-storage-save-failed", {
      caption: "After retry exhaustion the phone draft stays available for another save",
    });
  });

  test("persistence: phone successful save stays saved when policy refresh fails", async ({
    testPage,
    apiClient,
  }) => {
    await prepareStoragePersistenceDraft(apiClient, testPage, "tap");
    let realPatchCount = 0;
    let policyRefreshFailures = 0;
    let patchSaved = false;
    await testPage.route("**/api/v1/system/storage/settings", async (route) => {
      const method = route.request().method();
      if (method === "PATCH") {
        realPatchCount += 1;
        const response = await route.fetch();
        patchSaved = response.ok();
        await route.fulfill({ response });
        return;
      }
      if (method === "GET" && patchSaved && policyRefreshFailures === 0) {
        policyRefreshFailures += 1;
        await route.fulfill({ status: 503, json: { code: "persistence_unavailable" } });
        return;
      }
      await route.continue();
    });
    const saveResponse = testPage.waitForResponse(
      (response) =>
        response.url().endsWith("/api/v1/system/storage/settings") &&
        response.request().method() === "PATCH" &&
        response.ok(),
    );
    const failedPolicyResponse = testPage.waitForResponse(
      (response) =>
        response.url().endsWith("/api/v1/system/storage/settings") &&
        response.request().method() === "GET" &&
        response.status() === 503,
    );
    await testPage.getByRole("button", { name: "Save changes" }).tap();
    await saveResponse;
    await failedPolicyResponse;
    await expect(
      testPage.getByTestId("toast-message").getByText("Storage policy saved", { exact: true }),
    ).toBeVisible();
    await expect.poll(() => policyRefreshFailures).toBe(1);
    await expect(testPage.getByTestId("settings-floating-save")).toHaveAttribute(
      "data-status",
      "saved",
    );
    await expect(testPage.getByTestId("storage-policy-card")).toHaveAttribute(
      "data-settings-dirty",
      "false",
    );
    expect(realPatchCount).toBe(1);
    const saved = (await requestStorageMaintenanceSettings(apiClient, "GET")).settings;
    expect(saved).toMatchObject({
      check_interval_hours: 1,
      idle_for_minutes: 10,
      orphan_grace_hours: 72,
      quarantine_retention_hours: 168,
    });
  });

  test("pseudo: keeps phone expanded Go cache contained in dark theme", async ({
    testPage,
    prCapture,
  }) => {
    await testPage.emulateMedia({ colorScheme: "dark" });
    await testPage.goto("/settings/system/storage");
    await testPage
      .context()
      .addCookies([
        { name: "kandev_locale", value: "pseudo", url: new URL(testPage.url()).origin },
      ]);
    await testPage.reload();
    await expect(testPage.locator("html")).toHaveAttribute("lang", "pseudo");
    await openStorageRule(testPage, "go-cache");
    await expect(testPage.getByTestId("storage-go-cache-goal")).toBeVisible();
    await expect
      .poll(() =>
        testPage.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth),
      )
      .toBe(true);
    await prCapture.screenshot("mobile-storage-rule-pseudo-dark", {
      caption: "Pseudo-localized phone Go cache rule stays contained in dark theme",
      fullPage: true,
    });
  });

  test("keeps quarantine force clear reachable by touch", async ({ testPage, prCapture }) => {
    const entry = {
      id: "mobile-protected",
      resource_type: "task_workspace",
      original_path: "/tmp/mobile-protected",
      quarantine_path: "/tmp/trash/mobile-protected",
      size_bytes: 1024,
      state: "quarantined",
      quarantined_at: "2026-07-29T00:00:00Z",
      delete_after: new Date(Date.now() + 86_400_000).toISOString(),
      last_error: "",
      metadata: {},
    };
    await testPage.route("**/api/v1/system/storage/quarantine", async (route) => {
      if (route.request().method() === "GET") {
        await route.fulfill({ json: { entries: [entry] } });
        return;
      }
      expect(route.request().postDataJSON()).toEqual({ scope: "all", confirm: "DELETE ALL NOW" });
      await route.fulfill({ status: 202, json: { job_id: "mobile-force-purge" } });
    });
    await testPage.goto("/settings/system/storage");
    await testPage.getByTestId("storage-quarantine-card").scrollIntoViewIfNeeded();
    await expect(testPage.getByTestId("storage-quarantine-force-clear")).toBeVisible();
    await prCapture.screenshot("quarantine-actions", {
      caption: "Mobile quarantine keeps both cleanup actions reachable",
    });
    await testPage.getByTestId("storage-quarantine-force-clear").tap();
    await testPage
      .getByTestId("storage-quarantine-force-clear-confirm-confirmation")
      .fill("DELETE ALL NOW");
    await testPage.getByTestId("storage-quarantine-force-clear-confirm").tap();
    await expect(testPage.getByText("Forced quarantine cleanup started")).toBeVisible();
  });
});
