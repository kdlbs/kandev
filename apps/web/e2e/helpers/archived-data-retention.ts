import { expect, type Page } from "@playwright/test";
import { CLEANUP_API, cleanupStatus, RETENTION_ROUTE } from "./tool-payload-retention";

export const retentionSettings = RETENTION_ROUTE;

export async function expectLegacyCleanupConflict(page: Page, path: string, data: unknown) {
  const response = await page.request.put(`${CLEANUP_API.replace("/cleanup", "")}/${path}`, {
    data,
  });
  expect(response.status(), await response.text()).toBe(409);
  expect(await response.json()).toEqual({
    code: "cleanup_policy_adopted",
    settings_path: "/settings/system/data-storage?tab=database#system-database-cleanup",
  });
}

export async function expectCleanupAdopted(page: Page) {
  await expect.poll(async () => (await cleanupStatus(page)).adoption?.adopted).toBe(true);
}
