#!/usr/bin/env node
import { execFileSync, spawn, spawnSync } from "node:child_process";
import { once } from "node:events";
import { createHash, randomUUID } from "node:crypto";
import {
  existsSync,
  copyFileSync,
  realpathSync,
  mkdirSync,
  mkdtempSync,
  readdirSync,
  readFileSync,
  statSync,
  renameSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { homedir } from "node:os";
import { createRequire } from "node:module";
import { join, sep, delimiter, basename, dirname } from "node:path";
import { fileURLToPath } from "node:url";
import { setTimeout as sleep } from "node:timers/promises";
import { withContentionRecovery } from "./kdev-verification.mjs";
import { controlRoot, legacyRunsRoot, runsRoot } from "./task-artifacts.mjs";

const root = fileURLToPath(new URL("../", import.meta.url));
const key = createHash("sha256").update(root).digest("hex").slice(0, 16);
const windows = process.platform === "win32";
const args = process.argv.slice(2);
const index = args.indexOf("--instance");
const name = index < 0 ? "default" : args.splice(index, 2)[1];
// Inside a task, control state and the isolated home live in the task folder,
// so archive or delete reclaims them with the task.
const dir = join(controlRoot(), name === "default" ? key : key + "-" + name);
const localEnvironment = Object.freeze({
  proof_kind: "local_simulated",
  simulated_provider: true,
  hosted: false,
  physical_device: false,
});
const read = (name) => readFileSync(join(dir, name), "utf8").trim();

function executableAvailable(command) {
  const extensions = windows
    ? (process.env.PATHEXT ?? ".EXE;.CMD;.BAT;.COM").split(";")
    : [""];
  for (const folder of (process.env.PATH ?? "").split(delimiter)) {
    if (!folder) continue;
    for (const extension of extensions) {
      try {
        const path = join(folder, command + extension);
        const stat = statSync(path);
        if (stat.isFile() && (windows || (stat.mode & 0o111) !== 0)) return true;
      } catch {}
    }
  }
  return false;
}

function capabilities() {
  let chromium = false;
  try {
    const { chromium: browser } = createRequire(join(root, "apps/web/package.json"))(
      "@playwright/test",
    );
    chromium = existsSync(browser.executablePath());
  } catch {}
  return {
    platform: process.platform,
    instance: name,
    browser: "chromium",
    shell: windows ? "powershell" : "bash",
    recipes: ["basic", "active-session", "multi-workspace"],
    tools: Object.fromEntries(
      ["go", "node", "pnpm", "python3"].map((tool) => [tool, executableAvailable(tool)]),
    ),
    browsers: { playwright_chromium: chromium },
    environment: localEnvironment,
    proof_environment: "local_simulated",
    simulated_provider: true,
  };
}

export function owned(pid, owner) {
  if (!Number.isSafeInteger(pid) || pid <= 1 || !owner) return false;
  try {
    if (process.platform === "darwin")
      return execFileSync("ps", ["eww", "-p", String(pid), "-o", "command="], {
        encoding: "utf8",
      })
        .split(/\s+/)
        .includes("KDEV_CONTROL_OWNER=" + owner);
    return readFileSync("/proc/" + pid + "/environ", "utf8")
      .split("\0")
      .includes("KDEV_CONTROL_OWNER=" + owner);
  } catch (error) {
    if (error.code === "ENOENT" || error.status === 1) return false;
    throw error;
  }
}

export function ready(workspaces, agents) {
  return (
    workspaces.some((w) => w.id) &&
    agents.some(
      (a) => a.name === "mock-agent" && a.profiles?.some((p) => p.enabled),
    )
  );
}

// Homes are created directly inside this instance's folder. Older instances
// started before that used /tmp, and stay stoppable.
function isolatedHome(home) {
  const legacy = /^\/tmp\/kandev-iso-\d+-\w{6}$/.test(home);
  return (
    legacy ||
    (dirname(home) === dir && /^kandev-iso-\d+-\w{6}$/.test(basename(home)))
  );
}

function instance() {
  const [home, backend, web, pidfile, logs] = read("instance").split(/\r?\n/);
  if (
    (windows
      ? dirname(home) !== homedir() ||
        !/^\.kandev-test-\d+-[a-f0-9]{8}$/.test(basename(home)) ||
        basename(pidfile) !== "kandev-dev-isolated-" + backend + ".pid"
      : !isolatedHome(home)) ||
    ![backend, web].every((p) => /^\d+$/.test(p))
  )
    throw Error("Invalid isolated instance metadata");
  return {
    home,
    pidfile,
    logs,
    backend: (windows ? "http://127.0.0.1:" : "http://localhost:") + backend,
    web: windows ? "http://127.0.0.1:" + backend : "http://localhost:" + web,
  };
}

function verifyOwner(stopping = false) {
  const { home, pidfile } = instance();
  if (
    readFileSync(join(home, ".control-owner"), "utf8").trim() !== read("owner")
  )
    throw Error("Ownership mismatch");
  if (windows) {
    execFileSync(
      "powershell.exe",
      [
        "-NoProfile",
        "-NonInteractive",
        "-Command",
        String.raw`
    $ErrorActionPreference='Stop'
    $base=$env:CONTROL_PID -replace '\.pid$',''
    foreach ($suffix in @('backend','web')) {
      $file=if ($suffix -eq 'backend') {$env:CONTROL_PID} else {"$base.web.pid"}
      $process=Get-CimInstance Win32_Process -Filter "ProcessId = $(Get-Content -LiteralPath $file)"
      if (!$process -and $env:CONTROL_STOPPING -eq 'true') {continue}
      if (!$process -or $process.CreationDate.ToUniversalTime().Ticks.ToString() -ne (Get-Content -LiteralPath "$base.$suffix.started")) {exit 1}
    }`,
      ],
      {
        env: {
          ...process.env,
          CONTROL_PID: pidfile,
          CONTROL_STOPPING: String(stopping),
        },
        timeout: 10000,
      },
    );
    return;
  }
  for (const file of ["backend.pid", "web.pid"])
    if (!owned(Number(read(file)), read("owner")))
      throw Error("Missing isolated " + file);
}

function alive(pid) {
  try {
    process.kill(pid, 0);
    return true;
  } catch (error) {
    return error.code !== "ESRCH";
  }
}

// Inconclusive reads count as running, so a live instance is never reclaimed.
function ownerRunning(owner, proc = "/proc") {
  const marker = "KDEV_CONTROL_OWNER=" + owner;
  if (process.platform === "darwin") {
    try {
      return execFileSync("ps", ["eww", "-A", "-o", "command="], {
        encoding: "utf8",
        maxBuffer: 64 * 1024 * 1024,
      })
        .split(/\s+/)
        .includes(marker);
    } catch {
      return true;
    }
  }
  const uid = process.getuid();
  return readdirSync(proc)
    .filter((entry) => /^\d+$/.test(entry))
    .some((entry) => {
      try {
        // Another user's process cannot be an instance started by this user.
        if (statSync(proc + "/" + entry).uid !== uid) return false;
        return readFileSync(proc + "/" + entry + "/environ", "utf8")
          .split("\0")
          .includes(marker);
      } catch (error) {
        return error.code !== "ENOENT";
      }
    });
}

// An interrupted instance has lost its starter and every process it launched.
export function abandoned(folder = dir, proc = "/proc") {
  const file = (name) => join(folder, name);
  if (windows || !existsSync(file("starter.pid")) || !existsSync(file("owner")))
    return false;
  if (alive(Number(readFileSync(file("starter.pid"), "utf8")))) return false;
  return !ownerRunning(readFileSync(file("owner"), "utf8").trim(), proc);
}

async function stop() {
  if (!existsSync(dir)) return { stopped: false };
  if (existsSync(join(dir, "browser.ready"))) await browserCommand(["close"]);
  if (windows && existsSync(join(dir, "instance"))) {
    verifyOwner(true);
    execFileSync(
      "powershell.exe",
      [
        "-NoProfile",
        "-File",
        join(root, "scripts/kandev-kill.ps1"),
        "-Pidfile",
        instance().pidfile,
        "-Yes",
      ],
      { timeout: 60000 },
    );
  }
  for (const name of ["web.pid", "backend.pid"]) {
    if (!existsSync(join(dir, name))) continue;
    const pid = Number(read(name));
    const owner = read("owner");
    if (!owned(pid, owner)) {
      if (existsSync(join(dir, "instance")) && existsSync("/proc/" + pid))
        throw Error("Refusing to stop unrelated process");
      continue;
    }
    process.kill(-pid, "SIGTERM");
    for (
      let i = 0;
      i < 100 &&
      (windows || process.platform === "darwin"
        ? owned(pid, owner)
        : existsSync("/proc/" + pid));
      i++
    )
      await sleep(100);
    if (owned(pid, owner)) throw Error("Shutdown timed out for " + name);
  }
  if (existsSync(join(dir, "instance"))) {
    const { home } = instance();
    if (existsSync(home)) {
      if (
        readFileSync(join(home, ".control-owner"), "utf8").trim() !==
        read("owner")
      )
        throw Error("Refusing to remove an unowned data directory");
      rmSync(home, { recursive: true });
    }
  }
  rmSync(dir, { recursive: true });
  return { stopped: true };
}

async function doctor(seed = false, signal) {
  const { backend, web } = instance();
  verifyOwner();
  const get = async (url) => {
    const res = await fetch(url, {
      signal: AbortSignal.timeout(5000),
      redirect: "error",
    });
    if (!res.ok) throw Error(url + " returned " + res.status);
    return res;
  };
  const api = async (path) => (await get(backend + "/api/v1/" + path)).json();
  const [{ workspaces }, { agents }, page] = await Promise.all([
    api("workspaces"),
    api("agents"),
    get(web),
  ]);
  if (!ready(workspaces, agents) || !(await page.text()).includes("<html"))
    throw Error(
      "Expected workspace, mock-agent and web shell. Check isolated startup.",
    );
  if (seed) {
    const repo = join(instance().home, "verification");
    const git = (...args) =>
      execFileSync("git", args, {
        cwd: repo,
        env: {
          PATH: process.env.PATH,
          HOME: windows ? instance().home : join(instance().home, "home"),
          GIT_CONFIG_NOSYSTEM: "1",
          GIT_AUTHOR_NAME: "Fixture",
          GIT_COMMITTER_NAME: "Fixture",
          GIT_AUTHOR_EMAIL: "fixture@example.invalid",
          GIT_COMMITTER_EMAIL: "fixture@example.invalid",
        },
      });
    mkdirSync(repo);
    git("init", "-q", "-b", "main");
    git("commit", "-q", "--allow-empty", "-m", "Initial fixture");
    const res = await fetch(
      backend +
        "/api/v1/workspaces/" +
        encodeURIComponent(workspaces[0].id) +
        "/repositories",
      {
        method: "POST",
        redirect: "error",
        signal: AbortSignal.timeout(10000),
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          name: "Verification",
          source_type: "local",
          local_path: repo,
          default_branch: "main",
        }),
      },
    );
    if (!res.ok) throw Error("Fixture repository failed: " + res.status);
    const repository = await res.json();
    const profile = agents
      .find((a) => a.name === "mock-agent")
      .profiles.find((p) => p.enabled);
    const settings = await fetch(backend + "/api/v1/user/settings", {
      method: "PATCH",
      headers: { "content-type": "application/json" },
      redirect: "error",
      signal: AbortSignal.timeout(10000),
      body: JSON.stringify({
        agent_generated_task_titles: false,
        task_create_last_used: {
          repository_id: repository.id,
          branch: "main",
          agent_profile_id: profile.id,
        },
      }),
    });
    if (!settings.ok) throw Error("Fixture preferences failed");
  }
  const { chromium } = createRequire(join(root, "apps/web/package.json"))(
    "@playwright/test",
  );
  signal?.throwIfAborted();
  const browser = await chromium.launch({
    handleSIGINT: false,
    handleSIGTERM: false,
  });
  const close = () => browser.close();
  signal?.addEventListener("abort", close);
  try {
    signal?.throwIfAborted();
    const tab = await browser.newPage();
    await tab.addInitScript(() =>
      localStorage.setItem("kandev.onboarding.completed", "true"),
    );
    const active = new Set();
    tab.on("websocket", (socket) => {
      if (new URL(socket.url()).pathname !== "/ws") return;
      socket.on("framereceived", () => active.add(socket));
      socket.on("close", () => active.delete(socket));
    });
    await tab.goto(web, { timeout: 60000 });
    await tab
      .getByTestId("create-task-button")
      .first()
      .click({ trial: true, timeout: 20000 });
    for (let i = 0; i < 50 && !active.size; i++) await sleep(100);
    if (!active.size) throw Error("No live workspace socket received data");
    return {
      ...capabilities(),
      workspace: workspaces[0].id,
      sockets: active.size,
      mock: true,
      ready: true,
      backend,
      web,
      workspaces: workspaces.length,
    };
  } finally {
    signal?.removeEventListener("abort", close);
    await browser.close();
  }
}

