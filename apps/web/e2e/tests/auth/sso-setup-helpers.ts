import {
  expect,
  request,
  type Browser,
  type BrowserContextOptions,
  type Page,
} from "@playwright/test";
import { startFixture } from "./sso-bound-browser-helpers";

type SetupState = {
  completed: boolean;
  winningStaged: boolean;
  otherStaged: boolean;
  sessions: Array<{ id: string; slot: string; revision: number }> | null;
};

async function verifyStagedTargets(page: Page, origin: string) {
  await page.goto(`${origin}/settings/system/single-sign-on`);
  const targets = page.getByRole("checkbox", { name: "Default organization on first setup" });
  await expect(targets).toHaveCount(2);
  await expect(targets.nth(0)).toBeChecked();
  await expect(targets.nth(1)).toBeChecked();
}

async function readySetupPage(page: Page, origin: string, approved: string, other: string) {
  await page.goto(`${origin}/login`);
  await expect(page.getByRole("button", { name: "Create admin account" })).toBeVisible();
  const offer = page.getByRole("link", { name: `Continue with ${approved}` });
  await expect(offer).toBeVisible();
  await expect(page.getByRole("link", { name: `Continue with ${other}` })).toHaveCount(0);
  return offer;
}

async function readSetupState(page: Page, origin: string): Promise<SetupState> {
  const response = await page.request.get(`${origin}/api/v1/_test/sso/setup-state`);
  expect(response.ok()).toBe(true);
  return (await response.json()) as SetupState;
}

async function denyNonAdmin(page: Page, origin: string, approved: string) {
  const deny = `${origin}/api/v1/_test/sso/deny-setup`;
  expect((await page.request.post(`${deny}?deny=1`)).status()).toBe(204);
  await page.getByRole("link", { name: `Continue with ${approved}` }).click();
  await expect(page.getByRole("alert")).toHaveText("You cannot sign in using this account.");
  await expect(page.getByRole("button", { name: "Create admin account" })).toBeVisible();
  const state = await readSetupState(page, origin);
  expect(state).toMatchObject({ completed: false, winningStaged: true, otherStaged: true });
  expect(state.sessions ?? []).toHaveLength(0);
  expect((await page.request.post(`${deny}?deny=0`)).status()).toBe(204);
}

async function completeWithoutDeliveringCredential(page: Page, origin: string, provider: string) {
  const start = await page.request.get(`${origin}/api/v1/auth/sso/start/${provider}/oidc`, {
    maxRedirects: 0,
  });
  expect(start.status()).toBe(303);
  const authorized = await page.request.get(start.headers().location, { maxRedirects: 0 });
  expect(authorized.status()).toBe(303);
  const callback = authorized.headers().location;
  const proxy = await request.newContext({ ignoreHTTPSErrors: true });
  try {
    await page.route(
      callback,
      async (route) => {
        const cookie = (await route.request().allHeaders()).cookie;
        if (!cookie) throw new Error("Setup callback did not carry its fixture binding");
        const delivered = await proxy.get(callback, { headers: { cookie }, maxRedirects: 0 });
        expect(delivered.status()).toBe(303);
        expect(delivered.headers().location).toBe("/");
        const headers = delivered.headers();
        expect(headers).toHaveProperty("set-cookie");
        delete headers["set-cookie"];
        await route.fulfill({ response: delivered, headers });
      },
      { times: 1 },
    );
    const [readback] = await Promise.all([
      page.waitForResponse(`${origin}/api/v1/auth/browser/readback`, { timeout: 12_000 }),
      page.goto(callback),
    ]);
    expect(readback.status()).toBe(409);
    expect(await readback.json()).toEqual({ code: "browser_credential_missing" });
    await expect(page.getByRole("alert")).toHaveText(/did not receive the credential/i);
  } finally {
    await proxy.dispose();
  }
}

export async function proveFirstAdminSSOSetup(browser: Browser, device: BrowserContextOptions) {
  const fixture = await startFixture("setup");
  const context = await browser.newContext({ ...device, ignoreHTTPSErrors: true });
  const isolated = await browser.newContext({ ...device, ignoreHTTPSErrors: true });
  try {
    const [site] = fixture.sites;
    if (!site?.stagingOrigin || !site.approvedPlugin || !site.otherPlugin) {
      throw new Error("Missing disposable staged setup environment");
    }
    const { origin, approvedPlugin, otherPlugin } = site;
    const page = await context.newPage();
    await verifyStagedTargets(page, site.stagingOrigin);
    await readySetupPage(page, origin, approvedPlugin, otherPlugin);
    await denyNonAdmin(page, origin, approvedPlugin);
    await completeWithoutDeliveringCredential(page, origin, approvedPlugin);
    const committed = await readSetupState(page, origin);
    expect(committed).toMatchObject({ completed: true, winningStaged: false, otherStaged: true });
    expect(committed.sessions).toHaveLength(1);
    const cannotRepeat = await page.request.post(`${origin}/api/v1/auth/setup`, {
      headers: { Origin: origin },
      data: {
        email: "another@example.test",
        password: "replacement-test-password",
        display_name: "Another admin",
      },
    });
    expect(cannotRepeat.status()).toBe(409);
    expect(await cannotRepeat.json()).toEqual({ code: "browser_credential_missing" });
    expect(await readSetupState(page, origin)).toEqual(committed);

    const other = await isolated.newPage();
    await other.goto(`${origin}/login`);
    await other.getByRole("link", { name: `Continue with ${approvedPlugin}` }).click();
    await expect(other).toHaveURL(`${origin}/`);
    const state = await other.request.get(`${origin}/api/v1/auth/me`);
    expect(await state.json()).toMatchObject({
      authenticated: true,
      user: { email: site.email, role: "admin", is_operator: true },
    });
    await expect(other.getByTestId("app-sidebar-layout")).toBeAttached();
    const recovered = await readSetupState(other, origin);
    expect(recovered.sessions).toHaveLength(2);
    expect(recovered.sessions).toEqual(expect.arrayContaining(committed.sessions ?? []));
    expect(recovered).toMatchObject({ completed: true, winningStaged: false, otherStaged: true });
  } finally {
    await isolated.close();
    await context.close();
    await fixture.close();
  }
}
