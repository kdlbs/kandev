import fs from "node:fs";
import { test, expect } from "../../fixtures/test-base";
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

test.describe("System storage maintenance", () => {
  test.beforeEach(async ({ testPage }) => {
    await testPage.setViewportSize({ width: 1440, height: 900 });
  });

  test("preset: changes only four timing fields, resets, saves Balanced and reloads", async ({
    testPage,
    apiClient,
    prCapture,
  }) => {
    const original = (await requestStorageMaintenanceSettings(apiClient, "GET")).settings;
    const baseline = {
      ...original,
      enabled: true,
      check_interval_hours: 24,
      idle_for_minutes: 17,
      orphan_grace_hours: 168,
      quarantine_retention_hours: 168,
      workspaces: { enabled: false, dependency_cleanup_enabled: false },
      kandev_containers: { enabled: false },
      temporary_artifacts: { enabled: false },
      go_cache: { ...original.go_cache, enabled: false, allow_cleanup_while_busy: false },
      docker: {
        ...original.docker,
        dedicated_daemon_acknowledged: false,
        build_cache_enabled: false,
        unused_images_enabled: false,
      },
    };
    await requestStorageMaintenanceSettings(apiClient, "PATCH", baseline);
    const runs: string[] = [];
    testPage.on("request", (request) => {
      if (request.method() === "POST" && request.url().endsWith("/api/v1/system/storage/run")) {
        runs.push(request.url());
      }
    });
    try {
      await testPage.goto("/settings/system/storage");
      const custom = testPage.getByTestId("storage-preset-custom");
      const aggressive = testPage.getByTestId("storage-preset-aggressive");
      const balanced = testPage.getByTestId("storage-preset-balanced");
      await expect(custom).toHaveAttribute("aria-checked", "true");
      await custom.focus();
      await testPage.keyboard.press("ArrowLeft");
      await expect(aggressive).toHaveAttribute("aria-checked", "true");
      await expect(aggressive).toBeFocused();
      await expect(testPage.getByTestId("storage-custom-schedule")).toHaveCount(0);
      await testPage.keyboard.press("End");
      await expect(custom).toHaveAttribute("aria-checked", "true");
      await expect(custom).toBeFocused();
      await expect(testPage.getByTestId("storage-custom-schedule")).toBeVisible();
      await expect(testPage.getByTestId("storage-check-interval")).toHaveValue("1");
      await expect(testPage.getByTestId("storage-idle-period")).toHaveValue("2");
      await testPage.keyboard.press("Home");
      await expect(testPage.getByTestId("storage-preset-conservative")).toHaveAttribute(
        "aria-checked",
        "true",
      );
      await testPage.keyboard.press("ArrowRight");
      await expect(balanced).toHaveAttribute("aria-checked", "true");
      await expect(balanced).toBeFocused();
      await testPage.getByRole("button", { name: "Reset" }).click();
      await expect(custom).toHaveAttribute("aria-checked", "true");
      await expect(custom).toHaveAttribute("tabindex", "0");
      await expect(testPage.getByTestId("storage-check-interval")).toHaveValue("24");
      await testPage.getByTestId("storage-preset-aggressive").click();
      await expect(aggressive).toHaveAttribute("aria-checked", "true");
      await custom.click();
      await expect(custom).toHaveAttribute("aria-checked", "true");
      await expect(testPage.getByTestId("storage-custom-schedule")).toBeVisible();
      await expect(testPage.getByTestId("storage-check-interval")).toHaveValue("1");
      await expect(testPage.getByTestId("storage-idle-period")).toHaveValue("2");
      await testPage.getByRole("button", { name: "Reset" }).click();
      await expect(custom).toHaveAttribute("aria-checked", "true");
      for (const preset of ["conservative", "balanced", "aggressive"]) {
        await testPage.getByTestId(`storage-preset-${preset}`).click();
        await expect(testPage.getByTestId(`storage-preset-${preset}`)).toHaveAttribute(
          "aria-checked",
          "true",
        );
      }
      await testPage.getByTestId("storage-preset-conservative").click();
      await testPage.getByRole("button", { name: "Reset" }).click();
      await expect(testPage.getByTestId("storage-preset-custom")).toHaveAttribute(
        "aria-checked",
        "true",
      );
      await testPage.getByTestId("storage-preset-balanced").click();
      await expect(testPage.getByTestId("storage-schedule-summary")).toContainText("Checks 1 hour");
      await prCapture.screenshot("storage-preset", {
        caption: "Desktop Balanced preset shows the schedule summary before save",
      });
      await testPage.getByRole("button", { name: "Save changes" }).click();
      await expect(
        testPage.getByTestId("toast-message").getByText("Storage policy saved", { exact: true }),
      ).toBeVisible();
      const saved = (await requestStorageMaintenanceSettings(apiClient, "GET")).settings;
      expect(saved).toEqual({
        ...baseline,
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
      await testPage.getByTestId("storage-preset-balanced").focus();
      await testPage.keyboard.press("End");
      await expect(testPage.getByTestId("storage-preset-custom")).toHaveAttribute(
        "aria-checked",
        "true",
      );
      await expect(testPage.getByTestId("storage-custom-schedule")).toBeVisible();
      await expect(testPage.getByTestId("storage-check-interval")).toHaveValue("1");
      await expect(testPage.getByTestId("storage-idle-period")).toHaveValue("10");
      expect(runs).toEqual([]);
    } finally {
      await restoreStorageMaintenanceSettings(apiClient, original);
    }
  });

  test("rules: expanded controls stay inset, aligned and usable through collapse", async ({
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
        unused_images_enabled: false,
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
    await testPage.setViewportSize({ width: 1390, height: 900 });
    await mockStorageMaintenanceRuns(testPage, []);
    await testPage.goto("/settings/system/storage");
    await openStorageRule(testPage, "go-cache");
    const content = testPage.getByTestId("storage-rule-go-cache-content");
    const advancedBox = await content.getByTestId("storage-go-cache-advanced").boundingBox();
    const reviewBox = await content.getByTestId("storage-go-cache-review-cleanup").boundingBox();
    expect(advancedBox).not.toBeNull();
    expect(reviewBox).not.toBeNull();
    expect(Math.abs(advancedBox!.y - reviewBox!.y)).toBeLessThanOrEqual(2);
    expect(reviewBox!.x).toBeGreaterThan(advancedBox!.x);
    await expect(testPage.getByTestId("storage-rule-go-cache-trigger")).toContainText("84 GB");
    await expect(content.getByTestId("storage-go-cache-max")).toHaveValue("60");
    await expect(content.getByTestId("storage-go-cache-goal")).toContainText("45 GB");
    await expect(content.getByTestId("storage-go-cache-busy-warning")).toContainText(
      "Cache deletion is permanent.",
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
    const maximum = content.getByTestId("storage-go-cache-max");
    const maximumBox = await maximum.boundingBox();
    const maximumLabelBox = await content
      .locator('label[for="storage-go-cache-max"]')
      .boundingBox();
    expect(maximumBox).not.toBeNull();
    expect(maximumLabelBox).not.toBeNull();
    expect(maximumBox!.x).toBeGreaterThan(maximumLabelBox!.x);

    const managedSwitch = content.getByTestId("storage-go-cache-enabled");
    const busySwitch = content.getByTestId("storage-go-cache-allow-busy");
    const checkedTrack = await storageSwitchPaint(managedSwitch);
    expect(checkedTrack.trackWidth).toBe("28px");
    expect(Number.parseFloat(checkedTrack.trackHeight)).toBeCloseTo(16.6, 1);
    expect(checkedTrack.rootBackgroundAlpha).toBe(0);
    await managedSwitch.click();
    const uncheckedManagedTrack = await storageSwitchPaint(managedSwitch);
    expect(uncheckedManagedTrack.trackWidth).toBe(checkedTrack.trackWidth);
    expect(uncheckedManagedTrack.trackHeight).toBe(checkedTrack.trackHeight);
    expect(uncheckedManagedTrack.trackBackground).not.toBe(checkedTrack.trackBackground);
    await prCapture.screenshot("storage-switch-off", {
      caption: "Desktop settings switch keeps its single 28px track when off",
    });
    await managedSwitch.click();
    const checkedBusyTrack = await storageSwitchPaint(busySwitch);
    await busySwitch.click();
    const uncheckedBusyTrack = await storageSwitchPaint(busySwitch);
    expect(uncheckedBusyTrack.trackWidth).toBe(checkedBusyTrack.trackWidth);
    expect(uncheckedBusyTrack.trackHeight).toBe(checkedBusyTrack.trackHeight);
    expect(uncheckedBusyTrack.trackBackground).not.toBe(checkedBusyTrack.trackBackground);
    await busySwitch.click();

    await content.getByTestId("storage-go-cache-advanced").click();
    await expect(content.getByTestId("storage-go-cache-adopt-path")).toHaveValue(adopted);
    await expect(content.getByTestId("storage-go-cache-adopt")).toBeVisible();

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
    await content.scrollIntoViewIfNeeded();
    await prCapture.screenshot("storage-rule-long-path-320", {
      caption: "Long managed Go cache path wraps at 320 pixels without clipping",
      fullPage: true,
    });
    const overflow = await content.evaluate((element) => {
      const bounds = element.getBoundingClientRect();
      const offenders = Array.from(element.querySelectorAll<HTMLElement>("*"))
        .map((child) => {
          const childBounds = child.getBoundingClientRect();
          return {
            testId: child.dataset.testid,
            tag: child.tagName,
            text: child.textContent?.trim().slice(0, 80),
            scrollWidth: child.scrollWidth,
            clientWidth: child.clientWidth,
            left: Math.round(childBounds.left),
            right: Math.round(childBounds.right),
          };
        })
        .filter(
          (child) =>
            child.scrollWidth > child.clientWidth + 1 ||
            child.left < Math.round(bounds.left) ||
            child.right > Math.round(bounds.right),
        );
      return {
        scrollWidth: element.scrollWidth,
        clientWidth: element.clientWidth,
        offenders,
      };
    });
    expect(overflow.scrollWidth, JSON.stringify(overflow)).toBeLessThanOrEqual(
      overflow.clientWidth,
    );
    await testPage.setViewportSize({ width: 1440, height: 900 });

    await prCapture.screenshot("go-cache-expanded", {
      caption: "Expanded Go cache separates usage, trigger, 15 GB goal and adoption",
    });
    await testPage.emulateMedia({ colorScheme: "dark" });
    await prCapture.screenshot("storage-rule-expanded-dark", {
      caption: "Expanded Go cache rule remains readable in the dark theme",
    });
    await testPage.emulateMedia({ colorScheme: "light" });
    for (const rule of ["workspaces", "dependencies", "temporary-artifacts", "quarantine"]) {
      await openStorageRule(testPage, rule);
      await expect(testPage.getByTestId(`storage-rule-${rule}-content`)).toBeVisible();
    }
    const folders = testPage.getByTestId("storage-dependency-folders");
    await expect(folders).not.toHaveAttribute("open", "");
    await expect(testPage.getByTestId("storage-workspace-dependencies-enabled")).toHaveAttribute(
      "data-state",
      "unchecked",
    );
    await testPage.getByTestId("storage-dependency-folders-trigger").click();
    await expect(folders).toHaveAttribute("open", "");
    await expect(
      testPage.getByTestId("storage-dependency-allowlist").getByText("node_modules", {
        exact: true,
      }),
    ).toBeVisible();
    await expect(testPage.getByTestId("storage-workspace-dependencies-enabled")).toHaveAttribute(
      "data-state",
      "unchecked",
    );
    await prCapture.screenshot("storage-dependency-folders", {
      caption: "Desktop dependency names remain behind a counted disclosure",
    });

    await openStorageRule(testPage, "docker");
    const keepBytes = testPage.getByTestId("storage-docker-build-cache-keep-bytes");
    await keepBytes.fill("20");
    await testPage.getByTestId("storage-rule-docker-trigger").click();
    await expect(testPage.getByTestId("storage-rule-docker-content")).toHaveCount(0);
    await testPage.getByTestId("storage-rule-docker-trigger").click();
    await expect(testPage.getByTestId("storage-docker-build-cache-keep-bytes")).toHaveValue("20");
    await prCapture.screenshot("storage-docker-draft-collapse", {
      caption: "Desktop Docker numeric draft remains after collapsing and reopening its rule",
    });
  });

  test("invalid: reveals custom interval error, retains draft and saves after correction", async ({
    testPage,
    apiClient,
    prCapture,
  }) => {
    const original = (await requestStorageMaintenanceSettings(apiClient, "GET")).settings;
    const baseline = {
      ...original,
      enabled: true,
      check_interval_hours: 24,
      idle_for_minutes: 10,
      orphan_grace_hours: 168,
      quarantine_retention_hours: 168,
    };
    await requestStorageMaintenanceSettings(apiClient, "PATCH", baseline);
    try {
      await testPage.goto("/settings/system/storage");
      await expect(testPage.getByTestId("storage-custom-schedule")).toBeVisible();
      await testPage.getByTestId("storage-check-interval").fill("0");
      await testPage.getByTestId("storage-idle-period").fill("12");
      await openStorageRule(testPage, "go-cache");
      await testPage.getByTestId("storage-rule-go-cache-trigger").click();
      await testPage.getByRole("button", { name: "Save changes" }).click();
      await expect(testPage.getByTestId("storage-custom-schedule")).toBeVisible();
      const interval = testPage.getByTestId("storage-check-interval");
      await expect(interval).toBeFocused();
      await expect(interval).toHaveAttribute("aria-invalid", "true");
      await expect(testPage.getByText("Choose 1 to 168 hours.")).toBeVisible();
      await expect(testPage.getByTestId("storage-idle-period")).toHaveValue("12");
      await prCapture.screenshot("storage-invalid", {
        caption: "Invalid custom interval opens the schedule error and keeps the draft",
      });
      await interval.fill("12");
      await testPage.getByRole("button", { name: "Save changes" }).click();
      await expect(
        testPage.getByTestId("toast-message").getByText("Storage policy saved", { exact: true }),
      ).toBeVisible();
      const saved = (await requestStorageMaintenanceSettings(apiClient, "GET")).settings;
      expect(saved.check_interval_hours).toBe(12);
      expect(saved.idle_for_minutes).toBe(12);
    } finally {
      await restoreStorageMaintenanceSettings(apiClient, original);
    }
  });

  test("no-dispatch: dirty policy, empty selection, cancel and revoked authority never post cleanup", async ({
    testPage,
    prCapture,
  }) => {
    const requests: string[] = [];
    const overview = await mockStorageAnalysisBarsOverview(testPage);
    overview.setSnapshot(
      storageBarsSnapshot({
        goCache: 84 * GIB,
        goCacheCleanupEligible: 84 * GIB,
      }),
    );
    await testPage.route("**/api/v1/system/storage/run", async (route) => {
      requests.push(JSON.stringify(route.request().postDataJSON()));
      await route.fulfill({ status: 500, json: { error: "must not dispatch" } });
    });
    await testPage.goto("/settings/system/storage");
    await openStorageRule(testPage, "workspaces");
    await testPage.getByTestId("storage-orphan-grace").fill("200");
    await expect(testPage.getByTestId("storage-review-dirty-hint")).toContainText(
      "Save or reset to review cleanup.",
    );
    await expect(testPage.getByTestId("storage-review-open")).toBeDisabled();
    await testPage.getByRole("button", { name: "Reset" }).click();
    await expect(testPage.getByTestId("storage-review-open")).toBeEnabled();
    const invoker = testPage.getByTestId("storage-review-open");
    await invoker.focus();
    await openStorageReview(testPage);
    const dialog = testPage.getByTestId("storage-review-dialog");
    await dialog.getByTestId("storage-review-option-go_cache").click();
    await expect(dialog.getByTestId("storage-review-confirm")).toBeDisabled();
    await prCapture.screenshot("storage-review-no-dispatch", {
      caption: "Empty review selection disables Clean selected without dispatching",
    });
    await testPage.keyboard.press("Escape");
    await expect(dialog).toBeHidden();
    await expect(invoker).toBeFocused();
    await openStorageReview(testPage);
    await setStoreRole(testPage, "member");
    await expect(
      testPage.getByTestId("storage-review-dialog").getByTestId("storage-review-confirm"),
    ).toBeDisabled();
    await testPage
      .getByTestId("storage-review-dialog")
      .getByTestId("storage-review-cancel")
      .click();
    await setStoreRole(testPage, "admin");
    expect(requests).toEqual([]);
  });

  test("scoped: dispatches only go_cache once, handles busy cancel and a fresh attempt", async ({
    testPage,
    prCapture,
  }) => {
    const bodies: Array<{ resources?: string[]; force?: boolean }> = [];
    const overview = await mockStorageAnalysisBarsOverview(testPage);
    overview.setSnapshot(
      storageBarsSnapshot({
        goCache: 84 * GIB,
        goCacheCleanupEligible: 84 * GIB,
      }),
    );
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
      await route.fulfill({ status: 202, json: { job_id: "scoped-go-cache" } });
    });
    await testPage.route("**/api/v1/system/jobs/scoped-go-cache", (route) =>
      route.fulfill({
        json: {
          id: "scoped-go-cache",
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
    await openStorageReview(testPage);
    let dialog = testPage.getByTestId("storage-review-dialog");
    await dialog.getByTestId("storage-review-confirm").click();
    await expect(dialog.getByTestId("storage-review-busy")).toContainText(
      "A test command is running",
    );
    await expect(dialog.getByTestId("storage-review-option-workspaces")).toBeDisabled();
    await expect(dialog.getByTestId("storage-review-option-go_cache")).toBeChecked();
    await expect(dialog.getByTestId("storage-review-option-go_cache")).toBeDisabled();
    await prCapture.screenshot("storage-review-busy", {
      caption: "Busy review keeps immutable Go selection and allows explicit force run",
    });
    await dialog.getByTestId("storage-review-cancel").click();
    await expect(dialog).toBeHidden();
    await openStorageReview(testPage);
    dialog = testPage.getByTestId("storage-review-dialog");
    await dialog.getByTestId("storage-review-confirm").click();
    await expect(dialog.getByTestId("storage-review-result")).toHaveAttribute(
      "data-status",
      "unavailable",
    );
    expect(bodies).toEqual([{ resources: ["go_cache"] }, { resources: ["go_cache"] }]);
  });

  test("zero: reports persisted Go zero consistently across outcome, History and overview", async ({
    testPage,
    apiClient,
    prCapture,
  }) => {
    const original = (await requestStorageMaintenanceSettings(apiClient, "GET")).settings;
    const unknownSnapshot = storageBarsSnapshot();
    unknownSnapshot.go_cache = { path: "/data/cache/go-build", owned: true, enabled: true };
    const analysis = await mockStorageAnalysisBarsOverview(testPage);
    analysis.setSnapshot(unknownSnapshot);
    const zeroRun = { ...storageZeroGoCacheRun(), id: "storage-zero-run" };
    let runs: ReturnType<typeof storageMaintenanceHistoryRuns> = [];
    const bodies: Array<Record<string, unknown>> = [];
    await testPage.route("**/api/v1/system/storage/runs**", async (route) => {
      if (route.request().method() !== "GET") return route.continue();
      await route.fulfill({ json: { runs } });
    });
    await testPage.route("**/api/v1/system/storage/run", async (route) => {
      bodies.push(route.request().postDataJSON());
      runs = [zeroRun, ...storageMaintenanceHistoryRuns()];
      await route.fulfill({ status: 202, json: { job_id: "storage-zero-run" } });
    });
    await testPage.route("**/api/v1/system/jobs/storage-zero-run", (route) =>
      route.fulfill({
        json: {
          id: "storage-zero-run",
          kind: "storage-cleanup",
          state: "succeeded",
          started_at: new Date().toISOString(),
        },
      }),
    );

    try {
      await testPage.goto("/settings/system/storage");
      await openStorageReview(testPage);
      const dialog = testPage.getByTestId("storage-review-dialog");
      await expect(dialog.getByTestId("storage-review-estimate-go_cache")).toHaveText(
        "Not measured",
      );
      await expect(dialog.getByTestId("storage-review-option-go_cache")).toBeChecked();
      await prCapture.screenshot("zero-unknown-review-desktop", {
        caption: "Desktop review keeps Go selectable before a fresh measurement",
      });
      await confirmStorageReview(testPage);
      await expect(dialog.getByTestId("storage-review-result")).toHaveAttribute(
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
      await prCapture.screenshot("zero-outcome-desktop", {
        caption: "Desktop outcome reports Go zero and its saved trigger without a success check",
      });

      await dialog.getByTestId("storage-review-view-history").click();
      const zeroRow = testPage.getByTestId(`storage-run-${zeroRun.id}`);
      await expect(zeroRow.locator("[data-slot='accordion-trigger']")).toHaveAttribute(
        "aria-expanded",
        "true",
      );
      const zeroResult = zeroRow.getByTestId("storage-go-cache-result");
      await expect(zeroResult).toBeVisible();
      await expect(zeroResult).toContainText("Measured 24.37 GB. Trigger 25 GB.");
      await zeroResult.evaluate((element) => element.scrollIntoView({ block: "center" }));
      await prCapture.screenshot("zero-history-desktop", {
        caption: "Desktop History shows the same Go measurement and historical trigger",
        fullPage: true,
      });
      const partialRow = testPage.getByTestId("storage-run-history-partial");
      await partialRow.scrollIntoViewIfNeeded();
      await partialRow.locator("[data-slot='accordion-trigger']").click();
      await expect(partialRow.getByTestId("storage-go-cache-explanation")).toContainText(
        "Some cache entries changed during cleanup.",
      );
      await prCapture.screenshot("partial-history-desktop", {
        caption: "Desktop partial cleanup retains its warning beside measured Go facts",
      });

      await openAllDiskUsage(testPage);
      await testPage.getByTestId("storage-resource-go-cache-trigger").click();
      await expect(testPage.getByTestId("storage-go-cache-inline-result")).toContainText(
        "Measured 24.37 GB. Trigger 25 GB.",
      );
      await prCapture.screenshot("zero-overview-desktop", {
        caption: "Desktop All disk usage shows the same Go measurement and historical trigger",
      });

      await requestStorageMaintenanceSettings(apiClient, "PATCH", {
        ...original,
        go_cache: { ...original.go_cache, max_bytes: 40 * GIB },
      });
      await testPage.reload();
      await expect(testPage.getByTestId("storage-cleanup-outcome")).toContainText(
        "Measured 24.37 GB. Trigger 25 GB.",
      );
    } finally {
      await restoreStorageMaintenanceSettings(apiClient, original);
    }
  });

  // @covers AC-SYSTEM-PAGE-STORAGE-CONTROLS-001.3
  test("outcome: mixed cleanup labels positive Go reclamation", async ({ testPage, prCapture }) => {
    const mixedRun = storageMixedPositiveGoCacheRun();
    await mockStorageMaintenanceRuns(testPage, [mixedRun]);

    await testPage.goto("/settings/system/storage");
    const outcome = testPage.getByTestId("storage-cleanup-outcome");
    await expect(outcome).toContainText("Go build cache: Removed 4 GB");
    await expect(outcome).not.toContainText("Removed 6 GB");
    await prCapture.screenshot("storage-mixed-positive-outcome", {
      caption: "Desktop mixed cleanup labels the 4 GB amount as Go cache reclamation",
    });

    await testPage.getByTestId("storage-cleanup-history-link").click();
    const row = testPage.getByTestId(`storage-run-${mixedRun.id}`);
    await expect(row.locator("[data-slot='accordion-trigger']")).toHaveAttribute(
      "aria-expanded",
      "true",
    );
    const result = row.getByTestId("storage-go-cache-result");
    await expect(result).toBeVisible();
    await expect(row.getByTestId("storage-go-cache-removed")).toContainText("Removed: 4 GB");
    await expect(result).not.toContainText("Removed: 6 GB");
  });

  // @covers AC-SYSTEM-PAGE-STORAGE-CONTROLS-001.3
  test("outcome: keeps skipped provider work in the generic zero-byte result", async ({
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
    await prCapture.screenshot("storage-zero-skipped-outcome", {
      caption: "Desktop zero Go reclamation stays generic when workspace cleanup was skipped",
    });

    await testPage.getByTestId("storage-cleanup-history-link").click();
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
    await prCapture.screenshot("storage-zero-skipped-history", {
      caption: "Desktop History keeps Go measurements and the skipped workspace reason",
      fullPage: true,
    });
  });

  // @covers AC-SYSTEM-PAGE-STORAGE-CONTROLS-003.3
  test("review: refresh removes Go from global and rule selections at the saved trigger", async ({
    testPage,
    apiClient,
    prCapture,
  }) => {
    await testPage.setViewportSize({ width: 1390, height: 900 });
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
      await route.fulfill({ status: 202, json: { job_id: "storage-review-refresh" } });
    });
    await testPage.route("**/api/v1/system/jobs/storage-review-refresh", (route) =>
      route.fulfill({
        json: {
          id: "storage-review-refresh",
          kind: "storage-cleanup",
          state: "succeeded",
          started_at: new Date().toISOString(),
        },
      }),
    );

    try {
      await testPage.goto("/settings/system/storage");
      await openStorageReview(testPage);
      let dialog = testPage.getByTestId("storage-review-dialog");
      await expect(dialog.getByTestId("storage-review-option-go_cache")).toBeDisabled();
      await expect(dialog.getByTestId("storage-review-estimate-go_cache")).toHaveText(
        "Estimated 0 GB",
      );
      await expect(dialog.getByTestId("storage-review-row-go_cache")).toContainText(
        "24.42 GB eligible. Trigger 25 GB.",
      );
      await prCapture.screenshot("storage-review-within-limit", {
        caption: "Desktop review disables Go and shows eligible size against the saved trigger",
      });
      await dialog.getByTestId("storage-review-cancel").click();

      await openStorageRule(testPage, "go-cache");
      await openStorageReview(testPage, "storage-go-cache-review-cleanup");
      dialog = testPage.getByTestId("storage-review-dialog");
      await expect(dialog.getByTestId("storage-review-option-go_cache")).toBeDisabled();
      await dialog.getByTestId("storage-review-cancel").click();

      const unknown = storageBarsSnapshot();
      unknown.go_cache = { path: "/data/cache/go-build", owned: true, enabled: true };
      overview.setSnapshot(unknown);
      await testPage.reload();
      await openStorageReview(testPage);
      dialog = testPage.getByTestId("storage-review-dialog");
      await expect(dialog.getByTestId("storage-review-estimate-go_cache")).toHaveText(
        "Not measured",
      );
      await expect(dialog.getByTestId("storage-review-option-go_cache")).toBeEnabled();
      await prCapture.screenshot("storage-review-unknown", {
        caption: "Desktop review leaves Go selectable before a fresh measurement",
      });
      await dialog.getByTestId("storage-review-cancel").click();

      const unowned = storageBarsSnapshot();
      unowned.go_cache = { path: "/data/cache/go-build", owned: false, size_bytes: 30 * GIB };
      overview.setSnapshot(unowned);
      await testPage.reload();
      await openStorageReview(testPage);
      dialog = testPage.getByTestId("storage-review-dialog");
      await expect(dialog.getByTestId("storage-review-option-go_cache")).toBeDisabled();
      await expect(dialog.getByTestId("storage-review-row-go_cache")).toContainText(
        "Only a Kandev-owned Go build cache can be cleaned.",
      );
      await prCapture.screenshot("storage-review-unowned", {
        caption: "Desktop review blocks a fresh ownership denial with its reason",
      });
      await dialog.getByTestId("storage-review-cancel").click();

      overview.setSnapshot(
        storageBarsSnapshot({ goCache: 84 * GIB, goCacheCleanupEligible: 84 * GIB }),
      );
      await testPage.reload();
      await openStorageReview(testPage);
      dialog = testPage.getByTestId("storage-review-dialog");
      await expect(dialog.getByTestId("storage-review-option-go_cache")).toBeEnabled();
      await expect(dialog.getByTestId("storage-review-estimate-go_cache")).toContainText(
        "Estimated",
      );
      await dialog.getByTestId("storage-review-option-workspaces").click();
      await prCapture.screenshot("storage-review-eligible", {
        caption: "Desktop review allows the Go estimate above its saved trigger",
      });

      overview.setSnapshot(below);
      await testPage
        .getByTestId("storage-analyze")
        .evaluate((element) => (element as HTMLButtonElement).click());
      await expect(dialog.getByTestId("storage-review-option-go_cache")).toBeDisabled();
      await expect(dialog.getByTestId("storage-review-estimate-go_cache")).toHaveText(
        "Estimated 0 GB",
      );
      await prCapture.screenshot("storage-review-refreshed", {
        caption: "Fresh below-trigger analysis disables Go while preserving the other selection",
      });
      await dialog.getByTestId("storage-review-confirm").click();
      await expect(dialog.getByTestId("storage-review-result")).toHaveAttribute(
        "data-status",
        "unavailable",
      );
      expect(bodies).toEqual([{ resources: ["workspaces"] }]);
    } finally {
      await restoreStorageMaintenanceSettings(apiClient, original);
    }
  });

  test("review: scheduled refresh reconciles sole and mixed selections", async ({
    testPage,
    apiClient,
    prCapture,
  }) => {
    await testPage.setViewportSize({ width: 1390, height: 900 });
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
      await route.fulfill({ status: 202, json: { job_id: "storage-live-selection" } });
    });
    await testPage.route("**/api/v1/system/jobs/storage-live-selection", (route) =>
      route.fulfill({
        json: {
          id: "storage-live-selection",
          kind: "storage-cleanup",
          state: "succeeded",
          started_at: new Date().toISOString(),
        },
      }),
    );

    try {
      await testPage.goto("/settings/system/storage");
      await openStorageReview(testPage);
      let dialog = testPage.getByTestId("storage-review-dialog");
      let goOption = dialog.getByTestId("storage-review-option-go_cache");
      await expect(goOption).toBeChecked();
      overview.setSnapshot(belowTrigger);
      overview.setRefreshDueAt(null);
      const soleRefresh = overview.holdNextOverviewRefresh();
      await soleRefresh.started;
      soleRefresh.release();
      await expect(goOption).toBeDisabled();
      await expect(goOption).not.toBeChecked();
      await expect(dialog.getByTestId("storage-review-confirm")).toBeDisabled();
      await prCapture.screenshot("storage-review-live-sole-selection", {
        caption: "A fresh below-trigger result clears the sole Go selection and disables cleanup",
      });
      expect(bodies).toEqual([]);

      overview.setSnapshot(eligible);
      overview.setRefreshDueAt(null);
      await testPage
        .getByTestId("storage-analyze")
        .evaluate((element) => (element as HTMLButtonElement).click());
      await expect(goOption).toBeEnabled();
      await expect(goOption).not.toBeChecked();
      await expect(dialog.getByTestId("storage-review-confirm")).toBeDisabled();
      await dialog.getByTestId("storage-review-cancel").click();

      const mixedEligible = storageBarsSnapshot({
        goCache: 33 * GIB,
        goCacheCleanupEligible: 33 * GIB,
      });
      overview.setSnapshot(mixedEligible);
      overview.setRefreshDueAt(new Date(Date.now() + 15_000).toISOString());
      await testPage.reload();
      await openStorageReview(testPage);
      dialog = testPage.getByTestId("storage-review-dialog");
      goOption = dialog.getByTestId("storage-review-option-go_cache");
      await expect(goOption).toBeChecked();
      await dialog.getByTestId("storage-review-option-workspaces").click();
      await expect(goOption).toBeChecked();
      overview.setSnapshot(belowTrigger);
      overview.setRefreshDueAt(null);
      const mixedRefresh = overview.holdNextOverviewRefresh();
      await mixedRefresh.started;
      mixedRefresh.release();
      await expect(goOption).toBeDisabled();
      await expect(goOption).not.toBeChecked();
      await expect(dialog.getByTestId("storage-review-option-workspaces")).toBeChecked();
      await expect(dialog.getByTestId("storage-review-confirm")).toBeEnabled();
      await prCapture.screenshot("storage-review-live-mixed-selection", {
        caption: "A fresh below-trigger result removes Go and keeps the selected workspace scope",
      });
      await dialog.getByTestId("storage-review-confirm").click();
      await expect(dialog.getByTestId("storage-review-result")).toHaveAttribute(
        "data-status",
        "unavailable",
      );
      expect(bodies).toEqual([{ resources: ["workspaces"] }]);
    } finally {
      await restoreStorageMaintenanceSettings(apiClient, original);
    }
  });

  // @covers AC-SYSTEM-PAGE-STORAGE-CONTROLS-003.3
  test("review: scheduled refresh revokes busy force and restores focus after repeated busy", async ({
    testPage,
    apiClient,
    prCapture,
  }) => {
    await testPage.setViewportSize({ width: 1390, height: 900 });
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
      const dialog = testPage.getByTestId("storage-review-dialog");
      await dialog.getByTestId("storage-review-confirm").click();
      await expect(dialog.getByTestId("storage-review-run-anyway")).toBeVisible();
      overview.setSnapshot(unowned);
      overview.setRefreshDueAt(null);
      const refresh = overview.holdNextOverviewRefresh();
      await refresh.started;
      refresh.release();
      await expect(dialog.getByTestId("storage-review-busy")).toHaveCount(0, { timeout: 15_000 });
      await expect(dialog.getByTestId("storage-review-run-anyway")).toHaveCount(0);
      await expect(dialog.getByTestId("storage-review-option-go_cache")).not.toBeChecked();
      await expect(dialog.getByTestId("storage-review-confirm")).toBeDisabled();
      expect(bodies).toEqual([{ resources: ["go_cache"] }]);
      await prCapture.screenshot("storage-review-busy-denied", {
        caption: "A fresh ownership denial removes the stale busy override and disables cleanup",
      });

      overview.setSnapshot(eligible);
      overview.setRefreshDueAt(null);
      await testPage
        .getByTestId("storage-analyze")
        .evaluate((element) => (element as HTMLButtonElement).click());
      const goOption = dialog.getByTestId("storage-review-option-go_cache");
      await expect(goOption).toBeEnabled();
      await expect(goOption).not.toBeChecked();
      await goOption.click();
      await dialog.getByTestId("storage-review-confirm").click();
      await expect(dialog.getByTestId("storage-review-run-anyway")).toBeVisible();
      await prCapture.screenshot("storage-review-busy-recovered", {
        caption: "Fresh ownership and eligibility allow a new explicit busy confirmation",
      });
      await dialog.getByTestId("storage-review-cancel").click();
      await expect(dialog).toBeHidden();
      await expect(invoker).toBeFocused();
      expect(bodies).toEqual([{ resources: ["go_cache"] }, { resources: ["go_cache"] }]);
    } finally {
      await restoreStorageMaintenanceSettings(apiClient, original);
    }
  });

  test("storage-journey: analyze, save preset, review Go alone and read back history and files", async ({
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
      await goCacheEnabled.click();
      await expect(goCacheEnabled).toBeChecked();
      await expect(goCacheEnabled).toHaveAttribute("data-settings-dirty", "true");
      await expect(testPage.getByTestId("storage-go-cache-path-choice")).toContainText(cache.path);
      await expect(testPage.getByTestId("storage-go-cache-path-choice")).toContainText(
        "share this cache",
      );
      await testPage
        .getByTestId("storage-go-cache-path-choice")
        .evaluate((element) => element.scrollIntoView({ block: "center" }));
      await expect(goCacheEnabled).toBeInViewport();
      await expect(testPage.getByTestId("storage-go-cache-path-choice")).toBeInViewport();
      await prCapture.screenshot("storage-overview-detected-cache", {
        caption: "Detected Go cache is enabled with its path and shared deletion note before save",
      });
      await testPage.getByTestId("storage-preset-balanced").click();
      await testPage.getByRole("button", { name: "Save changes" }).click();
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
      const savedReview = testPage.getByTestId("storage-review-dialog");
      await expect(savedReview.getByTestId("storage-review-option-go_cache")).toBeEnabled();
      await savedReview.getByRole("button", { name: "Cancel" }).click();
      await testPage.reload();
      await expect(testPage.getByTestId("storage-preset-balanced")).toHaveAttribute(
        "aria-checked",
        "true",
      );
      await testPage.getByTestId("storage-analyze").click();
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
      await openStorageReview(testPage);
      const dialog = testPage.getByTestId("storage-review-dialog");
      await expect(dialog.getByTestId("storage-review-option-go_cache")).toBeChecked();
      await expect(dialog.getByTestId("storage-review-estimate-go_cache")).toContainText(
        "Estimated",
      );
      await prCapture.screenshot("storage-journey-review", {
        caption: "Review cleanup shows the scoped Go cache estimate before permanent deletion",
      });
      await submitStorageReviewFor(testPage, ["go_cache"]);
      await expect(dialog.getByTestId("storage-review-result")).toHaveAttribute(
        "data-status",
        "succeeded",
      );
      await expect(dialog.getByTestId("storage-review-title")).toBeFocused();
      expect(savedBodies.length).toBeGreaterThan(0);
      for (const body of savedBodies) {
        expect(body).toMatchObject({ resources: ["go_cache"] });
      }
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
      await row.locator("[data-slot='accordion-trigger']").click();
      await expect(row.getByTestId("storage-go-cache-result")).toContainText("Removed: 16 GB");
      await testPage.getByTestId("storage-cleanup-history-link").click();

      const simulatedOverview = await mockStorageAnalysisBarsOverview(testPage);
      simulatedOverview.setSnapshot(
        storageBarsSnapshot({ goCache: 84 * GIB, goCacheCleanupEligible: 84 * GIB }),
      );
      await testPage.reload();
      const incompleteJobId = "storage-journey-incomplete-desktop";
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
      await openStorageReview(testPage);
      await submitStorageReviewFor(testPage, ["go_cache"]);
      const resultDialog = testPage.getByTestId("storage-review-dialog");
      const result = resultDialog.getByTestId("storage-review-result");
      await expect(result).toHaveAttribute("data-status", "incomplete");
      await expect(result.getByTestId("storage-review-outcome")).toContainText(
        "More can be cleaned",
      );
      await expect(result.getByTestId("storage-review-freed")).toHaveText("Freed 30.5 GB");
      await expect(result.getByTestId("storage-go-cache-remaining")).toContainText("85.7 GB");
      await expect(result.getByTestId("storage-go-cache-explanation")).toContainText(
        "Cleanup reached its time limit",
      );
      await expect(resultDialog.getByTestId("storage-review-option-go_cache")).toHaveCount(0);
      await expect(resultDialog.getByTestId("storage-review-permanent-notice")).toHaveCount(0);
      await expect(resultDialog.getByTestId("storage-review-view-history")).toBeVisible();
      await expect(resultDialog.getByTestId("storage-review-close")).toBeVisible();
      await expect(resultDialog.getByTestId("storage-review-continue")).toBeVisible();
      expect(
        await resultDialog
          .getByTestId("storage-review-footer")
          .locator("button")
          .evaluateAll((buttons) => buttons.map((button) => button.getAttribute("data-testid"))),
      ).toEqual(["storage-review-view-history", "storage-review-close", "storage-review-continue"]);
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
      await prCapture.screenshot("storage-result-incomplete", {
        caption:
          "Desktop incomplete cleanup result shows reclaimed space, the time limit and next actions",
      });
    } finally {
      try {
        await restoreStorageMaintenanceSettingsAndAdoption(apiClient, backend.tmpDir, original);
      } finally {
        await releaseGoCacheEnv();
      }
      if (fs.existsSync(cache.artifact)) fs.rmSync(cache.artifact, { force: true });
    }
  });

  // @covers AC-SYSTEM-PAGE-CLEANUP-RELIABILITY-003.1
  // @covers AC-SYSTEM-PAGE-CLEANUP-RELIABILITY-003.2
  test("result: desktop continues an early stop to a finished result and explains a failure", async ({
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
    await testPage.getByTestId("storage-review-open").click();
    await submitStorageReviewFor(testPage, ["go_cache"]);

    const surface = testPage.getByTestId("storage-review-dialog");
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
    await prCapture.screenshot("storage-result-more", {
      caption: "Desktop early stop shows freed space first and Continue as the main action",
    });

    await surface.getByTestId("storage-review-continue").click();
    await expect(result).toHaveAttribute("data-status", "succeeded");
    await expect(result).toContainText("Freed 67 GB");
    await expect(result).toContainText("2 changed files were kept.");
    await expect(result).not.toContainText("More can be cleaned");
    await expect(surface.getByTestId("storage-review-continue")).toHaveCount(0);
    expect(bodies).toEqual([{ resources: ["go_cache"] }, { resources: ["go_cache"] }]);
    await prCapture.screenshot("storage-result-finished", {
      caption: "Desktop finished cleanup reports kept files as information",
    });

    await surface.getByTestId("storage-review-view-history").click();
    await expect(surface).toBeHidden();
    const row = testPage.getByTestId("storage-run-result-incomplete");
    await row.locator("[data-slot='accordion-trigger']").click();
    await expect(row.getByTestId("storage-run-continue-result-incomplete")).toBeVisible();
    await row.evaluate((element) => element.scrollIntoView({ block: "center" }));
    await prCapture.screenshot("storage-history-continue", {
      caption: "Desktop History explains the early stop and offers Continue",
    });

    await testPage.getByTestId("storage-review-open").click();
    await submitStorageReviewFor(testPage, ["go_cache"]);
    await expect(result).toHaveAttribute("data-status", "failed");
    await expect(result).toContainText("Cleanup failed. Nothing was removed.");
    await expect(result).toContainText("Some cache entries could not be removed.");
    await expect(result).not.toContainText("Remaining");
    await expect(result.getByText("entry_delete_failed").first()).toBeHidden();
    await prCapture.screenshot("storage-result-failed", {
      caption: "Desktop failure states that nothing was removed and keeps raw codes closed",
    });
  });

  test("persistence: structured 503 retries once and saves the real policy", async ({
    testPage,
    apiClient,
    prCapture,
  }) => {
    const { original, baseline } = await prepareStoragePersistenceDraft(apiClient, testPage);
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
    try {
      await testPage.clock.install();
      const firstRejection = testPage.waitForResponse(
        (response) =>
          response.url().endsWith("/api/v1/system/storage/settings") &&
          response.request().method() === "PATCH" &&
          response.status() === 503,
      );
      await testPage.getByRole("button", { name: "Save changes" }).click();
      await firstRejection;
      const retrying = testPage.getByTestId("settings-save-status-message");
      await expect(retrying).toHaveText("Kandev is busy. Still saving…");
      await expect(retrying).toBeInViewport({ ratio: 1 });
      expect(attempts).toBe(1);
      await prCapture.screenshot("storage-save-retrying", {
        caption: "The first structured persistence rejection keeps the storage save retrying",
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
      expect(saved).not.toEqual(baseline);
    } finally {
      await testPage.unroute("**/api/v1/system/storage/settings");
      await restoreStorageMaintenanceSettings(apiClient, original);
    }
  });

  test("persistence: exhausted structured 503 retries keep the draft and old server value", async ({
    testPage,
    apiClient,
    prCapture,
  }) => {
    const { original, baseline } = await prepareStoragePersistenceDraft(apiClient, testPage);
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
    try {
      await testPage.clock.install();
      const firstRejection = testPage.waitForResponse(
        (response) =>
          response.url().endsWith("/api/v1/system/storage/settings") &&
          response.request().method() === "PATCH" &&
          response.status() === 503,
      );
      await testPage.getByRole("button", { name: "Save changes" }).click();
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
      expect((await requestStorageMaintenanceSettings(apiClient, "GET")).settings).toEqual(
        baseline,
      );
      await testPage
        .getByRole("button", { name: "Dismiss notification" })
        .evaluateAll((buttons) => {
          for (const button of buttons) (button as HTMLButtonElement).click();
        });
      await expect(testPage.getByTestId("toast-message")).toHaveCount(0);
      await prCapture.screenshot("storage-save-failed", {
        caption: "After retry exhaustion the draft remains visible and the save can be retried",
      });
    } finally {
      await testPage.unroute("**/api/v1/system/storage/settings");
      await restoreStorageMaintenanceSettings(apiClient, original);
    }
  });

  test("persistence: successful save stays saved when policy refresh fails", async ({
    testPage,
    apiClient,
  }) => {
    const { original } = await prepareStoragePersistenceDraft(apiClient, testPage);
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
    try {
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
      await testPage.getByRole("button", { name: "Save changes" }).click();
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
    } finally {
      await testPage.unroute("**/api/v1/system/storage/settings");
      await restoreStorageMaintenanceSettings(apiClient, original);
    }
  });

  test("pseudo: keeps expanded Go cache and presets contained in dark theme", async ({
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
    await expect(testPage.getByTestId("storage-preset-balanced")).toBeVisible();
    await expect
      .poll(() =>
        testPage.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth),
      )
      .toBe(true);
    await prCapture.screenshot("storage-rule-pseudo-dark", {
      caption: "Pseudo-localized expanded Go cache rule stays contained in dark theme",
      fullPage: true,
    });
  });

  test("shows quarantine deadlines and clears only eligible entries", async ({
    testPage,
    prCapture,
  }) => {
    const entries = [
      {
        id: "eligible-entry",
        resource_type: "task_workspace",
        original_path: "/tmp/eligible",
        quarantine_path: "/tmp/trash/eligible",
        size_bytes: 1024,
        state: "quarantined",
        quarantined_at: "2026-07-20T00:00:00Z",
        delete_after: new Date(Date.now() - 60_000).toISOString(),
        last_error: "",
        metadata: {},
      },
      {
        id: "protected-entry",
        resource_type: "task_workspace",
        original_path: "/tmp/protected",
        quarantine_path: "/tmp/trash/protected",
        size_bytes: 2048,
        state: "quarantined",
        quarantined_at: "2026-07-29T00:00:00Z",
        delete_after: new Date(Date.now() + 86_400_000).toISOString(),
        last_error: "",
        metadata: {},
      },
    ];
    await testPage.route("**/api/v1/system/storage/quarantine", async (route) => {
      if (route.request().method() === "GET") {
        await route.fulfill({ json: { entries } });
        return;
      }
      expect(route.request().method()).toBe("DELETE");
      expect(route.request().postDataJSON()).toEqual({
        scope: "eligible",
        confirm: "DELETE ELIGIBLE",
      });
      await route.fulfill({ status: 202, json: { job_id: "eligible-purge" } });
    });
    await testPage.goto("/settings/system/storage");
    await expect(
      testPage.getByTestId("storage-quarantine-eligible-entry").getByText("Eligible now"),
    ).toBeVisible();
    await expect(testPage.getByText(/Protected until/)).toBeVisible();
    await expect(testPage.getByTestId("storage-quarantine-protected-entry-delete")).toBeDisabled();
    await testPage.getByTestId("storage-quarantine-card").scrollIntoViewIfNeeded();
    await prCapture.screenshot("quarantine-deadlines", {
      caption: "Desktop quarantine shows eligibility and protected retention deadlines",
    });
    await testPage.getByTestId("storage-quarantine-clear-eligible").click();
    await testPage
      .getByTestId("storage-quarantine-clear-eligible-confirm-confirmation")
      .fill("DELETE ELIGIBLE");
    await testPage.getByTestId("storage-quarantine-clear-eligible-confirm").click();
    await expect(testPage.getByText("Eligible quarantine cleanup started")).toBeVisible();
  });
});
