import { expect, test, type TestInfo } from "@playwright/test";
import { execFileSync, spawn } from "node:child_process";
import { closeSync, mkdirSync, mkdtempSync, openSync, readFileSync, rmSync } from "node:fs";
import { createServer, type AddressInfo } from "node:net";
import { tmpdir } from "node:os";
import { basename, delimiter, dirname, join } from "node:path";
import { killProcessGroup } from "../../fixtures/process-group";
import { officialOIDC, verifyOfficialArtifacts } from "./sso-official-artifacts";
import {
  clientID,
  clientSecret,
  closeTLS,
  newTLS,
  smokeEmail,
  startOIDC,
  startTLSProxy,
} from "./sso-official-tls";

const callbackPath = `/api/v1/auth/sso/callback/${officialOIDC}/oidc`;
const label = "Verified OIDC release smoke";

async function freePort() {
  const server = createServer();
  await new Promise<void>((ready, reject) => {
    server.once("error", reject);
    server.listen(0, "127.0.0.1", ready);
  });
  const port = (server.address() as AddressInfo).port;
  await new Promise<void>((done) => server.close(() => done()));
  return port;
}

async function startVerifiedHost(which: "v2" | "pre-v2", info: TestInfo) {
  const artifacts = verifyOfficialArtifacts();
  const binary = artifacts.binaries[which];
  const stamp = execFileSync(binary, ["--version"], { encoding: "utf8", timeout: 15_000 }).replace(
    /\r?\n$/,
    "",
  );
  expect(stamp).toBe(artifacts.manifest.hosts[which].stamp);
  const root = mkdtempSync(join(tmpdir(), "kandev-official-smoke-"));
  const cleanup: (() => Promise<void>)[] = [];
  const finish = async () => {
    try {
      for (const close of cleanup.reverse()) await close();
    } finally {
      rmSync(root, { force: true, recursive: true });
    }
  };
  try {
    const home = join(root, "home");
    mkdirSync(home, { mode: 0o700 });
    const backendPort = await freePort();
    let agentPort = await freePort();
    while (agentPort === backendPort) agentPort = await freePort();
    const tls = newTLS(root);
    const { server, origin } = await startTLSProxy(tls, backendPort);
    cleanup.push(() => closeTLS(server));
    const idp = await startOIDC(tls, `${origin}${callbackPath}`);
    cleanup.push(() => closeTLS(idp.server));
    const logPath = info.outputPath(`${which}.log`);
    mkdirSync(dirname(logPath), { recursive: true });
    const log = openSync(logPath, "wx", 0o600);
    const child = (() => {
      try {
        return spawn(binary, ["__backend"], {
          cwd: root,
          detached: true,
          stdio: ["ignore", log, log],
          env: {
            PATH: [dirname(binary), process.env.PATH ?? "/usr/bin:/bin"].join(delimiter),
            HOME: root,
            TMPDIR: root,
            SSL_CERT_FILE: tls.certPath,
            KANDEV_HOME_DIR: home,
            KANDEV_DATABASE_PATH: join(root, "smoke.sqlite"),
            KANDEV_SERVER_HOST: "127.0.0.1",
            KANDEV_SERVER_PORT: String(backendPort),
            KANDEV_TRUSTED_PROXIES: "127.0.0.1",
            AGENTCTL_PORT: String(agentPort),
            KANDEV_DOCKER_ENABLED: "false",
            KANDEV_MOCK_AGENT: "only",
            KANDEV_FEATURES_AUTH: which === "v2" ? "true" : "false",
            KANDEV_FEATURES_MULTI_TENANCY: "false",
            KANDEV_AUTH_CANONICAL_ORIGIN: origin,
            KANDEV_FEATURES_AGENT_SURVIVAL: "false",
          },
        });
      } finally {
        closeSync(log);
      }
    })();
    cleanup.push(() => killProcessGroup(child));
    let launchError: Error | undefined;
    child.once("error", (error) => {
      launchError = error;
    });
    await expect
      .poll(
        async () => {
          if (launchError) throw launchError;
          if (child.exitCode !== null)
            throw new Error(`verified host exited with ${child.exitCode}`);
          try {
            return (
              await fetch(`http://127.0.0.1:${backendPort}/ready`, {
                signal: AbortSignal.timeout(2000),
              })
            ).status;
          } catch {
            return 0;
          }
        },
        { timeout: 90_000 },
      )
      .toBe(200);
    await info.attach("verified-artifact-provenance", {
      contentType: "application/json",
      body: Buffer.from(
        JSON.stringify({
          host: artifacts.manifest.hosts[which],
          observedStamp: stamp,
          manifestSHA256: artifacts.manifestSHA256,
          archiveSHA256: artifacts.candidate.archiveSHA256,
          stagedArtifactID: artifacts.candidate.artifactID,
          pluginSourceCommit: artifacts.candidate.sourceCommit,
        }),
      ),
    });
    return { origin, idp, archive: artifacts.archive, floor: artifacts.manifest.floor, finish };
  } catch (reason) {
    await finish();
    throw reason;
  }
}

