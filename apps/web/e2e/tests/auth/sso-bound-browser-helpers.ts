import {
  expect,
  request,
  type Browser,
  type BrowserContextOptions,
  type Locator,
  type Page,
} from "@playwright/test";
import { spawn } from "node:child_process";
import { resolve } from "node:path";
import { createInterface } from "node:readline";
import { killProcessGroup } from "../../fixtures/process-group";

const callbackReadbackPath = "/api/v1/auth/browser/readback";
const startPath = "/api/v1/auth/sso/start/fixture/oidc";
const callbackPath = "/api/v1/auth/sso/callback/fixture/oidc";
const readyPrefix = "SSO_FIXTURE_JSON ";

type SsoSite = {
  origin: string;
  email: string;
  packageDigest?: string;
  sourceId?: string;
  sourceUrl?: string;
  stagingOrigin?: string;
  approvedPlugin?: string;
  otherPlugin?: string;
};

export async function startFixture(mode: "flow" | "settings" | "native" | "setup" = "flow") {
  const executable = `e2e-sso-fixture${process.platform === "win32" ? ".exe" : ""}`;
  const bin = resolve(__dirname, "../../../../backend/bin", executable);
  const dist = resolve(__dirname, "../../../dist");
  const child = spawn(bin, ["-test.v", "-test.run=^TestSSODisposableBrowserFixture$"], {
    detached: process.platform !== "win32",
    env: {
      ...process.env,
      GIN_MODE: "release",
      KANDEV_SSO_FIXTURE_DIST: dist,
      KANDEV_SSO_FIXTURE_MODE: mode,
      KANDEV_SSO_FIXTURE_PACKAGE: resolve(
        __dirname,
        "../../../../backend/.build/kandev-plugin-e2e-1.0.0.tar.gz",
      ),
    },
    stdio: ["ignore", "pipe", "pipe"],
  });
  const { promise, resolve: ready, reject } = Promise.withResolvers<SsoSite[]>();
  const lines = createInterface({ input: child.stdout });
  child.stderr.pipe(process.stderr);
  lines.on("line", (line) => {
    if (!line.startsWith(readyPrefix)) return;
    try {
      ready(JSON.parse(line.slice(readyPrefix.length)) as SsoSite[]);
    } catch (error) {
      reject(error);
    }
  });
  child.once("error", reject);
  child.once("exit", (code) => reject(new Error(`SSO fixture exited before readiness: ${code}`)));
  const timer = setTimeout(() => reject(new Error("SSO fixture did not become ready")), 30_000);
  try {
    const sites = await promise;
    return { sites, close: () => killProcessGroup(child) };
  } catch (error) {
    await killProcessGroup(child);
    throw error;
  } finally {
    clearTimeout(timer);
    lines.close();
    child.stdout.resume();
  }
}

async function signIn(page: Page, site: SsoSite) {
  await page.goto(`${site.origin}/login`);
  await expect(page.getByRole("button", { name: "Sign in" })).toBeVisible();
  const verified = page.waitForResponse(
    (response) =>
      response.url() === `${site.origin}${callbackReadbackPath}` && response.status() === 200,
  );
  const shell = await page.goto(`${site.origin}${startPath}`);
  expect(shell?.status()).toBe(200);
  expect(await shell?.text()).not.toContain(site.email);
  const hydrated = await verified;
  expect(await hydrated.json()).toMatchObject({
    initialState: { auth: { user: { email: site.email } } },
  });
  await expect(page).toHaveURL(`${site.origin}/`);
}

async function assertPublicFallback(page: Page, site: SsoSite) {
  const response = await page.request.get(`${site.origin}/api/v1/app-state?path=/`);
  expect(response.ok()).toBe(true);
  const boot = (await response.json()) as { initialState: Record<string, unknown> };
  expect(boot).toMatchObject({ initialState: { auth: { authenticated: false } } });
  expect(boot.initialState.workspaces).toBeUndefined();
  expect(JSON.stringify(boot)).not.toContain(site.email);
}

