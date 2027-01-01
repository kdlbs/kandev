// Offline replay of frontend unit-test evidence for change-aware CI.
// Reads only bounded JSON artifacts. Never runs downloaded scripts or feeds
// results into workflow conditions, caches, gates, or test commands.
import { spawn, spawnSync } from "node:child_process";
import { createHash } from "node:crypto";
import {
  cpSync,
  existsSync,
  lstatSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  readdirSync,
  realpathSync,
  renameSync,
  rmSync,
  statSync,
  symlinkSync,
  writeFileSync,
  chmodSync,
} from "node:fs";
import { createRequire } from "node:module";
import os from "node:os";
import path from "node:path";
import { performance } from "node:perf_hooks";
import { fileURLToPath, pathToFileURL } from "node:url";

import { consumers } from "./ci-web-dependencies.mjs";
import {
  MAX_DOCUMENT_BYTES,
  parseIdentity,
  parseTimingSnapshot,
  reconcileShardReports,
  REPORT_SCHEMA,
} from "./frontend-timings.mjs";

export const SCHEMA = "kandev.affected-vitest-comparison/v2";
export const WORKER_SCHEMA = "kandev.affected-vitest-worker/v1";
export const HTTP_TIMEOUT_MS = 240_000;
export const DEFAULT_MAX_OLD_SPACE_MB = 12_288;

const PROJECTS = new Set(["node", "browser", "browser-english", "browser-locales"]);
const SHA1_OR_SHA256 = /^[a-f0-9]{40,64}$/i;
const SHA256 = /^[a-f0-9]{64}$/;
const RUN_ID = /^[1-9][0-9]*$/;
const TEST_FILE = /\.(?:test|spec)\.(?:[cm]?[jt]sx?)$/;
const TS_EXTENSIONS = new Set([".ts", ".tsx", ".mts", ".cts", ".js", ".jsx", ".mjs", ".cjs"]);
const DATA_EXTENSIONS = new Set([".json", ".jsonc", ".yaml", ".yml"]);
const ASSET_EXTENSIONS = new Set([".css", ".scss", ".less", ".svg", ".png", ".jpg", ".jpeg", ".gif", ".webp", ".ico", ".txt", ".md"]);
const WIDE_SHARED_MIN_MODULES = 25;
const WIDE_SHARED_RATIO = 0.25;
const MAX_INPUT_JSON_BYTES = 64 * 1024 * 1024;

function sha256(value) {
  return createHash("sha256").update(value).digest("hex");
}

function canonicalize(value) {
  if (Array.isArray(value)) return value.map(canonicalize);
  if (value && typeof value === "object") {
    return Object.fromEntries(
      Object.keys(value).sort().map((key) => [key, canonicalize(value[key])]),
    );
  }
  return value;
}

function canonicalJson(value) {
  return JSON.stringify(canonicalize(value));
}

function cloneJson(value) {
  return JSON.parse(JSON.stringify(value));
}

function sortedUnique(values) {
  return [...new Set(values)].sort();
}

function normalizeSlashes(value) {
  return value.replaceAll("\\", "/");
}

function safeRelativePath(value) {
  return (
    typeof value === "string" &&
    value.length > 0 &&
    !value.startsWith("/") &&
    !value.includes("\\") &&
    !value.includes("\0") &&
    value.split("/").every((segment) => segment && segment !== "." && segment !== "..")
  );
}

function safeGitPath(value) {
  return safeRelativePath(value) && !/[\x00-\x1f\x7f\ufffd]/.test(value);
}

function readBoundedBytes(file, maxBytes = MAX_DOCUMENT_BYTES) {
  const info = statSync(file);
  if (!info.isFile()) throw new Error(`not a regular file: ${file}`);
  if (info.size > maxBytes) throw new Error(`file exceeds ${maxBytes} bytes: ${file}`);
  return readFileSync(file);
}

function readBoundedText(file, maxBytes = MAX_DOCUMENT_BYTES) {
  return readBoundedBytes(file, maxBytes).toString("utf8");
}

export function readBoundedJson(file, { maxBytes = MAX_INPUT_JSON_BYTES } = {}) {
  return JSON.parse(readBoundedText(file, maxBytes));
}

function writeJsonAtomic(file, value, mode = 0o600) {
  const absolute = path.resolve(file);
  mkdirSync(path.dirname(absolute), { recursive: true, mode: 0o700 });
  const temporary = `${absolute}.${process.pid}.${Date.now()}.tmp`;
  writeFileSync(temporary, `${JSON.stringify(value, null, 2)}\n`, { mode });
  renameSync(temporary, absolute);
  try {
    chmodSync(absolute, mode);
  } catch {
    // chmod is best effort on file systems without POSIX modes.
  }
}

function findFiles(root, predicate, { maxDepth = 5, currentDepth = 0, maxFiles = 20_000 } = {}) {
  if (!existsSync(root)) return [];
  const found = [];
  const walk = (directory, depth) => {
    if (depth > maxDepth) return;
    for (const entry of readdirSync(directory, { withFileTypes: true })) {
      if (found.length >= maxFiles) return;
      if (entry.name === "node_modules" || entry.name === ".git") continue;
      const file = path.join(directory, entry.name);
      if (entry.isDirectory()) walk(file, depth + 1);
      else if (entry.isFile() && predicate(file, entry.name)) found.push(file);
    }
  };
  walk(root, currentDepth);
  return found.sort();
}

function addReason(reasons, code, detail, extra = {}) {
  reasons.push({ code, detail, ...extra });
}

function addUnknown(unknowns, code, detail, extra = {}) {
  if (!unknowns.some((item) => item.code === code && item.detail === detail)) {
    unknowns.push({ code, detail, ...extra });
  }
}

