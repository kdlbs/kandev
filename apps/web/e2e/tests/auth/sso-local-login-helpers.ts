import { expect, type Browser, type BrowserContextOptions, type Page } from "@playwright/test";
import { startFixture } from "./sso-bound-browser-helpers";

const operatorEmail = "operator@example.test";
const password = "operatorPassword123";

async function passwordSignIn(page: Page) {
  await page.getByLabel("Email", { exact: true }).fill(operatorEmail);
  await page.getByLabel("Password", { exact: true }).fill(password);
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
}

async function changePolicy(page: Page, origin: string, value: "Admins" | "Nobody") {
  const settings = page
    .getByRole("group", { name: "Who can sign in with a password" })
    .locator("..");
  await settings.getByRole("radio", { name: value, exact: true }).check();
  const [response] = await Promise.all([
    page.waitForResponse(
      (response) =>
        response.url() === `${origin}/api/v1/auth/sso/local-login` &&
        response.request().method() === "PUT",
    ),
    settings.getByRole("button", { name: "Save", exact: true }).click(),
  ]);
  expect(response.status()).toBe(200);
  expect(await response.json()).toMatchObject({ value: value === "Admins" ? "admins" : "none" });
}

export async function proveLocalLoginPolicy(browser: Browser, device: BrowserContextOptions) {
  const fixture = await startFixture();
  const operator = await browser.newContext({ ...device, ignoreHTTPSErrors: true });
  const visitor = await browser.newContext({ ...device, ignoreHTTPSErrors: true });
  try {
    const [site] = fixture.sites;
    if (!site) throw new Error("Missing disposable HTTPS fixture");
    const { origin } = site;
    const page = await operator.newPage();
    await page.goto(`${origin}/login`);
    await passwordSignIn(page);
    await expect(page).toHaveURL(`${origin}/`);
    const invites = `${origin}/api/v1/auth/invites`;
    const created = await page.request.post(invites, {
      data: { role: "member", email: "invited@example.test" },
    });
    expect(created.status()).toBe(201);
    const invite = (await created.json()) as {
      invite: { id: string; role: string; org_id?: string };
      url: string;
    };
    await page.goto(`${origin}/settings/account/security`);
    await page.getByRole("button", { name: "Connect", exact: true }).click();
    await expect(page.getByRole("button", { name: "Disconnect", exact: true })).toBeVisible();
    const signedOut = await page.request.post(`${origin}/api/v1/auth/logout`, {
      headers: { Origin: origin },
    });
    expect(signedOut.status()).toBe(204);
    await page.goto(`${origin}/login`);
    await page.getByRole("link", { name: "Continue with Fixture OIDC" }).click();
    await expect(page).toHaveURL(`${origin}/`);
    await expect(page.getByTestId("app-sidebar-layout")).toBeAttached();
    await page.goto(`${origin}/settings/system/single-sign-on`);
    await changePolicy(page, origin, "Admins");

    const recipient = await visitor.newPage();
    await recipient.goto(`${origin}/login`);
    const disclosure = recipient.getByText("Administrator sign-in", { exact: true });
    await expect(recipient.getByLabel("Password", { exact: true })).toBeHidden();
    await disclosure.click();
    await expect(recipient.getByLabel("Password", { exact: true })).toBeVisible();
    await changePolicy(page, origin, "Nobody");
    await recipient.reload();
    await expect(recipient.getByRole("link", { name: "Continue with Fixture OIDC" })).toBeVisible();
    await expect(disclosure).toHaveCount(0);
    await expect(recipient.getByLabel("Password", { exact: true })).toHaveCount(0);

    await recipient.goto(`${origin}${invite.url}`);
    await expect(recipient.getByRole("alert")).toHaveText(/Ask your administrator for access/);
    await expect(recipient.getByLabel("Password", { exact: true })).toHaveCount(0);
    const after = await page.request.get(invites);
    expect(await after.json()).toMatchObject({ invites: [invite.invite] });
    await recipient.getByRole("link", { name: "Back to sign in" }).click();
    await expect(recipient).toHaveURL(`${origin}/login`);
  } finally {
    await visitor.close();
    await operator.close();
    await fixture.close();
  }
}
