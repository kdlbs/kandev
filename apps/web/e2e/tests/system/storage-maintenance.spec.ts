import fs from "node:fs";
import { test, expect } from "../../fixtures/test-base";
import {
  confirmStorageReview,
  mockStorageAnalysisBarsOverview,
  mockStorageMaintenanceRuns,
  openStorageReview,
  openStorageRule,
  requestStorageMaintenanceSettings,
  restoreStorageMaintenanceSettings,
  seedManagedGoCache,
  storageBarsSnapshot,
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

  test("rule: expands Go cache with 75 percent goal, deletion risk and adopted path", async ({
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
    await mockStorageMaintenanceRuns(testPage, []);
    await testPage.goto("/settings/system/storage");
    await openStorageRule(testPage, "go-cache");
    const content = testPage.getByTestId("storage-rule-go-cache-content");
    await expect(testPage.getByTestId("storage-rule-go-cache-trigger")).toContainText("84 GB");
    await expect(content.getByTestId("storage-go-cache-max")).toHaveValue("60");
    await expect(content.getByTestId("storage-go-cache-goal")).toContainText("45 GB");
    await expect(content.getByTestId("storage-go-cache-busy-warning")).toContainText(
      "Cache deletion is permanent.",
    );
    await content.getByTestId("storage-go-cache-advanced").click();
    await expect(content.getByTestId("storage-go-cache-adopt-path")).toHaveValue(adopted);
    await expect(content.getByTestId("storage-go-cache-adopt")).toBeVisible();
    await prCapture.screenshot("go-cache-expanded", {
      caption: "Expanded Go cache separates usage, trigger, 45 GB goal and adoption",
    });
    await testPage.emulateMedia({ colorScheme: "dark" });
    await prCapture.screenshot("storage-rule-expanded-dark", {
      caption: "Expanded Go cache rule remains readable in the dark theme",
    });
    await testPage.emulateMedia({ colorScheme: "light" });
    for (const rule of [
      "workspaces",
      "docker",
      "dependencies",
      "temporary-artifacts",
      "quarantine",
    ]) {
      await openStorageRule(testPage, rule);
      await expect(testPage.getByTestId(`storage-rule-${rule}-content`)).toBeVisible();
    }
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
    await expect(dialog).toBeHidden();
    expect(bodies).toEqual([{ resources: ["go_cache"] }, { resources: ["go_cache"] }]);
  });

  test("storage-journey: analyze, save preset, review Go alone and read back history and files", async ({
    testPage,
    apiClient,
    backend,
    prCapture,
  }) => {
    test.setTimeout(120_000);
    const original = (await requestStorageMaintenanceSettings(apiClient, "GET")).settings;
    const cache = seedManagedGoCache(backend.tmpDir);
    const savedBodies: Array<Record<string, unknown>> = [];
    testPage.on("request", (request) => {
      if (request.method() === "POST" && request.url().endsWith("/api/v1/system/storage/run")) {
        savedBodies.push(request.postDataJSON());
      }
    });
    try {
      await testPage.goto("/settings/system/storage");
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
      });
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
      await confirmStorageReview(testPage);
      await expect(dialog).toBeHidden({ timeout: 30_000 });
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
      await row.locator("[data-slot='accordion-trigger']").click();
      await expect(row.getByTestId("storage-go-cache-result")).toContainText("Removed: 16 GB");
      await testPage.getByTestId("storage-cleanup-history-link").click();
    } finally {
      await restoreStorageMaintenanceSettings(apiClient, original);
      if (fs.existsSync(cache.artifact)) fs.rmSync(cache.artifact, { force: true });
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