async function readIdentity(page: Page, site: SsoSite) {
  const response = await page.request.get(`${site.origin}/api/v1/auth/me`);
  expect(response.ok()).toBe(true);
  expect(await response.json()).toMatchObject({ authenticated: true, user: { email: site.email } });
}

export async function proveBoundSSOBoot(
  browser: Browser,
  device: BrowserContextOptions,
  dualOrigin: boolean,
) {
  const fixture = await startFixture();
  const context = await browser.newContext({ ...device, ignoreHTTPSErrors: true });
  try {
    const [first, second] = fixture.sites;
    if (!first || !second) throw new Error("SSO fixture did not provide two origins");
    const page = await context.newPage();
    await signIn(page, first);
    await assertPublicFallback(page, first);
    if (dualOrigin) {
      await signIn(page, second);
      await readIdentity(page, second);
      await page.goto(first.origin);
      await readIdentity(page, first);
    }
    await removeBrowserProof(page);
    await page.reload();
    await expect(page.getByRole("alert")).toHaveText(/open kandev in a new browser profile/i);
    await expect(page.getByTestId("current-user-chip")).toHaveCount(0);
    await assertPublicFallback(page, first);
  } finally {
    await context.close();
    await fixture.close();
  }
}

async function removeBrowserProof(page: Page) {
  await page.evaluate(async () => {
    const { promise, resolve, reject } = Promise.withResolvers<void>();
    const deletion = indexedDB.deleteDatabase("kandev-browser-binding");
    deletion.onsuccess = () => resolve();
    deletion.onerror = () => reject(new Error("Could not remove the fixture browser proof"));
    deletion.onblocked = () => reject(new Error("Fixture browser proof is still open"));
    await promise;
  });
}

// Each mutation touches only the fixture page's saved identity, not its jar.
async function swapFixtureIdentity(page: Page, replacement: string) {
  return page.evaluate(async (next) => {
    const database = await new Promise<IDBDatabase>((resolve, reject) => {
      const request = indexedDB.open("kandev-browser-binding", 1);
      request.onsuccess = () => resolve(request.result);
      request.onerror = () =>
        reject(new Error("Cannot open the disposable browser identity store"));
    });
    try {
      return await new Promise<string>((resolve, reject) => {
        const tx = database.transaction("proof", "readwrite");
        const proof = tx.objectStore("proof");
        const current = proof.get("bootstrap");
        current.onsuccess = () => proof.put(next, "bootstrap");
        tx.oncomplete = () => resolve(current.result as string);
        tx.onabort = () => reject(new Error("Cannot write the disposable browser identity"));
      });
    } finally {
      database.close();
    }
  }, replacement);
}

