import path from "node:path";
import { mkdir, writeFile } from "node:fs/promises";
import { type Page, type Request, type TestInfo } from "@playwright/test";
import { test, expect } from "../../fixtures/test-base";
import {
  analyzeAction,
  analyzeRetention,
  cleanupStatus,
  expectTouchTarget,
  openCleanupOptions,
  openRunDetails,
  readRetentionMessage,
  resetRetention,
  resetCleanupFixtureState,
  RETENTION_ROUTE,
  seedRetentionTask,
} from "../../helpers/tool-payload-retention";

async function waitForDrawerInViewport(page: Page, testId: string) {
  const drawer = page.getByTestId(testId);
  await expect
    .poll(async () => {
      const box = await drawer.boundingBox();
      return box ? box.y + box.height : Number.POSITIVE_INFINITY;
    })
    .toBeLessThanOrEqual(page.viewportSize()!.height + 1);
}

async function captureUi(page: Page, testInfo: TestInfo, label: string) {
  const image = await page.screenshot({ animations: "disabled" });
  await testInfo.attach(label, { body: image, contentType: "image/png" });
  const captureDir = process.env.KANDEV_CLEANUP_CAPTURE_DIR;
  if (!captureDir) return;
  await mkdir(captureDir, { recursive: true });
  await writeFile(path.join(captureDir, `${label}.png`), image);
}

async function thresholdForCurrentDatabase(page: Page) {
  const status = await cleanupStatus(page);
  const size =
    status.storage.database?.size_bytes ??
    status.storage.sources.find((source) => source.key === "database")?.size_bytes ??
    0;
  return String(Math.max(0.0001, Number((size / 2 / 1024 ** 3).toFixed(4))));
}

async function mockCleanupState(page: Page, mode: "stale" | "empty") {
  const base = await cleanupStatus(page);
  const categories = ["tool_payloads", "historical_diffs", "cleanup_jobs"].map((id) => ({
    id,
    enabled: true,
    age: { value: 30, unit: "days" },
    cutoff: "2026-11-18T12:00:00Z",
    rows: mode === "empty" ? 0 : 3,
    logical_removal_bytes: mode === "empty" ? 0 : 1024,
    allocated_bytes: mode === "empty" ? 0 : 1024,
    external_storage_bytes: 0,
    disk_savings_known: false,
    available: true,
    complete: true,
  }));
  const last = {
    id: "preview-mobile",
    preview_id: "preview-mobile",
    kind: "analysis",
    state: "succeeded",
    phase: "succeeded",
    scope: "finished_or_archived",
    categories,
    coverage: { complete: true, partial: false, checked: 3 },
    checked: 3,
    selected_estimate_bytes: mode === "empty" ? 0 : 3072,
    expires_at: "2099-01-01T00:00:00Z",
    started_at: "2026-12-18T11:00:00Z",
    finished_at: "2026-12-18T11:01:00Z",
  };
  await page.route("**/api/v1/system/database/cleanup", async (route) => {
    if (route.request().method() !== "GET") {
      await route.continue();
      return;
    }
    await route.fulfill({
      json: {
        ...base,
        run: undefined,
        active: undefined,
        preview_stale: mode === "stale",
        preview_id: "preview-mobile",
        preview_expires_at: "2099-01-01T00:00:00Z",
        last,
      },
    });
  });
}

