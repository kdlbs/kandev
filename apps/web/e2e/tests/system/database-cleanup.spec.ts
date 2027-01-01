import path from "node:path";
import { mkdir, writeFile } from "node:fs/promises";
import { type Page, type TestInfo } from "@playwright/test";
import { test, expect } from "../../fixtures/test-base";
import { setStoreRole } from "../../helpers/session-store";
import { DatabaseSync } from "../../helpers/node-sqlite";
import {
  analyzeAction,
  cleanupStatus,
  openCleanupOptions,
  openRunDetails,
  readRetentionMessage,
  resetRetention,
  RETENTION_ROUTE,
  seedRetentionTask,
} from "../../helpers/tool-payload-retention";

async function backupNames(page: Page) {
  const response = await page.request.get("/api/v1/system/backups");
  expect(response.ok()).toBe(true);
  return ((await response.json()) as { snapshots?: { name: string }[] }).snapshots ?? [];
}

async function captureUi(page: Page, testInfo: TestInfo, label: string) {
  const image = await page.screenshot({ animations: "disabled" });
  await testInfo.attach(label, { body: image, contentType: "image/png" });
  const captureDir = process.env.KANDEV_CLEANUP_CAPTURE_DIR;
  if (!captureDir) return;
  await mkdir(captureDir, { recursive: true });
  await writeFile(path.join(captureDir, `${label}.png`), image);
}

async function defaultCleanupStatus(page: Page) {
  const status = { ...(await cleanupStatus(page)), run: undefined, active: undefined };
  const categories = ["tool_payloads", "historical_diffs", "cleanup_jobs"].map((id) => ({
    id,
    enabled: true,
    age: { value: 30, unit: "days" },
    cutoff: "2026-11-18T12:00:00Z",
    rows: 0,
    logical_removal_bytes: 0,
    allocated_bytes: 0,
    external_storage_bytes: 0,
    disk_savings_known: false,
    available: true,
    complete: true,
  }));
  return { ...status, categories };
}

async function mockCleanupStatus(page: Page) {
  const base = await defaultCleanupStatus(page);
  let mode: "stale" | "empty" | "partial" | "failed" = "stale";
  const operation = (overrides: Record<string, unknown>) => ({
    id: "preview-mock",
    preview_id: "preview-mock",
    kind: "analysis",
    state: "succeeded",
    phase: "succeeded",
    scope: "finished_or_archived",
    categories: base.categories,
    coverage: { complete: true, partial: false, checked: 4 },
    checked: 4,
    selected_estimate_bytes: 1024,
    expires_at: "2099-01-01T00:00:00Z",
    started_at: "2026-12-18T11:00:00Z",
    finished_at: "2026-12-18T11:01:00Z",
    ...overrides,
  });
  const responses = {
    stale: {
      ...base,
      preview_stale: true,
      last: operation({}),
      preview_id: "preview-mock",
      preview_expires_at: "2099-01-01T00:00:00Z",
    },
    empty: {
      ...base,
      last: operation({
        categories: base.categories.map((category) => ({
          ...category,
          rows: 0,
          logical_removal_bytes: 0,
        })),
        selected_estimate_bytes: 0,
      }),
      preview_id: "preview-mock",
      preview_expires_at: "2099-01-01T00:00:00Z",
    },
    partial: {
      ...base,
      last: operation({
        state: "partial",
        phase: "partial",
        coverage: { complete: false, partial: true, checked: 482, limit_reached: true },
        checked: 482,
      }),
      preview_id: "preview-mock",
      preview_expires_at: "2099-01-01T00:00:00Z",
    },
    failed: {
      ...base,
      last: operation({ state: "failed", phase: "failed", error: "analysis_failed" }),
      preview_id: "preview-mock",
      preview_expires_at: "2099-01-01T00:00:00Z",
    },
  };
  await page.route("**/api/v1/system/database/cleanup", async (route) => {
    if (route.request().method() !== "GET") {
      await route.continue();
      return;
    }
    await route.fulfill({ json: responses[mode] });
  });
  return {
    show: (next: typeof mode) => {
      mode = next;
    },
  };
}