export async function provePairedIdentityReadback(browser: Browser, device: BrowserContextOptions) {
  const fixture = await startFixture();
  const context = await browser.newContext({ ...device, ignoreHTTPSErrors: true });
  try {
    const [site] = fixture.sites;
    if (!site) throw new Error("Missing SSO fixture origin");
    const page = await context.newPage();
    const bindingName = `__Host-kandev-sso_${new URL(site.origin).port}`;
    await page.goto(`${site.origin}/login`);
    await expect(page.getByRole("button", { name: "Sign in" })).toBeVisible();
    const boundJar = await context.cookies(site.origin);
    const binding = boundJar.find(({ name }) => name === bindingName);
    expect(binding).toBeDefined();
    const callback = await getFixtureCallback(page, site);
    const currentURL = `${site.origin}/api/v1/_test/sso/current`;
    expect((await page.request.get(currentURL)).status()).toBe(404);
    const original = await swapFixtureIdentity(page, "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA");
    expect((await context.cookies(site.origin)).find(({ name }) => name === bindingName)).toEqual(
      binding,
    );
    const [completion, refused, shell] = await Promise.all([
      page.waitForResponse(
        (response) =>
          new URL(response.url()).pathname === callbackPath && response.status() === 303,
        { timeout: 12_000 },
      ),
      page.waitForResponse(`${site.origin}${callbackReadbackPath}`, { timeout: 12_000 }),
      page.goto(callback),
    ]);
    expect(completion.status()).toBe(303);
    expect(completion.headers().location).toBe("/");
    expect(await shell?.text()).not.toContain(site.email);
    const current = (await (await page.request.get(currentURL)).json()) as {
      sessionId: string;
      slot: string;
      revision: number;
    };
    expect(current.sessionId).toBeTruthy();
    expect(current.revision).toBe(1);
    const issuedSlot = (await context.cookies(site.origin)).find(
      ({ name }) => name === current.slot,
    );
    if (!issuedSlot) throw new Error("No delivered cookie for the committed slot");
    const carriedSlot = (await refused.request().headerValue("cookie"))
      ?.split("; ")
      .includes(`${current.slot}=${issuedSlot.value}`);
    expect(carriedSlot).toBe(true);
    expect(refused.status()).toBe(409);
    expect(await refused.json()).toEqual({ code: "browser_identity_mismatch" });
    await expect(page.getByRole("alert")).toHaveText(/open kandev in a new browser profile/i);
    await expect(page.getByTestId("app-sidebar-layout")).toHaveCount(0);
    await assertPublicFallback(page, site);

    await swapFixtureIdentity(page, original);
    const [accepted] = await Promise.all([
      page.waitForResponse(`${site.origin}${callbackReadbackPath}`),
      page.reload(),
    ]);
    expect(accepted.status()).toBe(200);
    expect(await accepted.json()).toMatchObject({
      initialState: {
        auth: { authenticated: true, user: { email: site.email } },
        agentRuntime: { status: "available" },
      },
    });
    await expect(page.getByTestId("app-sidebar-layout")).toBeAttached();
    expect(await (await page.request.get(currentURL)).json()).toEqual(current);
    const jar = await context.cookies(site.origin);
    expect(jar.find(({ name }) => name === current.slot)).toEqual(issuedSlot);
    expect(jar.find(({ name }) => name === bindingName)).toEqual(binding);
    await assertMixedNamespaceRejected(browser, device, page, site, current.slot);
  } finally {
    await context.close();
    await fixture.close();
  }
}

async function assertMixedNamespaceRejected(
  browser: Browser,
  device: BrowserContextOptions,
  original: Page,
  site: SsoSite,
  currentSlot: string,
) {
  const control = await browser.newContext({ ...device, ignoreHTTPSErrors: true });
  try {
    const pending = await getFixtureCallback(original, site);
    const other = await control.newPage();
    await passwordSignInFixture(other, site);
    const prefix = `__Host-kandev-session-v2_${new URL(site.origin).port}_`;
    const foreign = (await control.cookies(site.origin)).find(({ name }) =>
      name.startsWith(prefix),
    );
    if (!foreign || foreign.name === currentSlot)
      throw new Error("Missing independent fixture ownership");
    const counts = `${site.origin}/api/v1/_test/sso/dispatches`;
    const before: unknown = await (await original.request.get(counts)).json();
    await original.context().addCookies([foreign]);
    for (const address of [`${site.origin}${startPath}`, pending]) {
      const refused = await original.request.get(address, { maxRedirects: 0 });
      expect(refused.status()).toBe(303);
      expect(refused.headers().location).toBe("/login/sso-outcome?sso_error=expired");
      expect(refused.headers()["set-cookie"]).toBeUndefined();
    }
    expect(await (await original.request.get(counts)).json()).toEqual(before);
    expect(
      await (await original.request.get(`${site.origin}/api/v1/auth/me`)).json(),
    ).toMatchObject({
      authenticated: false,
    });
    await original.context().clearCookies({ name: foreign.name, domain: foreign.domain });
    await readIdentity(original, site);
    expect(await (await other.request.get(`${site.origin}/api/v1/auth/me`)).json()).toMatchObject({
      authenticated: true,
      user: { email: "operator@example.test" },
    });
  } finally {
    await control.close();
  }
}

