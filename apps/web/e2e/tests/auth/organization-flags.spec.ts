import { expect, type BrowserContext, type Page } from "@playwright/test";
import path from "node:path";
import { backendFixture as test } from "../../fixtures/backend";
import { login, setupAdmin } from "../../helpers/auth";
import { waitForHttp } from "../../helpers/causal-waits";

/**
 * Organizations require Authentication & users. The dependency is enforced in
 * three places this spec exercises: Feature Toggles refuses the draft, the
 * runtime-flag API rejects the direct write, and startup applies persisted
 * overrides before it validates the pair.
 */
const ADMIN = { email: "flags@e2e.dev", password: "flagspass123", displayName: "Flag Admin" };
const DATABASE = "kandev-auth-organization-flags.db";
const AUTH_KEY = "features.auth";
const ORGANIZATIONS_KEY = "features.multiTenancy";

let admin: BrowserContext;

test.describe.serial("organization flag dependency", () => {
  test.beforeAll(async ({ backend, browser }) => {
    const databasePath = path.join(backend.tmpDir, DATABASE);

    // Create the account while authentication is on.
    await backend.restart({
      KANDEV_FEATURES_AUTH: "true",
      KANDEV_DATABASE_PATH: databasePath,
    });
    const bootstrap = await browser.newContext({ baseURL: backend.frontendUrl });
    await setupAdmin(bootstrap, backend.baseUrl, ADMIN);
    await bootstrap.close();

    // Persist both overrides while the instance is open. The environment does
    // not lock either flag on this restart, so they stay editable in Settings.
    await backend.restart({ KANDEV_DATABASE_PATH: databasePath });
    const seed = await browser.newContext({ baseURL: backend.frontendUrl });
    for (const key of [AUTH_KEY, ORGANIZATIONS_KEY]) {
      const response = await seed.request.patch(`${backend.baseUrl}/api/v1/runtime-flags/${key}`, {
        data: { override: true },
      });
      expect(response.status(), await response.text()).toBe(200);
    }
    await seed.close();

    // Restarting applies the persisted pair before startup validation runs.
    await backend.restart({ KANDEV_DATABASE_PATH: databasePath });
    admin = await browser.newContext({ baseURL: backend.frontendUrl });
    await login(admin, backend.baseUrl, ADMIN);
  });

  test.afterAll(async ({ backend }) => {
    await admin?.close();
    await backend.restart();
  });

  test("blocks an invalid draft and explains the prerequisite", async () => {
    const page = await admin.newPage();
    await openFeatureToggles(page);
    const authSwitch = page.getByRole("switch", { name: "Toggle Authentication & users" });
    const organizationsSwitch = page.getByRole("switch", { name: "Toggle Organizations" });
    await expect(authSwitch).toBeChecked();
    await expect(organizationsSwitch).toBeChecked();

    await authSwitch.click();

    const notice = page.getByTestId("feature-toggle-dependency-notice");
    await expect(notice).toContainText("Enable Authentication & users first.");
    await expect(page.getByRole("button", { name: "Save changes" })).toBeDisabled();

    await authSwitch.click();
    await expect(notice).toHaveCount(0);
    await expect(page.getByRole("button", { name: "Save changes" })).toHaveCount(0);
  });

  test("rejects a direct invalid write and keeps sign-in available", async ({ backend }) => {
    const response = await admin.request.patch(
      `${backend.baseUrl}/api/v1/runtime-flags/${AUTH_KEY}`,
      {
        data: { override: false },
      },
    );
    expect(response.status(), await response.text()).toBe(409);
    const body = (await response.json()) as { error_code?: string };
    expect(body.error_code).toBe("organization_requires_auth");

    const me = await admin.request.get(`${backend.baseUrl}/api/v1/auth/me`);
    expect(me.ok(), await me.text()).toBe(true);

    const flags = await readFlags(admin, backend.baseUrl);
    expect(flags[AUTH_KEY]).toMatchObject({ effective_value: true, override_value: true });
    expect(flags[ORGANIZATIONS_KEY]).toMatchObject({ effective_value: true, override_value: true });
  });

  test("saves both features off in safe order and survives restart", async ({ backend }) => {
    const page = await admin.newPage();
    await openFeatureToggles(page);
    const writes: string[] = [];
    page.on("request", (request) => {
      if (request.method() === "PATCH" && request.url().includes("/api/v1/runtime-flags/")) {
        writes.push(new URL(request.url()).pathname);
      }
    });

    await page.getByRole("switch", { name: "Toggle Authentication & users" }).click();
    await page.getByRole("switch", { name: "Toggle Organizations" }).click();
    const saved = waitForHttp(page, "PATCH", /\/api\/v1\/runtime-flags\/features\.auth$/);
    await page.getByRole("button", { name: "Save changes" }).click();
    await saved;
    await expect(page.getByText("Feature toggles saved")).toBeVisible();

    expect(writes).toEqual([
      `/api/v1/runtime-flags/${ORGANIZATIONS_KEY}`,
      `/api/v1/runtime-flags/${AUTH_KEY}`,
    ]);

    await backend.restart({ KANDEV_DATABASE_PATH: path.join(backend.tmpDir, DATABASE) });
    const flags = await readFlags(admin, backend.baseUrl);
    expect(flags[AUTH_KEY]?.effective_value).toBe(false);
    expect(flags[ORGANIZATIONS_KEY]?.effective_value).toBe(false);

    const reloaded = waitForHttp(page, "GET", /^\/api\/v1\/runtime-flags$/);
    await page.reload();
    await reloaded;
    await expect(
      page.getByRole("switch", { name: "Toggle Authentication & users" }),
    ).not.toBeChecked();
    await expect(page.getByRole("switch", { name: "Toggle Organizations" })).not.toBeChecked();
  });
});

async function openFeatureToggles(page: Page) {
  await page.goto("/settings/system/feature-toggles");
  await expect(page.getByTestId("feature-toggles-settings")).toBeVisible({ timeout: 15_000 });
}

async function readFlags(
  context: BrowserContext,
  baseUrl: string,
): Promise<Record<string, { effective_value: boolean; override_value: boolean | null }>> {
  const response = await context.request.get(`${baseUrl}/api/v1/runtime-flags`);
  expect(response.ok(), await response.text()).toBe(true);
  const body = (await response.json()) as {
    flags: { key: string; effective_value: boolean; override_value: boolean | null }[];
  };
  return Object.fromEntries(body.flags.map((flag) => [flag.key, flag]));
}
