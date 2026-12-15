import { expect, type BrowserContext } from "@playwright/test";
import path from "node:path";
import { backendFixture as test } from "../../fixtures/backend";
import { login, setupAdmin } from "../../helpers/auth";
import { waitForHttp, watchWs } from "../../helpers/causal-waits";

/**
 * An instance operator may manage organizations but must not be able to
 * suspend or delete the organization their own account belongs to. Other
 * organizations keep their normal suspend, resume, and type-to-confirm delete
 * journeys.
 */
const ADMIN = { email: "org-operator@e2e.dev", password: "operatorpass123", displayName: "Olive" };
const OTHER_ADMIN = {
  email: "globex-admin@e2e.dev",
  password: "globexpass123",
  displayName: "Gina Globex",
};
const DATABASE = "kandev-auth-organizations.db";

type Org = { id: string; name: string; slug: string; status: string };

let admin: BrowserContext;
let own: Org;
let other: Org;

test.describe.serial("organization operator self-actions", () => {
  test.beforeAll(async ({ backend, browser }) => {
    await backend.restart({
      KANDEV_FEATURES_AUTH: "true",
      KANDEV_FEATURES_MULTI_TENANCY: "true",
      KANDEV_DATABASE_PATH: path.join(backend.tmpDir, DATABASE),
    });
    admin = await browser.newContext({ baseURL: backend.frontendUrl });
    await setupAdmin(admin, backend.baseUrl, ADMIN);
    await login(admin, backend.baseUrl, ADMIN);

    const current = await admin.request.get(`${backend.baseUrl}/api/v1/orgs/current`);
    expect(current.ok(), await current.text()).toBe(true);
    own = ((await current.json()) as { org: Org }).org;

    const created = await admin.request.post(`${backend.baseUrl}/api/v1/instance/orgs`, {
      data: { name: "Globex Industries" },
    });
    expect(created.status(), await created.text()).toBe(200);
    other = (await created.json()) as Org;
    const firstAdmin = await admin.request.post(
      `${backend.baseUrl}/api/v1/instance/orgs/${other.id}/admins`,
      { data: OTHER_ADMIN },
    );
    expect(firstAdmin.status(), await firstAdmin.text()).toBe(200);
  });

  test.afterAll(async ({ backend }) => {
    await admin?.close();
    await backend.restart();
  });

  test("direct self-suspension and self-deletion return 409 without changing anything", async ({
    backend,
  }) => {
    const suspend = await admin.request.patch(`${backend.baseUrl}/api/v1/instance/orgs/${own.id}`, {
      data: { status: "suspended" },
    });
    expect(suspend.status(), await suspend.text()).toBe(409);
    const suspendBody = (await suspend.json()) as { error_code?: string; action?: string };
    expect(suspendBody.error_code).toBe("organization_self_action_forbidden");
    expect(suspendBody.action).toBe("suspend");

    const combined = await admin.request.patch(
      `${backend.baseUrl}/api/v1/instance/orgs/${own.id}`,
      { data: { name: "Renamed while suspended", status: "suspended" } },
    );
    expect(combined.status(), await combined.text()).toBe(409);

    const deleted = await admin.request.delete(
      `${backend.baseUrl}/api/v1/instance/orgs/${own.id}`,
      { data: { slug: own.slug } },
    );
    expect(deleted.status(), await deleted.text()).toBe(409);
    expect(((await deleted.json()) as { action?: string }).action).toBe("delete");

    const current = await admin.request.get(`${backend.baseUrl}/api/v1/orgs/current`);
    expect(current.ok(), await current.text()).toBe(true);
    const after = ((await current.json()) as { org: Org }).org;
    expect(after.id).toBe(own.id);
    expect(after.name).toBe(own.name);
    expect(after.status).toBe("active");

    const me = await admin.request.get(`${backend.baseUrl}/api/v1/auth/me`);
    expect(me.ok(), await me.text()).toBe(true);

    const page = await admin.newPage();
    const listed = waitForHttp(page, "GET", /^\/api\/v1\/instance\/orgs$/);
    await page.goto("/settings/system/organizations");
    await listed;
    const ownRow = page.getByTestId("organization-row").filter({ hasText: own.name });
    await expect(ownRow.getByText("Active", { exact: true })).toBeVisible();
    await expect(ownRow.getByTestId("organization-self-action-reason")).toContainText(
      "You can't suspend or delete your own organization.",
    );
    await page.close();
  });

  test("desktop shows the reason and still manages another organization", async () => {
    const page = await admin.newPage();
    watchWs(page);
    const currentOrgLoaded = waitForHttp(page, "GET", /^\/api\/v1\/orgs\/current$/);
    const organizationsLoaded = waitForHttp(page, "GET", /^\/api\/v1\/instance\/orgs$/);
    await page.goto("/settings/system/organizations");
    await Promise.all([currentOrgLoaded, organizationsLoaded]);
    const ownRow = page.getByTestId("organization-row").filter({ hasText: own.name });
    const otherRow = page.getByTestId("organization-row").filter({ hasText: other.name });
    await expect(ownRow).toBeVisible({ timeout: 15_000 });
    await expect(otherRow).toBeVisible();

    await expect(ownRow.getByRole("button", { name: "Suspend" })).toBeDisabled();
    await expect(ownRow.getByRole("button", { name: "Delete organization" })).toBeDisabled();
    await expect(ownRow.getByTestId("organization-self-action-reason")).toContainText(
      "You can't suspend or delete your own organization.",
    );
    await expect(otherRow.getByRole("button", { name: "Suspend" })).toBeEnabled();

    const suspended = waitForHttp(page, "PATCH", new RegExp(`/api/v1/instance/orgs/${other.id}$`));
    await otherRow.getByRole("button", { name: "Suspend" }).click();
    expect((await suspended).status()).toBe(200);
    await expect(otherRow.getByText("Suspended", { exact: true })).toBeVisible();
    const suspendedReload = waitForHttp(page, "GET", /^\/api\/v1\/instance\/orgs$/);
    await page.reload();
    await suspendedReload;
    await expect(otherRow.getByText("Suspended", { exact: true })).toBeVisible();

    const resumed = waitForHttp(page, "PATCH", new RegExp(`/api/v1/instance/orgs/${other.id}$`));
    await otherRow.getByRole("button", { name: "Resume" }).click();
    expect((await resumed).status()).toBe(200);
    await expect(otherRow.getByText("Active", { exact: true })).toBeVisible();
    const resumedReload = waitForHttp(page, "GET", /^\/api\/v1\/instance\/orgs$/);
    await page.reload();
    await resumedReload;
    await expect(otherRow.getByText("Active", { exact: true })).toBeVisible();

    await otherRow.getByRole("button", { name: "Delete organization" }).click();
    const dialog = page.getByRole("dialog");
    await expect(dialog).toContainText(other.name);
    await dialog.getByLabel(/Type .* to confirm/).fill(other.slug);
    const deleted = waitForHttp(page, "DELETE", new RegExp(`/api/v1/instance/orgs/${other.id}$`));
    await dialog.getByRole("button", { name: "Delete organization" }).click();
    expect((await deleted).status()).toBe(200);
    await expect(page.getByTestId("organization-row").filter({ hasText: other.name })).toHaveCount(
      0,
    );
    const deletedReload = waitForHttp(page, "GET", /^\/api\/v1\/instance\/orgs$/);
    await page.reload();
    await deletedReload;
    await expect(page.getByTestId("organization-row").filter({ hasText: other.name })).toHaveCount(
      0,
    );
  });
});