const securityPath = "/settings/account/security";

async function passwordSignInFixture(page: Page, site: SsoSite) {
  await page.goto(`${site.origin}/login`);
  await page.getByLabel("Email", { exact: true }).fill("operator@example.test");
  await page.getByLabel("Password", { exact: true }).fill("operatorPassword123");
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
  await expect(page).toHaveURL(`${site.origin}/`);
  await page.goto(`${site.origin}${securityPath}`);
  await expect(page.getByRole("heading", { name: "Sign-in methods" })).toBeVisible();
}

export async function proveIdentityManagement(browser: Browser, device: BrowserContextOptions) {
  const fixture = await startFixture();
  const context = await browser.newContext({ ...device, ignoreHTTPSErrors: true });
  try {
    const [first, second] = fixture.sites;
    if (!first || !second) throw new Error("Identity management requires two fixture origins");
    const page = await context.newPage();
    await passwordSignInFixture(page, first);
    const currentURL = `${first.origin}/api/v1/_test/sso/current`;
    const before: unknown = await (await page.request.get(currentURL)).json();
    await page.getByRole("button", { name: "Connect", exact: true }).click();
    await expect(page).toHaveURL(`${first.origin}${securityPath}`);
    const disconnect = page.getByRole("button", { name: "Disconnect", exact: true });
    await expect(disconnect).toBeVisible();
    expect(await (await page.request.get(currentURL)).json()).toEqual(before);
    await disconnect.click();
    await page.getByRole("button", { name: "Confirm disconnect" }).click();
    await expect(page.getByRole("button", { name: "Connect", exact: true })).toBeVisible();

    await signIn(page, second);
    await page.goto(`${second.origin}${securityPath}`);
    await page.getByRole("button", { name: "Disconnect", exact: true }).click();
    await page.getByRole("button", { name: "Confirm disconnect" }).click();
    await expect(
      page.getByRole("alert").filter({ hasText: "Keep at least one usable sign-in method" }),
    ).toBeVisible();
    const setPassword = page.getByRole("button", { name: "Set password", exact: true });
    await page.getByLabel("New password", { exact: true }).fill("new-fixture-password");
    await setPassword.click();
    await expect(setPassword).toHaveCount(0);
    await expect(page.getByLabel("Current password", { exact: true })).toBeVisible();
  } finally {
    await context.close();
    await fixture.close();
  }
}

export async function proveLinkSessionLoss(browser: Browser, device: BrowserContextOptions) {
  const fixture = await startFixture();
  const context = await browser.newContext({ ...device, ignoreHTTPSErrors: true });
  try {
    const [site] = fixture.sites;
    if (!site) throw new Error("Missing SSO fixture origin");
    const page = await context.newPage();
    await passwordSignInFixture(page, site);
    const started = await page.request.post(`${site.origin}/api/v1/auth/identities/links`, {
      headers: { Origin: site.origin },
      data: { pluginId: "fixture", providerId: "oidc" },
    });
    expect(started.status()).toBe(200);
    const { url } = (await started.json()) as { url: string };
    const idp = await page.request.get(url, { maxRedirects: 0 });
    expect(idp.status()).toBe(303);
    const callback = idp.headers().location;
    expect(new URL(callback).pathname).toBe(callbackPath);
    await page.goto("about:blank");
    const signedOut = await page.request.post(`${site.origin}/api/v1/auth/logout`, {
      headers: { Origin: site.origin },
    });
    expect(signedOut.status()).toBe(204);
    const rejected = await page.request.get(callback, { maxRedirects: 0 });
    expect(rejected.status()).toBe(303);
    expect(rejected.headers().location).toBe("/login/sso-outcome?sso_error=expired&intent=link");
    expect(rejected.headers()["set-cookie"]).toBeUndefined();
    await page.goto(`${site.origin}${rejected.headers().location}`);
    await expect(page.getByRole("alert")).toHaveText(
      /your session changed before the link was saved/i,
    );
    await expect(page.getByRole("button", { name: "Sign in", exact: true })).toBeVisible();
    await passwordSignInFixture(page, site);
    await expect(page.getByRole("button", { name: "Connect", exact: true })).toBeVisible();
    await expect(page.getByRole("button", { name: "Disconnect", exact: true })).toHaveCount(0);
  } finally {
    await context.close();
    await fixture.close();
  }
}

