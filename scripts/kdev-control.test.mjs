import test from "node:test";
import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import {
  copyFileSync,
  mkdtempSync,
  rmSync,
  mkdirSync,
  readdirSync,
  readFileSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import {
  completeMedia,
  owned,
  ready,
  summarize,
  validateMap,
} from "./kdev-control.mjs";

delete process.env.KANDEV_TASK_ARTIFACTS_DIR;

test("preserves unsuccessful attempts without retaining payloads or credentials", (t) => {
  const output = mkdtempSync(join(tmpdir(), "proof-"));
  t.after(() => rmSync(output, { recursive: true, force: true }));
  const captures = join(output, "captures");
  mkdirSync(captures);
  const shot = join(captures, "failed.png");
  writeFileSync(shot, "fixture");
  const video = join(captures, "passed.webm");
  writeFileSync(video, "synthetic");
  const report = {
    suites: [
      {
        suites: [
          {
            specs: [
              {
                file: "tests/task/example.spec.ts",
                title: "secret",
                tests: [
                  {
                    results: [
                      {
                        status: "failed",
                        stderr: ["secret"],
                        error: {
                          message:
                            "expect(locator).toBeVisible() failed secret",
                        },
                        attachments: [
                          {
                            name: "screenshot",
                            contentType: "image/png",
                            path: shot,
                          },
                          {
                            name: "screenshot",
                            contentType: "image/png",
                            path: import.meta.filename,
                          },
                        ],
                      },
                      {
                        status: "passed",
                        attachments: [
                          {
                            name: "video",
                            contentType: "video/webm",
                            path: video,
                          },
                        ],
                      },
                    ],
                  },
                ],
              },
            ],
          },
        ],
      },
    ],
  };
  const result = summarize(report, ["tests/task/example.spec.ts"], {
    output,
    captures,
  });
  assert.equal(result.ok, false);
  assert.deepEqual(result.attempts[0].statuses, ["failed", "passed"]);
  assert.doesNotMatch(JSON.stringify(result), /secret/);
  assert.equal(summarize(report, ["missing"]).ok, false);
  assert.equal(summarize({ suites: [] }, ["missing"]).ok, false);
  const [failure] = result.attempts[0].failures;
  assert.match(failure.reason, /toBeVisible/);
  rmSync(captures, { recursive: true });
  assert.deepEqual(result.attempts[0].evidence[0].missing, ["video"]);
  assert.deepEqual(result.attempts[0].evidence[1].missing, ["screenshot"]);
  const media = result.attempts[0].evidence[1].media;
  assert.equal(media.length, 1);
  assert.match(media[0].sha256, /^[a-f0-9]{64}$/);
  assert.equal(readFileSync(join(output, media[0].name), "utf8"), "synthetic");
  assert.equal(failure.artifacts.length, 1);
  assert.equal(
    readFileSync(join(output, failure.artifacts[0]), "utf8"),
    "fixture",
  );
});

test(
  "interrupting the launcher cleans up checkout state",
  { skip: process.platform !== "linux" },
  (t) => {
    const home = mkdtempSync(join(tmpdir(), "interrupt-"));
    t.after(() => rmSync(home, { recursive: true, force: true }));
    mkdirSync(join(home, "scripts"));
    const cli = join(home, "scripts/kdev-control.mjs");
    for (const script of ["kdev-control.mjs", "kdev-verification.mjs", "task-artifacts.mjs"])
      copyFileSync(
        join(import.meta.dirname, script),
        join(home, "scripts", script),
      );
    writeFileSync(
      join(home, "scripts/dev-isolated"),
      '#!/bin/sh\nkill -TERM "$PPID"\nsleep 1\n',
      { mode: 0o700 },
    );
    const run = spawnSync(process.execPath, [cli, "start", "--isolated"], {
      env: { ...process.env, HOME: home },
      timeout: 5000,
    });
    assert.equal(run.status, 143);
    assert.deepEqual(readdirSync(join(home, ".cache/kdev-control")), []);
  },
);

test("missing pnpm is reported separately from unreadable output", (t) => {
  const home = mkdtempSync(join(tmpdir(), "runner-"));
  t.after(() => rmSync(home, { recursive: true, force: true }));
  const git = spawnSync("which", ["git"], { encoding: "utf8" }).stdout.trim();
  writeFileSync(join(home, "git"), '#!/bin/sh\nexec "' + git + '" "$@"\n', {
    mode: 0o700,
  });
  const run = spawnSync(
    process.execPath,
    [
      import.meta.dirname + "/kdev-control.mjs",
      "smoke",
      "--journeys",
      "all",
      "--json",
    ],
    { encoding: "utf8", env: { ...process.env, HOME: home, PATH: home } },
  );
  const summary = JSON.parse(run.stdout);
  assert.match(summary.projects[0].blocked, /pnpm.*ENOENT/);
  assert.match(
    readFileSync(join(summary.output, "report.md"), "utf8"),
    /pnpm.*ENOENT/,
  );
});

test("maintenance catches stale journey links", () => {
  assert.throws(
    () => validateMap("[Old route](missing.spec.ts)", tmpdir()),
    /Broken/,
  );
});

test("isolation rejects unrelated and missing processes", () => {
  assert.equal(owned(process.pid, "different-owner"), false);
  assert.equal(owned(-1, "different-owner"), false);
});

test("failed launch releases its checkout and leaves unrelated processes alone", (t) => {
  const home = mkdtempSync(join(tmpdir(), "control-test-"));
  t.after(() => rmSync(home, { recursive: true, force: true }));
  mkdirSync(join(home, "scripts"));
  const cli = join(home, "scripts/kdev-control.mjs");
  for (const script of ["kdev-control.mjs", "kdev-verification.mjs", "task-artifacts.mjs"])
    copyFileSync(
      new URL("./" + script, import.meta.url),
      join(home, "scripts", script),
    );
  writeFileSync(
    join(home, "scripts/dev-isolated"),
    '#!/bin/sh\necho "$PPID" > "$KDEV_CONTROL_DIR/backend.pid"\nexit 1\n',
    { mode: 0o700 },
  );
  const result = spawnSync(process.execPath, [cli, "start", "--isolated"], {
    env: { ...process.env, HOME: home },
    encoding: "utf8",
  });
  assert.equal(result.status, 1);
  assert.match(result.stderr, /startup failed/);
  const cache = join(home, ".cache/kdev-control");
  assert.deepEqual(readdirSync(cache), ["runs"]);
  const [run] = readdirSync(join(cache, "runs"));
  assert.ok(result.stderr.includes(run));
  assert.match(
    readFileSync(join(cache, "runs", run, "startup.json"), "utf8"),
    /launcher/,
  );
});

test("readiness requires a workspace and usable mock provider", () => {
  const agent = { name: "mock-agent", profiles: [{ enabled: true }] };
  assert.equal(
    ready([{ id: "w" }], [{ name: "mock-agent", profiles: [] }]),
    false,
  );
  assert.equal(ready([], [agent]), false);
  assert.equal(ready([{ id: "w" }], []), false);
  assert.equal(ready([{ id: "w" }], [agent]), true);
});

test("capabilities and invalid instance names require no running app", () => {
  const cli = import.meta.dirname + "/kdev-control.mjs";
  const home = mkdtempSync(join(tmpdir(), "capabilities-"));
  writeFileSync(join(home, "credential-fixture"), "CAPABILITY_SECRET");
  const run = (...args) =>
    spawnSync(process.execPath, [cli, ...args], {
      encoding: "utf8",
      env: {
        ...process.env,
        HOME: home,
        KDEV_TEST_SECRET: "CAPABILITY_SECRET",
      },
    });
  try {
    const result = run("doctor", "--capabilities", "--json");
    const report = JSON.parse(result.stdout);
    assert.equal(report.platform, process.platform);
    assert.deepEqual(Object.keys(report.tools ?? {}).sort(), [
      "go",
      "node",
      "pnpm",
      "python3",
    ]);
    assert.ok(Object.values(report.tools).every((available) => typeof available === "boolean"));
    assert.deepEqual(Object.keys(report.browsers ?? {}), ["playwright_chromium"]);
    assert.equal(typeof report.browsers.playwright_chromium, "boolean");
    assert.deepEqual(report.environment, {
      proof_kind: "local_simulated",
      simulated_provider: true,
      hosted: false,
      physical_device: false,
    });
    assert.equal(report.proof_environment, "local_simulated");
    assert.equal(report.simulated_provider, true);
    assert.doesNotMatch(result.stdout, /CAPABILITY_SECRET/);
    assert.deepEqual(readdirSync(home), ["credential-fixture"]);
  } finally {
    rmSync(home, { recursive: true, force: true });
  }
  assert.match(run("stop", "--instance", "../other").stderr, /instance name/);
});

test("smoke retries transient runner contention and keeps the first failure", (t) => {
  const home = mkdtempSync(join(tmpdir(), "smoke-contention-"));
  t.after(() => rmSync(home, { recursive: true, force: true }));
  const bin = join(home, "bin");
  mkdirSync(bin);
  const calls = join(home, "calls");
  writeFileSync(
    join(bin, "git"),
    "#!/bin/sh\ncase \"$1\" in\n  rev-parse) printf 'fixture-revision\\n' ;;\n  status) ;;\n  *) exit 2 ;;\nesac\n",
    { mode: 0o700 },
  );
  writeFileSync(
    join(bin, "pnpm"),
    `#!${process.execPath}
const fs = require("node:fs");
const path = require("node:path");
const callsPath = process.env.KDEV_TEST_CALLS;
if (!process.argv.includes("--reuse-build") || process.argv.includes("--no-build"))
  throw Error("Every project and retry must check build receipts");
const calls = Number(fs.existsSync(callsPath) ? fs.readFileSync(callsPath, "utf8") : "0") + 1;
fs.writeFileSync(callsPath, String(calls));
if (calls === 1) {
  if (process.env.CAPTURE_PR_ASSETS) throw Error("shared capture enabled");
  console.error("launcher preamble");
  console.log("EADDRINUSE: runner port is already in use");
  process.exit(1);
}
const args = process.argv.slice(2);
if (args.includes("mobile-chrome")) {
  fs.writeFileSync(callsPath + ".grep", args[args.indexOf("--grep") + 1]);
}
const output = args[args.indexOf("--output") + 1];
fs.mkdirSync(output, { recursive: true });
const files = [
  "tests/task/create-task.spec.ts",
  "tests/chat/composer-focus-after-send.spec.ts",
  "tests/session/pause-resume-recovery.spec.ts",
  "tests/session/durable-reattachment.spec.ts",
  "tests/session/mobile-pause-resume-recovery.spec.ts",
  "tests/task/mobile-creation-auto-focus.spec.ts",
  "tests/chat/mobile-composer-focus-after-send.spec.ts",
  "tests/session/mobile-repeated-native-resume.spec.ts",
];
const specs = files.map((file, index) => {
  const screenshot = path.join(output, "capture-" + index + ".png");
  const video = path.join(output, "capture-" + index + ".webm");
  fs.writeFileSync(screenshot, "synthetic screenshot");
  fs.writeFileSync(video, "synthetic video");
  return {
    file,
    tests: [{ results: [{ status: "passed", duration: 1, attachments: [
      { name: "screenshot", contentType: "image/png", path: screenshot },
      { name: "video", contentType: "video/webm", path: video },
    ] }] }],
  };
});
fs.writeFileSync(process.env.PLAYWRIGHT_JSON_OUTPUT_FILE, JSON.stringify({ suites: [{ specs }] }));
`,
    { mode: 0o700 },
  );
  const result = spawnSync(
    process.execPath,
    [import.meta.dirname + "/kdev-control.mjs", "smoke", "--journeys", "all", "--json", "--reuse-build"],
    {
      encoding: "utf8",
      env: {
        ...process.env,
        HOME: home,
        PATH: bin,
        KDEV_TEST_CALLS: calls,
        CAPTURE_PR_ASSETS: "1",
      },
    },
  );
  assert.equal(result.status, 0, result.stderr);
  const summary = JSON.parse(result.stdout);
  assert.equal(summary.proof_environment, "local_simulated");
  assert.equal(summary.simulated_provider, true);
  assert.equal(summary.projects[0].recovery.retries, 1);
  assert.equal(summary.projects[0].recovery.firstFailure.reason, "EADDRINUSE");
  assert.equal(summary.projects[1].recovery.retries, 0);
  assert.equal(readFileSync(calls, "utf8"), "3");
  const pattern = new RegExp(readFileSync(calls + ".grep", "utf8"));
  const composer = readFileSync(
    join(import.meta.dirname, "../apps/web/e2e/tests/chat/mobile-composer-focus-after-send.spec.ts"),
    "utf8",
  );
  const titles = Array.from(composer.matchAll(/test\(["']([^"']+)["']/g), (match) => match[1]);
  assert.ok(titles.some((title) => title.includes("send") && pattern.test(title)));
});

test("contention recovery is bounded, preserves the first failure and requires idempotence", async () => {
  const verification = await import("./kdev-verification.mjs");
  assert.equal(typeof verification.classifyFailure, "function");
  assert.equal(typeof verification.withContentionRecovery, "function");
  const { classifyFailure, withContentionRecovery } = verification;
  assert.deepEqual(classifyFailure(new Error("EADDRINUSE: address already in use")), {
    retryable: true,
    reason: "EADDRINUSE",
  });
  assert.deepEqual(classifyFailure(new Error("build lock is busy")), {
    retryable: true,
    reason: "lock_contention",
  });
  assert.equal(classifyFailure(new Error("401 unauthorized credential" )).retryable, false);
  assert.equal(classifyFailure(new Error("AssertionError: expected ready" )).retryable, false);

  let attempts = 0;
  const recovered = await withContentionRecovery(
    async () => {
      attempts++;
      if (attempts === 1) throw Error("EADDRINUSE: address already in use");
      return "ready";
    },
    { idempotent: true, maxRetries: 2, wait: async () => {} },
  );
  assert.equal(recovered.value, "ready");
  assert.equal(recovered.retries, 1);
  assert.equal(recovered.firstFailure.reason, "EADDRINUSE");

  let exhaustedAttempts = 0;
  await assert.rejects(
    withContentionRecovery(
      async () => {
        exhaustedAttempts++;
        throw Error("runner lock is busy");
      },
      { idempotent: true, maxRetries: 2, wait: async () => {} },
    ),
    (error) => {
      assert.equal(error.recovery.retries, 2);
      assert.equal(error.recovery.firstFailure.reason, "lock_contention");
      return true;
    },
  );
  assert.equal(exhaustedAttempts, 3);

  for (const [message, idempotent] of [
    ["401 unauthorized credential", true],
    ["AssertionError: expected ready", true],
    ["EADDRINUSE: address already in use", false],
  ]) {
    let runs = 0;
    await assert.rejects(
      withContentionRecovery(
        async () => {
          runs++;
          throw Error(message);
        },
        { idempotent, maxRetries: 2, wait: async () => {} },
      ),
    );
    assert.equal(runs, 1);
  }
});

test("selection requires review for unknown impact and includes adjacent recovery", async () => {
  const { select, decision, compare, reconcile } =
    await import("./kdev-verification.mjs");
  assert.deepEqual(select([".agents/skills/plan/SKILL.md"]).review, [
    ".agents/skills/plan/SKILL.md",
  ]);
  const result = select(["apps/web/components/chat/input.tsx", "unknown"]);
  assert.deepEqual(result.review, ["unknown"]);
  assert.ok(result.selected.includes("recovery"));
  assert.equal(decision(["timeout", "timeout"], true), "pause");
  assert.equal(decision(["timeout"], false), "pause");
  assert.equal(decision(["timeout"], true), "repair");
  assert.equal(compare({ before: [1], after: [2] }).status, "unverified");
  const samples = {
    before: [9, 10, 11],
    after: [15, 14, 13],
    baseline: "cold",
    current: "cold",
    limit: 1,
  };
  assert.equal(compare(samples).status, "fail");
  assert.equal(compare({ ...samples, current: "warm" }).status, "unverified");
  assert.deepEqual(reconcile(["route:a", "route:a", "panel:b"], ["route:c"]), {
    duplicates: ["route:a"],
    missing: ["panel:b", "route:a"],
    stale: ["route:c"],
  });
});

test("media verification covers every attempt in every project", () => {
  const shot = { name: "a.png", state: "available" };
  const video = { name: "a.webm", state: "available" };
  const evidence = [{ missing: [], media: [shot, video] }];
  const project = {
    missing: [],
    attempts: [{ statuses: ["passed"], evidence }],
  };
  const projects = [project, structuredClone(project)];
  assert.ok(completeMedia(projects, [shot, video]));
  evidence[0].media = [];
  assert.equal(completeMedia(projects, [shot, video]), false);
});

test("maintenance skips a live lease and keeps the last successful cursor", async (t) => {
  const { maintain } = await import("./kdev-verification.mjs");
  const dir = mkdtempSync(join(tmpdir(), "maintain-"));
  t.after(() => rmSync(dir, { recursive: true, force: true }));
  const { DatabaseSync } = await import("node:sqlite");
  const lease = new DatabaseSync(join(dir, "lease.sqlite"));
  lease.exec("BEGIN EXCLUSIVE");
  writeFileSync(join(dir, "cursor"), "previous");
  assert.match((await maintain(dir, true, () => assert.fail())).blocked, /running/);
  lease.close();
  const dirty = await maintain(
    dir,
    true,
    () => assert.fail(),
    () => false,
  );
  assert.deepEqual(dirty.gaps, ["dirty checkout"]);
  let clean = true;
  const changed = await maintain(
    dir,
    true,
    () => {
      clean = false;
      return { ok: true };
    },
    () => clean,
  );
  assert.deepEqual(changed.gaps, ["dirty checkout"]);
  const run = await maintain(
    dir,
    true,
    async () => ({
      ok: false,
      projects: [{ blocked: "unavailable" }],
    }),
    () => true,
  );
  assert.ok(run.gaps.includes("fixture unavailable"));
  assert.equal(readFileSync(join(dir, "cursor"), "utf8"), "previous");
  const success = await maintain(dir, true, async () => ({ ok: true }), () => true);
  assert.ok(success.ok);
  assert.equal(readFileSync(join(dir, "cursor"), "utf8"), success.revision);
});

test("an abandoned browser request stays fenced while its service is live", async (t) => {
  const { request } = await import("./kdev-browser.mjs");
  const dir = mkdtempSync(join(tmpdir(), "browser-"));
  t.after(() => rmSync(dir, { recursive: true, force: true }));
  writeFileSync(
    join(dir, "browser.ready"),
    JSON.stringify({ session: "running", pid: process.pid }),
  );
  writeFileSync(
    join(dir, "request"),
    JSON.stringify({ session: "running", id: "original" }),
  );
  await assert.rejects(request(dir, ["new-task"], "test"), /in progress/);
  assert.equal(JSON.parse(readFileSync(join(dir, "request"))).id, "original");
});
test("maintenance retains a sanitized failure when smoke throws", async (t) => {
  const { maintain } = await import("./kdev-verification.mjs");
  const dir = mkdtempSync(join(tmpdir(), "maintain-"));
  t.after(() => rmSync(dir, { recursive: true, force: true }));
  const result = await maintain(
    dir,
    true,
    () => {
      throw Error("secret");
    },
    () => true,
  );
  assert.equal(result.ok, false);
  const record = readFileSync(
    join(
      dir,
      readdirSync(dir).find((f) => f.endsWith(".json")),
    ),
    "utf8",
  );
  assert.doesNotMatch(record, /secret/);
  assert.deepEqual(JSON.parse(record).gaps, ["journey sweep threw"]);
});
test("inventory includes parameterized routes", async () => {
  const { inventory } = await import("./kdev-verification.mjs");
  assert.ok(inventory().includes("route:/canvases/:id"));
});

test("selection includes a staged path absent from the working tree", (t) => {
  const temp = mkdtempSync(join(tmpdir(), "selection-"));
  t.after(() => rmSync(temp, { recursive: true, force: true }));
  const env = {
    ...process.env,
    GIT_DIR: join(temp, ".git"),
    GIT_WORK_TREE: temp,
    GIT_INDEX_FILE: join(temp, ".git/index"),
  };
  const git = (...args) => {
    const run = spawnSync("git", args, { cwd: temp, env, encoding: "utf8" });
    assert.equal(run.status, 0, run.stderr);
  };
  git("init", "-q");
  git(
    "-c",
    "user.name=Fixture",
    "-c",
    "user.email=test@example.invalid",
    "-c",
    "commit.gpgSign=false",
    "-c",
    "core.hooksPath=" + join(temp, "no-hooks"),
    "commit",
    "--allow-empty",
    "-qm",
    "fixture",
  );
  const file = "staged-only-fixture";
  writeFileSync(join(temp, file), "fixture");
  git("add", file);
  rmSync(join(temp, file));
  const run = spawnSync(
    process.execPath,
    ["scripts/kdev-control.mjs", "select"],
    { env, encoding: "utf8" },
  );
  assert.equal(run.status, 0, run.stderr);
  assert.ok(JSON.parse(run.stdout).review.includes(file));
});
