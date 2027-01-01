import { expect } from "@playwright/test";
import path from "node:path";
import { backendFixture as test } from "../../fixtures/backend";
import { login, setupAdmin } from "../../helpers/auth";
import {
  createMember,
  createSnapshotAsAdmin,
  BACKUPS_ROUTE,
  DATA_STORAGE_ROUTE,
  expectMemberApiGating,
  GATING_ADMIN,
  GATING_MEMBER,
  STORAGE_ROUTE,
} from "./data-storage-gating-helpers";

/**
 * System backups and storage maintenance act on the whole install: a snapshot
 * is a byte copy of the multi-user database, and a cleanup pass rewrites
 * shared state. Both are admin only on the backend, so their owning pages must
 * not offer a member controls that can only answer 403.
 *
 * Runs in the `auth` project (backend restarted with auth required). Serial:
 * the two tests share the admin, member, and snapshot created in beforeAll.
 * A per-file database keeps the single-shot auth setup from colliding with
 * the other auth specs sharing the worker; afterAll restarts to baseline.
 */
test.describe.serial("Data & Logs and Storage member gating", () => {
  let snapshotName = "";

  test.beforeAll(async ({ backend, browser }) => {
    await backend.restart({
      KANDEV_FEATURES_AUTH: "true",
      KANDEV_DATABASE_PATH: path.join(backend.tmpDir, "kandev-auth-data-storage.db"),
    });
    const adminContext = await browser.newContext({ baseURL: backend.frontendUrl });
    await setupAdmin(adminContext, backend.baseUrl, GATING_ADMIN);
    await login(adminContext, backend.baseUrl, GATING_ADMIN);
    await createMember(adminContext, backend.baseUrl);
    snapshotName = await createSnapshotAsAdmin(adminContext, backend.baseUrl);
    await adminContext.close();
  });

  test.afterAll(async ({ backend }) => {
    await backend.restart();
  });

  test("a member keeps the read-only view and no mutating control", async ({
    browser,
    backend,
  }) => {
    const ctx = await browser.newContext({ baseURL: backend.frontendUrl });
    await login(ctx, backend.baseUrl, GATING_MEMBER);
    await expectMemberApiGating(ctx, backend.baseUrl, snapshotName);

    const page = await ctx.newPage();
    await page.goto(DATA_STORAGE_ROUTE);

    // Members keep sanitized storage and the read-only cleanup explanation, with
    // no analyze, review, run, or schedule controls in the DOM.
    await expect(page.getByTestId("database-cleanup-card")).toBeVisible({ timeout: 15_000 });
    await expect(page.getByTestId("database-cleanup-member-note")).toBeVisible();
    await expect(page.getByTestId("database-cleanup-storage")).toBeVisible();
    await expect(page.getByTestId("database-cleanup-details-button")).toBeVisible();
    for (const id of [
      "database-cleanup-analyze",
      "database-cleanup-review",
      "cleanup-schedule-open",
      "cleanup-run-cancel",
    ]) {
      await expect(page.getByTestId(id)).toHaveCount(0);
    }

    // The Backups tab keeps the read-only listing and removes mutations.
    await page.goto(BACKUPS_ROUTE);
    const row = page.locator('[data-testid="system-backups-row"]', {
      has: page.locator(`[data-testid="system-backups-name"]`),
    });
    await expect(row.first()).toBeVisible({ timeout: 15_000 });
    await expect(page.getByTestId("system-backups-name").first()).toHaveText(snapshotName);
    await expect(page.getByTestId("system-backups-admin-only")).toBeVisible();
    await expect(page.getByTestId("system-backups-create")).toHaveCount(0);
    await expect(page.getByTestId("system-backups-download")).toHaveCount(0);
    await expect(page.getByTestId("system-backups-restore")).toHaveCount(0);
    await expect(page.getByTestId("system-backups-delete")).toHaveCount(0);

    await expect(page.getByTestId("storage-analyze")).toHaveCount(0);
    await expect(page.getByTestId("storage-review-open")).toHaveCount(0);

    await page.goto(STORAGE_ROUTE);
    // Storage keeps its controls visible but inert, with the reason attached.
    await expect(page.getByTestId("storage-analyze")).toBeDisabled();
    await expect(page.getByTestId("storage-review-open")).toBeDisabled();

    await ctx.close();
  });

  test("an admin still gets every control across both owning pages", async ({
    browser,
    backend,
  }) => {
    const ctx = await browser.newContext({ baseURL: backend.frontendUrl });
    await login(ctx, backend.baseUrl, GATING_ADMIN);

    const page = await ctx.newPage();
    await page.goto(DATA_STORAGE_ROUTE);

    await expect(page.getByTestId("database-cleanup-card")).toBeVisible({ timeout: 15_000 });
    await expect(page.getByTestId("database-cleanup-analyze")).toBeEnabled();
    await expect(page.getByTestId("cleanup-schedule-open")).toBeEnabled();
    await expect(page.getByTestId("database-cleanup-member-note")).toHaveCount(0);
    await expect(page.getByTestId("database-maintenance-admin-only")).toHaveCount(0);

    await page.goto(BACKUPS_ROUTE);
    await expect(page.getByTestId("system-backups-create")).toBeVisible({ timeout: 15_000 });
    await expect(page.getByTestId("system-backups-download").first()).toBeVisible();
    await expect(page.getByTestId("system-backups-restore").first()).toBeVisible();
    await expect(page.getByTestId("system-backups-delete").first()).toBeVisible();
    await expect(page.getByTestId("system-backups-admin-only")).toHaveCount(0);
    await expect(page.getByTestId("storage-analyze")).toHaveCount(0);
    await expect(page.getByTestId("storage-review-open")).toHaveCount(0);

    await page.goto(STORAGE_ROUTE);
    await expect(page.getByTestId("storage-analyze")).toBeEnabled();
    await expect(page.getByTestId("storage-review-open")).toBeEnabled();

    await ctx.close();
  });
});