export async function proveRevokedDeliveryDoesNotReplaceSuccessor(
  browser: Browser,
  device: BrowserContextOptions,
) {
  const fixture = await startFixture();
  const context = await browser.newContext({ ...device, ignoreHTTPSErrors: true });
  const proxy = await request.newContext({ ignoreHTTPSErrors: true });
  try {
    const [site] = fixture.sites;
    if (!site) throw new Error("Missing SSO fixture origin");
    const page = await context.newPage();
    await page.goto(`${site.origin}/login`);
    await expect(page.getByRole("button", { name: "Sign in", exact: true })).toBeVisible();
    const currentURL = `${site.origin}/api/v1/_test/sso/current`;
    let winner: unknown;
    await page.route(`${site.origin}${callbackPath}?*`, async (route) => {
      const envelope = (await route.request().allHeaders()).cookie ?? "";
      const held = await proxy.get(route.request().url(), {
        headers: { cookie: envelope },
        maxRedirects: 0,
      });
      expect(held.status()).toBe(303);
      const retired = (await (await page.request.get(currentURL)).json()) as { slot: string };
      const delayedCookie = held.headers()["set-cookie"]?.split(";", 1)[0] ?? "";
      expect(delayedCookie.startsWith(`${retired.slot}=`)).toBe(true);
      expect(
        (await page.request.post(`${site.origin}/api/v1/_test/sso/revoke-current`)).status(),
      ).toBe(204);
      const password = await page.request.post(`${site.origin}/api/v1/auth/login`, {
        headers: { Origin: site.origin },
        data: { email: "operator@example.test", password: "operatorPassword123" },
      });
      expect(password.ok()).toBe(true);
      winner = await (await page.request.get(currentURL)).json();
      expect(winner).not.toEqual(retired);
      await route.fulfill({ response: held });

      const oldCredential = await proxy.get(`${site.origin}/api/v1/auth/me`, {
        headers: { cookie: `${envelope}; ${delayedCookie}` },
      });
      expect(await oldCredential.json()).toMatchObject({ authenticated: false });
    });
    const callback = await getFixtureCallback(page, site);
    const [readback] = await Promise.all([
      page.waitForResponse(`${site.origin}${callbackReadbackPath}`),
      page.goto(callback),
    ]);
    expect(await readback.json()).toMatchObject({
      initialState: { auth: { authenticated: true, user: { email: "operator@example.test" } } },
    });
    await expect(page.getByTestId("app-sidebar-layout")).toBeAttached();
    expect(await (await page.request.get(currentURL)).json()).toEqual(winner);
    const me = await page.request.get(`${site.origin}/api/v1/auth/me`);
    expect(await me.json()).toMatchObject({
      authenticated: true,
      user: { email: "operator@example.test" },
    });
  } finally {
    await proxy.dispose();
    await context.close();
    await fixture.close();
  }
}

type SupersededBoot = "deliver" | "navigate" | "close" | "abort";

