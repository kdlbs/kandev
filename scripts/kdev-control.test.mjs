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
import { owned, ready, summarize, validateMap } from "./kdev-control.mjs";

test("preserves unsuccessful attempts without retaining payloads or credentials", (t) => {
  const output = mkdtempSync(join(tmpdir(), "proof-"));
  t.after(() => rmSync(output, { recursive: true, force: true }));
  const captures = join(output, "captures");
  mkdirSync(captures);
  const shot = join(captures, "failed.png");
  writeFileSync(shot, "fixture");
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
                      { status: "passed", attachments: ["secret"] },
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
