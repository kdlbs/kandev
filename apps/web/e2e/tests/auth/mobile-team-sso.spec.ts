import { expect, test, type Page } from "@playwright/test";
import pseudoSettings from "../../../src/locales/pseudo/settings.json";
import { checkStaleDraft, startTeamSsoFixture, type TeamSsoFixture } from "../../fixtures/team-sso";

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

for (const variant of ["upgrade", "upgrade-v2"] as const) {
  test(`@rollback-unprepared ${variant} keeps the phone deep link denied`, async ({ page }) => {
    const fixture = await startTeamSsoFixture(variant);
    try {
      await loginLocal(page, fixture.baseUrl, "admin@example.test", "correct-horse-battery");
      await page.goto(`${fixture.baseUrl}/settings/sso`);
      await expect(page.getByTestId("sso-access-denied")).toBeVisible();
      await expect(page.getByRole("link", { name: /back to settings/i })).toBeVisible();
      await expect(page.getByTestId("sso-create-draft-toggle")).toHaveCount(0);
      await page.screenshot({
        path: test.info().outputPath("phone-denied.png"),
        animations: "disabled",
      });
    } finally {
      await fixture.stop();
    }
  });
}

test("@rollback-prepared phone operators can save and reload a draft in legacy mode", async ({
  page,
}) => {
  const fixture = await startTeamSsoFixture("prepared-legacy");
  try {
    await loginOperator(page, fixture);
    await page.goto(`${fixture.baseUrl}/settings/sso`);
    await page.getByTestId("sso-create-draft-toggle").click();
    await page.getByTestId("sso-draft-plugin-id").fill("plugin-phone-draft");
    await page.getByTestId("sso-draft-provider-id").fill("phone-provider");
    await page.getByTestId("sso-draft-issuer").fill(fixture.idpOrigin);
    await page.getByTestId("sso-draft-endpoint").fill(`${fixture.idpOrigin}/authorize`);
    await page.getByTestId("sso-draft-client-id").fill("phone-client");
    await page.getByTestId("sso-draft-secret-ref").fill("phone-secret");
    await page.getByTestId("sso-draft-scope-kind").selectOption("organization");
    await page.getByTestId("sso-draft-org-id").fill("org-a");
    await page.getByTestId("sso-draft-admission-domains").fill("example.com");
    await page.getByTestId("sso-draft-password").fill("operator-password");
    const saved = page.waitForResponse(
      (response) =>
        response.request().method() === "POST" &&
        response.url().endsWith("/api/v1/sso/admin/bindings"),
    );
    await page.getByTestId("sso-draft-submit").click();
    expect((await saved).status()).toBe(201);
    await page.reload();
    await page.getByRole("tab", { name: "phone-provider", exact: true }).click();
    await expect(
      page.getByTestId("sso-policy-status").getByText("Draft", { exact: true }),
    ).toBeVisible();
    await expect(page.getByTestId("sso-policy-enabled")).not.toBeChecked();
    await expect(page.getByTestId("sso-admission-domains")).toHaveValue("example.com");
    const overflow = await page.evaluate(
      () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
    );
    expect(overflow).toBeLessThanOrEqual(1);
    await checkStaleDraft(page, "phone-provider", "phone");
  } finally {
    await fixture.stop();
  }
});