/** Passing `readyStorage` shows an unused estimate, with no earlier run. */
async function mockCleanupReceipts(page: Page, readyStorage?: Record<string, number>) {
  const base = await defaultCleanupStatus(page);
  const categories = base.categories.map((category) => ({
    ...category,
    rows: 3,
    logical_removal_bytes: 4096,
    allocated_bytes: 4096,
    complete: true,
    available: true,
  }));
  let mode:
    | "analysis-running"
    | "run-running"
    | "backup-failed"
    | "partial-cancelled"
    | "shrink-failed"
    | "succeeded"
    | "succeeded-next" = "backup-failed";
  let analysisState: "succeeded" | "failed" | "cancelled" = "succeeded";
  let analyzeRequests = 0;
  let shrinkRequests = 0;
  let runRequests = 0;
  const currentAnalysis = {
    id: "preview-current",
    preview_id: "preview-current",
    kind: "analysis",
    state: "succeeded",
    phase: "succeeded",
    scope: "finished_or_archived",
    categories,
    coverage: { complete: true, partial: false, checked: categories.length },
    checked: categories.length,
    selected_estimate_bytes: 12_288,
    expires_at: "2099-01-01T00:00:00Z",
    started_at: "2026-12-18T11:00:00Z",
    finished_at: "2026-12-18T11:01:00Z",
  };
  const receipt = () => {
    const common = {
      preview_id: currentAnalysis.preview_id,
      started_at: "2026-12-17T11:00:00Z",
      finished_at: "2026-12-17T11:01:00Z",
    };
    if (mode === "succeeded" || mode === "succeeded-next") {
      return {
        ...common,
        id: mode === "succeeded" ? "run-cleanup-succeeded" : "run-cleanup-succeeded-next",
        state: "succeeded",
        phase: "complete",
        applied_rows: 3,
        removed_bytes: 4096,
        pages_committed: 1,
        backup: { choice: "skip", state: "skipped", verified: false },
        cleanup: { state: "succeeded", applied_rows: 3, removed_bytes: 4096, pages_committed: 1 },
        shrink: { state: "not_requested", requested: false },
      };
    }
    if (mode === "run-running") {
      return {
        ...common,
        id: "run-cleanup-running",
        state: "running",
        phase: "removing",
        applied_rows: 1,
        removed_bytes: 1024,
        pages_committed: 1,
        backup: { choice: "backup", state: "verified", verified: true, size_bytes: 8192 },
        cleanup: { state: "running", applied_rows: 1, removed_bytes: 1024, pages_committed: 1 },
        shrink: { state: "not_requested", requested: false },
      };
    }
    if (mode === "backup-failed") {
      return {
        ...common,
        id: "run-backup-failed",
        state: "failed",
        phase: "backup_failed",
        error: "insufficient_space",
        backup: { choice: "backup", state: "failed", verified: false, error: "insufficient_space" },
        cleanup: { state: "not_started", applied_rows: 0, removed_bytes: 0, pages_committed: 0 },
        shrink: { state: "not_requested", requested: false },
        measurements: { available: true, database_delta: 0, net_disk_delta: 32 * 1024 },
      };
    }
    if (mode === "partial-cancelled") {
      return {
        ...common,
        id: "run-partial-cancelled",
        state: "partial",
        phase: "cancelled",
        error: "cleanup_cancelled",
        applied_rows: 3,
        removed_bytes: 4096,
        pages_committed: 1,
        backup: { choice: "skip", state: "skipped", verified: false },
        cleanup: {
          state: "cancelled",
          applied_rows: 3,
          removed_bytes: 4096,
          pages_committed: 1,
          error: "cleanup_cancelled",
        },
        shrink: { state: "not_requested", requested: false },
      };
    }
    return {
      ...common,
      id: "run-shrink-failed",
      state: "partial",
      phase: "shrink_failed",
      error: "shrink_failed",
      applied_rows: 3,
      removed_bytes: 4096,
      pages_committed: 1,
      backup: { choice: "backup", state: "verified", verified: true, size_bytes: 8192 },
      cleanup: { state: "succeeded", applied_rows: 3, removed_bytes: 4096, pages_committed: 1 },
      shrink: { state: "failed", requested: true, error: "insufficient_space" },
    };
  };
  const latestAnalysis = () =>
    analysisState === "succeeded"
      ? currentAnalysis
      : {
          ...currentAnalysis,
          id: `preview-analysis-${analysisState}`,
          preview_id: `preview-analysis-${analysisState}`,
          state: analysisState,
          phase: `analysis_${analysisState}`,
          error: analysisState === "failed" ? "analysis_failed" : "analysis_cancelled",
        };
  await page.route("**/api/v1/system/database/cleanup", async (route) => {
    if (route.request().method() !== "GET") {
      await route.continue();
      return;
    }
    await route.fulfill({
      json: {
        ...base,
        active: undefined,
        storage: { ...base.storage, ...readyStorage },
        last:
          mode === "analysis-running"
            ? { ...latestAnalysis(), state: "running", phase: "analyzing" }
            : latestAnalysis(),
        run: readyStorage ? undefined : receipt(),
        run_lookup: undefined,
        preview_id: latestAnalysis().preview_id,
        preview_expires_at: currentAnalysis.expires_at,
        preview_expired: false,
        preview_stale: false,
      },
    });
  });
  page.on("request", (request) => {
    if (request.method() !== "POST") return;
    const pathname = new URL(request.url()).pathname;
    if (pathname === "/api/v1/system/database/cleanup/analyze") analyzeRequests += 1;
    if (pathname === "/api/v1/system/database/cleanup/runs") runRequests += 1;
  });
  await page.route("**/api/v1/system/database/cleanup/analyze", async (route) => {
    if (route.request().method() === "POST") {
      await route.fulfill({ json: { operation_id: "preview-analysis-request" } });
      return;
    }
    await route.continue();
  });
  await page.route("**/api/v1/system/database/cleanup/shrink", async (route) => {
    if (route.request().method() === "POST") {
      shrinkRequests += 1;
      await route.fulfill({
        json: { operation_id: "run-shrink-failed", run_id: "run-shrink-failed" },
      });
      return;
    }
    await route.continue();
  });
  return {
    show: (next: typeof mode) => (mode = next),
    showAnalysis: (next: typeof analysisState) => (analysisState = next),
    counts: () => ({ analyzeRequests, shrinkRequests, runRequests }),
  };
}

