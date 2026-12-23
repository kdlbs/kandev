import { expect, test, type Page } from "@playwright/test";
import { startTeamSsoFixture, type TeamSsoFixture } from "../../fixtures/team-sso";

test.use({ ignoreHTTPSErrors: true });

async function loginLocal(page: Page, baseUrl: string, email: string, password: string) {
  await page.goto(`${baseUrl}/login`);
  await page.getByTestId("login-email").waitFor();
  await page.getByTestId("login-email").fill(email);
  await page.getByTestId("login-password").fill(password);
  await page.getByTestId("login-submit").click();
  await page.waitForURL((url) => url.pathname === "/");
}

async function loginOperator(page: Page, fixture: TeamSsoFixture) {
  await loginLocal(page, fixture.baseUrl, "operator@example.com", "operator-password");
}

test.describe.serial("mobile team SSO access", () => {
  let fixture: TeamSsoFixture;

  test.beforeAll(async () => {
    fixture = await startTeamSsoFixture();
  });

  test.beforeEach(async () => {
    await fixture.reset();
  });

  test.afterAll(async () => {
    await fixture.stop();
  });

  test("@sso05-policy phone rule editor has one scroll owner and restores focus", async ({
    page,
  }) => {
    await loginOperator(page, fixture);
    await page.goto(`${fixture.baseUrl}/settings/sso`);
    await expect(page.getByTestId("sso-policy-status")).toBeVisible({ timeout: 15_000 });
    await page.getByTestId("sso-rule-add").click();
    await expect(page.getByTestId("sso-rule-editor")).toBeVisible();
    await expect(page.getByTestId("sso-rule-group")).toBeFocused();
    await page.getByTestId("sso-rule-cancel").click();
    await expect(page.getByTestId("sso-rule-add")).toBeFocused();

    await page.getByTestId("sso-admin-groups").fill("platform-admin, release-admin");
    await page.getByTestId("sso-policy-password").fill("operator-password");
    await page.getByTestId("sso-policy-save").click();
    await expect(page.getByTestId("sso-policy-save-confirm")).toBeVisible();
    await page.getByTestId("sso-policy-save-confirm").click();
    await expect(page.getByTestId("sso-policy-status")).toContainText(/Suspended/i, {
      timeout: 15_000,
    });
    await expect(page.getByTestId("sso-coverage-review")).toBeVisible();
    const overflow = await page.evaluate(
      () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
    );
    expect(overflow).toBeLessThanOrEqual(1);
  });

  test("@sso05-managed phone member detail shows manual and managed roles", async ({ page }) => {
    await loginOperator(page, fixture);
    await page.goto(`${fixture.baseUrl}/settings/units`);
    await expect(page.getByTestId("units-page")).toBeVisible({ timeout: 15_000 });
    await page
      .getByTestId("unit-row")
      .filter({ hasText: "Shared" })
      .first()
      .getByTestId("unit-members")
      .click();
    await expect(page.getByTestId("unit-members-dialog")).toBeVisible();
    const row = page.getByTestId("unit-member-row").filter({ hasText: "linked-member" });
    await expect(row.getByTestId("unit-member-manual")).toBeVisible();
    await expect(row.getByTestId("unit-member-managed")).toBeVisible();
    await expect(row.getByTestId("unit-member-effective")).toContainText(/Maintainer/i);
    const overflow = await page.evaluate(
      () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
    );
    expect(overflow).toBeLessThanOrEqual(1);
  });

  test("@sso05-connection phone connect form remains usable", async ({ page }) => {
    await loginLocal(page, fixture.baseUrl, "member@example.com", "member-password");
    await page.goto(`${fixture.baseUrl}/settings/account/security`);
    await expect(page.getByTestId("account-sso-status")).toBeVisible({ timeout: 15_000 });
    await page.getByTestId("account-sso-connect").click();
    await expect(page.getByTestId("account-sso-connect-form")).toBeVisible();
    await page.getByTestId("account-sso-password").fill("member-password");
    await page.getByTestId("sso-connect-cancel").click();
    await expect(page.getByTestId("account-sso-connect")).toBeFocused();

    await fixture.setIdpMode({ mode: "cancel" });
    await page.getByTestId("account-sso-connect").click();
    await page.getByTestId("account-sso-password").fill("member-password");
    await page.getByTestId("account-sso-continue").click();
    await expect(page.getByTestId("account-sso-outcome")).toBeVisible({ timeout: 15_000 });
    await expect(page.getByTestId("account-sso-outcome")).toContainText(/cancelled/i);
    expect(new URL(page.url()).searchParams.get("sso")).toBeNull();
  });

  test("@sso05-accessible phone long copy wraps without horizontal overflow", async ({
    page,
    context,
  }) => {
    await loginOperator(page, fixture);
    await context.addCookies([{ name: "kandev_locale", value: "pseudo", url: fixture.baseUrl }]);
    await page.goto(`${fixture.baseUrl}/settings/sso`);
    await expect(page.getByTestId("sso-settings-page")).toBeVisible({ timeout: 15_000 });
    await expect(page.getByTestId("sso-policy-status")).toBeVisible();
    await page.getByTestId("sso-rule-add").click();
    await expect(page.getByTestId("sso-rule-editor")).toBeVisible();
    await expect(page.getByTestId("sso-rule-unit")).toBeVisible();
    await page.getByTestId("sso-rule-cancel").click();
    await expect(page.getByTestId("sso-rule-add")).toBeFocused();
    const overflow = await page.evaluate(
      () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
    );
    expect(overflow).toBeLessThanOrEqual(1);
    const box = await page.getByTestId("sso-policy-save").boundingBox();
    expect(box?.height ?? 0).toBeGreaterThanOrEqual(44);
  });

  test("@sso05-upgrade phone unactivated login keeps password path", async ({ page }) => {
    await page.goto(`${fixture.baseUrl}/login`);
    await expect(page.getByTestId("login-email")).toBeVisible();
    await expect(page.getByTestId("login-password")).toBeVisible();
    await expect(page.getByTestId("login-submit")).toBeVisible();
    await page.getByTestId("login-email").fill("member@example.com");
    await page.getByTestId("login-password").fill("member-password");
    await page.getByTestId("login-submit").click();
    await page.waitForURL((url) => url.pathname === "/");
    await page.goto(`${fixture.baseUrl}/settings/account/security`);
    await page.reload();
    await expect(page.getByTestId("account-sso-card")).toBeVisible({ timeout: 15_000 });
  });
});
