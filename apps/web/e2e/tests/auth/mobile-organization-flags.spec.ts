import { devices, expect, type BrowserContext, type Page } from "@playwright/test";
import path from "node:path";
import { backendFixture as test } from "../../fixtures/backend";
import { login, setupAdmin } from "../../helpers/auth";
import { waitForHttp } from "../../helpers/causal-waits";

const ADMIN = {
  email: "mobile-flags@e2e.dev",
  password: "flagspass123",
  displayName: "Mobile Flag",
};
const DATABASE = "kandev-mobile-organization-flags.db";
const AUTH_KEY = "features.auth";
const ORGANIZATIONS_KEY = "features.multiTenancy";

let mobile: BrowserContext;

test.describe.serial("organization flag dependency (mobile)", () => {
  test.beforeAll(async ({ backend, browser }) => {
    const databasePath = path.join(backend.tmpDir, DATABASE);
    await backend.restart({
      KANDEV_FEATURES_AUTH: "true",
      KANDEV_DATABASE_PATH: databasePath,
    });
    const bootstrap = await browser.newContext({ baseURL: backend.frontendUrl });
    await setupAdmin(bootstrap, backend.baseUrl, ADMIN);
    await bootstrap.close();

    await backend.restart({ KANDEV_DATABASE_PATH: databasePath });
    const seed = await browser.newContext({ baseURL: backend.frontendUrl });
    for (const key of [AUTH_KEY, ORGANIZATIONS_KEY]) {
      const response = await seed.request.patch(`${backend.baseUrl}/api/v1/runtime-flags/${key}`, {
        data: { override: true },
      });
      expect(response.status(), await response.text()).toBe(200);
    }
    await seed.close();

    await backend.restart({ KANDEV_DATABASE_PATH: databasePath });
    mobile = await browser.newContext({ ...devices["Pixel 5"], baseURL: backend.frontendUrl });
    await login(mobile, backend.baseUrl, ADMIN);
  });

  test.afterAll(async ({ backend }) => {
    await mobile?.close();
    await backend.restart();
  });

  test("shows the prerequisite and saves the safe order on a phone", async ({ backend }) => {
    const page = await mobile.newPage();
    expect((await page.viewportSize())?.width).toBe(393);
    await openFeatureToggles(page);
    const authSwitch = page.getByRole("switch", { name: "Toggle Authentication & users" });
    const organizationsSwitch = page.getByRole("switch", { name: "Toggle Organizations" });
    await expect(authSwitch).toBeChecked();
    await expect(organizationsSwitch).toBeChecked();

    await authSwitch.click();
    const notice = page.getByTestId("feature-toggle-dependency-notice");
    await expect(notice).toContainText("Enable Authentication & users first.");
    await expect(page.getByRole("button", { name: "Save changes" })).toBeDisabled();
    expect(
      await page.evaluate(
        () => document.documentElement.scrollWidth <= document.documentElement.clientWidth,
      ),
      "the dependency reason must wrap instead of overflowing the phone viewport",
    ).toBe(true);

    // Restore the valid draft, then save both changes off together.
    await authSwitch.click();
    const writes: string[] = [];
    page.on("request", (request) => {
      if (request.method() === "PATCH" && request.url().includes("/api/v1/runtime-flags/")) {
        writes.push(new URL(request.url()).pathname);
      }
    });
    await authSwitch.click();
    await organizationsSwitch.click();
    const saved = waitForHttp(page, "PATCH", /\/api\/v1\/runtime-flags\/features\.auth$/);
    await page.getByRole("button", { name: "Save changes" }).tap();
    await saved;
    await expect(page.getByText("Feature toggles saved")).toBeVisible();
    expect(writes).toEqual([
      `/api/v1/runtime-flags/${ORGANIZATIONS_KEY}`,
      `/api/v1/runtime-flags/${AUTH_KEY}`,
    ]);

    await backend.restart({ KANDEV_DATABASE_PATH: path.join(backend.tmpDir, DATABASE) });
    const response = await mobile.request.get(`${backend.baseUrl}/api/v1/runtime-flags`);
    expect(response.ok(), await response.text()).toBe(true);
    const body = (await response.json()) as {
      flags: { key: string; effective_value: boolean }[];
    };
    const flags = Object.fromEntries(body.flags.map((flag) => [flag.key, flag]));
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
