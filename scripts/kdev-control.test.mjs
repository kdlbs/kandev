import test from "node:test";
import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import {
  copyFileSync,
  mkdtempSync,
  rmSync,
  mkdirSync,
  readdirSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { owned, ready, summarize, validateMap } from "./kdev-control.mjs";

test("preserves unsuccessful attempts without retaining payloads or credentials", () => {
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
                      { status: "failed", stderr: ["secret"] },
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
  const result = summarize(report, ["tests/task/example.spec.ts"]);
  assert.equal(result.ok, false);
  assert.deepEqual(result.attempts[0].statuses, ["failed", "passed"]);
  assert.doesNotMatch(JSON.stringify(result), /secret/);
  assert.equal(summarize(report, ["missing"]).ok, false);
  assert.equal(summarize({ suites: [] }, ["missing"]).ok, false);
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
  assert.deepEqual(readdirSync(join(home, ".cache/kdev-control")), []);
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
