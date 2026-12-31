import { expect, type BrowserContext, type Page } from "@playwright/test";
import path from "node:path";
import { backendFixture as test } from "../../fixtures/backend";
import { login, setupAdmin } from "../../helpers/auth";
import { waitForHttp } from "../../helpers/causal-waits";

/**
 * Organizations require Authentication & users. Authentication is a stable
 * installation control, while Organizations stays an experimental Feature
 * Toggle. The dependency is enforced in the runtime-flag API and the two
 * settings pages link to each other when an edit would break it.
 */
const ADMIN = { email: "flags@e2e.dev", password: "flagspass123", displayName: "Flag Admin" };
const DATABASE = "kandev-auth-organization-flags.db";
const AUTH_KEY = "features.auth";
const ORGANIZATIONS_KEY = "features.multiTenancy";
const INSTALLATION_CONTROLS = "/settings/system/installation-controls";
const FEATURE_TOGGLES = "/settings/system/feature-toggles";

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

  test("blocks an invalid Auth draft and links to Feature Toggles", async () => {
    const page = await admin.newPage();
    await openInstallationControls(page);
    const authSwitch = page.getByRole("switch", { name: "Toggle Authentication & users" });
    await expect(authSwitch).toBeChecked();

    await authSwitch.click();
    const blocked = page.getByTestId("installation-control-auth-blocked");
    await expect(blocked).toContainText("Turn off Organizations in Feature Toggles");
    await expect(blocked.getByRole("link", { name: "Feature Toggles" })).toHaveAttribute(
      "href",
      FEATURE_TOGGLES,
    );
    await expect(saveButton(page)).toBeDisabled();

    await authSwitch.click();
    await expect(blocked).toHaveCount(0);
    await expect(page.getByTestId("settings-floating-save")).toHaveCount(0);
    await page.close();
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

  test("disables Organizations then Auth on separate pages and survives restart", async ({
    backend,
  }) => {
    const page = await admin.newPage();
    const patches = trackRuntimeFlagPatches(page);

    // Organizations off first from Feature Toggles.
    await openFeatureToggles(page);
    const organizationsSwitch = page.getByRole("switch", { name: "Toggle Organizations" });
    await expect(organizationsSwitch).toBeChecked();
    await organizationsSwitch.click();
    await expect(organizationsSwitch).not.toBeChecked();
    const savedOrganizations = waitForHttp(
      page,
      "PATCH",
      new RegExp(`/api/v1/runtime-flags/${ORGANIZATIONS_KEY}$`),
    );
    await saveButton(page).click();
    await savedOrganizations;
    await expect(
      page.getByTestId("toast-message").getByText("Feature toggles saved"),
    ).toBeVisible();
    expect(patches.paths).toEqual([`/api/v1/runtime-flags/${ORGANIZATIONS_KEY}`]);

    // Auth off second from Installation controls, behind confirmation.
    patches.clear();
    await openInstallationControls(page);
    const authSwitch = page.getByRole("switch", { name: "Toggle Authentication & users" });
    await expect(authSwitch).toBeChecked();
    await authSwitch.click();
    await expect(authSwitch).not.toBeChecked();
    const savedAuth = waitForHttp(page, "PATCH", new RegExp(`/api/v1/runtime-flags/${AUTH_KEY}$`));
    await saveButton(page).click();
    const dialog = page.getByTestId("auth-change-confirmation");
    await expect(dialog).toBeVisible();
    expect(patches.paths).toEqual([]);
    await dialog.getByRole("button", { name: "Disable", exact: true }).click();
    await savedAuth;
    await expect(dialog).toBeHidden();
    await expect(
      page.getByTestId("toast-message").getByText("Installation controls saved"),
    ).toBeVisible();
    expect(patches.paths).toEqual([`/api/v1/runtime-flags/${AUTH_KEY}`]);
    patches.stop();

    await backend.restart({ KANDEV_DATABASE_PATH: path.join(backend.tmpDir, DATABASE) });
    const flags = await readFlags(admin, backend.baseUrl);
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

  test("links the reverse prerequisite and enables Auth then Organizations", async ({
    backend,
  }) => {
    const page = await admin.newPage();
    const patches = trackRuntimeFlagPatches(page);

    // With Auth off, staging Organizations on explains and links back to
    // Installation controls without allowing the invalid save.
    await openFeatureToggles(page);
    const organizationsSwitch = page.getByRole("switch", { name: "Toggle Organizations" });
    await expect(organizationsSwitch).not.toBeChecked();
    await organizationsSwitch.click();
    const notice = page.getByTestId("feature-toggle-dependency-notice");
    await expect(notice).toContainText("Enable Authentication & users first.");
    await expect(notice.getByRole("link", { name: "Open Installation controls" })).toHaveAttribute(
      "href",
      INSTALLATION_CONTROLS,
    );
    await expect(saveButton(page)).toBeDisabled();
    await organizationsSwitch.click();
    await expect(notice).toHaveCount(0);
    await expect(page.getByTestId("settings-floating-save")).toHaveCount(0);

    // Auth on first from Installation controls, behind confirmation.
    await openInstallationControls(page);
    const authSwitch = page.getByRole("switch", { name: "Toggle Authentication & users" });
    await expect(authSwitch).not.toBeChecked();
    await authSwitch.click();
    await expect(authSwitch).toBeChecked();
    const savedAuth = waitForHttp(page, "PATCH", new RegExp(`/api/v1/runtime-flags/${AUTH_KEY}$`));
    await saveButton(page).click();
    const dialog = page.getByTestId("auth-change-confirmation");
    await expect(dialog).toBeVisible();
    expect(patches.paths).toEqual([]);
    await dialog.getByRole("button", { name: "Enable", exact: true }).click();
    await savedAuth;
    await expect(dialog).toBeHidden();
    await expect(
      page.getByTestId("toast-message").getByText("Installation controls saved"),
    ).toBeVisible();
    expect(patches.paths).toEqual([`/api/v1/runtime-flags/${AUTH_KEY}`]);

    // Organizations on second from Feature Toggles.
    patches.clear();
    await openFeatureToggles(page);
    await expect(organizationsSwitch).not.toBeChecked();
    await organizationsSwitch.click();
    await expect(organizationsSwitch).toBeChecked();
    const savedOrganizations = waitForHttp(
      page,
      "PATCH",
      new RegExp(`/api/v1/runtime-flags/${ORGANIZATIONS_KEY}$`),
    );
    await saveButton(page).click();
    await savedOrganizations;
    await expect(
      page.getByTestId("toast-message").getByText("Feature toggles saved"),
    ).toBeVisible();
    expect(patches.paths).toEqual([`/api/v1/runtime-flags/${ORGANIZATIONS_KEY}`]);
    patches.stop();

    await backend.restart({ KANDEV_DATABASE_PATH: path.join(backend.tmpDir, DATABASE) });
    await login(admin, backend.baseUrl, ADMIN);
    const flags = await readFlags(admin, backend.baseUrl);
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
