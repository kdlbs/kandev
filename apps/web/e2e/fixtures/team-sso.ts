import { expect, test, type Page } from "@playwright/test";
import { spawn, type ChildProcess } from "node:child_process";
import fs from "node:fs";
import https from "node:https";
import os from "node:os";
import path from "node:path";

const BACKEND_DIR = path.resolve(__dirname, "../../../../apps/backend");
const WEB_DIST_DIR = path.resolve(__dirname, "../../dist");
const FIXTURE_BIN =
  process.env.KANDDEV_E2E_SSO_FIXTURE_BIN ||
  path.join(BACKEND_DIR, "bin", `e2e-sso-fixture${process.platform === "win32" ? ".exe" : ""}`);

export type SsoIdpMode = "allow" | "cancel" | "outage";

export type SsoIdpModeRequest = {
  mode: SsoIdpMode;
  email?: string;
  subject?: string;
  groups?: string[];
  display_name?: string;
};

export type TeamSsoFixture = {
  baseUrl: string;
  idpOrigin: string;
  root: string;
  variant: "active" | "upgrade" | "upgrade-v2" | "prepared-legacy";
  reset: () => Promise<void>;
  setIdpMode: (request: SsoIdpModeRequest) => Promise<void>;
  advanceClock: (seconds: number) => Promise<void>;
  stop: () => Promise<void>;
};

function disposableRoot(): string {
  return fs.mkdtempSync(path.join(os.tmpdir(), "kandev-e2e-sso-"));
}

function postFixture(
  baseUrl: string,
  pathname: string,
  body: Record<string, unknown>,
): Promise<void> {
  return postFixtureResponse(baseUrl, pathname, body).then(() => undefined);
}

function postFixtureResponse(
  baseUrl: string,
  pathname: string,
  body: Record<string, unknown>,
): Promise<string> {
  const target = new URL(pathname, baseUrl);
  const payload = JSON.stringify(body);
  return new Promise((resolve, reject) => {
    const request = https.request(
      {
        hostname: target.hostname,
        port: Number(target.port),
        path: `${target.pathname}${target.search}`,
        method: "POST",
        rejectUnauthorized: false,
        headers: {
          "Content-Type": "application/json",
          "Content-Length": Buffer.byteLength(payload),
        },
      },
      (response) => {
        let text = "";
        response.setEncoding("utf8");
        response.on("data", (chunk: string) => {
          text += chunk;
        });
        response.on("end", () => {
          if (response.statusCode === 204 || response.statusCode === 200) resolve(text);
          else reject(new Error(`SSO fixture control ${pathname} returned ${response.statusCode}`));
        });
      },
    );
    request.on("error", reject);
    request.end(payload);
  });
}

function waitForExit(child: ChildProcess): Promise<void> {
  if (child.exitCode !== null || child.signalCode !== null) return Promise.resolve();
  return new Promise((resolve) => {
    const timer = setTimeout(() => {
      child.kill("SIGKILL");
    }, 5_000);
    timer.unref();
    child.once("exit", () => {
      clearTimeout(timer);
      resolve();
    });
  });
}

/**
 * Starts the test-only seeded v2 HTTPS fixture. It refuses to run outside a
 * disposable KANDEV_E2E_SSO_FIXTURE_ROOT root so production data can never be
 * bound to a synthetic identity provider.
 */