async function holdNormalBoot(page: Page, site: SsoSite, outcome: SupersededBoot) {
  const proxy = await request.newContext({ ignoreHTTPSErrors: true });
  const sent = Promise.withResolvers<void>();
  const release = Promise.withResolvers<void>();
  const finished = Promise.withResolvers<void>();
  const bindingRoute = `${site.origin}/api/v1/auth/browser/binding`;
  await page.route(
    bindingRoute,
    async (route) => {
      try {
        const headers = await route.request().allHeaders();
        const response = await proxy.post(bindingRoute, {
          headers: {
            ...(headers.cookie ? { cookie: headers.cookie } : {}),
            origin: site.origin,
            "content-type": "application/json",
          },
          data: route.request().postData() ?? "",
        });
        expect(response.status()).toBe(204);
        sent.resolve();
        await release.promise;
        if (outcome === "abort") await route.abort();
        else await route.fulfill({ response });
        finished.resolve();
      } catch (error) {
        sent.reject(error);
        if (outcome === "navigate" || outcome === "close") finished.resolve();
        else finished.reject(error);
      }
    },
    { times: 1 },
  );
  return {
    pending: sent.promise,
    settle: async () => {
      release.resolve();
      try {
        await finished.promise;
      } finally {
        await proxy.dispose();
      }
    },
    cancel: async () => {
      release.resolve();
      await proxy.dispose();
    },
  };
}

export async function proveConcurrentBootDelivery(
  browser: Browser,
  device: BrowserContextOptions,
  outcome: SupersededBoot,
  renewal: boolean,
) {
  const fixture = await startFixture();
  const context = await browser.newContext({ ...device, ignoreHTTPSErrors: true });
  try {
    const [site] = fixture.sites;
    if (!site) throw new Error("Missing SSO fixture origin");
    const first = await context.newPage();
    const second = await context.newPage();
    if (renewal) {
      await second.goto(`${site.origin}/login`);
      await expect(second.getByTestId("login-submit")).toBeVisible();
      const stale = await second.request.post(`${site.origin}/api/v1/_test/sso/near-renewal`);
      expect(stale.status()).toBe(204);
    }
    const held = await holdNormalBoot(first, site, outcome);
    try {
      await first.goto(`${site.origin}/login`);
      await held.pending;
      await passwordSignInFixture(second, site);
      const currentURL = `${site.origin}/api/v1/_test/sso/current`;
      const winner: unknown = await (await second.request.get(currentURL)).json();
      if (outcome === "navigate") await first.goto(site.origin);
      if (outcome === "close") await first.close();
      await held.settle();
      await second.reload();
      await expect(second.getByRole("heading", { name: "Sign-in methods" })).toBeVisible();
      expect(await (await second.request.get(currentURL)).json()).toEqual(winner);
      const me = await second.request.get(`${site.origin}/api/v1/auth/me`);
      expect(await me.json()).toMatchObject({
        authenticated: true,
        user: { email: "operator@example.test" },
      });
    } finally {
      await held.cancel();
    }
  } finally {
    await context.close();
    await fixture.close();
  }
}