function packageUpload(archive: string) {
  return {
    package: {
      name: basename(archive),
      mimeType: "application/gzip",
      buffer: readFileSync(archive),
    },
  };
}

test("stamped v2 sign-in", async ({ browser }, info) => {
  const app = await startVerifiedHost("v2", info);
  const context = await browser.newContext({ ignoreHTTPSErrors: true });
  try {
    const page = await context.newPage();
    await page.goto(`${app.origin}/setup`);
    await page.getByLabel("Display name", { exact: true }).fill("Disposable Admin");
    await page.getByLabel("Email", { exact: true }).fill("local-admin@example.test");
    await page.getByLabel("Password", { exact: true }).fill("disposable-local-admin-password");
    await page.getByRole("button", { name: "Create admin account" }).click();
    await expect(page).toHaveURL(`${app.origin}/`);
    const adminSession = await page.request.get(`${app.origin}/api/v1/auth/me`);
    expect(await adminSession.json()).toMatchObject({
      authenticated: true,
      user: { email: "local-admin@example.test", role: "admin" },
    });
    const install = await page.request.post(`${app.origin}/api/plugins/install`, {
      multipart: packageUpload(app.archive),
    });
    expect(install.status()).toBe(201);
    expect(await install.json()).toMatchObject({ plugin: { id: officialOIDC, status: "active" } });
    const config = await page.request.patch(`${app.origin}/api/plugins/${officialOIDC}`, {
      data: {
        config: { issuer: app.idp.issuer, client_id: clientID, client_secret: clientSecret },
      },
    });
    expect(config.status()).toBe(200);
    const approval = await page.request.put(
      `${app.origin}/api/v1/auth/sso/providers/${officialOIDC}/oidc`,
      {
        data: {
          display_name: label,
          issuer: app.idp.issuer,
          authorization_endpoint: `${app.idp.issuer}/authorize`,
          enabled: true,
          default_role: "member",
          revision: 0,
        },
      },
    );
    expect(approval.status()).toBe(200);
    expect(await approval.json()).toMatchObject({
      display_name: label,
      redirect_uri: `${app.origin}${callbackPath}`,
    });
    const signOut = await page.request.post(`${app.origin}/api/v1/auth/logout`, {
      headers: { Origin: app.origin },
    });
    expect(signOut.status()).toBe(204);
    await page.goto(`${app.origin}/login`);
    const callback = page.waitForResponse(
      (response) => new URL(response.url()).pathname === callbackPath,
    );
    await page.getByRole("link", { name: `Continue with ${label}` }).click();
    const response = await callback;
    expect(response.status()).toBe(303);
    expect(response.headers().location).toBe("/");
    await expect(page).toHaveURL(`${app.origin}/`);
    const state = await page.request.get(`${app.origin}/api/v1/auth/me`);
    expect(await state.json()).toMatchObject({
      authenticated: true,
      user: { email: smokeEmail, role: "member" },
    });
    expect(app.idp.exchanges).toBe(1);
  } finally {
    await context.close();
    await app.finish();
  }
});

test("stamped pre-v2 rejection", async ({ request }, info) => {
  const app = await startVerifiedHost("pre-v2", info);
  try {
    const install = await request.post(`${app.origin}/api/plugins/install`, {
      ignoreHTTPSErrors: true,
      multipart: packageUpload(app.archive),
    });
    expect(install.ok()).toBe(false);
    expect(await install.json()).toMatchObject({
      error: expect.stringContaining(`requires kandev >= ${app.floor}`),
    });
    const lookup = await request.get(`${app.origin}/api/plugins/${officialOIDC}`, {
      ignoreHTTPSErrors: true,
    });
    expect(lookup.status()).toBe(404);
    expect(app.idp.exchanges).toBe(0);
  } finally {
    await app.finish();
  }
});