export async function startTeamSsoFixture(
  variant: "active" | "upgrade" | "upgrade-v2" | "prepared-legacy" = "active",
): Promise<TeamSsoFixture> {
  const root = disposableRoot();
  if (!fs.existsSync(FIXTURE_BIN)) {
    fs.rmSync(root, { recursive: true, force: true });
    throw new Error(`SSO browser fixture binary not found at ${FIXTURE_BIN}`);
  }
  const env = {
    ...process.env,
    KANDEV_E2E_SSO_FIXTURE_ROOT: root,
    KANDEV_E2E_SSO_FIXTURE_MODE: "start",
    KANDEV_E2E_SSO_FIXTURE_VARIANT: variant,
    KANDEV_WEB_DIST_DIR: WEB_DIST_DIR,
    KANDEV_LOG_LEVEL: "error",
  };
  const child: ChildProcess = spawn(
    FIXTURE_BIN,
    ["-test.v=true", "-test.run", "^TestSSOAccessUIBrowserFixture$"],
    {
      env,
      stdio: ["ignore", "pipe", "pipe"],
    },
  );
  let stderr = "";
  child.stderr?.on("data", (chunk: Buffer) => {
    stderr += chunk.toString();
    if (stderr.length > 16_384) stderr = stderr.slice(-16_384);
  });
  let baseUrl: string;
  try {
    baseUrl = await new Promise<string>((resolve, reject) => {
      let output = "";
      const timer = setTimeout(
        () => reject(new Error(`SSO fixture did not start: ${output}\n${stderr}`)),
        30_000,
      );
      child.stdout?.on("data", (chunk: Buffer) => {
        output += chunk.toString();
        const match = /KANDEV_E2E_SSO_FIXTURE_URL=(https:\/\/\S+)/.exec(output);
        if (match) {
          clearTimeout(timer);
          resolve(match[1]!);
        }
      });
      child.once("exit", (code) => {
        clearTimeout(timer);
        reject(new Error(`SSO fixture exited early (${code}): ${output}\n${stderr}`));
      });
    });
  } catch (error) {
    child.kill("SIGTERM");
    await waitForExit(child);
    fs.rmSync(root, { recursive: true, force: true });
    throw error;
  }
  return {
    baseUrl,
    idpOrigin: `${baseUrl}/__idp`,
    root,
    variant,
    reset: () => postFixture(baseUrl, "/__fixture/reset", {}),
    setIdpMode: (request) => postFixture(baseUrl, "/__fixture/idp-mode", request),
    advanceClock: (seconds) =>
      postFixtureResponse(baseUrl, "/__fixture/clock", { advance_seconds: seconds }).then(
        () => undefined,
      ),
    stop: async () => {
      child.kill("SIGTERM");
      await waitForExit(child);
      fs.rmSync(root, { recursive: true, force: true });
    },
  };
}

export async function checkStaleDraft(page: Page, provider: string, device: "desktop" | "phone") {
  const snapshot = (target: Page, state: string) =>
    target.screenshot({
      path: test.info().outputPath(`${device}-${state}.png`),
      animations: "disabled",
      mask: [target.getByTestId("sso-policy-password")],
    });
  await page.getByTestId("sso-policy-status").scrollIntoViewIfNeeded();
  await snapshot(page, "draft");
  const second = await page.context().newPage();
  try {
    await second.goto(page.url());
    await second.getByRole("tab", { name: provider, exact: true }).click();
    await expect(second.getByTestId("sso-admission-domains")).toHaveValue("example.com");
    const save = async (target: Page, domains: string) => {
      await target.getByTestId("sso-admission-domains").fill(domains);
      await target.getByTestId("sso-policy-password").fill("operator-password");
      const saved = target.waitForResponse(
        (response) =>
          response.request().method() === "PUT" &&
          response.url().includes("/api/v1/sso/admin/bindings/"),
      );
      await target.getByTestId("sso-policy-save").click();
      return (await saved).status();
    };
    expect(await save(page, "example.com, first.example.com")).toBe(200);
    const edits = "example.com, second.example.com";
    expect(await save(second, edits)).toBe(409);
    const conflict = second.getByTestId("sso-policy-conflict");
    await expect(conflict).toBeVisible();
    await expect(second.getByTestId("sso-admission-domains")).toHaveValue(edits);
    await conflict.scrollIntoViewIfNeeded();
    await snapshot(second, "stale");
    await second.getByTestId("sso-conflict-discard").click();
    await expect(conflict).toBeHidden();
    expect(await save(second, edits)).toBe(200);
    await second.reload();
    await second.getByRole("tab", { name: provider, exact: true }).click();
    await expect(second.getByTestId("sso-admission-domains")).toHaveValue(edits);
    await expect(second.getByTestId("sso-policy-enabled")).not.toBeChecked();
  } finally {
    await second.close();
  }
}