export async function proveHeldSSODelivery(browser: Browser, device: BrowserContextOptions) {
  const fixture = await startFixture();
  const context = await browser.newContext({ ...device, ignoreHTTPSErrors: true });
  const proxy = await request.newContext({ ignoreHTTPSErrors: true });
  try {
    const [site] = fixture.sites;
    if (!site) throw new Error("Missing SSO fixture origin");
    const page = await context.newPage();
    await page.route(`${site.origin}/api/v1/auth/browser/cleanup`, (route) => route.abort());
    await page.goto(`${site.origin}/login`);
    await expect(page.getByRole("button", { name: "Sign in" })).toBeVisible();
    await page.route(`${site.origin}${callbackPath}?*`, async (route) => {
      const response = await proxy.get(route.request().url(), {
        headers: { cookie: (await route.request().allHeaders()).cookie ?? "" },
        maxRedirects: 0,
      });
      expect(response.status()).toBe(303);
      expect(response.headers()).toHaveProperty("date");
      expect(response.headers()).toHaveProperty("set-cookie");
      const expire = await proxy.post(`${site.origin}/api/v1/_test/sso/expire-current`);
      expect(expire.status()).toBe(204);
      // Forward the original Date and Set-Cookie only after the row has expired.
      await route.fulfill({ response });
    });
    const callback = await getFixtureCallback(page, site);
    const [readback] = await Promise.all([
      page.waitForResponse(`${site.origin}${callbackReadbackPath}`),
      page.goto(callback),
    ]);
    expect(readback.status()).toBe(204);
    await expect(page.getByRole("button", { name: "Sign in" })).toBeVisible();
    const before = await context.cookies(site.origin);
    const port = new URL(site.origin).port;
    const slot = before.find((cookie) =>
      cookie.name.startsWith(`__Host-kandev-session-v2_${port}_`),
    );
    const binding = before.find((cookie) => cookie.name === `__Host-kandev-sso_${port}`);
    expect(slot).toBeDefined();
    expect(binding).toBeDefined();
    if (!binding || !slot) throw new Error("Missing HTTPS browser cookies");
    await page.unroute(`${site.origin}${callbackPath}?*`);
    await exhaustDeliveryBudget(page, site, port);
    await removeBrowserProof(page);
    await context.clearCookies({ name: binding.name, domain: binding.domain });
    expect((await context.cookies(site.origin)).map(({ name }) => name)).toContain(slot.name);
    await page.reload();
    await expect(page.getByRole("alert")).toHaveText(/open kandev in a new browser profile/i);
    expect((await context.cookies(site.origin)).map(({ name }) => name)).not.toContain(
      binding.name,
    );
    await assertPublicFallback(page, site);
  } finally {
    await proxy.dispose();
    await context.close();
    await fixture.close();
  }
}

async function getFixtureCallback(page: Page, site: SsoSite) {
  const start = await page.request.get(`${site.origin}${startPath}`, { maxRedirects: 0 });
  expect(start.status()).toBe(303);
  const authorize = await page.request.get(start.headers().location, { maxRedirects: 0 });
  expect(authorize.status()).toBe(303);
  return authorize.headers().location;
}

async function exhaustDeliveryBudget(page: Page, site: SsoSite, port: string) {
  for (let i = 0; i < 7; i++) {
    const url = await getFixtureCallback(page, site);
    const callback = await page.request.get(url, { maxRedirects: 0 });
    expect(callback.status()).toBe(303);
    expect(callback.headers().location).toBe("/");
  }
  const slots = async () =>
    (await page.context().cookies(site.origin))
      .filter(({ name }) => name.startsWith(`__Host-kandev-session-v2_${port}_`))
      .map(({ name }) => name)
      .sort();
  const before = await slots();
  expect(before).toHaveLength(8);
  await page.goto(`${site.origin}${startPath}`);
  await expect(page.getByRole("alert")).toHaveText(/open kandev in a new browser profile/i);
  await expect(page).toHaveURL(`${site.origin}/login/sso-outcome`);
  expect(await slots()).toEqual(before);
  await readIdentity(page, site);
}

async function withSignedInSettings(
  browser: Browser,
  device: BrowserContextOptions,
  mode: "settings" | "native",
  verify: (page: Page, site: SsoSite) => Promise<void>,
) {
  const fixture = await startFixture(mode);
  const context = await browser.newContext({ ...device, ignoreHTTPSErrors: true });
  try {
    const [site] = fixture.sites;
    if (!site) throw new Error("Missing SSO settings fixture");
    const page = await context.newPage();
    await page.goto(`${site.origin}/login`);
    await page.getByLabel("Email", { exact: true }).fill(site.email);
    await page.getByLabel("Password", { exact: true }).fill("operatorPassword123");
    await Promise.all([
      page.waitForURL(`${site.origin}/`, { waitUntil: "domcontentloaded" }),
      page.getByRole("button", { name: "Sign in" }).click(),
    ]);
    await verify(page, site);
  } finally {
    await context.close();
    await fixture.close();
  }
}