async function checkRuleRotation(page: Page) {
  const group = page.getByTestId("sso-rule-group");
  const unit = page.getByTestId("sso-rule-unit");
  const role = page.getByTestId("sso-rule-role");
  const cancel = page.getByTestId("sso-rule-cancel");
  const done = page.getByTestId("sso-rule-done");
  const phoneDialog = page.getByRole("dialog", { name: "Edit rule" });
  await group.fill("design-review");
  const [selected] = await unit.selectOption({ index: 3 });
  await role.selectOption("viewer");
  await page.setViewportSize({ width: 844, height: 390 });
  await expect(phoneDialog).toBeVisible();
  await page.setViewportSize({ width: 844, height: 900 });
  await expect(phoneDialog).toHaveCount(0);
  await page.setViewportSize({ width: 390, height: 844 });
  await expect(phoneDialog).toBeVisible();
  await expect.soft(group).toHaveValue("design-review");
  await expect.soft(unit).toHaveValue(selected);
  await expect.soft(role).toHaveValue("viewer");
  await cancel.press("Tab");
  await expect.soft(done).toBeFocused();
  await done.press("Shift+Tab");
  await expect(cancel).toBeFocused();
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
  }, testInfo) => {
    await loginOperator(page, fixture);
    await page.goto(`${fixture.baseUrl}/settings/sso`);
    await expect(page.getByTestId("sso-policy-status")).toBeVisible({ timeout: 15_000 });
    await page.getByTestId("sso-rule-add").click();
    await expect(page.getByTestId("sso-rule-editor")).toBeVisible();
    await expect(page.getByTestId("sso-rule-group")).toBeFocused();
    await page.screenshot({
      path: testInfo.outputPath("phone-rule-editor.png"),
      fullPage: true,
      animations: "disabled",
    });
    await checkRuleRotation(page);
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
    await page.getByTestId("sso-coverage-review").scrollIntoViewIfNeeded();
    await page.screenshot({
      path: testInfo.outputPath("phone-coverage-review.png"),
      animations: "disabled",
    });
    const overflow = await page.evaluate(
      () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
    );
    expect(overflow).toBeLessThanOrEqual(1);
  });

  test("@sso05-managed phone member detail shows manual and managed roles", async ({
    page,
  }, testInfo) => {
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
    await page.screenshot({
      path: testInfo.outputPath("phone-mixed-sources.png"),
      fullPage: true,
      animations: "disabled",
    });
    const overflow = await page.evaluate(
      () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
    );
    expect(overflow).toBeLessThanOrEqual(1);

    await fixture.advanceClock(8 * 60 * 60 + 60);
    await page.reload();
    await expect(page.getByTestId("units-page")).toBeVisible({ timeout: 15_000 });
    await page
      .getByTestId("unit-row")
      .filter({ hasText: "Shared" })
      .first()
      .getByTestId("unit-members")
      .click();
    await expect(page.getByTestId("unit-members-dialog")).toBeVisible();
    const expiredRow = page.getByTestId("unit-member-row").filter({ hasText: "linked-member" });
    await expect(expiredRow.getByTestId("unit-member-managed")).toContainText(/Expired/i);
    await expect(expiredRow.getByTestId("unit-member-effective")).toContainText(/Viewer/i);
    await page.screenshot({
      path: testInfo.outputPath("phone-expired-members.png"),
      fullPage: true,
      animations: "disabled",
    });
    await page.keyboard.press("Escape");

    await page.goto(`${fixture.baseUrl}/settings/sso`);
    await expect(page.getByTestId("sso-linked-accounts")).toBeVisible({ timeout: 15_000 });
    const revoke = page.getByTestId("sso-link-revoke").first();
    await revoke.scrollIntoViewIfNeeded();
    await revoke.tap();
    const confirmDialog = page.getByTestId("sso-confirm-dialog");
    await expect(confirmDialog).toBeVisible();
    await expect(confirmDialog.getByTestId("sso-confirm-password")).toBeVisible();
    await expect(confirmDialog).toContainText("Revoke managed access for linked-member?");
    await expect(confirmDialog).not.toContainText("{{account}}");
    await page.screenshot({
      path: testInfo.outputPath("phone-revoke-confirmation.png"),
      fullPage: true,
      animations: "disabled",
    });
    await page.keyboard.press("Escape");
    await expect(confirmDialog).toBeHidden();
    await expect(revoke).toBeFocused();
  });

  test("@sso05-connection phone connect form remains usable", async ({
    page,
    context,
  }, testInfo) => {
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
    await page.screenshot({
      path: testInfo.outputPath("phone-connect-cancelled.png"),
      fullPage: true,
      animations: "disabled",
    });

    const logout = () =>
      context.request.post(`${fixture.baseUrl}/api/v1/auth/logout`, {
        headers: { Origin: fixture.baseUrl, "Sec-Fetch-Site": "same-origin" },
      });
    expect((await logout()).ok()).toBeTruthy();
    await fixture.setIdpMode({ mode: "outage" });
    await page.goto(`${fixture.baseUrl}/login`, { waitUntil: "domcontentloaded" });
    await page.getByTestId("login-sso-provider-browser").click();
    await expect(page.getByTestId("login-sso-status")).toBeVisible({ timeout: 15_000 });
    await expect(page.getByTestId("login-sso-retry")).toBeVisible();
    await page.screenshot({
      path: testInfo.outputPath("phone-password-recovery.png"),
      fullPage: true,
      animations: "disabled",
    });
    await page.getByTestId("login-email").fill("member@example.com");
    await page.getByTestId("login-password").fill("member-password");
    await page.getByTestId("login-submit").click();
    await page.waitForURL((url) => url.pathname === "/");
  });

  test("@sso05-accessible phone long copy wraps without horizontal overflow", async ({
    page,
    context,
  }, testInfo) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await loginOperator(page, fixture);
    await context.addCookies([{ name: "kandev_locale", value: "pseudo", url: fixture.baseUrl }]);
    await page.goto(`${fixture.baseUrl}/settings/sso`);
    await expect(page.getByTestId("sso-settings-page")).toBeVisible({ timeout: 15_000 });
    await expect(page.locator("html")).toHaveAttribute("lang", "pseudo");
    await expect(page.getByTestId("sso-policy-status")).toBeVisible();
    await page.getByTestId("sso-rule-add").click();
    await expect(page.getByTestId("sso-rule-editor")).toBeVisible();
    await expect(page.getByTestId("sso-rule-unit")).toBeVisible();
    await expect(page.getByText(pseudoSettings.ssoExactGroupId, { exact: true })).toBeVisible();
    await page.screenshot({
      path: testInfo.outputPath("phone-long-copy.png"),
      fullPage: true,
      animations: "disabled",
    });
    await page.getByTestId("sso-rule-cancel").click();
    await expect(page.getByTestId("sso-rule-add")).toBeFocused();
    let overflow = await page.evaluate(
      () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
    );
    expect(overflow).toBeLessThanOrEqual(1);
    const box = await page.getByTestId("sso-policy-save").boundingBox();
    expect(box?.height ?? 0).toBeGreaterThanOrEqual(44);

    await page.setViewportSize({ width: 568, height: 320 });
    await page.getByTestId("sso-rule-add").click();
    const editor = page.getByTestId("sso-rule-editor");
    await expect(editor).toBeVisible();
    const scrollRegion = editor.locator(".overflow-y-auto");
    await expect(scrollRegion).toBeVisible();
    await scrollRegion.evaluate((element) => {
      element.scrollTop = element.scrollHeight;
    });
    const unitSelect = page.getByTestId("sso-rule-unit");
    await unitSelect.scrollIntoViewIfNeeded();
    const inView = await unitSelect.evaluate((element) => {
      const rect = element.getBoundingClientRect();
      return rect.top >= 0 && rect.bottom <= window.innerHeight;
    });
    expect(inView).toBe(true);
    const unitOptions = unitSelect.locator("option");
    expect(await unitOptions.count()).toBeGreaterThan(10);
    const lastUnitValue = await unitOptions.last().getAttribute("value");
    expect(lastUnitValue).toBeTruthy();
    await unitSelect.selectOption(lastUnitValue!);
    await expect(unitSelect).toHaveValue(lastUnitValue!);
    const unitBox = await unitSelect.boundingBox();
    expect(unitBox?.height ?? 0).toBeGreaterThanOrEqual(44);
    overflow = await page.evaluate(
      () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
    );
    expect(overflow).toBeLessThanOrEqual(1);
    await page.screenshot({
      path: testInfo.outputPath("phone-short-landscape.png"),
      fullPage: true,
      animations: "disabled",
    });
    await page.getByTestId("sso-rule-cancel").click();
    await expect(page.getByTestId("sso-rule-add")).toBeFocused();
  });

  test("@sso05-upgrade phone unactivated login keeps password path", async ({ page }, testInfo) => {
    const upgrade = await startTeamSsoFixture("upgrade");
    try {
      await page.goto(`${upgrade.baseUrl}/login`);
      const legacyEntry = page.getByTestId("login-sso-legacy-oidc");
      await expect(legacyEntry).toBeVisible({ timeout: 15_000 });
      await expect(legacyEntry).toContainText("Continue with Legacy OIDC");
      await expect(legacyEntry).toHaveAttribute(
        "href",
        "/api/plugins/legacy-sso-plugin/webhooks/initiate",
      );
      await expect(page.getByTestId("login-sso-provider-browser")).toHaveCount(0);
      const boot = await page.evaluate(async () => {
        const response = await fetch("/api/v1/app-state?path=/login");
        return response.json();
      });
      expect(boot.initialState.auth.ssoProviders).toEqual([
        {
          id: "legacy-oidc",
          displayName: "Legacy OIDC",
          initiateUrl: "/api/plugins/legacy-sso-plugin/webhooks/initiate",
        },
      ]);
      await page.screenshot({
        path: testInfo.outputPath("phone-unactivated-login.png"),
        fullPage: true,
        animations: "disabled",
      });
      await expect(page.getByTestId("login-email")).toBeVisible();
      await expect(page.getByTestId("login-password")).toBeVisible();
      await expect(page.getByTestId("login-submit")).toBeVisible();
      await page.getByTestId("login-email").fill("member@example.test");
      await page.getByTestId("login-password").fill("correct-horse-battery");
      await page.getByTestId("login-submit").click();
      await page.waitForURL((url) => url.pathname === "/");
      await page.goto(`${upgrade.baseUrl}/settings/account/security`);
      await page.reload();
      await expect(page.getByTestId("account-security-password-card")).toBeVisible({
        timeout: 15_000,
      });
      await expect(page.getByTestId("account-sso-card")).toHaveCount(0);
      const me = await page.evaluate(async () => {
        const response = await fetch("/api/v1/auth/me");
        return response.json();
      });
      expect(me.authenticated).toBe(true);
      expect(me.user.email).toBe("member@example.test");
      expect(me.sso?.mode).toBe("legacy");
    } finally {
      await upgrade.stop();
    }
  });
});
