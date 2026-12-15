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
  readFileSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { homedir } from "node:os";
import { createRequire } from "node:module";
import { join, sep } from "node:path";
import { fileURLToPath } from "node:url";
import { setTimeout as sleep } from "node:timers/promises";

const root = fileURLToPath(new URL("../", import.meta.url));
const key = createHash("sha256").update(root).digest("hex").slice(0, 16);
const dir = join(homedir(), ".cache", "kdev-control", key);
const read = (name) => readFileSync(join(dir, name), "utf8").trim();

export function owned(pid, owner) {
  if (!Number.isSafeInteger(pid) || pid <= 1 || !owner) return false;
  try {
    return readFileSync("/proc/" + pid + "/environ", "utf8")
      .split("\0")
      .includes("KDEV_CONTROL_OWNER=" + owner);
  } catch (error) {
    if (error.code === "ENOENT") return false;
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

function instance() {
  const [home, backend, web] = read("instance").split("\n");
  if (
    !/^\/tmp\/kandev-iso-\d+-\w{6}$/.test(home) ||
    ![backend, web].every((p) => /^\d+$/.test(p))
  )
    throw Error("Invalid isolated instance metadata");
  return {
    home,
    backend: "http://localhost:" + backend,
    web: "http://localhost:" + web,
  };
}

async function stop() {
  if (!existsSync(dir)) return { stopped: false };
  for (const name of ["web.pid", "backend.pid"]) {
    if (!existsSync(join(dir, name))) continue;
    const pid = Number(read(name));
    const owner = read("owner");
    if (!owned(pid, owner)) continue;
    process.kill(-pid, "SIGTERM");
    for (let i = 0; i < 100 && existsSync("/proc/" + pid); i++)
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
  for (const name of ["backend.pid", "web.pid"]) {
    if (!owned(Number(read(name)), read("owner")))
      throw Error("Missing isolated " + name);
  }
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
        env: { PATH: process.env.PATH, HOME: join(instance().home, "home") },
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
    await tab.goto(web);
    await tab
      .getByTestId("create-task-button")
      .first()
      .click({ trial: true, timeout: 20000 });
    for (let i = 0; i < 50 && !active.size; i++) await sleep(100);
    if (!active.size) throw Error("No live workspace socket received data");
    return { ready: true, backend, web, workspaces: workspaces.length };
  } finally {
    signal?.removeEventListener("abort", close);
    await browser.close();
  }
}

function runDirectory() {
  const parent = join(dir, "..", "runs");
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

async function start() {
  if (process.platform !== "linux")
    throw Error("Isolated controls require Linux /proc");
  mkdirSync(join(dir, ".."), { recursive: true, mode: 0o700 });
  mkdirSync(dir, { mode: 0o700 });
  const owner = randomUUID();
  writeFileSync(join(dir, "owner"), owner);
  const abort = new AbortController();
  let stage = "launcher";
  let launcher;
  const interrupt = (signal) => {
    process.exitCode = signal === "SIGINT" ? 130 : 143;
    abort.abort(Error("Isolated startup interrupted by " + signal));
    launcher?.kill("SIGTERM");
  };
  process.on("SIGINT", interrupt);
  process.on("SIGTERM", interrupt);
  try {
    launcher = spawn("scripts/dev-isolated", ["--web"], {
      cwd: root,
      detached: true,
      env: {
        ...process.env,
        PATH: join(root, "apps/backend/bin") + ":" + process.env.PATH,
        KDEV_CONTROL_DIR: dir,
        KDEV_CONTROL_OWNER: owner,
      },
      stdio: ["ignore", "ignore", "inherit"],
    });
    const [status] = await once(launcher, "exit");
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
    ],
    pattern:
      "start agent: creates task|keeps the composer focused|pausing a running turn lets",
  },
  {
    project: "mobile-chrome",
    files: ["tests/session/mobile-pause-resume-recovery.spec.ts"],
    pattern: "Cancel persists Auto-run OFF",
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

function screenshots(attachments, storage) {
  const links = [];
  if (!storage) return links;
  for (const item of attachments ?? []) {
    if (
      item.name !== "screenshot" ||
      item.contentType !== "image/png" ||
      !item.path
    )
      continue;
    if (!existsSync(item.path)) continue;
    const source = realpathSync(item.path);
    if (
      !source.startsWith(realpathSync(storage.captures) + sep) ||
      !source.endsWith(".png")
    )
      continue;
    const name = randomUUID() + ".png";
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
        const failures = [];
        for (const [index, result] of test.results.entries()) {
          if (result.status === "passed") continue;
          failures.push({
            attempt: index + 1,
            reason: diagnostic(result.error ?? result.errors?.[0]),
            artifacts: screenshots(result.attachments, storage),
          });
        }
        attempts.push({ file, line: spec.line, statuses, failures });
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
      (a) => a.statuses.length === 1 && a.statuses[0] === "passed",
    );
  return {
    ok,
    attempts,
    missing,
    errors: (report.errors ?? []).map(diagnostic),
  };
}

function smoke() {
  const map = join(root, ".agents/skills/control-kandev/references/features");
  validateMap(readFileSync(join(map, "README.md"), "utf8"), map);
  const output = runDirectory();
  const git = (...args) =>
    execFileSync("git", args, { cwd: root, encoding: "utf8" }).trim();
  const summary = {
    revision: git("rev-parse", "HEAD"),
    dirty: !!git("status", "--porcelain"),
    projects: [],
    output,
  };
  for (const { project, files, pattern } of journeys) {
    const raw = join(output, "playwright.json");
    const captures = join(output, project);
    const args = ["e2e:run", "--host", "--project", project];
    if (summary.projects.length) args.push("--no-build");
    args.push(
      ...files,
      "--",
      "--grep",
      pattern,
      "--reporter=list,json",
      "--output",
      captures,
    );
    const run = spawnSync("pnpm", args, {
      cwd: join(root, "apps/web"),
      stdio: ["ignore", 2, 2],
      env: { ...process.env, PLAYWRIGHT_JSON_OUTPUT_FILE: raw },
    });
    let result;
    try {
      result = summarize(JSON.parse(readFileSync(raw, "utf8")), files, {
        output,
        captures,
      });
    } catch {
      result = {
        ok: false,
        blocked: run.error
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
      exit: run.status,
      ok: run.status === 0 && result.ok,
    });
    if (result.blocked) break;
  }
  summary.ok =
    summary.projects.length === journeys.length &&
    summary.projects.every((p) => p.ok);
  const report = summary.projects.flatMap((p) => [
    "## " + p.project + " " + (p.ok ? "passed" : "incomplete"),
    ...(p.blocked ? [p.blocked] : []),
    ...(p.errors ?? []),
    ...p.attempts.flatMap((a) => [
      "- " + a.file + ":" + a.line + " " + a.statuses.join(" then "),
      ...a.failures.map(
        (f) =>
          "Attempt " +
          f.attempt +
          " " +
          f.reason +
          " " +
          f.artifacts.map((path) => "[Screenshot](" + path + ")").join(" "),
      ),
    ]),
    ...p.missing.map((file) => "- Missing " + file),
  ]);
  writeFileSync(
    join(output, "report.md"),
    ["# Pilot journeys", summary.revision, ...report].join("\n\n") + "\n",
  );
  writeFileSync(
    join(output, "summary.json"),
    JSON.stringify(summary, null, 2) + "\n",
  );
  if (!summary.ok) process.exitCode = 1;
  return summary;
}

async function main(args) {
  switch (args.join(" ")) {
    case "start --isolated":
      return start();
    case "doctor":
      return doctor();
    case "stop":
      return stop();
    case "smoke --journeys all --json":
      return smoke();
    default:
      throw Error(
        "Usage: node scripts/kdev-control.mjs start --isolated | doctor | stop | smoke --journeys all --json",
      );
  }
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  main(process.argv.slice(2))
    .then((data) => console.log(JSON.stringify(data)))
    .catch((error) => {
      console.error(error.message);
      process.exitCode ||= 1;
    });
}
