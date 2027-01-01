import assert from "node:assert/strict";
import { execFileSync, spawnSync } from "node:child_process";
import { mkdtempSync, mkdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import test from "node:test";

const env = { ...process.env, GIT_CONFIG_GLOBAL: "/dev/null", GIT_CONFIG_NOSYSTEM: "1" };
for (const key of Object.keys(process.env)) {
  if (key.toUpperCase().startsWith("GIT_") && !["GIT_CONFIG_GLOBAL", "GIT_CONFIG_NOSYSTEM"].includes(key)) delete env[key];
}

const workflow = readFileSync(new URL("../.github/workflows/backend-tests.yml", import.meta.url), "utf8");

function step(name) {
  const start = workflow.indexOf(`      - name: ${name}\n`);
  assert.notEqual(start, -1);
  const next = workflow.indexOf("\n      - name:", start + 1);
  return workflow.slice(start, next === -1 ? undefined : next);
}

function script(name) {
  const block = step(name);
  const start = block.indexOf("        run: |\n");
  assert.notEqual(start, -1);
  return block.slice(start + "        run: |\n".length).split("\n")
    .filter((line) => line.startsWith("          ") || line === "")
    .map((line) => line.slice(10)).join("\n");
}

function fixture(t) {
  const directory = mkdtempSync(join(tmpdir(), "backend-lint-workflow-"));
  t.after(() => rmSync(directory, { recursive: true, force: true }));
  const git = (...args) => execFileSync("git", ["-c", "core.hooksPath=/dev/null", "-c", "commit.gpgsign=false", ...args], {
    cwd: directory, env, encoding: "utf8", stdio: ["ignore", "pipe", "pipe"],
  }).trim();
  git("init", "-q", "-b", "fixture");
  git("config", "user.email", "fixture@example.test");
  git("config", "user.name", "Workflow fixture");
  git("commit", "--allow-empty", "-qm", "initial");
  mkdirSync(join(directory, "apps/backend"), { recursive: true });
  writeFileSync(join(directory, "apps/backend/base.go"), "package fixture\n\nfunc Base() {}\n");
  git("add", ".");
  git("commit", "-qm", "base");
  const base = git("rev-parse", "HEAD");
  git("update-ref", "refs/remotes/origin/main", base);
  writeFileSync(join(directory, "apps/backend/feature.go"), "package fixture\nfunc Feature ( ){ }\n");
  git("add", ".");
  git("commit", "-qm", "feature");
  return { directory, base, git, head: git("rev-parse", "HEAD") };
}

test("manual backend lint compares with the default branch, preserving other event bases", (t) => {
  const repository = fixture(t);
  for (const event of ["workflow_dispatch", "push", "merge_group"]) {
    const environmentFile = join(repository.directory, `environment-${event}`);
    const outputFile = join(repository.directory, `output-${event}`);
    writeFileSync(outputFile, "");
    execFileSync("bash", ["-c", script("Resolve base SHA")], {
      cwd: repository.directory,
      env: {
        ...env, EVENT_NAME: event, BASE_REF: "main", GITHUB_ENV: environmentFile, GITHUB_OUTPUT: outputFile,
        PUSH_BEFORE: event === "push" ? repository.base : "",
        MERGE_GROUP_BASE_SHA: repository.base,
      },
      stdio: "pipe",
    });
    assert.match(readFileSync(environmentFile, "utf8"), new RegExp(`^BASE_SHA=${repository.base}$`, "m"), event);
    assert.equal(readFileSync(outputFile, "utf8"), `sha=${repository.base}\n`, event);
  }
  assert.match(step("Resolve base SHA"), /BASE_REF: \$\{\{ github\.base_ref \|\| github\.event\.repository\.default_branch \}\}/);
});

test("backend gofmt finds changed files from the backend working directory", (t) => {
  const repository = fixture(t);
  const command = script("Check gofmt").replaceAll("${{ github.sha }}", repository.head);
  const run = (base = repository.base) => spawnSync("bash", ["-c", command], {
    cwd: join(repository.directory, "apps/backend"),
    env: { ...env, BASE_SHA: base }, encoding: "utf8",
  });
  assert.notEqual(run("bad-revision").status, 0);
  const unformatted = run();
  assert.equal(unformatted.status, 1, unformatted.stdout + unformatted.stderr);
  assert.match(unformatted.stdout, /feature\.go/);
  execFileSync("gofmt", ["-w", "feature.go"], { cwd: join(repository.directory, "apps/backend") });
  const formatted = run();
  assert.equal(formatted.status, 0, formatted.stdout + formatted.stderr);
});

test("PR checkout uses the same lint baseline and changed files at depth two", (t) => {
  const { directory, git, head, base } = fixture(t);
  git("branch", "topic", head);
  git("checkout", "-qb", "main", base);
  git("commit", "--allow-empty", "-qm", "advance base");
  const parent = git("rev-parse", "HEAD");
  git("checkout", "-qb", "pr-merge");
  git("merge", "--no-ff", "-qm", "merge", "topic");
  const merge = git("rev-parse", "HEAD");
  git("checkout", "-q", "main");
  git("commit", "--allow-empty", "-qm", "advance after merge");
  const origin = join(directory, "origin.git");
  git("clone", "--bare", ".", origin);
  // PR_BASE stays behind the merge's first parent, as GitHub's event snapshot can.
  const vars = { ...env, EVENT_NAME: "pull_request", BASE_REF: "main", PR_HEAD: head, PR_BASE: base, GITHUB_SHA: merge };
  const checkout = workflow.split("  static_checks:\n")[1].split("      - name: Mark workspace safe")[0];
  assert.match(checkout, /fetch-depth: .*github.event_name == 'pull_request' && 2 \|\| 0/);
  assert.match(checkout, /continue-on-error: .*github.event_name == 'pull_request'/);
  assert.match(checkout, /steps\.checkout\.outcome == 'success'/);
  assert.match(checkout, /steps\.history\.outcome != 'success'/);
  for (const depth of [0, 2, 1]) {
    const cwd = join(directory, "clone-" + depth);
    git("clone", ...(depth ? ["--depth", String(depth)] : []), "-b", "pr-merge", "file://" + origin, cwd);
    const run = (name, overrides = {}) => {
      const outputFile = join(cwd, "result-output");
      writeFileSync(outputFile, "");
      const result = spawnSync("bash", ["-c", script(name)], {
        cwd, env: { ...vars, GITHUB_ENV: join(cwd, "result"), GITHUB_OUTPUT: outputFile, ...overrides }, encoding: "utf8",
      });
      result.outputFile = outputFile;
      return result;
    };
    const check = run("Validate PR history");
    assert.notEqual(run("Validate PR history", { GITHUB_SHA: head }).status, 0);
    if (depth === 1) {
      assert.notEqual(check.status, 0);
      assert.notEqual(run("Resolve base SHA").status, 0);
      git("-C", cwd, "fetch", "--unshallow", "origin", "main:refs/remotes/origin/main");
    } else {
      assert.equal(check.status, 0, check.stderr);
    }
    assert.notEqual(run("Validate PR history", { PR_HEAD: parent }).status, 0);
    assert.notEqual(run("Resolve base SHA", { PR_HEAD: parent }).status, 0);
    const result = run("Resolve base SHA");
    assert.equal(result.status, 0, result.stderr);
    assert.equal(readFileSync(join(cwd, "result"), "utf8").trim(), "BASE_SHA=" + parent);
    assert.equal(readFileSync(result.outputFile, "utf8"), `sha=${parent}\n`);
    assert.equal(git("-C", cwd, "diff", "--name-only", parent + "...HEAD"), "apps/backend/feature.go");
    const count = Number(git("-C", cwd, "rev-list", "--count", "HEAD"));
    assert.equal(count, depth === 2 ? 3 : 5);
    t.diagnostic(`depth=${depth} merge=${merge} base=${parent} commits=${count} changed=apps/backend/feature.go`);
    const format = () => spawnSync("bash", ["-c", script("Check gofmt").replaceAll("${{ github.sha }}", merge)], {
      cwd: join(cwd, "apps/backend"), env: { ...env, BASE_SHA: parent }, encoding: "utf8",
    });
    assert.equal(format().status, 1);
    execFileSync("gofmt", ["-w", "apps/backend/feature.go"], { cwd, env });
    assert.equal(format().status, 0);
  }
});

test("PR lint covers changed packages, and everything for other events or lint config changes", (t) => {
  const { directory, git } = fixture(t);
  const backend = join(directory, "apps/backend");
  const add = (path, content) => {
    mkdirSync(join(backend, path, ".."), { recursive: true });
    writeFileSync(join(backend, path), content);
  };
  const commit = () => {
    git("add", "-A");
    git("commit", "-qm", "change");
    return git("rev-parse", "HEAD");
  };
  add("go.mod", "module fixture\n\ngo 1.26\n");
  add("gone/gone.go", "package gone\n");
  add("untouched/untouched.go", "package untouched\n");
  const before = commit();

  const bin = join(directory, "bin");
  mkdirSync(bin);
  writeFileSync(join(bin, "golangci-lint"), '#!/bin/sh\nprintf "%s\\n" "$@" > "$LINT_ARGS"\n', { mode: 0o755 });
  const lint = (from, event = "pull_request") => {
    const argsFile = join(directory, "lint-args");
    rmSync(argsFile, { force: true });
    const command = script("Run golangci-lint").replaceAll("${{ github.sha }}", git("rev-parse", "HEAD"));
    const result = spawnSync("bash", ["-c", command], {
      cwd: backend, encoding: "utf8",
      env: {
        ...env, PATH: `${bin}:${env.PATH}`, LINT_ARGS: argsFile, EVENT_NAME: event,
        BASE_SHA: from, GOMAXPROCS: "2", GOFLAGS: "",
      },
    });
    assert.equal(result.status, 0, result.stdout + result.stderr);
    let args;
    try { args = readFileSync(argsFile, "utf8").split("\n"); } catch { return []; }
    return args.slice(1, args.findIndex((arg) => arg.startsWith("--new-from-rev=")));
  };

  add("changed/changed.go", "package changed\n");
  add("tagged/tagged_test.go", "//go:build e2e\n\npackage tagged\n");
  add("other/other_windows.go", "package other\n");
  add("changed/testdata/sample.go", "package sample\n");
  add("broken/broken_test.go", "//go:build e2e &&\n\npackage broken\n");
  rmSync(join(backend, "gone"), { recursive: true });
  const changed = commit();
  assert.deepEqual(lint(before), ["./broken", "./changed", "./tagged"]);
  for (const event of ["push", "merge_group", "workflow_dispatch"]) {
    assert.deepEqual(lint(before, event), ["./..."], event);
  }

  add("changed/changed.go", "package changed\n\nconst Name = 1\n");
  const edited = commit();
  assert.deepEqual(lint(changed), ["./changed", "./tagged"], "the tagged harness follows any Go change");

  add("notes.sql", "SELECT 1;\n");
  commit();
  assert.deepEqual(lint(edited), []);

  add(".golangci.yml", "version: \"2\"\n");
  commit();
  assert.deepEqual(lint(changed), ["./..."]);

  git("rm", "-q", "apps/backend/.golangci.yml");
  commit();
  const configured = git("rev-parse", "HEAD");
  add("go.mod", "module fixture\n\ngo 1.26.0\n");
  commit();
  assert.deepEqual(lint(configured), ["./..."]);
});
