import path from "node:path";
import { test, expect, type Page } from "../../fixtures/test-base";
import { DatabaseSync } from "../../helpers/node-sqlite";
import {
  cleanupStatus,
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

test.describe("Database cleanup workspace", () => {
  test("moves backups to their own tab, opens details, and stores a local size warning", async ({
    testPage: page,
  }) => {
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
    await details.getByRole("button", { name: "Close" }).click();
    await expect(details).toBeHidden();
    await expect(page.getByTestId("database-cleanup-size-warning-active")).toBeVisible();
    await page.reload();
    await expect(page.getByTestId("database-cleanup-size-warning-active")).toBeVisible();
    await page.getByTestId("database-cleanup-size-warning-disable").click();
    await expect(page.getByTestId("database-cleanup-size-warning-active")).toHaveCount(0);
    await expect(page.getByTestId("database-cleanup-set-size-warning")).toBeVisible();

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

  test("keeps review disabled with actionable stale, empty, partial, and failed states", async ({
    testPage: page,
  }) => {
    const scenario = await mockCleanupStatus(page);
    await page.goto(RETENTION_ROUTE);
    await expect(page.getByTestId("database-cleanup-analysis-state")).toHaveText(
      "This estimate is stale. Analyze again.",
    );
    await expect(page.getByTestId("database-cleanup-review")).toBeDisabled();

    scenario.show("empty");
    await page.reload();
    await expect(page.getByTestId("database-cleanup-analysis-state")).toHaveText(
      "No matching details. Change the period or scope.",
    );
    await expect(page.getByTestId("database-cleanup-review")).toBeDisabled();
    await page.getByTestId("database-cleanup-change-period").click();
    await expect(page.getByTestId("database-cleanup-period")).toBeFocused();

    scenario.show("partial");
    await page.reload();
    await expect(page.getByTestId("database-cleanup-analysis-state")).toContainText(
      "Partial analysis: 482 checked",
    );
    await expect(page.getByTestId("database-cleanup-review")).toBeDisabled();

    scenario.show("failed");
    await page.reload();
    await expect(page.getByTestId("database-cleanup-analysis-state")).toHaveText(
      "Analysis failed. Retry analysis.",
    );
    await expect(page.getByTestId("database-cleanup-analyze")).toBeEnabled();
  });

  test("reviews, confirms once with backup and shrink, and retains the receipt after reload", async ({
    testPage: page,
    backend,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);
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
      const draft = page.getByTestId("database-cleanup-period");
      await draft.click();
      await page.getByRole("option", { name: "7 days", exact: true }).click();
      await expect(page.getByTestId("database-cleanup-analysis-state")).toHaveText(
        "Selection changed. Analyze again.",
      );
      await expect(page.getByTestId("database-cleanup-review")).toBeDisabled();
      await expect(
        page.getByTestId("database-cleanup-category-estimate-tool_payloads"),
      ).toHaveCount(0);
      await draft.click();
      await page.getByRole("option", { name: "90 days", exact: true }).click();
      await expect(page.getByTestId("database-cleanup-review")).toBeEnabled();

      await page.getByTestId("database-cleanup-review").click();
      const dialog = page.getByTestId("cleanup-review-dialog");
      await expect(dialog).toBeVisible();
      await expect(dialog).toContainText("Review one-time cleanup");
      await expect(dialog).toContainText("Finished or archived tasks");
      await expect(dialog).toContainText("Always kept: conversations");
      await expect(dialog.getByTestId("cleanup-review-backup")).toHaveAttribute(
        "aria-checked",
        "true",
      );
      await expect(dialog.getByTestId("cleanup-review-backup-help")).toContainText(
        "A verified backup will be created",
      );
      await expect(dialog.getByTestId("cleanup-review-backup-destination")).toContainText(
        "Backup destination",
      );
      await expect(dialog.getByTestId("cleanup-review-space-backup")).toContainText("Backup needs");
      await expect(dialog.getByTestId("cleanup-review-warning")).toContainText(
        "restore the verified backup",
      );
      await dialog.getByTestId("cleanup-review-shrink").click();
      await expect(dialog.getByTestId("cleanup-review-shrink")).toHaveAttribute(
        "aria-checked",
        "true",
      );
      await expect(dialog.getByTestId("cleanup-review-space-shrink")).toContainText("Shrink needs");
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
      await expect(page.getByTestId("cleanup-run-receipt")).toBeVisible({ timeout: 60_000 });
      await expect
        .poll(async () => (await cleanupStatus(page)).run?.state, { timeout: 60_000 })
        .toBe("succeeded");
      await expect(page.getByTestId("cleanup-run-backup")).toContainText("Verified backup");
      await expect(page.getByTestId("cleanup-run-cleanup")).toContainText("Removed");
      await expect(page.getByTestId("cleanup-run-shrink")).toContainText("Database file shrank");
      await expect(page.getByTestId("cleanup-run-database-delta")).toBeVisible();
      await expect(page.getByTestId("cleanup-run-net-delta")).toBeVisible();

      const reduced = readRetentionMessage(backend.tmpDir, old.messageId);
      expect(reduced.metadata.payload_retention.version).toBe(1);
      expect(readRetentionMessage(backend.tmpDir, recent.messageId)).toEqual(protectedOriginal);
      const after = await backupNames(page);
      const added = after.filter((snapshot) => !before.some((item) => item.name === snapshot.name));
      expect(added.length).toBeGreaterThan(0);

      await page.reload();
      await expect(page.getByTestId("cleanup-run-receipt")).toBeVisible();
      await expect(page.getByTestId("cleanup-run-saved")).toContainText("Cleanup saved");
      await expect(page.getByTestId("database-cleanup-analysis-state")).toContainText(
        "estimate was used",
      );
      await expect(page.getByTestId("database-cleanup-review")).toBeDisabled();
      await expect(
        page.getByTestId("database-cleanup-category-estimate-tool_payloads"),
      ).toHaveCount(0);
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
      await expect(page.getByTestId("cleanup-run-receipt")).toBeVisible();
      await expect(page.getByTestId("cleanup-run-retry-shrink")).toHaveCount(0);
      await expect(page.getByTestId("cleanup-run-low-space")).toHaveCount(0);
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

  test("requires separate schedule confirmation and edits recurrence independently", async ({
    testPage: page,
  }) => {
    await resetRetention(page);
    const priorRunId = (await cleanupStatus(page)).run?.id;
    try {
      await page.goto(RETENTION_ROUTE);
      await expect(page.getByTestId("database-cleanup-schedule-state")).toHaveText(
        "Automatic cleanup: off",
      );
      await page.getByTestId("cleanup-schedule-open").click();
      let editor = page.getByTestId("cleanup-schedule-editor-dialog");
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
      await expect(page.getByTestId("database-cleanup-schedule-state")).toContainText(
        "Automatic cleanup: on",
      );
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
      await expect(page.getByTestId("database-cleanup-schedule-state")).toHaveText(
        "Automatic cleanup: off",
      );
      expect((await cleanupStatus(page)).run?.id).toBe(priorRunId);
    } finally {
      await resetRetention(page);
    }
  });
});
