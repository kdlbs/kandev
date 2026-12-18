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
    copyFileSync(import.meta.dirname + "/kdev-control.mjs", cli);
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
  copyFileSync(new URL("./kdev-control.mjs", import.meta.url), cli);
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
  const run = (...args) =>
    spawnSync(process.execPath, [cli, ...args], { encoding: "utf8" });
  assert.equal(
    JSON.parse(run("doctor", "--capabilities", "--json").stdout).platform,
    process.platform,
  );
  assert.match(run("stop", "--instance", "../other").stderr, /instance name/);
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
  assert.match(maintain(dir, true, () => assert.fail()).blocked, /running/);
  lease.close();
  const dirty = maintain(
    dir,
    true,
    () => assert.fail(),
    () => false,
  );
  assert.deepEqual(dirty.gaps, ["dirty checkout"]);
  let clean = true;
  const changed = maintain(
    dir,
    true,
    () => {
      clean = false;
      return { ok: true };
    },
    () => clean,
  );
  assert.deepEqual(changed.gaps, ["dirty checkout"]);
  const run = maintain(
    dir,
    true,
    () => ({
      ok: false,
      projects: [{ blocked: "unavailable" }],
    }),
    () => true,
  );
  assert.ok(run.gaps.includes("fixture unavailable"));
  assert.equal(readFileSync(join(dir, "cursor"), "utf8"), "previous");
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
  const result = maintain(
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
