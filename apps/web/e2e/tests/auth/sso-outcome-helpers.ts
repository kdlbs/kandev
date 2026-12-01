import { expect, type Browser, type BrowserContextOptions } from "@playwright/test";
import { execFileSync } from "node:child_process";
import { readFileSync } from "node:fs";
import { request, type IncomingHttpHeaders } from "node:http";
import { createServer } from "node:https";
import { join } from "node:path";
import type { BackendContext } from "../../fixtures/backend";
import { setupAdmin } from "../../helpers/auth";

function proxyHeaders(headers: IncomingHttpHeaders): IncomingHttpHeaders {
  return { ...headers, "x-forwarded-host": headers.host, "x-forwarded-proto": "https" };
}

async function openCanonicalProxy(backend: BackendContext) {
  const key = join(backend.tmpDir, "sso-tls.key");
  const cert = join(backend.tmpDir, "sso-tls.crt");
  execFileSync(
    "openssl",
    [
      "req",
      "-x509",
      "-newkey",
      "rsa:2048",
      "-nodes",
      "-keyout",
      key,
      "-out",
      cert,
      "-subj",
      "/CN=127.0.0.1",
      "-addext",
      "subjectAltName=IP:127.0.0.1",
      "-days",
      "1",
    ],
    { stdio: "ignore" },
  );
  const server = createServer({ key: readFileSync(key), cert: readFileSync(cert) }, (req, res) => {
    const upstream = request(
      {
        hostname: "127.0.0.1",
        port: backend.port,
        path: req.url,
        method: req.method,
        headers: proxyHeaders(req.headers),
      },
      (response) => {
        res.writeHead(response.statusCode ?? 502, response.headers);
        response.pipe(res);
      },
    );
    upstream.on("error", () => res.destroy());
    req.pipe(upstream);
  });
  const { promise, resolve, reject } = Promise.withResolvers<void>();
  server.once("error", reject);
  server.listen(0, "127.0.0.1", resolve);
  await promise;
  server.off("error", reject);
  const address = server.address();
  if (!address || typeof address === "string") throw new Error("HTTPS fixture has no TCP address");
  return {
    origin: `https://127.0.0.1:${address.port}`,
    close: () => {
      const { promise, resolve, reject } = Promise.withResolvers<void>();
      server.close((err) => (err ? reject(err) : resolve()));
      return promise;
    },
  };
}

export async function proveStaleCallbackKeepsSession(
  browser: Browser,
  backend: BackendContext,
  devices: BrowserContextOptions,
) {
  const proxy = await openCanonicalProxy(backend);
  const account = { email: "sso-outcome@e2e.dev", password: "fixturePassword123" };
  try {
    await backend.restart({
      KANDEV_FEATURES_AUTH: "true",
      KANDEV_TRUSTED_PROXIES: "127.0.0.1",
      KANDEV_AUTH_CANONICAL_ORIGIN: proxy.origin,
      KANDEV_DATABASE_PATH: join(backend.tmpDir, "sso-outcome.db"),
    });
    const context = await browser.newContext({
      ...devices,
      baseURL: proxy.origin,
      ignoreHTTPSErrors: true,
    });
    try {
      await setupAdmin(context, proxy.origin, account);
      const credentialBefore = await context.cookies(proxy.origin);
      const page = await context.newPage();
      const response = await page.goto("/api/v1/auth/sso/callback/fixture/oidc?state=retired");
      expect(response?.request().redirectedFrom()?.url()).toBe(
        `${proxy.origin}/api/v1/auth/sso/callback/fixture/oidc?state=retired`,
      );
      await expect(page.getByRole("alert")).toHaveText("Sign-in expired. Try again.");
      await expect(page).toHaveURL(`${proxy.origin}/login/sso-outcome`);
      await expect(page.getByLabel("Password")).toHaveCount(0);
      expect(await context.cookies(proxy.origin)).toEqual(credentialBefore);
      const me = await context.request.get("/api/v1/auth/me");
      expect(me.ok()).toBe(true);
      expect(await me.json()).toMatchObject({
        authenticated: true,
        user: { email: account.email },
      });
      await expect(page.getByRole("link", { name: "Return to Kandev" })).toBeVisible();
      await expect(page.getByRole("link", { name: "Return to Kandev" })).toHaveAttribute(
        "href",
        "/",
      );
    } finally {
      await context.close();
    }
  } finally {
    await proxy.close();
    await backend.restart();
  }
}