/** Passing `readyStorage` shows an unused estimate, with no earlier run. */
async function mockCleanupReceipts(page: Page, readyStorage?: Record<string, number>) {
  const base = await cleanupStatus(page);
  const categories = ["tool_payloads", "historical_diffs", "cleanup_jobs"].map((id) => ({
    id,
    enabled: true,
    age: { value: 30, unit: "days" },
    cutoff: "2026-11-18T12:00:00Z",
    rows: 3,
    logical_removal_bytes: 4096,
    allocated_bytes: 4096,
    external_storage_bytes: 0,
    disk_savings_known: false,
    available: true,
    complete: true,
  }));
  let mode:
    | "run-running"
    | "backup-failed"
    | "partial-cancelled"
    | "shrink-failed"
    | "succeeded"
    | "succeeded-next" = "backup-failed";
  let analysisState: "succeeded" | "failed" | "cancelled" = "succeeded";
  let analyzeRequests = 0;
  const currentAnalysis = {
    id: "preview-mobile-current",
    preview_id: "preview-mobile-current",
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
  const run = () => {
    const common = {
      preview_id: currentAnalysis.preview_id,
      started_at: "2026-12-17T11:00:00Z",
      finished_at: "2026-12-17T11:01:00Z",
    };
    if (mode === "succeeded" || mode === "succeeded-next") {
      return {
        ...common,
        id:
          mode === "succeeded"
            ? "run-mobile-cleanup-succeeded"
            : "run-mobile-cleanup-succeeded-next",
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
        id: "run-mobile-cleanup-running",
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
        id: "run-mobile-backup-failed",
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
        id: "run-mobile-partial-cancelled",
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
      id: "run-mobile-shrink-failed",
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
          id: `preview-mobile-analysis-${analysisState}`,
          preview_id: `preview-mobile-analysis-${analysisState}`,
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
        last: latestAnalysis(),
        run: readyStorage ? undefined : run(),
        run_lookup: undefined,
        preview_id: latestAnalysis().preview_id,
        preview_expires_at: currentAnalysis.expires_at,
        preview_expired: false,
        preview_stale: false,
      },
    });
  });
  let shrinkRequests = 0;
  let runRequests = 0;
  page.on("request", (request) => {
    if (
      new URL(request.url()).pathname === "/api/v1/system/database/cleanup/analyze" &&
      request.method() === "POST"
    ) {
      analyzeRequests += 1;
    }
    const pathname = new URL(request.url()).pathname;
    if (pathname === "/api/v1/system/database/cleanup/runs" && request.method() === "POST") {
      runRequests += 1;
    }
  });
  await page.route("**/api/v1/system/database/cleanup/analyze", async (route) => {
    if (route.request().method() === "POST") {
      await route.fulfill({ json: { operation_id: "preview-mobile-analysis-request" } });
      return;
    }
    await route.continue();
  });
  await page.route("**/api/v1/system/database/cleanup/shrink", async (route) => {
    if (route.request().method() === "POST") {
      shrinkRequests += 1;
      await route.fulfill({
        json: { operation_id: "run-mobile-shrink-failed", run_id: "run-mobile-shrink-failed" },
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

test.describe("Database cleanup on phones", () => {
  test("reanalyzes an analysis-only draft after reload without starting cleanup", async ({
    testPage: page,
    backend,
    apiClient,
    seedData,
  }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await resetRetention(page);
    resetCleanupFixtureState(backend.tmpDir);
    await backend.restart();
    expect((await cleanupStatus(page)).run).toBeUndefined();
    const old = await seedRetentionTask(backend.tmpDir, apiClient, seedData, false);
    const requests = { analyze: 0, cleanup: 0 };
    const countRequests = (request: Request) => {
      if (request.method() !== "POST") return;
      const pathname = new URL(request.url()).pathname;
      if (pathname === "/api/v1/system/database/cleanup/analyze") requests.analyze += 1;
      if (pathname === "/api/v1/system/database/cleanup/runs") requests.cleanup += 1;
    };
    page.on("request", countRequests);
    try {
      await page.goto(RETENTION_ROUTE);
      await analyzeRetention(page, true);
      const first = await cleanupStatus(page);
      expect(first.run).toBeUndefined();
      expect(first.last?.kind).toBe("analysis");

      await page.reload();
      const reloaded = await cleanupStatus(page);
      expect(reloaded.run).toBeUndefined();
      expect(reloaded.last?.kind).toBe("analysis");
      await expect(page.getByTestId("database-cleanup-review")).toBeEnabled();
      await expect(page.getByTestId("database-cleanup-analyze")).toHaveCount(0);

      await expectTouchTarget(page.getByTestId("database-cleanup-options-toggle"));
      await openCleanupOptions(page, true);
      const cleanupJobs = page.getByTestId("database-cleanup-category-cleanup_jobs");
      const cleanupJobsRow = cleanupJobs.locator("xpath=ancestor::label");
      await expect(cleanupJobs).toHaveAttribute("aria-checked", "true");
      await expectTouchTarget(cleanupJobsRow);
      await cleanupJobsRow.tap();
      await expect(cleanupJobs).toHaveAttribute("aria-checked", "false");
      const analyze = await analyzeAction(page);
      await expect(analyze).toHaveAttribute("data-testid", "database-cleanup-analyze");
      await expect(analyze).toBeEnabled();
      await expectTouchTarget(analyze);

      await analyzeRetention(page, true);
      const second = await cleanupStatus(page);
      expect(second.run).toBeUndefined();
      expect(second.last?.kind).toBe("analysis");
      expect(second.last?.id).not.toBe(first.last?.id);
      expect(requests).toEqual({ analyze: 2, cleanup: 0 });
    } finally {
      page.off("request", countRequests);
      await resetRetention(page);
      resetCleanupFixtureState(backend.tmpDir);
      await backend.restart();
      await apiClient.deleteTask(old.taskId);
    }
  });

  test("keeps storage, details, local warning, and backup navigation usable without overflow", async ({
    testPage: page,
  }, testInfo) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await page.goto(RETENTION_ROUTE);
    await expect(page.getByTestId("database-cleanup-card")).toBeVisible();
    const tabs = await page
      .getByRole("tab")
      .evaluateAll((items) => items.map((item) => item.textContent));
    expect(tabs).toEqual(["Database", "Backups", "Logs"]);
    for (const tab of await page.getByRole("tab").all()) {
      const box = await tab.boundingBox();
      expect(box?.height ?? 0).toBeGreaterThanOrEqual(44);
    }

    await page.getByRole("tab", { name: "Backups", exact: true }).tap();
    await expect(page.getByTestId("system-backups-card")).toBeVisible();
    await page.getByRole("tab", { name: "Database", exact: true }).tap();
    await expectTouchTarget(page.getByTestId("database-cleanup-options-toggle"));
    await openCleanupOptions(page, true);
    const customAges = page.getByTestId("database-cleanup-custom-ages-trigger");
    await expectTouchTarget(customAges);
    await customAges.tap();
    const ageDrawer = page.getByTestId("database-cleanup-custom-ages-drawer");
    await expect(ageDrawer).toBeVisible();
    await waitForDrawerInViewport(page, "database-cleanup-custom-ages-drawer");
    await captureUi(page, testInfo, "phone-cleanup-custom-ages-light-390x844");
    await ageDrawer.getByTestId("database-cleanup-custom-age-tool_payloads").fill("5");
    const cancelAges = ageDrawer.getByRole("button", { name: "Cancel" });
    await expectTouchTarget(cancelAges);
    await cancelAges.tap();
    await expect(ageDrawer).toBeHidden();
    await expect(customAges).toContainText("30 days");
    await expectTouchTarget(page.getByTestId("database-cleanup-details-button"));
    await page.getByTestId("database-cleanup-details-button").tap();
    const drawer = page.getByTestId("database-cleanup-details-drawer");
    await expect(drawer).toBeVisible();
    await waitForDrawerInViewport(page, "database-cleanup-details-drawer");
    await captureUi(page, testInfo, "phone-cleanup-details-light-390x844");
    const viewport = page.viewportSize()!;
    const drawerBox = await drawer.boundingBox();
    expect(drawerBox).not.toBeNull();
    expect(drawerBox!.x).toBeGreaterThanOrEqual(0);
    expect(drawerBox!.x + drawerBox!.width).toBeLessThanOrEqual(viewport.width + 1);
    await expect(drawer.getByTestId("system-db-path")).toBeVisible();
    await expect(drawer.getByTestId("database-cleanup-storage-kind")).toBeVisible();
    await drawer
      .getByTestId("database-cleanup-size-warning-input")
      .fill(await thresholdForCurrentDatabase(page));
    await drawer.getByTestId("database-cleanup-size-warning-save").tap();
    await drawer.getByTestId("database-cleanup-details-close").tap();
    await expect(drawer).toBeHidden();
    await expect(page.getByTestId("database-cleanup-size-warning-active")).toBeVisible();
    await page.reload();
    await expect(page.getByTestId("database-cleanup-size-warning-active")).toBeVisible();
    await page.getByTestId("database-cleanup-size-warning-disable").tap();
    await expect(page.getByTestId("database-cleanup-size-warning-active")).toHaveCount(0);
    const scheduleOpen = page.getByTestId("cleanup-schedule-open");
    await expectTouchTarget(scheduleOpen);
    await scheduleOpen.tap();
    const scheduleDrawer = page.getByTestId("cleanup-schedule-editor-drawer");
    await expect(scheduleDrawer).toBeVisible();
    await waitForDrawerInViewport(page, "cleanup-schedule-editor-drawer");
    await captureUi(page, testInfo, "phone-cleanup-schedule-light-390x844");
    await scheduleDrawer.getByTestId("cleanup-schedule-enabled").tap();
    await expect(scheduleDrawer.getByTestId("cleanup-schedule-save")).toBeDisabled();
    const cancelSchedule = scheduleDrawer.getByRole("button", { name: "Cancel" });
    await expectTouchTarget(cancelSchedule);
    await cancelSchedule.tap();
    await expect(scheduleDrawer).toBeHidden();
    await expect
      .poll(async () => (await cleanupStatus(page)).schedule?.enabled ?? false)
      .toBe(false);
    await page.getByTestId("database-cleanup-manage-backups").tap();
    await expect(page.getByTestId("system-backups-card")).toBeVisible();
    await expect
      .poll(() => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth))
      .toBe(true);
  });

  test("completes touch analysis, review, and cleanup with persisted results", async ({
    testPage: page,
    backend,
    apiClient,
    seedData,
  }, testInfo) => {
    test.setTimeout(120_000);
    await page.setViewportSize({ width: 390, height: 844 });
    await resetRetention(page);
    const old = await seedRetentionTask(backend.tmpDir, apiClient, seedData, false);
    const recent = await seedRetentionTask(backend.tmpDir, apiClient, seedData, true);
    const protectedOriginal = readRetentionMessage(backend.tmpDir, recent.messageId);
    try {
      await page.goto(RETENTION_ROUTE);
      for (const id of [
        "database-cleanup-period",
        "database-cleanup-options-toggle",
        "database-cleanup-analyze",
      ]) {
        await expectTouchTarget(page.getByTestId(id));
      }
      await openCleanupOptions(page, true);
      await expectTouchTarget(page.getByTestId("database-cleanup-scope"));
      const accepted = page.waitForResponse(
        (response) =>
          new URL(response.url()).pathname === "/api/v1/system/database/cleanup/analyze" &&
          response.request().method() === "POST",
      );
      await page.getByTestId("database-cleanup-analyze").tap();
      await accepted;
      await expect(page.getByTestId("database-cleanup-review")).toBeEnabled({ timeout: 30_000 });
      await expect
        .poll(async () => (await cleanupStatus(page)).last?.state, { timeout: 30_000 })
        .toBe("succeeded");
      await captureUi(page, testInfo, "phone-cleanup-analysis-light-390x844");
      await expectTouchTarget(page.getByTestId("database-cleanup-review"));
      await page.getByTestId("database-cleanup-review").tap();
      const drawer = page.getByTestId("cleanup-review-drawer");
      await expect(drawer).toBeVisible();
      await waitForDrawerInViewport(page, "cleanup-review-drawer");
      const drawerTitle = drawer.getByRole("heading", { name: /of old data\?/ });
      await expect(drawerTitle).toBeInViewport();
      await expect(drawerTitle).toBeFocused();
      const impact = drawer.getByTestId("cleanup-review-losses");
      await expect(impact).toBeInViewport();
      const headerBounds = await drawer.locator("[data-slot='drawer-header']").boundingBox();
      const impactBounds = await impact.boundingBox();
      expect(headerBounds).not.toBeNull();
      expect(impactBounds).not.toBeNull();
      expect(impactBounds!.y).toBeGreaterThanOrEqual(headerBounds!.y + headerBounds!.height - 1);
      await expect(drawer).toContainText("Conversations, attachments and costs are kept.");
      const backup = drawer.getByTestId("cleanup-review-backup");
      await expect(backup).toHaveAttribute("aria-checked", "true");
      const reviewDetails = drawer.getByTestId("cleanup-review-details-summary");
      await expectTouchTarget(reviewDetails);
      await reviewDetails.tap();
      await expect(drawer.getByTestId("cleanup-review-backup-destination")).toContainText(
        "Backup destination",
      );
      await expect(drawer.getByTestId("cleanup-review-space-backup")).toHaveText(/^Needs .+ free$/);
      await captureUi(page, testInfo, "phone-cleanup-confirm-light-390x844");
      await expectTouchTarget(drawer.getByTestId("cleanup-review-backup-row"));
      await page.setViewportSize({ width: 568, height: 320 });
      await waitForDrawerInViewport(page, "cleanup-review-drawer");
      const landscapeConfirm = drawer.getByTestId("cleanup-review-confirm");
      await drawer.getByTestId("cleanup-review-warning").scrollIntoViewIfNeeded();
      await expect(landscapeConfirm).toBeInViewport();
      await expectTouchTarget(landscapeConfirm);
      await page.setViewportSize({ width: 390, height: 844 });
      await waitForDrawerInViewport(page, "cleanup-review-drawer");
      await expect(drawerTitle).toBeInViewport();
      const shrink = drawer.getByTestId("cleanup-review-shrink");
      await shrink.tap();
      await expect(shrink).toHaveAttribute("aria-checked", "true");
      await expect(drawer.getByTestId("cleanup-review-space-shrink")).toHaveText(/^Needs .+ left$/);
      await captureUi(page, testInfo, "phone-cleanup-review-options-light-390x844");
      await shrink.tap();
      await backup.tap();
      await expect(backup).toHaveAttribute("aria-checked", "false");
      await expect(drawer.getByTestId("cleanup-review-backup-destination")).toHaveCount(0);
      await expect(drawer.getByTestId("cleanup-review-space-backup")).toHaveCount(0);
      await expect(drawer.getByTestId("cleanup-review-warning")).toContainText(
        "no new backup will be created",
      );
      await expect(drawer.getByTestId("cleanup-review-confirm")).toBeDisabled();
      const acknowledgement = drawer.getByTestId("cleanup-review-skip-ack");
      await expectTouchTarget(drawer.getByTestId("cleanup-review-skip-ack-row"));
      await acknowledgement.tap();
      const confirm = drawer.getByTestId("cleanup-review-confirm");
      await expectTouchTarget(confirm);
      const runPromise = page.waitForResponse(
        (response) =>
          new URL(response.url()).pathname === "/api/v1/system/database/cleanup/runs" &&
          response.request().method() === "POST",
      );
      await confirm.tap();
      const response = await runPromise;
      expect(response.status()).toBe(202);
      const runId = ((await response.json()) as { run_id?: string }).run_id;
      await expect
        .poll(async () => (await cleanupStatus(page)).run?.state, { timeout: 60_000 })
        .toBe("succeeded");
      await openRunDetails(page, true);
      await expectTouchTarget(page.getByTestId("cleanup-run-details-summary"));
      await expect(page.getByTestId("cleanup-run-phase")).toContainText("Removed");
      await captureUi(page, testInfo, "phone-cleanup-result-success-light-390x844");
      const run = await cleanupStatus(page);
      expect(run.run?.id).toBe(runId);
      expect(run.run?.backup?.choice).toBe("skip");
      expect(
        readRetentionMessage(backend.tmpDir, old.messageId).metadata.payload_retention.version,
      ).toBe(1);
      expect(readRetentionMessage(backend.tmpDir, recent.messageId)).toEqual(protectedOriginal);
      await page.reload();
      await expect(page.getByTestId("cleanup-run-phase")).toBeInViewport();
      await expect(page.getByTestId("database-cleanup-review")).toHaveCount(0);
      await expect
        .poll(() => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth))
        .toBe(true);
    } finally {
      await resetRetention(page);
      await apiClient.deleteTask(old.taskId);
      await apiClient.deleteTask(recent.taskId);
    }
  });

  test("surfaces failure and partial outcomes with touch sized actions", async ({
    testPage: page,
  }, testInfo) => {
    const scenario = await mockCleanupReceipts(page);
    await page.setViewportSize({ width: 390, height: 844 });
    await page.goto(RETENTION_ROUTE);
    const outcome = page.getByTestId("cleanup-run-phase");
    const retry = page.getByTestId("cleanup-run-retry-analysis");
    await expect(outcome).toHaveText("Not enough disk space for a backup, so nothing was removed.");
    await expect(outcome).toBeInViewport();
    await expect(retry).toBeInViewport();
    await expectTouchTarget(retry);
    const disclosure = page.getByTestId("cleanup-run-details-summary");
    await expectTouchTarget(disclosure);
    await openRunDetails(page, true);
    await expect(page.getByTestId("cleanup-run-backup")).toContainText(
      "Backup failed. No details were removed.",
    );
    await expect(page.getByTestId("cleanup-run-cleanup")).toHaveText("Cleanup: Not started");
    await expect(page.getByTestId("cleanup-run-net-delta")).toContainText("Disk use up");
    await expect(page.getByTestId("cleanup-run-receipt")).toContainText(
      "A disk-use increase does not confirm that a backup was saved.",
    );
    await expect(page.getByTestId("database-cleanup-run").locator("[data-error-code]")).toHaveCount(
      1,
    );
    await captureUi(page, testInfo, "phone-cleanup-failure-light-390x844");
    await page.emulateMedia({ colorScheme: "dark" });
    await captureUi(page, testInfo, "phone-cleanup-failure-dark-390x844");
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
    await openRunDetails(page, true);
    await expect(page.getByTestId("cleanup-run-cleanup")).toContainText(
      "Removed 3 rows before stopping",
    );
    await captureUi(page, testInfo, "phone-cleanup-partial-light-390x844");

    scenario.show("shrink-failed");
    await page.reload();
    await expect(outcome).toContainText("but the file could not shrink");
    const retryShrink = page.getByTestId("cleanup-run-retry-shrink");
    await expect(retryShrink).toBeInViewport();
    expect(
      await retryShrink.evaluate((element) => element.getBoundingClientRect().height),
    ).toBeGreaterThanOrEqual(44);
    await retryShrink.tap();
    await expect.poll(() => scenario.counts().shrinkRequests).toBe(1);
    expect(scenario.counts().runRequests).toBe(0);
    await expect
      .poll(() => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth))
      .toBe(true);
    await page.evaluate(() => window.scrollTo({ top: 0, behavior: "instant" }));
    scenario.show("backup-failed");
    await page
      .context()
      .addCookies([{ name: "kandev_locale", value: "pseudo", url: new URL(page.url()).origin }]);
    await page.reload();
    await expect(page.locator("html")).toHaveAttribute("lang", "pseudo");
    await expect(page.getByTestId("database-cleanup-run")).toHaveAttribute("data-state", "failed");
    await expect(page.getByTestId("database-cleanup-run")).toHaveAttribute(
      "data-phase",
      "backup_failed",
    );
    await expect(
      page.getByTestId("database-cleanup-run").locator('[data-error-code="insufficient_space"]'),
    ).toHaveCount(1);
    await expect(outcome).toBeInViewport();
    await expect(retry).toBeInViewport();
    await expect
      .poll(() => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth))
      .toBe(true);
    await captureUi(page, testInfo, "phone-cleanup-failure-pseudo-390x844");
    await page.evaluate(() => {
      document.documentElement.style.zoom = "125%";
    });
    await expect
      .poll(() => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth))
      .toBe(true);
    await captureUi(page, testInfo, "phone-cleanup-pseudo-zoom125-390x844");
  });

  test("keeps analysis and an independent shrink retry available after a draft edit", async ({
    testPage: page,
  }, testInfo) => {
    const scenario = await mockCleanupReceipts(page);
    await page.setViewportSize({ width: 390, height: 844 });
    scenario.show("shrink-failed");
    await page.goto(RETENTION_ROUTE);
    const retryShrink = page.getByTestId("cleanup-run-retry-shrink");
    await expect(retryShrink).toBeInViewport();
    await expect(page.getByTestId("cleanup-run-retry-analysis")).toHaveCount(0);
    const analyze = page.getByTestId("database-cleanup-analyze");
    await expect(analyze).toBeEnabled();
    await expectTouchTarget(analyze);
    await openCleanupOptions(page, true);

    const checkedCategory = page.getByTestId("database-cleanup-category-cleanup_jobs");
    await expect(checkedCategory).toHaveAttribute("aria-checked", "true");
    const checkedCategoryRow = checkedCategory.locator("xpath=ancestor::label");
    await expectTouchTarget(checkedCategoryRow);
    await checkedCategoryRow.tap();
    await expect(analyze).toBeEnabled();
    await expectTouchTarget(analyze);
    await expect(retryShrink).toBeVisible();
    await expect(page.getByTestId("database-cleanup-analysis-state")).toHaveText(
      "Options changed.",
    );
    const toolPayloadRow = page
      .getByTestId("database-cleanup-category-tool_payloads")
      .locator("xpath=ancestor::label");
    const historicalDiffRow = page
      .getByTestId("database-cleanup-category-historical_diffs")
      .locator("xpath=ancestor::label");
    await toolPayloadRow.tap();
    await historicalDiffRow.tap();
    await expect(analyze).toBeDisabled();
    await toolPayloadRow.tap();
    await expect(analyze).toBeEnabled();
    await captureUi(page, testInfo, "phone-cleanup-shrink-recovery-light-390x844");

    const analyzeResponse = page.waitForResponse(
      (response) =>
        new URL(response.url()).pathname === "/api/v1/system/database/cleanup/analyze" &&
        response.request().method() === "POST",
    );
    await analyze.tap();
    expect((await analyzeResponse).status()).toBe(200);
    await expect(page.getByTestId("database-cleanup-analysis-state")).toHaveText("Checking...");
    await expect(retryShrink).toBeDisabled();
    await expect(analyze).toHaveCount(0);
    expect(scenario.counts()).toEqual({ analyzeRequests: 1, shrinkRequests: 0, runRequests: 0 });

    scenario.showAnalysis("cancelled");
    await page.reload();
    await expect(page.getByTestId("database-cleanup-analysis-state")).toHaveText(
      "The check was cancelled.",
    );
    await expect(analyze).toBeEnabled();
    await expect(retryShrink).toBeInViewport();
    await expectTouchTarget(retryShrink);
    await captureUi(page, testInfo, "phone-cleanup-shrink-retry-after-analysis-light-390x844");
    await retryShrink.tap();
    await expect.poll(() => scenario.counts().shrinkRequests).toBe(1);
    expect(scenario.counts()).toEqual({ analyzeRequests: 1, shrinkRequests: 1, runRequests: 0 });
  });

  test("explains stale and empty estimates with next actions on a phone", async ({
    testPage: page,
  }, testInfo) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await mockCleanupState(page, "stale");
    await page.goto(RETENTION_ROUTE);
    await expect(page.getByTestId("database-cleanup-analysis-state")).toHaveText(
      "This estimate is out of date.",
    );
    await captureUi(page, testInfo, "phone-cleanup-incomplete-light-390x844");
    await expect(page.getByTestId("database-cleanup-review")).toHaveCount(0);
    await page.unroute("**/api/v1/system/database/cleanup");
    await mockCleanupState(page, "empty");
    await page.reload();
    await expect(page.getByTestId("database-cleanup-analysis-state")).toHaveText(
      "Nothing to remove. Try a shorter period.",
    );
    await expect(page.getByTestId("database-cleanup-review")).toHaveCount(0);
    await expectTouchTarget(page.getByTestId("database-cleanup-analyze"));
    await expectTouchTarget(page.getByTestId("database-cleanup-period"));
    await expect
      .poll(() => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth))
      .toBe(true);
  });
  test("dismisses a finished result across reloads with touch sized controls", async ({
    testPage: page,
  }) => {
    const scenario = await mockCleanupReceipts(page);
    await page.setViewportSize({ width: 390, height: 844 });
    scenario.show("succeeded");
    await page.goto(RETENTION_ROUTE);
    const run = page.getByTestId("database-cleanup-run");
    await expect(run).toHaveAttribute("data-state", "succeeded");
    const dismiss = page.getByTestId("cleanup-run-dismiss");
    await expectTouchTarget(dismiss);
    const [dismissBox, phaseBox] = await Promise.all([
      dismiss.boundingBox(),
      page.getByTestId("cleanup-run-phase").boundingBox(),
    ]);
    const centre = (box: { y: number; height: number } | null) => box!.y + box!.height / 2;
    expect(Math.abs(centre(dismissBox) - centre(phaseBox))).toBeLessThanOrEqual(4);
    await dismiss.tap();
    await expect(run).toHaveCount(0);
    await expect(page.getByTestId("database-cleanup-period")).toBeFocused();
    await page.reload();
    await expect(page.getByTestId("database-cleanup-run")).toHaveCount(0);

    scenario.show("succeeded-next");
    await page.reload();
    await expect(page.getByTestId("cleanup-run-phase")).toContainText("Removed");
    await expect(page.getByTestId("cleanup-run-dismiss")).toBeVisible();

    scenario.show("run-running");
    await page.reload();
    await expect(page.getByTestId("database-cleanup-run")).toHaveAttribute("data-state", "running");
    await expect(page.getByTestId("cleanup-run-dismiss")).toHaveCount(0);

    scenario.show("shrink-failed");
    await page.reload();
    await expect(page.getByTestId("cleanup-run-retry-shrink")).toBeVisible();
    await expect(page.getByTestId("cleanup-run-dismiss")).toHaveCount(0);
    await expect
      .poll(() => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth))
      .toBe(true);
  });

  test("shows paused legacy rules in one line and active rules on a phone", async ({
    testPage: page,
  }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    const base = await cleanupStatus(page);
    const pausedRules = [
      {
        id: "legacy-mobile-paused-a",
        source: "tool_payload_retention",
        scope: "inactive",
        age: { value: 3, unit: "months" },
        categories: [{ id: "tool_payloads", enabled: true, age: { value: 3, unit: "months" } }],
        enabled: false,
        backup_choice: "backup",
        preparation_state: "ready",
        next_due_at: "2026-12-31T09:00:00Z",
        last_outcome: "due",
      },
      {
        id: "legacy-mobile-paused-b",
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
      id: "legacy-mobile-active",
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
    await expectTouchTarget(review);
    await review.tap();
    const drawer = page.getByTestId("cleanup-schedule-editor-drawer");
    await expect(drawer).toBeVisible();
    await waitForDrawerInViewport(page, "cleanup-schedule-editor-drawer");
    await expect(drawer.getByTestId("cleanup-schedule-replace-warning")).toBeVisible();
    await drawer.getByRole("button", { name: "Cancel" }).tap();
    await expect(drawer).toBeHidden();
    await expect(review).toBeFocused();

    rules = [activeRule, pausedRules[1]];
    await page.reload();
    await expect(page.getByTestId("database-cleanup-schedule-state")).toHaveText("On");
    const activeRow = page.getByTestId("cleanup-schedule-rule-legacy-mobile-active");
    await expect(activeRow).toContainText("History compaction");
    await expect(activeRow).toContainText("Tool results and terminal output (3 months)");
    await expect(activeRow).toContainText("Historical diffs (3 months)");
    await expect(activeRow).toContainText("Next check:");
    await expect(page.getByTestId("cleanup-schedule-paused")).toHaveText(
      "1 old schedule is paused.",
    );
    await expect(page.getByTestId("cleanup-schedule-rule-legacy-mobile-paused-b")).toHaveCount(0);
    await expect
      .poll(() => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth))
      .toBe(true);
  });

  test("shows the changed options message after an edit but not after reload", async ({
    testPage: page,
  }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    const base = await cleanupStatus(page);
    const categories = ["tool_payloads", "historical_diffs", "cleanup_jobs"].map((id) => ({
      id,
      enabled: true,
      age: { value: 90, unit: "days" },
      cutoff: "2026-09-01T12:00:00Z",
      rows: 3,
      logical_removal_bytes: 4096,
      allocated_bytes: 4096,
      external_storage_bytes: 0,
      disk_savings_known: false,
      available: true,
      complete: true,
    }));
    const preview = {
      id: "preview-mobile-90",
      preview_id: "preview-mobile-90",
      kind: "analysis",
      state: "succeeded",
      phase: "succeeded",
      scope: "finished_or_archived",
      categories,
      coverage: { complete: true, partial: false, checked: 3 },
      checked: 3,
      selected_estimate_bytes: 12_288,
      expires_at: "2099-01-01T00:00:00Z",
      started_at: "2026-12-18T11:00:00Z",
      finished_at: "2026-12-18T11:01:00Z",
    };
    const run = {
      id: "run-mobile-90",
      preview_id: preview.preview_id,
      state: "succeeded",
      phase: "complete",
      started_at: "2026-12-18T11:02:00Z",
      finished_at: "2026-12-18T11:03:00Z",
      applied_rows: 3,
      removed_bytes: 4096,
      pages_committed: 1,
      backup: { choice: "skip", state: "skipped", verified: false },
      cleanup: { state: "succeeded", applied_rows: 3, removed_bytes: 4096, pages_committed: 1 },
      shrink: { state: "not_requested", requested: false },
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
          run,
          run_lookup: undefined,
          last: preview,
          preview_id: preview.preview_id,
          preview_expires_at: preview.expires_at,
          preview_stale: false,
          preview_expired: false,
        },
      });
    });
    await page.goto(RETENTION_ROUTE);
    await expect(page.getByTestId("cleanup-run-phase")).toContainText("Removed");
    await expect(page.getByTestId("database-cleanup-analysis-state")).toHaveCount(0);
    await expect(page.getByTestId("database-cleanup-analyze")).toHaveText("Check what to remove");
    await expect(page.getByTestId("database-cleanup-review")).toHaveCount(0);
    await openCleanupOptions(page, true);
    const categoryRow = page
      .getByTestId("database-cleanup-category-cleanup_jobs")
      .locator("xpath=ancestor::label");
    await categoryRow.tap();
    await expect(page.getByTestId("database-cleanup-analysis-state")).toHaveText(
      "Options changed.",
    );
    await expect(page.getByTestId("database-cleanup-review")).toHaveCount(0);
    await expect(page.getByTestId("database-cleanup-analyze")).toHaveText("Check again");
    await expect
      .poll(() => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth))
      .toBe(true);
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
    await page.setViewportSize({ width: 390, height: 844 });
    await page.goto(RETENTION_ROUTE);
    await page.getByTestId("database-cleanup-review").tap();
    const dialog = page.getByTestId("cleanup-review-drawer");
    await expect(dialog).toBeVisible();
    await waitForDrawerInViewport(page, "cleanup-review-drawer");
    await expect(dialog.getByTestId("cleanup-review-shrink-warning")).toHaveCount(0);
    await dialog.getByTestId("cleanup-review-shrink").tap();
    await expect(dialog.getByTestId("cleanup-review-space-shrink")).toHaveText(
      "Needs 6.0 GB, 5.0 GB left",
    );
    await expect(dialog.getByTestId("cleanup-review-shrink-warning")).toBeInViewport();
    await expect(dialog.getByTestId("cleanup-review-confirm")).toBeEnabled();
    await captureUi(page, testInfo, "phone-cleanup-space-warning-light-390x844");
  });
});
