import assert from "node:assert/strict";
import { spawn, spawnSync } from "node:child_process";
import { once } from "node:events";
import { mkdirSync, mkdtempSync, readdirSync, rmSync, symlinkSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import test from "node:test";
import { abandoned } from "./kdev-control.mjs";
import { ARTIFACTS_ENV, controlRoot, legacyRunsRoot, runsRoot } from "./task-artifacts.mjs";

function fixture(t) {
  const root = mkdtempSync(join(tmpdir(), "task-artifacts-"));
  t.after(() => rmSync(root, { recursive: true, force: true }));
  return root;
}

test("run output follows the task folder and never falls back when it is invalid", (t) => {
  const root = fixture(t);
  const folder = join(root, ".kandev-artifacts");
  const resolve = (value) => runsRoot({ [ARTIFACTS_ENV]: value }, root);
  assert.equal(runsRoot({}, root), legacyRunsRoot(root));
  assert.throws(() => resolve(folder), /Invalid/);
  writeFileSync(join(root, ".kandev-workspace.json"), "{}");
  assert.equal(resolve(folder), join(folder, "runs"));
  assert.throws(() => resolve(root), /Invalid/);
  rmSync(folder, { recursive: true });
  mkdirSync(join(root, "elsewhere"));
  symlinkSync(join(root, "elsewhere"), folder);
  assert.throws(() => resolve(folder), /Invalid/);
});

test("output and instance folders refuse links that leave the task folder", (t) => {
  const root = fixture(t);
  const folder = join(root, ".kandev-artifacts");
  const env = { [ARTIFACTS_ENV]: folder };
  writeFileSync(join(root, ".kandev-workspace.json"), "{}");
  mkdirSync(join(root, "elsewhere"));
  assert.equal(controlRoot(env, root), join(folder, "instances"));
  assert.equal(controlRoot({}, root), join(root, ".cache", "kdev-control"));
  symlinkSync(join(root, "elsewhere"), join(folder, "runs"));
  assert.throws(() => runsRoot(env, root), /Invalid/);
  rmSync(join(folder, "instances"), { recursive: true });
  symlinkSync(join(root, "elsewhere"), join(folder, "instances"));
  assert.throws(() => controlRoot(env, root), /Invalid/);
  assert.deepEqual(readdirSync(join(root, "elsewhere")), []);
});

test("only an instance with no live starter or service is abandoned", { skip: process.platform === "win32" }, async (t) => {
  const folder = fixture(t);
  const owner = "owner-" + process.pid + "-" + Date.now();
  writeFileSync(join(folder, "owner"), owner);
  assert.equal(abandoned(folder), false, "unknown starter is preserved");
  writeFileSync(join(folder, "starter.pid"), String(process.pid));
  assert.equal(abandoned(folder), false, "live starter");
  const exited = spawn(process.execPath, ["-e", ""]);
  await once(exited, "exit");
  writeFileSync(join(folder, "starter.pid"), String(exited.pid));
  assert.equal(abandoned(folder), true);
  const service = spawn(process.execPath, ["-e", "setInterval(() => {}, 1000)"], {
    env: { ...process.env, KDEV_CONTROL_OWNER: owner },
  });
  t.after(() => service.kill("SIGKILL"));
  await once(service, "spawn");
  assert.equal(abandoned(folder), false, "live service");
});

test("an unreadable process table keeps an instance", { skip: process.platform !== "darwin" }, (t) => {
  const folder = fixture(t);
  writeFileSync(join(folder, "owner"), "owner-unreadable");
  const exited = spawnSync(process.execPath, ["-e", ""]);
  writeFileSync(join(folder, "starter.pid"), String(exited.pid));
  const env = process.env.PATH;
  t.after(() => (process.env.PATH = env));
  process.env.PATH = "";
  assert.equal(abandoned(folder), false, "inconclusive process table");
});
