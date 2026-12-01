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
};

async function startFixture(mode: "flow" | "settings" | "native" = "flow") {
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
      const expire = await proxy.post(`${site.origin}/__sso_fixture/expire-current`);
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