function runDirectory() {
  const parent = runsRoot();
  mkdirSync(parent, { recursive: true, mode: 0o700 });
  return mkdtempSync(join(parent, "run-"));
}

function saveStartupFailure(stage, error) {
  const output = runDirectory();
  const diagnostics = { stage, reason: diagnostic(error), services: {} };
  if (existsSync(join(dir, "instance"))) {
    const { home } = instance();
    for (const service of ["backend", "web"]) {
      const log = join(home, service + ".log");
      if (!existsSync(log)) continue;
      const lines = readFileSync(log, "utf8").split("\n");
      diagnostics.services[service] = {
        errors: lines.filter((line) => /error|failed|fatal/i.test(line)).length,
        portBusy: lines.some((line) =>
          /EADDRINUSE|address already in use/i.test(line),
        ),
        missingExecutable: lines.some((line) =>
          /ENOENT|command not found/i.test(line),
        ),
      };
    }
  }
  const path = join(output, "startup.json");
  writeFileSync(path, JSON.stringify(diagnostics, null, 2) + "\n");
  return path;
}

async function start(flag) {
  if (
    flag &&
    (!/^KANDEV_FEATURES_[A-Z0-9_]+=(true|false)$/.test(flag) ||
      !readFileSync(join(root, "profiles.yaml"), "utf8").includes(
        "  " + flag.split("=")[0] + ":",
      ))
  )
    throw Error("Expected registered KANDEV_FEATURES_NAME=true|false");
  if (abandoned()) await stop();
  mkdirSync(join(dir, ".."), { recursive: true, mode: 0o700 });
  mkdirSync(dir, { mode: 0o700 });
  const owner = randomUUID();
  writeFileSync(join(dir, "owner"), owner);
  writeFileSync(join(dir, "starter.pid"), String(process.pid));
  const abort = new AbortController();
  let stage = "launcher";
  let launcher;
  const interrupt = (signal) => {
    process.exitCode = signal === "SIGINT" ? 130 : 143;
    abort.abort(Error("Isolated startup interrupted by " + signal));
    if (windows && launcher) writeFileSync(join(dir, "cancel"), "stop");
    else launcher?.kill("SIGTERM");
  };
  const timeout = setTimeout(() => interrupt("SIGTERM"), 300000);
  process.on("SIGINT", interrupt);
  process.on("SIGTERM", interrupt);
  try {
    launcher = spawn(
      windows ? "powershell.exe" : "scripts/dev-isolated",
      windows
        ? ["-NoProfile", "-File", "scripts/dev-isolated.ps1", "-Web"]
        : ["--web"],
      {
        cwd: root,
        detached: true,
        env: {
          ...process.env,
          PATH: join(root, "apps/backend/bin") + delimiter + process.env.PATH,
          KDEV_CONTROL_DIR: dir,
          KDEV_CONTROL_FLAG: flag ?? "KANDEV_FEATURES_OFFICE=false",
          KDEV_CONTROL_OWNER: owner,
        },
        stdio: ["ignore", "ignore", "inherit"],
      },
    );
    const [status] = await once(launcher, "exit");
    clearTimeout(timeout);
    launcher = undefined;
    abort.signal.throwIfAborted();
    if (status !== 0) throw Error("Isolated startup failed");
    stage = "readiness";
    const result = await doctor(true, abort.signal);
    abort.signal.throwIfAborted();
    return result;
  } catch (error) {
    const cause = abort.signal.reason ?? error;
    if (!abort.signal.aborted) {
      try {
        cause.message += ". Diagnostics: " + saveStartupFailure(stage, error);
      } catch (failure) {
        cause.message += ". Diagnostics unavailable: " + failure.message;
      }
    }
    try {
      await stop();
    } catch (cleanup) {
      throw Error(cause.message + ". Cleanup failed: " + cleanup.message);
    }
    throw cause;
  } finally {
    clearTimeout(timeout);
    process.off("SIGINT", interrupt);
    process.off("SIGTERM", interrupt);
  }
}