test.describe("Database cleanup workspace", () => {
  test("moves backups to their own tab, opens details, and stores a local size warning", async ({
    testPage: page,
  }, testInfo) => {
    await page.goto(RETENTION_ROUTE);
    await expect(page.getByTestId("system-page-title")).toHaveText("Data & Logs");
    await expect(page.getByTestId("database-cleanup-card")).toBeVisible();
    await expect(page.getByTestId("database-cleanup-storage")).toBeVisible();
    await expect(page.getByTestId("system-database-card")).toBeVisible();
    const tabs = await page
      .getByRole("tab")
      .evaluateAll((items) => items.map((item) => item.textContent));
    expect(tabs).toEqual(["Database", "Backups", "Logs"]);

    await page.getByRole("tab", { name: "Backups", exact: true }).click();
    await expect(page).toHaveURL(/\/settings\/system\/data-storage\?tab=backups$/);
    await expect(page.getByTestId("system-backups-card")).toBeVisible();
    await page.getByRole("tab", { name: "Logs", exact: true }).click();
    await expect(page.getByTestId("customize-diagnostic-bundle")).toBeVisible();
    await page.getByRole("tab", { name: "Database", exact: true }).click();
    await expect(page.getByTestId("database-cleanup-card")).toBeVisible();

    const status = await cleanupStatus(page);
    const size =
      status.storage.database?.size_bytes ??
      status.storage.sources.find((s) => s.key === "database")?.size_bytes ??
      0;
    const gib = Math.max(0.0001, Number((size / 2 / 1024 ** 3).toFixed(4)));
    await page.getByTestId("database-cleanup-details-button").click();
    const details = page.getByTestId("database-cleanup-details-dialog");
    await expect(details).toBeVisible();
    await captureUi(page, testInfo, "desktop-cleanup-details-light-1280x800");
    for (const id of [
      "system-db-driver",
      "system-db-path",
      "system-db-size",
      "system-db-wal",
      "system-db-schema-version",
    ]) {
      await expect(details.getByTestId(id)).toBeVisible();
    }
    await details.getByTestId("database-cleanup-size-warning-input").fill(String(gib));
    await details.getByTestId("database-cleanup-size-warning-save").click();
    await details.getByTestId("database-cleanup-details-close").click();
    await expect(details).toBeHidden();
    await expect(page.getByTestId("database-cleanup-size-warning-active")).toBeVisible();
    await page.reload();
    await expect(page.getByTestId("database-cleanup-size-warning-active")).toBeVisible();
    await page.getByTestId("database-cleanup-size-warning-disable").click();
    await expect(page.getByTestId("database-cleanup-size-warning-active")).toHaveCount(0);

    await page.goto("/settings/system/backups?preserve=1#legacy");
    await expect(page).toHaveURL(
      /\/settings\/system\/data-storage\?preserve=1&tab=backups#setting-system-backups$/,
    );
    await expect(page.getByTestId("system-backups-card")).toBeVisible();
    await page.goto("/settings/system/data-storage?preserve=1#setting-system-backups");
    await expect(page).toHaveURL(
      /\/settings\/system\/data-storage\?preserve=1&tab=backups#setting-system-backups$/,
    );
    await expect(page.getByTestId("system-backups-card")).toBeVisible();

    for (const legacyTarget of [
      "setting-system-tool-payload-retention",
      "setting-system-archived-data-retention",
    ]) {
      await page.goto(`/settings/system/data-storage?tab=database#${legacyTarget}`);
      await expect(page.getByTestId("database-cleanup-card")).toBeVisible();
      await expect(page.getByTestId("database-cleanup-card")).toHaveAttribute(
        "data-settings-target-highlight",
        "true",
        { timeout: 5_000 },
      );
      await expect(page.getByTestId("tool-payload-retention-card")).toHaveCount(0);
      await expect(page.getByTestId("archived-data-retention-card")).toHaveCount(0);
    }
  });

  test("cancels custom ages and keeps cleanup controls read only for members", async ({
    testPage: page,
  }, testInfo) => {
    await page.setViewportSize({ width: 1280, height: 800 });
    await page.goto(RETENTION_ROUTE);
    await openCleanupOptions(page);
    const customAges = page.getByTestId("database-cleanup-custom-ages-trigger");
    await customAges.click();
    const ageDialog = page.getByTestId("database-cleanup-custom-ages-dialog");
    await expect(ageDialog).toBeVisible();
    await captureUi(page, testInfo, "desktop-cleanup-dialogs-light-1280x800");
    await ageDialog.getByTestId("database-cleanup-custom-age-tool_payloads").fill("5");
    await ageDialog.getByRole("button", { name: "Cancel" }).click();
    await expect(ageDialog).toBeHidden();
    await expect(customAges).toContainText("30 days");
    await expect(customAges).toBeFocused();

    const mutations: string[] = [];
    page.on("request", (request) => {
      const path = new URL(request.url()).pathname;
      if (
        [
          "/api/v1/system/database/cleanup/analyze",
          "/api/v1/system/database/cleanup/runs",
          "/api/v1/system/database/cleanup/schedule",
        ].includes(path) &&
        request.method() !== "GET"
      ) {
        mutations.push(`${request.method()} ${path}`);
      }
    });
    await setStoreRole(page, "member");
    await expect(page.getByTestId("database-cleanup-member-note")).toBeVisible();
    await expect(page.getByTestId("database-cleanup-analyze")).toHaveCount(0);
    await expect(page.getByTestId("database-cleanup-review")).toHaveCount(0);
    await expect(page.getByTestId("cleanup-schedule-open")).toHaveCount(0);
    expect(mutations).toEqual([]);
  });

  test("withholds review with actionable stale, empty, partial, and failed states", async ({
    testPage: page,
  }, testInfo) => {
    const scenario = await mockCleanupStatus(page);
    await page.setViewportSize({ width: 1280, height: 800 });
    await page.goto(RETENTION_ROUTE);
    await expect(page.getByTestId("database-cleanup-analysis-state")).toHaveText(
      "This estimate is out of date.",
    );
    await captureUi(page, testInfo, "desktop-cleanup-incomplete-light-1280x800");
    await expect(page.getByTestId("database-cleanup-review")).toHaveCount(0);

    scenario.show("empty");
    await page.reload();
    await expect(page.getByTestId("database-cleanup-analysis-state")).toHaveText(
      "Nothing to remove. Try a shorter period.",
    );
    await expect(page.getByTestId("database-cleanup-review")).toHaveCount(0);

    scenario.show("partial");
    await page.reload();
    await expect(page.getByTestId("database-cleanup-analysis-state")).toHaveText(
      "Only part of the data was checked.",
    );
    await expect(page.getByTestId("database-cleanup-review")).toHaveCount(0);

    scenario.show("failed");
    await page.reload();
    await expect(page.getByTestId("database-cleanup-analysis-state")).toHaveText(
      "The check failed.",
    );
    const analyze = await analyzeAction(page);
    await expect(analyze).toBeEnabled();
  });

  test("states the latest outcome and safe next action without opening details", async ({
    testPage: page,
  }, testInfo) => {
    const scenario = await mockCleanupReceipts(page);
    await page.setViewportSize({ width: 1280, height: 800 });
    let runRequests = 0;
    page.on("request", (request) => {
      if (
        new URL(request.url()).pathname === "/api/v1/system/database/cleanup/runs" &&
        request.method() === "POST"
      ) {
        runRequests += 1;
      }
    });
    await page.goto(RETENTION_ROUTE);
    await expect(page.getByTestId("database-cleanup-analysis")).toBeVisible();
    const outcome = page.getByTestId("cleanup-run-phase");
    const retry = page.getByTestId("cleanup-run-retry-analysis");
    const details = page.getByTestId("cleanup-run-details");
    await expect(outcome).toHaveText("Not enough disk space for a backup, so nothing was removed.");
    await expect(outcome).toBeInViewport();
    await expect(retry).toBeInViewport();
    await expect(details).not.toHaveAttribute("open");
    await openRunDetails(page);
    await expect(page.getByTestId("cleanup-run-backup")).toContainText(
      "Backup failed. No details were removed.",
    );
    await expect(page.getByTestId("cleanup-run-cleanup")).toHaveText("Cleanup: Not started");
    await expect(page.getByTestId("cleanup-run-net-delta")).toContainText("Disk use up");
    await expect(page.getByTestId("cleanup-run-receipt")).toContainText(
      "A disk-use increase does not confirm that a backup was saved.",
    );
    await expect(page.getByTestId("cleanup-run-backup")).not.toContainText("Verified backup");
    await expect(page.getByTestId("cleanup-run-receipt")).not.toContainText(
      "A new backup adds disk use",
    );
    await expect(page.getByTestId("database-cleanup-run").locator("[data-error-code]")).toHaveCount(
      1,
    );
    expect((await cleanupStatus(page)).schedule?.enabled ?? false).toBe(false);
    await captureUi(page, testInfo, "desktop-cleanup-failure-light-1280x800");
    await page.emulateMedia({ colorScheme: "dark" });
    await captureUi(page, testInfo, "desktop-cleanup-failure-dark-1280x800");
    await page.emulateMedia({ colorScheme: "light" });

    scenario.show("run-running");
    await page.reload();
    await expect(page.getByTestId("database-cleanup-run")).toHaveAttribute("data-state", "running");
    scenario.show("backup-failed");
    await expect(page.getByTestId("database-cleanup-run")).toHaveAttribute("data-state", "failed", {
      timeout: 10_000,
    });
    await expect(outcome).toBeInViewport();
    await expect(retry).toBeInViewport();
    await page.reload();
    await expect(outcome).toBeInViewport();
    await expect(retry).toBeInViewport();

    scenario.show("partial-cancelled");
    await page.reload();
    await expect(outcome).toHaveText(/^Cleanup stopped after removing /);
    await expect(retry).toBeInViewport();
    await openRunDetails(page);
    await expect(page.getByTestId("cleanup-run-cleanup")).toContainText(
      "Removed 3 rows before stopping",
    );
    await captureUi(page, testInfo, "desktop-cleanup-partial-light-1280x800");

    scenario.show("shrink-failed");
    await page.reload();
    await expect(outcome).toContainText("but the file could not shrink");
    await expect(page.getByTestId("cleanup-run-retry-shrink")).toBeInViewport();
    await openRunDetails(page);
    await expect(page.getByTestId("cleanup-run-cleanup")).toContainText("Removed 3 rows");
    const shrinkResponse = page.waitForResponse(
      (response) =>
        new URL(response.url()).pathname === "/api/v1/system/database/cleanup/shrink" &&
        response.request().method() === "POST",
    );
    await page.getByTestId("cleanup-run-retry-shrink").click();
    const response = await shrinkResponse;
    expect(response.request().postDataJSON()).toEqual({ operation_id: "run-shrink-failed" });
    expect(runRequests).toBe(0);
  });

  test("keeps analysis and an independent shrink retry available after a draft edit", async ({
    testPage: page,
  }, testInfo) => {
    const scenario = await mockCleanupReceipts(page);
    await page.setViewportSize({ width: 1280, height: 800 });
    scenario.show("shrink-failed");
    await page.goto(RETENTION_ROUTE);
    const retryShrink = page.getByTestId("cleanup-run-retry-shrink");
    await expect(retryShrink).toBeInViewport();
    await expect(page.getByTestId("cleanup-run-retry-analysis")).toHaveCount(0);
    const analyze = page.getByTestId("database-cleanup-analyze");
    await expect(analyze).toBeEnabled();

    await openCleanupOptions(page);
    const checkedCategory = page.getByTestId("database-cleanup-category-cleanup_jobs");
    await expect(checkedCategory).toHaveAttribute("aria-checked", "true");
    await checkedCategory.click();
    await expect(analyze).toBeEnabled();
    await expect(retryShrink).toBeVisible();
    await expect(page.getByTestId("database-cleanup-analysis-state")).toHaveText(
      "Options changed.",
    );
    await page.getByTestId("database-cleanup-category-tool_payloads").click();
    await page.getByTestId("database-cleanup-category-historical_diffs").click();
    await expect(analyze).toBeDisabled();
    await page.getByTestId("database-cleanup-category-tool_payloads").click();
    await expect(analyze).toBeEnabled();
    await captureUi(page, testInfo, "desktop-cleanup-shrink-recovery-light-1280x800");

    const analyzeResponse = page.waitForResponse(
      (response) =>
        new URL(response.url()).pathname === "/api/v1/system/database/cleanup/analyze" &&
        response.request().method() === "POST",
    );
    await analyze.click();
    expect((await analyzeResponse).status()).toBe(200);
    await expect(page.getByTestId("database-cleanup-analysis-state")).toHaveText("Checking...");
    await expect(retryShrink).toBeDisabled();
    await expect(analyze).toHaveCount(0);
    expect(scenario.counts()).toEqual({ analyzeRequests: 1, shrinkRequests: 0, runRequests: 0 });

    scenario.showAnalysis("failed");
    await page.reload();
    await expect(page.getByTestId("database-cleanup-analysis-state")).toHaveText(
      "The check failed.",
    );
    await expect(analyze).toBeEnabled();
    await expect(page.getByTestId("cleanup-run-retry-shrink")).toBeInViewport();
    await captureUi(page, testInfo, "desktop-cleanup-shrink-retry-after-analysis-light-1280x800");
    const shrinkResponse = page.waitForResponse(
      (response) =>
        new URL(response.url()).pathname === "/api/v1/system/database/cleanup/shrink" &&
        response.request().method() === "POST",
    );
    await page.getByTestId("cleanup-run-retry-shrink").click();
    expect((await shrinkResponse).request().postDataJSON()).toEqual({
      operation_id: "run-shrink-failed",
    });
    expect(scenario.counts()).toEqual({ analyzeRequests: 1, shrinkRequests: 1, runRequests: 0 });
  });

  test("reviews, confirms once with backup and shrink, and retains the receipt after reload", async ({
    testPage: page,
    backend,
    apiClient,
    seedData,
  }, testInfo) => {
    test.setTimeout(120_000);
    await page.setViewportSize({ width: 1280, height: 800 });
    await resetRetention(page);
    const old = await seedRetentionTask(backend.tmpDir, apiClient, seedData, false);
    const recent = await seedRetentionTask(backend.tmpDir, apiClient, seedData, true);
    const protectedOriginal = readRetentionMessage(backend.tmpDir, recent.messageId);
    const before = await backupNames(page);
    try {
      await page.goto(RETENTION_ROUTE);
      await page.getByTestId("database-cleanup-period").click();
      await page.getByRole("option", { name: "90 days", exact: true }).click();
      await expect(page.getByTestId("database-cleanup-period")).toContainText("90 days");

      const analysisPromise = page.waitForResponse(
        (response) =>
          new URL(response.url()).pathname === "/api/v1/system/database/cleanup/analyze" &&
          response.request().method() === "POST" &&
          response.status() === 202,
      );
      await page.getByTestId("database-cleanup-analyze").click();
      await analysisPromise;
      await expect(page.getByTestId("database-cleanup-review")).toBeEnabled({ timeout: 30_000 });
      await expect
        .poll(async () => (await cleanupStatus(page)).last?.state, { timeout: 30_000 })
        .toBe("succeeded");
      await page.getByTestId("database-cleanup-analysis").scrollIntoViewIfNeeded();
      await page.evaluate(() => window.scrollBy(0, -32));
      await captureUi(page, testInfo, "desktop-cleanup-analysis-light-1280x800");
      const draft = page.getByTestId("database-cleanup-period");
      await draft.click();
      await page.getByRole("option", { name: "7 days", exact: true }).click();
      await expect(page.getByTestId("database-cleanup-analysis-state")).toHaveText(
        "Options changed.",
      );
      await expect(page.getByTestId("database-cleanup-review")).toHaveCount(0);
      await expect(page.getByTestId("database-cleanup-analyze")).toBeEnabled();
      await expect(
        page.getByTestId("database-cleanup-category-estimate-tool_payloads"),
      ).toHaveCount(0);
      await draft.click();
      await page.getByRole("option", { name: "90 days", exact: true }).click();
      await expect(page.getByTestId("database-cleanup-review")).toBeEnabled();

      await page.getByTestId("database-cleanup-review").click();
      const dialog = page.getByTestId("cleanup-review-dialog");
      await expect(dialog).toBeVisible();
      await expect(dialog).toContainText("of old data?");
      await expect(dialog).toContainText("Finished or archived tasks");
      await expect(dialog).toContainText("Conversations, attachments and costs are kept.");
      await expect(dialog.getByTestId("cleanup-review-backup")).toHaveAttribute(
        "aria-checked",
        "true",
      );
      await expect(dialog.getByTestId("cleanup-review-backup-destination")).toContainText(
        "Backup destination",
      );
      await expect(dialog.getByTestId("cleanup-review-space-backup")).toHaveText(/^Needs .+ free$/);
      await expect(dialog.getByTestId("cleanup-review-warning")).toContainText(
        "restore the verified backup",
      );
      await dialog.getByTestId("cleanup-review-shrink").click();
      await expect(dialog.getByTestId("cleanup-review-shrink")).toHaveAttribute(
        "aria-checked",
        "true",
      );
      await expect(dialog.getByTestId("cleanup-review-space-shrink")).toHaveText(/^Needs .+ left$/);
      await captureUi(page, testInfo, "desktop-cleanup-confirm-light-1280x800");
      const runPromise = page.waitForResponse(
        (response) =>
          new URL(response.url()).pathname === "/api/v1/system/database/cleanup/runs" &&
          response.request().method() === "POST",
      );
      await dialog.getByTestId("cleanup-review-confirm").click();
      const response = await runPromise;
      expect(response.status()).toBe(202);
      expect(response.request().postDataJSON()).toMatchObject({
        backup_choice: "backup",
        shrink: true,
      });
      await expect
        .poll(async () => (await cleanupStatus(page)).run?.state, { timeout: 60_000 })
        .toBe("succeeded");
      await openRunDetails(page);
      await expect(page.getByTestId("cleanup-run-backup")).toContainText("Verified backup");
      await expect(page.getByTestId("cleanup-run-cleanup")).toContainText("Removed");
      await expect(page.getByTestId("cleanup-run-shrink")).toContainText("Database file shrank");
      await expect(page.getByTestId("cleanup-run-database-delta")).toBeVisible();
      await expect(page.getByTestId("cleanup-run-net-delta")).toBeVisible();
      await expect(page.getByTestId("cleanup-run-phase")).toHaveText(
        /^Removed .+ The database file is now .+\.$/,
      );
      await captureUi(page, testInfo, "desktop-cleanup-result-success-light-1280x800");

      const reduced = readRetentionMessage(backend.tmpDir, old.messageId);
      expect(reduced.metadata.payload_retention.version).toBe(1);
      expect(readRetentionMessage(backend.tmpDir, recent.messageId)).toEqual(protectedOriginal);
      const after = await backupNames(page);
      const added = after.filter((snapshot) => !before.some((item) => item.name === snapshot.name));
      expect(added.length).toBeGreaterThan(0);

      await page.reload();
      await expect(page.getByTestId("cleanup-run-phase")).toBeInViewport();
      await expect(page.getByTestId("cleanup-run-phase")).toContainText("Removed");
      await expect(page.getByTestId("database-cleanup-analyze")).toBeEnabled();
      await expect(page.getByTestId("database-cleanup-analyze")).toHaveText("Check what to remove");
      await expect(page.getByTestId("database-cleanup-analysis-state")).toHaveCount(0);
      await expect(page.getByTestId("database-cleanup-review")).toHaveCount(0);
      await expect(
        page.getByTestId("database-cleanup-category-estimate-tool_payloads"),
      ).toHaveCount(0);
      await page.getByTestId("database-cleanup-period").click();
      await page.getByRole("option", { name: "7 days", exact: true }).click();
      await expect(page.getByTestId("database-cleanup-analysis-state")).toHaveText(
        "Options changed.",
      );
      await expect(page.getByTestId("database-cleanup-review")).toHaveCount(0);
      await expect(page.getByTestId("database-cleanup-analyze")).toHaveText("Check again");
      expect((await cleanupStatus(page)).schedule?.enabled ?? false).toBe(false);

      const savedStatus = await cleanupStatus(page);
      const savedRunId = savedStatus.run?.id;
      expect(savedRunId).toBeTruthy();
      const db = new DatabaseSync(path.join(backend.tmpDir, "kandev.db"));
      try {
        db.prepare(
          `UPDATE settings SET value=json_set(value,
            '$.last_run.generation', CAST(? AS INTEGER),
            '$.last_run.state', 'partial',
            '$.last_run.phase', 'shrink_failed',
            '$.last_run.error', 'shrink_failed',
            '$.last_run.shrink.state', 'failed',
            '$.last_run.shrink.error', 'insufficient_space')
           WHERE key='database_cleanup'`,
        ).run((savedStatus.generation ?? 0) + 100);
      } finally {
        db.close();
      }
      await page.reload();
      await expect(page.getByTestId("cleanup-run-phase")).toContainText("could not shrink");
      await expect(page.getByTestId("cleanup-run-retry-shrink")).toHaveCount(0);
      const staleRetry = await page.request.post("/api/v1/system/database/cleanup/shrink", {
        data: { operation_id: savedRunId },
      });
      expect(staleRetry.status()).toBe(409);
      const staleStatus = await cleanupStatus(page);
      expect(staleStatus.run?.stale).toBe(true);
      expect(staleStatus.run?.state).not.toBe("running");
    } finally {
      await resetRetention(page);
      const snapshots = await backupNames(page);
      for (const snapshot of snapshots.filter(
        (item) => !before.some((saved) => saved.name === item.name),
      )) {
        const removed = await page.request.delete(
          `/api/v1/system/backups/${encodeURIComponent(snapshot.name)}`,
        );
        expect(removed.ok(), await removed.text()).toBe(true);
      }
      await apiClient.deleteTask(old.taskId);
      await apiClient.deleteTask(recent.taskId);
    }
  });

  test("dismisses a finished result across reloads while a new run stays visible", async ({
    testPage: page,
  }) => {
    const scenario = await mockCleanupReceipts(page);
    await page.setViewportSize({ width: 1280, height: 800 });
    scenario.show("succeeded");
    await page.goto(RETENTION_ROUTE);
    const run = page.getByTestId("database-cleanup-run");
    await expect(run).toHaveAttribute("data-state", "succeeded");
    await expect(page.getByTestId("cleanup-run-dismiss")).toBeVisible();
    await page.getByTestId("cleanup-run-dismiss").click();
    await expect(run).toHaveCount(0);
    await expect(page.getByTestId("database-cleanup-period")).toBeFocused();
    await page.reload();
    await expect(page.getByTestId("database-cleanup-run")).toHaveCount(0);

    scenario.show("succeeded-next");
    await page.reload();
    await expect(page.getByTestId("database-cleanup-run")).toHaveAttribute(
      "data-state",
      "succeeded",
    );
    await expect(page.getByTestId("cleanup-run-phase")).toContainText("Removed");
    await expect(page.getByTestId("cleanup-run-dismiss")).toBeVisible();

    scenario.show("run-running");
    await page.reload();
    await expect(page.getByTestId("database-cleanup-run")).toHaveAttribute("data-state", "running");
    await expect(page.getByTestId("cleanup-run-dismiss")).toHaveCount(0);

    scenario.show("shrink-failed");
    await page.reload();
    await expect(page.getByTestId("cleanup-run-phase")).toContainText("could not shrink");
    await expect(page.getByTestId("cleanup-run-retry-shrink")).toBeVisible();
    await expect(page.getByTestId("cleanup-run-dismiss")).toHaveCount(0);
  });

  test("shows paused legacy rules in one line and active rules with categories and next check", async ({
    testPage: page,
  }) => {
    await page.setViewportSize({ width: 1280, height: 800 });
    const base = await cleanupStatus(page);
    const pausedRules = [
      {
        id: "legacy-paused-a",
        source: "tool_payload_retention",
        scope: "inactive",
        age: { value: 3, unit: "months" },
        categories: [
          {
            id: "tool_payloads",
            enabled: true,
            age: { value: 3, unit: "months" },
          },
        ],
        enabled: false,
        backup_choice: "backup",
        preparation_state: "ready",
        next_due_at: "2026-12-31T09:00:00Z",
        last_outcome: "due",
      },
      {
        id: "legacy-paused-b",
        source: "archived_data_retention",
        scope: "finished_or_archived",
        age: { value: 14, unit: "days" },
        categories: [],
        enabled: false,
        backup_choice: "skip",
        preparation_state: "ready",
        next_due_at: "2026-12-31T10:00:00Z",
        last_outcome: "due",
      },
    ];
    const activeRule = {
      ...pausedRules[0],
      id: "legacy-active",
      enabled: true,
      categories: [
        { id: "tool_payloads", enabled: true, age: { value: 3, unit: "months" } },
        { id: "historical_diffs", enabled: true, age: { value: 3, unit: "months" } },
      ],
    };
    let rules = pausedRules;
    await page.route("**/api/v1/system/database/cleanup", async (route) => {
      if (route.request().method() !== "GET") {
        await route.continue();
        return;
      }
      await route.fulfill({
        json: {
          ...base,
          run: undefined,
          run_lookup: undefined,
          active: undefined,
          schedule: { revision: 1, enabled: false, preparation_state: "none", rules },
        },
      });
    });
    await page.goto(RETENTION_ROUTE);
    await expect(page.getByTestId("database-cleanup-schedule-state")).toHaveText("Off");
    await expect(page.getByTestId("cleanup-schedule-paused")).toHaveText(
      "2 old schedules are paused.",
    );
    await expect(page.locator('[data-testid^="cleanup-schedule-rule-"]')).toHaveCount(0);
    const review = page.getByTestId("cleanup-schedule-review-preserved");
    await expect(review).toBeVisible();
    await review.click();
    const editor = page.getByTestId("cleanup-schedule-editor-dialog");
    await expect(editor).toBeVisible();
    await expect(editor.getByTestId("cleanup-schedule-replace-warning")).toBeVisible();
    await page.keyboard.press("Escape");
    await expect(editor).toBeHidden();
    await expect(review).toBeFocused();

    rules = [activeRule, pausedRules[1]];
    await page.reload();
    await expect(page.getByTestId("database-cleanup-schedule-state")).toHaveText("On");
    const activeRow = page.getByTestId("cleanup-schedule-rule-legacy-active");
    await expect(activeRow).toContainText("History compaction");
    await expect(activeRow).toContainText("Tool results and terminal output (3 months)");
    await expect(activeRow).toContainText("Historical diffs (3 months)");
    await expect(activeRow).toContainText("Next check:");
    await expect(page.getByTestId("cleanup-schedule-paused")).toHaveText(
      "1 old schedule is paused.",
    );
    await expect(page.getByTestId("cleanup-schedule-rule-legacy-paused-b")).toHaveCount(0);
  });

  test("requires separate schedule confirmation and edits recurrence independently", async ({
    testPage: page,
  }) => {
    await resetRetention(page);
    const priorRunId = (await cleanupStatus(page)).run?.id;
    try {
      await page.goto(RETENTION_ROUTE);
      await expect(page.getByTestId("database-cleanup-schedule-state")).toHaveText("Off");
      await page.getByTestId("cleanup-schedule-open").click();
      let editor = page.getByTestId("cleanup-schedule-editor-dialog");
      await expect(editor).toBeVisible();
      await editor.getByTestId("cleanup-schedule-enabled").click();
      await page.keyboard.press("Escape");
      await expect(editor).toBeHidden();
      await expect(page.getByTestId("cleanup-schedule-open")).toBeFocused();
      await expect(page.getByTestId("database-cleanup-schedule-state")).toHaveText("Off");
      await page.getByTestId("cleanup-schedule-open").click();
      editor = page.getByTestId("cleanup-schedule-editor-dialog");
      await expect(editor).toBeVisible();
      await editor.getByTestId("cleanup-schedule-enabled").click();
      await expect(editor.getByTestId("cleanup-schedule-save")).toBeDisabled();
      await editor.getByTestId("cleanup-schedule-skip").click();
      await expect(editor.getByTestId("cleanup-schedule-save")).toBeEnabled();
      const saved = page.waitForResponse(
        (response) =>
          new URL(response.url()).pathname === "/api/v1/system/database/cleanup/schedule" &&
          response.request().method() === "PUT",
      );
      await editor.getByTestId("cleanup-schedule-save").click();
      const put = await saved;
      expect(put.status(), await put.text()).toBe(200);
      expect(put.request().postDataJSON()).toMatchObject({ enabled: true, backup_choice: "skip" });
      await expect(editor).toBeHidden();
      await expect(page.getByTestId("database-cleanup-schedule-state")).toHaveText("On");
      await expect.poll(async () => (await cleanupStatus(page)).schedule?.enabled).toBe(true);

      await page.getByTestId("cleanup-schedule-open").click();
      editor = page.getByTestId("cleanup-schedule-editor-dialog");
      await editor.getByTestId("cleanup-schedule-enabled").click();
      const disabled = page.waitForResponse(
        (response) =>
          new URL(response.url()).pathname === "/api/v1/system/database/cleanup/schedule" &&
          response.request().method() === "PUT",
      );
      await editor.getByTestId("cleanup-schedule-save").click();
      await disabled;
      await expect(editor).toBeHidden();
      await expect(page.getByTestId("database-cleanup-schedule-state")).toHaveText("Off");
      expect((await cleanupStatus(page)).run?.id).toBe(priorRunId);
    } finally {
      await resetRetention(page);
    }
  });
  test("warns that shrink will not fit after the backup before anything is confirmed", async ({
    testPage: page,
  }, testInfo) => {
    const gib = 1024 ** 3;
    await mockCleanupReceipts(page, {
      free_bytes: 8 * gib,
      backup_requirement_bytes: 3 * gib,
      shrink_requirement_bytes: 6 * gib,
    });
    await page.setViewportSize({ width: 1280, height: 800 });
    await page.goto(RETENTION_ROUTE);
    await page.getByTestId("database-cleanup-review").click();
    const dialog = page.getByTestId("cleanup-review-dialog");
    await expect(dialog).toBeVisible();
    await expect(dialog.getByTestId("cleanup-review-shrink-warning")).toHaveCount(0);
    await dialog.getByTestId("cleanup-review-shrink").click();
    await expect(dialog.getByTestId("cleanup-review-space-shrink")).toHaveText(
      "Needs 6.0 GB, 5.0 GB left",
    );
    await expect(dialog.getByTestId("cleanup-review-shrink-warning")).toBeInViewport();
    await expect(dialog.getByTestId("cleanup-review-confirm")).toBeEnabled();
    await captureUi(page, testInfo, "desktop-cleanup-space-warning-light-1280x800");
  });
});
