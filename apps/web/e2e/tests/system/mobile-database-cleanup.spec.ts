import { test, expect, type Page } from "../../fixtures/test-base";
import {
  cleanupStatus,
  expectTouchTarget,
  readRetentionMessage,
  resetRetention,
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

test.describe("Database cleanup on phones", () => {
  test("keeps storage, details, local warning, and backup navigation usable without overflow", async ({
    testPage: page,
  }) => {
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
    await expectTouchTarget(page.getByTestId("database-cleanup-details-button"));
    await page.getByTestId("database-cleanup-details-button").tap();
    const drawer = page.getByTestId("database-cleanup-details-drawer");
    await expect(drawer).toBeVisible();
    await waitForDrawerInViewport(page, "database-cleanup-details-drawer");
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
  }) => {
    test.setTimeout(120_000);
    await resetRetention(page);
    const old = await seedRetentionTask(backend.tmpDir, apiClient, seedData, false);
    const recent = await seedRetentionTask(backend.tmpDir, apiClient, seedData, true);
    const protectedOriginal = readRetentionMessage(backend.tmpDir, recent.messageId);
    try {
      await page.goto(RETENTION_ROUTE);
      for (const id of [
        "database-cleanup-period",
        "database-cleanup-scope",
        "database-cleanup-analyze",
      ]) {
        await expectTouchTarget(page.getByTestId(id));
      }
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
      await expectTouchTarget(page.getByTestId("database-cleanup-review"));
      await page.getByTestId("database-cleanup-review").tap();
      const drawer = page.getByTestId("cleanup-review-drawer");
      await expect(drawer).toBeVisible();
      await waitForDrawerInViewport(page, "cleanup-review-drawer");
      await expect(drawer).toContainText("Review one-time cleanup");
      await expect(drawer).toContainText("Always kept: conversations");
      const backup = drawer.getByTestId("cleanup-review-backup");
      await expect(backup).toHaveAttribute("aria-checked", "true");
      await expect(drawer.getByTestId("cleanup-review-backup-help")).toContainText(
        "A verified backup will be created",
      );
      await expect(drawer.getByTestId("cleanup-review-backup-destination")).toContainText(
        "Backup destination",
      );
      await expect(drawer.getByTestId("cleanup-review-space-backup")).toContainText("Backup needs");
      await expectTouchTarget(drawer.getByTestId("cleanup-review-backup-row"));
      await backup.tap();
      await expect(backup).toHaveAttribute("aria-checked", "false");
      await expect(drawer.getByTestId("cleanup-review-backup-help")).toContainText(
        "No backup will be created",
      );
      await expect(drawer.getByTestId("cleanup-review-backup-destination")).toHaveCount(0);
      await expect(drawer.getByTestId("cleanup-review-space-backup")).toContainText(
        "Backup skipped",
      );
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
      await expect(page.getByTestId("cleanup-run-receipt")).toBeVisible({ timeout: 15_000 });
      const run = await cleanupStatus(page);
      expect(run.run?.id).toBe(runId);
      expect(run.run?.backup?.choice).toBe("skip");
      expect(
        readRetentionMessage(backend.tmpDir, old.messageId).metadata.payload_retention.version,
      ).toBe(1);
      expect(readRetentionMessage(backend.tmpDir, recent.messageId)).toEqual(protectedOriginal);
      await page.reload();
      await expect(page.getByTestId("cleanup-run-receipt")).toBeVisible();
      await expect(page.getByTestId("database-cleanup-review")).toBeDisabled();
      await expect
        .poll(() => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth))
        .toBe(true);
    } finally {
      await resetRetention(page);
      await apiClient.deleteTask(old.taskId);
      await apiClient.deleteTask(recent.taskId);
    }
  });

  test("explains stale and empty estimates with next actions on a phone", async ({
    testPage: page,
  }) => {
    await mockCleanupState(page, "stale");
    await page.goto(RETENTION_ROUTE);
    await expect(page.getByTestId("database-cleanup-analysis-state")).toHaveText(
      "This estimate is stale. Analyze again.",
    );
    await expect(page.getByTestId("database-cleanup-review")).toBeDisabled();
    await page.unroute("**/api/v1/system/database/cleanup");
    await mockCleanupState(page, "empty");
    await page.reload();
    await expect(page.getByTestId("database-cleanup-analysis-state")).toHaveText(
      "No matching details. Change the period or scope.",
    );
    await expect(page.getByTestId("database-cleanup-review")).toBeDisabled();
    const change = page.getByTestId("database-cleanup-change-period");
    await expectTouchTarget(change);
    await change.tap();
    await expect(page.getByTestId("database-cleanup-period")).toBeFocused();
    await expect
      .poll(() => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth))
      .toBe(true);
  });
});