const journeys = [
  {
    project: "chromium",
    files: [
      "tests/task/create-task.spec.ts",
      "tests/chat/composer-focus-after-send.spec.ts",
      "tests/session/pause-resume-recovery.spec.ts",
      "tests/session/durable-reattachment.spec.ts",
    ],
    pattern:
      "start agent: creates task|keeps the composer focused|pausing a running turn lets|Cancel parks queued|reconciles an actual updates-stream loss",
  },
  {
    project: "mobile-chrome",
    files: [
      "tests/session/mobile-pause-resume-recovery.spec.ts",
      "tests/task/mobile-creation-auto-focus.spec.ts",
      "tests/chat/mobile-composer-focus-after-send.spec.ts",
      "tests/session/mobile-repeated-native-resume.spec.ts",
    ],
    pattern:
      "Cancel persists Auto-run OFF|keeps mobile creation|sends with the keyboard open|resolves matching duplicate fences",
  },
];

export function validateMap(markdown, base) {
  for (const [, path] of markdown.matchAll(/\]\(([^)]+)\)/g)) {
    if (!existsSync(join(base, path)))
      throw Error("Broken journey link: " + path);
  }
  for (const { files } of journeys)
    for (const file of files) {
      if (!markdown.includes("/" + file + ")"))
        throw Error("Missing mapped journey: " + file);
    }
}

