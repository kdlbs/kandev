#!/usr/bin/env node
// Pinned-version qualification for Codex durable state.
//
// Proves against the exact @agentclientprotocol/codex-acp runtime that:
//   - ACP gateway authentication keeps the gateway key out of CODEX_HOME.
//   - cli_auth_credentials_store = "ephemeral" prevents auth.json creation.
//   - without that setting the same API-key flow does write auth.json, so the
//     checks above can detect a regression.
import { spawn, spawnSync } from "node:child_process";
import fs from "node:fs";
import { createRequire } from "node:module";
import os from "node:os";
import path from "node:path";
import readline from "node:readline";
import { fileURLToPath } from "node:url";

import { credentialFreeProxyEnvironment } from "./qualify-environment.mjs";

const repoRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const versionsFile = path.join(
  repoRoot,
  "apps/backend/internal/agent/agents/managed_npm_runtime_versions.json",
);
const versions = JSON.parse(fs.readFileSync(versionsFile, "utf8"));
const packageName = "@agentclientprotocol/codex-acp";
const version = versions[packageName];
if (!version) {
  throw new Error(`missing minimum qualified version for ${packageName}`);
}

const apiKeyMarker = "sk-qualification-api-key-not-real";
const gatewayMarker = "sk-qualification-gateway-secret-not-real";
// Inclusive Phase 1A bundled-Codex floor observed through the production
// gateway path. The app-server default is a separate runtime and must not be
// compared by exact equality here.
const bundledCodexFloor = "0.172.0";

// Keep the qualification runtime isolated from the caller's Codex/OpenAI
// configuration. Provider credentials and CODEX_PATH must never influence the
// result; only transport setup needed to reach npm or the packaged binary is
// inherited.
function isolatedEnvironment(codexHome, extra = {}) {
  const passThrough = [
    "PATH",
    "TMPDIR",
    "TEMP",
    "TMP",
    "NO_PROXY",
    "no_proxy",
    "SystemRoot",
    "ComSpec",
    "PATHEXT",
  ];
  const env = {
    HOME: codexHome,
    CODEX_HOME: codexHome,
    NO_BROWSER: "1",
  };
  for (const key of passThrough) {
    if (process.env[key]) env[key] = process.env[key];
  }
  Object.assign(env, credentialFreeProxyEnvironment());
  return { ...env, ...extra };
}

function compareStableVersions(left, right) {
  const parse = (value) => {
    const match = /^([0-9]+)\.([0-9]+)\.([0-9]+)$/.exec(String(value));
    if (!match) throw new Error(`not a stable semver: ${value}`);
    return match.slice(1).map(Number);
  };
  const a = parse(left);
  const b = parse(right);
  for (let index = 0; index < 3; index += 1) {
    if (a[index] !== b[index]) return a[index] < b[index] ? -1 : 1;
  }
  return 0;
}

