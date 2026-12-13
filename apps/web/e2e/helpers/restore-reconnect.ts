import { expect, type Page } from "@playwright/test";

const system = "/api/v1/system";
const snapshot = "manual-restore-reconnect.db";
const backupRoute = `**${system}/backups`;
const recoveryRoute = `**${system}/restore-recovery/restore-test`;
const proofHeader = "x-kandev-restore-recovery";
const proof = "synthetic-restore-proof";

export async function verifyRestoreReconnect(page: Page) {
  let allowSuccess = false;
  await page.route(backupRoute, (route) =>
    route.fulfill({
      json: {
        snapshots: [
          { name: snapshot, kind: "manual", size_bytes: 1024, mtime: "2026-12-03T00:00:00Z" },
        ],
      },
    }),
  );
  await page.route(`${backupRoute}/${snapshot}/restore`, (route) =>
    route.fulfill({ status: 202, json: { job_id: "restore-test", recovery_proof: proof } }),
  );
  await page.route(recoveryRoute, (route) => {
    expect(route.request().headers()[proofHeader]).toBe(proof);
    return allowSuccess
      ? route.fulfill({
          json: {
            job: {
              id: "restore-test",
              kind: "restore",
              state: "succeeded",
              result: { restart_required: true },
            },
            boot_id: "before-restore",
            restart_supported: true,
          },
        })
      : route.fulfill({ status: 503, json: { code: "persistence_unavailable" } });
  });
  await page.route(`${recoveryRoute}/restart`, (route) => {
    expect(route.request().method()).toBe("POST");
    expect(route.request().headers()[proofHeader]).toBe(proof);
    return route.fulfill({ status: 202, json: { accepted: true } });
  });

  await page.goto("/settings/system/data-storage?tab=database");
  await page.getByTestId("system-backups-restore").click();
  await page.getByTestId("system-restore-input").fill("RESTORE");
  const unavailable = page.waitForResponse(
    (response) =>
      response.url().endsWith("/restore-recovery/restore-test") && response.status() === 503,
  );
  await page.getByTestId("system-restore-confirm").click();
  await unavailable;
  const restart = page.getByTestId("system-restore-restart");
  await expect(page.getByTestId("system-restore-pending")).toBeVisible();
  await expect(restart).toHaveCount(0);

  allowSuccess = true;
  await expect(restart).toBeVisible();
  const accepted = page.waitForResponse(
    (response) =>
      response.url().endsWith("/restore-recovery/restore-test/restart") &&
      response.status() === 202,
  );
  await restart.click();
  await accepted;
}
