import fs from "node:fs";
import type { Page } from "@playwright/test";
import { test, expect } from "../../fixtures/test-base";
import type { StorageMaintenanceSettings } from "../../../lib/types/system";
import {
  confirmStorageReview,
  mockStorageAnalysisBarsOverview,
  openStorageRule,
  requestStorageMaintenanceSettings,
  restoreStorageMaintenanceSettings,
  seedManagedGoCache,
  storageBarsSnapshot,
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

  test("rule: phone expands Go cache risks, 45 GB goal and advanced path", async ({
    testPage,
    prCapture,
  }) => {
    const adopted = "/mnt/shared/go-build";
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
        dedicated_daemon_acknowledged: false,
        build_cache_enabled: false,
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
        ...(body.summary ?? {}),
        go_cache: {
          path: adopted,
          size_bytes: 84 * GIB,
          cleanup_eligible_size_bytes: 84 * GIB,
          owned: true,
          enabled: true,
        },
      };
      body.analysis = { ...(body.analysis ?? {}), state: "ready", stale: false };
      await route.fulfill({ response, json: body });
    });
    await testPage.goto("/settings/system/storage");
    await openStorageRule(testPage, "go-cache");
    const content = testPage.getByTestId("storage-rule-go-cache-content");
    await expect(testPage.getByTestId("storage-rule-go-cache-trigger")).toContainText(
      "Clean above 60 GB",
    );
    await expect(content.getByTestId("storage-go-cache-max")).toHaveValue("60");
    await expect(content.getByTestId("storage-go-cache-goal")).toContainText("45 GB");
    await expect(content.getByTestId("storage-go-cache-busy-warning")).toContainText(
      "Active builds may fail. Cache deletion is permanent.",
    );
    const busy = content.getByTestId("storage-go-cache-allow-busy");
    const busyBox = await busy.boundingBox();
    expect(busyBox).not.toBeNull();
    expect(busyBox!.height).toBeGreaterThanOrEqual(44);
    await content.getByTestId("storage-go-cache-advanced").tap();
    await expect(content.getByTestId("storage-go-cache-adopt-path")).toHaveValue(adopted);
    await expect
      .poll(() =>
        testPage.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth),
      )
      .toBe(true);
    await testPage
      .getByTestId("storage-rule-go-cache-trigger")
      .evaluate((element) => element.scrollIntoView({ block: "start" }));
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
    await expect(drawer).toBeHidden();
    expect(bodies).toEqual([{ resources: ["go_cache"] }, { resources: ["go_cache"] }]);
  });

  test("storage-journey: phone review submits scoped cleanup and shows history outcome", async ({
    testPage,
    apiClient,
    backend,
    prCapture,
  }) => {
    test.setTimeout(120_000);
    const cache = seedManagedGoCache(backend.tmpDir);
    const savedBodies: Array<Record<string, unknown>> = [];
    testPage.on("request", (request) => {
      if (request.method() === "POST" && request.url().endsWith("/api/v1/system/storage/run")) {
        savedBodies.push(request.postDataJSON());
      }
    });
    try {
      await testPage.goto("/settings/system/storage");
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
      });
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
      await testPage.getByTestId("storage-review-open").scrollIntoViewIfNeeded();
      await testPage.getByTestId("storage-review-open").tap();
      const drawer = testPage.getByTestId("storage-review-drawer");
      await expect(drawer.getByTestId("storage-review-option-go_cache")).toBeChecked();
      await expect(drawer.getByTestId("storage-review-estimate-go_cache")).toContainText(
        "Estimated",
      );
      await prCapture.screenshot("mobile-storage-journey-review", {
        caption: "Phone review cleanup shows the scoped Go cache before permanent deletion",
      });
      await drawer.getByTestId("storage-review-confirm").tap();
      await expect(drawer).toBeHidden({ timeout: 30_000 });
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
    } finally {
      if (fs.existsSync(cache.artifact)) fs.rmSync(cache.artifact, { force: true });
    }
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
