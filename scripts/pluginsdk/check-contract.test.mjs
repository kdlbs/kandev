import assert from "node:assert/strict";
import { execFileSync, spawnSync } from "node:child_process";
import {
  readFileSync,
  mkdtempSync,
  mkdirSync,
  writeFileSync,
  rmSync,
  copyFileSync,
  symlinkSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { join, dirname } from "node:path";
import { fileURLToPath } from "node:url";
import test from "node:test";

const cli = fileURLToPath(new URL("check-contract.mjs", import.meta.url));
const entry = "apps/packages/plugin-sdk/src/index.ts";
const proto = "pluginsdk/proto/kandev/plugin/v1/plugin.proto";
const generated = proto.replace(".proto", ".pb.go");
const original = "export interface Registry { register?(): void }";
const tag = "pluginsdk/v0.12.0";
const readMethod = "rpc Read(Session) returns (Session);";

function fixture(t) {
  const cwd = mkdtempSync(join(tmpdir(), "sdk-pair-"));
  t.after(() => rmSync(cwd, { recursive: true, force: true }));
  const env = { ...process.env, GOWORK: "off" };
  for (const key of [
    "GIT_DIR",
    "GIT_WORK_TREE",
    "GIT_INDEX_FILE",
    "GIT_COMMON_DIR",
    "GIT_OBJECT_DIRECTORY",
    "GIT_ALTERNATE_OBJECT_DIRECTORIES",
  ])
    delete env[key];
  const git = (...args) =>
    execFileSync("git", args, { cwd, env, encoding: "utf8" }).trim();
  const write = (file, data) => {
    mkdirSync(dirname(join(cwd, file)), { recursive: true });
    writeFileSync(join(cwd, file), data);
  };
  function record(version, change_kind, api_versions = [1, 2]) {
    const data = JSON.stringify({
      schema_version: 1,
      sdk_version: version,
      change_kind,
      api_versions,
      host_release: "0.112.0",
      min_kandev_version: "0.112.0",
    });
    write("pluginsdk/sdk-release.json", data);
    write("apps/packages/plugin-sdk/sdk-release.json", data);
    write("apps/packages/plugin-sdk/package.json", JSON.stringify({ version }));
  }
  function schema(fields, methods = readMethod, messages = "") {
    write(
      proto,
      'syntax = "proto3"; package example; option go_package = "example.org/plugin"; message Session {' +
        fields +
        "} service Host {" +
        methods +
        "}" +
        messages,
    );
    execFileSync("make", ["-C", "pluginsdk", "proto"], {
      cwd,
      env,
      stdio: "pipe",
    });
  }
  git("init", "-q");
  record("0.12.0", "additive");
  write(entry, original);
  for (const path of [
    "pluginsdk/Makefile",
    "pluginsdk/proto/buf.yaml",
    "pluginsdk/proto/buf.gen.yaml",
  ]) {
    mkdirSync(dirname(join(cwd, path)), { recursive: true });
    copyFileSync(new URL("../../" + path, import.meta.url), join(cwd, path));
  }
  write("pluginsdk/previous.go", "package pluginsdk");
  write("pluginsdk/.gitignore", ".tools/\n");
  schema("string id=1;");
  // Reuse the pinned plugins from the first generation for this fixture.
  // Each CLI invocation still regenerates the outputs from its own snapshot.
  const makefile = readFileSync(join(cwd, "pluginsdk/Makefile"), "utf8");
  const pin = makefile.match(/^BUF_VERSION := .+$/m)[0];
  env.PATH = join(cwd, "pluginsdk/.tools/bin") + ":" + env.PATH;
  write(
    "pluginsdk/Makefile",
    pin +
      "\n.PHONY: proto\nproto:\n\tcd proto && go run github.com/bufbuild/buf/cmd/buf@$(BUF_VERSION) generate\n",
  );
  git("add", ".");
  const commit = git(
    "-c",
    "user.name=Fixture",
    "-c",
    "user.email=test@example.org",
    "commit-tree",
    git("write-tree"),
    "-m",
    "baseline",
  );
  git("update-ref", "HEAD", commit);
  git("tag", tag, commit);
  function check(status, options = {}) {
    const args = [cli, "--base", tag, "--commit", options.commit ?? commit];
    if (options.requiredGate) args.push("--required-gate");
    const childEnv = { ...env, ...options.env };
    if (options.summaryPath) childEnv.GITHUB_STEP_SUMMARY = options.summaryPath;
    else delete childEnv.GITHUB_STEP_SUMMARY;
    const result = spawnSync(
      process.execPath,
      args,
      {
        cwd,
        encoding: "utf8",
        env: childEnv,
      },
    );
    assert.equal(result.status, status, result.stdout + result.stderr);
    return JSON.parse(result.stdout);
  }
  return { write, git, check, record, schema, cwd };
}

// @covers AC-PLUGINS-SDK-COMPATIBILITY-001.1
test("classifies surfaces", (t) => {
  const { check, write, schema, record, git, cwd } = fixture(t);
  const clean = check(0);
  assert.equal(clean.classification, "unchanged");
  assert.deepEqual(check(0), clean);
  record("0.13.0", "additive");
  write(entry, original.replace("void", "void; action?: string"));
  schema(
    "string id=1; string label=2; optional string first_occurrence_at=3;",
    readMethod + "rpc Update(Change) returns (Session);",
    "message Change { string value=1; }",
  );
  const added = check(0);
  assert.equal(added.classification, "additive");
  assert.ok(added.additions.includes("Session.label"));
  assert.ok(added.additions.includes("Session.first_occurrence_at"));
  assert.ok(added.additions.includes("Host.Update"));
  assert.ok(added.additions.includes("Added message Change"));
  assert.match(added.additions.join(), /Registry.action/);
  write("unrelated.txt", "ignore");
  assert.deepEqual(check(0), added);
  rmSync(join(cwd, "pluginsdk/previous.go"));
  write("pluginsdk/extra.go", "package pluginsdk");
  const dirty = check(0);
  assert.notEqual(dirty.candidate.digest, added.candidate.digest);
  assert.ok(dirty.review.includes("pluginsdk/extra.go"));
  assert.deepEqual(dirty.deleted, ["pluginsdk/previous.go"]);
  git("add", "pluginsdk/extra.go");
  assert.deepEqual(check(0), dirty);
  schema(
    "string id=3; string extra=4;",
    "rpc Read(Session) returns (Change);",
    "message Change { string value=1; }",
  );
  write(entry, "export interface Registry { action?: string; label: string }");
  const mixed = check(1);
  assert.deepEqual(check(1), mixed);
  assert.match(mixed.additions.join(), /Registry.action/);
  assert.match(mixed.additions.join(), /Session.extra/);
  for (const pattern of [
    /Registry.register/,
    /Registry.label/,
    /FIELD_NO_DELETE/,
    /RPC_SAME_RESPONSE_TYPE/,
  ])
    assert.match(mixed.breaks.join(), pattern);
  assert.match(check(2, { commit: "0".repeat(40) }).error, /commit/);
  write(generated, "stale");
  assert.match(check(2).error, /generated outputs differ/);
  rmSync(join(cwd, entry));
  assert.match(check(2).error, /index.ts/);
  symlinkSync(join(cwd, proto), join(cwd, entry));
  assert.match(check(2).error, /link/);
  assert.match(check(2, { env: { PATH: "" } }).error, /git/);
});

// @covers AC-PLUGINS-SDK-COMPATIBILITY-001.2
test("rejects understated changes", (t) => {
  const { check, write, record } = fixture(t);
  write(entry, "export interface Registry {}");
  assert.match(check(1).policyErrors.join(), /new shared version/);
  record("0.13.0", "additive");
  assert.match(check(1).policyErrors.join(), /breaking/);
  record("0.13.0", "breaking");
  const declared = check(1);
  assert.deepEqual(declared.policyErrors, []);
  assert.equal(declared.classification, "breaking");
  record("0.12.1", "patch");
  write(entry, original.replace("void", "void; action?: string"));
  assert.match(check(1).policyErrors.join(), /additive/);
  write(entry, original);
  record("0.13.0", "additive", [2]);
  assert.match(check(1).breaks.join(), /api_version.*1/);
  record("0.13.0", "additive");
  assert.deepEqual(check(0).breaks, []);
});

test("required gate accepts declared breaks and summarizes every finding", (t) => {
  const { check, write, record, cwd } = fixture(t);
  const summaryPath = join(cwd, "step-summary.md");
  write(entry, "export interface Registry {}");
  record("0.13.0", "breaking", [2]);

  const declared = check(0, { requiredGate: true, summaryPath });
  assert.equal(declared.classification, "breaking");
  assert.deepEqual(declared.policyErrors, []);
  assert.ok(declared.breaks.length > 1, "fixture should include multiple break findings");
  const summary = readFileSync(summaryPath, "utf8");
  assert.match(summary, new RegExp(`Breaking changes \\(${declared.breaks.length}\\)`));
  for (const finding of declared.breaks) assert.ok(summary.includes(`- ${finding}`), finding);

  record("0.13.0", "additive", [2]);
  const understated = check(1, { requiredGate: true, summaryPath });
  assert.equal(understated.classification, "breaking");
  assert.match(understated.policyErrors.join(), /Declare change_kind breaking/);

  record("0.12.1", "breaking", [2]);
  const wrongVersion = check(1, { requiredGate: true });
  assert.match(wrongVersion.policyErrors.join(), /minor bump before 1\.0/);

  const inconclusive = check(2, { requiredGate: true, env: { PATH: "" } });
  assert.equal(inconclusive.classification, "inconclusive");
});

// @covers AC-PLUGINS-SDK-COMPATIBILITY-001.1
test("keeps optional kit controls distinct from the mapped UI shape", async () => {
  const { compareTypes } = await import("./contract-types.mjs");
  const kit = "export type UI = {readonly [K in keyof Shape]: Shape[K]}";
  const withControl = kit + " & {readonly PreviewControl?: string}";
  const report = { breaks: [], additions: [] };
  compareTypes(kit, withControl, report);
  assert.deepEqual(report, {
    breaks: [],
    additions: ["Optional UI.PreviewControl"],
  });
  compareTypes(withControl, withControl.replace("?:", ":"), report);
  assert.deepEqual(report.breaks, ["Changed UI.PreviewControl"]);
  assert.throws(
    () => compareTypes(kit, kit + "; export * from './private'"),
    /Unsupported/,
  );
  assert.throws(() => compareTypes(kit, "export type UI ="), /Invalid/);
  assert.throws(() => compareTypes(original, original + original), /Merged/);
});

// @covers AC-PLUGINS-SDK-COMPATIBILITY-001.1
test("separates optional inline API additions from changes to existing members", async () => {
  const { compareTypes } = await import("./contract-types.mjs");
  const old = "export interface Host { api: { fetch(): void } }";
  const next = old.replace("fetch()", "readonly estimates?: boolean; fetch()");
  const report = { breaks: [], additions: [] };
  compareTypes(old, next, report);
  assert.deepEqual(report, {
    breaks: [],
    additions: ["Optional Host.api.estimates"],
  });
  compareTypes(next, next.replace("?:", ":").replace("void", "string"), report);
  assert.deepEqual(report.breaks, [
    "Changed Host.api.estimates",
    "Changed Host.api.fetch",
  ]);
});