export async function proveSsoSettings(browser: Browser, device: BrowserContextOptions) {
  await withSignedInSettings(browser, device, "settings", async (page, site) => {
    await page.goto(`${site.origin}/settings/system/single-sign-on`);
    const onboarding = page.getByRole("dialog", { name: "AI Agents" });
    if (await onboarding.isVisible())
      await onboarding.getByRole("button", { name: "Skip" }).click();
    await expect(page.getByRole("heading", { name: "Single sign-on", exact: true })).toBeVisible();
    await expect(
      page.getByText("https://kandev.example.test:8443/api/v1/auth/sso/callback/fixture/oidc"),
    ).toBeVisible();
    const issuer = page.getByLabel("Issuer", { exact: true });
    const endpoint = page.getByLabel("Authorization endpoint");
    await issuer.fill("https://issuer.example.test");
    await endpoint.fill("https://issuer.example.test/old");
    await page.getByRole("button", { name: "Add group rule" }).click();
    await page.getByLabel("Provider group").fill("operators");
    await page.getByLabel("Kandev role").selectOption("admin");
    await expect(page.getByRole("alert")).toContainText(/who becomes an administrator/);
    const save = page.getByRole("button", { name: "Save", exact: true });
    if (device.isMobile) await expectPhoneSaveContained(page, save);
    await save.click();
    const replace = page.getByRole("button", { name: "Replace approved endpoints" });
    await expect(replace).toBeVisible();
    await expect(issuer).toHaveAttribute("readonly", "");
    await replace.click();
    await endpoint.last().fill("https://issuer.example.test/replacement");
    await expect(replace).toBeDisabled();
    await page.getByLabel("Remove this provider's existing account links.").check();
    await replace.click();
    await expect(page.getByLabel("Remove this provider's existing account links.")).toHaveCount(0);
    await page.reload();
    await expect(endpoint).toHaveValue("https://issuer.example.test/replacement");
  });
}

export async function proveNativePluginSettings(browser: Browser, device: BrowserContextOptions) {
  await withSignedInSettings(browser, device, "native", (page, site) =>
    proveNativeApprovals(page, site, device.isMobile === true),
  );
}

async function proveNativeApprovals(page: Page, site: SsoSite, phone: boolean) {
  const { packageDigest, sourceId, sourceUrl } = site;
  if (!packageDigest || !sourceId || !sourceUrl)
    throw new Error("Missing native admission fixture");
  await page.goto(`${site.origin}/settings/plugins`);
  const install = page.getByTestId("plugin-row-kandev-plugin-e2e");
  await expect(install.getByText("Quarantined")).toBeVisible();
  await expect(install.getByRole("button", { name: "Enable" })).toHaveCount(0);
  await install.getByRole("link", { name: "Review approval" }).click();
  await expect(page.getByText(`SHA-256: ${packageDigest}`)).toBeVisible();
  const confirm = page.getByRole("button", { name: "Approve and activate" });
  if (phone) await expectPhoneSaveContained(page, confirm);
  await confirm.click();
  await expect(page.getByText("Active", { exact: true })).toBeVisible();
  await page.reload();
  await expect(page.getByText("Active", { exact: true })).toBeVisible();

  await page.goto(`${site.origin}/settings/plugins?tab=browse`);
  await page.getByTestId("marketplace-manage-sources").click();
  const source = page.getByTestId(`marketplace-source-${sourceId}`);
  await source.getByRole("button", { name: "Review approval" }).click();
  await expect(source.locator("code")).toHaveText(sourceUrl);
  await source.getByRole("button", { name: "Approve source" }).click();
  await expect(source.getByRole("switch")).toBeChecked();
}

async function expectPhoneSaveContained(page: Page, save: Locator) {
  const box = await save.boundingBox();
  const viewport = page.viewportSize();
  if (!box || !viewport) throw new Error("Missing phone viewport or Save bounds");
  expect(box.x).toBeGreaterThanOrEqual(0);
  expect(box.x + box.width).toBeLessThanOrEqual(viewport.width);
  expect(box.height).toBeGreaterThanOrEqual(44);
}