// Only retain recognized diagnostics. Actual values, selectors and stack
// traces may include private messages or environment data.
function diagnostic(error) {
  const message = error?.message ?? "";
  for (const reason of [
    "No live workspace socket received data",
    "Expected workspace, mock-agent and web shell",
    "Isolated startup failed",
    "Missing isolated process",
    "Fixture repository failed",
  ]) {
    if (message.startsWith(reason)) return reason;
  }
  const matcher = message.match(
    /\b(toBeVisible|toBeHidden|toBeEnabled|toBeFocused|toHaveText|toContainText|toHaveCount|toHaveURL|toHaveAttribute|toEqual|toBe)\b/,
  )?.[1];
  if (matcher) return "Assertion failed: " + matcher;
  if (/timeout|timed out/i.test(message)) return "Playwright timeout";
  if (/ECONNREFUSED|ERR_CONNECTION_REFUSED/.test(message))
    return "Connection refused";
  if (/browserType.launch|executable doesn't exist/i.test(message))
    return "Browser launch failed";
  if (/strict mode violation/i.test(message))
    return "Selector matched multiple elements";
  return "Playwright error (unrecognized detail withheld)";
}

function capturesForAttempt(attachments, storage) {
  const links = [];
  if (!storage) return links;
  for (const item of attachments ?? []) {
    const extension =
      item.name === "screenshot" && item.contentType === "image/png"
        ? ".png"
        : item.name === "video" && item.contentType === "video/webm"
          ? ".webm"
          : null;
    if (!extension || !item.path) continue;
    if (!existsSync(item.path)) continue;
    const source = realpathSync(item.path);
    if (
      !source.startsWith(realpathSync(storage.captures) + sep) ||
      !source.endsWith(extension)
    )
      continue;
    const name = randomUUID() + extension;
    copyFileSync(source, join(storage.output, name));
    links.push(name);
  }
  return links;
}

export function summarize(report, files, storage) {
  const attempts = [];
  function collect(suite) {
    for (const spec of suite.specs ?? []) {
      const file = files.find(
        (f) =>
          spec.file === f ||
          spec.file === f.slice(6) ||
          spec.file.endsWith("/" + f),
      );
      if (!file) continue;
      for (const test of spec.tests) {
        const statuses = test.results.map((r) => r.status);
        const failures = [],
          evidence = [];
        for (const [index, result] of test.results.entries()) {
          const artifacts = capturesForAttempt(result.attachments, storage);
          evidence.push({
            attempt: index + 1,
            status: result.status,
            durationMs: result.duration,
            missing: [
              ...(!artifacts.some((file) => file.endsWith(".png"))
                ? ["screenshot"]
                : []),
              ...(!artifacts.some((file) => file.endsWith(".webm"))
                ? ["video"]
                : []),
            ],
            media: artifacts.map((name) => ({
              name,
              sha256: createHash("sha256")
                .update(readFileSync(join(storage.output, name)))
                .digest("hex"),
            })),
            artifacts,
          });
          if (result.status === "passed") continue;
          failures.push({
            attempt: index + 1,
            reason: diagnostic(result.error ?? result.errors?.[0]),
            artifacts,
          });
        }
        const recovery = /pause|repeated/.test(file);
        const creation = /creat/.test(file);
        const criterion =
          "AC-PLATFORM-VERIFICATION-WORKFLOWS-005." + (recovery ? "2" : "1");
        const expected = recovery
          ? "resume without replay"
          : creation
            ? "one persisted task"
            : "ordered conversation without duplicates";
        attempts.push({
          file,
          line: spec.line,
          criterion,
          expected,
          statuses,
          failures,
          evidence,
        });
      }
    }
    for (const child of suite.suites ?? []) collect(child);
  }
  collect(report);
  const missing = files.filter((f) => !attempts.some((a) => a.file === f));
  const ok =
    !missing.length &&
    !report.errors?.length &&
    attempts.every(
      (a) =>
        a.statuses.length === 1 &&
        a.statuses[0] === "passed" &&
        (!storage || a.evidence.every((e) => !e.missing.length)),
    );
  return {
    ok,
    attempts,
    missing,
    errors: (report.errors ?? []).map(diagnostic),
  };
}

async function smoke(buildFlag = "") {
  const map = join(root, ".agents/skills/control-kandev/references/features");
  validateMap(readFileSync(join(map, "README.md"), "utf8"), map);
  const output = runDirectory();
  const git = (...args) =>
    execFileSync("git", args, { cwd: root, encoding: "utf8" }).trim();
  const summary = {
    version: 1,
    platform: process.platform,
    created: new Date().toISOString(),
    environment: localEnvironment,
    proof_environment: "local_simulated",
    simulated_provider: true,
    review: { simplicity: "unverified", visual: "unverified" },
    revision: git("rev-parse", "HEAD"),
    dirty: !!git("status", "--porcelain"),
    projects: [],
    output,
  };
  for (const { project, files, pattern } of journeys) {
    const raw = join(output, "playwright.json");
    const captures = join(output, project);
    const args = ["e2e:run", "--host", "--project", project];
    if (buildFlag) args.push(buildFlag);
    else if (summary.projects.length) args.push("--no-build");
    args.push(
      ...files,
      "--",
      "--grep",
      pattern,
      "--reporter=list,json",
      "--output",
      captures,
    );
    let run;
    let recovery = { attempts: 0, retries: 0, firstFailure: null };
    try {
      // The managed smoke runner creates and tears down a disposable instance.
      const recovered = await withContentionRecovery(
        async () => {
          rmSync(raw, { force: true });
          rmSync(captures, { recursive: true, force: true });
          // A retry must never clear another workflow's checkout-wide PR assets.
          const env = { ...process.env };
          delete env.CAPTURE_PR_ASSETS;
          run = spawnSync("pnpm", args, {
            cwd: join(root, "apps/web"),
            encoding: "utf8",
            maxBuffer: 16 * 1024 * 1024,
            stdio: ["ignore", "pipe", "pipe"],
            env: {
              ...env,
              KDEV_PILOT_MEDIA: "1",
              PLAYWRIGHT_JSON_OUTPUT_FILE: raw,
            },
          });
          if (run.stdout) process.stderr.write(run.stdout);
          if (run.stderr) process.stderr.write(run.stderr);
          if (run.error) throw Error("Could not launch pnpm: " + run.error.code);
          if (run.status !== 0 && !existsSync(raw))
            throw Error([run.stderr, run.stdout].filter(Boolean).join("\n") || "Runner exited before writing a report");
          return run;
        },
        {
          idempotent: true,
          maxRetries: 2,
          wait: (attempt) => sleep(Math.min(250 * attempt, 1000)),
        },
      );
      run = recovered.value;
      recovery = {
        attempts: recovered.attempts,
        retries: recovered.retries,
        firstFailure: recovered.firstFailure,
      };
    } catch (error) {
      recovery = error.recovery ?? recovery;
    }
    let result;
    try {
      result = summarize(JSON.parse(readFileSync(raw, "utf8")), files, {
        output,
        captures,
      });
    } catch {
      result = {
        ok: false,
        blocked: run?.error
          ? "Could not launch pnpm: " + run.error.code
          : "No readable Playwright report",
        missing: files,
        attempts: [],
      };
    } finally {
      rmSync(raw, { force: true });
      rmSync(captures, { recursive: true, force: true });
    }
    summary.projects.push({
      project,
      ...result,
      recovery,
      exit: run?.status ?? null,
      ok: run?.status === 0 && result.ok,
    });
    if (result.blocked) break;
  }
  summary.ok =
    summary.projects.length === journeys.length &&
    summary.projects.every((p) => p.ok);
  const records = summary.projects.flatMap((p) => p.attempts);
  summary.reliability = {
    cases: records.length,
    retries: records.reduce(
      (sum, a) => sum + Math.max(0, a.statuses.length - 1),
      0,
    ),
    contentionRetries: summary.projects.reduce(
      (sum, project) => sum + (project.recovery?.retries ?? 0),
      0,
    ),
    failures: records.filter((a) =>
      a.statuses.some((status) => status !== "passed"),
    ).length,
  };
  const report = summary.projects.flatMap((p) => [
    "## " + p.project + " " + (p.ok ? "passed" : "incomplete"),
    ...(p.blocked ? [p.blocked] : []),
    ...(p.recovery?.firstFailure
      ? [
          "Contention recovery retries: " +
            p.recovery.retries +
            "; first failure: " +
            p.recovery.firstFailure.reason,
        ]
      : []),
    ...(p.errors ?? []),
    ...p.attempts.flatMap((a) => [
      "- " + a.file + ":" + a.line + " " + a.statuses.join(" then "),
      a.criterion + " " + a.expected,
      ...a.evidence.map(
        (e) =>
          "Attempt " +
          e.attempt +
          " " +
          e.status +
          " " +
          e.durationMs +
          " ms " +
          (e.missing.length ? "Missing " + e.missing.join(", ") + " " : "") +
          (e.artifacts.map((path) => "[Capture](" + path + ")").join(" ") ||
            "media unavailable"),
      ),
      ...a.failures.map((f) => "Attempt " + f.attempt + " " + f.reason),
    ]),
    ...p.missing.map((file) => "- Missing " + file),
  ]);
  writeFileSync(
    join(output, "report.md.tmp"),
    [
      "# Pilot journeys",
      summary.revision,
      "Simplicity and visual quality require human or agent review.",
      ...report,
    ].join("\n\n") + "\n",
  );
  writeFileSync(
    join(output, "summary.json.tmp"),
    JSON.stringify(summary, null, 2) + "\n",
  );
  for (const name of ["summary.json", "report.md"])
    renameSync(join(output, name + ".tmp"), join(output, name));
  if (!summary.ok) process.exitCode = 1;
  return summary;
}

async function browserCommand(params) {
  const { request } = await import("./kdev-browser.mjs");
  if (params[0] !== "close") verifyOwner();
  return request(dir, params, name);
}
async function controlSmoke(controls) {
  const state = await start("KANDEV_FEATURES_OFFICE=false");
  try {
    const results = [state];
    if (controls) {
      for (const cmd of [
        ["open"],
        ["new-task", "Verification"],
        ["send", "verification followup"],
        ["wait-reply", "verification followup"],
        ["screenshot"],
        ["perf-metrics"],
        ["trace"],
        ["record"],
      ])
        results.push(await browserCommand(cmd));
    } else {
      results.push(
        await main(["seed", "multi-workspace"]),
        await main(["reset", "--dry-run"]),
      );
    }
    return { ok: true, results };
  } finally {
    await stop();
  }
}

export function completeMedia(projects, media) {
  return (
    projects.length === journeys.length &&
    media.length > 0 &&
    media.every((m) => m.state === "available") &&
    projects.every(
      (p) =>
        p.missing.length === 0 &&
        p.attempts.length > 0 &&
        p.attempts.every(
          (a) =>
            a.evidence.length > 0 &&
            a.evidence.length === a.statuses.length &&
            a.evidence.every(
              (e) =>
                e.missing?.length === 0 &&
                [".png", ".webm"].every((ext) =>
                  e.media.some((m) => m.name.endsWith(ext)),
                ),
            ),
        ),
    )
  );
}

async function verification(args) {
  const { audit, changed, compare, maintain, decision, visual } =
    await import("./kdev-verification.mjs");
  let result;
  const map = join(root, ".agents/skills/control-kandev/references/features");
  switch (args[0]) {
    case "report": {
      const folder = realpathSync(args[1]);
      const runs = [runsRoot(), legacyRunsRoot()]
        .filter(existsSync)
        .map((path) => realpathSync(path));
      if (!runs.includes(dirname(folder)) || !basename(folder).startsWith("run-"))
        throw Error("Select a private run directory");
      const summary = JSON.parse(
        readFileSync(join(folder, "summary.json"), "utf8"),
      );
      const media = summary.projects.flatMap((p) =>
        p.attempts.flatMap((a) =>
          a.evidence.flatMap((e) =>
            e.media.map((item) => {
              if (!/^[a-f0-9-]+\.(png|webm)$/.test(item.name))
                throw Error("Invalid media path");
              const file = join(folder, item.name);
              if (!existsSync(file)) return { ...item, state: "expired" };
              if (realpathSync(file) !== file)
                throw Error("Invalid media path");
              const digest = createHash("sha256")
                .update(readFileSync(file))
                .digest("hex");
              return {
                ...item,
                state: digest === item.sha256 ? "available" : "changed",
              };
            }),
          ),
        ),
      );
      return {
        summary,
        media,
        mediaVerified: completeMedia(summary.projects, media),
      };
    }
    case "map":
      validateMap(readFileSync(join(map, "README.md"), "utf8"), map);
      result = audit();
      break;
    case "select":
      result = changed(args[1] === "--base" ? args[2] : "HEAD");
      break;
    case "retry":
      return { action: decision(args.slice(2), args[1] === "--authorized") };
    case "compare":
      if (args[1] === "--visual")
        return visual(JSON.parse(readFileSync(args[2], "utf8")));
      result = compare(
        args[1] === "--fixture" && args[2] === "performance"
          ? {
              baseline: "cold",
              current: "cold",
              before: [10, 11, 12],
              after: [9, 10, 11],
              limit: 0,
            }
          : JSON.parse(readFileSync(args[1], "utf8")),
      );
      break;
    case "maintain":
      if (args.includes("--scheduled") && process.env.KDEV_MAINTAIN !== "1")
        return { skipped: "disabled" };
      result = await maintain(
        join(dir, "..", "maintenance-" + key),
        args.includes("--full"),
        () => smoke(args.includes("--no-build") ? "--no-build" : ""),
      );
      break;
  }
  if (result?.ok === false || result?.status === "fail") process.exitCode = 1;
  return result;
}

async function main(args) {
  if (!name || !/^[a-zA-Z0-9_-]{1,32}$/.test(name))
    throw Error("Invalid instance name");
  if (
    ["report", "map", "select", "compare", "retry", "maintain"].includes(
      args[0],
    )
  )
    return verification(args);
  if (
    args[0] === "start" &&
    args[1] === "--isolated" &&
    args[2] === "--flag" &&
    args.length === 4
  )
    return start(args[3]);
  if (
    ["start", "doctor", "stop", "smoke", "seed", "reset"].includes(args[0]) ===
    false
  ) {
    const { commands, serve } = await import("./kdev-browser.mjs");
    if (args[0] === "serve") {
      verifyOwner();
      return serve({
        dir,
        root,
        instance: instance(),
        verifyOwner,
        output: runDirectory(),
      });
    }
    if (commands.includes(args[0])) return browserCommand(args);
    if (args[0] === "--help")
      return {
        commands: [
          "start --isolated [--flag KANDEV_FEATURES_OFFICE=false]",
          "doctor",
          "stop",
          "seed",
          "reset --dry-run|--apply",
          "smoke --journeys setup|controls|all --json",
          "smoke --journeys all --json --reuse-build",
          "map audit",
          "select --base REF",
          "maintain --full",
          "report RUN_DIRECTORY",
          "retry --authorized CAUSE...",
          "compare FILE | compare --visual FILE",
          ...commands,
        ],
        instance: "--instance NAME",
      };
  }
  switch (args.join(" ")) {
    case "smoke --journeys setup --json":
      return controlSmoke(false);
    case "smoke --journeys controls --json":
      return controlSmoke(true);
    case "seed active-session":
      await browserCommand(["open"]);
      return browserCommand(["new-task", "Active verification"]);
    case "doctor --capabilities --json":
      return capabilities();
    case "reset":
    case "reset --dry-run":
      verifyOwner();
      return { instance: name, wouldRemove: instance().home };
    case "reset --apply":
      verifyOwner();
      await stop();
      return start();
    case "seed basic":
      return doctor();
    case "seed multi-workspace": {
      const state = await doctor();
      if (state.workspaces === 1) {
        const res = await fetch(state.backend + "/api/v1/workspaces", {
          method: "POST",
          headers: { "content-type": "application/json" },
          body: JSON.stringify({ name: "Verification Two" }),
          redirect: "error",
          signal: AbortSignal.timeout(10000),
        });
        if (!res.ok) throw Error("Workspace seed failed");
      }
      const result = await doctor();
      if (result.workspaces < 2) throw Error("Missing workspace");
      return result;
    }
    case "start --isolated":
      return start();
    case "doctor":
      return doctor();
    case "stop":
      return stop();
    case "smoke --journeys all --json --reuse-build":
    case "smoke --journeys all --json --no-build":
      return smoke(args.at(-1));
    case "smoke --journeys all --json":
      return smoke();
    default:
      throw Error(
        "Usage: node scripts/kdev-control.mjs start --isolated | doctor | stop | smoke --journeys all --json",
      );
  }
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  main(args)
    .then((data) => console.log(JSON.stringify(data)))
    .catch((error) => {
      console.error(error.message);
      process.exitCode ||= 1;
    });
}
