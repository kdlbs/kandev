#!/usr/bin/env node
// Real-CLI LLM proxy qualification runner.
//
// This script prepares the exact managed runtime candidates in scratch
// storage, compiles the e2e qualification binary, runs the production adapter
// matrix in a loopback-only Linux network namespace, and requires structured
// evidence from every selected case.
//
// Usage:
//   KANDEV_PROXY_QUALIFY=1 node scripts/qualify-proxy-agents.mjs
//   KANDEV_PROXY_QUALIFY=1 node scripts/qualify-proxy-agents.mjs --case codex-acp
//   KANDEV_PROXY_QUALIFY=1 node scripts/qualify-proxy-agents.mjs --case harness --no-isolate
//
// Environment:
//   KANDEV_PROXY_QUALIFY=1            Required opt-in.
//   KANDEV_QUALIFY_OMP_BIN=<path>     Reuse a staged OMP binary.
//   KANDEV_QUALIFY_KEEP=1             Keep the scratch root for inspection.
//   KANDEV_QUALIFY_CATALOGUE=<path>   Stage candidates from another catalogue.
import { spawnSync } from "node:child_process";
import crypto from "node:crypto";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";

import { credentialFreeProxyEnvironment } from "./qualify-environment.mjs";
import process from "node:process";
import { fileURLToPath } from "node:url";

const repoRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const backendRoot = path.join(repoRoot, "apps", "backend");
const defaultCatalogue = path.join(
  backendRoot,
  "internal",
  "agent",
  "agents",
  "managed_npm_runtime_versions.json",
);
const CODEX_ACP_BUNDLED_CODEX_FLOOR = "0.172.0";
const OMP_FLOOR = "19.4.7";

const CASES = {
  harness: {
    id: "harness",
    test: "TestLLMProxyQualification(Harness|Scanner|ScannerSQLite|StreamingControls|ScannerRejectsUnauditableStore|BufferedTextFailsClosed|ScannerRejectsCorruptSQLite|WriteConfinement|QualificationRouteContractsMatchProduction)",
    required: true,
    expectedRecords: 1,
    expectedRoutes: ["controls"],
    requiredChecks: ["scanner_controls", "route_contracts"],
    description: "TLS fixture, binding, nonce, route, and scanner self-tests",
  },
  "codex-acp": {
    id: "codex-acp",
    test: "TestLLMProxyCodexACPQualification",
    package: "@agentclientprotocol/codex-acp",
    commandEnv: "KANDEV_QUALIFY_CODEX_ACP_COMMAND",
    binName: "codex-acp",
    required: true,
    expectedRecords: 2,
    expectedRoutes: ["/openai", "/gateway/qualification"],
    requiredChecks: ["first_turn_streamed", "replacement_streamed", "replacement_rejected_first_nonce", "native_session_identity", "native_history_loaded", "stale_nonce_rejected", "overlay_cleanup", "complete_audits", "debug_logs_present"],
    prepare: prepareNodeBridge,
  },
  "codex-app-server": {
    id: "codex-app-server",
    test: "TestLLMProxyCodexAppServerQualification",
    package: "@openai/codex",
    commandEnv: "KANDEV_QUALIFY_CODEX_APP_SERVER_COMMAND",
    required: false,
    expectedRecords: 2,
    prepare: prepareNodeCodex,
  },
  "claude-acp": {
    id: "claude-acp",
    test: "TestLLMProxyClaudeQualification",
    package: "@agentclientprotocol/claude-agent-acp",
    commandEnv: "KANDEV_QUALIFY_CLAUDE_ACP_COMMAND",
    binName: "claude-agent-acp",
    required: true,
    expectedRecords: 1,
    expectedRoutes: ["/anthropic"],
    requiredChecks: ["first_turn_streamed", "replacement_streamed", "replacement_rejected_first_nonce", "native_session_identity", "native_history_loaded", "stale_nonce_rejected", "overlay_cleanup", "complete_audits", "debug_logs_present"],
    prepare: prepareNodeBridge,
  },
  "opencode-v1": {
    id: "opencode-v1",
    test: "TestLLMProxyOpenCodeQualification",
    subtest: "opencode-v1",
    package: "opencode-ai",
    commandEnv: "KANDEV_QUALIFY_OPENCODE_V1_COMMAND",
    required: true,
    expectedRecords: 2,
    expectedRoutes: ["/opencode/openai", "/opencode/anthropic"],
    requiredChecks: ["first_turn_streamed", "replacement_streamed", "replacement_rejected_first_nonce", "native_session_identity", "native_history_loaded", "stale_nonce_rejected", "overlay_cleanup", "complete_audits", "debug_logs_present", "opencode_family_overlay"],
    prepare: prepareOpenCode,
  },
  "opencode-v2": {
    id: "opencode-v2",
    test: "TestLLMProxyOpenCodeQualification",
    subtest: "opencode-v2",
    package: "@opencode/cli",
    commandEnv: "KANDEV_QUALIFY_OPENCODE_V2_COMMAND",
    required: true,
    expectedRecords: 2,
    expectedRoutes: ["/opencode/openai", "/opencode/anthropic"],
    requiredChecks: ["first_turn_streamed", "replacement_streamed", "replacement_rejected_first_nonce", "native_session_identity", "native_history_loaded", "stale_nonce_rejected", "overlay_cleanup", "complete_audits", "debug_logs_present", "opencode_family_overlay", "opencode_plugin_ready"],
    prepare: prepareOpenCode,
  },
  "omp-acp": {
    id: "omp-acp",
    test: "TestLLMProxyOMPQualification",
    commandEnv: "KANDEV_QUALIFY_OMP_COMMAND",
    required: false,
    expectedRecords: 3,
    expectedRoutes: ["/openai", "/anthropic", "/gateway/qualification"],
    prepare: prepareOmp,
  },
};