function relativeWebPathFromReport(fileName, webRoot) {
  if (typeof fileName !== "string" || fileName.length === 0) return null;
  const normalized = normalizeSlashes(fileName).replace(/^file:\/\//, "").split("?")[0];
  const normalizedRoot = typeof webRoot === "string" ? normalizeSlashes(webRoot).replace(/\/$/, "") : "";
  if (normalizedRoot && normalized.startsWith(`${normalizedRoot}/`)) {
    const relativePath = normalized.slice(normalizedRoot.length + 1);
    return safeRelativePath(relativePath) ? relativePath : null;
  }
  const marker = "/apps/web/";
  const markerIndex = normalized.lastIndexOf(marker);
  const relativePath = markerIndex >= 0
    ? normalized.slice(markerIndex + marker.length)
    : normalized.startsWith("apps/web/")
      ? normalized.slice("apps/web/".length)
      : !normalized.startsWith("/")
        ? normalized
        : null;
  return safeRelativePath(relativePath) ? relativePath : null;
}

function normalizeStatus(status) {
  return ["passed", "failed", "skipped", "pending", "todo", "disabled"].includes(status)
    ? status
    : null;
}

function safeTestOutcome(testCase) {
  return Boolean(
    testCase &&
      typeof testCase.fullName === "string" &&
      testCase.fullName.length > 0 &&
      normalizeStatus(testCase.status) &&
      Number.isInteger(testCase.retryCount ?? 0) &&
      (testCase.retryCount ?? 0) >= 0 &&
      typeof (testCase.flaky ?? false) === "boolean",
  );
}

function outcomeKey(identity, fullName, status) {
  return JSON.stringify([identity, fullName, status]);
}

function sortedOutcomeKeys(identity, tests) {
  return tests.map((testCase) => outcomeKey(identity, testCase.fullName, testCase.status)).sort();
}

function cleanGitEnvironment(baseEnv = process.env) {
  const env = { ...baseEnv };
  for (const key of Object.keys(env)) {
    if (key.startsWith("GIT_")) delete env[key];
  }
  env.GIT_TERMINAL_PROMPT = "0";
  env.GIT_CONFIG_GLOBAL = "/dev/null";
  env.GIT_CONFIG_NOSYSTEM = "1";
  return env;
}

function runGit(repoRoot, args, options = {}) {
  const result = spawnSync("git", ["-C", repoRoot, ...args], {
    encoding: options.encoding ?? "utf8",
    maxBuffer: options.maxBuffer ?? 64 * 1024 * 1024,
    timeout: options.timeout ?? 30_000,
    env: cleanGitEnvironment(),
  });
  if (result.error) throw result.error;
  if (result.status !== 0) {
    throw new Error(`git ${args[0]} failed: ${String(result.stderr).trim().slice(0, 300)}`);
  }
  return result.stdout;
}

function parseRawDiff(buffer) {
  const tokens = buffer.toString("utf8").split("\0");
  if (tokens.length === 0 || tokens.pop() !== "") throw new Error("malformed NUL diff terminator");
  if (tokens.length % 2 !== 0) throw new Error("malformed raw diff pair count");
  const changes = [];
  for (let index = 0; index < tokens.length; index += 2) {
    const header = tokens[index];
    const filePath = tokens[index + 1];
    const match = /^:([0-7]{6}) ([0-7]{6}) ([a-f0-9]{40,64}) ([a-f0-9]{40,64}) ([A-Z])(\d*)$/.exec(header);
    if (!match || !filePath || filePath.includes("\0")) throw new Error("malformed raw diff record");
    const [, oldMode, newMode, oldSha, newSha, status] = match;
    if (status === "R" || status === "C") throw new Error("unexpected rename record with renames disabled");
    changes.push({
      status,
      oldMode,
      newMode,
      oldSha,
      newSha,
      path: filePath,
      oldPath: status === "A" ? null : filePath,
      newPath: status === "D" ? null : filePath,
    });
  }
  return changes;
}

function isIgnoredPlanningRecord(change) {
  return (
    /^docs\/(?:plans|specs|decisions)\/[^\x00-\x1f]+\.md$/.test(change.path) &&
    /^(?::(?:100644|000000) (?:100644|000000) )/.test(
      `:${change.oldMode} ${change.newMode} `,
    ) &&
    ["A", "M", "D"].includes(change.status)
  );
}

export function verifyCumulativeCandidate({
  repoRoot,
  eventName = "pull_request",
  event,
  merge,
  forceFull = false,
}) {
  const reasons = [];
  const full = (reason, detail, extra = {}) => {
    addReason(reasons, reason, detail, extra);
    return {
      verified: false,
      mode: "full",
      reasons,
      pathReasons: [],
      base: null,
      head: null,
      merge: null,
      tree: null,
      eventName,
      draft: Boolean(event?.pull_request?.draft),
      changes: [],
      changedPaths: [],
      ignoredDocs: [],
    };
  };
  if (eventName !== "pull_request") return full("integration-event", `event is ${eventName}`);
  if (forceFull) return full("operator-override", "KANDEV_CI_FORCE_FULL requested full coverage");
  const pr = event?.pull_request;
  const base = pr?.base?.sha;
  const head = pr?.head?.sha;
  if (
    !SHA1_OR_SHA256.test(String(base ?? "")) ||
    !SHA1_OR_SHA256.test(String(head ?? "")) ||
    !SHA1_OR_SHA256.test(String(merge ?? ""))
  ) {
    return full("invalid-revision", "base, head and merge must be valid revisions");
  }
  try {
    const parents = runGit(repoRoot, ["show", "-s", "--format=%P", merge]).trim().split(/\s+/).filter(Boolean);
    if (parents.length !== 2 || parents[0] !== base || parents[1] !== head) {
      return full("unverified-parents", "merge commit parents do not match base and head");
    }
    for (const revision of [base, head, merge]) {
      runGit(repoRoot, ["cat-file", "-e", `${revision}^{tree}`]);
    }
    if (runGit(repoRoot, ["rev-parse", "--is-shallow-repository"]).trim() !== "false" ||
        runGit(repoRoot, ["merge-base", "--all", base, merge]).trim() !== base ||
        runGit(repoRoot, ["merge-base", "--all", base, head]).trim().split("\n").length !== 1) {
      return full("unverified-history", "incomplete or ambiguous candidate history");
    }
    const tree = runGit(repoRoot, ["rev-parse", `${merge}^{tree}`]).trim();
    const raw = runGit(
      repoRoot,
      ["diff", "--raw", "-z", "--no-abbrev", "--no-renames", "--no-ext-diff", "--no-textconv", base, merge, "--"],
      { encoding: "buffer", maxBuffer: 64 * 1024 * 1024 },
    );
    const changes = parseRawDiff(raw);
    if (changes.some(({ path }) => !safeGitPath(path))) {
      return full("unsafe-path", "unrepresentable changed path");
    }
    if (changes.length === 0) {
      return {
        verified: true,
        mode: "full",
        reasons: [{ code: "no-application-change", detail: "no changed paths between base and merge" }],
        pathReasons: [],
        base,
        head,
        merge,
        tree,
        eventName,
        draft: Boolean(pr?.draft),
        changes: [],
        changedPaths: [],
        ignoredDocs: [],
      };
    }
    const ignoredDocs = changes.filter(isIgnoredPlanningRecord);
    const applicationChanges = changes.filter((change) => !isIgnoredPlanningRecord(change));
    const pathReasons = [];
    if (applicationChanges.length === 0) {
      addReason(pathReasons, "no-application-change", "only planning markdown changed");
    }
    return {
      verified: true,
      mode: pathReasons.length ? "full" : "candidate",
      reasons: pathReasons,
      pathReasons,
      base,
      head,
      merge,
      tree,
      eventName,
      draft: Boolean(pr?.draft),
      changes: applicationChanges,
      changedPaths: applicationChanges.map((change) => change.path).sort(),
      ignoredDocs: ignoredDocs.map((change) => change.path),
    };
  } catch (error) {
    return full("unknown-diff", error instanceof Error ? error.message : String(error));
  }
}

function cleanModuleId(moduleId) {
  return normalizeSlashes(moduleId).replace(/^file:\/\//, "").split("?")[0];
}

function resolveInsideRoot(webRoot, filePath) {
  const normalizedRoot = path.resolve(webRoot);
  const absolute = path.resolve(webRoot, filePath);
  const relative = normalizeSlashes(path.relative(normalizedRoot, absolute));
  if (!relative || relative === "." || relative.startsWith("../") || path.isAbsolute(relative)) {
    return null;
  }
  if (!safeRelativePath(relative)) return null;
  return { absolute, relative };
}

export function buildCatalog(webRoot, specifications) {
  const entries = [];
  const seen = new Set();
  const normalizedRoot = path.resolve(webRoot);
  for (const specification of specifications ?? []) {
    const project = specification?.project?.name ?? specification?.project;
    if (!PROJECTS.has(project)) throw new Error(`Vitest discovered an unknown project: ${String(project)}`);
    const absolute = path.resolve(webRoot, cleanModuleId(specification.moduleId));
    const relative = normalizeSlashes(path.relative(normalizedRoot, absolute));
    if (!safeRelativePath(relative)) throw new Error(`Vitest discovered a file outside the web root: ${absolute}`);
    const identity = `${project}:${relative}`;
    if (!parseIdentity(identity)) throw new Error(`Invalid discovered identity: ${identity}`);
    if (seen.has(identity)) throw new Error(`Duplicate discovered test identity: ${identity}`);
    seen.add(identity);
    const content = readFileSync(absolute);
    entries.push({
      identity,
      project,
      path: relative,
      contentHash: sha256(content),
    });
  }
  entries.sort((left, right) => left.identity.localeCompare(right.identity));
  const byProject = Object.fromEntries([...PROJECTS].sort().map((project) => [
    project,
    entries.filter((entry) => entry.project === project).length,
  ]));
  return { entries, byProject, count: entries.length };
}

function specificationIdentity(webRoot, specification) {
  const project = specification?.project?.name ?? specification?.project;
  const absolute = path.resolve(webRoot, cleanModuleId(specification.moduleId));
  const relative = normalizeSlashes(path.relative(path.resolve(webRoot), absolute));
  const identity = `${project}:${relative}`;
  return safeRelativePath(relative) && parseIdentity(identity) ? identity : null;
}

// Exported so tests can assert that neither Vitest call receives filters.
export async function collectNativeQueries(vitest, webRoot, relatedSets, onProgress = () => {}) {
  const started = performance.now();
  const specifications = await vitest.globTestSpecifications();
  const catalog = buildCatalog(webRoot, specifications);
  const discoveryMs = performance.now() - started;
  const catalogByIdentity = new Map(catalog.entries.map((entry) => [entry.identity, entry]));
  const queries = [];
  onProgress({
    stage: "discovered",
    catalog,
    discoveryMs,
    peakMemoryBytes: currentPeakMemoryBytes(),
  });
  for (let index = 0; index < relatedSets.length; index += 1) {
    const related = relatedSets[index].map((file) => path.resolve(webRoot, file));
    const queryStarted = performance.now();
    if (vitest.config.changed) {
      if (vitest.config.related != null || relatedSets.length !== 1) throw new Error("changed requires a fresh context");
    } else {
      vitest.config.related = related;
    }
    const matches = await vitest.getRelevantTestSpecifications();
    const identities = [];
    for (const specification of matches) {
      const identity = specificationIdentity(webRoot, specification);
      if (!identity || !catalogByIdentity.has(identity)) {
        throw new Error(`Vitest returned an unmatched related specification: ${String(specification.moduleId)}`);
      }
      identities.push(identity);
    }
    const sorted = sortedUnique(identities);
    if (sorted.length !== identities.length) throw new Error("duplicate native match");
    const query = {
      index,
      related: sortedUnique(vitest.config.related.map((file) => normalizeSlashes(file))),
      status: "ok",
      matches: sorted,
      elapsedMs: performance.now() - queryStarted,
      peakMemoryBytes: currentPeakMemoryBytes(),
    };
    queries.push(query);
    onProgress({
      stage: "query",
      id: index,
      query,
      catalog,
      discoveryMs,
      peakMemoryBytes: currentPeakMemoryBytes(),
    });
  }
  return {
    status: "ok",
    catalog,
    catalogEntries: catalog.entries,
    discoveryMs,
    queries,
    peakMemoryBytes: currentPeakMemoryBytes(),
  };
}

function currentPeakMemoryBytes() {
  let maxRss = 0;
  try {
    maxRss = process.resourceUsage().maxRSS * 1024;
  } catch {
    maxRss = 0;
  }
  return Math.max(process.memoryUsage().rss, maxRss);
}

async function runNativeWorker(requestFile, resultFile) {
  const request = readBoundedJson(requestFile, { maxBytes: MAX_INPUT_JSON_BYTES });
  const webRoot = path.resolve(request.webRoot);
  const relatedSets = Array.isArray(request.relatedSets)
    ? request.relatedSets
    : [request.related ?? []];
  const result = {
    schema: WORKER_SCHEMA,
    status: "running",
    catalog: null,
    catalogEntries: null,
    discoveryMs: null,
    queries: [],
    error: null,
    peakMemoryBytes: currentPeakMemoryBytes(),
  };
  writeJsonAtomic(resultFile, result);
  let vitest;
  try {
    const requireFromWeb = createRequire(path.join(webRoot, "package.json"));
    const nodeEntry = requireFromWeb.resolve("vitest/node");
    const { createVitest } = await import(pathToFileURL(nodeEntry).href);
    const configFile = existsSync(path.join(webRoot, "vitest.config.ts"))
      ? path.join(webRoot, "vitest.config.ts")
      : existsSync(path.join(webRoot, "vitest.config.mjs"))
        ? path.join(webRoot, "vitest.config.mjs")
        : existsSync(path.join(webRoot, "vitest.config.js"))
          ? path.join(webRoot, "vitest.config.js")
          : false;
    vitest = await createVitest(
      "test",
      {
        root: webRoot,
        changed: request.changed,
        watch: false,
        config: configFile,
        reporters: [],
        api: false,
      },
      {},
      {
        stdout: { write() { return true; } },
        stderr: { write() { return true; } },
      },
    );
    const live = await collectNativeQueries(vitest, webRoot, relatedSets, (progress) => {
      if (progress.stage === "discovered") {
        result.catalog = progress.catalog;
        result.catalogEntries = progress.catalog.entries;
        result.discoveryMs = progress.discoveryMs;
        result.status = "discovered";
        result.peakMemoryBytes = progress.peakMemoryBytes;
        writeJsonAtomic(resultFile, result);
      } else {
        result.queries[progress.id] = progress.query;
        result.peakMemoryBytes = progress.peakMemoryBytes;
        writeJsonAtomic(resultFile, result);
      }
    });
    result.status = "ok";
    result.catalog = live.catalog;
    result.catalogEntries = live.catalogEntries;
    result.discoveryMs = live.discoveryMs;
    result.queries = live.queries;
    result.peakMemoryBytes = live.peakMemoryBytes;
    writeJsonAtomic(resultFile, result);
  } catch (error) {
    result.status = "error";
    result.error = error instanceof Error ? `${error.message}\n${error.stack ?? ""}` : String(error);
    result.peakMemoryBytes = Math.max(result.peakMemoryBytes, currentPeakMemoryBytes());
    writeJsonAtomic(resultFile, result);
    process.exitCode = 1;
  } finally {
    if (vitest) {
      try {
        await vitest.close();
      } catch {
        // Preserve the primary worker result.
      }
    }
  }
}

const NATIVE_TOOL_ENV_KEYS = [
  "PATH",
  "LANG",
  "LC_ALL",
  "LC_MESSAGES",
  "TZ",
  "SystemRoot",
  "ComSpec",
  "PATHEXT",
  "WINDIR",
];

// The native worker never needs repository, provider, or user credentials.
// Only tooling paths/locality are inherited; HOME, TMPDIR and XDG directories
// point at a private temporary directory created by the caller.
export function nativeWorkerEnvironment({ baseEnv = process.env, tempDir = null } = {}) {
  const env = {};
  for (const key of NATIVE_TOOL_ENV_KEYS) {
    if (baseEnv[key] !== undefined) env[key] = baseEnv[key];
  }
  env.NODE_ENV = "test";
  env.NODE_OPTIONS = "";
  if (tempDir) {
    const home = path.join(tempDir, "home");
    const tmp = path.join(tempDir, "tmp");
    const cache = path.join(tempDir, "cache");
    const config = path.join(tempDir, "config");
    for (const directory of [home, tmp, cache, config]) {
      mkdirSync(directory, { recursive: true, mode: 0o700 });
    }
    env.HOME = home;
    env.USERPROFILE = home;
    env.TMPDIR = tmp;
    env.TMP = tmp;
    env.TEMP = tmp;
    env.XDG_CACHE_HOME = cache;
    env.XDG_CONFIG_HOME = config;
  }
  return env;
}

export async function runNativeQuery({
  webRoot,
  changed,
  related = [],
  relatedSets,
  timeoutMs = HTTP_TIMEOUT_MS,
  maxOldSpaceMb = DEFAULT_MAX_OLD_SPACE_MB,
  scriptPath = fileURLToPath(import.meta.url),
}) {
  const absoluteWebRoot = path.resolve(webRoot);
  const sets = (relatedSets ?? [related]).map((set) => set.map((file) => path.resolve(absoluteWebRoot, file)));
  const temp = mkdtempSync(path.join(os.tmpdir(), "kandev-affected-vitest-"));
  try {
    try {
      chmodSync(temp, 0o700);
    } catch {
      // Best effort.
    }
    const requestFile = path.join(temp, "request.json");
    const resultFile = path.join(temp, "result.json");
    writeJsonAtomic(requestFile, {
      schema: WORKER_SCHEMA,
      webRoot: absoluteWebRoot,
      changed,
      relatedSets: sets,
    });
    const started = performance.now();
    const child = spawn(
      process.execPath,
      [`--max-old-space-size=${maxOldSpaceMb}`, scriptPath, "--native-worker", requestFile, resultFile],
      {
        cwd: absoluteWebRoot,
        env: nativeWorkerEnvironment({ tempDir: temp }),
        stdio: ["ignore", "pipe", "pipe"],
      },
    );
    let stderr = "";
    let stdout = "";
    child.stdout.on("data", (chunk) => {
      if (stdout.length < 32_768) stdout += chunk.toString("utf8");
    });
    child.stderr.on("data", (chunk) => {
      if (stderr.length < 131_072) stderr += chunk.toString("utf8");
    });
    let timedOut = false;
    const killTimer = setTimeout(() => {
      timedOut = true;
      child.kill("SIGKILL");
    }, timeoutMs);
    const exit = await new Promise((resolve) => {
      child.once("error", (error) => resolve({ code: -1, signal: null, error }));
      child.once("exit", (code, signal) => resolve({ code, signal }));
    });
    clearTimeout(killTimer);
    const elapsedMs = performance.now() - started;
    let partial = null;
    if (existsSync(resultFile)) {
      try {
        partial = JSON.parse(readFileSync(resultFile, "utf8"));
      } catch {
        partial = null;
      }
    }
    const failure = errorTextForNativeFailure({ timedOut, exit, stderr, stdout, partial });
    const status = timedOut
      ? "timeout"
      : exit.code === 0 && partial?.status === "ok"
        ? "ok"
        : "error";
    const catalog = partial?.catalog ?? null;
    const queries = Array.isArray(partial?.queries) ? partial.queries : [];
    while (queries.length < sets.length) {
      queries.push({
        index: queries.length,
        status: status === "timeout" ? "timeout" : "error",
        matches: null,
        elapsedMs: null,
        peakMemoryBytes: partial?.peakMemoryBytes ?? null,
        error: failure,
      });
    }
    return {
      status,
      catalog,
      catalogEntries: partial?.catalogEntries ?? catalog?.entries ?? null,
      discoveryMs: partial?.discoveryMs ?? null,
      queries,
      elapsedMs,
      peakMemoryBytes: partial?.peakMemoryBytes ?? null,
      error: status === "ok" ? null : failure,
      stderr: stderr.slice(0, 4096),
    };
  } finally {
    rmSync(temp, { recursive: true, force: true });
  }
}

function errorTextForNativeFailure({ timedOut, exit, stderr, stdout, partial }) {
  if (timedOut) return `native query exceeded its wall-time budget`;
  if (partial?.error) return String(partial.error).slice(0, 2048);
  if (exit.signal === "SIGKILL" || /heap out of memory|Reached heap limit/i.test(stderr)) {
    return `native query exhausted its bounded memory budget (${exit.signal ?? "heap"})`;
  }
  if (exit.error) return `native query failed to start: ${exit.error.message}`;
  return `native query exited with code ${String(exit.code)}${stderr ? `: ${stderr.trim().slice(0, 1024)}` : stdout ? `: ${stdout.trim().slice(0, 1024)}` : ""}`;
}

function loadTypeScript(webRoot) {
  const candidates = [
    path.join(path.resolve(webRoot), "package.json"),
    path.resolve(path.dirname(fileURLToPath(import.meta.url)), "../../apps/web/package.json"),
  ];
  let lastError;
  for (const candidate of candidates) {
    try {
      return createRequire(candidate)("typescript");
    } catch (error) {
      lastError = error;
    }
  }
  throw new Error(`Cannot load TypeScript for web graph: ${lastError?.message ?? "not installed"}`);
}

function scriptKindFor(ts, file) {
  const extension = path.extname(file).toLowerCase();
  if (extension === ".tsx") return ts.ScriptKind.TSX;
  if (extension === ".jsx") return ts.ScriptKind.JSX;
  if ([".js", ".mjs", ".cjs"].includes(extension)) return ts.ScriptKind.JS;
  if (extension === ".json") return ts.ScriptKind.JSON;
  return ts.ScriptKind.TS;
}

function parseWebTsConfig(webRoot, ts) {
  const configPath = path.resolve(webRoot, "tsconfig.json");
  const parsed = ts.getParsedCommandLineOfConfigFile(
    configPath,
    {},
    {
      ...ts.sys,
      onUnRecoverableConfigFileDiagnostic(diagnostic) {
        throw new Error(`Invalid web tsconfig: ${ts.flattenDiagnosticMessageText(diagnostic.messageText, " ")}`);
      },
    },
  );
  if (!parsed || parsed.errors.length > 0) {
    const detail = parsed?.errors?.[0]
      ? ts.flattenDiagnosticMessageText(parsed.errors[0].messageText, " ")
      : "missing parsed result";
    throw new Error(`Incomplete web tsconfig: ${detail}`);
  }
  return parsed;
}

function matchesConfiguredAlias(specifier, options) {
  for (const key of Object.keys(options.paths ?? {})) {
    if (key === specifier) return true;
    if (key.endsWith("/*")) {
      const prefix = key.slice(0, -1);
      if (specifier.startsWith(prefix)) return true;
    }
  }
  return false;
}

function pathInsideRoot(webRoot, absolute) {
  const relative = normalizeSlashes(path.relative(path.resolve(webRoot), absolute));
  return safeRelativePath(relative) ? relative : null;
}

function virtualFileExists({absolute, webRoot, overrides, removed}) {
  const rel = pathInsideRoot(webRoot, absolute);
  if (rel && removed.has(rel)) return false;
  if (rel && Object.prototype.hasOwnProperty.call(overrides, rel)) {
    return overrides[rel] !== null && overrides[rel] !== undefined;
  }
  try {
    return existsSync(absolute) && statSync(absolute).isFile();
  } catch {
    return false;
  }
}

function readVirtualFile({absolute, webRoot, overrides, removed}) {
  const rel = pathInsideRoot(webRoot, absolute);
  if (rel && removed.has(rel)) return undefined;
  if (rel && Object.prototype.hasOwnProperty.call(overrides, rel)) {
    return overrides[rel] ?? undefined;
  }
  try {
    return readFileSync(absolute, "utf8");
  } catch {
    return undefined;
  }
}

function resolveWebSpecifier({ts, webRoot, sourceAbs, specifier, options, cache, host, overrides, removed}) {
  const cleaned = specifier.replace(/[?#].*$/, "");
  if (/^(?:https?:|data:|node:|npm:)/.test(cleaned)) return { kind: "external" };
  const aliasConfigured = matchesConfiguredAlias(cleaned, options);
  const isLocal =
    cleaned.startsWith(".") ||
    cleaned.startsWith("/") ||
    cleaned.startsWith("@/") ||
    aliasConfigured;
  if (!isLocal) return { kind: "external" };
  if (path.isAbsolute(cleaned) && !cleaned.startsWith("/@fs/")) {
    const inside = pathInsideRoot(webRoot, cleaned);
    if (inside && virtualFileExists({absolute: cleaned, webRoot, overrides, removed})) {
      return { kind: "inside", relativePath: inside };
    }
    return { kind: "outside" };
  }
  const result = ts.resolveModuleName(cleaned, sourceAbs, options, host, cache);
  if (result.resolvedModule) {
    const resolved = path.resolve(result.resolvedModule.resolvedFileName);
    const inside = pathInsideRoot(webRoot, resolved);
    if (inside) {
      if (virtualFileExists({absolute: resolved, webRoot, overrides, removed})) {
        return { kind: "inside", relativePath: inside };
      }
      const removedMatch = removed.has(inside);
      if (removedMatch) return { kind: "missing", detail: `resolved target is absent from this tree: ${inside}` };
      return { kind: "inside", relativePath: inside };
    }
    return { kind: "outside" };
  }
  // Relative imports may point at non-script Vite assets such as CSS or JSON
  // that the TypeScript resolver intentionally ignores.
  if (!cleaned.startsWith("@/") && !aliasConfigured) {
    const absolute = cleaned.startsWith("/")
      ? path.resolve(webRoot, cleaned.slice(1))
      : path.resolve(path.dirname(sourceAbs), cleaned);
    const inside = pathInsideRoot(webRoot, absolute);
    if (inside && virtualFileExists({absolute, webRoot, overrides, removed})) {
      return { kind: "inside", relativePath: inside };
    }
  }
  if (cleaned.startsWith("@/")) {
    const mapped = path.resolve(webRoot, cleaned.slice(2));
    const inside = pathInsideRoot(webRoot, mapped);
    if (inside && virtualFileExists({absolute: mapped, webRoot, overrides, removed})) {
      return { kind: "inside", relativePath: inside };
    }
  }
  return {
    kind: "unresolved",
    code: cleaned.startsWith("@/") || aliasConfigured ? "unresolved-alias" : "unresolved-import",
    detail: `cannot resolve ${cleaned} from ${pathInsideRoot(webRoot, sourceAbs) ?? sourceAbs}`,
  };
}

function escapeRegExp(value) {
  return value.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
}

function globPatternToRegExp(pattern) {
  let output = "";
  for (let index = 0; index < pattern.length; index += 1) {
    const char = pattern[index];
    if (char === "*") {
      if (pattern[index + 1] === "*") {
        if (pattern[index + 2] === "/") {
          output += "(?:.*/)?";
          index += 2;
        } else {
          output += ".*";
          index += 1;
        }
      } else {
        output += "[^/]*";
      }
    } else if (char === "?") {
      output += "[^/]";
    } else {
      output += escapeRegExp(char);
    }
  }
  return new RegExp(`^${output}$`);
}

function expandImportGlob({webRoot, sourceAbs, pattern}) {
  const normalized = normalizeSlashes(pattern);
  const root = path.resolve(webRoot);
  const absolutePattern = normalized.startsWith("/")
    ? path.resolve(root, normalized.slice(1))
    : path.resolve(path.dirname(sourceAbs), normalized);
  const relativePattern = normalizeSlashes(path.relative(root, absolutePattern));
  if (!relativePattern || relativePattern.startsWith("../")) return [];
  const regex = globPatternToRegExp(relativePattern);
  const wildcardIndex = relativePattern.search(/[*?]/);
  const prefix = wildcardIndex >= 0 ? relativePattern.slice(0, wildcardIndex) : relativePattern;
  const prefixDirectory = path.dirname(prefix);
  const start = path.resolve(root, prefixDirectory === "." ? "" : prefixDirectory);
  const matches = [];
  const walk = (directory, depth) => {
    if (depth > 16 || !existsSync(directory)) return;
    for (const entry of readdirSync(directory, { withFileTypes: true })) {
      if (entry.name === "node_modules" || entry.name === ".git") continue;
      const file = path.join(directory, entry.name);
      if (entry.isDirectory()) walk(file, depth + 1);
      else if (entry.isFile()) {
        const rel = normalizeSlashes(path.relative(root, file));
        if (regex.test(rel)) matches.push(rel);
      }
    }
  };
  try {
    if (wildcardIndex < 0) {
      const rel = normalizeSlashes(path.relative(root, absolutePattern));
      if (safeRelativePath(rel) && existsSync(absolutePattern)) matches.push(rel);
    } else {
      walk(start, 0);
    }
  } catch {
    return [];
  }
  return matches.sort();
}

function literalStringValue(ts, node) {
  if (!node) return null;
  if (ts.isStringLiteral(node) || ts.isNoSubstitutionTemplateLiteral(node)) return node.text;
  return null;
}

export function buildWebGraph({
  webRoot,
  ts = loadTypeScript(webRoot),
  overrides = {},
  removedPaths = [],
  extraFiles = [],
  catalogPaths = [],
} = {}) {
  const root = path.resolve(webRoot);
  const removed = new Set(removedPaths);
  const parsedConfig = parseWebTsConfig(root, ts);
  const options = parsedConfig.options;
  const cache = ts.createModuleResolutionCache(root, (file) => file, options);
  const graph = new Map();
  const unresolved = [];
  const ambiguous = [];
  const errors = [];
  const seen = new Set();
  const queue = [];
  const enqueue = (relativePath) => {
    if (!safeRelativePath(relativePath) || seen.has(relativePath)) return;
    if (!queue.includes(relativePath)) queue.push(relativePath);
  };
  const initialFiles = new Set();
  for (const fileName of parsedConfig.fileNames) {
    const relative = pathInsideRoot(root, fileName);
    if (relative) initialFiles.add(relative);
  }
  for (const relative of [...extraFiles, ...catalogPaths, ...Object.keys(overrides), ...removedPaths]) {
    if (safeRelativePath(relative)) initialFiles.add(relative);
  }
  for (const relative of [...initialFiles].sort()) enqueue(relative);
  const resolutionHost = {
    ...ts.sys,
    fileExists(fileName) {
      return virtualFileExists({ absolute: fileName, webRoot: root, overrides, removed });
    },
    readFile(fileName) {
      return readVirtualFile({ absolute: fileName, webRoot: root, overrides, removed });
    },
  };
  let processed = 0;
  while (queue.length > 0) {
    const relative = queue.shift();
    if (seen.has(relative)) continue;
    seen.add(relative);
    const absolute = path.resolve(root, relative);
    const source = readVirtualFile({ absolute, webRoot: root, overrides, removed });
    if (source === undefined) continue;
    const extension = path.extname(relative).toLowerCase();
    if (!TS_EXTENSIONS.has(extension)) {
      graph.set(relative, []);
      continue;
    }
    let sourceFile;
    try {
      sourceFile = ts.createSourceFile(absolute, source, ts.ScriptTarget.Latest, true, scriptKindFor(ts, relative));
    } catch (error) {
      errors.push({ code: "graph-parse-error", source: relative, detail: error instanceof Error ? error.message : String(error) });
      graph.set(relative, []);
      continue;
    }
    const specifiers = [];
    const addSpecifier = (specifier, kind, node) => {
      specifiers.push({ specifier, kind, node });
    };
    const recordAmbiguous = (kind, operandNode, node) => {
      const start = node.getStart(sourceFile);
      const position = sourceFile.getLineAndCharacterOfPosition(start);
      ambiguous.push({
        source: relative,
        kind,
        expression: node.getText(sourceFile).slice(0, 240),
        operand: operandNode?.getText(sourceFile)?.slice(0, 240) ?? null,
        line: position.line + 1,
        column: position.character + 1,
        start,
      });
    };
    const visit = (node) => {
      if (ts.isImportDeclaration(node)) {
        const clause = node.importClause;
        const typeOnly =
          clause?.isTypeOnly === true ||
          (clause?.name === undefined &&
            clause?.namedBindings &&
            ts.isNamedImports(clause.namedBindings) &&
            clause.namedBindings.elements.length > 0 &&
            clause.namedBindings.elements.every((element) => element.isTypeOnly));
        if (!typeOnly) {
          const literal = literalStringValue(ts, node.moduleSpecifier);
          if (literal !== null) addSpecifier(literal, "static", node);
        }
      } else if (ts.isExportDeclaration(node)) {
        const named = node.exportClause && ts.isNamedExports(node.exportClause)
          ? node.exportClause.elements
          : null;
        const typeOnly =
          node.isTypeOnly === true ||
          (named !== null && named.length > 0 && named.every((element) => element.isTypeOnly));
        if (!typeOnly) {
          const literal = literalStringValue(ts, node.moduleSpecifier);
          if (literal !== null) addSpecifier(literal, "static", node);
        }
      } else if (ts.isImportEqualsDeclaration(node) && !node.isTypeOnly && ts.isExternalModuleReference(node.moduleReference)) {
        const expression = node.moduleReference.expression;
        const literal = literalStringValue(ts, expression);
        if (literal !== null) addSpecifier(literal, "import-equals", node);
      } else if (ts.isCallExpression(node)) {
        if (node.expression.kind === ts.SyntaxKind.ImportKeyword) {
          const argument = node.arguments[0];
          const literal = literalStringValue(ts, argument);
          if (literal !== null) addSpecifier(literal, "dynamic-literal", node);
          else recordAmbiguous("dynamic-import", argument, node);
        } else if (ts.isIdentifier(node.expression) && node.expression.text === "require") {
          const argument = node.arguments[0];
          const literal = literalStringValue(ts, argument);
          if (literal !== null) addSpecifier(literal, "require-literal", node);
          else recordAmbiguous("require", argument, node);
        } else {
          const expressionText = node.expression.getText(sourceFile);
          if (expressionText === "import.meta.glob" || expressionText === "import.meta.globEager") {
            const argument = node.arguments[0];
            let patterns = null;
            const single = literalStringValue(ts, argument);
            if (single !== null) {
              patterns = [single];
            } else if (ts.isArrayLiteralExpression(argument)) {
              const values = argument.elements.map((element) => literalStringValue(ts, element));
              if (values.every((value) => value !== null)) patterns = values;
            }
            if (patterns) {
              const included = new Set();
              for (const pattern of patterns) {
                const negated = pattern.startsWith("!");
                const expanded = expandImportGlob({
                  webRoot: root,
                  sourceAbs: absolute,
                  pattern: negated ? pattern.slice(1) : pattern,
                });
                for (const match of expanded) {
                  if (negated) included.delete(match);
                  else included.add(match);
                }
              }
              for (const match of [...included].sort()) {
                specifiers.push({
                  specifier: `./${path.relative(path.dirname(absolute), path.resolve(root, match)).split(path.sep).join("/")}`,
                  kind: "glob",
                  node,
                });
              }
            } else {
              recordAmbiguous("import-meta-glob", argument, node);
            }
          }
        }
      }
      ts.forEachChild(node, visit);
    };
    visit(sourceFile);
    const edges = new Set();
    for (const entry of specifiers) {
      const resolved = resolveWebSpecifier({
        ts,
        webRoot: root,
        sourceAbs: absolute,
        specifier: entry.specifier,
        options,
        cache,
        host: resolutionHost,
        overrides,
        removed,
      });
      if (resolved.kind === "inside") {
        edges.add(resolved.relativePath);
        if (!seen.has(resolved.relativePath)) enqueue(resolved.relativePath);
      } else if ((resolved.kind === "unresolved" || resolved.kind === "missing") && entry.specifier.startsWith("@/generated/")) {
        // Generated artifacts are created by pre-build/pre-test scripts and are
        // intentionally not committed. Changes to them or their inputs retain
        // full coverage; their absence must not make every graph incomplete.
        edges.add(entry.specifier.slice(2));
      } else if (resolved.kind === "unresolved" || resolved.kind === "missing") {
        unresolved.push({
          source: relative,
          specifier: entry.specifier,
          kind: entry.kind,
          code: resolved.code ?? "unresolved-import",
          detail: resolved.detail,
        });
      }
    }
    graph.set(relative, [...edges].sort());
    processed += 1;
    if (processed > 20_000) {
      errors.push({ code: "graph-budget", source: relative, detail: "web graph exceeded 20000 files" });
      break;
    }
  }
  return {
    graph,
    files: new Set(graph.keys()),
    unresolved,
    ambiguous,
    errors,
    complete: unresolved.length === 0 && errors.length === 0,
    tsconfigPath: path.resolve(root, "tsconfig.json"),
    options,
  };
}

function collectBindingNames(ts, nameNode, output) {
  if (!nameNode) return;
  if (ts.isIdentifier(nameNode)) {
    output.add(nameNode.text);
  } else if (ts.isObjectBindingPattern(nameNode) || ts.isArrayBindingPattern(nameNode)) {
    for (const element of nameNode.elements) {
      if (ts.isBindingElement(element)) collectBindingNames(ts, element.name, output);
    }
  }
}

function collectsAssignmentNames(ts, node, output) {
  if (ts.isIdentifier(node)) {
    output.add(node.text);
  } else if (ts.isObjectLiteralExpression(node)) {
    for (const property of node.properties) {
      if (ts.isShorthandPropertyAssignment(property)) output.add(property.name.text);
      else if (ts.isPropertyAssignment(property)) collectsAssignmentNames(ts, property.initializer, output);
      else if (ts.isSpreadAssignment(property)) collectsAssignmentNames(ts, property.expression, output);
    }
  } else if (ts.isArrayLiteralExpression(node)) {
    for (const element of node.elements) collectsAssignmentNames(ts, element, output);
  } else if (ts.isParenthesizedExpression(node)) {
    collectsAssignmentNames(ts, node.expression, output);
  }
}

function collectVariableInitializers(ts, sourceFile) {
  const initializers = new Map();
  const assignedNames = new Set();
  const importBindings = new Map();
  const addDeclaration = (name, entry) => {
    const list = initializers.get(name) ?? [];
    list.push(entry);
    initializers.set(name, list);
  };
  const visit = (node) => {
    if (ts.isImportDeclaration(node) && ts.isStringLiteral(node.moduleSpecifier) && node.importClause) {
      const moduleName = node.moduleSpecifier.text;
      const clause = node.importClause;
      if (!clause.isTypeOnly) {
        if (clause.name) importBindings.set(clause.name.text, { module: moduleName, kind: "default", imported: "default" });
        if (clause.namedBindings) {
          if (ts.isNamespaceImport(clause.namedBindings)) {
            importBindings.set(clause.namedBindings.name.text, { module: moduleName, kind: "namespace", imported: "*" });
          } else {
            for (const element of clause.namedBindings.elements) {
              if (element.isTypeOnly) continue;
              importBindings.set(element.name.text, {
                module: moduleName,
                kind: "named",
                imported: element.propertyName?.text ?? element.name.text,
              });
            }
          }
        }
      }
    } else if (ts.isVariableDeclaration(node)) {
      const mutable = !ts.isVariableDeclarationList(node.parent) ||
        (node.parent.flags & ts.NodeFlags.Const) === 0;
      if (ts.isIdentifier(node.name)) {
        addDeclaration(node.name.text, { initializer: node.initializer ?? null, mutable });
      } else {
        const names = new Set();
        collectBindingNames(ts, node.name, names);
        for (const name of names) addDeclaration(name, { initializer: null, mutable: true });
      }
    } else if (ts.isParameter(node)) {
      const names = new Set();
      collectBindingNames(ts, node.name, names);
      for (const name of names) addDeclaration(name, { parameter: true });
    } else if (ts.isFunctionDeclaration(node) && node.name) {
      addDeclaration(node.name.text, { initializer: null, mutable: true });
    } else if (ts.isClassDeclaration(node) && node.name) {
      addDeclaration(node.name.text, { initializer: null, mutable: true });
    } else if (
      ts.isBinaryExpression(node) &&
      node.operatorToken.kind >= ts.SyntaxKind.FirstAssignment &&
      node.operatorToken.kind <= ts.SyntaxKind.LastAssignment
    ) {
      collectsAssignmentNames(ts, node.left, assignedNames);
    } else if (
      (ts.isPrefixUnaryExpression(node) || ts.isPostfixUnaryExpression(node)) &&
      (node.operator === ts.SyntaxKind.PlusPlusToken || node.operator === ts.SyntaxKind.MinusMinusToken) &&
      ts.isIdentifier(node.operand)
    ) {
      assignedNames.add(node.operand.text);
    } else if (
      (ts.isForInStatement(node) || ts.isForOfStatement(node)) &&
      ts.isIdentifier(node.initializer)
    ) {
      assignedNames.add(node.initializer.text);
    }
    ts.forEachChild(node, visit);
  };
  visit(sourceFile);
  initializers.assignedNames = assignedNames;
  initializers.importBindings = importBindings;
  return initializers;
}

function importedHelperName(ts, calleeNode, initializers) {
  const isShadowed = (name) => initializers.has(name);
  const isPathModule = (moduleName) => moduleName === "path" || moduleName === "node:path";
  const isUrlModule = (moduleName) => moduleName === "url" || moduleName === "node:url";
  if (ts.isPropertyAccessExpression(calleeNode) && ts.isIdentifier(calleeNode.expression)) {
    const root = calleeNode.expression.text;
    if (isShadowed(root)) return null;
    const binding = initializers.importBindings?.get(root);
    if (!binding || !isPathModule(binding.module)) return null;
    if (binding.kind !== "default" && binding.kind !== "namespace") return null;
    if (calleeNode.name.text === "resolve" || calleeNode.name.text === "join") return calleeNode.name.text;
    return null;
  }
  if (ts.isIdentifier(calleeNode)) {
    if (isShadowed(calleeNode.text)) return null;
    const binding = initializers.importBindings?.get(calleeNode.text);
    if (!binding || binding.kind !== "named") return null;
    if (isPathModule(binding.module) && (binding.imported === "resolve" || binding.imported === "join")) {
      return binding.imported;
    }
    if (isUrlModule(binding.module) && binding.imported === "pathToFileURL") return "pathToFileURL";
  }
  return null;
}

function evaluateConstantExpression({ts, node, sourceFile, sourceAbs, webRoot, initializers, seen = new Set(), env = {}}) {
  if (!node) return { bounded: false, reason: "missing expression" };
  const literal = literalStringValue(ts, node);
  if (literal !== null) return { bounded: true, values: [literal] };
  if (ts.isTemplateExpression(node)) {
    const parts = [node.head.text];
    for (const span of node.templateSpans) {
      const inner = evaluateConstantExpression({ts, node: span.expression, sourceFile, sourceAbs, webRoot, initializers, seen, env});
      if (!inner.bounded || inner.values.length !== 1) return { bounded: false, reason: "template expression has an unbounded part" };
      parts.push(inner.values[0], span.literal.text);
    }
    return { bounded: true, values: [parts.join("")] };
  }
  if (ts.isParenthesizedExpression(node) || ts.isAsExpression(node) || ts.isNonNullExpression(node) || ts.isTypeAssertionExpression(node)) {
    return evaluateConstantExpression({ts, node: node.expression, sourceFile, sourceAbs, webRoot, initializers, seen, env});
  }
  if (ts.isIdentifier(node)) {
    if (node.text === "undefined") return { bounded: false, reason: "undefined value" };
    if (seen.has(node.text)) return { bounded: false, reason: `recursive constant ${node.text}` };
    const declarations = initializers.get(node.text) ?? [];
    if (declarations.length === 0) return { bounded: false, reason: `unbound identifier ${node.text}` };
    if (declarations.some((entry) => entry.parameter)) {
      return { bounded: false, reason: `parameter ${node.text} has no static target bound` };
    }
    if (declarations.length !== 1 || !declarations[0].initializer) {
      return { bounded: false, reason: `identifier ${node.text} has no single constant initializer` };
    }
    if (declarations[0].mutable) {
      return { bounded: false, reason: `mutable binding ${node.text} is not a proven constant` };
    }
    if (initializers.assignedNames?.has(node.text)) {
      return { bounded: false, reason: `identifier ${node.text} is reassigned` };
    }
    return evaluateConstantExpression({
      ts,
      node: declarations[0].initializer,
      sourceFile,
      sourceAbs,
      webRoot,
      initializers,
      seen: new Set([...seen, node.text]),
      env,
    });
  }
  if (ts.isMetaProperty(node) && node.keywordToken === ts.SyntaxKind.ImportKeyword && node.name?.text === "meta") {
    return { bounded: true, values: ["import.meta"] };
  }
  if (ts.isPropertyAccessExpression(node)) {
    const objectText = node.expression.getText(sourceFile);
    if (objectText === "import.meta" && node.name.text === "dirname") {
      return { bounded: true, values: [path.dirname(sourceAbs)] };
    }
    if (objectText === "import.meta" && node.name.text === "url") {
      return { bounded: true, values: [pathToFileURL(sourceAbs).href] };
    }
    if (node.name.text === "href") {
      const evaluated = evaluateConstantExpression({ts, node: node.expression, sourceFile, sourceAbs, webRoot, initializers, seen, env});
      if (!evaluated.bounded || evaluated.values.length !== 1) return evaluated;
      const value = evaluated.values[0];
      if (value.startsWith("file://")) {
        try {
          return { bounded: true, values: [fileURLToPath(value)] };
        } catch {
          return { bounded: false, reason: "invalid file URL" };
        }
      }
      return evaluated;
    }
    if (node.expression.kind === ts.SyntaxKind.Identifier && !ts.isIdentifier(node.expression)) {
      return { bounded: false, reason: "unbounded member expression" };
    }
    return { bounded: false, reason: `unbounded property ${node.name.text}` };
  }
  if (ts.isConditionalExpression(node)) {
    const whenTrue = evaluateConstantExpression({ts, node: node.whenTrue, sourceFile, sourceAbs, webRoot, initializers, seen, env});
    const whenFalse = evaluateConstantExpression({ts, node: node.whenFalse, sourceFile, sourceAbs, webRoot, initializers, seen, env});
    if (whenTrue.bounded && whenFalse.bounded) {
      return { bounded: true, values: sortedUnique([...whenTrue.values, ...whenFalse.values]) };
    }
    return { bounded: false, reason: "conditional target has an unbounded branch" };
  }
  if (ts.isBinaryExpression(node)) {
    const operator = node.operatorToken.kind;
    const left = evaluateConstantExpression({ts, node: node.left, sourceFile, sourceAbs, webRoot, initializers, seen, env});
    const right = evaluateConstantExpression({ts, node: node.right, sourceFile, sourceAbs, webRoot, initializers, seen, env});
    if (operator === ts.SyntaxKind.PlusToken && left.bounded && right.bounded && left.values.length === 1 && right.values.length === 1) {
      return { bounded: true, values: [left.values[0] + right.values[0]] };
    }
    if ((operator === ts.SyntaxKind.QuestionQuestionToken || operator === ts.SyntaxKind.BarBarToken) && left.bounded && right.bounded) {
      return { bounded: true, values: sortedUnique([...left.values, ...right.values]) };
    }
    return { bounded: false, reason: "unbounded binary expression" };
  }
  if (ts.isNewExpression(node) && node.expression.getText(sourceFile) === "URL") {
    if (initializers.has("URL")) return { bounded: false, reason: "shadowed URL constructor" };
    const args = node.arguments ?? [];
    const first = evaluateConstantExpression({ts, node: args[0], sourceFile, sourceAbs, webRoot, initializers, seen, env});
    const second = evaluateConstantExpression({ts, node: args[1], sourceFile, sourceAbs, webRoot, initializers, seen, env});
    if (first.bounded && first.values.length === 1 && second.bounded && second.values.length === 1) {
      try {
        const url = new URL(first.values[0], second.values[0]);
        if (url.protocol === "file:") return { bounded: true, values: [fileURLToPath(url.href)] };
        return { bounded: true, values: [url.href] };
      } catch {
        return { bounded: false, reason: "invalid URL target" };
      }
    }
    return { bounded: false, reason: "URL target has an unbounded part" };
  }
  if (ts.isCallExpression(node)) {
    const callee = node.expression.getText(sourceFile);
    const helperName = importedHelperName(ts, node.expression, initializers);
    const evaluatedArgs = node.arguments.map((argument) =>
      evaluateConstantExpression({ts, node: argument, sourceFile, sourceAbs, webRoot, initializers, seen, env}),
    );
    if (helperName === "resolve") {
      if (evaluatedArgs.length > 0 && evaluatedArgs.every((value) => value.bounded && value.values.length === 1)) {
        return {
          bounded: true,
          values: [path.resolve(path.dirname(sourceAbs), ...evaluatedArgs.map((value) => value.values[0]))],
        };
      }
      return { bounded: false, reason: "path resolve helper has an unbounded argument" };
    }
    if (helperName === "join") {
      if (evaluatedArgs.length > 0 && evaluatedArgs.every((value) => value.bounded && value.values.length === 1)) {
        const parts = evaluatedArgs.map((value) => value.values[0]);
        if (parts[0] && path.isAbsolute(parts[0])) return { bounded: true, values: [path.join(...parts)] };
        return { bounded: true, values: [path.join(path.dirname(sourceAbs), ...parts)] };
      }
      return { bounded: false, reason: "path join helper has an unbounded argument" };
    }
    if (helperName === "pathToFileURL") {
      if (evaluatedArgs.length === 1 && evaluatedArgs[0].bounded && evaluatedArgs[0].values.length === 1) {
        return { bounded: true, values: [pathToFileURL(evaluatedArgs[0].values[0]).href] };
      }
      return { bounded: false, reason: "pathToFileURL helper has an unbounded argument" };
    }
    return { bounded: false, reason: `unbounded call ${callee.slice(0, 80)}` };
  }
  return { bounded: false, reason: `unbounded ${ts.SyntaxKind[node.kind] ?? "expression"}` };
}

function normalizeEvaluatedTarget({ts, raw, sourceAbs, webRoot, options, cache, resolutionHost, overrides, removed}) {
  let value = raw;
  if (/^https?:/.test(value) || /^data:/.test(value)) return { kind: "external", target: value };
  if (value.startsWith("file://")) {
    try {
      value = fileURLToPath(value);
    } catch {
      return { kind: "unresolved", target: raw };
    }
  }
  if (value.startsWith("@/")) {
    const resolved = resolveWebSpecifier({ts, webRoot, sourceAbs, specifier: value, options, cache, host: resolutionHost, overrides, removed});
    if (resolved.kind === "inside") return { kind: "inside", target: resolved.relativePath };
    if (resolved.kind === "outside") return { kind: "external", target: value };
    return { kind: "unresolved", target: value };
  }
  if (value.startsWith(".")) {
    const resolved = resolveWebSpecifier({ts, webRoot, sourceAbs, specifier: value, options, cache, host: resolutionHost, overrides, removed});
    if (resolved.kind === "inside") return { kind: "inside", target: resolved.relativePath };
    if (resolved.kind === "outside") return { kind: "external", target: value };
    // Dynamic import relative to a local file may omit an extension. Try the absolute path.
    const absolute = path.resolve(path.dirname(sourceAbs), value);
    if (virtualFileExists({absolute, webRoot, overrides, removed})) {
      const inside = pathInsideRoot(webRoot, absolute);
      if (inside) return { kind: "inside", target: inside };
    }
    return { kind: "unresolved", target: value };
  }
  if (value.startsWith("/")) {
    // A leading slash can be a Vite root-relative module URL or an absolute
    // filesystem path. Check both; otherwise leave it unresolved rather than
    // claiming it is disjoint from a web source change.
    const rootRelative = path.resolve(webRoot, value.slice(1).split(/[?#]/)[0]);
    const rootInside = pathInsideRoot(webRoot, rootRelative);
    if (rootInside && virtualFileExists({absolute: rootRelative, webRoot, overrides, removed})) {
      return { kind: "inside", target: rootInside };
    }
    if (path.isAbsolute(value) && virtualFileExists({absolute: value, webRoot, overrides, removed})) {
      const inside = pathInsideRoot(webRoot, value);
      if (inside) return { kind: "inside", target: inside };
    }
    return { kind: "unresolved", target: value };
  }
  // A bare string can still be resolved by the configured alias/resolver.
  const resolved = resolveWebSpecifier({ts, webRoot, sourceAbs, specifier: value, options, cache, host: resolutionHost, overrides, removed});
  if (resolved.kind === "inside") return { kind: "inside", target: resolved.relativePath };
  return { kind: "unresolved", target: value };
}

function dependencyClosure(graphs, target) {
  const visited = new Set();
  const queue = [target];
  while (queue.length > 0) {
    const current = queue.pop();
    if (visited.has(current)) continue;
    visited.add(current);
    for (const graph of graphs) {
      const deps = graph?.get(current);
      if (!deps) continue;
      for (const dep of deps) {
        if (!visited.has(dep)) queue.push(dep);
      }
    }
  }
  return visited;
}

function reverseDependentPaths(graphs, sourcePath) {
  const reverse = new Map();
  for (const graph of graphs) {
    if (!graph) continue;
    for (const [file, deps] of graph) {
      if (!deps) continue;
      for (const dep of deps) {
        if (!reverse.has(dep)) reverse.set(dep, new Set());
        reverse.get(dep).add(file);
      }
    }
  }
  const selected = new Set([sourcePath]);
  const queue = [sourcePath];
  while (queue.length > 0) {
    const current = queue.pop();
    for (const caller of reverse.get(current) ?? []) {
      if (!selected.has(caller)) {
        selected.add(caller);
        queue.push(caller);
      }
    }
  }
  return selected;
}

export function analyzeAmbiguousImports({
  webRoot,
  ts,
  candidateGraph,
  baseGraph,
  candidateSources,
  baseSources,
  changedWebPaths,
  catalog,
  options,
  cache,
  resolutionHost,
  overrides = {},
  removedPaths = [],
}) {
  // Scan both trees for ambiguous dynamic import edges. Edges are combined by
  // source and expression location; any unproven edge observed in either tree
  // keeps full coverage.
  const combined = new Map();
  const addEdges = (edges, tree, sources) => {
    for (const edge of edges) {
      const key = `${edge.source}|${edge.kind}|${edge.line}|${edge.expression}`;
      const existing = combined.get(key) ?? { ...edge, trees: [] };
      existing.trees = sortedUnique([...existing.trees, tree]);
      existing[`${tree}Sources`] = sources[edge.source] ?? null;
      combined.set(key, existing);
    }
  };
  if (candidateGraph?.ambiguous) addEdges(candidateGraph.ambiguous, "candidate", candidateSources ?? {});
  if (baseGraph?.ambiguous) addEdges(baseGraph.ambiguous, "base", baseSources ?? {});
  const changedSet = new Set(changedWebPaths);
  const graphs = [candidateGraph?.graph ?? null, baseGraph?.graph ?? null];
  const results = [];
  for (const edge of [...combined.values()].sort((left, right) =>
    left.source.localeCompare(right.source) || left.line - right.line || left.column - right.column)) {
    const dependencies = reverseDependentPaths(graphs, edge.source);
    const affectedIdentities = (catalog?.entries ?? [])
      .filter((entry) => dependencies.has(entry.path))
      .map((entry) => entry.identity);
    const affectedProjects = sortedUnique(affectedIdentities.map((identity) => identity.split(":")[0]));
    const trees = {};
    for (const tree of edge.trees) {
      const source = edge[`${tree}Sources`] ?? "";
      const sourceAbs = path.resolve(webRoot, edge.source);
      const sourceFile = ts.createSourceFile(sourceAbs, source, ts.ScriptTarget.Latest, true, scriptKindFor(ts, edge.source));
      const initializers = collectVariableInitializers(ts, sourceFile);
      const operandNode = findAmbiguousOperandNode({
        ts,
        sourceFile,
        kind: edge.kind,
        expression: edge.expression,
        line: edge.line,
        column: edge.column,
      });
      const evaluated = evaluateConstantExpression({
        ts,
        node: operandNode,
        sourceFile,
        sourceAbs,
        webRoot,
        initializers,
      });
      const boundaryFacts = collectBoundaryFacts({
        ts,
        source,
        sourceFile,
        sourceRelative: edge.source,
        edge,
        sourceAbs,
      });
      if (!evaluated.bounded) {
        trees[tree] = {
          status: "unproven",
          unboundedReason: evaluated.reason,
          targets: [],
          evidence: boundaryFacts,
        };
        continue;
      }
      const normalizedTargets = [];
      const unresolvedTargets = [];
      for (const rawValue of evaluated.values) {
        const normalized = normalizeEvaluatedTarget({
          ts,
          raw: rawValue,
          sourceAbs,
          webRoot,
          options,
          cache,
          resolutionHost,
          overrides,
          removed: new Set(removedPaths),
        });
        if (normalized.kind === "inside") normalizedTargets.push(normalized.target);
        else if (normalized.kind === "external") normalizedTargets.push(`external:${normalized.target}`);
        else unresolvedTargets.push(normalized.target);
      }
      if (unresolvedTargets.length > 0 || normalizedTargets.length === 0) {
        trees[tree] = {
          status: "unresolved",
          unboundedReason: `unresolved dynamic target: ${unresolvedTargets.join(", ")}`,
          targets: sortedUnique(normalizedTargets),
          evidence: boundaryFacts,
        };
        continue;
      }
      const reachable = normalizedTargets.some((target) => {
        if (target.startsWith("external:")) return false;
        if (changedSet.has(target)) return true;
        const closure = dependencyClosure(graphs, target);
        for (const changed of changedSet) if (closure.has(changed)) return true;
        return false;
      });
      trees[tree] = {
        status: reachable ? "proven-reachable" : "proven-disjoint",
        unboundedReason: reachable
          ? "bounded dynamic targets can reach a changed path"
          : "all bounded dynamic targets are disjoint from the change",
        targets: sortedUnique(normalizedTargets),
        evidence: boundaryFacts,
      };
    }
    const statuses = edge.trees.map((tree) => trees[tree].status);
    let status = "proven-disjoint";
    if (statuses.includes("unproven")) status = "unproven";
    else if (statuses.includes("unresolved")) status = "unresolved";
    else if (statuses.includes("proven-reachable")) status = "proven-reachable";
    const hostImporter = edge.source === "lib/plugins/host.ts" && edge.kind === "dynamic-import";
    results.push({
      source: edge.source,
      kind: edge.kind,
      line: edge.line,
      column: edge.column,
      expression: edge.expression,
      operand: edge.operand,
      trees: edge.trees,
      status,
      hostImporter,
      affectedProjects,
      affectedIdentities,
      targetStatuses: Object.fromEntries(edge.trees.map((tree) => [tree, trees[tree].status])),
      targets: sortedUnique(Object.values(trees).flatMap((entry) => entry.targets)),
      unboundedReasons: sortedUnique(Object.values(trees).map((entry) => entry.unboundedReason).filter(Boolean)),
      evidence: Object.fromEntries(edge.trees.map((tree) => [tree, trees[tree].evidence])),
    });
  }
  return results;
}

function findAmbiguousOperandNode({ts, sourceFile, kind, expression, line, column}) {
  let found = null;
  const visit = (node) => {
    if (found) return;
    if (ts.isCallExpression(node)) {
      const isImport = node.expression.kind === ts.SyntaxKind.ImportKeyword;
      const isRequire = ts.isIdentifier(node.expression) && node.expression.text === "require";
      const isGlob = node.expression.getText(sourceFile).startsWith("import.meta.glob");
      if ((kind === "dynamic-import" && isImport) || (kind === "require" && isRequire) || (kind === "import-meta-glob" && isGlob)) {
        const position = sourceFile.getLineAndCharacterOfPosition(node.getStart(sourceFile));
        if (position.line + 1 === line && position.character + 1 === column) {
          found = kind === "import-meta-glob" ? node.arguments[0] : node.arguments[0];
          return;
        }
      }
    }
    ts.forEachChild(node, visit);
  };
  visit(sourceFile);
  return found;
}

function collectBoundaryFacts({ts, source, sourceFile, sourceRelative, edge, sourceAbs}) {
  const facts = [
    {
      kind: "source-fact",
      path: sourceRelative,
      line: edge.line,
      detail: `nonliteral ${edge.kind} uses ${edge.operand ?? edge.expression}`,
    },
  ];
  const lines = source.split(/\r?\n/);
  if (sourceRelative === "lib/plugins/host.ts") {
    for (let index = 0; index < lines.length; index += 1) {
      const text = lines[index];
      if (/function\s+resolvePluginUrl\b/.test(text)) {
        facts.push({
          kind: "source-fact",
          path: sourceRelative,
          line: index + 1,
          detail: "resolvePluginUrl is the URL boundary for plugin bundles",
        });
      }
      if (/return\s+url\s*;/.test(text)) {
        facts.push({
          kind: "source-fact",
          path: sourceRelative,
          line: index + 1,
          detail: "resolvePluginUrl can return its caller-supplied string unchanged when not root-relative or apiBaseUrl is empty",
        });
      }
      if (/resolvePluginUrl\s*\(\s*plugin\.bundleUrl/.test(text)) {
        facts.push({
          kind: "source-fact",
          path: sourceRelative,
          line: index + 1,
          detail: "bundle URL derives from plugin.bundleUrl supplied in the boot/active-plugin payload, not a static module literal",
        });
      }
      if (/defaultImporter\s*=\s*\(url\)\s*=>\s*import\(/.test(text)) {
        facts.push({
          kind: "source-fact",
          path: sourceRelative,
          line: index + 1,
          detail: "defaultImporter passes its parameter directly to import() with no whitelist or fixed target set",
        });
      }
      if (/loadPlugins\s*\(/.test(text) && /bootPlugins/.test(text)) {
        facts.push({
          kind: "source-fact",
          path: sourceRelative,
          line: index + 1,
          detail: "loadPlugins iterates boot payload plugins and passes bundleUrl through the default importer",
        });
      }
    }
    if (facts.length === 1) {
      facts.push({
        kind: "source-fact",
        path: sourceRelative,
        detail: "no static boundary constrains computed plugin URLs across callers or setup paths",
      });
    }
  }
  // Record a concise source location for the edge for both trees without
  // evaluating test fakes as proof.
  if (edge.trees.includes("base") && edge.trees.includes("candidate")) {
    facts.push({ kind: "source-fact", path: sourceRelative, detail: "unchanged in both base and candidate trees" });
  }
  return facts;
}

function repoToWeb(repoPath) {
  if (typeof repoPath !== "string") return null;
  const normalized = normalizeSlashes(repoPath);
  if (!normalized.startsWith("apps/web/")) return null;
  const relative = normalized.slice("apps/web/".length);
  return safeRelativePath(relative) ? relative : null;
}

function webToRepo(webPath) {
  return `apps/web/${webPath}`;
}

function isGeneratedPath(webPath) {
  return (
    webPath.split("/").includes("generated") ||
    /\.generated\./.test(path.posix.basename(webPath)) ||
    webPath.startsWith("src/locales/pseudo/")
  );
}

function isGeneratedInput(repoPath, webPath) {
  if (repoPath === "CHANGELOG.md") return true;
  if (!webPath) return false;
  return (
    /^scripts\/generate-[^/]+\.(?:mjs|js|ts)$/.test(webPath) ||
    webPath === "scripts/changelog-section.mjs" ||
    webPath.startsWith("src/locales/")
  );
}

function isSharedSetup(webPath) {
  return /(^|\/)vitest\.setup(?:\.[^/]+)?\.(?:[cm]?[jt]sx?)$/.test(webPath) ||
    /(^|\/)vitest\.monaco-editor\.(?:[cm]?[jt]sx?)$/.test(webPath);
}

function isProjectConfiguration(webPath) {
  return (
    /^(?:vitest|vite|postcss|tailwind)\.config\.(?:[cm]?[jt]s|mjs|cjs)$/.test(webPath) ||
    /^tsconfig(?:\.[^/]+)?\.json$/.test(webPath) ||
    /^package\.json$/.test(webPath) ||
    /^scripts\/vitest-[^/]+$/.test(webPath) ||
    webPath.startsWith("vite-plugins/")
  );
}

function isManifestOrLockfile(repoPath) {
  return [
    "apps/pnpm-lock.yaml",
    "apps/package.json",
    "apps/pnpm-workspace.yaml",
    "apps/tsconfig.json",
  ].includes(repoPath);
}

function isSupportedWebSource(repoPath) {
  if (!repoPath?.startsWith("apps/web/") || repoPath.endsWith("/")) return false;
  const extension = path.posix.extname(repoPath).toLowerCase();
  return TS_EXTENSIONS.has(extension) || DATA_EXTENSIONS.has(extension) || extension === ".json";
}

function isTestWebPath(webPath) {
  return TEST_FILE.test(webPath);
}

function pathClassificationReasons({change, repoPath, webPath}) {
  const reasons = [];
  const pathDetail = repoPath;
  if (change.status === "D") {
    addReason(reasons, "deleted-path", `deleted path retains full coverage: ${pathDetail}`, { path: pathDetail });
    return reasons;
  }
  if (change.status === "A") {
    if (webPath && isTestWebPath(webPath)) {
      if (change.newMode !== "100644" || !["000000", "100644"].includes(change.oldMode)) {
        addReason(reasons, "unsupported-change", `ambiguous file mode for added test ${pathDetail}`, {
          path: pathDetail,
          oldMode: change.oldMode,
          newMode: change.newMode,
        });
      }
      // A known test addition is allowed to enter through the changed-test union.
      return reasons;
    }
    addReason(reasons, "unsupported-change", `added non-test path requires full coverage: ${pathDetail}`, {
      path: pathDetail,
      status: change.status,
    });
    if (change.newMode !== "100644") {
      addReason(reasons, "unsupported-change", `ambiguous file mode for added path ${pathDetail}`, {
        path: pathDetail,
        oldMode: change.oldMode,
        newMode: change.newMode,
      });
    }
    // Continue classifying the path so all applicable causes remain visible.
  } else if (change.status !== "M") {
    addReason(reasons, "unsupported-change", `unsupported change status ${change.status}: ${pathDetail}`, {
      path: pathDetail,
      status: change.status,
    });
  } else if (
    change.oldMode !== "100644" ||
    change.newMode !== "100644" ||
    change.oldMode !== change.newMode
  ) {
    addReason(reasons, "unsupported-change", `unsupported or ambiguous file mode for ${pathDetail}`, {
      path: pathDetail,
      oldMode: change.oldMode,
      newMode: change.newMode,
    });
  }
  if (webPath === "src/settings-routes.tsx" || /(^|\/)fixtures?([./]|$)/.test(webPath ?? "")) {
    addReason(reasons, "runtime-input", "possible filesystem read: " + repoPath, { path: repoPath });
  }
  if (isManifestOrLockfile(repoPath)) {
    addReason(reasons, "manifest-or-lockfile", `manifest or lockfile changed: ${pathDetail}`, { path: pathDetail });
    return reasons;
  }
  if (isGeneratedInput(repoPath, webPath)) {
    addReason(reasons, "generated-input", `generated input changed: ${pathDetail}`, { path: pathDetail });
  }
  if (!webPath) {
    addReason(reasons, "unsupported-path", `path is outside apps/web: ${pathDetail}`, { path: pathDetail });
    return reasons;
  }
  if (isGeneratedPath(webPath)) {
    addReason(reasons, "generated-file", `generated file changed: ${pathDetail}`, { path: pathDetail });
  }
  if (isSharedSetup(webPath)) {
    addReason(reasons, "shared-setup", `shared setup changed: ${pathDetail}`, { path: pathDetail });
  }
  if (isProjectConfiguration(webPath)) {
    addReason(reasons, "project-configuration", `project configuration changed: ${pathDetail}`, { path: pathDetail });
  }
  if (!isTestWebPath(webPath) && !isSupportedWebSource(repoPath)) {
    addReason(reasons, "unsupported-path", `unsupported web path changed: ${pathDetail}`, { path: pathDetail });
  }
  if (webPath.startsWith("e2e/") && !isTestWebPath(webPath)) {
    addReason(reasons, "unsupported-path", `E2E fixture or helper changed: ${pathDetail}`, { path: pathDetail });
  }
  return reasons;
}

function normalizeCatalogInput(catalogInput) {
  if (!catalogInput) return null;
  const entries = Array.isArray(catalogInput) ? catalogInput : catalogInput.entries ?? catalogInput.catalogEntries;
  if (!Array.isArray(entries)) return null;
  const normalized = entries.map((entry) => {
    const parsed = parseIdentity(entry?.identity);
    if (!parsed || !SHA256.test(String(entry.contentHash ?? ""))) {
      throw new Error(`Invalid catalog entry: ${JSON.stringify(entry)}`);
    }
    return {
      identity: entry.identity,
      project: parsed.project,
      path: parsed.path,
      contentHash: entry.contentHash,
    };
  });
  normalized.sort((left, right) => left.identity.localeCompare(right.identity));
  const ids = new Set();
  for (const entry of normalized) {
    if (ids.has(entry.identity)) throw new Error(`Duplicate catalog identity: ${entry.identity}`);
    ids.add(entry.identity);
  }
  const byProject = Object.fromEntries([...PROJECTS].sort().map((project) => [
    project,
    normalized.filter((entry) => entry.project === project).length,
  ]));
  return { entries: normalized, count: normalized.length, byProject };
}

function normalizeNativeOutcome(native, catalog) {
  if (!native) {
    return {
      status: "missing",
      matches: null,
      elapsedMs: null,
      peakMemoryBytes: null,
      error: "native query result was not supplied",
      catalogStatus: catalog ? "known" : "unknown",
    };
  }
  const queries = Array.isArray(native.queries) ? native.queries : null;
  let status = native.status ?? "error";
  let query = queries?.[0] ?? null;
  if (queries && status === "ok") {
    status = query?.status ?? "error";
  }
  let matches = null;
  if (status === "ok") {
    const rawMatches = Array.isArray(query?.matches) ? query.matches : native.matches;
    if (Array.isArray(rawMatches)) {
      matches = [...rawMatches].sort();
      if (catalog) {
        const known = new Set(catalog.entries.map((entry) => entry.identity));
        const unknown = matches.filter((identity) => !known.has(identity));
        if (unknown.length > 0) {
          status = "error";
          matches = null;
          return {
            status,
            matches,
            elapsedMs: query?.elapsedMs ?? native.elapsedMs ?? null,
            peakMemoryBytes: query?.peakMemoryBytes ?? native.peakMemoryBytes ?? null,
            error: `native query returned identities outside discovery: ${unknown.slice(0, 3).join(", ")}`,
            catalogStatus: "known",
          };
        }
      }
    } else {
      status = "error";
    }
  }
  const queryError = query?.error ?? native.error ?? null;
  return {
    status,
    matches,
    elapsedMs: query?.elapsedMs ?? native.elapsedMs ?? null,
    discoveryMs: native.discoveryMs ?? null,
    peakMemoryBytes: query?.peakMemoryBytes ?? native.peakMemoryBytes ?? null,
    error: status === "ok" ? null : queryError,
    catalogStatus: catalog ? "known" : native.catalogEntries || native.catalog?.entries ? "known" : "unknown",
    catalogSource:
      catalog ??
      normalizeCatalogInput(native.catalog ?? (native.catalogEntries ? { entries: native.catalogEntries } : null)),
  };
}

function resolveWebOverrideMap(input) {
  const output = {};
  for (const [key, value] of Object.entries(input ?? {})) {
    if (typeof value !== "string") continue;
    let webPath = repoToWeb(key);
    if (!webPath && !key.startsWith("apps/") && safeRelativePath(key)) webPath = key;
    if (webPath) output[webPath] = value;
  }
  return output;
}

function summarizeCatalog(catalog) {
  if (!catalog) return { status: "unknown", count: null, byProject: null };
  return {
    status: "known",
    count: catalog.count,
    byProject: catalog.byProject,
  };
}

export function analyzeCandidate({
  webRoot,
  candidate,
  changes = null,
  changedPaths = null,
  baseContents = {},
  candidateOverrides = {},
  native = null,
  changed,
  policy,
  baseCatalog,
  verifiedExclusions = [],
  catalog = null,
  now = () => performance.now(),
  wideSharedMinModules = WIDE_SHARED_MIN_MODULES,
  wideSharedRatio = WIDE_SHARED_RATIO,
}) {
  const startedAt = now();
  const catalogInput = catalog ?? native?.catalog ?? (native?.catalogEntries ? { entries: native.catalogEntries } : null);
  let resolvedCatalog = null;
  let catalogError = null;
  try {
    resolvedCatalog = normalizeCatalogInput(catalogInput);
  } catch (error) {
    catalogError = error instanceof Error ? error.message : String(error);
  }
  const analyzedChanges = changes ?? candidate?.changes ?? [];
  const analyzedChangedPaths = changedPaths ?? candidate?.changedPaths ?? analyzedChanges.map((change) => change.path);
  const baseOverrides = resolveWebOverrideMap(baseContents);
  const candidateWebOverrides = resolveWebOverrideMap(candidateOverrides);
  const reasons = [];
  for (const reason of candidate?.reasons ?? []) {
    if (!reasons.some((existing) => existing.code === reason.code && existing.detail === reason.detail)) {
      reasons.push({ ...reason });
    }
  }
  if (catalogError) {
    addReason(reasons, "catalog-error", `invalid discovery inventory: ${catalogError}`);
  }
  if (!resolvedCatalog) {
    addReason(reasons, "discovery-unknown", "current web test discovery is unavailable or unknown");
  }
  const nativeOutcome = normalizeNativeOutcome(native, resolvedCatalog);
  if (nativeOutcome.catalogSource && !resolvedCatalog) {
    resolvedCatalog = nativeOutcome.catalogSource;
  }
  const changesForAnalysis = analyzedChanges.length > 0
    ? analyzedChanges
    : analyzedChangedPaths.map((repoPath) => ({
        path: repoPath,
        oldPath: repoPath,
        newPath: repoPath,
        status: "M",
        oldMode: "100644",
        newMode: "100644",
        oldSha: null,
        newSha: null,
      }));
  const changeRepoPaths = sortedUnique(
    changesForAnalysis.flatMap((change) => [change.oldPath ?? change.path, change.newPath ?? change.path].filter(Boolean)),
  );
  const classificationReasons = [];
  for (const change of changesForAnalysis) {
    const repoPath = change.path ?? change.newPath ?? change.oldPath;
    const webPath = repoToWeb(repoPath);
    for (const reason of pathClassificationReasons({
      change,
      repoPath,
      webPath,
    })) {
      if (!classificationReasons.some((existing) => existing.code === reason.code && existing.detail === reason.detail)) {
        classificationReasons.push(reason);
      }
    }
  }
  for (const reason of classificationReasons) {
    if (!reasons.some((existing) => existing.code === reason.code && existing.detail === reason.detail)) {
      reasons.push(reason);
    }
  }

  const resolutionStarted = now();
  let ts;
  try {
    ts = loadTypeScript(webRoot);
  } catch (error) {
    const message = error instanceof Error ? error.message : String(error);
    addReason(reasons, "graph-error", `cannot load TypeScript: ${message}`);
    const selected = resolvedCatalog ? resolvedCatalog.entries.map((entry) => entry.identity) : null;
    return finalizeProposalResult({
      webRoot,
      candidate,
      analyzedChangedPaths,
      changesForAnalysis,
      catalog: resolvedCatalog,
      nativeOutcome,
      reasons,
      classificationReasons,
      ambiguousImports: [],
      hostImporter: { status: "unassessed", reason: "TypeScript unavailable" },
      graph: {
        candidateComplete: false,
        baseComplete: false,
        errors: [{ code: "graph-error", detail: message }],
        unresolved: [],
        missingBaseEdges: [],
        unmappedChanges: [],
        elapsedMs: now() - resolutionStarted,
      },
      baseContents,
      candidateOverrides,
      conservativeMatches: null,
      nativeComparison: null,
      selected: selected,
      proposalMode: resolvedCatalog ? "full" : "unknown",
      elapsed: { resolutionMs: now() - resolutionStarted, totalAnalysisMs: now() - startedAt },
      ts: null,
    });
  }

  // Resolve base content needs for all modified or deleted web files.
  const candidateDiskRemoved = new Set(
    changesForAnalysis
      .filter((change) => change.status === "D")
      .map((change) => repoToWeb(change.oldPath ?? change.path))
      .filter(Boolean),
  );
  const baseRemoved = new Set(
    changesForAnalysis
      .filter((change) => change.status === "A")
      .map((change) => repoToWeb(change.newPath ?? change.path))
      .filter(Boolean),
  );
  const missingBaseEdges = [];
  const baseOverridesWeb = resolveWebOverrideMap(baseContents);
  const modifiedOrDeletedWeb = changesForAnalysis
    .filter((change) => change.status !== "A")
    .map((change) => ({ repoPath: change.oldPath ?? change.path, webPath: repoToWeb(change.oldPath ?? change.path) }))
    .filter((entry) => entry.webPath);
  for (const entry of modifiedOrDeletedWeb) {
    if (!Object.prototype.hasOwnProperty.call(baseContents ?? {}, entry.repoPath) &&
        !Object.prototype.hasOwnProperty.call(baseOverridesWeb, entry.webPath)) {
      missingBaseEdges.push({ path: entry.repoPath, webPath: entry.webPath, detail: "missing base source" });
      addReason(reasons, "missing-base-edge", `missing base source for modified path: ${entry.repoPath}`, {
        path: entry.repoPath,
      });
    }
  }
  const extraWebFiles = sortedUnique(
    changesForAnalysis
      .flatMap((change) => [change.oldPath ?? change.path, change.newPath ?? change.path]
        .filter(Boolean)
        .map(repoToWeb)
        .filter(Boolean)),
  );
  const catalogPaths = resolvedCatalog ? resolvedCatalog.entries.map((entry) => entry.path) : [];
  // Candidate graph uses candidate content (disk plus any virtual overrides).
  const cleanCandidateOverrides = { ...candidateWebOverrides };
  const candidateGraph = buildWebGraph({
    webRoot,
    ts,
    overrides: cleanCandidateOverrides,
    removedPaths: [...candidateDiskRemoved],
    extraFiles: extraWebFiles,
    catalogPaths,
  });
  const baseGraph = buildWebGraph({
    webRoot,
    ts,
    overrides: baseOverridesWeb,
    removedPaths: [...baseRemoved],
    extraFiles: extraWebFiles,
    catalogPaths: resolvedCatalog ? resolvedCatalog.entries.map((entry) => entry.path) : [],
  });

  for (const graphResult of [candidateGraph, baseGraph]) {
    for (const error of graphResult.errors) {
      addReason(reasons, "graph-error", `${error.code}: ${error.detail}`, error);
    }
    for (const unresolved of graphResult.unresolved) {
      addReason(reasons, unresolved.code ?? "unresolved-import", unresolved.detail, unresolved);
    }
  }

  // Verify both resolutions for modified changed files.
  const unmappedChanges = [];
  const changedEdges = [];
  for (const change of changesForAnalysis) {
    if (change.status === "D") continue;
    const repoPath = change.newPath ?? change.path;
    const webPath = repoToWeb(repoPath);
    if (!webPath) continue;
    if (!candidateGraph.graph.has(webPath)) {
      if (isTestWebPath(webPath)) {
        // A changed test may be outside the TypeScript include graph (for example a root-level .mjs test).
        const inCatalog = resolvedCatalog?.entries.some((entry) => entry.path === webPath) ?? false;
        if (!inCatalog) unmappedChanges.push({ path: repoPath, webPath, tree: "candidate" });
      } else {
        unmappedChanges.push({ path: repoPath, webPath, tree: "candidate" });
      }
    }
    if (change.status === "M" && !baseGraph.graph.has(webPath)) {
      missingBaseEdges.push({ path: repoPath, webPath, detail: "missing base graph node" });
      addReason(reasons, "missing-base-edge", `base graph lacks modified path: ${repoPath}`, { path: repoPath });
    }
    if (change.status === "M") {
      const candidateEdges = candidateGraph.graph.get(webPath) ?? [];
      const baseEdges = baseGraph.graph.get(webPath) ?? [];
      if (JSON.stringify(candidateEdges) !== JSON.stringify(baseEdges)) {
        changedEdges.push({
          path: webPath,
          base: baseEdges,
          candidate: candidateEdges,
          removed: baseEdges.filter((dep) => !candidateEdges.includes(dep)),
          added: candidateEdges.filter((dep) => !baseEdges.includes(dep)),
        });
      }
    }
  }
  for (const mapped of unmappedChanges) {
    addReason(reasons, "unmapped-change", `changed path is not mapped in the web graph: ${mapped.path}`, mapped);
  }

  const changedWebPaths = sortedUnique(
    changesForAnalysis
      .flatMap((change) => [change.oldPath ?? change.path, change.newPath ?? change.path]
        .filter(Boolean)
        .map(repoToWeb)
        .filter(Boolean)),
  );
  const changedTestPaths = sortedUnique(
    changesForAnalysis
      .filter((change) => change.status !== "D")
      .map((change) => repoToWeb(change.newPath ?? change.path))
      .filter((webPath) => webPath && isTestWebPath(webPath)),
  );
  if (baseCatalog === null) addReason(reasons, "project-rules-unknown", "cannot verify both project inventories");
  if (baseCatalog && resolvedCatalog) {
    const current = new Set(resolvedCatalog.entries.map(entry => entry.identity));
    const previous = new Set(baseCatalog.map(entry => entry.identity));
    for (const entry of [...baseCatalog, ...resolvedCatalog.entries]) {
      if (current.has(entry.identity) && previous.has(entry.identity)) continue;
      const added = changesForAnalysis.some(c => c.status === "A" && c.path === webToRepo(entry.path));
      if (!added) addReason(reasons, "project-drift", "project membership changed: " + entry.identity, { path: webToRepo(entry.path) });
    }
  }
  const changedTestInstances = [];
  if (resolvedCatalog) {
    for (const webPath of changedTestPaths) {
      const instances = resolvedCatalog.entries.filter((entry) => entry.path === webPath).map((entry) => entry.identity);
      if (!instances.length && /^e2e\/.*\.spec\.ts$/.test(webPath) && verifiedExclusions.includes(webPath)) {
        addReason(reasons, "excluded-e2e-spec", "excluded by both project definitions: " + webPath, { path: webToRepo(webPath) });
      } else if (instances.length === 0) {
        addReason(reasons, "discovery-mismatch", `changed test is absent from discovery: ${webToRepo(webPath)}`, {
          path: webToRepo(webPath),
        });
      } else {
        changedTestInstances.push(...instances);
      }
    }
  }

  const graphsComplete = candidateGraph.complete && baseGraph.complete && missingBaseEdges.length === 0;
  let conservativeClosure = null;
  if (graphsComplete && changedWebPaths.length > 0) {
    try {
      conservativeClosure = consumers([candidateGraph.graph, baseGraph.graph], changedWebPaths);
    } catch (error) {
      addReason(reasons, "graph-error", error instanceof Error ? error.message : String(error));
    }
  }
  if (conservativeClosure === null && graphsComplete && changedWebPaths.length > 0) {
    addReason(reasons, "graph-error", "reverse dependency traversal returned no complete closure");
  }
  let independentMatches = null;
  if (resolvedCatalog && conservativeClosure !== null) {
    const affected = new Set(conservativeClosure);
    const closureMatches = resolvedCatalog.entries
      .filter((entry) => affected.has(entry.path))
      .map((entry) => entry.identity);
    independentMatches = sortedUnique([...closureMatches, ...changedTestInstances]);
  } else if (resolvedCatalog && conservativeClosure === null && changedWebPaths.length > 0) {
    addReason(reasons, "graph-error", "conservative closure unavailable; retaining full coverage");
  }

  const ambiguousBaseSources = {};
  const ambiguousCandidateSources = {};
  for (const edge of baseGraph.ambiguous) {
    ambiguousBaseSources[edge.source] = readVirtualFile({
      absolute: path.resolve(webRoot, edge.source),
      webRoot,
      overrides: baseOverridesWeb,
      removed: baseRemoved,
    }) ?? "";
  }
  for (const edge of candidateGraph.ambiguous) {
    ambiguousCandidateSources[edge.source] = readVirtualFile({
      absolute: path.resolve(webRoot, edge.source),
      webRoot,
      overrides: cleanCandidateOverrides,
      removed: candidateDiskRemoved,
    }) ?? "";
  }
  let ambiguousImports = [];
  let hostImporter = {
    status: "unassessed",
    reason: "no ambiguous import scan result",
  };
  try {
    const resolutionCache = ts.createModuleResolutionCache(path.resolve(webRoot), (file) => file, candidateGraph.options);
    const resolutionHost = {
      ...ts.sys,
      fileExists(fileName) {
        return virtualFileExists({ absolute: fileName, webRoot, overrides: cleanCandidateOverrides, removed: candidateDiskRemoved });
      },
      readFile(fileName) {
        return readVirtualFile({ absolute: fileName, webRoot, overrides: cleanCandidateOverrides, removed: candidateDiskRemoved });
      },
    };
    ambiguousImports = analyzeAmbiguousImports({
      webRoot,
      ts,
      candidateGraph: { ...candidateGraph, graph: candidateGraph.graph },
      baseGraph: { ...baseGraph, graph: baseGraph.graph },
      candidateSources: ambiguousCandidateSources,
      baseSources: ambiguousBaseSources,
      changedWebPaths,
      catalog: resolvedCatalog,
      options: candidateGraph.options,
      cache: resolutionCache,
      resolutionHost,
      overrides: cleanCandidateOverrides,
      removedPaths: [...candidateDiskRemoved],
    });
    // Attach source text for the boundary analyzer when a source file only had
    // a nonliteral import in one tree.
    const hostEdges = ambiguousImports.filter((edge) => edge.hostImporter);
    if (hostEdges.length === 0) {
      if (candidateGraph.complete && baseGraph.complete) {
        hostImporter = { status: "proven-disjoint", detail: "no ambiguous host.ts dynamic import found" };
      } else {
        hostImporter = { status: "unassessed", detail: "import scan incomplete" };
      }
    } else if (hostEdges.every((edge) => edge.status === "proven-disjoint")) {
      hostImporter = {
        status: "proven-disjoint",
        detail: "all host.ts dynamic import targets are bounded and disjoint",
        edges: hostEdges,
      };
    } else {
      for (const edge of hostEdges) {
        const detail = edge.unboundedReasons.join("; ") || "unbounded computed plugin URL";
        addReason(reasons, "host-importer-unbounded", `unproven computed import in ${edge.source}: ${detail}`, {
          source: edge.source,
          edgeStatus: edge.status,
          affectedProjects: edge.affectedProjects,
          evidence: edge.evidence,
          targets: edge.targets,
          unboundedReasons: edge.unboundedReasons,
        });
      }
      hostImporter = { status: "unbounded", edges: hostEdges };
    }
    for (const edge of ambiguousImports.filter((candidateEdge) => !candidateEdge.hostImporter)) {
      if (edge.status === "proven-disjoint") continue;
      const code = edge.status === "proven-reachable"
        ? "ambiguous-import-reachable"
        : edge.status === "unresolved"
          ? "ambiguous-import-unresolved"
          : "ambiguous-import-unproven";
      addReason(reasons, code, `${edge.source}:${edge.line} ${edge.kind} is ${edge.status}`, {
        source: edge.source,
        line: edge.line,
        edgeStatus: edge.status,
        affectedProjects: edge.affectedProjects,
        targets: edge.targets,
        evidence: edge.evidence,
      });
    }
  } catch (error) {
    hostImporter = { status: "unassessed", detail: error instanceof Error ? error.message : String(error) };
    addReason(reasons, "graph-error", `dynamic import scan failed: ${error instanceof Error ? error.message : String(error)}`);
  }

  if (nativeOutcome.status === "timeout") {
    addReason(reasons, "native-timeout", "native unfiltered related query timed out; retaining full coverage", {
      error: nativeOutcome.error,
    });
  } else if (nativeOutcome.status !== "ok") {
    addReason(reasons, "native-unavailable", `native related query is ${nativeOutcome.status}: ${nativeOutcome.error ?? "unknown error"}`, {
      status: nativeOutcome.status,
      error: nativeOutcome.error,
    });
  }
  if (nativeOutcome.status === "ok" && resolvedCatalog && nativeOutcome.matches.length === resolvedCatalog.count && resolvedCatalog.count > 0) {
    addReason(reasons, "native-full-match", "native query selected the entire discovered catalog");
  }

  let nativeComparison = null;
  if (resolvedCatalog && independentMatches !== null) {
    if (nativeOutcome.status === "ok") {
      const nativeSet = new Set(nativeOutcome.matches);
      const expectedSet = new Set(independentMatches);
      const missing = independentMatches.filter((identity) => !nativeSet.has(identity));
      const unexpected = nativeOutcome.matches.filter((identity) => !expectedSet.has(identity));
      const unrelated = resolvedCatalog.entries
        .map((entry) => entry.identity)
        .filter((identity) => !expectedSet.has(identity));
      nativeComparison = {
        expectedCount: independentMatches.length,
        nativeCount: nativeOutcome.matches.length,
        missingFromNative: missing,
        unexpectedFromNative: unexpected,
        unrelatedControlCount: unrelated.length,
        nativeMatchedUnrelatedControls: nativeOutcome.matches.filter((identity) => unrelated.includes(identity)),
      };
    } else {
      nativeComparison = {
        available: false,
        expectedCount: independentMatches.length,
        nativeCount: null,
        missingFromNative: null,
        unexpectedFromNative: null,
        unrelatedControlCount: resolvedCatalog.entries.filter((entry) => !independentMatches.includes(entry.identity)).length,
        nativeMatchedUnrelatedControls: null,
      };
    }
  }

  const changedOutcome = normalizeNativeOutcome(changed, resolvedCatalog);
  if (changed !== undefined) {
    const expectedPaths = sortedUnique([...changeRepoPaths, ...(candidate?.ignoredDocs ?? [])]
      .map(p => normalizeSlashes(path.resolve(webRoot, "../..", p))));
    if (changed?.status !== "ok" || changedOutcome.status !== "ok" ||
        JSON.stringify(changed.queries?.[0]?.related) !== JSON.stringify(expectedPaths) ||
        canonicalJson(changed.catalog?.entries) !== canonicalJson(resolvedCatalog?.entries)) {
      addReason(reasons, "changed-input-mismatch", "changed paths or discovery could not be verified");
    }
    if (baseCatalog === undefined) addReason(reasons, "project-rules-unknown", "missing base inventory");
    if (!changedOutcome.matches?.length || !nativeOutcome.matches?.length) {
      addReason(reasons, "empty-native-arm", "at least one raw query has no verified matches");
    }
    if (!validPolicy(policy, resolvedCatalog?.entries)) {
      addReason(reasons, "missing-policy", "trusted mandatory identities unavailable for this replay");
    }
  }
  let conservativeMatches = independentMatches;
  if (resolvedCatalog && conservativeMatches !== null) {
    const mandatory = validPolicy(policy, resolvedCatalog.entries) ? policy.mandatory : [];
    conservativeMatches = sortedUnique([
      ...conservativeMatches, ...(nativeOutcome.matches ?? []), ...(changedOutcome.matches ?? []), ...mandatory,
    ]);
  }
  if (resolvedCatalog && conservativeMatches !== null) {
    if (conservativeMatches.length === 0) {
      addReason(reasons, "empty-selection", "no current test instances match the conservative or native proposals");
    } else if (
      resolvedCatalog.count > wideSharedMinModules &&
      conservativeMatches.length >= wideSharedMinModules &&
      conservativeMatches.length / resolvedCatalog.count >= wideSharedRatio
    ) {
      addReason(
        reasons,
        "widely-shared-dependency",
        `conservative union reaches ${conservativeMatches.length}/${resolvedCatalog.count} discovered tests`,
      );
    }
  }
  if (resolvedCatalog && conservativeMatches !== null && reasons.length === 0 && conservativeMatches.length === resolvedCatalog.count) {
    addReason(reasons, "selection-is-full", "conservative union already includes every discovered test");
  }
  if (hostImporter.status === "unbounded") {
    const otherReasons = reasons.filter(reason => reason.code !== "host-importer-unbounded").length;
    hostImporter = {
      ...hostImporter,
      status: otherReasons === 0 ? "sole" : "concurrent",
      detail: otherReasons === 0
        ? "host.ts computed importer is the only fallback cause"
        : `host.ts computed importer overlaps ${otherReasons} other fallback cause(s)`,
    };
  }
  const proposalMode = !resolvedCatalog
    ? "unknown"
    : reasons.length === 0
      ? "narrowed"
      : "full";
  const selected = resolvedCatalog
    ? proposalMode === "full"
      ? resolvedCatalog.entries.map((entry) => entry.identity)
      : conservativeMatches
    : null;
  return finalizeProposalResult({
    webRoot,
    candidate,
    analyzedChangedPaths,
    changesForAnalysis,
    catalog: resolvedCatalog,
    nativeOutcome,
    reasons,
    classificationReasons,
    ambiguousImports,
    hostImporter,
    graph: {
      candidateComplete: candidateGraph.complete,
      baseComplete: baseGraph.complete,
      errors: [...candidateGraph.errors, ...baseGraph.errors],
      unresolved: [...candidateGraph.unresolved, ...baseGraph.unresolved],
      missingBaseEdges,
      unmappedChanges,
      changedEdges,
      elapsedMs: now() - resolutionStarted,
    },
    baseContents,
    candidateOverrides,
    changedMatches: changedOutcome.matches,
    changedTestInstances,
    independentMatches,
    conservativeMatches,
    nativeComparison,
    selected,
    proposalMode,
    elapsed: {
      resolutionMs: now() - resolutionStarted,
      discoveryMs: nativeOutcome.discoveryMs ?? null,
      nativeQueryMs: nativeOutcome.elapsedMs ?? null,
      totalAnalysisMs: (now() - startedAt) + (nativeOutcome.discoveryMs ?? 0) + (nativeOutcome.elapsedMs ?? 0),
    },
    ts,
  });
}

function compareIdentities(expected, actual) {
  if (!expected || !actual) return null;
  const expectedSet = new Set(expected);
  const actualSet = new Set(actual);
  return {
    missing: expected.filter(id => !actualSet.has(id)),
    unexpected: actual.filter(id => !expectedSet.has(id)),
  };
}

function finalizeProposalResult({
  webRoot,
  candidate,
  analyzedChangedPaths,
  changesForAnalysis,
  catalog,
  nativeOutcome,
  reasons,
  classificationReasons,
  ambiguousImports,
  hostImporter,
  graph,
  changedMatches = null,
  changedTestInstances = null,
  independentMatches,
  conservativeMatches,
  nativeComparison,
  selected,
  proposalMode,
  elapsed,
}) {
  const sortedReasons = [...reasons];
  return {
    webRoot: path.resolve(webRoot),
    candidate: {
      verified: candidate?.verified ?? true,
      mode: candidate?.mode ?? "candidate",
      base: candidate?.base ?? null,
      head: candidate?.head ?? null,
      merge: candidate?.merge ?? null,
      tree: candidate?.tree ?? null,
      eventName: candidate?.eventName ?? null,
      draft: candidate?.draft ?? null,
      reasons: candidate?.reasons ?? [],
      pathReasons: candidate?.pathReasons ?? [],
      changes: changesForAnalysis,
      changedPaths: analyzedChangedPaths,
      ignoredDocs: candidate?.ignoredDocs ?? [],
    },
    catalog: {
      ...summarizeCatalog(catalog),
      entries: catalog?.entries ?? null,
    },
    native: {
      status: nativeOutcome.status,
      matches: nativeOutcome.matches,
      elapsedMs: nativeOutcome.elapsedMs,
      discoveryMs: nativeOutcome.discoveryMs,
      peakMemoryBytes: nativeOutcome.peakMemoryBytes,
      error: nativeOutcome.error,
    },
    graph: {
      ...graph,
      complete: Boolean(graph.candidateComplete && graph.baseComplete && graph.missingBaseEdges.length === 0),
    },
    ambiguousImports,
    hostImporter,
    proposal: {
      mode: proposalMode,
      reasons: sortedReasons,
      classificationReasons,
      nativeMatches: nativeOutcome.matches,
      changedMatches,
      changedTestInstances,
      changedComparison: compareIdentities(independentMatches, changedMatches),
      independentMatches,
      conservativeMatches,
      selected,
      fallbackApplied: proposalMode === "full" && conservativeMatches !== null,
      nativeComparison,
      hostImporter,
    },
    elapsed,
    reasons: sortedReasons,
  };
}

function snapshotIdentity(snapshot, expected = {}) {
  const source = snapshot ?? {};
  return {
    sourceSha: expected.sourceSha ?? source.sourceSha ?? null,
    runId: String(expected.runId ?? source.runId ?? ""),
    attempt: String(expected.attempt ?? source.attempt ?? ""),
    snapshotDigest: expected.snapshotDigest ?? source.digest ?? null,
    snapshotRunId: String(expected.snapshotRunId ?? source.runId ?? ""),
    snapshotAttempt: String(expected.snapshotAttempt ?? source.attempt ?? ""),
    compatibilityHash: expected.compatibilityHash ?? source.compatibilityHash ?? null,
    profileProducer: expected.profileProducer !== undefined
      ? expected.profileProducer
      : source.profileProducer ?? null,
    webRoot: expected.webRoot ?? null,
  };
}

export function analyzeShardReports({
  pairs,
  snapshot = null,
  expected = {},
  catalog = null,
  selection = {},
  metadata = {},
  inputErrors = [],
}) {
  const exp = snapshotIdentity(snapshot, expected);
  const rawPairs = Array.isArray(pairs) ? pairs : [];
  const unknowns = [];
  const diagnostics = {
    invalidReports: [],
    duplicateReports: [],
    unmatchedCases: [],
    nativeTimingMismatches: [],
    inventoryDifferences: null,
  };
  const normalizedCatalog = (() => {
    try {
      return normalizeCatalogInput(catalog);
    } catch (error) {
      addUnknown(unknowns, "catalog-invalid", error instanceof Error ? error.message : String(error));
      return null;
    }
  })();
  if (!normalizedCatalog) addUnknown(unknowns, "discovery-unknown", "discovery inventory is unavailable");
  if (!exp.sourceSha) addUnknown(unknowns, "missing-source-identity", "source SHA is unavailable");
  if (!exp.runId) addUnknown(unknowns, "missing-run-identity", "workflow run ID is unavailable");
  if (!exp.attempt) addUnknown(unknowns, "missing-attempt", "workflow attempt is unavailable");
  if (!exp.snapshotDigest || !exp.snapshotRunId || !exp.snapshotAttempt) {
    addUnknown(unknowns, "missing-snapshot-identity", "timing snapshot identity is unavailable");
  }
  if (metadata?.run?.conclusion === "cancelled" || metadata?.conclusion === "cancelled" || metadata?.cancelled === true) {
    addUnknown(unknowns, "cancelled-attempt", "workflow or shard attempt was cancelled");
  }
  if (rawPairs.length !== 2) {
    addUnknown(unknowns, "missing-shard", `expected two shard report pairs, received ${rawPairs.length}`);
  }
  for (const error of inputErrors ?? []) {
    if (typeof error === "string") addUnknown(unknowns, "invalid-artifact-input", error);
    else addUnknown(unknowns, error?.code ?? "invalid-artifact-input", error?.detail ?? String(error));
  }

  const shards = new Map();
  const allAssigned = new Map();
  const allCompleted = new Map();
  const planDigests = new Set();
  const modes = new Set();
  const attempts = new Set();
  const sourceShas = new Set();
  const runIds = new Set();
  let runFailed = false;
  let anyUnhandled = false;

  for (const pair of rawPairs) {
    if (!pair || typeof pair !== "object") {
      diagnostics.invalidReports.push({ reason: "missing shard pair" });
      addUnknown(unknowns, "invalid-shard-report", "missing shard report pair");
      continue;
    }
    const { timing, native } = pair;
    if (!timing || typeof timing !== "object" || Array.isArray(timing)) {
      diagnostics.invalidReports.push({ reason: "missing timing report" });
      addUnknown(unknowns, "invalid-shard-report", "missing timing report");
      continue;
    }
    if (timing.schema !== REPORT_SCHEMA) {
      diagnostics.invalidReports.push({ shard: timing.shard, reason: "timing schema mismatch" });
      addUnknown(unknowns, "invalid-shard-report", `invalid timing report schema for shard ${timing.shard}`);
    }
    if (!Number.isInteger(timing.shard) || timing.shard < 1 || timing.shard > 2) {
      diagnostics.invalidReports.push({ reason: "invalid shard number" });
      addUnknown(unknowns, "invalid-shard", `invalid shard number: ${String(timing.shard)}`);
      continue;
    }
    if (shards.has(timing.shard)) {
      diagnostics.duplicateReports.push({ shard: timing.shard });
      addUnknown(unknowns, "duplicate-shard", `duplicate report for shard ${timing.shard}`);
      continue;
    }
    if (timing.shardCount !== 2) addUnknown(unknowns, "shard-count-mismatch", `shard ${timing.shard} reports ${String(timing.shardCount)} shards`);
    sourceShas.add(timing.sourceSha);
    runIds.add(String(timing.runId));
    attempts.add(String(timing.attempt));
    if (timing.sourceSha !== exp.sourceSha) {
      addUnknown(unknowns, "foreign-source", `shard ${timing.shard} source ${String(timing.sourceSha)} does not match ${String(exp.sourceSha)}`);
    }
    if (String(timing.runId) !== exp.runId) {
      addUnknown(unknowns, "foreign-run", `shard ${timing.shard} run ${String(timing.runId)} does not match ${exp.runId}`);
    }
    if (String(timing.attempt) !== exp.attempt) {
      addUnknown(unknowns, "stale-or-mixed-attempt", `shard ${timing.shard} attempt ${String(timing.attempt)} does not match ${exp.attempt}`);
    }
    if (
      timing.snapshot?.digest !== exp.snapshotDigest ||
      String(timing.snapshot?.runId) !== exp.snapshotRunId ||
      String(timing.snapshot?.attempt) !== exp.snapshotAttempt
    ) {
      addUnknown(unknowns, "snapshot-provenance-mismatch", `shard ${timing.shard} timing snapshot provenance differs`);
    }
    const producer = timing.snapshot?.profileProducer ?? null;
    if (JSON.stringify(producer) !== JSON.stringify(exp.profileProducer ?? null)) {
      addUnknown(unknowns, "snapshot-producer-mismatch", `shard ${timing.shard} snapshot profile producer differs`);
    }
    if (timing.reason === "failed") {
      runFailed = true;
    } else if (timing.reason !== "passed") {
      addUnknown(unknowns, "attempt-not-complete", `shard ${timing.shard} timing reason is ${String(timing.reason)}`);
    }
    if (timing.unhandledErrorCount !== 0) {
      anyUnhandled = true;
      addUnknown(unknowns, "unhandled-errors", `shard ${timing.shard} reported ${String(timing.unhandledErrorCount)} unhandled error(s)`);
    }
    const allocation = timing.allocation;
    if (!allocation || typeof allocation !== "object" || !["profile", "fallback"].includes(allocation.mode)) {
      addUnknown(unknowns, "invalid-allocation-evidence", `shard ${timing.shard} has invalid allocation evidence`);
    } else {
      modes.add(allocation.mode);
      if (!SHA256.test(String(allocation.planDigest))) {
        addUnknown(unknowns, "invalid-allocation-evidence", `shard ${timing.shard} has invalid plan digest`);
      } else {
        planDigests.add(allocation.planDigest);
      }
    }
    const assignedForShard = new Map();
    const assignedByIdentityForShard = new Map();
    if (!Array.isArray(allocation?.assigned)) {
      addUnknown(unknowns, "invalid-allocation-evidence", `shard ${timing.shard} is missing assigned files`);
    } else {
      for (const item of allocation.assigned) {
        const parsed = parseIdentity(item?.identity);
        if (
          !parsed ||
          !SHA256.test(String(item?.contentHash)) ||
          item?.shard !== timing.shard ||
          typeof item.estimateMs !== "number" ||
          !Number.isFinite(item.estimateMs) ||
          item.estimateMs < 0
        ) {
          addUnknown(unknowns, "invalid-allocation-evidence", `shard ${timing.shard} contains an invalid assigned file`);
          continue;
        }
        if (assignedForShard.has(item.identity) || allAssigned.has(item.identity)) {
          addUnknown(unknowns, "duplicate-assignment", `duplicate assigned identity: ${item.identity}`);
          continue;
        }
        assignedForShard.set(item.identity, item);
        assignedByIdentityForShard.set(item.identity, item);
        allAssigned.set(item.identity, { ...item, shard: timing.shard });
      }
    }
    const completedForShard = new Map();
    const completedModules = [];
    if (!Array.isArray(timing.completed)) {
      addUnknown(unknowns, "invalid-completed-evidence", `shard ${timing.shard} is missing completed modules`);
    } else {
      for (const module of timing.completed) {
        if (!parseIdentity(module?.identity) || !SHA256.test(String(module?.contentHash))) {
          addUnknown(unknowns, "invalid-completed-evidence", `shard ${timing.shard} contains an invalid completed module identity`);
          continue;
        }
        if (!["passed", "failed", "skipped"].includes(module.state)) {
          addUnknown(unknowns, "invalid-completed-evidence", `shard ${timing.shard} module ${module.identity} has invalid state ${String(module.state)}`);
          continue;
        }
        if (!Number.isFinite(module.durationMs) || module.durationMs < 0 || !Array.isArray(module.tests)) {
          addUnknown(unknowns, "invalid-completed-evidence", `shard ${timing.shard} module ${module.identity} has invalid diagnostics`);
          continue;
        }
        if (completedForShard.has(module.identity) || allCompleted.has(module.identity)) {
          addUnknown(unknowns, "duplicate-completed", `duplicate completed module: ${module.identity}`);
          continue;
        }
        const tests = [];
        let testsValid = true;
        for (const rawTest of module.tests) {
          const status = normalizeStatus(rawTest?.status);
          const retryCount = rawTest?.retryCount ?? 0;
          const flaky = rawTest?.flaky ?? false;
          if (
            typeof rawTest?.fullName !== "string" ||
            rawTest.fullName.length === 0 ||
            !status ||
            !Number.isInteger(retryCount) ||
            retryCount < 0 ||
            typeof flaky !== "boolean"
          ) {
            testsValid = false;
            break;
          }
          tests.push({ fullName: rawTest.fullName, status, retryCount, flaky });
        }
        if (!testsValid) {
          addUnknown(unknowns, "invalid-completed-evidence", `shard ${timing.shard} module ${module.identity} has invalid test outcomes`);
          continue;
        }
        if (tests.some((testCase) =>
          (testCase.status === "passed" && testCase.retryCount > 0 && testCase.flaky !== true) ||
          (testCase.status === "passed" && testCase.flaky === true && testCase.retryCount === 0))) {
          addUnknown(
            unknowns,
            "inconsistent-recovery-diagnostic",
            `shard ${timing.shard} module ${module.identity} has inconsistent retry/flaky diagnostics`,
          );
        }
        const assigned = assignedForShard.get(module.identity);
        if (!assigned || assigned.contentHash !== module.contentHash) {
          addUnknown(unknowns, "completed-not-assigned", `shard ${timing.shard} completed unassigned module ${module.identity}`);
        }
        const normalizedModule = {
          identity: module.identity,
          project: parseIdentity(module.identity).project,
          path: parseIdentity(module.identity).path,
          shard: timing.shard,
          contentHash: module.contentHash,
          state: module.state,
          durationMs: module.durationMs,
          tests,
        };
        completedForShard.set(module.identity, normalizedModule);
        allCompleted.set(module.identity, normalizedModule);
        completedModules.push(normalizedModule);
      }
      if (assignedForShard.size !== completedForShard.size) {
        addUnknown(unknowns, "incomplete-shard", `shard ${timing.shard} assigned and completed counts differ (${assignedForShard.size} vs ${completedForShard.size})`);
      }
      for (const identity of assignedForShard.keys()) {
        if (!completedForShard.has(identity)) {
          addUnknown(unknowns, "assigned-not-completed", `shard ${timing.shard} did not complete ${identity}`);
        }
      }
    }
    if (!native || typeof native !== "object" || Array.isArray(native) || !Array.isArray(native.testResults)) {
      addUnknown(unknowns, "missing-native-report", `shard ${timing.shard} is missing native Vitest JSON`);
      shards.set(timing.shard, {
        shard: timing.shard,
        timing,
        native: native ?? null,
        assignedForShard,
        completedForShard,
        completedModules,
      });
      continue;
    }
    if (native.success === false || (Number.isFinite(native.numFailedTests) && native.numFailedTests !== 0)) runFailed = true;
    const pathToIdentities = new Map();
    for (const identity of assignedForShard.keys()) {
      const parsed = parseIdentity(identity);
      if (!pathToIdentities.has(parsed.path)) pathToIdentities.set(parsed.path, []);
      pathToIdentities.get(parsed.path).push(identity);
    }
    const matchedNative = new Map();
    for (const result of native.testResults) {
      const relativePath = relativeWebPathFromReport(result?.name, exp.webRoot);
      if (!relativePath) {
        addUnknown(unknowns, "foreign-native-file", `shard ${timing.shard} native report contains a foreign file name`);
        continue;
      }
      const identities = pathToIdentities.get(relativePath) ?? [];
      if (identities.length === 0) {
        addUnknown(unknowns, "unmapped-native-file", `shard ${timing.shard} native file is not assigned: ${relativePath}`);
        continue;
      }
      if (identities.length > 1) {
        addUnknown(unknowns, "ambiguous-native-path", `shard ${timing.shard} maps ${relativePath} to multiple projects`);
        continue;
      }
      const identity = identities[0];
      if (matchedNative.has(identity)) {
        addUnknown(unknowns, "duplicate-native-file", `shard ${timing.shard} native report contains duplicate ${relativePath}`);
        continue;
      }
      if (!["passed", "failed"].includes(result?.status)) {
        addUnknown(unknowns, "invalid-native-report", `shard ${timing.shard} native file ${relativePath} has invalid status`);
        continue;
      }
      if (result.status === "failed") runFailed = true;
      if (!Array.isArray(result.assertionResults)) {
        addUnknown(unknowns, "invalid-native-report", `shard ${timing.shard} native file ${relativePath} has no assertionResults array`);
        continue;
      }
      const assertions = [];
      let assertionsValid = true;
      for (const assertion of result.assertionResults) {
        const status = normalizeStatus(assertion?.status);
        if (typeof assertion?.fullName !== "string" || assertion.fullName.length === 0 || !status) {
          assertionsValid = false;
          break;
        }
        assertions.push({ fullName: assertion.fullName, status });
      }
      if (!assertionsValid) {
        addUnknown(unknowns, "invalid-native-outcome", `shard ${timing.shard} native file ${relativePath} has invalid outcomes`);
        continue;
      }
      if (result.status === "failed" && assertions.length === 0) {
        // A collection failure remains attributable through the module identity.
        matchedNative.set(identity, { result, assertions, collectionFailure: true });
      } else {
        matchedNative.set(identity, { result, assertions, collectionFailure: false });
      }
    }
    if (matchedNative.size !== assignedForShard.size) {
      addUnknown(unknowns, "native-inventory-mismatch", `shard ${timing.shard} native file inventory differs from assignment`);
      diagnostics.inventoryDifferences = {
        shard: timing.shard,
        assigned: assignedForShard.size,
        native: matchedNative.size,
      };
    }
    for (const [identity, completed] of completedForShard) {
      const nativeEntry = matchedNative.get(identity);
      if (!nativeEntry) continue;
      const timingKeys = sortedOutcomeKeys(identity, completed.tests);
      const nativeKeys = nativeEntry.assertions
        .map((assertion) => outcomeKey(identity, assertion.fullName, assertion.status))
        .sort();
      if (JSON.stringify(timingKeys) !== JSON.stringify(nativeKeys)) {
        addUnknown(
          unknowns,
          "native-timing-outcome-mismatch",
          `shard ${timing.shard} native and timing test outcome multisets differ for ${identity}`,
        );
        diagnostics.nativeTimingMismatches.push({
          shard: timing.shard,
          identity,
          timing: timingKeys.length,
          native: nativeKeys.length,
          timingKeys: timingKeys.slice(0, 20),
          nativeKeys: nativeKeys.slice(0, 20),
        });
      }
    }
    shards.set(timing.shard, {
      shard: timing.shard,
      timing,
      native,
      reportDigest: pair.reportDigest ?? null,
      assignedForShard,
      completedForShard,
      completedModules,
      matchedNative,
    });
  }

  if (shards.size !== 2 || !shards.has(1) || !shards.has(2)) {
    if (!unknowns.some((item) => item.code === "missing-shard")) {
      addUnknown(unknowns, "missing-shard", "shard 1 and shard 2 reports are required");
    }
  }
  if (planDigests.size > 1) addUnknown(unknowns, "mixed-allocation-plan", "shards used different allocation plans");
  if (modes.size > 1) addUnknown(unknowns, "mixed-allocation-mode", "shards used different timing modes");
  if (attempts.size > 1) addUnknown(unknowns, "stale-or-mixed-attempt", "shard reports have different workflow attempts");
  if (sourceShas.size > 1) addUnknown(unknowns, "foreign-source", "shard reports have different source revisions");
  if (runIds.size > 1) addUnknown(unknowns, "foreign-run", "shard reports have different workflow runs");

  if (normalizedCatalog) {
    const catalogByIdentity = new Map(normalizedCatalog.entries.map((entry) => [entry.identity, entry]));
    const missingFromCatalog = [];
    const extraInCatalog = [];
    for (const [identity, assigned] of allAssigned) {
      const entry = catalogByIdentity.get(identity);
      if (!entry) {
        extraInCatalog.push(identity);
        addUnknown(unknowns, "unmapped-identity", `report contains identity outside discovery: ${identity}`);
      } else if (entry.contentHash !== assigned.contentHash) {
        addUnknown(unknowns, "content-hash-mismatch", `content hash differs from current discovery for ${identity}`);
      }
    }
    for (const identity of catalogByIdentity.keys()) {
      if (!allAssigned.has(identity)) missingFromCatalog.push(identity);
    }
    if (missingFromCatalog.length > 0 || extraInCatalog.length > 0) {
      diagnostics.inventoryDifferences = {
        ...(diagnostics.inventoryDifferences ?? {}),
        missingFromCatalog: missingFromCatalog.slice(0, 50),
        missingFromCatalogCount: missingFromCatalog.length,
        extraInCatalog: extraInCatalog.slice(0, 50),
        extraInCatalogCount: extraInCatalog.length,
      };
      addUnknown(
        unknowns,
        "catalog-inventory-mismatch",
        `report assignments and discovery differ: ${missingFromCatalog.length} missing, ${extraInCatalog.length} extra`,
      );
    }
  }

  let reconcile = null;
  if (rawPairs.length === 2 && rawPairs.every((pair) => pair?.timing && pair?.native) && !runFailed) {
    try {
      const result = reconcileShardReports(rawPairs, {
        sourceSha: exp.sourceSha,
        runId: exp.runId,
        snapshotDigest: exp.snapshotDigest,
        snapshotRunId: exp.snapshotRunId,
        snapshotAttempt: exp.snapshotAttempt,
        webRoot: exp.webRoot,
      });
      reconcile = { valid: result.valid, failures: result.failures };
      if (!result.valid) {
        for (const failure of result.failures) addUnknown(unknowns, "reconcile-failed", failure);
      }
    } catch (error) {
      reconcile = { valid: false, failures: [error instanceof Error ? error.message : String(error)] };
      addUnknown(unknowns, "reconcile-failed", error instanceof Error ? error.message : String(error));
    }
  }

  const complete = unknowns.length === 0 && shards.size === 2;
  const modules = [...allCompleted.values()].sort((left, right) => left.identity.localeCompare(right.identity));
  const outcomes = [];
  for (const module of modules) {
    for (const testCase of module.tests) {
      outcomes.push({
        identity: module.identity,
        project: module.project,
        path: module.path,
        shard: module.shard,
        fullName: testCase.fullName,
        status: testCase.status,
        retryCount: testCase.retryCount,
        flaky: testCase.flaky,
      });
    }
  }
  const modulesFailedWithoutCases = modules
    .filter((module) => module.state === "failed" && module.tests.length === 0)
    .map((module) => ({
      identity: module.identity,
      project: module.project,
      path: module.path,
      shard: module.shard,
      fullName: null,
      status: "failed",
      kind: "module",
    }));
  const moduleFailures = modules
    .filter((module) => module.state === "failed" && !module.tests.some((testCase) => testCase.status === "failed"))
    .map((module) => ({
      identity: module.identity,
      project: module.project,
      path: module.path,
      shard: module.shard,
      fullName: null,
      status: "failed",
      kind: "module",
      testCount: module.tests.length,
    }));
  const outcomeCounts = Object.fromEntries(
    ["passed", "failed", "skipped", "pending", "todo", "disabled"].map((status) => [status, 0]),
  );
  for (const outcome of outcomes) outcomeCounts[outcome.status] += 1;
  const shardStats = [...shards.values()]
    .sort((left, right) => left.shard - right.shard)
    .map((entry) => ({
      shard: entry.shard,
      reportDigest: entry.reportDigest,
      attempt: String(entry.timing.attempt),
      reason: entry.timing.reason,
      mode: entry.timing.allocation?.mode ?? null,
      planDigest: entry.timing.allocation?.planDigest ?? null,
      assigned: entry.assignedForShard.size,
      completed: entry.completedForShard.size,
      timingTests: entry.completedModules.reduce((total, module) => total + module.tests.length, 0),
      nativeFiles: Array.isArray(entry.native?.testResults) ? entry.native.testResults.length : null,
      nativeAssertions: Array.isArray(entry.native?.testResults)
        ? entry.native.testResults.reduce((total, result) => total + (Array.isArray(result.assertionResults) ? result.assertionResults.length : 0), 0)
        : null,
      unhandledErrorCount: entry.timing.unhandledErrorCount ?? null,
    }));

  const selectionInput = selection ?? {};
  const nativeSelection = selectionInput.native ?? selectionInput.nativeMatches ?? null;
  const conservativeSelection = selectionInput.conservative ?? selectionInput.selected ?? null;
  const compareSelection = (selectedIdentities, kind) => {
    if (!complete || !Array.isArray(selectedIdentities)) {
      return {
        selection: kind,
        available: false,
        evidenceComplete: complete,
        selectedModules: Array.isArray(selectedIdentities) ? new Set(selectedIdentities).size : null,
        observedModules: null,
        observedCases: null,
        excludedCases: null,
        excludedTerminalFailures: null,
        missedFailures: null,
        missedTerminalFailures: null,
        excludedRecoveries: null,
        excludedSkipped: null,
        excludedPasses: null,
        includedRecoveries: null,
      };
    }
    const selected = new Set(selectedIdentities);
    const terminal = [
      ...outcomes
        .filter((outcome) => outcome.status === "failed")
        .map((outcome) => ({ ...outcome, kind: "test" })),
      ...moduleFailures,
    ];
    const excludedTerminalFailures = terminal
      .filter((outcome) => !selected.has(outcome.identity))
      .sort(compareOutcome);
    const excludedRecoveries = outcomes
      .filter((outcome) =>
        !selected.has(outcome.identity) &&
        outcome.status === "passed" &&
        (outcome.retryCount > 0 || outcome.flaky))
      .sort(compareOutcome);
    const excludedSkipped = outcomes
      .filter((outcome) => !selected.has(outcome.identity) && ["skipped", "pending", "todo", "disabled"].includes(outcome.status))
      .sort(compareOutcome);
    const excludedPasses = outcomes
      .filter((outcome) => !selected.has(outcome.identity) && outcome.status === "passed" && !(outcome.retryCount > 0 || outcome.flaky))
      .sort(compareOutcome);
    const observedModules = selectedIdentities.filter((identity) => allCompleted.has(identity)).length;
    return {
      selection: kind,
      available: true,
      evidenceComplete: true,
      selectionExpansion: "observed-after-run",
      identities: [...selected].sort(),
      selectedModules: selected.size,
      observedModules,
      observedCases: outcomes.filter((outcome) => selected.has(outcome.identity)).length,
      excludedCases: outcomes.filter((outcome) => !selected.has(outcome.identity)).length,
      excludedTerminalFailures,
      missedFailures: excludedTerminalFailures,
      missedTerminalFailures: excludedTerminalFailures,
      excludedRecoveries,
      excludedSkipped,
      excludedPasses,
      includedRecoveries: outcomes
        .filter((outcome) => selected.has(outcome.identity) && outcome.status === "passed" && (outcome.retryCount > 0 || outcome.flaky))
        .sort(compareOutcome),
    };
  };
  const changedProposal = compareSelection(selectionInput.changed, "changed");
  const nativeProposal = compareSelection(nativeSelection, "native");
  const conservativeProposal = compareSelection(conservativeSelection, "conservative");
  const completeWithProposals = complete && conservativeProposal.available;
  const catalogIdentities = new Set((normalizedCatalog?.entries ?? []).map((entry) => entry.identity));
  const conservativeSelectionSet = Array.isArray(conservativeSelection) ? new Set(conservativeSelection) : null;
  const conservativeStrictCatalogSubset = Boolean(
    completeWithProposals &&
    normalizedCatalog &&
    conservativeSelectionSet &&
    conservativeSelectionSet.size > 0 &&
    conservativeSelectionSet.size < catalogIdentities.size &&
    [...conservativeSelectionSet].every((identity) => catalogIdentities.has(identity)),
  );
  const missedFailures = completeWithProposals ? conservativeProposal.missedTerminalFailures : null;
  const excludedRecoveryUnion = completeWithProposals
    ? (() => {
        const combined = new Map();
        for (const item of [
          ...(conservativeProposal.excludedRecoveries ?? []),
          ...(changedProposal.excludedRecoveries ?? []),
          ...(nativeProposal.excludedRecoveries ?? []),
        ]) {
          combined.set(
            JSON.stringify([item.identity, item.fullName, item.status, item.retryCount, item.flaky]),
            item,
          );
        }
        return [...combined.values()].sort(compareOutcome);
      })()
    : null;
  const hasExcludedRecovery = Boolean(
    completeWithProposals &&
    ((changedProposal.excludedRecoveries?.length ?? 0) > 0 ||
      (conservativeProposal.excludedRecoveries?.length ?? 0) > 0 ||
      (nativeProposal.excludedRecoveries?.length ?? 0) > 0),
  );
  const verdict = !completeWithProposals
    ? "inconclusive"
    : missedFailures.length > 0
      ? "missed-failure"
      : hasExcludedRecovery
        ? "excluded-recovery"
        : runFailed
          ? "complete-failed"
          : "complete-no-misses";
  return {
    producer: { merge: exp.sourceSha, runId: exp.runId, attempt: exp.attempt, snapshotDigest: exp.snapshotDigest },
    status: complete ? (runFailed ? "complete-failed" : "complete") : "incomplete",
    complete,
    successful: complete && !runFailed,
    runFailed,
    verdict,
    unknownReasons: unknowns,
    unknowns,
    reconcile,
    diagnostics: {
      ...diagnostics,
      anyUnhandledErrors: anyUnhandled,
      attempts: [...attempts],
      planDigests: [...planDigests],
      modes: [...modes],
    },
    partial: !complete,
    counts: {
      shards: shards.size,
      completedModules: modules.length,
      cases: outcomes.length,
      outcomes: outcomeCounts,
      failedModulesWithoutCases: modulesFailedWithoutCases.length,
      moduleFailures: moduleFailures.length,
      retries: outcomes.reduce((total, outcome) => total + outcome.retryCount, 0),
      flakyTests: outcomes.filter((outcome) => outcome.flaky).length,
    },
    shards: shardStats,
    modules,
    outcomes,
    failedModulesWithoutCases: modulesFailedWithoutCases,
    moduleFailures,
    proposals: {
      union: compareSelection(selectionInput.union, "union"),
      changed: changedProposal,
      native: nativeProposal,
      conservative: conservativeProposal,
      expansion: "observed-after-run",
    },
    missedFailures,
    excludedTerminalFailures: completeWithProposals ? conservativeProposal.excludedTerminalFailures : null,
    excludedRecoveries: excludedRecoveryUnion,
    promotionEligible: completeWithProposals && !runFailed && missedFailures.length === 0 &&
      !hasExcludedRecovery && conservativeStrictCatalogSubset &&
      (!("changed" in selectionInput) || (changedProposal.available && changedProposal.missedTerminalFailures.length === 0)) &&
      nativeProposal.available && nativeProposal.missedTerminalFailures.length === 0,
  };
}

function compareOutcome(left, right) {
  return (
    left.identity.localeCompare(right.identity) ||
    String(left.fullName ?? "").localeCompare(String(right.fullName ?? "")) ||
    String(left.status).localeCompare(String(right.status)) ||
    String(left.kind ?? "").localeCompare(String(right.kind ?? ""))
  );
}

function parseTimestamp(value) {
  if (typeof value !== "string" || value.length === 0) return null;
  const parsed = Date.parse(value);
  return Number.isFinite(parsed) ? parsed : null;
}

function secondsBetween(start, end) {
  const startMs = parseTimestamp(start);
  const endMs = parseTimestamp(end);
  if (startMs === null || endMs === null || endMs < startMs) return null;
  return (endMs - startMs) / 1000;
}

export function extractJobEvidence({ run = null, jobs = null, metadata = null } = {}) {
  const jobList = Array.isArray(jobs) ? jobs : Array.isArray(jobs?.jobs) ? jobs.jobs : [];
  const missing = [];
  const identityMismatches = [];
  const reusableCaller = run?.path === ".github/workflows/full-ci.yml" &&
    run.event === "pull_request" && run.repository?.full_name === "kdlbs/kandev";
  const standaloneCaller = run?.path == null || run.path === ".github/workflows/frontend-tests.yml";
  if (reusableCaller) missing.push("admitted frontend producer proof unavailable");
  if (!reusableCaller && !standaloneCaller) missing.push("unrecognized frontend workflow caller");
  if (!jobList.length) missing.push("missing jobs metadata");
  if (!run) {
    missing.push("missing workflow run metadata");
  } else {
    if (run.id === undefined || run.id === null || run.id === "") missing.push("missing workflow run id");
    if (run.run_attempt === undefined || run.run_attempt === null || run.run_attempt === "") {
      missing.push("missing workflow attempt");
    }
    if (!SHA1_OR_SHA256.test(String(run.head_sha ?? ""))) {
      missing.push("missing or invalid workflow head SHA");
    }
    if (run.conclusion !== "success") {
      missing.push(`invalid workflow run conclusion: ${String(run.conclusion)}`);
    }
    if (run.status !== undefined && run.status !== "completed") {
      missing.push(`incomplete workflow run status: ${String(run.status)}`);
    }
  }
  if (run && jobList.length > 0) {
    for (const job of jobList) {
      if (job.run_id && run.id && String(job.run_id) !== String(run.id)) {
        identityMismatches.push(`job ${job.id} run id mismatch`);
      }
      if (job.run_attempt && run.run_attempt && String(job.run_attempt) !== String(run.run_attempt)) {
        identityMismatches.push(`job ${job.id} attempt mismatch`);
      }
      if (job.head_sha && run.head_sha && job.head_sha !== run.head_sha) {
        identityMismatches.push(`job ${job.id} head SHA mismatch`);
      }
    }
  }
  for (const mismatch of identityMismatches) missing.push(mismatch);

  const actualJobs = jobList.map((job) => {
    const executionSeconds = secondsBetween(job.started_at, job.completed_at);
    const queueSeconds = secondsBetween(metadata?.eligibleAt?.[job.id], job.started_at);
    const cacheSteps = (Array.isArray(job.steps) ? job.steps : [])
      .filter((step) => /cache/i.test(String(step.name ?? "")) && step.conclusion !== "skipped")
      .map((step) => ({
        name: step.name ?? null,
        status: step.status ?? null,
        conclusion: step.conclusion ?? null,
        executionSeconds: secondsBetween(step.started_at, step.completed_at),
      }));
    return {
      id: job.id ?? null,
      attempt: job.run_attempt ?? null,
      name: job.name ?? null,
      status: job.status ?? null,
      conclusion: job.conclusion ?? null,
      startedAt: job.started_at ?? null,
      completedAt: job.completed_at ?? null,
      executionSeconds,
      queueSeconds,
      combinedWaitSeconds: queueSeconds === null ? secondsBetween(job.created_at ?? run?.created_at, job.started_at) : null,
      runnerName: job.runner_name ?? null,
      runnerClass: Array.isArray(job.labels) ? job.labels.join(",") : job.runner_group_name ?? null,
      labels: Array.isArray(job.labels) ? job.labels : [],
      cacheSteps,
      htmlUrl: job.html_url ?? null,
    };
  });

  const shards = {};
  for (const shard of [1, 2]) {
    const childName = `Frontend Tests (${shard}/2)`;
    const expectedName = reusableCaller ? `Frontend full suite / ${childName}` : childName;
    const history = (reusableCaller || standaloneCaller) ? jobList.filter(job => job.name === expectedName) : [];
    const latest = Math.max(...history.map(job => Number(job.run_attempt ?? 0)));
    const matches = history.filter(job => Number(job.run_attempt ?? 0) === latest);
    if (matches.length !== 1) {
      missing.push(matches.length === 0 ? `missing frontend tests job for shard ${shard}` : `duplicate frontend tests job for shard ${shard}`);
      shards[shard] = null;
      continue;
    }
    const job = matches[0];
    if (run) {
      for (const [field, expected] of [
        ["run_id", run.id],
        ["run_attempt", run.run_attempt],
        ["head_sha", run.head_sha],
      ]) {
        const value = job[field];
        if (value === undefined || value === null || value === "") {
          missing.push(`frontend shard ${shard} missing ${field}`);
        } else if (expected !== undefined && expected !== null && String(value) !== String(expected)) {
          missing.push(`frontend shard ${shard} job ${field} mismatch`);
        }
      }
    }
    if (job.status !== undefined && job.status !== "completed") {
      missing.push(`frontend shard ${shard} job is not completed: ${String(job.status)}`);
    }
    const jobExecutionSeconds = secondsBetween(job.started_at, job.completed_at);
    const testStep = (Array.isArray(job.steps) ? job.steps : [])
      .find((step) => step.name === "Run tests" || /^Run tests\b/.test(String(step.name ?? "")));
    const testStepSeconds = testStep ? secondsBetween(testStep.started_at, testStep.completed_at) : null;
    if (job.conclusion !== "success") {
      missing.push(`invalid frontend tests job conclusion for shard ${shard}: ${String(job.conclusion)}`);
    }
    if (jobExecutionSeconds === null) missing.push(`missing execution timing for frontend shard ${shard}`);
    if (!testStep) missing.push(`missing Run tests step for frontend shard ${shard}`);
    else {
      if (testStep.conclusion !== "success") {
        missing.push(`invalid Run tests step conclusion for frontend shard ${shard}: ${String(testStep.conclusion)}`);
      }
      if (testStepSeconds === null) missing.push(`missing test-step timing for frontend shard ${shard}`);
    }
    if (jobExecutionSeconds !== null && testStepSeconds !== null && testStepSeconds > jobExecutionSeconds) {
      missing.push(`invalid test-step timing for frontend shard ${shard}`);
    }
    const fixedSetupSeconds = jobExecutionSeconds !== null && testStepSeconds !== null && jobExecutionSeconds >= testStepSeconds
      ? jobExecutionSeconds - testStepSeconds
      : null;
    shards[shard] = {
      jobId: job.id ?? null,
      attempt: job.run_attempt ?? null,
      jobName: job.name ?? null,
      conclusion: job.conclusion ?? null,
      startedAt: job.started_at ?? null,
      completedAt: job.completed_at ?? null,
      runnerName: job.runner_name ?? null,
      runnerClass: Array.isArray(job.labels) ? job.labels.join(",") : job.runner_group_name ?? null,
      labels: Array.isArray(job.labels) ? job.labels : [],
      jobExecutionSeconds,
      testStepName: testStep?.name ?? null,
      testStepConclusion: testStep?.conclusion ?? null,
      testStepSeconds,
      fixedSetupSeconds,
    };
  }
  const shard1 = shards[1];
  const shard2 = shards[2];
  const baselineRunnerSeconds = shard1?.jobExecutionSeconds != null && shard2?.jobExecutionSeconds != null
    ? shard1.jobExecutionSeconds + shard2.jobExecutionSeconds
    : null;
  const baselineTestStepSeconds = shard1?.testStepSeconds != null && shard2?.testStepSeconds != null
    ? shard1.testStepSeconds + shard2.testStepSeconds
    : null;
  const meanFixedSetupSeconds = shard1?.fixedSetupSeconds != null && shard2?.fixedSetupSeconds != null
    ? (shard1.fixedSetupSeconds + shard2.fixedSetupSeconds) / 2
    : null;
  if (baselineRunnerSeconds === null) missing.push("incomplete baseline runner timing");
  if (baselineTestStepSeconds === null) missing.push("incomplete baseline test-step timing");
  if (meanFixedSetupSeconds === null) missing.push("incomplete fixed-setup timing");
  const cacheEvidence = actualJobs.flatMap((job) =>
    job.cacheSteps.map((step) => ({ jobId: job.id, jobName: job.name, ...step })),
  );
  return {
    available: missing.length === 0,
    missing: sortedUnique(missing),
    identityMismatches,
    shards,
    baselineRunnerSeconds,
    baselineTestStepSeconds,
    meanFixedSetupSeconds,
    cacheEvidence,
    actualJobs,
    run: run
      ? {
          id: run.id ?? null,
          attempt: run.run_attempt ?? run.attempt ?? null,
          event: run.event ?? null,
          status: run.status ?? null,
          conclusion: run.conclusion ?? null,
          headSha: run.head_sha ?? null,
          branch: run.head_branch ?? null,
          url: run.html_url ?? metadata?.runUrl ?? null,
          workflowName: run.name ?? null,
          repository: run.repository?.full_name ?? metadata?.repository ?? null,
          createdAt: run.created_at ?? null,
          runStartedAt: run.run_started_at ?? null,
        }
      : null,
  };
}

export function projectCosts({
  proposal,
  evidence = null,
  jobEvidence = null,
  analysisMs = null,
  catalogCount = null,
  reference = null,
} = {}) {
  const missingInputs = [];
  const assumptions = [
    "module diagnostics are relative weights only because workers overlap",
    "one job is modeled only when selected module weight fits one existing shard's average full workload under the same worker budget",
    "runner-time projection scales observed test-step seconds by retained weight per original shard, retains the observed mean fixed setup per modeled job, and adds analysis time once",
    "projection is a local estimate and does not change scheduling or prove faster feedback",
  ];
  const timingComplete = Boolean(evidence?.complete);
  const modules = evidence?.complete && Array.isArray(evidence.modules) ? evidence.modules : [];
  const expectedCount = catalogCount ?? proposal?.catalog?.count ?? null;
  const weightsComplete =
    timingComplete &&
    modules.length > 0 &&
    (expectedCount === null || modules.length === expectedCount) &&
    modules.every((module) => Number.isFinite(module.durationMs) && module.durationMs >= 0);
  if (!timingComplete) missingInputs.push("incomplete baseline timing evidence");
  if (!weightsComplete) missingInputs.push("missing or incomplete module weights");

  const weightByIdentity = new Map();
  const shardByIdentity = new Map();
  const fullWeightByShard = { 1: 0, 2: 0 };
  if (weightsComplete) {
    for (const module of modules) {
      weightByIdentity.set(module.identity, module.durationMs);
      shardByIdentity.set(module.identity, module.shard);
      if (module.shard === 1 || module.shard === 2) fullWeightByShard[module.shard] += module.durationMs;
    }
  }
  const fullTotalWeight = fullWeightByShard[1] + fullWeightByShard[2];
  const proposalMode = proposal?.mode ?? "unknown";
  const selectedIdentities = Array.isArray(proposal?.selected) ? proposal.selected : null;
  const analysisSeconds = Number.isFinite(analysisMs) && analysisMs >= 0 ? analysisMs / 1000 : null;
  if (analysisSeconds === null) missingInputs.push("missing analysis elapsed time");
  const jobTimingUsable = jobEvidence?.available === true;
  if (!jobTimingUsable) {
    for (const item of jobEvidence?.missing ?? ["missing job metadata"]) missingInputs.push(item);
    missingInputs.push("invalid or incomplete job timing evidence");
  }

  let modeledJobs = null;
  let jobReduction = null;
  let selectedWeight = null;
  let retainedWeightByShard = null;
  if (!jobTimingUsable) {
    // Without verified job provenance and conclusions no modeled job or
    // runner-time saving is supportable.
  } else if (proposalMode === "full") {
    modeledJobs = 2;
    jobReduction = 0;
    if (weightsComplete) {
      selectedWeight = fullTotalWeight;
      retainedWeightByShard = { ...fullWeightByShard };
    }
  } else if (proposalMode === "narrowed") {
    if (weightsComplete && selectedIdentities && selectedIdentities.length > 0 && fullTotalWeight > 0) {
      if (selectedIdentities.some((identity) => !weightByIdentity.has(identity))) {
        missingInputs.push("missing weight for a selected module");
      } else {
        selectedWeight = selectedIdentities.reduce((total, identity) => total + weightByIdentity.get(identity), 0);
        const averageFullShardWeight = fullTotalWeight / 2;
        modeledJobs = selectedWeight <= averageFullShardWeight ? 1 : 2;
        jobReduction = 2 - modeledJobs;
        retainedWeightByShard = {
          1: selectedIdentities
            .filter((identity) => shardByIdentity.get(identity) === 1)
            .reduce((total, identity) => total + weightByIdentity.get(identity), 0),
          2: selectedIdentities
            .filter((identity) => shardByIdentity.get(identity) === 2)
            .reduce((total, identity) => total + weightByIdentity.get(identity), 0),
        };
      }
    } else {
      missingInputs.push("cannot model job count without selected module weights");
    }
  } else {
    missingInputs.push("proposal mode or discovery is unknown");
  }

  let modeledTestStepSeconds = null;
  let meanFixedSetupSeconds = jobTimingUsable ? jobEvidence.meanFixedSetupSeconds ?? null : null;
  let baselineRunnerSeconds = jobTimingUsable ? jobEvidence.baselineRunnerSeconds ?? null : null;
  let baselineTestStepSeconds = jobTimingUsable ? jobEvidence.baselineTestStepSeconds ?? null : null;
  if (
    proposalMode === "full" &&
    baselineTestStepSeconds != null &&
    weightsComplete
  ) {
    modeledTestStepSeconds = baselineTestStepSeconds;
  } else if (
    proposalMode === "narrowed" &&
    weightsComplete &&
    retainedWeightByShard &&
    jobEvidence?.shards?.[1]?.testStepSeconds != null &&
    jobEvidence?.shards?.[2]?.testStepSeconds != null &&
    fullWeightByShard[1] > 0 &&
    fullWeightByShard[2] > 0
  ) {
    modeledTestStepSeconds =
      jobEvidence.shards[1].testStepSeconds * (retainedWeightByShard[1] / fullWeightByShard[1]) +
      jobEvidence.shards[2].testStepSeconds * (retainedWeightByShard[2] / fullWeightByShard[2]);
  } else if (proposalMode === "full" && baselineTestStepSeconds == null) {
    missingInputs.push("baseline test-step timing unavailable");
  } else if (proposalMode === "narrowed") {
    missingInputs.push("baseline shard timing or weights unavailable for scaling");
  }

  let modeledRunnerSeconds = null;
  let runnerTimeReductionSeconds = null;
  if (
    modeledJobs !== null &&
    modeledTestStepSeconds !== null &&
    meanFixedSetupSeconds !== null &&
    analysisSeconds !== null
  ) {
    modeledRunnerSeconds = modeledTestStepSeconds + modeledJobs * meanFixedSetupSeconds + analysisSeconds;
    if (baselineRunnerSeconds !== null) {
      runnerTimeReductionSeconds = baselineRunnerSeconds - modeledRunnerSeconds;
    } else {
      missingInputs.push("baseline runner timing unavailable");
    }
  } else if (baselineRunnerSeconds === null) {
    missingInputs.push("modeled or baseline runner time unavailable");
  }
  const uniqueMissing = sortedUnique(missingInputs);
  let meaningfulReduction;
  let statement;
  if (!jobTimingUsable || modeledJobs === null) {
    meaningfulReduction = null;
    statement = `Savings remain unknown: incomplete timing or missing inputs (${uniqueMissing.join("; ") || "unspecified"}).`;
  } else if (proposalMode === "full") {
    meaningfulReduction = false;
    statement = runnerTimeReductionSeconds !== null
      ? `No meaningful reduction: full fallback retains two jobs (${runtimeSigned(runnerTimeReductionSeconds)} s net runner time after analysis).`
      : "No meaningful reduction in jobs: full fallback retains two jobs; runner-time projection is unknown because timing inputs are incomplete.";
  } else if (proposalMode !== "narrowed" || runnerTimeReductionSeconds === null) {
    meaningfulReduction = null;
    statement = `Savings remain unknown: incomplete timing or missing inputs (${uniqueMissing.join("; ") || "unspecified"}).`;
  } else if (runnerTimeReductionSeconds > 0) {
    meaningfulReduction = true;
    statement = `Modeled reduction: ${jobReduction ?? "unknown"} job(s), ${runtimeSigned(runnerTimeReductionSeconds)} s net runner time after ${analysisSeconds.toFixed(1)} s analysis.`;
  } else {
    meaningfulReduction = false;
    statement = `No meaningful reduction: analysis and fixed setup erase modeled savings (${runtimeSigned(runnerTimeReductionSeconds)} s net).`;
  }
  return {
    scaffold: "kandev.affected-vitest-cost-projection/v1",
    reference,
    proposalMode,
    timingComplete,
    analysis: {
      elapsedMs: Number.isFinite(analysisMs) ? analysisMs : null,
      seconds: analysisSeconds,
    },
    baseline: {
      jobs: 2,
      runnerSeconds: baselineRunnerSeconds,
      testStepSeconds: baselineTestStepSeconds,
      meanFixedSetupSeconds,
      fullWeightMs: weightsComplete ? fullWeightByShard : null,
      totalWeightMs: weightsComplete ? fullTotalWeight : null,
    },
    modeled: {
      jobs: modeledJobs,
      reduction: jobReduction,
      selectedWeightMs: selectedWeight,
      retainedWeightByShardMs: retainedWeightByShard,
      testStepSeconds: modeledTestStepSeconds,
      fixedSetupSeconds: modeledJobs !== null && meanFixedSetupSeconds !== null ? modeledJobs * meanFixedSetupSeconds : null,
      analysisSeconds,
      runnerSeconds: modeledRunnerSeconds,
    },
    jobReduction,
    jobsSaved: jobReduction,
    projectedNetMinutes: runnerTimeReductionSeconds === null ? null : runnerTimeReductionSeconds / 60,
    measuredNetMinutes: null,
    runnerTimeReductionSeconds,
    netRunnerSavingsSeconds: runnerTimeReductionSeconds,
    meaningfulReduction,
    statement,
    assumptions,
    missingInputs: uniqueMissing,
    noLiveJobsSaved: true,
  };
}

function runtimeSigned(value) {
  if (value === null || value === undefined) return "unknown";
  const rounded = Math.round(value * 10) / 10;
  return rounded > 0 ? `+${rounded}` : String(rounded);
}

function sampleIsBlocked(sample) {
  if (Array.isArray(sample?.blocked)) return sample.blocked.length > 0;
  return Boolean(sample?.blocked);
}

export function summarizeGroup(samples = []) {
  const denominator = samples.length;
  const reasonCounts = {};
  const reasonOccurrences = {};
  const host = { sole: 0, concurrent: 0, "proven-disjoint": 0, unassessed: 0 };
  const modes = { full: 0, narrowed: 0, unknown: 0 };
  const meaningful = { true: 0, false: 0, unknown: 0 };
  const evidence = { complete: 0, incomplete: 0, unknown: 0, notEvaluated: 0 };
  const missingAssessments = [];
  let inconclusive = 0;
  for (const sample of samples) {
    if (sampleIsBlocked(sample)) {
      modes.unknown += 1;
      inconclusive += 1;
      evidence.unknown += 1;
      host.unassessed += 1;
      meaningful.unknown += 1;
      missingAssessments.push({ id: sample.id ?? "unknown", blocked: sample.blocked });
      continue;
    }
    const mode = sample?.proposal?.mode;
    if (mode === "full") modes.full += 1;
    else if (mode === "narrowed") modes.narrowed += 1;
    else modes.unknown += 1;
    const seenReasons = new Set();
    for (const reason of sample?.proposal?.reasons ?? []) {
      reasonOccurrences[reason.code] = (reasonOccurrences[reason.code] ?? 0) + 1;
      if (!seenReasons.has(reason.code)) {
        seenReasons.add(reason.code);
        reasonCounts[reason.code] = (reasonCounts[reason.code] ?? 0) + 1;
      }
    }
    const hostStatus = sample?.hostImporter?.status ?? sample?.proposal?.hostImporter?.status;
    if (hostStatus && Object.prototype.hasOwnProperty.call(host, hostStatus)) host[hostStatus] += 1;
    else {
      host.unassessed += 1;
      missingAssessments.push({ id: sample.id ?? "unknown", reason: "host importer assessment missing" });
    }
    if (sample?.costs?.meaningfulReduction === true) meaningful.true += 1;
    else if (sample?.costs?.meaningfulReduction === false) meaningful.false += 1;
    else meaningful.unknown += 1;
    const complete = sample?.evidence?.complete;
    const verdict = sample?.evidence?.verdict;
    const hasEvidence = typeof complete === "boolean";
    if (hasEvidence) {
      if (complete === true) evidence.complete += 1;
      else evidence.incomplete += 1;
    } else if (sample?.synthetic) {
      evidence.notEvaluated += 1;
    } else {
      evidence.unknown += 1;
    }
    if (mode === "unknown" || (hasEvidence && (complete !== true || verdict === "inconclusive"))) {
      inconclusive += 1;
    }
  }
  const ratio = (count) => (denominator === 0 ? null : count / denominator);
  let statement;
  if (denominator === 0) statement = "No samples were attempted; evidence is insufficient.";
  else if (modes.unknown > 0) statement = "Incomplete: at least one attempted candidate has unknown inventory or blocked evidence; savings remain unknown until complete replay.";
  else if (modes.narrowed === 0 && meaningful.true === 0) statement = "No meaningful reduction was found: every attempted candidate retained full coverage.";
  else if (meaningful.unknown > 0 && meaningful.true === 0) statement = "Savings remain unknown: projections have incomplete timing inputs.";
  else if (meaningful.true === 0) statement = "No meaningful reduction was found after analysis cost for the attempted candidates.";
  else statement = "Some candidates retained narrower coverage; see per-sample projections before relying on savings.";
  return {
    denominator,
    modes: { ...modes, ratios: { full: ratio(modes.full), narrowed: ratio(modes.narrowed), unknown: ratio(modes.unknown) } },
    inconclusive: { count: inconclusive, denominator, ratio: ratio(inconclusive) },
    evidence: { ...evidence, denominator },
    reasonCounts,
    reasonOccurrences: Object.fromEntries(Object.entries(reasonOccurrences).sort()),
    reasonFrequencies: Object.fromEntries(Object.entries(reasonCounts).sort().map(([code, count]) => [code, count / Math.max(denominator, 1)])),
    hostImporter: { ...host, denominator, ratios: Object.fromEntries(Object.entries(host).map(([key, value]) => [key, ratio(value)])) },
    host: { ...host, denominator },
    meaningfulReduction: { ...meaningful, denominator },
    missingAssessments,
    statement,
  };
}

function readInputJsonFile(file, relativeLabel, errors, { required = true } = {}) {
  if (!existsSync(file)) {
    if (required) errors.push({ code: "missing-input-file", detail: `missing ${relativeLabel}` });
    return { value: null, identity: null };
  }
  try {
    const text = readBoundedText(file, MAX_INPUT_JSON_BYTES);
    const identity = {
      file: relativeLabel,
      bytes: Buffer.byteLength(text),
      sha256: sha256(text),
    };
    return { value: JSON.parse(text), identity };
  } catch (error) {
    errors.push({
      code: "invalid-input-json",
      detail: `${relativeLabel}: ${error instanceof Error ? error.message : String(error)}`,
    });
    return { value: null, identity: null };
  }
}

export function loadShardArtifacts(sampleDir) {
  const inputErrors = [];
  const files = [];
  const allFiles = findFiles(
    sampleDir,
    (_file, name) =>
      /^(?:test-results-[12]|frontend-timing-[12]|frontend-timing-input(?:-[^.]+)?)\.json$/.test(name),
    { maxDepth: 5 },
  );
  const candidates = {
    test: { 1: [], 2: [] },
    timing: { 1: [], 2: [] },
    snapshot: [],
  };
  for (const file of allFiles) {
    const name = path.basename(file);
    if (/^test-results-([12])\.json$/.test(name)) candidates.test[name.match(/([12])/)[1]].push(file);
    else if (/^frontend-timing-([12])\.json$/.test(name)) candidates.timing[name.match(/([12])/)[1]].push(file);
    else if (/^frontend-timing-input/.test(name)) candidates.snapshot.push(file);
  }
  const readRole = (file, role, shard = null) => {
    try {
      const bytes = readBoundedBytes(file);
      const value = JSON.parse(bytes.toString("utf8"));
      const identity = {
        role,
        shard,
        file: normalizeSlashes(path.relative(sampleDir, file)),
        bytes: bytes.length,
        sha256: sha256(bytes),
      };
      files.push(identity);
      return { value, sha256: identity.sha256 };
    } catch (error) {
      inputErrors.push({
        code: "invalid-artifact-json",
        detail: `${normalizeSlashes(path.relative(sampleDir, file))}: ${error instanceof Error ? error.message : String(error)}`,
      });
      return null;
    }
  };
  const timingByShard = {};
  const nativeByShard = {};
  for (const shard of [1, 2]) {
    for (const [collection, role] of [[candidates.timing[shard], "timing"], [candidates.test[shard], "native"]]) {
      if (collection.length === 0) {
        inputErrors.push({ code: "missing-artifact-file", detail: `missing ${role} JSON for shard ${shard}` });
        continue;
      }
      if (collection.length > 1) {
        inputErrors.push({
          code: "duplicate-artifact-file",
          detail: `duplicate ${role} JSON for shard ${shard}: ${collection.length} files`,
        });
      }
      const value = readRole(collection[0], role, shard);
      if (role === "timing") timingByShard[shard] = value;
      else nativeByShard[shard] = value;
    }
  }
  let snapshot = null;
  let snapshotRaw = null;
  if (candidates.snapshot.length === 0) {
    inputErrors.push({ code: "missing-snapshot", detail: "missing frontend timing input snapshot JSON" });
  } else {
    if (candidates.snapshot.length > 1) {
      inputErrors.push({
        code: "duplicate-snapshot",
        detail: `multiple frontend timing input snapshots found: ${candidates.snapshot.length}`,
      });
    }
    const snapshotFile = candidates.snapshot[0];
    try {
      snapshotRaw = readBoundedText(snapshotFile, MAX_DOCUMENT_BYTES);
      const identity = {
        role: "snapshot",
        shard: null,
        file: normalizeSlashes(path.relative(sampleDir, snapshotFile)),
        bytes: Buffer.byteLength(snapshotRaw),
        sha256: sha256(snapshotRaw),
      };
      files.push(identity);
      snapshot = JSON.parse(snapshotRaw);
    } catch (error) {
      inputErrors.push({
        code: "invalid-snapshot-json",
        detail: error instanceof Error ? error.message : String(error),
      });
    }
  }
  const pairs = [1, 2].map((shard) => {
    const timing = timingByShard[shard];
    const native = nativeByShard[shard];
    return {
      timing: timing?.value ?? null,
      native: native?.value ?? null,
      // Receipts hash the two raw file digests in timing, native order.
      reportDigest: timing && native ? sha256(JSON.stringify([timing.sha256, native.sha256])) : null,
    };
  });
  return { pairs, snapshot, snapshotRaw, files, inputErrors };
}

function parseSnapshotInput(snapshotJson, errors) {
  if (!snapshotJson) return null;
  const parsed = parseTimingSnapshot(JSON.stringify(snapshotJson));
  if (!parsed.valid) {
    errors.push({ code: "invalid-snapshot", detail: parsed.reason ?? "snapshot validation failed" });
    return null;
  }
  return parsed.snapshot;
}

export function verifyCheckoutInput({ inputDir, metadata, snapshot }) {
  const blocked = [];
  const details = {
    declared: metadata?.checkoutDir ?? null,
    path: null,
    gitHead: null,
    verified: false,
    lockfileSha256: null,
    declaredLockfileSha256: metadata?.lockfileSha256 ?? null,
    dependencyLockfileSha256: metadata?.dependencyLockfileSha256 ?? null,
    installedLockfileSha256: null,
    nodeModulesRealpath: null,
  };
  if (typeof metadata?.checkoutDir !== "string" || metadata.checkoutDir.length === 0) {
    blocked.push({ code: "missing-checkout-declaration", detail: "metadata lacks checkoutDir" });
    return { blocked, details };
  }
  const checkoutDir = path.resolve(inputDir, metadata.checkoutDir);
  details.path = checkoutDir;
  if (!existsSync(checkoutDir) || !statSync(checkoutDir).isDirectory()) {
    blocked.push({ code: "missing-checkout", detail: `checkout directory unavailable: ${metadata.checkoutDir}` });
    return { blocked, details };
  }
  if (!existsSync(path.join(checkoutDir, ".git"))) {
    blocked.push({
      code: "unverifiable-checkout",
      detail: "checkout has no Git metadata; producer tree cannot be verified",
    });
  } else {
    try {
      details.gitHead = runGit(checkoutDir, ["rev-parse", "HEAD"]).trim();
    } catch (error) {
      blocked.push({ code: "checkout-git-unavailable", detail: error instanceof Error ? error.message : String(error) });
    }
  }
  const declaredSource = metadata.checkoutSourceSha ?? snapshot?.sourceSha ?? null;
  if (details.gitHead && details.gitHead !== snapshot?.sourceSha) {
    blocked.push({
      code: "checkout-source-mismatch",
      detail: `checkout HEAD ${details.gitHead} does not match producer source ${String(snapshot?.sourceSha)}`,
    });
  }
  if (!details.gitHead && (metadata.checkoutSourceSha !== snapshot?.sourceSha)) {
    blocked.push({ code: "unverified-checkout-source", detail: "checkout source cannot be verified against the producer" });
  }
  if (!details.gitHead && !blocked.some((item) => item.code === "unverifiable-checkout")) {
    blocked.push({ code: "unverifiable-checkout", detail: "producer checkout HEAD could not be verified" });
  }
  if (details.gitHead && declaredSource && details.gitHead !== declaredSource) {
    blocked.push({ code: "checkout-declaration-mismatch", detail: "checkout HEAD disagrees with metadata declaration" });
  }
  if (details.gitHead) {
    try {
      const dirty = runGit(checkoutDir, [
        "status",
        "--porcelain",
        "--untracked-files=all",
        "--",
      ]).trim();
      if (dirty) {
        blocked.push({
          code: "dirty-checkout",
          detail: `checkout has uncommitted or untracked relevant files: ${dirty.split("\n").slice(0, 5).join("; ")}`,
        });
      }
    } catch (error) {
      blocked.push({ code: "checkout-status-unavailable", detail: error instanceof Error ? error.message : String(error) });
    }
  }
  const producerConfig = path.join(checkoutDir, "apps", "web", "vitest.config.ts");
  const producerPackage = path.join(checkoutDir, "apps", "web", "package.json");
  if (!existsSync(producerConfig) || !existsSync(producerPackage)) {
    blocked.push({
      code: "missing-producer-source",
      detail: "checkout lacks the web project source or configuration",
    });
  }
  const lockfilePath = path.join(checkoutDir, "apps", "pnpm-lock.yaml");
  if (existsSync(lockfilePath)) {
    details.lockfileSha256 = sha256(readFileSync(lockfilePath));
    if (!metadata.lockfileSha256) {
      blocked.push({ code: "missing-lockfile-digest", detail: "metadata lacks producer lockfile digest" });
    } else if (metadata.lockfileSha256 !== details.lockfileSha256) {
      blocked.push({ code: "checkout-lockfile-mismatch", detail: "checkout lockfile differs from the producer digest" });
    }
    if (
      metadata.dependencyLockfileSha256 &&
      metadata.dependencyLockfileSha256 !== details.lockfileSha256
    ) {
      blocked.push({
        code: "dependency-lockfile-mismatch",
        detail: "installed dependency lockfile digest differs from the checked-out producer lockfile",
      });
    }
  } else {
    blocked.push({ code: "missing-checkout-lockfile", detail: "checkout lacks apps/pnpm-lock.yaml" });
  }
  const nodeModulesPath = path.join(checkoutDir, "apps", "web", "node_modules");
  if (existsSync(nodeModulesPath) && !existsSync(path.join(nodeModulesPath, "vitest"))) {
    blocked.push({
      code: "missing-node-modules",
      detail: "checkout node_modules is empty or lacks the installed Vitest dependency",
    });
  } else if (existsSync(nodeModulesPath)) {
    try {
      const resolved = realpathSync(nodeModulesPath);
      details.nodeModulesRealpath = resolved;
      const installedLockfile = path.resolve(resolved, "../../pnpm-lock.yaml");
      if (existsSync(installedLockfile)) {
        details.installedLockfileSha256 = sha256(readFileSync(installedLockfile));
        if (
          metadata.dependencyLockfileSha256 &&
          details.installedLockfileSha256 !== metadata.dependencyLockfileSha256
        ) {
          blocked.push({
            code: "installed-dependencies-mismatch",
            detail: "node_modules lockfile digest differs from metadata dependency digest",
          });
        }
      }
    } catch (error) {
      blocked.push({ code: "node-modules-unavailable", detail: error instanceof Error ? error.message : String(error) });
    }
  } else {
    blocked.push({ code: "missing-node-modules", detail: "checkout lacks apps/web/node_modules" });
  }
  details.verified = blocked.length === 0;
  return { blocked, details };
}

function verifyMetadataIdentity({ metadata, run, snapshot, shardArtifacts }) {
  const errors = [];
  if (!metadata || typeof metadata !== "object") {
    return [{ code: "missing-metadata", detail: "metadata.json is missing or invalid" }];
  }
  if (!RUN_ID.test(String(metadata.runId ?? "")) || !RUN_ID.test(String(metadata.attempt ?? ""))) {
    errors.push({ code: "invalid-metadata-identity", detail: "metadata runId/attempt is invalid" });
  }
  if (!SHA1_OR_SHA256.test(String(metadata.sourceSha ?? ""))) {
    errors.push({ code: "invalid-metadata-source", detail: "metadata source SHA is invalid" });
  }
  if (!snapshot) {
    errors.push({ code: "missing-snapshot", detail: "validated timing snapshot is unavailable" });
  } else {
    if (metadata.sourceSha !== snapshot.sourceSha) errors.push({ code: "metadata-source-mismatch", detail: "metadata source differs from snapshot" });
    if (String(metadata.runId) !== String(snapshot.runId)) errors.push({ code: "metadata-run-mismatch", detail: "metadata run differs from snapshot" });
    if (String(metadata.attempt) !== String(snapshot.attempt)) errors.push({ code: "metadata-attempt-mismatch", detail: "metadata attempt differs from snapshot" });
  }
  if (run) {
    if (metadata.eventName && metadata.eventName !== run.event) errors.push({ code: "foreign-event", detail: "event mismatch" });
    if (metadata.workflowId && String(metadata.workflowId) !== String(run.workflow_id)) {
      errors.push({ code: "foreign-workflow", detail: "workflow ID mismatch" });
    }
    if (metadata.headSha && metadata.headSha !== run.head_sha) errors.push({ code: "foreign-head", detail: "run head mismatch" });
    if (String(run.id) !== String(metadata.runId)) errors.push({ code: "run-id-mismatch", detail: "run.json does not match metadata runId" });
    if (String(run.run_attempt ?? run.attempt ?? "") !== String(metadata.attempt)) {
      errors.push({ code: "run-attempt-mismatch", detail: "run.json does not match metadata attempt" });
    }
    if (metadata.conclusion && run.conclusion && metadata.conclusion !== run.conclusion) {
      errors.push({ code: "run-conclusion-mismatch", detail: "metadata conclusion differs from run.json" });
    }
    if (metadata.url && run.html_url && metadata.url !== run.html_url) {
      errors.push({ code: "run-url-mismatch", detail: "metadata run URL differs from run.json" });
    }
  }
  // Verify extracted JSON file digests against metadata when recorded.
  const loadedByRelative = new Map((shardArtifacts?.files ?? []).map((file) => [file.file, file]));
  for (const artifact of metadata.artifacts ?? []) {
    if (artifact.digest && typeof artifact.digest === "string" && artifact.digest.startsWith("sha256:") === false) {
      errors.push({ code: "invalid-artifact-digest", detail: `artifact ${artifact.name ?? "unknown"} has invalid digest` });
    }
    for (const expectedFile of artifact.files ?? []) {
      if (!expectedFile?.path || !SHA256.test(String(expectedFile.sha256 ?? ""))) {
        errors.push({ code: "invalid-artifact-file-identity", detail: `artifact ${artifact.name ?? "unknown"} has incomplete file digest` });
        continue;
      }
      const actual = loadedByRelative.get(normalizeSlashes(expectedFile.path));
      if (!actual) {
        errors.push({ code: "missing-artifact-file", detail: `metadata-listed file was not loaded: ${expectedFile.path}` });
      } else if (actual.sha256 !== expectedFile.sha256) {
        errors.push({ code: "artifact-file-digest-mismatch", detail: `digest mismatch for ${expectedFile.path}` });
      }
    }
  }
  return errors;
}

function sampleCandidateEvent({ metadata, eventFile }) {
  if (eventFile) return eventFile;
  return {
    pull_request: {
      base: { sha: metadata.baseSha ?? null },
      head: { sha: metadata.headSha ?? null },
      draft: Boolean(metadata.draft),
    },
  };
}

function buildBaseContentsFromGit({ checkoutDir, base, changes }) {
  const baseContents = {};
  const errors = [];
  for (const change of changes ?? []) {
    if (change.status === "A") continue;
    const repoPath = change.oldPath ?? change.path;
    if (!repoPath) continue;
    try {
      baseContents[repoPath] = runGit(checkoutDir, ["show", `${base}:${repoPath}`]);
    } catch (error) {
      errors.push({ code: "missing-base-content", detail: `${repoPath}: ${error instanceof Error ? error.message : String(error)}` });
    }
  }
  return { baseContents, errors };
}

export async function replayPrSample({
  inputDir,
  entry,
  nativeOptions = {},
  snapshotOptions = {},
  trusted = {},
}) {
  const started = performance.now();
  const sampleDir = path.resolve(inputDir, entry.dir);
  const id = entry.id ?? path.basename(sampleDir);
  const inputErrors = [];
  const metadataRead = readInputJsonFile(path.join(sampleDir, "metadata.json"), "metadata.json", inputErrors);
  const metadata = metadataRead.value;
  const eventRead = readInputJsonFile(path.join(sampleDir, "event.json"), "event.json", inputErrors, { required: false });
  const runRead = readInputJsonFile(path.join(sampleDir, "run.json"), "run.json", inputErrors);
  const jobsRead = readInputJsonFile(path.join(sampleDir, "jobs.json"), "jobs.json", inputErrors);
  const shardArtifacts = loadShardArtifacts(sampleDir);
  const snapshotErrors = [];
  const parsedSnapshot = parseSnapshotInput(shardArtifacts.snapshot, snapshotErrors);
  const identityErrors = [
    ...inputErrors,
    ...snapshotErrors,
    ...verifyMetadataIdentity({ metadata, run: runRead.value, snapshot: parsedSnapshot, shardArtifacts }),
  ];
  const blocked = [...identityErrors];
  if (!eventRead.value && !(metadata?.baseSha && metadata?.headSha)) {
    blocked.push({ code: "missing-event-metadata", detail: "event.json or base/head metadata is required" });
  }
  const checkout = verifyCheckoutInput({ inputDir, metadata, snapshot: parsedSnapshot });
  blocked.push(...checkout.blocked);
  const blockedResult = {
    id,
    kind: entry.kind ?? metadata?.kind ?? "pr",
    title: entry.title ?? metadata?.title ?? null,
    blocked,
    inputErrors: [...identityErrors, ...shardArtifacts.inputErrors],
  };
  if (blocked.length > 0 || !metadata || !parsedSnapshot) {
    return blockedResult;
  }

  const checkoutDir = checkout.details.path;
  const webRoot = path.join(checkoutDir, "apps", "web");
  const mergeSha = parsedSnapshot.sourceSha;
  const eventName = metadata.eventName ?? (metadata.event === "push" ? "push" : "pull_request");
  const event = sampleCandidateEvent({ metadata, eventFile: eventRead.value });
  const candidate = verifyCumulativeCandidate({
    repoRoot: checkoutDir,
    eventName,
    event,
    merge: mergeSha,
    forceFull: Boolean(metadata.forceFull),
  });
  const baseContents = candidate.verified
    ? buildBaseContentsFromGit({ checkoutDir, base: candidate.base, changes: candidate.changes })
    : { baseContents: {}, errors: [] };
  const relatedWebPaths = candidate.verified
    ? sortedUnique(
        candidate.changes
          .filter((change) => change.status !== "D")
          .map((change) => repoToWeb(change.newPath ?? change.path))
          .filter((webPath) => webPath && existsSync(path.join(webRoot, webPath))),
      )
    : [];
  const relatedAbsolute = relatedWebPaths.map((webPath) => path.join(webRoot, webPath));
  const nativeStarted = performance.now();
  const native = await runNativeQuery({
    webRoot,
    related: relatedAbsolute,
    timeoutMs: nativeOptions.timeoutMs,
    maxOldSpaceMb: nativeOptions.maxOldSpaceMb,
  });
  const changed = candidate.verified ? await runNativeQuery({ webRoot, changed: candidate.base,
    timeoutMs: nativeOptions.timeoutMs, maxOldSpaceMb: nativeOptions.maxOldSpaceMb }) : null;
  const nativeProcessMs = performance.now() - nativeStarted;
  const analysis = analyzeCandidate({
    webRoot,
    candidate,
    ...compareProjectTrees(checkoutDir, candidate, native.catalog?.entries),
    policy: trusted.policy,
    baseContents: baseContents.baseContents,
    changed,
    native,
  });
  const evidenceStarted = performance.now();
  const expected = {
    sourceSha: parsedSnapshot.sourceSha,
    runId: parsedSnapshot.runId,
    attempt: parsedSnapshot.attempt,
    snapshotDigest: parsedSnapshot.digest,
    snapshotRunId: parsedSnapshot.runId,
    snapshotAttempt: parsedSnapshot.attempt,
    compatibilityHash: parsedSnapshot.compatibilityHash,
    profileProducer: parsedSnapshot.profileProducer,
    webRoot,
  };
  const compare = conservative => analyzeShardReports({
    pairs: shardArtifacts.pairs,
    snapshot: parsedSnapshot,
    expected,
    catalog: analysis.catalog.entries,
    selection: {
      union: analysis.proposal.conservativeMatches,
      changed: analysis.proposal.changedMatches,
      native: analysis.native.matches,
      conservative,
    },
    metadata: { run: runRead.value, conclusion: metadata.conclusion ?? runRead.value?.conclusion ?? null },
    inputErrors: [...shardArtifacts.inputErrors, ...identityErrors],
  });
  let evidence = compare(analysis.proposal.selected);
  const jobEvidence = extractJobEvidence({ run: runRead.value, jobs: jobsRead.value, metadata });
  const provenance = trusted.provenance;
  const bound = jobEvidence.available && runRead.value?.path === ".github/workflows/frontend-tests.yml" &&
    provenance?.producer?.workflowId === runRead.value?.workflow_id &&
    provenance?.producer?.workflowPath === runRead.value?.path && runRead.value?.event === candidate.eventName &&
    provenance?.producer?.repository === runRead.value?.repository?.full_name && runRead.value?.head_sha === candidate.head &&
    [1, 2].every(shard => provenance?.jobs?.find(job => job.shard === shard)?.jobId === jobEvidence.shards[shard]?.jobId);
  const feasibility = selectionFeasibility({
    provenance: bound ? provenance : null, policy: trusted.policy, manifest: trusted.manifest,
    kind: "pr", verified: candidate.verified, reasons: analysis.reasons, catalog: analysis.catalog.entries, evidence,
    bounded: analysis.graph.complete && analysis.hostImporter.status === "proven-disjoint",
    sources: { changed: analysis.proposal.changedMatches, related: analysis.native.matches,
      independent: analysis.proposal.independentMatches, tests: analysis.proposal.changedTestInstances },
  });
  const evidenceMs = performance.now() - evidenceStarted;
  if (feasibility.decision === "no-go" && analysis.proposal.mode === "narrowed") {
    analysis.proposal.reasons.push({ code: "feasibility-blocked", detail: feasibility.blockers.join(", ") });
    analysis.proposal.mode = "full";
    analysis.proposal.fallbackApplied = true;
    analysis.proposal.selected = analysis.catalog.entries.map(entry => entry.identity);
    evidence = compare(analysis.proposal.selected);
  }
  const totalAnalysisMs = performance.now() - started;
  const costs = projectCosts({
    proposal: analysis.proposal,
    evidence,
    jobEvidence,
    analysisMs: totalAnalysisMs,
    catalogCount: analysis.catalog.count,
    reference: metadata.url ?? runRead.value?.html_url ?? null,
  });
  const allElapsedMs = performance.now() - started;
  return {
    id,
    kind: "pr",
    title: entry.title ?? metadata.title ?? runRead.value?.display_title ?? null,
    blocked: [],
    inputErrors: [...shardArtifacts.inputErrors, ...identityErrors],
    run: {
      url: metadata.url ?? runRead.value?.html_url ?? null,
      runId: metadata.runId,
      attempt: metadata.attempt,
      event: eventName,
      conclusion: metadata.conclusion ?? runRead.value?.conclusion ?? null,
      sourceSha: parsedSnapshot.sourceSha,
      baseSha: candidate.base,
      headSha: candidate.head,
      mergeSha: mergeSha,
      treeSha: candidate.tree,
      draft: Boolean(event?.pull_request?.draft),
      repository: metadata.repository ?? null,
      title: entry.title ?? metadata.title ?? null,
      command: metadata.command ?? null,
    },
    inputs: {
      metadata: metadataRead.identity,
      event: eventRead.identity,
      run: runRead.identity,
      jobs: jobsRead.identity,
      snapshot: {
        file: shardArtifacts.files.find((file) => file.role === "snapshot")?.file ?? null,
        sha256: shardArtifacts.files.find((file) => file.role === "snapshot")?.sha256 ?? null,
        sourceSha: parsedSnapshot.sourceSha,
        runId: parsedSnapshot.runId,
        attempt: parsedSnapshot.attempt,
        digest: parsedSnapshot.digest,
        mode: parsedSnapshot.mode,
        compatibilityHash: parsedSnapshot.compatibilityHash,
        profileProducer: parsedSnapshot.profileProducer,
      },
      files: shardArtifacts.files,
      artifacts: metadata.artifacts ?? [],
      checkout: checkout.details,
    },
    catalog: {
      status: analysis.catalog.status,
      count: analysis.catalog.count,
      byProject: analysis.catalog.byProject,
      identities: analysis.catalog.entries?.map((entry) => ({
        identity: entry.identity,
        contentHash: entry.contentHash,
      })) ?? null,
    },
    changedPaths: candidate.changedPaths,
    candidate: analysis.candidate,
    native: analysis.native,
    changed,
    feasibility,
    graph: analysis.graph,
    ambiguousImports: analysis.ambiguousImports,
    hostImporter: analysis.hostImporter,
    proposal: analysis.proposal,
    evidence,
    jobEvidence,
    costs,
    elapsed: {
      discoveryMs: analysis.elapsed.discoveryMs ?? native.discoveryMs ?? null,
      nativeQueryMs: analysis.elapsed.nativeQueryMs ?? null,
      nativeProcessMs,
      resolutionMs: analysis.elapsed.resolutionMs,
      comparisonMs: evidenceMs,
      totalAnalysisMs,
      allElapsedMs,
      peakMemoryBytes: native.peakMemoryBytes ?? null,
      failedNativeAttempts: native.status === "ok" ? [] : [{ status: native.status, error: native.error, elapsedMs: native.elapsedMs ?? null }],
    },
    implementationNotes: {
      baseContentErrors: baseContents.errors,
    },
  };
}

function constructReferenceCatalogFromReports(pairs) {
  const entries = new Map();
  for (const pair of pairs ?? []) {
    const assigned = pair?.timing?.allocation?.assigned;
    if (!Array.isArray(assigned)) continue;
    for (const item of assigned) {
      const parsed = parseIdentity(item?.identity);
      if (!parsed || !SHA256.test(String(item?.contentHash ?? ""))) continue;
      if (entries.has(item.identity) && entries.get(item.identity).contentHash !== item.contentHash) return null;
      entries.set(item.identity, {
        identity: item.identity,
        project: parsed.project,
        path: parsed.path,
        contentHash: item.contentHash,
      });
    }
  }
  if (entries.size === 0) return null;
  return [...entries.values()].sort((left, right) => left.identity.localeCompare(right.identity));
}

export function loadReferenceSample({ inputDir, entry }) {
  const sampleDir = path.resolve(inputDir, entry.dir);
  const id = entry.id ?? path.basename(sampleDir);
  const inputErrors = [];
  const metadataRead = readInputJsonFile(path.join(sampleDir, "metadata.json"), "metadata.json", inputErrors);
  const runRead = readInputJsonFile(path.join(sampleDir, "run.json"), "run.json", inputErrors);
  const jobsRead = readInputJsonFile(path.join(sampleDir, "jobs.json"), "jobs.json", inputErrors);
  const shardArtifacts = loadShardArtifacts(sampleDir);
  const snapshotErrors = [];
  const parsedSnapshot = parseSnapshotInput(shardArtifacts.snapshot, snapshotErrors);
  const identityErrors = [
    ...inputErrors,
    ...snapshotErrors,
    ...verifyMetadataIdentity({ metadata: metadataRead.value, run: runRead.value, snapshot: parsedSnapshot, shardArtifacts }),
  ];
  const blocked = [...identityErrors, ...shardArtifacts.inputErrors];
  const checkout = verifyCheckoutInput({ inputDir, metadata: metadataRead.value, snapshot: parsedSnapshot });
  blocked.push(...checkout.blocked);
  if (blocked.length > 0 || !metadataRead.value || !parsedSnapshot) {
    return { id, kind: "reference", blocked, inputErrors: [...identityErrors, ...shardArtifacts.inputErrors] };
  }
  const catalogEntries = constructReferenceCatalogFromReports(shardArtifacts.pairs);
  if (!catalogEntries) {
    blocked.push({ code: "reference-catalog-unavailable", detail: "reference assigned identities are unavailable" });
    return { id, kind: "reference", blocked, inputErrors: [...identityErrors, ...shardArtifacts.inputErrors] };
  }
  const expected = {
    sourceSha: parsedSnapshot.sourceSha,
    runId: parsedSnapshot.runId,
    attempt: parsedSnapshot.attempt,
    snapshotDigest: parsedSnapshot.digest,
    snapshotRunId: parsedSnapshot.runId,
    snapshotAttempt: parsedSnapshot.attempt,
    compatibilityHash: parsedSnapshot.compatibilityHash,
    profileProducer: parsedSnapshot.profileProducer,
    webRoot: path.join(checkout.details.path, "apps", "web"),
  };
  const evidence = analyzeShardReports({
    pairs: shardArtifacts.pairs,
    snapshot: parsedSnapshot,
    expected,
    catalog: catalogEntries,
    selection: {
      native: null,
      conservative: catalogEntries.map((entry) => entry.identity),
    },
    metadata: { run: runRead.value, conclusion: metadataRead.value.conclusion ?? runRead.value?.conclusion ?? null },
    inputErrors: [...shardArtifacts.inputErrors, ...identityErrors],
  });
  const jobEvidence = extractJobEvidence({ run: runRead.value, jobs: jobsRead.value, metadata: metadataRead.value });
  return {
    id,
    kind: "reference",
    blocked: [],
    inputErrors: [...shardArtifacts.inputErrors, ...identityErrors],
    metadata: metadataRead.value,
    run: {
      url: metadataRead.value.url ?? runRead.value?.html_url ?? null,
      runId: metadataRead.value.runId,
      attempt: metadataRead.value.attempt,
      event: metadataRead.value.eventName ?? metadataRead.value.event ?? runRead.value?.event ?? null,
      conclusion: metadataRead.value.conclusion ?? runRead.value?.conclusion ?? null,
      sourceSha: parsedSnapshot.sourceSha,
      headSha: metadataRead.value.headSha ?? runRead.value?.head_sha ?? null,
      draft: Boolean(metadataRead.value.draft),
      repository: metadataRead.value.repository ?? null,
    },
    checkoutDir: checkout.details.path,
    checkout: checkout.details,
    snapshot: {
      digest: parsedSnapshot.digest,
      sourceSha: parsedSnapshot.sourceSha,
      runId: parsedSnapshot.runId,
      attempt: parsedSnapshot.attempt,
      mode: parsedSnapshot.mode,
      compatibilityHash: parsedSnapshot.compatibilityHash,
      profileProducer: parsedSnapshot.profileProducer,
    },
    catalog: {
      status: "known",
      count: catalogEntries.length,
      entries: catalogEntries,
    },
    evidence,
    jobEvidence,
    inputs: {
      metadata: metadataRead.identity,
      run: runRead.identity,
      jobs: jobsRead.identity,
      files: shardArtifacts.files,
      artifacts: metadataRead.value.artifacts ?? [],
    },
  };
}

const CONTROL_EDITS = [
  {
    id: "branch-scorer",
    webPath: "lib/utils/branch-filter.ts",
    edit(source) {
      if (!source.includes("const SCORE_LEAF_EXACT = 0.95;")) {
        throw new Error("branch-filter.ts did not contain the expected SCORE_LEAF_EXACT constant");
      }
      return source.replace("const SCORE_LEAF_EXACT = 0.95;", "const SCORE_LEAF_EXACT = 0.94;");
    },
  },
  {
    id: "ansi-utility",
    webPath: "lib/utils/ansi.ts",
    edit(source) {
      return `${source}\n// A4 control edit: ansi utility\n`;
    },
  },
  {
    id: "branch-filter-test",
    webPath: "lib/utils/branch-filter.test.ts",
    edit(source) {
      return `${source}\n// A4 control edit: branch-filter test\n`;
    },
  },
  {
    id: "shared-setup",
    webPath: "vitest.setup.ts",
    edit(source) {
      return `${source}\n// A4 control edit: shared setup\n`;
    },
  },
  {
    id: "config",
    webPath: "vitest.config.ts",
    edit(source) {
      return `${source}\n// A4 control edit: vitest config\n`;
    },
  },
];

function makeControlsWorkspace({ reference, inputDir }) {
  const source = reference?.checkoutDir;
  if (!source || !existsSync(source)) throw new Error("a verified reference checkout is required for controls");
  const temp = mkdtempSync(path.join(os.tmpdir(), "kandev-affected-vitest-controls-"));
  try {
    chmodSync(temp, 0o700);
  } catch {
    // Best effort.
  }
  const apps = path.join(temp, "apps");
  mkdirSync(apps, { recursive: true });
  const exclude = new Set(["node_modules", ".git", "dist", ".vite", ".cache"]);
  cpSync(path.join(source, "apps", "web"), path.join(apps, "web"), {
    recursive: true,
    filter(current) {
      const base = path.basename(current);
      return !exclude.has(base) && !/^test-results-[12]\.json$/.test(base) && !/^frontend-timing-[12]\.json$/.test(base);
    },
  });
  for (const file of ["package.json", "tsconfig.json", "pnpm-workspace.yaml", "pnpm-lock.yaml"]) {
    const sourceFile = path.join(source, "apps", file);
    if (existsSync(sourceFile)) cpSync(sourceFile, path.join(apps, file));
  }
  const helper = path.join(source, ".github", "scripts", "frontend-timings.mjs");
  if (existsSync(helper)) {
    mkdirSync(path.join(temp, ".github", "scripts"), { recursive: true });
    cpSync(helper, path.join(temp, ".github", "scripts", "frontend-timings.mjs"));
  }
  for (const dir of ["packages", "backend"]) {
    const sourceDir = path.join(source, "apps", dir);
    if (existsSync(sourceDir)) symlinkSync(realpathSync(sourceDir), path.join(apps, dir), "dir");
  }
  for (const rel of ["node_modules", path.join("web", "node_modules")]) {
    const sourceDir = path.join(source, "apps", rel);
    if (existsSync(sourceDir)) {
      const link = path.join(apps, rel);
      mkdirSync(path.dirname(link), { recursive: true });
      symlinkSync(realpathSync(sourceDir), link, "dir");
    }
  }
  return temp;
}

export async function runControls({ inputDir, reference, nativeOptions = {} }) {
  const workspace = makeControlsWorkspace({ reference, inputDir });
  const webRoot = path.join(workspace, "apps", "web");
  const hostPath = path.join(webRoot, "lib", "plugins", "host.ts");
  const hostBaseHash = sha256(readFileSync(hostPath));
  const results = [];
  try {
    for (const control of CONTROL_EDITS) {
      const repoPath = `apps/web/${control.webPath}`;
      const file = path.join(webRoot, control.webPath);
      const original = readFileSync(file, "utf8");
      const edited = control.edit(original);
      if (edited === original) throw new Error(`control edit did not change ${repoPath}`);
      writeFileSync(file, edited);
      try {
        const hostCandidateHash = sha256(readFileSync(hostPath));
        const change = {
          path: repoPath,
          oldPath: repoPath,
          newPath: repoPath,
          status: "M",
          oldMode: "100644",
          newMode: "100644",
          oldSha: null,
          newSha: null,
        };
        const candidate = {
          verified: true,
          mode: "candidate",
          base: null,
          head: null,
          merge: null,
          tree: null,
          eventName: "synthetic-control",
          draft: null,
          reasons: [],
          pathReasons: [],
          changes: [change],
          changedPaths: [repoPath],
          ignoredDocs: [],
        };
        const nativeStarted = performance.now();
        const native = await runNativeQuery({
          webRoot,
          related: [file],
          timeoutMs: nativeOptions.timeoutMs,
          maxOldSpaceMb: nativeOptions.maxOldSpaceMb,
        });
        const nativeProcessMs = performance.now() - nativeStarted;
        const analysis = analyzeCandidate({
          webRoot,
          candidate,
          baseContents: { [repoPath]: original },
          native,
        });
        const analysisMs = nativeProcessMs + analysis.elapsed.resolutionMs;
        const costs = projectCosts({
          proposal: analysis.proposal,
          evidence: reference?.evidence ?? null,
          jobEvidence: reference?.jobEvidence ?? null,
          analysisMs,
          catalogCount: analysis.catalog.count,
          reference: reference?.id ?? null,
        });
        results.push({
          id: `control:${control.id}`,
          kind: "control",
          synthetic: true,
          title: `Synthetic control edit: ${control.webPath}`,
          blocked: [],
          changedPaths: [repoPath],
          candidate: analysis.candidate,
          changedFiles: [
            {
              path: repoPath,
              baseSha256: sha256(original),
              candidateSha256: sha256(edited),
              edit: control.id === "branch-scorer" ? "SCORE_LEAF_EXACT 0.95 -> 0.94" : "single appended control comment",
            },
          ],
          hostImporterHashes: {
            path: "apps/web/lib/plugins/host.ts",
            baseSha256: hostBaseHash,
            candidateSha256: hostCandidateHash,
            unchanged: hostBaseHash === hostCandidateHash,
          },
          catalog: {
            status: analysis.catalog.status,
            count: analysis.catalog.count,
            byProject: analysis.catalog.byProject,
          },
          native: analysis.native,
          graph: analysis.graph,
          ambiguousImports: analysis.ambiguousImports,
          hostImporter: analysis.hostImporter,
          proposal: analysis.proposal,
          costs,
          baselineReference: reference?.id ?? null,
          evidence: {
            evaluated: false,
            note: "Synthetic control is not a live execution; projections use the labeled reference baseline timing.",
          },
          elapsed: {
            discoveryMs: analysis.elapsed.discoveryMs ?? native.discoveryMs ?? null,
            nativeQueryMs: analysis.elapsed.nativeQueryMs ?? null,
            nativeProcessMs,
            resolutionMs: analysis.elapsed.resolutionMs,
            totalAnalysisMs: analysisMs,
            peakMemoryBytes: native.peakMemoryBytes ?? null,
            failedNativeAttempts: native.status === "ok" ? [] : [{ status: native.status, error: native.error, elapsedMs: native.elapsedMs ?? null }],
          },
        });
      } finally {
        writeFileSync(file, original);
      }
    }
  } finally {
    rmSync(workspace, { recursive: true, force: true });
  }
  return results;
}

function discoverReplayEntries(inputDir) {
  const manifestPath = path.join(inputDir, "manifest.json");
  if (existsSync(manifestPath)) {
    const manifest = readBoundedJson(manifestPath, { maxBytes: MAX_INPUT_JSON_BYTES });
    if (!Array.isArray(manifest.samples)) throw new Error("manifest.json must contain a samples array");
    return manifest.samples.map((sample) => ({
      id: sample.id,
      kind: sample.kind,
      title: sample.title,
      dir: sample.dir ?? sample.id,
    }));
  }
  if (existsSync(path.join(inputDir, "metadata.json"))) {
    const metadata = readBoundedJson(path.join(inputDir, "metadata.json"), { maxBytes: MAX_INPUT_JSON_BYTES });
    return [{
      id: metadata.id ?? path.basename(inputDir),
      kind: metadata.kind ?? "pr",
      title: metadata.title ?? null,
      dir: ".",
    }];
  }
  const entries = [];
  for (const entry of readdirSync(inputDir, { withFileTypes: true })) {
    if (!entry.isDirectory()) continue;
    const directory = path.join(inputDir, entry.name);
    if (!existsSync(path.join(directory, "metadata.json"))) continue;
    let kind = "pr";
    let id = entry.name;
    let title = null;
    try {
      const metadata = readBoundedJson(path.join(directory, "metadata.json"), { maxBytes: MAX_INPUT_JSON_BYTES });
      kind = metadata.kind ?? "pr";
      id = metadata.id ?? entry.name;
      title = metadata.title ?? null;
    } catch {
      // The replay will report the invalid metadata as blocked.
    }
    entries.push({ id, kind, title, dir: entry.name });
  }
  return entries.sort((left, right) => String(left.id).localeCompare(String(right.id)));
}

export async function runReplayCli(argv = process.argv.slice(2), options = {}) {
  const args = parseCliArguments(argv);
  if (args.help) {
    return {
      help: [
        "Usage: node .github/scripts/affected-vitest.mjs --input DIR --output FILE [--controls]",
        "Reads only bounded JSON replay inputs; never executes downloaded scripts.",
        "Diagnostic only. A feasibility go requires independently verified inputs from a trusted caller.",
      ].join("\n"),
      exitCode: 0,
    };
  }
  const inputDir = path.resolve(args.values.get("input") ?? "");
  if (!args.values.get("input") || !existsSync(inputDir)) throw new Error("--input must name an existing replay directory");
  const outputPath = path.resolve(args.values.get("output") ?? path.join(inputDir, "comparison.json"));
  const entries = discoverReplayEntries(inputDir);
  const nativeOptions = {
    timeoutMs: args.values.has("timeout-ms") ? Number(args.values.get("timeout-ms")) : HTTP_TIMEOUT_MS,
    maxOldSpaceMb: args.values.has("max-old-space-mb")
      ? Number(args.values.get("max-old-space-mb"))
      : DEFAULT_MAX_OLD_SPACE_MB,
  };
  const referenceEntries = entries.filter((entry) => entry.kind === "reference");
  const prEntries = entries.filter((entry) => entry.kind === "pr" || (!entry.kind && entry.kind !== "reference"));
  const references = referenceEntries.map((entry) => loadReferenceSample({ inputDir, entry }));
  const prSamples = [];
  for (const entry of prEntries) {
    prSamples.push(await replayPrSample({ inputDir, entry, nativeOptions }));
  }
  let controlSamples = [];
  if (args.flags.has("controls")) {
    const reference = references.find((candidate) => !sampleIsBlocked(candidate)) ?? null;
    if (!reference) {
      controlSamples = CONTROL_EDITS.map((control) => ({
        id: `control:${control.id}`,
        kind: "control",
        synthetic: true,
        blocked: [{ code: "missing-reference", detail: "a verified reference sample is required for synthetic controls" }],
      }));
    } else {
      controlSamples = await runControls({ inputDir, reference, nativeOptions });
    }
  }
  const output = {
    schema: SCHEMA,
    generatedAt: new Date().toISOString(),
    command: `node .github/scripts/affected-vitest.mjs ${argv.join(" ")}`,
    inputDirectory: inputDir,
    groups: {
      controls: args.flags.has("controls") ? summarizeGroup(controlSamples) : null,
      realPrs: summarizeGroup(prSamples),
    },
    references: references.map((reference) => ({
      id: reference.id,
      kind: "reference",
      blocked: reference.blocked ?? [],
      run: reference.run ?? null,
      snapshot: reference.snapshot ?? null,
      catalog: reference.catalog
        ? { status: reference.catalog.status, count: reference.catalog.count }
        : null,
      evidence: reference.evidence
        ? {
            status: reference.evidence.status,
            complete: reference.evidence.complete,
            verdict: reference.evidence.verdict,
            counts: reference.evidence.counts,
            unknowns: reference.evidence.unknowns,
            shards: reference.evidence.shards,
          }
        : null,
      jobEvidence: reference.jobEvidence ?? null,
      inputs: reference.inputs ?? null,
    })),
    samples: prSamples.map(sanitizeSampleForOutput),
    controls: controlSamples.map(sanitizeSampleForOutput),
  };
  if (options.write !== false) writeJsonAtomic(outputPath, output);
  return { exitCode: 0, output, outputPath };
}

function sanitizeSampleForOutput(sample) {
  if (sample.blocked && sample.blocked.length > 0 && !sample.proposal) {
    return {
      id: sample.id ?? "unknown",
      kind: sample.kind ?? "pr",
      title: sample.title ?? null,
      blocked: sample.blocked,
      inputErrors: sample.inputErrors ?? sample.blocked,
    };
  }
  return sample;
}

function parseCliArguments(argv) {
  const values = new Map();
  const flags = new Set();
  for (let index = 0; index < argv.length; index += 1) {
    const token = argv[index];
    if (token === "--help" || token === "-h") return { values, flags: new Set(["help"]), help: true };
    if (token === "--controls") {
      flags.add("controls");
      continue;
    }
    if (!token.startsWith("--")) throw new Error(`Unexpected argument: ${token}`);
    const key = token.slice(2);
    const value = argv[index + 1];
    if (value === undefined || value.startsWith("--")) throw new Error(`Missing value for ${token}`);
    values.set(key, value);
    index += 1;
  }
  return { values, flags, help: false };
}

// This is an offline decision. Only the trusted caller can supply policy,
// producer verification and an independently reconciled execution manifest.
export function selectionFeasibility({ kind, verified, bounded, provenance, reasons, catalog, evidence,
  policy, manifest, sources }) {
  const blockers = new Set((reasons ?? []).map(reason => reason.code));
  if (!Array.isArray(reasons)) blockers.add("missing-reasons");
  if (kind !== "pr" || verified !== true) blockers.add("unverified-pr");
  if (bounded !== true) blockers.add("unbounded-dependencies");
  if (!verifiedProducers(provenance, evidence)) blockers.add("unverified-producers");
  if (!evidence?.complete || !evidence.promotionEligible) blockers.add("incomplete-or-unsafe-comparison");
  let inventory = [];
  try {
    inventory = normalizeCatalogInput(catalog)?.entries ?? [];
  } catch {
    blockers.add("invalid-catalog");
  }
  const ids = inventory.map(entry => entry.identity);
  const known = new Set(ids);
  if (!ids.length || evidence?.modules?.length !== ids.length ||
      inventory.some((entry, i) => entry.identity !== evidence.modules[i].identity ||
        entry.contentHash !== evidence.modules[i].contentHash)) blockers.add("inventory-mismatch");
  const required = policy?.mandatory;
  if (!validPolicy(policy, inventory)) blockers.add("missing-policy");
  const retained = new Map();
  for (const [source, matches] of Object.entries({ ...sources, mandatory: required })) {
    if (!Array.isArray(matches) || new Set(matches).size !== matches.length) {
      blockers.add("invalid-source");
      continue;
    }
    for (const id of matches) {
      if (!known.has(id)) blockers.add("unknown-identity");
      if (!retained.has(id)) retained.set(id, []);
      retained.get(id).push(source);
    }
  }
  for (const source of ["changed", "related", "independent"]) {
    if (!sources?.[source]?.length) blockers.add("missing-source");
  }
  const selected = [...retained.keys()].sort();
  const excluded = ids.filter(id => !retained.has(id));
  for (const [arm, expected] of [["changed", sources?.changed], ["native", sources?.related], ["conservative", selected]]) {
    const actual = evidence?.proposals?.[arm];
    if (!actual?.available || !Array.isArray(expected) || canonicalJson([...expected].sort()) !== canonicalJson(actual.identities)) {
      blockers.add("comparison-mismatch");
    }
  }
  if (!selected.length || !excluded.length) blockers.add("no-strict-subset");
  if (!Array.isArray(manifest) || JSON.stringify([...manifest].sort()) !== JSON.stringify(selected)) {
    blockers.add("unverified-manifest");
  }
  return {
    decision: blockers.size ? "no-go" : "go", blockers: [...blockers],
    catalogDigest: sha256(JSON.stringify(inventory)), policyDigest: policy ? sha256(JSON.stringify(policy)) : null,
    selected, excluded, retainedBy: Object.fromEntries(retained), measuredSavingsMinutes: null,
  };
}

// Reconstruct only the reviewed project rules. Never evaluate a candidate's
// selector to decide whether a missing test was intentionally excluded.
export function compareProjectTrees(repoRoot, candidate, catalog) {
  const unknown = { baseCatalog: null, verifiedExclusions: [] };
  if (!candidate.verified || !catalog || !Array.isArray(candidate.changedPaths) ||
      !candidate.changedPaths.every(safeGitPath)) return unknown;
  const trustedWeb = fileURLToPath(new URL("../../apps/web/", import.meta.url));
  const read = (rev, file) => runGit(repoRoot, ["show", rev + ":apps/web/" + file]);
  try {
    const inventories = [];
    for (const rev of [candidate.base, candidate.merge]) {
      for (const file of ["scripts/vitest-project-selection.ts", "vitest.config.ts"]) {
        if (read(rev, file) !== readFileSync(path.join(trustedWeb, file), "utf8")) return unknown;
      }
      const reviewed = JSON.parse(read(rev, "scripts/vitest-reviewed-projects.json"));
      const node = new Set(reviewed.node);
      const browser = new Set(reviewed.browser);
      const locales = new Set(reviewed["browser-locales"]);
      const raw = runGit(repoRoot, ["ls-tree", "-r", "-z", "--name-only", rev, "--", "apps/web"], { encoding: "buffer" });
      const decoded = raw.toString("utf8");
      if (!raw.equals(Buffer.from(decoded, "utf8"))) return unknown;
      const files = decoded.split("\0");
      if (files.pop() !== "" || files.some(repoPath => !safeGitPath(repoPath))) return unknown;
      const entries = [];
      for (const repoPath of files) {
        const file = repoToWeb(repoPath);
        if (!file || !TEST_FILE.test(file) || /^e2e\/(?:.*\.spec\.ts$|fixtures\/|pages\/)/.test(file) ||
            file === "scripts/debug-start-production.test.mjs") continue;
        if (!safeRelativePath(file) || node.has(file) && browser.has(file)) return unknown;
        const project = node.has(file) ? "node" : browser.has(file) ? "browser"
          : locales.has(file) ? "browser-locales" : "browser-english";
        entries.push({ identity: project + ":" + file, path: file });
      }
      inventories.push(entries);
    }
    const ids = entries => entries.map(entry => JSON.stringify([entry.identity, entry.path])).sort();
    if (canonicalJson(ids(inventories[1])) !== canonicalJson(ids(catalog))) return unknown;
    const verifiedExclusions = candidate.changedPaths.map(repoToWeb).filter(p => /^e2e\/.*\.spec\.ts$/.test(p));
    return { baseCatalog: inventories[0], verifiedExclusions };
  } catch {
    return unknown;
  }
}

function validPolicy(policy, entries) {
  return policy?.version === 1 && Array.isArray(policy.mandatory) && policy.mandatory.length > 0 &&
    new Set(policy.mandatory).size === policy.mandatory.length &&
    policy.mandatory.every(id => entries?.some(entry => entry.identity === id));
}

function verifiedProducers(provenance, evidence) {
  const { producer, jobs, artifacts } = provenance ?? {};
  if (producer?.event !== "pull_request" || producer.repository !== "kdlbs/kandev" ||
      !Number.isSafeInteger(producer.workflowId) || producer.workflowId <= 0 ||
      producer.workflowPath !== ".github/workflows/frontend-tests.yml" ||
      !Array.isArray(jobs) || !Array.isArray(artifacts) || jobs.length !== 2 || artifacts.length !== 2 ||
      !Array.isArray(evidence?.shards) || evidence.shards.length !== 2 ||
      !evidence?.producer || !Object.entries(evidence.producer).every(([key, value]) => producer[key] === value)) return false;
  if (jobs[0]?.jobId === jobs[1]?.jobId || jobs[0]?.digest === jobs[1]?.digest) return false;
  return [1, 2].every(shard => {
    const job = jobs.find(item => item?.shard === shard);
    const artifact = artifacts.find(item => item?.shard === shard);
    const report = evidence.shards.find(item => item?.shard === shard);
    return job && Number.isSafeInteger(job.jobId) && job.jobId > 0 &&
      typeof job.digest === "string" && SHA256.test(job.digest) && job.digest === report?.reportDigest &&
      Object.entries(producer).every(([key, value]) => job[key] === value) &&
      canonicalJson(artifact) === canonicalJson(job);
  });
}

const __filename = fileURLToPath(import.meta.url);
if (process.argv[1] && path.resolve(process.argv[1]) === __filename) {
  if (process.argv[2] === "--native-worker") {
    runNativeWorker(process.argv[3], process.argv[4]).catch((error) => {
      process.stderr.write(`${error instanceof Error ? error.stack ?? error.message : String(error)}\n`);
      process.exitCode = 1;
    });
  } else {
    runReplayCli()
      .then((result) => {
        if (result.help) {
          process.stdout.write(`${result.help}\n`);
        } else {
          process.stdout.write(`${JSON.stringify({
            output: result.outputPath,
            groups: result.output.groups,
          })}\n`);
        }
      })
      .catch((error) => {
        process.stderr.write(`${error instanceof Error ? error.message : String(error)}\n`);
        process.exitCode = 1;
      });
  }
}
