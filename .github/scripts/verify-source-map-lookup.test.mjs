import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { createHash } from "node:crypto";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import test from "node:test";
import { fileURLToPath } from "node:url";

const scriptPath = fileURLToPath(new URL("./verify-source-map-lookup.mjs", import.meta.url));

function setup(mutator) {
  const directory = fs.mkdtempSync(path.join(os.tmpdir(), "verify-lookup-"));
  const appDir = path.join(directory, "apps/web");
  const dist = path.join(appDir, "dist");
  fs.mkdirSync(path.join(dist, "assets"), { recursive: true });
  const code = "console.log('verified');";
  fs.writeFileSync(path.join(dist, "assets/index.js"), code);
  const bytes = Buffer.from(code, "utf8");
  const lookup = {
    version: 1,
    source: { repository: "kdlbs/kandev", revision: "a".repeat(40) },
    producer: { runId: "100", runAttempt: 2, job: "build" },
    paths: ["apps/web/src/alpha.ts"],
    assets: [
      {
        path: "assets/index.js",
        sha256: createHash("sha256").update(bytes).digest("hex"),
        bytes: bytes.length,
        length: code.length,
        segments: [[0, code.length, 0]],
      },
    ],
  };
  mutator?.({ appDir, dist, lookup, code });
  const raw = Buffer.from(JSON.stringify(lookup), "utf8");
  fs.writeFileSync(path.join(appDir, "source-map-lookup.json"), raw);
  const env = {
    ...process.env,
    GITHUB_SHA: "a".repeat(40),
    GITHUB_RUN_ID: "100",
    GITHUB_RUN_ATTEMPT: "2",
    KANDEV_E2E_SOURCE_MAPS: "1",
    KANDEV_E2E_SOURCE_LOOKUP_DIGEST: createHash("sha256").update(raw).digest("hex"),
    KANDEV_E2E_SOURCE_LOOKUP_BYTES: String(raw.length),
    GITHUB_OUTPUT: path.join(directory, "output"),
    GITHUB_ENV: path.join(directory, "env"),
  };
  fs.writeFileSync(env.GITHUB_OUTPUT, "");
  fs.writeFileSync(env.GITHUB_ENV, "");
  const run = (mode, overrides = {}) =>
    spawnSync(process.execPath, [scriptPath, "--mode", mode], {
      cwd: appDir,
      env: { ...env, ...overrides },
      encoding: "utf8",
    });
  return { directory, appDir, env, run };
}

test("build mode verifies provenance, bytes and absence of raw maps", (t) => {
  const current = setup();
  t.after(() => fs.rmSync(current.directory, { recursive: true, force: true }));
  const result = current.run("build");
  assert.equal(result.status, 0, result.stderr);
  assert.match(fs.readFileSync(current.env.GITHUB_OUTPUT, "utf8"), /valid=true/);
  assert.match(fs.readFileSync(current.env.GITHUB_OUTPUT, "utf8"), /digest=[a-f0-9]{64}/);
  assert.equal(fs.existsSync(path.join(current.appDir, "source-map-lookup.json")), true);
});

test("build mode removes stale lookup when observation is disabled", (t) => {
  const current = setup();
  t.after(() => fs.rmSync(current.directory, { recursive: true, force: true }));
  const result = current.run("build", { KANDEV_E2E_SOURCE_MAPS: "" });
  assert.equal(result.status, 0, result.stderr);
  assert.match(result.stdout, /::warning::E2E source map observation is disabled/);
  assert.equal(fs.existsSync(path.join(current.appDir, "source-map-lookup.json")), false);
  assert.match(fs.readFileSync(current.env.GITHUB_OUTPUT, "utf8"), /valid=false/);
});

test("build mode rejects mismatched bytes and raw maps without failing the step", (t) => {
  const current = setup();
  t.after(() => fs.rmSync(current.directory, { recursive: true, force: true }));
  fs.writeFileSync(path.join(current.appDir, "dist/assets/index.js.map"), "{}");
  const result = current.run("build");
  assert.equal(result.status, 0, result.stderr);
  assert.match(result.stdout, /::warning::/);
  assert.match(fs.readFileSync(current.env.GITHUB_OUTPUT, "utf8"), /valid=false/);
  assert.equal(fs.existsSync(path.join(current.appDir, "source-map-lookup.json")), false);
});

test("shard mode verifies digest, producer identity and dist bytes", (t) => {
  const current = setup();
  t.after(() => fs.rmSync(current.directory, { recursive: true, force: true }));
  const valid = current.run("shard");
  assert.equal(valid.status, 0, valid.stderr);
  assert.equal(fs.readFileSync(current.env.GITHUB_ENV, "utf8"), "");
  assert.equal(fs.existsSync(path.join(current.appDir, "source-map-lookup.json")), true);

  const wrongProducer = current.run("shard", { GITHUB_RUN_ID: "101" });
  assert.equal(wrongProducer.status, 0, wrongProducer.stderr);
  assert.match(wrongProducer.stdout, /Source coverage disabled for this shard/);
  assert.match(fs.readFileSync(current.env.GITHUB_ENV, "utf8"), /E2E_SOURCE_COVERAGE=/);
  assert.equal(fs.existsSync(path.join(current.appDir, "source-map-lookup.json")), false);
});

test("shard mode disables on digest mismatch", (t) => {
  const current = setup();
  t.after(() => fs.rmSync(current.directory, { recursive: true, force: true }));
  const result = current.run("shard", { KANDEV_E2E_SOURCE_LOOKUP_DIGEST: "b".repeat(64) });
  assert.equal(result.status, 0, result.stderr);
  assert.match(result.stdout, /digest mismatch/);
  assert.equal(fs.existsSync(path.join(current.appDir, "source-map-lookup.json")), false);
});