function parseArguments(argv) {
  const options = {
    cases: [],
    catalogue: process.env.KANDEV_QUALIFY_CATALOGUE || defaultCatalogue,
    evidenceDir: "",
    keep: process.env.KANDEV_QUALIFY_KEEP === "1",
    isolate: true,
    list: false,
  };
  for (let index = 0; index < argv.length; index += 1) {
    const argument = argv[index];
    switch (argument) {
      case "--case": {
        const value = argv[index + 1] ?? "";
        if (!value || value.startsWith("--")) throw new Error("--case requires a case id");
        for (const id of value.split(",")) {
          const trimmed = id.trim();
          if (!CASES[trimmed]) throw new Error(`unknown case: ${trimmed}`);
          options.cases.push(trimmed);
        }
        index += 1;
        break;
      }
      case "--all":
        options.cases = Object.keys(CASES);
        break;
      case "--catalogue": {
        const value = argv[index + 1] ?? "";
        if (!value || value.startsWith("--")) throw new Error("--catalogue requires a path");
        options.catalogue = path.resolve(value);
        index += 1;
        break;
      }
      case "--evidence-dir": {
        const value = argv[index + 1] ?? "";
        if (!value || value.startsWith("--")) throw new Error("--evidence-dir requires a path");
        options.evidenceDir = path.resolve(value);
        index += 1;
        break;
      }
      case "--keep":
        options.keep = true;
        break;
      case "--no-isolate":
        options.isolate = false;
        break;
      case "--list":
        options.list = true;
        break;
      default:
        throw new Error(`unknown option: ${argument}`);
    }
  }
  if (options.cases.length === 0) {
    options.cases = Object.keys(CASES).filter((id) => CASES[id].required);
  }
  return options;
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

function run(command, args, runOptions = {}) {
  const result = spawnSync(command, args, {
    cwd: runOptions.cwd ?? repoRoot,
    env: runOptions.env ?? process.env,
    encoding: "utf8",
    timeout: runOptions.timeout ?? 15 * 60 * 1000,
    maxBuffer: 64 * 1024 * 1024,
  });
  if (result.error) throw result.error;
  return result;
}

function requireSuccess(result, label) {
  if (result.status !== 0) {
    const output = `${result.stdout ?? ""}\n${result.stderr ?? ""}`.trim();
    throw new Error(`${label} failed (${result.status ?? result.signal}):\n${redact(output).slice(-4000)}`);
  }
}

function readJson(file) {
  return JSON.parse(fs.readFileSync(file, "utf8"));
}

function catalogueVersion(catalogue, packageName) {
  const version = catalogue[packageName];
  if (!version) throw new Error(`catalogue is missing ${packageName}`);
  return version;
}

function installPackage(prefix, packageSpec, env) {
  fs.mkdirSync(prefix, { recursive: true });
  const result = run("npm", ["install", "--prefix", prefix, "--no-audit", "--no-fund", packageSpec], {
    cwd: prefix,
    env,
    timeout: 10 * 60 * 1000,
  });
  requireSuccess(result, `npm install ${packageSpec}`);
}

function packageVersion(prefix, packageName) {
  return readJson(path.join(prefix, "node_modules", ...packageName.split("/"), "package.json")).version;
}

function resolvePackageBin(prefix, packageName, binName) {
  const packageDir = path.join(prefix, "node_modules", ...packageName.split("/"));
  const metadata = readJson(path.join(packageDir, "package.json"));
  const bin = typeof metadata.bin === "string" ? metadata.bin : metadata.bin?.[binName];
  if (!bin) throw new Error(`${packageName} does not declare the ${binName} executable`);
  return path.join(packageDir, bin);
}

function prepareNodeBridge({ packageName, version, prefix, binName, env }) {
  installPackage(prefix, `${packageName}@${version}`, env);
  const bridgeBin = resolvePackageBin(prefix, packageName, binName);
  const provenance = { package: packageName, version: packageVersion(prefix, packageName) };
  if (packageName === "@agentclientprotocol/codex-acp") {
    const codexBin = path.join(prefix, "node_modules", "@openai", "codex", "bin", "codex.js");
    const probe = run("node", [codexBin, "--version"], { cwd: prefix, env, timeout: 120_000 });
    requireSuccess(probe, "bundled Codex version probe");
    provenance.bundledCodex = String(probe.stdout ?? "").trim();
    const bundledVersion = /^codex-cli ([0-9]+\.[0-9]+\.[0-9]+)/.exec(provenance.bundledCodex)?.[1];
    if (!bundledVersion || compareStableVersions(bundledVersion, CODEX_ACP_BUNDLED_CODEX_FLOOR) < 0) {
      throw new Error(
        `bundled Codex ${provenance.bundledCodex || "<unknown>"} is below the qualified floor ${CODEX_ACP_BUNDLED_CODEX_FLOOR}`,
      );
    }
  }
  if (packageName === "@agentclientprotocol/claude-agent-acp") {
    const sdkPackage = path.join(
      prefix,
      "node_modules",
      "@anthropic-ai",
      "claude-agent-sdk",
      "package.json",
    );
    if (fs.existsSync(sdkPackage)) {
      provenance.bundledClaudeSDK = readJson(sdkPackage).version;
    }
  }
  return {
    command: `node ${bridgeBin}`,
    runtimeVersion: packageVersion(prefix, packageName),
    provenance,
  };
}

function prepareNodeCodex({ version, prefix, env }) {
  installPackage(prefix, `@openai/codex@${version}`, env);
  const codexBin = path.join(prefix, "node_modules", "@openai", "codex", "bin", "codex.js");
  const probe = run("node", [codexBin, "--version"], { cwd: prefix, env, timeout: 120_000 });
  requireSuccess(probe, "bundled Codex version probe");
  const observed = String(probe.stdout ?? "").trim();
  return {
    command: `node ${codexBin} app-server`,
    runtimeVersion: version,
    provenance: { package: "@openai/codex", version, observed },
  };
}

function prepareOpenCode({ packageName, version, prefix, env }) {
  installPackage(prefix, `${packageName}@${version}`, env);
  const binary = path.join(prefix, "node_modules", ".bin", "opencode");
  if (!fs.existsSync(binary)) throw new Error(`${packageName}@${version} did not install an opencode binary`);
  const probe = run(binary, ["--version"], { cwd: prefix, env, timeout: 120_000 });
  requireSuccess(probe, `${packageName} version probe`);
  return {
    command: `${binary} acp --print-logs`,
    runtimeVersion: version,
    provenance: {
      package: packageName,
      version,
      observed: String(probe.stdout ?? "").trim(),
    },
  };
}

function prepareOmp({ env }) {
  let binary = process.env.KANDEV_QUALIFY_OMP_BIN;
  if (!binary) {
    const located = run("sh", ["-c", "command -v omp"], { env, timeout: 30_000 });
    if (located.status !== 0) {
      throw new Error("no OMP binary is staged; set KANDEV_QUALIFY_OMP_BIN or install omp on PATH");
    }
    binary = String(located.stdout ?? "").trim();
  }
  if (!binary || !fs.existsSync(binary)) {
    throw new Error(`OMP binary does not exist: ${binary || "<empty>"}`);
  }
  if (/\s/.test(binary)) {
    throw new Error(`OMP binary path contains whitespace and cannot be staged as one command argument: ${binary}`);
  }
  const probe = run(binary, ["--version"], { env, timeout: 120_000 });
  requireSuccess(probe, "OMP version probe");
  const observed = String(probe.stdout ?? "").trim();
  const version = observed.replace(/^omp\//, "").trim();
  if (!/^\d+\.\d+\.\d+$/.test(version)) {
    throw new Error(`OMP reported an unsupported version: ${version || "<empty>"}`);
  }
  if (compareStableVersions(version, OMP_FLOOR) < 0) {
    throw new Error(`OMP ${version} is below the qualified floor ${OMP_FLOOR}`);
  }
  return {
    command: `${binary} acp`,
    runtimeVersion: version,
    provenance: {
      binary,
      observed,
      sha256: crypto.createHash("sha256").update(fs.readFileSync(binary)).digest("hex"),
    },
  };
}

function vendorEnvironment(caseRoot) {
  const home = path.join(caseRoot, "vendor-home");
  const tmp = path.join(caseRoot, "vendor-tmp");
  const npmCache = path.join(caseRoot, "npm-cache");
  for (const directory of [home, tmp, npmCache]) fs.mkdirSync(directory, { recursive: true });
  const env = {
    HOME: home,
    TMPDIR: tmp,
    TMP: tmp,
    TEMP: tmp,
    npm_config_cache: npmCache,
    CI: "1",
    GIT_TERMINAL_PROMPT: "0",
    GIT_CONFIG_NOSYSTEM: "1",
    GIT_CONFIG_GLOBAL: path.join(home, ".gitconfig"),
  };
  for (const key of [
    "PATH", "SystemRoot", "ComSpec", "PATHEXT",
    "NO_PROXY", "no_proxy", "SSL_CERT_FILE", "NODE_EXTRA_CA_CERTS",
  ]) {
    if (process.env[key]) env[key] = process.env[key];
  }
  Object.assign(env, credentialFreeProxyEnvironment());
  return env;
}

function prepareVendor(caseSpec, scratchRoot, catalogue, caseRoot) {
  if (caseSpec.id === "harness") {
    return { command: "", runtimeVersion: "", provenance: { selfTest: true } };
  }
  const version = caseSpec.package ? catalogueVersion(catalogue, caseSpec.package) : "";
  const prefix = path.join(scratchRoot, "runtimes", caseSpec.id);
  return caseSpec.prepare({
    packageName: caseSpec.package,
    version,
    prefix,
    scratchRoot,
    binName: caseSpec.binName,
    env: vendorEnvironment(caseRoot),
  });
}

const LOOPBACK_SETUP =
  "if command -v ip >/dev/null 2>&1; then ip link set lo up; elif command -v ifconfig >/dev/null 2>&1; then ifconfig lo up; else echo 'missing ip or ifconfig for loopback setup' >&2; exit 1; fi";

function verifyIsolation(scratchRoot) {
  const probeRoot = path.join(scratchRoot, "isolation-probe");
  fs.mkdirSync(probeRoot);
  const { command, args } = isolatedRunner(probeRoot, "true", []);
  requireSuccess(run(command, args, { timeout: 60_000 }), "loopback-only isolation setup");
}

function isolatedRunner(writeRoot, binary, args) {
  return {
    command: "unshare",
    args: [
      "-Urnm",
      "--map-root-user",
      "sh",
      "-c",
      `set -e; src="$1"; shift; mount --bind "$src" /tmp; mount --bind "$src" /var/tmp; [ ! -d /dev/shm ] || mount --bind "$src" /dev/shm; ${LOOPBACK_SETUP}; exec "$@"`,
      "sh",
      writeRoot,
      binary,
      ...args,
    ],
  };
}

function validateIsolationScratch(scratchBase) {
  for (const mount of ["/tmp", "/var/tmp", "/dev/shm"]) {
    if (!fs.existsSync(mount)) continue;
    const target = fs.realpathSync(mount);
    if (scratchBase === target || scratchBase.startsWith(`${target}${path.sep}`)) {
      throw new Error(`mounting ${mount} would hide the qualification scratch directory: ${scratchBase}`);
    }
  }
}

function compileQualificationBinary(scratchRoot) {
  const binary = path.join(scratchRoot, "qualification.test");
  const result = run(
    "go",
    ["test", "-c", "-trimpath", "-tags", "fts5 e2e", "-o", binary, "./internal/agentctl/server/adapter/e2e"],
    { cwd: backendRoot, timeout: 15 * 60 * 1000 },
  );
  requireSuccess(result, "compile qualification binary");
  return binary;
}

function caseArgs(caseSpec) {
  const runExpression = caseSpec.subtest
    ? `^${caseSpec.test}$/${caseSpec.subtest}`
    : `^${caseSpec.test}$`;
  return ["-test.run", runExpression, "-test.v", "-test.timeout", "12m", "-test.count=1"];
}

function evidenceKey(caseId, route) {
  return `${caseId}-${String(route).replace(/[^A-Za-z0-9_-]+/g, "_")}`;
}

function readCaseEvidence(evidenceDir, caseId, runId) {
  if (!fs.existsSync(evidenceDir)) return [];
  return fs
    .readdirSync(evidenceDir)
    .filter((name) => name.startsWith(`${caseId}-`) && name.endsWith(".json"))
    .sort()
    .map((name) => readJson(path.join(evidenceDir, name)))
    .filter((entry) => entry && entry.run_id === runId);
}

function redact(value) {
  return String(value)
    .replaceAll(/sk-qualification-[A-Za-z0-9._-]+/g, "sk-qualification-<redacted>")
    .replaceAll(/\b[A-Za-z0-9_-]{43}\b/g, "<redacted-nonce>");
}

function main(argv = process.argv.slice(2)) {
  const options = parseArguments(argv);
  if (options.list) {
    for (const caseSpec of Object.values(CASES)) {
      process.stdout.write(
        `${caseSpec.id}\t${caseSpec.required ? "required" : "optional"}\t${caseSpec.description ?? caseSpec.test}\n`,
      );
    }
    return 0;
  }
  if (process.env.KANDEV_PROXY_QUALIFY !== "1") {
    throw new Error("set KANDEV_PROXY_QUALIFY=1 to run the real-CLI qualification matrix");
  }
  if (!fs.existsSync(options.catalogue)) {
    throw new Error(`runtime catalogue does not exist: ${options.catalogue}`);
  }
  const catalogue = readJson(options.catalogue);
  for (const caseId of options.cases) {
    const caseSpec = CASES[caseId];
    if (caseSpec.package) {
      catalogueVersion(catalogue, caseSpec.package);
    }
    if (!options.isolate && caseId !== "harness") {
      throw new Error(`case ${caseId} requires loopback isolation; --no-isolate is limited to fixture controls`);
    }
  }
  const requestedScratchBase =
    process.env.KANDEV_QUALIFY_SCRATCH || os.homedir();
  fs.mkdirSync(requestedScratchBase, { recursive: true });
  const scratchBase = fs.realpathSync(requestedScratchBase);
  if (/\s/.test(scratchBase)) {
    throw new Error("KANDEV_QUALIFY_SCRATCH must not contain whitespace; the Go side splits the staged command with strings.Fields");
  }
  if (options.isolate) validateIsolationScratch(scratchBase);
  const scratchRoot = fs.mkdtempSync(path.join(scratchBase, "kandev-proxy-qualify-"));
  const runId = `${Date.now()}-${crypto.randomBytes(6).toString("hex")}`;
  const evidenceDir = path.join(scratchRoot, "evidence");
  const evidenceOutputBase = options.evidenceDir || os.homedir();
  const evidenceOutputDir = path.join(evidenceOutputBase, `run-${runId}`);
  fs.mkdirSync(evidenceDir, { recursive: true });

  const summary = {
    runId,
    startedAt: new Date().toISOString(),
    isolation: "disabled",
    catalogue: options.catalogue,
    cases: [],
  };
  let failed = false;
  try {
    const isolate = options.isolate;
    if (isolate) verifyIsolation(scratchRoot);
    summary.isolation = isolate ? "unshare-loopback" : "disabled";
    const binary = compileQualificationBinary(scratchRoot);
    for (const caseId of options.cases) {
      const caseSpec = CASES[caseId];
      const caseRoot = path.join(scratchRoot, "cases", caseId);
      fs.mkdirSync(caseRoot, { recursive: true });
      const caseEvidenceDir = path.join(evidenceDir, "cases", caseId);
      fs.mkdirSync(caseEvidenceDir, { recursive: true });
      let prepared;
      try {
        prepared = prepareVendor(caseSpec, scratchRoot, catalogue, caseRoot);
      } catch (error) {
        summary.cases.push({ case: caseId, outcome: "unavailable", failure: redact(error.message) });
        process.stderr.write(`FAIL ${caseId}: runtime preparation failed: ${redact(error.message)}\n`);
        if (caseSpec.required || options.cases.includes(caseId)) failed = true;
        continue;
      }
      try {
        const goTemp = path.join(scratchRoot, "go-tmp", caseId);
        fs.mkdirSync(goTemp, { recursive: true });
        const caseTemp = path.join(caseRoot, "tmp");
        fs.mkdirSync(caseTemp, { recursive: true });
        const env = {
          ...vendorEnvironment(caseRoot),
          TMPDIR: goTemp,
          TMP: goTemp,
          TEMP: goTemp,
          KANDEV_PROXY_QUALIFY: "1",
          KANDEV_QUALIFY_RUN_ID: runId,
          KANDEV_QUALIFY_EVIDENCE: caseEvidenceDir,
          KANDEV_QUALIFY_ROOT: caseRoot,
          KANDEV_QUALIFY_CASE_VERSION: prepared.runtimeVersion,
          KANDEV_DEBUG_AGENT_MESSAGES: "true",
          KANDEV_DEBUG_LOG_DIR: path.join(caseRoot, "logs"),
          KANDEV_QUALIFY_CONFINED_WRITE: isolate ? "1" : "0",
        };
        if (caseSpec.commandEnv && prepared.command) {
          env[caseSpec.commandEnv] = prepared.command;
        }
        const args = caseArgs(caseSpec);
        const invocation = isolate ? isolatedRunner(caseTemp, binary, args) : { command: binary, args };
        const result = run(invocation.command, invocation.args, {
          cwd: repoRoot,
          env,
          timeout: 13 * 60 * 1000,
        });
        const evidence = readCaseEvidence(caseEvidenceDir, caseId, runId);
        const passedEvidence = evidence.filter((entry) => entry.outcome === "passed");
        const expectedRecords = caseSpec.expectedRecords ?? 1;
        const checksComplete = evidence.every((entry) =>
          entry.case === caseId &&
          (prepared.runtimeVersion === "" || entry.runtime_version === prepared.runtimeVersion) &&
          (caseSpec.requiredChecks ?? []).every((check) => entry.checks?.[check] === true),
        );
        const auditsComplete =
          caseId === "harness" ||
          evidence.every((entry) => Array.isArray(entry.audits) && entry.audits.length >= 2);
        const expectedRoutes = caseSpec.expectedRoutes ?? [];
        const observedRoutes = evidence.map((entry) => entry.route).sort();
        const routesComplete =
          expectedRoutes.length === 0 ||
          (observedRoutes.length === expectedRoutes.length &&
            [...expectedRoutes].sort().every((route, index) => route === observedRoutes[index]));
        const outcome =
          result.status === 0 &&
          evidence.length === expectedRecords &&
          passedEvidence.length === evidence.length &&
          checksComplete &&
          auditsComplete &&
          routesComplete
            ? "passed"
            : "failed";
        if (outcome !== "passed") failed = true;
        summary.cases.push({
          case: caseId,
          outcome,
          exitStatus: result.status,
          runtimeVersion: prepared.runtimeVersion,
          provenance: prepared.provenance,
          evidence: evidence.map((entry) => ({
            route: entry.route,
            outcome: entry.outcome,
            checks: entry.checks,
            audits: entry.audits,
            upstreamPaths: entry.upstream_paths,
          })),
        });
        if (outcome === "passed") {
          process.stdout.write(`PASS ${caseId} (${evidence.length} route record(s))\n`);
        } else {
          const output = `${result.stdout ?? ""}\n${result.stderr ?? ""}`.trim();
          process.stderr.write(`FAIL ${caseId} (exit ${result.status}):\n${redact(output).slice(-6000)}\n`);
          if (evidence.length !== (caseSpec.expectedRecords ?? 1)) {
            process.stderr.write(
              `FAIL ${caseId}: expected ${caseSpec.expectedRecords ?? 1} route record(s), observed ${evidence.length}\n`,
            );
          }
        }
      } catch (error) {
        failed = true;
        summary.cases.push({ case: caseId, outcome: "failed", failure: redact(error.message) });
        process.stderr.write(`FAIL ${caseId}: ${redact(error.message)}\n`);
      }
    }
  } catch (error) {
    failed = true;
    summary.error = redact(error.message);
    throw error;
  } finally {
    summary.completedAt = new Date().toISOString();
    summary.failed = failed;
    fs.writeFileSync(path.join(evidenceDir, "qualification-summary.json"), `${JSON.stringify(summary, null, 2)}\n`);
    fs.mkdirSync(evidenceOutputBase, { recursive: true });
    fs.cpSync(evidenceDir, evidenceOutputDir, { recursive: true, force: true });
    process.stdout.write(`evidence: ${path.join(evidenceOutputDir, "qualification-summary.json")}\n`);
    if (!options.keep && fs.existsSync(scratchRoot)) {
      fs.rmSync(scratchRoot, { recursive: true, force: true });
    } else {
      process.stdout.write(`scratch: ${scratchRoot}\n`);
    }
  }
  return failed ? 1 : 0;
}

try {
  process.exitCode = main();
} catch (error) {
  process.stderr.write(`qualification runner failed: ${redact(error.message)}\n`);
  process.exitCode = 1;
}