function installRuntime(root) {
  const installDir = path.join(root, "install");
  const installHome = path.join(root, "install-home");
  fs.mkdirSync(installDir, { recursive: true });
  fs.mkdirSync(installHome, { recursive: true });
  const installEnv = isolatedEnvironment(installHome, {
    npm_config_cache: path.join(root, "npm-cache"),
    CI: "1",
  });
  const install = spawnSync(
    "npm",
    ["install", "--prefix", installDir, "--no-audit", "--no-fund", `${packageName}@${version}`],
    { cwd: installDir, stdio: "inherit", env: installEnv },
  );
  if (install.status !== 0) {
    throw new Error(`npm install ${packageName}@${version} failed (${install.status})`);
  }
  const adapterDir = path.join(installDir, "node_modules", ...packageName.split("/"));
  const adapterPackage = JSON.parse(
    fs.readFileSync(path.join(adapterDir, "package.json"), "utf8"),
  );
  const binEntry =
    typeof adapterPackage.bin === "string"
      ? adapterPackage.bin
      : adapterPackage.bin?.["codex-acp"];
  const adapterBin = path.join(adapterDir, binEntry ?? "dist/index.js");
  const requireFromAdapter = createRequire(path.join(adapterDir, "package.json"));
  const codexPackagePath = requireFromAdapter.resolve("@openai/codex/package.json");
  const codexPackage = JSON.parse(fs.readFileSync(codexPackagePath, "utf8"));
  const codexBin = path.join(path.dirname(codexPackagePath), "bin", "codex.js");
  const versionHome = path.join(root, "version-home");
  fs.mkdirSync(versionHome, { recursive: true });
  const probed = spawnSync(process.execPath, [codexBin, "--version"], {
    env: isolatedEnvironment(versionHome),
    encoding: "utf8",
    timeout: 120_000,
  });
  if (probed.status !== 0) {
    throw new Error(`bundled Codex version probe failed: ${probed.stderr || probed.status}`);
  }
  const codexVersion = (probed.stdout || "").trim() || `@openai/codex@${codexPackage.version}`;
  const bundledVersion = /^codex-cli ([0-9]+\.[0-9]+\.[0-9]+)/.exec(codexVersion)?.[1];
  if (!bundledVersion) {
    throw new Error(`bundled Codex CLI identity is not a stable version: ${codexVersion}`);
  }
  if (compareStableVersions(bundledVersion, bundledCodexFloor) < 0) {
    throw new Error(
      `bundled Codex CLI ${bundledVersion} is below the qualified floor ${bundledCodexFloor}`,
    );
  }
  // The app-server catalogue entry is an independent runtime and is not a
  // required equality target for this bridge bundle.
  const appServerDefault = versions["@openai/codex"];
  if (appServerDefault && compareStableVersions(appServerDefault, bundledVersion) < 0) {
    // Record the relationship without failing: both runtimes advance on
    // independent schedules.
    process.stderr.write(
      `note: app-server default ${appServerDefault} is above the bridge's bundled ${bundledVersion}\n`,
    );
  }
  return { adapterBin, codexVersion, bundledVersion };
}

class ACPClient {
  constructor({ adapterBin, codexHome, env = {} }) {
    this.codexHome = codexHome;
    fs.mkdirSync(codexHome, { recursive: true });
    this.messages = new Map();
    this.nextID = 1;
    this.stderr = "";
    this.exited = false;
    this.exitPromise = new Promise((resolve) => {
      this.resolveExit = resolve;
    });
    this.child = spawn(process.execPath, [adapterBin], {
      cwd: codexHome,
      env: isolatedEnvironment(codexHome, env),
      stdio: ["pipe", "pipe", "pipe"],
    });
    this.child.stderr.on("data", (chunk) => {
      this.stderr += chunk.toString();
    });
    readline.createInterface({ input: this.child.stdout }).on("line", (line) => {
      let message;
      try {
        message = JSON.parse(line);
      } catch {
        return;
      }
      const pending = this.messages.get(message.id);
      if (!pending) return;
      this.messages.delete(message.id);
      if (message.error) pending.reject(new Error(JSON.stringify(message.error)));
      else pending.resolve(message.result);
    });
    this.child.on("exit", (code) => {
      this.exited = true;
      this.resolveExit();
      for (const pending of this.messages.values()) {
        pending.reject(new Error(`codex-acp exited (${code}) before replying: ${this.stderr}`));
      }
      this.messages.clear();
    });
  }

  request(method, params, timeoutMs = 60_000) {
    const id = this.nextID++;
    let timer;
    const promise = new Promise((resolve, reject) => {
      this.messages.set(id, { resolve, reject });
      timer = setTimeout(() => {
        this.messages.delete(id);
        reject(new Error(`${method} timed out`));
      }, timeoutMs);
    });
    this.child.stdin.write(`${JSON.stringify({ jsonrpc: "2.0", id, method, params })}\n`);
    return promise.finally(() => clearTimeout(timer));
  }

  async close() {
    if (!this.exited) this.child.kill("SIGTERM");
    await this.waitForExit(200);
    if (!this.exited) {
      this.child.kill("SIGKILL");
      await this.waitForExit(200);
    }
  }

  async waitForExit(timeoutMs) {
    if (this.exited) return;
    let timer;
    await Promise.race([
      this.exitPromise,
      new Promise((resolve) => {
        timer = setTimeout(resolve, timeoutMs);
      }),
    ]);
    clearTimeout(timer);
  }
}

