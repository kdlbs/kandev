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

test.describe.serial("team SSO access", () => {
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

  test("@sso05-policy operator stages, reviews and approves exact group coverage", async ({
    page,
    browser,
  }, testInfo) => {
    await loginOperator(page, fixture);
    await page.goto(`${fixture.baseUrl}/settings/sso`);
    await expect(page.getByTestId("sso-policy-status")).toBeVisible({ timeout: 15_000 });
    await expect(page.getByTestId("sso-callback-copy")).toBeVisible();
    await page.getByTestId("sso-recovery-password").fill("operator-password");
    await page.getByTestId("sso-recovery-check").click();
    await expect(page.getByTestId("sso-recovery-status")).toBeVisible({ timeout: 15_000 });

    // Invalid admission stays visible and focuses the first invalid field.
    await page.getByTestId("sso-admission-domains").fill("");
    await page.getByTestId("sso-admission-groups").fill("");
    await page.getByTestId("sso-policy-save").click();
    await expect(
      page
        .getByRole("alert")
        .filter({ hasText: /Add at least one admission/i })
        .first(),
    ).toBeVisible();
    await expect(page.getByTestId("sso-admission-groups")).toBeFocused();
    await page.getByTestId("sso-admission-domains").fill("example.com");
    await page.getByTestId("sso-admission-groups").fill("");

    await page.getByTestId("sso-rule-add").click();
    await expect(page.getByTestId("sso-rule-editor")).toBeVisible();
    await page.getByTestId("sso-rule-cancel").click();
    await expect(page.getByTestId("sso-rule-add")).toBeFocused();

    const secondContext = await browser.newContext({ ignoreHTTPSErrors: true });
    const secondPage = await secondContext.newPage();
    await loginOperator(secondPage, fixture);
    await secondPage.goto(`${fixture.baseUrl}/settings/sso`);
    await expect(secondPage.getByTestId("sso-policy-status")).toBeVisible({ timeout: 15_000 });

    await page.getByTestId("sso-admin-groups").fill("platform-admin, release-admin");
    await page.getByTestId("sso-policy-password").fill("operator-password");
    await page.getByTestId("sso-policy-save").click();
    await expect(page.getByTestId("sso-policy-save-confirm")).toBeVisible();
    await page.keyboard.press("Escape");
    await expect(page.getByTestId("sso-policy-confirm-dialog")).toBeHidden();
    await expect(page.getByTestId("sso-policy-password")).toBeFocused();
    await page.getByTestId("sso-policy-save").click();
    await expect(page.getByTestId("sso-policy-save-confirm")).toBeVisible();
    await page.getByTestId("sso-policy-save-confirm").click();
    await expect(page.getByTestId("sso-policy-status")).toContainText(/Suspended/i, {
      timeout: 15_000,
    });
    await expect(page.getByTestId("sso-coverage-review")).toBeVisible();
    await page.screenshot({
      path: testInfo.outputPath("desktop-suspended.png"),
      fullPage: true,
      animations: "disabled",
    });
    await page.reload();
    await expect(page.getByTestId("sso-policy-status")).toContainText(/Suspended/i);
    await expect(page.getByTestId("sso-coverage-review")).toBeVisible();

    // A stale second session keeps its draft and sees the conflict panel.
    await secondPage.getByTestId("sso-admission-domains").fill("example.com, second.example.com");
    await secondPage.getByTestId("sso-policy-password").fill("operator-password");
    await secondPage.getByTestId("sso-policy-save").click();
    await secondPage.getByTestId("sso-policy-save-confirm").click();
    await expect(secondPage.getByTestId("sso-policy-conflict")).toBeVisible({ timeout: 15_000 });
    await expect(secondPage.getByTestId("sso-admission-domains")).toHaveValue(
      "example.com, second.example.com",
    );
    await secondPage.getByTestId("sso-conflict-discard").click();
    await expect(secondPage.getByTestId("sso-policy-conflict")).toBeHidden();
    await secondContext.close();

    await page.getByTestId("sso-admission-domains").fill("example.com, review-draft.example.com");
    await page.getByTestId("sso-coverage-confirm").check();
    await page.getByTestId("sso-coverage-password").fill("operator-password");
    await page.getByTestId("sso-coverage-approve").click();
    await expect(page.getByTestId("sso-policy-status")).toContainText(/Active/i, {
      timeout: 15_000,
    });
    await expect(page.getByTestId("sso-coverage-review")).toBeHidden();
    await expect(page.getByTestId("sso-admission-domains")).toHaveValue(
      "example.com, review-draft.example.com",
    );

    const memberContext = await browser.newContext({ ignoreHTTPSErrors: true });
    const memberPage = await memberContext.newPage();
    await loginLocal(memberPage, fixture.baseUrl, "member@example.com", "member-password");
    await memberPage.goto(`${fixture.baseUrl}/settings/sso`);
    await expect(memberPage.getByTestId("sso-access-denied")).toBeVisible({ timeout: 15_000 });
    const deniedStatus = await memberPage.evaluate(async () => {
      const response = await fetch("/api/v1/sso/admin/bindings/binding-browser/policy", {
        method: "PUT",
        headers: {
          "Content-Type": "application/json",
          Origin: window.location.origin,
          "Sec-Fetch-Site": "same-origin",
        },
        body: "{}",
      });
      return response.status;
    });
    expect(deniedStatus).toBe(403);
    await memberContext.close();
  });

  test("@sso05-managed operator inspects sources and revokes one link", async ({
    page,
  }, testInfo) => {
    await loginOperator(page, fixture);
    await page.goto(`${fixture.baseUrl}/settings/units`);
    await expect(page.getByTestId("units-page")).toBeVisible();
    const sharedRow = page.getByTestId("unit-row").filter({ hasText: "Shared" }).first();
    await sharedRow.getByTestId("unit-members").click();
    await expect(page.getByTestId("unit-members-dialog")).toBeVisible();
    const memberRow = page.getByTestId("unit-member-row").filter({ hasText: "linked-member" });
    await expect(memberRow.getByTestId("unit-member-manual")).toBeVisible();
    await expect(memberRow.getByTestId("unit-member-managed")).toBeVisible();
    await expect(memberRow.getByTestId("unit-member-effective")).toContainText(/Maintainer/i);
    await memberRow.getByTestId("unit-member-manual-role").selectOption("collaborator");
    await expect(memberRow.getByTestId("unit-member-effective")).toContainText(/Maintainer/i);
    await expect(memberRow.getByTestId("unit-member-managed")).not.toContainText(/Edit/i);
    await page.screenshot({
      path: testInfo.outputPath("desktop-mixed-sources.png"),
      animations: "disabled",
    });
    await page.keyboard.press("Escape");

    await page.goto(`${fixture.baseUrl}/settings/sso`);
    await expect(page.getByTestId("sso-linked-accounts")).toBeVisible({ timeout: 15_000 });
    await page.getByTestId("sso-link-revoke").first().click();
    await expect(page.getByTestId("sso-confirm-dialog")).toBeVisible();
    await expect(page.getByTestId("sso-confirm-password")).toBeVisible();
    await page.screenshot({
      path: testInfo.outputPath("desktop-revoke-confirmation.png"),
      animations: "disabled",
    });
    await page.getByTestId("sso-confirm-password").fill("operator-password");
    await page.getByTestId("sso-confirm-submit").click();
    await expect(page.getByTestId("sso-links-status")).toBeVisible({ timeout: 15_000 });

    await page.goto(`${fixture.baseUrl}/settings/units`);
    await page
      .getByTestId("unit-row")
      .filter({ hasText: "Shared" })
      .first()
      .getByTestId("unit-members")
      .click();
    const revokedRow = page.getByTestId("unit-member-row").filter({ hasText: "linked-member" });
    await expect(revokedRow.getByTestId("unit-member-managed")).toContainText(/Revoked/i);
    await expect(revokedRow.getByTestId("unit-member-effective")).toContainText(/Collaborator/i);
  });

  test("@sso05-connection member connects deliberately and can cancel", async ({
    page,
    context,
  }, testInfo) => {
    await loginLocal(page, fixture.baseUrl, "member@example.com", "member-password");
    await page.goto(`${fixture.baseUrl}/settings/account/security`);
    await expect(page.getByTestId("account-sso-status")).toBeVisible({ timeout: 15_000 });
    await page.getByTestId("account-sso-connect").click();
    await expect(page.getByTestId("account-sso-connect-form")).toBeVisible();
    await page.getByTestId("sso-connect-cancel").click();
    await expect(page.getByTestId("account-sso-connect")).toBeFocused();

    await fixture.setIdpMode({ mode: "cancel" });
    await page.getByTestId("account-sso-connect").click();
    await page.getByTestId("account-sso-password").fill("member-password");
    await page.getByTestId("account-sso-continue").click();
    await expect(page.getByTestId("account-sso-outcome")).toBeVisible({ timeout: 15_000 });
    await expect(page.getByTestId("account-sso-outcome")).toContainText(/cancelled/i);
    expect(new URL(page.url()).searchParams.get("sso")).toBeNull();

    await fixture.setIdpMode({
      mode: "allow",
      email: "member@example.com",
      subject: "member-subject",
      display_name: "Member",
      groups: ["team", "platform-admin"],
    });
    await page.getByTestId("account-sso-connect").click();
    await page.getByTestId("account-sso-password").fill("member-password");
    await page.getByTestId("account-sso-continue").click();
    await expect(page.getByTestId("account-sso-outcome")).toContainText(/Connected/i, {
      timeout: 15_000,
    });
    await expect(page.getByTestId("account-sso-status")).toContainText(/Connected/i);
    await page.screenshot({
      path: testInfo.outputPath("desktop-connected.png"),
      fullPage: true,
      animations: "disabled",
    });

    const logout = () =>
      context.request.post(`${fixture.baseUrl}/api/v1/auth/logout`, {
        headers: { Origin: fixture.baseUrl, "Sec-Fetch-Site": "same-origin" },
      });
    expect((await logout()).ok()).toBeTruthy();
    await page.goto(`${fixture.baseUrl}/login`);
    await page.getByTestId("login-sso-provider-browser").click();
    await page.waitForURL((url) => url.pathname === "/", { timeout: 15_000 });

    expect((await logout()).ok()).toBeTruthy();
    await fixture.setIdpMode({ mode: "outage" });
    await page.goto(`${fixture.baseUrl}/login`);
    await page.getByTestId("login-sso-provider-browser").click();
    await expect(page.getByTestId("login-sso-status")).toBeVisible({ timeout: 15_000 });
    await expect(page.getByTestId("login-sso-retry")).toBeVisible();
    await page.getByTestId("login-email").fill("member@example.com");
    await page.getByTestId("login-password").fill("member-password");
    await page.getByTestId("login-submit").click();
    await page.waitForURL((url) => url.pathname === "/");
  });

  test("@sso05-accessible keyboard editing and error focus are usable", async ({
    page,
    context,
  }, testInfo) => {
    await loginOperator(page, fixture);
    await context.addCookies([{ name: "kandev_locale", value: "pseudo", url: fixture.baseUrl }]);
    await page.goto(`${fixture.baseUrl}/settings/sso`);
    await expect(page.getByTestId("sso-settings-page")).toBeVisible({ timeout: 15_000 });
    await expect(page.getByTestId("sso-policy-status")).toBeVisible();
    await page.getByTestId("sso-rule-add").click();
    await expect(page.getByTestId("sso-rule-editor")).toBeVisible();
    await expect(page.getByTestId("sso-rule-group")).toBeFocused();
    await page.keyboard.press("Escape");
    await expect(page.getByTestId("sso-rule-editor")).toBeHidden();
    await expect(page.getByTestId("sso-rule-add")).toBeFocused();

    await page.getByTestId("sso-admission-domains").fill("");
    await page.getByTestId("sso-admission-groups").fill("");
    await page.getByTestId("sso-policy-save").click();
    await expect(
      page
        .getByRole("alert")
        .filter({ hasText: /Add at least one admission/i })
        .first(),
    ).toBeVisible();
    await expect(page.getByTestId("sso-admission-groups")).toBeFocused();
    const overflow = await page.evaluate(
      () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
    );
    expect(overflow).toBeLessThanOrEqual(1);
    await page.screenshot({
      path: testInfo.outputPath("desktop-keyboard-error.png"),
      fullPage: true,
      animations: "disabled",
    });
  });

  test("@sso05-upgrade unactivated login keeps legacy entry", async ({ page }, testInfo) => {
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
        path: testInfo.outputPath("desktop-unactivated-login.png"),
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
