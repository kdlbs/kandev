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
const INSTALLATION_CONTROLS = "/settings/system/installation-controls";
const FEATURE_TOGGLES = "/settings/system/feature-toggles";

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

  test("blocks the invalid Auth draft and wraps the prerequisite link on a phone", async () => {
    const page = await mobile.newPage();
    expect((await page.viewportSize())?.width).toBe(393);
    await openInstallationControls(page);
    const authSwitch = page.getByRole("switch", { name: "Toggle Authentication & users" });
    await authSwitch.tap();
    const blocked = page.getByTestId("installation-control-auth-blocked");
    await expect(blocked).toContainText("Turn off Organizations in Feature Toggles");
    await expect(blocked.getByRole("link", { name: "Feature Toggles" })).toHaveAttribute(
      "href",
      FEATURE_TOGGLES,
    );
    await expect(saveButton(page)).toBeDisabled();
    expect(
      await page.evaluate(
        () => document.documentElement.scrollWidth <= document.documentElement.clientWidth,
      ),
      "the dependency reason must wrap instead of overflowing the phone viewport",
    ).toBe(true);
    await authSwitch.tap();
    await expect(blocked).toHaveCount(0);
    await page.close();
  });

  test("disables both off in the safe order across two pages", async ({ backend }) => {
    const page = await mobile.newPage();
    const patches = trackRuntimeFlagPatches(page);

    await openFeatureToggles(page);
    const organizationsSwitch = page.getByRole("switch", { name: "Toggle Organizations" });
    await organizationsSwitch.tap();
    await expect(organizationsSwitch).not.toBeChecked();
    const savedOrganizations = waitForHttp(
      page,
      "PATCH",
      new RegExp(`/api/v1/runtime-flags/${ORGANIZATIONS_KEY}$`),
    );
    await saveButton(page).tap();
    await savedOrganizations;
    await expect(
      page.getByTestId("toast-message").getByText("Feature toggles saved"),
    ).toBeVisible();
    expect(patches.paths).toEqual([`/api/v1/runtime-flags/${ORGANIZATIONS_KEY}`]);

    patches.clear();
    await openInstallationControls(page);
    const authSwitch = page.getByRole("switch", { name: "Toggle Authentication & users" });
    await expect(authSwitch).toBeChecked();
    await authSwitch.tap();
    const savedAuth = waitForHttp(page, "PATCH", new RegExp(`/api/v1/runtime-flags/${AUTH_KEY}$`));
    await saveButton(page).tap();
    const dialog = page.getByTestId("auth-change-confirmation");
    await expect(dialog).toBeVisible();
    expect(patches.paths).toEqual([]);
    await dialog.getByRole("button", { name: "Disable", exact: true }).tap();
    await savedAuth;
    await expect(dialog).toBeHidden();
    expect(patches.paths).toEqual([`/api/v1/runtime-flags/${AUTH_KEY}`]);
    patches.stop();

    await backend.restart({ KANDEV_DATABASE_PATH: path.join(backend.tmpDir, DATABASE) });
    const flags = await readFlags(mobile, backend.baseUrl);
    expect(flags[AUTH_KEY]?.effective_value).toBe(false);
    expect(flags[ORGANIZATIONS_KEY]?.effective_value).toBe(false);

    await openInstallationControls(page);
    await expect(
      page.getByRole("switch", { name: "Toggle Authentication & users" }),
    ).not.toBeChecked();
    await openFeatureToggles(page);
    await expect(page.getByRole("switch", { name: "Toggle Organizations" })).not.toBeChecked();
    await page.close();
  });

  test("shows the reverse prerequisite link and enables Auth then Organizations", async ({
    backend,
  }) => {
    const page = await mobile.newPage();
    const patches = trackRuntimeFlagPatches(page);

    await openFeatureToggles(page);
    const organizationsSwitch = page.getByRole("switch", { name: "Toggle Organizations" });
    await organizationsSwitch.tap();
    const notice = page.getByTestId("feature-toggle-dependency-notice");
    await expect(notice).toContainText("Enable Authentication & users first.");
    await expect(notice.getByRole("link", { name: "Open Installation controls" })).toHaveAttribute(
      "href",
      INSTALLATION_CONTROLS,
    );
    await expect(saveButton(page)).toBeDisabled();
    await organizationsSwitch.tap();

    await openInstallationControls(page);
    const authSwitch = page.getByRole("switch", { name: "Toggle Authentication & users" });
    await authSwitch.tap();
    const savedAuth = waitForHttp(page, "PATCH", new RegExp(`/api/v1/runtime-flags/${AUTH_KEY}$`));
    await saveButton(page).tap();
    const dialog = page.getByTestId("auth-change-confirmation");
    await expect(dialog).toBeVisible();
    expect(patches.paths).toEqual([]);
    await dialog.getByRole("button", { name: "Enable", exact: true }).tap();
    await savedAuth;
    await expect(dialog).toBeHidden();
    expect(patches.paths).toEqual([`/api/v1/runtime-flags/${AUTH_KEY}`]);

    patches.clear();
    await openFeatureToggles(page);
    await organizationsSwitch.tap();
    const savedOrganizations = waitForHttp(
      page,
      "PATCH",
      new RegExp(`/api/v1/runtime-flags/${ORGANIZATIONS_KEY}$`),
    );
    await saveButton(page).tap();
    await savedOrganizations;
    expect(patches.paths).toEqual([`/api/v1/runtime-flags/${ORGANIZATIONS_KEY}`]);
    patches.stop();

    await backend.restart({ KANDEV_DATABASE_PATH: path.join(backend.tmpDir, DATABASE) });
    await login(mobile, backend.baseUrl, ADMIN);
    const flags = await readFlags(mobile, backend.baseUrl);
    expect(flags[AUTH_KEY]?.effective_value).toBe(true);
    expect(flags[ORGANIZATIONS_KEY]?.effective_value).toBe(true);

    await openInstallationControls(page);
    await expect(page.getByRole("switch", { name: "Toggle Authentication & users" })).toBeChecked();
    await openFeatureToggles(page);
    await expect(page.getByRole("switch", { name: "Toggle Organizations" })).toBeChecked();
    await page.close();
  });
});

function saveButton(page: Page) {
  return page
    .getByTestId("settings-floating-save")
    .getByRole("button", { name: "Save changes", exact: true });
}

function trackRuntimeFlagPatches(page: Page) {
  const paths: string[] = [];
  const listener = (request: import("@playwright/test").Request) => {
    if (request.method() !== "PATCH") return;
    const pathname = new URL(request.url()).pathname;
    if (pathname.startsWith("/api/v1/runtime-flags/")) paths.push(pathname);
  };
  page.on("request", listener);
  return {
    paths,
    clear: () => {
      paths.length = 0;
    },
    stop: () => page.off("request", listener),
  };
}

async function openFeatureToggles(page: Page) {
  await page.goto(FEATURE_TOGGLES);
  await expect(page.getByTestId("feature-toggles-settings")).toBeVisible({ timeout: 15_000 });
}

async function openInstallationControls(page: Page) {
  await page.goto(INSTALLATION_CONTROLS);
  await expect(page.getByTestId("installation-controls-settings")).toBeVisible({
    timeout: 15_000,
  });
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