function listFiles(root) {
  if (!fs.existsSync(root)) return [];
  return fs.readdirSync(root, { recursive: true, withFileTypes: true })
    .filter((entry) => entry.isFile())
    .map((entry) => path.join(entry.parentPath ?? entry.path, entry.name));
}

function readText(file) {
  try {
    return fs.readFileSync(file, "utf8");
  } catch {
    return "";
  }
}

function assert(condition, message) {
  if (!condition) throw new Error(message);
}

async function gatewayScenario(root, runtime) {
  const home = path.join(root, "gateway");
  const client = new ACPClient({ adapterBin: runtime.adapterBin, codexHome: home });
  try {
    const initialized = await client.request("initialize", {
      protocolVersion: 1,
      clientCapabilities: { auth: { _meta: { gateway: true } } },
    });
    assert(
      initialized.authMethods.some((method) => method.id === "gateway"),
      "pinned codex-acp did not advertise the gateway auth method",
    );
    await client.request("authenticate", {
      methodId: "gateway",
      _meta: {
        gateway: {
          baseUrl: "https://gateway.qualification.invalid/v1",
          headers: { Authorization: `Bearer ${gatewayMarker}` },
          providerName: "Kandev",
        },
      },
    });
    await new Promise((resolve) => setTimeout(resolve, 300));
    const files = listFiles(home);
    assert(
      !files.some((file) => path.basename(file) === "auth.json"),
      "gateway authentication created auth.json",
    );
    assert(
      !files.some((file) => readText(file).includes(gatewayMarker)),
      "gateway authentication persisted its key in CODEX_HOME",
    );
    assert(
      !fs.existsSync(path.join(home, "config.toml")) ||
        !readText(path.join(home, "config.toml")).includes("gateway.qualification.invalid"),
      "gateway authentication wrote routing into config.toml",
    );
    return "gateway: no auth.json, no gateway key in CODEX_HOME";
  } finally {
    await client.close();
  }
}

async function apiKeyScenario(root, runtime, { ephemeral }) {
  const name = ephemeral ? "api-key-ephemeral" : "api-key-control";
  const home = path.join(root, name);
  fs.mkdirSync(home, { recursive: true });
  if (ephemeral) {
    fs.writeFileSync(
      path.join(home, "config.toml"),
      'model = "gpt-5"\ncli_auth_credentials_store = "ephemeral"\n',
    );
  }
  const client = new ACPClient({
    adapterBin: runtime.adapterBin,
    codexHome: home,
    env: { OPENAI_API_KEY: apiKeyMarker },
  });
  try {
    await client.request("initialize", {
      protocolVersion: 1,
      clientCapabilities: { auth: { _meta: { gateway: true } } },
    });
    await client.request("authenticate", { methodId: "api-key" });
    await new Promise((resolve) => setTimeout(resolve, 300));
    const authFile = path.join(home, "auth.json");
    if (ephemeral) {
      assert(!fs.existsSync(authFile), "ephemeral credential store created auth.json");
      assert(
        readText(path.join(home, "config.toml")).includes('cli_auth_credentials_store = "ephemeral"'),
        "ephemeral credential store setting changed",
      );
      return "api-key + ephemeral: no auth.json";
    }
    assert(
      fs.existsSync(authFile) && readText(authFile).includes(apiKeyMarker),
      "control run did not create auth.json; the qualification cannot detect regressions",
    );
    return "api-key control: auth.json created as expected";
  } finally {
    await client.close();
  }
}

const root = fs.mkdtempSync(path.join(os.tmpdir(), "kandev-codex-acp-qualification-"));
try {
  const runtime = installRuntime(root);
  const results = [
    await gatewayScenario(root, runtime),
    await apiKeyScenario(root, runtime, { ephemeral: true }),
    await apiKeyScenario(root, runtime, { ephemeral: false }),
  ];
  console.log(`${packageName}@${version}`);
  console.log(`bundled CLI: ${runtime.codexVersion}`);
  for (const result of results) console.log(`PASS ${result}`);
} finally {
  fs.rmSync(root, { recursive: true, force: true });
}
