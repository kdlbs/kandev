import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { createHash } from "node:crypto";
import {
  chmodSync,
  cpSync,
  existsSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  realpathSync,
  rmSync,
  symlinkSync,
  writeFileSync,
} from "node:fs";
import os from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";
import test from "node:test";

import { consumers } from "./ci-web-dependencies.mjs";
import { createTimingSnapshot } from "./frontend-timings.mjs";
import {
  analyzeAmbiguousImports,
  analyzeCandidate,
  analyzeShardReports,
  buildWebGraph,
  collectNativeQueries,
  compareProjectTrees,
  extractJobEvidence,
  loadShardArtifacts,
  projectCosts,
  replayPrSample,
  runNativeQuery,
  summarizeGroup,
  verifyCumulativeCandidate,
} from "./affected-vitest.mjs";

const REPO_ROOT = path.resolve(fileURLToPath(new URL("../..", import.meta.url)));
const REAL_WEB_ROOT = path.join(REPO_ROOT, "apps", "web");
const SHA_A = "a".repeat(64);
const SHA_B = "a".repeat(64);

function sha256(value) {
  return createHash("sha256").update(value).digest("hex");
}

function hashFile(file) {
  return sha256(readFileSync(file));
}

function writeFile(file, content) {
  mkdirSync(path.dirname(file), { recursive: true });
  writeFileSync(file, content);
}

function fixtureGitEnvironment(baseEnv = process.env) {
  const env = { ...baseEnv };
  for (const key of Object.keys(env)) {
    if (key.startsWith("GIT_")) delete env[key];
  }
  Object.assign(env, {
    GIT_AUTHOR_NAME: "Fixture",
    GIT_AUTHOR_EMAIL: "fixture@example.org",
    GIT_COMMITTER_NAME: "Fixture",
    GIT_COMMITTER_EMAIL: "fixture@example.org",
    GIT_TERMINAL_PROMPT: "0",
    GIT_CONFIG_GLOBAL: "/dev/null",
    GIT_CONFIG_NOSYSTEM: "1",
  });
  return env;
}

function runGit(cwd, args) {
  const result = spawnSync("git", ["-C", cwd, ...args], {
    encoding: "utf8",
    env: fixtureGitEnvironment(),
  });
  if (result.status !== 0) throw new Error(`git ${args.join(" ")}: ${result.stderr}`);
  return result.stdout.trim();
}

function makeTemp(prefix) {
  const dir = mkdtempSync(path.join(os.tmpdir(), prefix));
  try {
    chmodSync(dir, 0o700);
  } catch {
    // Best effort.
  }
  return dir;
}

function symlinkModules(webRoot, fixtureRoot) {
  const nodeModules = path.join(webRoot, "node_modules");
  mkdirSync(path.dirname(nodeModules), { recursive: true });
  if (!existsSync(nodeModules)) {
    symlinkSync(realpathSync(path.join(REAL_WEB_ROOT, "node_modules")), nodeModules, "dir");
  }
  const appsNodeModules = path.join(fixtureRoot, "apps", "node_modules");
  mkdirSync(path.dirname(appsNodeModules), { recursive: true });
  if (!existsSync(appsNodeModules)) {
    symlinkSync(realpathSync(path.join(REPO_ROOT, "apps", "node_modules")), appsNodeModules, "dir");
  }
}

function initFixtureGit(root, files) {
  mkdirSync(root, { recursive: true });
  runGit(root, ["init", "-q"]);
  runGit(root, ["config", "user.name", "Fixture"]);
  runGit(root, ["config", "user.email", "fixture@example.org"]);
  for (const [relative, content] of Object.entries(files)) writeFile(path.join(root, relative), content);
  runGit(root, ["add", "."]);
  runGit(root, ["commit", "-qm", "base"]);
  return runGit(root, ["rev-parse", "HEAD"]);
}

function makeMergeCommit(root, base, head, message = "merge") {
  const tree = runGit(root, ["rev-parse", `${head}^{tree}`]);
  return runGit(root, ["commit-tree", tree, "-p", base, "-p", head, "-m", message]);
}

function createMultiProjectFixture() {
  const root = makeTemp("kandev-affected-vitest-native-");
  const apps = path.join(root, "apps");
  const web = path.join(apps, "web");
  writeFile(path.join(apps, "tsconfig.json"), JSON.stringify({ compilerOptions: { target: "ES2022", module: "ESNext" } }, null, 2));
  writeFile(path.join(web, "package.json"), JSON.stringify({ name: "fixture-web", private: true, type: "module" }, null, 2));
  writeFile(
    path.join(web, "tsconfig.json"),
    JSON.stringify(
      {
        compilerOptions: {
          target: "ES2022",
          module: "ESNext",
          moduleResolution: "bundler",
          strict: true,
          noEmit: true,
          resolveJsonModule: true,
          allowJs: true,
          jsx: "react-jsx",
          baseUrl: ".",
          paths: { "@/*": ["./*"] },
        },
        include: ["src/**/*.ts", "vitest.config.ts"],
      },
      null,
      2,
    ),
  );
  writeFile(
    path.join(web, "vitest.config.ts"),
    `import { defineConfig } from "vitest/config";

export default defineConfig({
  resolve: { alias: { "@": new URL(".", import.meta.url).pathname } },
  test: {
    projects: [
      { extends: true, test: { name: "node", include: ["src/**/*.node.test.ts"], environment: "node" } },
      { extends: true, test: { name: "browser", include: ["src/**/*.browser.test.ts"], environment: "node" } },
      { extends: true, test: { name: "browser-locales", include: ["src/**/*.locales.test.ts"], environment: "node" } },
    ],
  },
});
`,
  );
  symlinkModules(web, root);
  const baseFiles = {
    "apps/web/src/leaf.ts": "export const value = 1;\n",
    "apps/web/src/middle.ts": 'import { value } from "./leaf";\nexport const middleValue = value + 1;\n',
    "apps/web/src/old.ts": 'import { value } from "./leaf";\nexport const oldValue = value;\n',
    "apps/web/src/alias.ts": 'export { value } from "@/src/leaf";\n',
    "apps/web/src/lazy.ts": 'export function loadLeaf() {\n  return import("./leaf");\n}\n',
    "apps/web/src/middle.node.test.ts": 'import { middleValue } from "./middle";\nit("middle", () => { expect(middleValue).toBeGreaterThan(0); });\n',
    "apps/web/src/old.node.test.ts": 'import { oldValue } from "./old";\nit("old", () => { expect(oldValue).toBeGreaterThan(0); });\n',
    "apps/web/src/alias.browser.test.ts": 'import { value } from "./alias";\nit("alias", () => { expect(value).toBeGreaterThan(0); });\n',
    "apps/web/src/lazy.locales.test.ts": 'import { loadLeaf } from "./lazy";\nit("lazy", () => { expect(typeof loadLeaf).toBe("function"); });\n',
    "apps/web/src/unrelated.node.test.ts": 'it("unrelated", () => { expect(true).toBe(true); });\n',
  };
  initFixtureGit(root, baseFiles);
  const base = runGit(root, ["rev-parse", "HEAD"]);

  // Update 1: change only the leaf source.
  writeFile(path.join(root, "apps/web/src/leaf.ts"), "export const value = 2;\n");
  runGit(root, ["add", "."]);
  runGit(root, ["commit", "-qm", "update 1"]);
  const head1 = runGit(root, ["rev-parse", "HEAD"]);
  const merge1 = makeMergeCommit(root, base, head1, "merge 1");

  // Update 2: change leaf again, remove the old edge, add and edit tests.
  writeFile(path.join(root, "apps/web/src/leaf.ts"), "export const value = 3;\n");
  writeFile(path.join(root, "apps/web/src/old.ts"), 'export const oldValue = 42;\n');
  writeFile(path.join(root, "apps/web/src/leaf.node.test.ts"), 'import { value } from "./leaf";\nit("leaf", () => { expect(value).toBe(3); });\n');
  writeFile(
    path.join(root, "apps/web/src/middle.node.test.ts"),
    'import { middleValue } from "./middle";\nit("middle updated", () => { expect(middleValue).toBeGreaterThan(0); });\n',
  );
  runGit(root, ["add", "."]);
  runGit(root, ["commit", "-qm", "update 2"]);
  const head2 = runGit(root, ["rev-parse", "HEAD"]);
  const merge2 = makeMergeCommit(root, base, head2, "merge 2");
  return { root, webRoot: web, base, head1, head2, merge1, merge2 };
}

function minimalCatalog(webRoot, pathsByProject) {
  const entries = [];
  for (const [project, paths] of Object.entries(pathsByProject)) {
    for (const relative of paths) {
      const absolute = path.join(webRoot, relative);
      entries.push({
        identity: `${project}:${relative}`,
        project,
        path: relative,
        contentHash: hashFile(absolute),
      });
    }
  }
  entries.sort((left, right) => left.identity.localeCompare(right.identity));
  return entries;
}

function makeCatalogFromTiming(pairs) {
  const entries = new Map();
  for (const pair of pairs) {
    for (const item of pair?.timing?.allocation?.assigned ?? []) {
      const [project, ...rest] = item.identity.split(":");
      entries.set(item.identity, {
        identity: item.identity,
        project,
        path: rest.join(":"),
        contentHash: item.contentHash,
      });
    }
  }
  return [...entries.values()].sort((left, right) => left.identity.localeCompare(right.identity));
}

function makeSnapshot(overrides = {}) {
  return {
    schema: "kandev.frontend-timing-snapshot/v1",
    sourceSha: "b".repeat(40),
    runId: "100",
    attempt: "1",
    compatibilityHash: "c".repeat(64),
    mode: "profile",
    profile: null,
    profileProducer: null,
    digest: "d".repeat(64),
    ...overrides,
  };
}

test("native-candidate unions both trees per project and verifies cumulative merge identities", async () => {
  const fixture = createMultiProjectFixture();
  try {
    const baseContentsFor = (base, changes) => {
      const contents = {};
      for (const change of changes) {
        if (change.status === "A") continue;
        const repoPath = change.oldPath ?? change.path;
        contents[repoPath] = runGit(fixture.root, ["show", `${base}:${repoPath}`]);
      }
      return contents;
    };
    const expectedIdentity = (project, webPath) => `${project}:${webPath}`;

    const event1 = {
      pull_request: {
        base: { sha: fixture.base },
        head: { sha: fixture.head1 },
        draft: true,
      },
    };
    const candidateDraft1 = verifyCumulativeCandidate({
      repoRoot: fixture.root,
      eventName: "pull_request",
      event: event1,
      merge: fixture.merge1,
    });
    const event1Ready = structuredClone(event1);
    event1Ready.pull_request.draft = false;
    const candidateReady1 = verifyCumulativeCandidate({
      repoRoot: fixture.root,
      eventName: "pull_request",
      event: event1Ready,
      merge: fixture.merge1,
    });
    for (const candidate of [candidateDraft1, candidateReady1]) {
      assert.equal(candidate.verified, true);
      assert.equal(candidate.mode, "candidate");
      assert.deepEqual(candidate.changedPaths, ["apps/web/src/leaf.ts"]);
      assert.equal(candidate.tree, runGit(fixture.root, ["rev-parse", `${fixture.merge1}^{tree}`]));
    }
    assert.equal(candidateDraft1.draft, true);
    assert.equal(candidateReady1.draft, false);

    runGit(fixture.root, ["checkout", "-f", fixture.merge1]);
    const baseContents1 = baseContentsFor(fixture.base, candidateDraft1.changes);
    const native1 = await runNativeQuery({
      webRoot: fixture.webRoot,
      related: [path.join(fixture.webRoot, "src/leaf.ts")],
      timeoutMs: 120_000,
      maxOldSpaceMb: 2048,
    });
    assert.equal(native1.status, "ok", native1.error ?? "");
    const catalog1 = native1.catalog;
    assert.equal(catalog1.count, 5);
    assert.deepEqual(catalog1.byProject, { node: 3, browser: 1, "browser-english": 0, "browser-locales": 1 });
    assert.equal(native1.queries[0].status, "ok");
    assert.ok(native1.queries[0].related.every((value) => path.isAbsolute(value)));
    const changed = await runNativeQuery({ webRoot: fixture.webRoot, changed: fixture.base });
    assert.equal(changed.status, "ok", changed.error);
    assert.deepEqual(changed.queries[0].related, native1.queries[0].related);
    assert.deepEqual(changed.queries[0].matches, native1.queries[0].matches);
    const analysis1 = analyzeCandidate({
      webRoot: fixture.webRoot,
      candidate: candidateDraft1,
      baseContents: baseContents1,
      native: native1,
    });
    const expectedUpdate1 = [
      expectedIdentity("node", "src/middle.node.test.ts"),
      expectedIdentity("node", "src/old.node.test.ts"),
      expectedIdentity("browser", "src/alias.browser.test.ts"),
      expectedIdentity("browser-locales", "src/lazy.locales.test.ts"),
    ].sort();
    assert.deepEqual(analysis1.proposal.conservativeMatches, expectedUpdate1);
    assert.deepEqual(analysis1.native.matches, expectedUpdate1);
    const mandatory = ["node:src/unrelated.node.test.ts"];
    const compared = analyzeCandidate({
      webRoot: fixture.webRoot, candidate: candidateDraft1, baseContents: baseContents1,
      native: native1, changed, baseCatalog: catalog1.entries, policy: { version: 1, mandatory },
    });
    assert.deepEqual(compared.proposal.changedMatches, expectedUpdate1);
    assert.deepEqual(compared.proposal.conservativeMatches, [...expectedUpdate1, ...mandatory].sort());
    assert.deepEqual(compared.reasons.map(reason => reason.code), ["selection-is-full"]);
    assert.equal(analysis1.proposal.mode, "narrowed");
    assert.deepEqual(analysis1.proposal.reasons, []);
    assert.equal(analysis1.hostImporter.status, "proven-disjoint");
    assert.deepEqual(analysis1.proposal.selected, expectedUpdate1);
    const hashes1 = Object.fromEntries(analysis1.catalog.entries.map((entry) => [entry.identity, entry.contentHash]));
    const expectedHashes1 = {
      [expectedIdentity("node", "src/middle.node.test.ts")]: hashFile(path.join(fixture.webRoot, "src/middle.node.test.ts")),
      [expectedIdentity("node", "src/old.node.test.ts")]: hashFile(path.join(fixture.webRoot, "src/old.node.test.ts")),
      [expectedIdentity("node", "src/unrelated.node.test.ts")]: hashFile(path.join(fixture.webRoot, "src/unrelated.node.test.ts")),
      [expectedIdentity("browser", "src/alias.browser.test.ts")]: hashFile(path.join(fixture.webRoot, "src/alias.browser.test.ts")),
      [expectedIdentity("browser-locales", "src/lazy.locales.test.ts")]: hashFile(path.join(fixture.webRoot, "src/lazy.locales.test.ts")),
    };
    assert.deepEqual(hashes1, expectedHashes1);

    const event2 = {
      pull_request: {
        base: { sha: fixture.base },
        head: { sha: fixture.head2 },
        draft: false,
      },
    };
    const candidate2 = verifyCumulativeCandidate({
      repoRoot: fixture.root,
      eventName: "pull_request",
      event: event2,
      merge: fixture.merge2,
    });
    assert.equal(candidate2.verified, true);
    assert.deepEqual(candidate2.changedPaths, [
      "apps/web/src/leaf.node.test.ts",
      "apps/web/src/leaf.ts",
      "apps/web/src/middle.node.test.ts",
      "apps/web/src/old.ts",
    ]);
    runGit(fixture.root, ["checkout", "-f", fixture.merge2]);
    const baseContents2 = baseContentsFor(fixture.base, candidate2.changes);
    const changed2 = await runNativeQuery({ webRoot: fixture.webRoot, changed: fixture.base });
    assert.equal(changed2.status, "ok", changed2.error);
    assert.deepEqual(changed2.queries[0].related, candidate2.changedPaths.map(p => path.join(fixture.root, p)).sort());
    const native2 = await runNativeQuery({
      webRoot: fixture.webRoot,
      related: candidate2.changedPaths
        .filter((repoPath) => repoPath.startsWith("apps/web/"))
        .map((repoPath) => path.join(fixture.root, repoPath)),
      timeoutMs: 120_000,
      maxOldSpaceMb: 2048,
    });
    assert.equal(native2.status, "ok", native2.error ?? "");
    const analysis2 = analyzeCandidate({
      webRoot: fixture.webRoot,
      candidate: candidate2,
      baseContents: baseContents2,
      native: native2,
    });
    const expectedUpdate2 = [
      expectedIdentity("node", "src/leaf.node.test.ts"),
      expectedIdentity("node", "src/middle.node.test.ts"),
      expectedIdentity("node", "src/old.node.test.ts"),
      expectedIdentity("browser", "src/alias.browser.test.ts"),
      expectedIdentity("browser-locales", "src/lazy.locales.test.ts"),
    ].sort();
    assert.deepEqual(analysis2.proposal.conservativeMatches, expectedUpdate2);
    assert.deepEqual(analysis2.native.matches, expectedUpdate2);
    assert.equal(analysis2.proposal.mode, "narrowed");
    assert.deepEqual(analysis2.proposal.selected, expectedUpdate2);
    assert.equal(analysis2.catalog.count, 6);
    const hashByIdentity = Object.fromEntries(analysis2.catalog.entries.map((entry) => [entry.identity, entry.contentHash]));
    assert.equal(
      hashByIdentity[expectedIdentity("node", "src/middle.node.test.ts")],
      hashFile(path.join(fixture.webRoot, "src/middle.node.test.ts")),
    );
    assert.equal(
      hashByIdentity[expectedIdentity("node", "src/leaf.node.test.ts")],
      hashFile(path.join(fixture.webRoot, "src/leaf.node.test.ts")),
    );
    assert.notEqual(
      hashByIdentity[expectedIdentity("node", "src/middle.node.test.ts")],
      expectedHashes1[expectedIdentity("node", "src/middle.node.test.ts")],
    );
  } finally {
    rmSync(fixture.root, { recursive: true, force: true });
  }
});

function sampleModule(identity, tests, options = {}) {
  const failedTest = tests.some((entry) => entry.status === "failed");
  return {
    identity,
    contentHash: options.contentHash ?? sha256(identity),
    state: options.state ?? (failedTest ? "failed" : "passed"),
    durationMs: options.durationMs ?? 10,
    tests: tests.map((entry) => ({
      fullName: entry.fullName,
      status: entry.status,
      retryCount: entry.retryCount ?? 0,
      flaky: entry.flaky ?? false,
    })),
  };
}

function buildReportPairSet({
  shards,
  sourceSha = "b".repeat(40),
  runId = "100",
  attempt = "1",
  snapshotDigest = "d".repeat(64),
  profileProducer = { runId: "90", attempt: "1" },
  planDigest = "e".repeat(64),
  mode = "profile",
  webRoot = "/workspace/apps/web",
  timingReasons = null,
  snapshotOverride = null,
}) {
  const catalogEntries = [];
  const pairs = [1, 2].map((shard) => {
    const modules = shards[shard] ?? [];
    const assigned = modules.map((module) => {
      const [project, ...rest] = module.identity.split(":");
      const relativePath = rest.join(":");
      catalogEntries.push({
        identity: module.identity,
        project,
        path: relativePath,
        contentHash: module.contentHash,
      });
      return {
        identity: module.identity,
        contentHash: module.contentHash,
        estimateMs: module.durationMs,
        estimateSource: "profile",
        shard,
      };
    });
    const completed = modules.map((module) => ({
      identity: module.identity,
      contentHash: module.contentHash,
      state: module.state,
      durationMs: module.durationMs,
      tests: module.tests.map((testCase) => ({ ...testCase })),
    }));
    const failed = modules.some(
      (module) =>
        module.state === "failed" || module.tests.some((testCase) => testCase.status === "failed"),
    );
    const timingReason = timingReasons?.[shard] ?? (failed ? "failed" : "passed");
    const timing = {
      schema: "kandev.frontend-timing-report/v1",
      sourceSha,
      runId,
      attempt,
      shard,
      shardCount: 2,
      reason: timingReason,
      snapshot: {
        digest: snapshotDigest,
        runId,
        attempt,
        profileProducer,
      },
      allocation: {
        mode,
        planDigest,
        assigned,
      },
      completed,
      unhandledErrorCount: 0,
    };
    const testResults = modules.map((module) => {
      const relativePath = module.identity.split(":").slice(1).join(":");
      const hasFailures =
        module.state === "failed" || module.tests.some((testCase) => testCase.status === "failed");
      return {
        name: path.join(webRoot, relativePath),
        status: hasFailures ? "failed" : "passed",
        assertionResults: module.tests.map((testCase) => ({
          fullName: testCase.fullName,
          status: testCase.status,
        })),
      };
    });
    const native = {
      success: !failed,
      numFailedTests: modules.reduce(
        (total, module) => total + module.tests.filter((testCase) => testCase.status === "failed").length,
        0,
      ),
      numTotalTests: modules.reduce((total, module) => total + module.tests.length, 0),
      testResults,
    };
    if (snapshotOverride && shard in snapshotOverride) {
      timing.snapshot = { ...timing.snapshot, ...snapshotOverride[shard] };
    }
    return { timing, native };
  });
  const catalog = [...new Map(catalogEntries.map((entry) => [entry.identity, entry])).values()].sort(
    (left, right) => left.identity.localeCompare(right.identity),
  );
  const snapshot = entrySnapshot({
    sourceSha,
    runId,
    attempt,
    snapshotDigest,
    profileProducer,
  });
  return { pairs, catalog, snapshot };
}

function entrySnapshot({ sourceSha, runId, attempt, snapshotDigest, profileProducer }) {
  return {
    schema: "kandev.frontend-timing-snapshot/v1",
    sourceSha,
    runId,
    attempt,
    compatibilityHash: "c".repeat(64),
    mode: "profile",
    profile: null,
    profileProducer,
    digest: snapshotDigest,
  };
}

test("seeded-misses preserves repeated failures, collection failures, recoveries and incomplete joins", () => {
  const catalogEntries = [
    "node:src/selected.test.ts",
    "node:src/unrelated.test.ts",
    "node:src/collect.test.ts",
    "node:src/recovery.test.ts",
    "node:src/skipped.test.ts",
  ];
  const shards = {
    1: [
      sampleModule("node:src/selected.test.ts", [
        { fullName: "selected suite passes", status: "passed" },
        { fullName: "selected suite skipped", status: "skipped" },
      ]),
      sampleModule("node:src/skipped.test.ts", [
        { fullName: "todo case", status: "todo" },
        { fullName: "pending case", status: "pending" },
      ]),
    ],
    2: [
      sampleModule("node:src/unrelated.test.ts", [
        { fullName: "repeated title", status: "failed" },
        { fullName: "repeated title", status: "failed" },
        { fullName: "repeated title", status: "passed" },
      ]),
      sampleModule("node:src/collect.test.ts", [], { state: "failed" }),
      sampleModule("node:src/recovery.test.ts", [
        {
          fullName: "recovered after retry",
          status: "passed",
          retryCount: 2,
          flaky: true,
        },
      ]),
    ],
  };
  const fixture = buildReportPairSet({ shards });
  const selection = {
    native: ["node:src/selected.test.ts"],
    conservative: ["node:src/selected.test.ts"],
  };
  const expected = {};
  const original = analyzeShardReports({
    pairs: fixture.pairs,
    snapshot: fixture.snapshot,
    expected,
    catalog: fixture.catalog,
    selection,
  });
  assert.equal(original.complete, true, JSON.stringify(original.unknowns));
  assert.equal(original.successful, false);
  assert.equal(original.runFailed, true);
  assert.equal(original.verdict, "missed-failure");
  assert.equal(original.counts.failedModulesWithoutCases, 1);
  assert.equal(original.counts.outcomes.failed, 2);
  assert.equal(original.counts.outcomes.passed, 3);
  assert.equal(original.counts.outcomes.skipped, 1);
  assert.equal(original.counts.outcomes.pending, 1);
  assert.equal(original.counts.outcomes.todo, 1);
  assert.equal(original.missedFailures.length, 3);
  assert.deepEqual(
    original.missedFailures.map((item) => ({
      identity: item.identity,
      fullName: item.fullName,
      status: item.status,
      kind: item.kind ?? "test",
    })),
    [
      { identity: "node:src/collect.test.ts", fullName: null, status: "failed", kind: "module" },
      { identity: "node:src/unrelated.test.ts", fullName: "repeated title", status: "failed", kind: "test" },
      { identity: "node:src/unrelated.test.ts", fullName: "repeated title", status: "failed", kind: "test" },
    ],
  );
  assert.equal(original.excludedRecoveries.length, 1);
  assert.equal(original.excludedRecoveries[0].fullName, "recovered after retry");
  assert.equal(original.excludedRecoveries[0].retryCount, 2);
  assert.equal(original.excludedRecoveries[0].flaky, true);
  assert.deepEqual(original.proposals.native.missedTerminalFailures, original.proposals.conservative.missedTerminalFailures);
  assert.equal(original.promotionEligible, false);

  const fallback = analyzeShardReports({
    ...fixture, selection: { native: catalogEntries, changed: [], conservative: catalogEntries },
  });
  assert.equal(fallback.proposals.changed.missedTerminalFailures.length, 3);
  assert.equal(fallback.proposals.changed.excludedRecoveries.length, 1);
  assert.deepEqual(fallback.proposals.conservative.missedTerminalFailures, []);
  const invalidCases = [
    {
      name: "removed shard",
      mutate: (pairs) => [pairs[0], null],
      code: "missing-shard",
    },
    {
      name: "missing shard",
      mutate: (pairs) => [pairs[0]],
      code: "missing-shard",
    },
    {
      name: "duplicate shard",
      mutate: (pairs) => [pairs[0], structuredClone(pairs[0])],
      code: "duplicate-shard",
    },
    {
      name: "mixed attempt",
      mutate: (pairs) => {
        const next = structuredClone(pairs);
        next[1].timing.attempt = "2";
        return next;
      },
      code: "stale-or-mixed-attempt",
    },
    {
      name: "cancelled",
      mutate: (pairs) => pairs,
      metadata: { cancelled: true },
      code: "cancelled-attempt",
    },
    {
      name: "unhandled error",
      mutate: (pairs) => {
        const next = structuredClone(pairs);
        next[1].timing.unhandledErrorCount = 1;
        return next;
      },
      code: "unhandled-errors",
    },
    {
      name: "timing mismatch",
      mutate: (pairs) => {
        const next = structuredClone(pairs);
        next[1].native.testResults[0].assertionResults[0].status = "passed";
        return next;
      },
      code: "native-timing-outcome-mismatch",
    },
    {
      name: "stale snapshot",
      mutate: (pairs) => {
        const next = structuredClone(pairs);
        next[0].timing.snapshot.digest = "f".repeat(64);
        return next;
      },
      code: "snapshot-provenance-mismatch",
    },
    {
      name: "content hash mismatch",
      mutate: (pairs) => {
        const next = structuredClone(pairs);
        next[0].timing.completed[0].contentHash = "f".repeat(64);
        return next;
      },
      code: "completed-not-assigned",
    },
  ];
  for (const invalidCase of invalidCases) {
    const pairs = invalidCase.mutate(structuredClone(fixture.pairs));
    const result = analyzeShardReports({
      pairs,
      snapshot: fixture.snapshot,
      expected,
      catalog: fixture.catalog,
      selection,
      metadata: invalidCase.metadata,
    });
    assert.equal(result.complete, false, invalidCase.name);
    assert.equal(result.verdict, "inconclusive", invalidCase.name);
    assert.equal(result.missedFailures, null, invalidCase.name);
    assert.equal(result.proposals.conservative.missedTerminalFailures, null, invalidCase.name);
    assert.equal(result.proposals.native.missedTerminalFailures, null, invalidCase.name);
    assert.ok(
      result.unknowns.some((unknown) => unknown.code === invalidCase.code),
      `${invalidCase.name}: ${JSON.stringify(result.unknowns)}`,
    );
  }

  // Restoring the complete matching attempt resolves all uncertainty.
  const restored = analyzeShardReports({
    pairs: structuredClone(fixture.pairs),
    snapshot: fixture.snapshot,
    expected,
    catalog: fixture.catalog,
    selection,
  });
  assert.equal(restored.complete, true);
  assert.deepEqual(restored.missedFailures, original.missedFailures);
  assert.deepEqual(restored.excludedRecoveries, original.excludedRecoveries);

  const passingFixture = buildReportPairSet({
    shards: {
      1: [sampleModule("node:src/a.test.ts", [{ fullName: "a passes", status: "passed" }])],
      2: [sampleModule("node:src/b.test.ts", [{ fullName: "b passes", status: "passed" }])],
    },
  });
  const passingSelection = {
    native: ["node:src/a.test.ts"],
    conservative: ["node:src/a.test.ts"],
  };
  const hookPairs = structuredClone(passingFixture.pairs);
  const hookModule = hookPairs[1].timing.completed.find((module) => module.identity === "node:src/b.test.ts");
  hookModule.state = "failed";
  hookPairs[1].timing.reason = "failed";
  const hookNative = hookPairs[1].native.testResults.find((result) => result.name.endsWith("src/b.test.ts"));
  hookNative.status = "failed";
  hookPairs[1].native.success = false;
  hookPairs[1].native.numFailedTestSuites = 1;
  const hookResult = analyzeShardReports({
    pairs: hookPairs,
    snapshot: passingFixture.snapshot,
    catalog: passingFixture.catalog,
    selection: passingSelection,
  });
  assert.equal(hookResult.complete, true, JSON.stringify(hookResult.unknowns));
  assert.equal(hookResult.runFailed, true);
  assert.equal(hookResult.verdict, "missed-failure");
  assert.equal(hookResult.missedFailures.length, 1);
  assert.deepEqual(
    {
      identity: hookResult.missedFailures[0].identity,
      fullName: hookResult.missedFailures[0].fullName,
      kind: hookResult.missedFailures[0].kind,
    },
    { identity: "node:src/b.test.ts", fullName: null, kind: "module" },
  );
  assert.equal(hookResult.counts.moduleFailures, 1);
  assert.equal(hookResult.promotionEligible, false);

  const recoveryPairs = structuredClone(passingFixture.pairs);
  const recoveryTest = recoveryPairs[1].timing.completed.find((module) => module.identity === "node:src/b.test.ts").tests[0];
  recoveryTest.retryCount = 1;
  recoveryTest.flaky = true;
  const recoveryResult = analyzeShardReports({
    pairs: recoveryPairs,
    snapshot: passingFixture.snapshot,
    catalog: passingFixture.catalog,
    selection: passingSelection,
  });
  assert.equal(recoveryResult.complete, true);
  assert.equal(recoveryResult.excludedRecoveries.length, 1);
  assert.equal(recoveryResult.verdict, "excluded-recovery");
  assert.equal(recoveryResult.promotionEligible, false);

  const nativeOnlyRecovery = analyzeShardReports({
    pairs: structuredClone(recoveryPairs),
    snapshot: passingFixture.snapshot,
    catalog: passingFixture.catalog,
    selection: {
      native: ["node:src/a.test.ts"],
      conservative: passingFixture.catalog.map((entry) => entry.identity),
    },
  });
  assert.equal(nativeOnlyRecovery.complete, true);
  assert.equal(nativeOnlyRecovery.excludedRecoveries.length, 1);
  assert.equal(nativeOnlyRecovery.verdict, "excluded-recovery");
  assert.equal(nativeOnlyRecovery.promotionEligible, false);

  const inconsistentPairs = structuredClone(passingFixture.pairs);
  const inconsistentTest = inconsistentPairs[1].timing.completed.find((module) => module.identity === "node:src/b.test.ts").tests[0];
  inconsistentTest.retryCount = 1;
  inconsistentTest.flaky = false;
  const inconsistentResult = analyzeShardReports({
    pairs: inconsistentPairs,
    snapshot: passingFixture.snapshot,
    catalog: passingFixture.catalog,
    selection: passingSelection,
  });
  assert.equal(inconsistentResult.complete, false);
  assert.equal(inconsistentResult.verdict, "inconclusive");
  assert.equal(inconsistentResult.missedFailures, null);
  assert.ok(inconsistentResult.unknowns.some((unknown) => unknown.code === "inconsistent-recovery-diagnostic"));
  assert.ok(inconsistentResult.outcomes.some((outcome) => outcome.retryCount === 1));
});

function costFixture() {
  const shards = {
    1: [
      sampleModule("node:src/a.test.ts", [{ fullName: "a", status: "passed" }], { durationMs: 1200 }),
      sampleModule("node:src/b.test.ts", [{ fullName: "b", status: "passed" }], { durationMs: 800 }),
    ],
    2: [
      sampleModule("node:src/c.test.ts", [{ fullName: "c", status: "passed" }], { durationMs: 1000 }),
      sampleModule("node:src/d.test.ts", [{ fullName: "d", status: "passed" }], { durationMs: 1000 }),
    ],
  };
  const fixture = buildReportPairSet({ shards });
  const run = {
    id: 100,
    run_attempt: 1,
    event: "pull_request",
    status: "completed",
    conclusion: "success",
    head_sha: "a".repeat(40),
    head_branch: "feature/test",
    html_url: "https://github.com/example/actions/runs/100",
    name: "Frontend Tests",
    created_at: "2026-12-22T00:00:00.000Z",
    run_started_at: "2026-12-22T00:00:01.000Z",
  };
  const jobs = {
    total_count: 2,
    jobs: [1, 2].map((shard) => ({
      id: 1000 + shard,
      name: `Frontend Tests (${shard}/2)`,
      status: "completed",
      conclusion: "success",
      started_at: "2026-12-22T00:00:10.000Z",
      completed_at: "2026-12-22T00:03:50.000Z",
      runner_name: `runner-${shard}`,
      labels: ["ubuntu-latest"],
      run_id: 100,
      run_attempt: 1,
      head_sha: "a".repeat(40),
      steps: [
        {
          name: "Cache pnpm store",
          status: "completed",
          conclusion: "success",
          started_at: "2026-12-22T00:00:11.000Z",
          completed_at: "2026-12-22T00:00:13.000Z",
        },
        {
          name: "Run tests",
          status: "completed",
          conclusion: "success",
          started_at: "2026-12-22T00:00:20.000Z",
          completed_at: "2026-12-22T00:03:40.000Z",
        },
      ],
    })),
  };
  // Both shard jobs run 220 seconds; each has a 200 second test step and 20
  // seconds of fixed setup.
  jobs.jobs[0].completed_at = "2026-12-22T00:03:50.000Z";
  jobs.jobs[1].completed_at = "2026-12-22T00:03:50.000Z";
  return { fixture, run, jobs };
}

test("replay-cost joins real report shapes and projects one/two jobs, negative savings and missing timing", () => {
  const { fixture, run, jobs } = costFixture();
  const evidence = analyzeShardReports({
    pairs: fixture.pairs,
    snapshot: fixture.snapshot,
    catalog: fixture.catalog,
    selection: {
      native: ["node:src/a.test.ts"],
      conservative: ["node:src/a.test.ts"],
    },
  });
  assert.equal(evidence.complete, true, JSON.stringify(evidence.unknowns));
  assert.equal(evidence.successful, true);
  assert.equal(evidence.verdict, "complete-no-misses");
  assert.equal(evidence.reconcile.valid, true);
  assert.equal(evidence.counts.completedModules, 4);
  assert.equal(evidence.counts.cases, 4);
  assert.deepEqual(
    evidence.shards.map((shard) => ({
      shard: shard.shard,
      assigned: shard.assigned,
      completed: shard.completed,
      timingTests: shard.timingTests,
      nativeFiles: shard.nativeFiles,
      nativeAssertions: shard.nativeAssertions,
    })),
    [
      { shard: 1, assigned: 2, completed: 2, timingTests: 2, nativeFiles: 2, nativeAssertions: 2 },
      { shard: 2, assigned: 2, completed: 2, timingTests: 2, nativeFiles: 2, nativeAssertions: 2 },
    ],
  );
  assert.equal(evidence.proposals.conservative.selectedModules, 1);
  assert.equal(evidence.proposals.conservative.observedCases, 1);
  assert.equal(evidence.proposals.conservative.excludedPasses.length, 3);
  assert.equal(evidence.proposals.conservative.missedTerminalFailures.length, 0);
  assert.equal(evidence.promotionEligible, true);

  const history = structuredClone(jobs.jobs);
  history[1].conclusion = "failure";
  history.push({ ...jobs.jobs[1], run_attempt: 2, id: 1003 });
  const partial = extractJobEvidence({ run: { ...run, run_attempt: 2 }, jobs: history });
  assert.equal(partial.available, false);
  assert.deepEqual(partial.actualJobs.map(job => [job.attempt, job.conclusion]), [[1, "success"], [1, "failure"], [2, "success"]]);
  assert.deepEqual([partial.shards[1].jobId, partial.shards[2].jobId], [1001, 1003]);
  const jobEvidence = extractJobEvidence({ run, jobs });
  assert.equal(jobEvidence.available, true);
  assert.equal(jobEvidence.actualJobs[0].combinedWaitSeconds, 10);
  assert.equal(jobEvidence.actualJobs[0].queueSeconds, null);
  const eligible = extractJobEvidence({ run, jobs, metadata: { eligibleAt: { 1001: "2026-12-22T00:00:07Z" } } });
  assert.equal(eligible.actualJobs[0].queueSeconds, 3);
  assert.equal(eligible.actualJobs[0].combinedWaitSeconds, null);
  assert.equal(jobEvidence.baselineRunnerSeconds, 440);
  assert.equal(jobEvidence.baselineTestStepSeconds, 400);
  assert.equal(jobEvidence.meanFixedSetupSeconds, 20);
  assert.equal(jobEvidence.actualJobs.length, 2);
  assert.equal(jobEvidence.actualJobs[0].runnerClass, "ubuntu-latest");
  assert.ok(jobEvidence.cacheEvidence.every((entry) => entry.executionSeconds === 2));
  assert.deepEqual(jobEvidence.actualJobs.map((job) => job.startedAt), [
    "2026-12-22T00:00:10.000Z",
    "2026-12-22T00:00:10.000Z",
  ]);

  const proposalFor = (selected, mode = "narrowed") => ({
    mode,
    selected,
    catalog: { count: 4 },
  });
  const oneJob = projectCosts({
    proposal: proposalFor(["node:src/a.test.ts"]),
    evidence,
    jobEvidence,
    analysisMs: 5000,
    catalogCount: 4,
  });
  assert.equal(oneJob.modeled.jobs, 1);
  assert.equal(oneJob.jobReduction, 1);
  assert.equal(oneJob.modeled.retainedWeightByShardMs[1], 1200);
  assert.equal(oneJob.modeled.retainedWeightByShardMs[2], 0);
  assert.equal(oneJob.modeled.testStepSeconds, 120);
  assert.equal(oneJob.modeled.fixedSetupSeconds, 20);
  assert.equal(oneJob.modeled.analysisSeconds, 5);
  assert.equal(oneJob.modeled.runnerSeconds, 145);
  assert.equal(oneJob.runnerTimeReductionSeconds, 295);
  assert.equal(oneJob.meaningfulReduction, true);
  assert.equal(oneJob.noLiveJobsSaved, true);
  assert.ok(oneJob.assumptions.some((assumption) => assumption.includes("average full workload")));

  const twoJobs = projectCosts({
    proposal: proposalFor(["node:src/a.test.ts", "node:src/c.test.ts"]),
    evidence,
    jobEvidence,
    analysisMs: 5000,
    catalogCount: 4,
  });
  assert.equal(twoJobs.modeled.jobs, 2);
  assert.equal(twoJobs.jobReduction, 0);
  assert.equal(twoJobs.modeled.testStepSeconds, 220);
  assert.equal(twoJobs.modeled.fixedSetupSeconds, 40);
  assert.equal(twoJobs.modeled.runnerSeconds, 265);
  assert.equal(twoJobs.runnerTimeReductionSeconds, 175);
  assert.equal(twoJobs.meaningfulReduction, true);

  const negative = projectCosts({
    proposal: proposalFor(["node:src/a.test.ts"]),
    evidence,
    jobEvidence,
    analysisMs: 350_000,
    catalogCount: 4,
  });
  assert.equal(negative.modeled.jobs, 1);
  assert.equal(negative.modeled.runnerSeconds, 490);
  assert.equal(negative.runnerTimeReductionSeconds, -50);
  assert.equal(negative.meaningfulReduction, false);
  assert.match(negative.statement, /No meaningful reduction/);

  const fullFallback = projectCosts({
    proposal: proposalFor(fixture.catalog.map((entry) => entry.identity), "full"),
    evidence,
    jobEvidence,
    analysisMs: 5000,
    catalogCount: 4,
  });
  assert.equal(fullFallback.modeled.jobs, 2);
  assert.equal(fullFallback.jobReduction, 0);
  const reference = projectCosts({
    proposal: proposalFor(fixture.catalog.map(entry => entry.identity), "full"),
    evidence, analysisMs: 10000,
    jobEvidence: { ...jobEvidence, baselineRunnerSeconds: 1701, baselineTestStepSeconds: 1545, meanFixedSetupSeconds: 78 },
  });
  assert.equal(reference.modeled.runnerSeconds, 1711);
  assert.equal(reference.projectedNetMinutes, -10 / 60);
  assert.equal(reference.measuredNetMinutes, null);
  assert.equal(fullFallback.modeled.testStepSeconds, 400);
  assert.equal(fullFallback.runnerTimeReductionSeconds, -5);
  assert.equal(fullFallback.meaningfulReduction, false);
  assert.match(fullFallback.statement, /full fallback/);

  const unavailableEvidence = projectCosts({
    proposal: proposalFor(["node:src/a.test.ts"]),
    evidence: null,
    jobEvidence,
    analysisMs: 5000,
    catalogCount: 4,
  });
  assert.equal(unavailableEvidence.modeled.jobs, null);
  assert.equal(unavailableEvidence.jobReduction, null);
  assert.equal(unavailableEvidence.runnerTimeReductionSeconds, null);
  assert.equal(unavailableEvidence.meaningfulReduction, null);
  assert.match(unavailableEvidence.statement, /Savings remain unknown/);
  assert.ok(unavailableEvidence.missingInputs.some((item) => item.includes("timing")));

  const unavailableJobs = structuredClone(jobs);
  unavailableJobs.jobs[1].steps = unavailableJobs.jobs[1].steps.filter((step) => step.name !== "Run tests");
  const partialJobEvidence = extractJobEvidence({ run, jobs: unavailableJobs });
  assert.equal(partialJobEvidence.available, false);
  assert.ok(partialJobEvidence.missing.some((item) => item.includes("Run tests")));
  const missingTiming = projectCosts({
    proposal: proposalFor(["node:src/a.test.ts"]),
    evidence,
    jobEvidence: partialJobEvidence,
    analysisMs: 5000,
    catalogCount: 4,
  });
  assert.equal(missingTiming.modeled.jobs, null);
  assert.equal(missingTiming.jobReduction, null);
  assert.equal(missingTiming.runnerTimeReductionSeconds, null);
  assert.equal(missingTiming.meaningfulReduction, null);
  assert.match(missingTiming.statement, /Savings remain unknown/);

  const mismatchedJobs = structuredClone(jobs);
  for (const job of mismatchedJobs.jobs) job.run_id = 99;
  const invalidJobEvidence = extractJobEvidence({ run, jobs: mismatchedJobs });
  assert.equal(invalidJobEvidence.available, false);
  assert.ok(invalidJobEvidence.missing.some((item) => /run id mismatch/.test(item)));
  const invalidJobsCost = projectCosts({
    proposal: proposalFor(["node:src/a.test.ts"]),
    evidence,
    jobEvidence: invalidJobEvidence,
    analysisMs: 1000,
    catalogCount: 4,
  });
  assert.equal(invalidJobsCost.baseline.runnerSeconds, null);
  assert.equal(invalidJobsCost.modeled.jobs, null);
  assert.equal(invalidJobsCost.jobReduction, null);
  assert.equal(invalidJobsCost.modeled.testStepSeconds, null);
  assert.equal(invalidJobsCost.modeled.runnerSeconds, null);
  assert.equal(invalidJobsCost.runnerTimeReductionSeconds, null);
  assert.equal(invalidJobsCost.meaningfulReduction, null);
  assert.match(invalidJobsCost.statement, /Savings remain unknown/);

  const missingProvenanceJobs = structuredClone(jobs);
  for (const job of missingProvenanceJobs.jobs) {
    delete job.run_id;
    delete job.run_attempt;
    delete job.head_sha;
  }
  const missingJobProvenance = extractJobEvidence({ run, jobs: missingProvenanceJobs });
  assert.equal(missingJobProvenance.available, false);
  assert.ok(missingJobProvenance.missing.some((item) => /missing run_id/.test(item)));
  assert.ok(missingJobProvenance.missing.some((item) => /missing run_attempt/.test(item)));
  assert.ok(missingJobProvenance.missing.some((item) => /missing head_sha/.test(item)));
  const missingProvenanceCost = projectCosts({
    proposal: proposalFor(["node:src/a.test.ts"]),
    evidence,
    jobEvidence: missingJobProvenance,
    analysisMs: 1000,
    catalogCount: 4,
  });
  assert.equal(missingProvenanceCost.modeled.jobs, null);
  assert.equal(missingProvenanceCost.jobReduction, null);
  assert.equal(missingProvenanceCost.runnerTimeReductionSeconds, null);
  assert.equal(missingProvenanceCost.meaningfulReduction, null);
  assert.match(missingProvenanceCost.statement, /Savings remain unknown/);

  const missingRunIdentity = extractJobEvidence({ run: { ...run, id: undefined }, jobs });
  assert.equal(missingRunIdentity.available, false);
  assert.ok(missingRunIdentity.missing.some((item) => /workflow run id/.test(item)));
  const missingRunHead = extractJobEvidence({ run: { ...run, head_sha: undefined }, jobs });
  assert.equal(missingRunHead.available, false);
  assert.ok(missingRunHead.missing.some((item) => /workflow head SHA/.test(item)));

  const badJobConclusion = structuredClone(jobs);
  badJobConclusion.jobs[0].conclusion = "failure";
  const badJobConclusionEvidence = extractJobEvidence({ run, jobs: badJobConclusion });
  assert.equal(badJobConclusionEvidence.available, false);
  assert.ok(badJobConclusionEvidence.missing.some((item) => /conclusion/.test(item)));

  const badStepConclusion = structuredClone(jobs);
  badStepConclusion.jobs[0].steps.find((step) => step.name === "Run tests").conclusion = "failure";
  const badStepConclusionEvidence = extractJobEvidence({ run, jobs: badStepConclusion });
  assert.equal(badStepConclusionEvidence.available, false);
  assert.ok(badStepConclusionEvidence.missing.some((item) => /conclusion/.test(item)));

  const badRunConclusionEvidence = extractJobEvidence({ run: { ...run, conclusion: "failure" }, jobs });
  assert.equal(badRunConclusionEvidence.available, false);
  assert.ok(badRunConclusionEvidence.missing.some((item) => /conclusion/.test(item)));

  const controls = [
    {
      id: "c1",
      proposal: { mode: "full", reasons: [{ code: "host-importer-unbounded" }] },
      hostImporter: { status: "sole" },
      costs: { meaningfulReduction: false },
    },
    {
      id: "c2",
      proposal: { mode: "full", reasons: [{ code: "host-importer-unbounded" }] },
      hostImporter: { status: "sole" },
      costs: { meaningfulReduction: false },
    },
    {
      id: "c3",
      proposal: {
        mode: "full",
        reasons: [{ code: "shared-setup" }, { code: "host-importer-unbounded" }],
      },
      hostImporter: { status: "concurrent" },
      costs: { meaningfulReduction: false },
    },
    {
      id: "c4",
      proposal: {
        mode: "full",
        reasons: [{ code: "project-configuration" }, { code: "host-importer-unbounded" }],
      },
      hostImporter: { status: "concurrent" },
      costs: { meaningfulReduction: false },
    },
    {
      id: "c5",
      proposal: { mode: "narrowed", reasons: [] },
      hostImporter: { status: "proven-disjoint" },
      costs: { meaningfulReduction: null },
    },
  ];
  const controlSummary = summarizeGroup(controls);
  assert.equal(controlSummary.denominator, 5);
  assert.deepEqual(controlSummary.modes, {
    full: 4,
    narrowed: 1,
    unknown: 0,
    ratios: { full: 4 / 5, narrowed: 1 / 5, unknown: 0 },
  });
  assert.equal(controlSummary.reasonCounts["host-importer-unbounded"], 4);
  assert.equal(controlSummary.reasonCounts["shared-setup"], 1);
  assert.equal(controlSummary.reasonCounts["project-configuration"], 1);
  assert.deepEqual(controlSummary.hostImporter, {
    sole: 2,
    concurrent: 2,
    "proven-disjoint": 1,
    unassessed: 0,
    denominator: 5,
    ratios: { sole: 2 / 5, concurrent: 2 / 5, "proven-disjoint": 1 / 5, unassessed: 0 },
  });
  assert.deepEqual(controlSummary.meaningfulReduction, {
    true: 0,
    false: 4,
    unknown: 1,
    denominator: 5,
  });

  const realPrSummary = summarizeGroup([
    {
      id: "pr1",
      proposal: { mode: "full", reasons: [{ code: "host-importer-unbounded" }] },
      hostImporter: { status: "sole" },
      evidence: { complete: true, verdict: "complete-no-misses" },
      costs: { meaningfulReduction: false },
    },
    {
      id: "pr2",
      blocked: [{ code: "missing-checkout", detail: "missing" }],
    },
  ]);
  assert.equal(realPrSummary.denominator, 2);
  assert.equal(realPrSummary.modes.full, 1);
  assert.equal(realPrSummary.modes.unknown, 1);
  assert.equal(realPrSummary.missingAssessments.length, 1);
  assert.match(realPrSummary.statement, /Incomplete/);
  assert.equal(realPrSummary.hostImporter.unassessed, 1);
  assert.equal(realPrSummary.meaningfulReduction.unknown, 1);
  assert.equal(realPrSummary.evidence.unknown, 1);
  assert.equal(realPrSummary.hostImporter.sole, 1);
  assert.equal(realPrSummary.meaningfulReduction.false, 1);
  assert.notEqual(controlSummary.denominator, realPrSummary.denominator);

  const blockedSummary = summarizeGroup([
    { id: "blocked-only", blocked: [{ code: "missing-reference", detail: "missing" }] },
  ]);
  assert.deepEqual(blockedSummary.modes, {
    full: 0,
    narrowed: 0,
    unknown: 1,
    ratios: { full: 0, narrowed: 0, unknown: 1 },
  });
  assert.equal(blockedSummary.hostImporter.unassessed, 1);
  assert.equal(blockedSummary.meaningfulReduction.unknown, 1);
  assert.equal(blockedSummary.evidence.unknown, 1);
  assert.equal(blockedSummary.inconclusive.count, 1);
});

test("promotion eligibility requires a verified nonempty strict subset of full discovery", () => {
  const { fixture } = costFixture();
  const catalogIdentities = fixture.catalog.map((entry) => entry.identity);
  const analyze = (selection) => analyzeShardReports({
    pairs: fixture.pairs,
    snapshot: fixture.snapshot,
    catalog: fixture.catalog,
    selection,
  });

  const narrow = analyze({
    native: [catalogIdentities[0]],
    conservative: [catalogIdentities[0]],
  });
  assert.equal(narrow.complete, true, JSON.stringify(narrow.unknowns));
  assert.equal(narrow.verdict, "complete-no-misses");
  assert.equal(narrow.proposals.conservative.excludedCases, 3);
  assert.equal(narrow.promotionEligible, true);

  const fullFallback = analyze({
    native: [catalogIdentities[0]],
    conservative: catalogIdentities,
  });
  assert.equal(fullFallback.complete, true, JSON.stringify(fullFallback.unknowns));
  assert.equal(fullFallback.verdict, "complete-no-misses");
  assert.equal(fullFallback.proposals.conservative.selectedModules, catalogIdentities.length);
  assert.equal(fullFallback.proposals.conservative.excludedCases, 0);
  assert.equal(fullFallback.proposals.conservative.missedTerminalFailures.length, 0);
  assert.equal(fullFallback.promotionEligible, false);

  const emptySelection = analyze({
    native: [catalogIdentities[0]],
    conservative: [],
  });
  assert.equal(emptySelection.complete, true, JSON.stringify(emptySelection.unknowns));
  assert.equal(emptySelection.proposals.conservative.excludedCases, 4);
  assert.equal(emptySelection.promotionEligible, false);

  const unverifiedSelection = analyze({
    native: [catalogIdentities[0]],
    conservative: [catalogIdentities[0], "node:src/not-in-discovery.test.ts"],
  });
  assert.equal(unverifiedSelection.complete, true, JSON.stringify(unverifiedSelection.unknowns));
  assert.equal(unverifiedSelection.promotionEligible, false);
});

function createPolicyFixture() {
  const root = makeTemp("kandev-affected-vitest-policy-");
  const apps = path.join(root, "apps");
  const web = path.join(apps, "web");
  writeFile(path.join(apps, "tsconfig.json"), JSON.stringify({ compilerOptions: { target: "ES2022", module: "ESNext" } }, null, 2));
  writeFile(path.join(web, "package.json"), JSON.stringify({ name: "policy-fixture", private: true, type: "module" }, null, 2));
  writeFile(
    path.join(web, "tsconfig.json"),
    JSON.stringify(
      {
        compilerOptions: {
          target: "ES2022",
          module: "ESNext",
          moduleResolution: "bundler",
          strict: true,
          noEmit: true,
          jsx: "react-jsx",
          baseUrl: ".",
          paths: { "@/*": ["./*"] },
        },
        include: ["**/*.ts", "**/*.tsx"],
      },
      null,
      2,
    ),
  );
  writeFile(path.join(web, "vitest.config.ts"), "export default {};\n");
  writeFile(path.join(web, "vitest.setup.ts"), "export {};\n");
  writeFile(path.join(web, "lib/utils/branch-filter.ts"), "export const score = 0.95;\n");
  writeFile(
    path.join(web, "lib/utils/repo-filter.ts"),
    'import { score } from "./branch-filter";\nexport const repoScore = score;\n',
  );
  writeFile(
    path.join(web, "lib/utils/branch-filter.test.ts"),
    'import { score } from "./branch-filter";\nit("branch", () => { expect(score).toBe(0.95); });\n',
  );
  writeFile(
    path.join(web, "lib/utils/repo-filter.test.ts"),
    'import { repoScore } from "./repo-filter";\nit("repo", () => { expect(repoScore).toBe(0.95); });\n',
  );
  writeFile(path.join(web, "lib/utils/ansi.ts"), "export const ansi = 1;\n");
  writeFile(
    path.join(web, "lib/utils/ansi.test.ts"),
    'import { ansi } from "./ansi";\nit("ansi", () => { expect(ansi).toBe(1); });\n',
  );
  // Use the real computed importer verbatim; stub only its local imports.
  writeFile(
    path.join(web, "lib/plugins/host.ts"),
    readFileSync(path.join(REAL_WEB_ROOT, "lib/plugins/host.ts"), "utf8"),
  );
  writeFile(path.join(web, "lib/config.ts"), "export const getBackendConfig = () => ({ apiBaseUrl: '' });\n");
  writeFile(path.join(web, "lib/plugins/modal-manager.ts"), "export const pluginModalManager = {};\n");
  writeFile(path.join(web, "lib/plugins/file-viewer-selection.ts"), "export const trackFileViewerLoad = () => {};\n");
  writeFile(path.join(web, "lib/plugins/registry.ts"), "export const pluginRegistry = {};\n");
  writeFile(path.join(web, "lib/plugins/host-runtime-resources.ts"), "export const generationFencedHost = (x: unknown) => x; export class PluginLoadResources {}\n");
  writeFile(path.join(web, "lib/plugins/types.ts"), "export type ActivePlugin = Record<string, unknown>;\nexport type KandevPlugin = Record<string, unknown>;\nexport type PluginHostApi = Record<string, unknown>;\nexport type PluginRegistry = Record<string, unknown>;\n");
  writeFile(
    path.join(web, "lib/plugins/host.test.ts"),
    'import { loadPlugins } from "./host";\nit("host", () => { expect(typeof loadPlugins).toBe("function"); });\n',
  );
  const pathsByProject = {
    node: [
      "lib/utils/branch-filter.test.ts",
      "lib/utils/repo-filter.test.ts",
      "lib/utils/ansi.test.ts",
      "lib/plugins/host.test.ts",
    ],
  };
  const catalogEntries = minimalCatalog(web, pathsByProject);
  return { root, web, catalogEntries };
}

function syntheticCandidate(repoPaths) {
  return {
    verified: true,
    mode: "candidate",
    base: null,
    head: null,
    merge: null,
    tree: null,
    eventName: "synthetic-control",
    draft: null,
    reasons: [],
    pathReasons: [],
    changes: repoPaths.map((repoPath) => ({
      path: repoPath,
      oldPath: repoPath,
      newPath: repoPath,
      status: "M",
      oldMode: "100644",
      newMode: "100644",
      oldSha: null,
      newSha: null,
    })),
    changedPaths: [...repoPaths].sort(),
    ignoredDocs: [],
  };
}

function createAmbiguityFixture(loaderSource) {
  const root = makeTemp("kandev-affected-vitest-ambiguity-");
  const apps = path.join(root, "apps");
  const web = path.join(apps, "web");
  writeFile(path.join(apps, "tsconfig.json"), JSON.stringify({ compilerOptions: { target: "ES2022", module: "ESNext" } }, null, 2));
  writeFile(path.join(web, "package.json"), JSON.stringify({ name: "ambiguity-fixture", private: true, type: "module" }, null, 2));
  writeFile(
    path.join(web, "tsconfig.json"),
    JSON.stringify(
      {
        compilerOptions: {
          target: "ES2022",
          module: "ESNext",
          moduleResolution: "bundler",
          strict: true,
          noEmit: true,
          baseUrl: ".",
          paths: { "@/*": ["./*"] },
        },
        include: ["src/**/*.ts"],
      },
      null,
      2,
    ),
  );
  writeFile(path.join(web, "src/target-a.ts"), "export const targetA = 1;\n");
  writeFile(path.join(web, "src/target-b.ts"), "export const targetB = 2;\n");
  writeFile(path.join(web, "src/unrelated.ts"), "export const unrelated = 3;\n");
  writeFile(path.join(web, "src/loader.ts"), loaderSource);
  writeFile(path.join(web, "src/loader.test.ts"), 'import { load } from "./loader";\nit("loader", () => { expect(typeof load).toBe("function"); });\n');
  writeFile(path.join(web, "src/unrelated.test.ts"), 'import { unrelated } from "./unrelated";\nit("unrelated", () => { expect(unrelated).toBe(3); });\n');
  const catalogEntries = minimalCatalog(web, { node: ["src/loader.test.ts", "src/unrelated.test.ts"] });
  return { root, web, catalogEntries };
}

function analyzeFixtureEdit(fixture, repoPath, editedContent, options = {}) {
  const relative = repoPath.replace(/^apps\/web\//, "");
  const file = path.join(fixture.web, relative);
  const original = readFileSync(file, "utf8");
  const catalog = options.catalog ?? fixture.catalogEntries;
  const candidate = syntheticCandidate([repoPath]);
  return analyzeCandidate({
    webRoot: fixture.web,
    candidate,
    baseContents: { [repoPath]: original },
    candidateOverrides: { [repoPath]: editedContent },
    catalog,
    changed: options.changed,
    baseCatalog: options.baseCatalog,
    native: options.native ?? {
      status: "ok",
      catalog: { entries: catalog },
      matches: [catalog[0]?.identity].filter(Boolean),
    },
  });
}

test("broad-fallback audits unchanged host importer, five single-file edits and proof boundaries", () => {
  const fixture = createPolicyFixture();
  try {
    const hostPath = path.join(fixture.web, "lib/plugins/host.ts");
    const hostHash = hashFile(hostPath);
    assert.equal(hostHash, hashFile(path.join(REAL_WEB_ROOT, "lib/plugins/host.ts")));
    const fiveEdits = [
      {
        name: "branch-scorer",
        path: "apps/web/lib/utils/branch-filter.ts",
        edited: "export const score = 0.94;\n",
      },
      {
        name: "ansi-utility",
        path: "apps/web/lib/utils/ansi.ts",
        edited: "export const ansi = 2;\n",
      },
      {
        name: "branch-filter-test",
        path: "apps/web/lib/utils/branch-filter.test.ts",
        edited: `${readFileSync(path.join(fixture.web, "lib/utils/branch-filter.test.ts"), "utf8")}// A4 control test edit\n`,
      },
      {
        name: "shared-setup",
        path: "apps/web/vitest.setup.ts",
        edited: "export {};\n// A4 control setup edit\n",
      },
      {
        name: "config",
        path: "apps/web/vitest.config.ts",
        edited: "export default {};\n// A4 control config edit\n",
      },
    ];
    const results = new Map();
    for (const edit of fiveEdits) {
      const result = analyzeFixtureEdit(fixture, edit.path, edit.edited);
      assert.equal(hashFile(hostPath), hostHash, `${edit.name}: host.ts hash changed`);
      assert.equal(result.proposal.mode, "full", edit.name);
      assert.equal(result.proposal.selected.length, fixture.catalogEntries.length, edit.name);
      assert.ok(result.ambiguousImports.some((edge) => edge.hostImporter && edge.source === "lib/plugins/host.ts"));
      results.set(edit.name, result);
    }
    for (const name of ["branch-scorer", "ansi-utility", "branch-filter-test"]) {
      const result = results.get(name);
      assert.deepEqual(result.proposal.reasons.map((reason) => reason.code), ["host-importer-unbounded"], name);
      assert.equal(result.hostImporter.status, "sole", name);
      assert.ok(result.hostImporter.edges.length > 0, name);
      assert.ok(
        JSON.stringify(result.hostImporter.edges[0].evidence).includes("resolvePluginUrl"),
        `${name}: host boundary evidence missing`,
      );
      assert.ok(typeof result.proposal.nativeMatches?.[0] === "string", `${name}: raw matches dropped`);
    }
    assert.equal(results.get("branch-scorer").proposal.conservativeMatches.includes("node:lib/utils/branch-filter.test.ts"), true);
    assert.equal(results.get("branch-scorer").proposal.conservativeMatches.includes("node:lib/utils/repo-filter.test.ts"), true);
    assert.equal(results.get("ansi-utility").proposal.conservativeMatches.includes("node:lib/utils/ansi.test.ts"), true);
    assert.equal(results.get("branch-filter-test").proposal.conservativeMatches.includes("node:lib/utils/branch-filter.test.ts"), true);
    for (const name of ["shared-setup", "config"]) {
      const result = results.get(name);
      assert.equal(result.hostImporter.status, "concurrent", name);
      assert.deepEqual(
        result.proposal.reasons.map((reason) => reason.code).sort(),
        name === "shared-setup"
          ? ["host-importer-unbounded", "shared-setup"]
          : ["host-importer-unbounded", "project-configuration"],
      );
    }
    const tally = { sole: 0, concurrent: 0 };
    for (const result of results.values()) tally[result.hostImporter.status] += 1;
    assert.deepEqual(tally, { sole: 3, concurrent: 2 });
    const scorer = fiveEdits[0];
    const checkedCatalog = { entries: fixture.catalogEntries };
    const raw = {
      status: "ok",
      catalog: checkedCatalog,
      queries: [{
        status: "ok",
        related: [path.join(fixture.root, scorer.path)],
        matches: [fixture.catalogEntries[0].identity],
      }],
    };
    const withoutPolicy = analyzeFixtureEdit(fixture, scorer.path, scorer.edited, {
      changed: raw, baseCatalog: fixture.catalogEntries, native: raw,
    });
    assert.ok(withoutPolicy.reasons.some(reason => reason.code === "missing-policy"));
    assert.equal(withoutPolicy.hostImporter.status, "concurrent");

    // Constrained literal target set, proven disjoint from an unrelated edit.
    const bounded = createAmbiguityFixture(
      'const target = process.env.NODE_ENV === "test" ? "./target-a" : "./target-b";\nexport const load = () => import(target);\n',
    );
    try {
      const disjoint = analyzeFixtureEdit(bounded, "apps/web/src/unrelated.ts", "export const unrelated = 4;\n", {
        native: {
          status: "ok",
          catalog: { entries: bounded.catalogEntries },
          matches: ["node:src/unrelated.test.ts"],
        },
      });
      assert.equal(disjoint.ambiguousImports[0].status, "proven-disjoint");
      assert.deepEqual(disjoint.ambiguousImports[0].targets, ["src/target-a.ts", "src/target-b.ts"]);
      assert.equal(disjoint.proposal.reasons.some((reason) => reason.code.includes("ambiguous")), false);
      assert.equal(disjoint.proposal.mode, "narrowed");
      assert.deepEqual(disjoint.proposal.selected, ["node:src/unrelated.test.ts"]);
      const reachable = analyzeFixtureEdit(bounded, "apps/web/src/target-a.ts", "export const targetA = 9;\n");
      assert.equal(reachable.ambiguousImports[0].status, "proven-reachable");
      assert.equal(reachable.proposal.mode, "full");
      assert.ok(reachable.proposal.reasons.some((reason) => reason.code === "ambiguous-import-reachable"));
    } finally {
      rmSync(bounded.root, { recursive: true, force: true });
    }

    // An arbitrary target parameter keeps its unproven reason even for an
    // otherwise isolated source edit.
    const unbounded = createAmbiguityFixture("export const load = (target: string) => import(target);\n");
    try {
      const result = analyzeFixtureEdit(unbounded, "apps/web/src/unrelated.ts", "export const unrelated = 5;\n");
      assert.equal(result.ambiguousImports[0].status, "unproven");
      assert.equal(result.proposal.mode, "full");
      assert.ok(result.proposal.reasons.some((reason) => reason.code === "ambiguous-import-unproven"));
    } finally {
      rmSync(unbounded.root, { recursive: true, force: true });
    }
    // A mutable initializer is not a proven constant target.
    const mutable = createAmbiguityFixture(
      'let target = "./target-a";\ntarget = "./unrelated";\nexport const load = () => import(target);\n',
    );
    try {
      const result = analyzeFixtureEdit(mutable, "apps/web/src/unrelated.ts", "export const unrelated = 6;\n", {
        native: {
          status: "ok",
          catalog: { entries: mutable.catalogEntries },
          matches: ["node:src/unrelated.test.ts"],
        },
      });
      assert.equal(result.ambiguousImports[0].status, "unproven");
      assert.ok(
        result.ambiguousImports[0].unboundedReasons.some((reason) => /mutable|constant/.test(reason)),
        JSON.stringify(result.ambiguousImports[0].unboundedReasons),
      );
      assert.equal(result.proposal.mode, "full");
      assert.ok(result.proposal.reasons.some((reason) => reason.code === "ambiguous-import-unproven"));
      assert.ok(result.proposal.selected.includes("node:src/loader.test.ts"));
    } finally {
      rmSync(mutable.root, { recursive: true, force: true });
    }
    // Shadowed bindings, local functions named like path helpers and
    // root-relative Vite URLs must not be treated as proven disjoint.
    const unsupportedLoaders = [
      [
        "destructured parameter shadow",
        'const target = "./target-a"; export const load = ({target}: {target: string}) => import(target);\n',
      ],
      [
        "local resolve function",
        'const resolve = (_x: string) => "./unrelated"; export const load = () => import(resolve("./target-a"));\n',
      ],
      [
        "root-relative target",
        'const target = "/src/unrelated.ts"; export const load = () => import(target);\n',
      ],
    ];
    for (const [name, source] of unsupportedLoaders) {
      const unsupported = createAmbiguityFixture(source);
      try {
        const result = analyzeFixtureEdit(unsupported, "apps/web/src/unrelated.ts", "export const unrelated = 7;\n", {
          native: {
            status: "ok",
            catalog: { entries: unsupported.catalogEntries },
            matches: ["node:src/unrelated.test.ts"],
          },
        });
        assert.notEqual(result.ambiguousImports[0].status, "proven-disjoint", name);
        assert.equal(result.proposal.mode, "full", name);
        assert.ok(result.proposal.selected.includes("node:src/loader.test.ts"), name);
        assert.ok(
          result.proposal.reasons.some((reason) => reason.code.startsWith("ambiguous-import")),
          name,
        );
      } finally {
        rmSync(unsupported.root, { recursive: true, force: true });
      }
    }
    const missingDiscovery = analyzeCandidate({
      webRoot: fixture.web,
      candidate: syntheticCandidate(["apps/web/lib/utils/ansi.ts"]),
      baseContents: { "apps/web/lib/utils/ansi.ts": "export const ansi = 1;\n" },
      candidateOverrides: { "apps/web/lib/utils/ansi.ts": "export const ansi = 2;\n" },
      catalog: null,
      native: { status: "timeout", error: "budget exhausted" },
    });
    assert.equal(missingDiscovery.catalog.status, "unknown");
    assert.equal(missingDiscovery.proposal.mode, "unknown");
    assert.equal(missingDiscovery.proposal.selected, null);
    assert.ok(missingDiscovery.proposal.reasons.some((reason) => reason.code === "discovery-unknown"));
    assert.ok(missingDiscovery.proposal.reasons.some((reason) => reason.code === "native-timeout"));
    const timeoutKnownCatalog = analyzeFixtureEdit(fixture, "apps/web/lib/utils/ansi.ts", "export const ansi = 2;\n", {
      native: { status: "timeout", error: "budget exhausted" },
    });
    assert.equal(timeoutKnownCatalog.proposal.mode, "full");
    assert.ok(timeoutKnownCatalog.proposal.reasons.some((reason) => reason.code === "native-timeout"));
  } finally {
    rmSync(fixture.root, { recursive: true, force: true });
  }
});

test("broad-fallback retains both move paths, deletion reasons and raw matches after injected identity failures", () => {
  const root = makeTemp("kandev-affected-vitest-move-");
  try {
    const base = initFixtureGit(root, {
      "apps/tsconfig.json": JSON.stringify({ compilerOptions: { target: "ES2022", module: "ESNext" } }),
      "apps/web/package.json": JSON.stringify({ name: "move-fixture", private: true, type: "module" }),
      "apps/web/tsconfig.json": JSON.stringify({
        compilerOptions: { target: "ES2022", module: "ESNext", moduleResolution: "bundler", noEmit: true },
        include: ["src/**/*.ts"],
      }),
      "apps/web/src/old.ts": "export const old = 1;\n",
      "apps/web/src/delete-me.ts": "export const gone = 1;\n",
      "apps/web/src/live.test.ts": 'it("live", () => { expect(true).toBe(true); });\n',
    });
    runGit(root, ["mv", "apps/web/src/old.ts", "apps/web/src/new.ts"]);
    runGit(root, ["rm", "-q", "apps/web/src/delete-me.ts"]);
    runGit(root, ["commit", "-qm", "move and delete"]);
    const head = runGit(root, ["rev-parse", "HEAD"]);
    const merge = makeMergeCommit(root, base, head, "merge move");
    const event = { pull_request: { base: { sha: base }, head: { sha: head }, draft: false } };
    const candidate = verifyCumulativeCandidate({
      repoRoot: root,
      eventName: "pull_request",
      event,
      merge,
    });
    assert.equal(candidate.verified, true);
    assert.equal(candidate.mode, "candidate");
    assert.deepEqual(candidate.changedPaths, [
      "apps/web/src/delete-me.ts",
      "apps/web/src/new.ts",
      "apps/web/src/old.ts",
    ]);
    const byPath = Object.fromEntries(candidate.changes.map((change) => [change.path, change]));
    assert.equal(byPath["apps/web/src/old.ts"].status, "D");
    assert.equal(byPath["apps/web/src/delete-me.ts"].status, "D");
    assert.equal(byPath["apps/web/src/new.ts"].status, "A");
    const forced = verifyCumulativeCandidate({
      repoRoot: root,
      eventName: "pull_request",
      event,
      merge,
      forceFull: true,
    });
    assert.equal(forced.mode, "full");
    assert.equal(forced.reasons[0].code, "operator-override");
    const wrongParents = verifyCumulativeCandidate({
      repoRoot: root,
      eventName: "pull_request",
      event: { pull_request: { base: { sha: head }, head: { sha: base }, draft: false } },
      merge,
    });
    assert.equal(wrongParents.mode, "full");
    assert.equal(wrongParents.reasons[0].code, "unverified-parents");
    const integration = verifyCumulativeCandidate({
      repoRoot: root,
      eventName: "workflow_dispatch",
      event,
      merge,
    });
    assert.equal(integration.mode, "full");
    assert.equal(integration.reasons[0].code, "integration-event");

    const web = path.join(root, "apps/web");
    const catalogEntries = minimalCatalog(web, { node: ["src/live.test.ts"] });
    const baseContents = {
      "apps/web/src/old.ts": runGit(root, ["show", `${base}:apps/web/src/old.ts`]),
      "apps/web/src/delete-me.ts": runGit(root, ["show", `${base}:apps/web/src/delete-me.ts`]),
    };
    const analysis = analyzeCandidate({
      webRoot: web,
      candidate,
      baseContents,
      catalog: catalogEntries,
      native: { status: "ok", catalog: { entries: catalogEntries }, matches: ["node:src/live.test.ts"] },
    });
    assert.equal(analysis.proposal.mode, "full");
    assert.ok(analysis.proposal.reasons.some((reason) => reason.code === "deleted-path"));
    assert.ok(analysis.proposal.reasons.some((reason) => reason.code === "unsupported-change"));
    assert.ok(analysis.candidate.changedPaths.includes("apps/web/src/old.ts"));
    assert.ok(analysis.candidate.changedPaths.includes("apps/web/src/new.ts"));
    assert.deepEqual(analysis.proposal.nativeMatches, ["node:src/live.test.ts"]);
    assert.ok(analysis.proposal.selected.includes("node:src/live.test.ts"));
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});

test("broad-fallback rejects unverifiable or dirty checkouts and isolates the native worker environment", async () => {
  const module = await import("./affected-vitest.mjs");
  const root = makeTemp("kandev-affected-vitest-checkout-");
  try {
    const inputDir = path.join(root, "input");
    mkdirSync(inputDir, { recursive: true });
    const sourceSha = "a".repeat(40);
    const lockContent = readFileSync(path.join(REPO_ROOT, "apps/pnpm-lock.yaml"), "utf8");
    const lockHash = sha256(lockContent);
    const snapshot = { sourceSha };
    const fakeCheckout = path.join(inputDir, "fake-checkout");
    writeFile(path.join(fakeCheckout, "apps/pnpm-lock.yaml"), lockContent);
    mkdirSync(path.join(fakeCheckout, "apps/web/node_modules"), { recursive: true });
    const fake = module.verifyCheckoutInput({
      inputDir,
      metadata: {
        checkoutDir: "fake-checkout",
        checkoutSourceSha: sourceSha,
        lockfileSha256: lockHash,
        dependencyLockfileSha256: lockHash,
      },
      snapshot,
    });
    assert.equal(fake.blocked.length > 0, true);
    assert.equal(fake.details.verified, false);
    assert.ok(fake.blocked.some((item) => item.code === "unverifiable-checkout"));
    assert.ok(fake.blocked.some((item) => item.code === "missing-producer-source"));
    assert.ok(fake.blocked.some((item) => item.code === "missing-node-modules"));

    const checkout = path.join(inputDir, "verified-checkout");
    writeFile(path.join(checkout, "apps/web/.gitignore"), "/node_modules\n");
    writeFile(path.join(checkout, "apps/tsconfig.json"), "{}\n");
    writeFile(path.join(checkout, "apps/pnpm-lock.yaml"), lockContent);
    writeFile(path.join(checkout, "apps/web/package.json"), '{"name":"fixture"}\n');
    writeFile(path.join(checkout, "apps/web/tsconfig.json"), "{}\n");
    writeFile(path.join(checkout, "apps/web/vitest.config.ts"), "export default {};\n");
    initFixtureGit(checkout, {});
    const head = runGit(checkout, ["rev-parse", "HEAD"]);
    symlinkSync(realpathSync(path.join(REAL_WEB_ROOT, "node_modules")), path.join(checkout, "apps/web/node_modules"), "dir");
    const verified = module.verifyCheckoutInput({
      inputDir,
      metadata: {
        checkoutDir: "verified-checkout",
        checkoutSourceSha: head,
        lockfileSha256: lockHash,
        dependencyLockfileSha256: lockHash,
      },
      snapshot: { sourceSha: head },
    });
    assert.deepEqual(verified.blocked, [], JSON.stringify(verified.blocked));
    assert.equal(verified.details.verified, true);
    writeFile(path.join(checkout, "apps/web/dirty.ts"), "export const dirty = true;\n");
    const dirty = module.verifyCheckoutInput({
      inputDir,
      metadata: {
        checkoutDir: "verified-checkout",
        checkoutSourceSha: head,
        lockfileSha256: lockHash,
        dependencyLockfileSha256: lockHash,
      },
      snapshot: { sourceSha: head },
    });
    assert.ok(dirty.blocked.some((item) => item.code === "dirty-checkout"));

    const tempDir = path.join(root, "worker-temp");
    const env = module.nativeWorkerEnvironment({
      baseEnv: {
        ...process.env,
        GITHUB_TOKEN: "secret-token",
        GH_TOKEN: "secret-token",
        AWS_SECRET_ACCESS_KEY: "secret-key",
        OPENCODE_API_KEY: "secret-key",
        NODE_OPTIONS: "--inspect",
        HOME: "/root",
      },
      tempDir,
    });
    assert.equal(env.GITHUB_TOKEN, undefined);
    assert.equal(env.GH_TOKEN, undefined);
    assert.equal(env.AWS_SECRET_ACCESS_KEY, undefined);
    assert.equal(env.OPENCODE_API_KEY, undefined);
    assert.equal(env.NODE_OPTIONS, "");
    assert.equal(env.NODE_ENV, "test");
    assert.ok(env.HOME.startsWith(tempDir));
    assert.ok(env.TMPDIR.startsWith(tempDir));
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});

test("broad-fallback clears inherited Git environment overrides", () => {
  const overrides = {
    GIT_DIR: "/nonexistent/git-dir",
    GIT_WORK_TREE: "/nonexistent/work-tree",
    GIT_INDEX_FILE: "/nonexistent/index",
    GIT_OBJECT_DIRECTORY: "/nonexistent/objects",
    GIT_ALTERNATE_OBJECT_DIRECTORIES: "/nonexistent/alternates",
    GIT_COMMON_DIR: "/nonexistent/common",
    GIT_CONFIG_GLOBAL: "/nonexistent/global-config",
    GIT_CONFIG_NOSYSTEM: "0",
  };
  const saved = Object.fromEntries(Object.keys(overrides).map((key) => [key, process.env[key]]));
  const root = makeTemp("kandev-affected-vitest-git-env-");
  try {
    for (const [key, value] of Object.entries(overrides)) process.env[key] = value;
    const base = initFixtureGit(root, {
      "apps/web/src/file.ts": "export const value = 1;\n",
    });
    writeFile(path.join(root, "apps/web/src/file.ts"), "export const value = 2;\n");
    runGit(root, ["add", "."]);
    runGit(root, ["commit", "-qm", "update"]);
    const head = runGit(root, ["rev-parse", "HEAD"]);
    const merge = makeMergeCommit(root, base, head, "merge");
    const candidate = verifyCumulativeCandidate({
      repoRoot: root,
      eventName: "pull_request",
      event: { pull_request: { base: { sha: base }, head: { sha: head }, draft: false } },
      merge,
    });
    assert.equal(candidate.verified, true);
    assert.deepEqual(candidate.changedPaths, ["apps/web/src/file.ts"]);
  } finally {
    for (const [key, value] of Object.entries(saved)) {
      if (value === undefined) delete process.env[key];
      else process.env[key] = value;
    }
    rmSync(root, { recursive: true, force: true });
  }
});

test(
  "isolated-source verifies unfiltered direct/transitive matches and retains conservative full fallback",
  { timeout: 360_000 },
  async () => {
    const root = makeTemp("kandev-affected-vitest-isolated-");
    try {
      const apps = path.join(root, "apps");
      const web = path.join(apps, "web");
      mkdirSync(web, { recursive: true });
      const skip = new Set(["node_modules", "dist", ".vite", ".cache"]);
      cpSync(REAL_WEB_ROOT, web, {
        recursive: true,
        filter(current) {
          const base = path.basename(current);
          return !skip.has(base) &&
            !/^test-results-[12]\.json$/.test(base) &&
            !/^frontend-timing-[12]\.json$/.test(base);
        },
      });
      for (const file of ["tsconfig.json", "package.json", "pnpm-workspace.yaml", "pnpm-lock.yaml"]) {
        const source = path.join(REPO_ROOT, "apps", file);
        if (existsSync(source)) cpSync(source, path.join(apps, file));
      }
      writeFile(
        path.join(root, ".github/scripts/frontend-timings.mjs"),
        readFileSync(path.join(REPO_ROOT, ".github/scripts/frontend-timings.mjs"), "utf8"),
      );
      for (const dir of ["packages", "backend"]) {
        const source = path.join(REPO_ROOT, "apps", dir);
        if (existsSync(source)) symlinkSync(realpathSync(source), path.join(apps, dir), "dir");
      }
      symlinkModules(web, root);

      // Assert the public collection helper never forwards filters to Vitest.
      const branchSpec = { project: { name: "node" }, moduleId: path.join(REAL_WEB_ROOT, "lib/utils/branch-filter.test.ts") };
      const repoSpec = { project: { name: "node" }, moduleId: path.join(REAL_WEB_ROOT, "lib/utils/repo-filter.test.ts") };
      const ansiSpec = { project: { name: "node" }, moduleId: path.join(REAL_WEB_ROOT, "lib/utils/ansi.test.ts") };
      const calls = [];
      const fakeVitest = {
        config: {},
        async globTestSpecifications(...args) {
          calls.push({ method: "globTestSpecifications", args });
          return [branchSpec, repoSpec, ansiSpec];
        },
        async getRelevantTestSpecifications(...args) {
          calls.push({ method: "getRelevantTestSpecifications", args });
          return [branchSpec, repoSpec];
        },
      };
      const mockCollected = await collectNativeQueries(
        fakeVitest,
        REAL_WEB_ROOT,
        [[path.join(REAL_WEB_ROOT, "lib/utils/branch-filter.ts")]],
      );
      assert.equal(mockCollected.catalog.count, 3);
      assert.equal(calls.length, 2);
      assert.equal(calls.find((call) => call.method === "globTestSpecifications").args.length, 0);
      assert.equal(calls.find((call) => call.method === "getRelevantTestSpecifications").args.length, 0);

      const branchPath = path.join(web, "lib/utils/branch-filter.ts");
      const originalSource = readFileSync(branchPath, "utf8");
      const editedSource = originalSource.replace(
        "const SCORE_LEAF_EXACT = 0.95;",
        "const SCORE_LEAF_EXACT = 0.94;",
      );
      assert.notEqual(editedSource, originalSource);
      writeFileSync(branchPath, editedSource);
      const diff = originalSource
        .split("\n")
        .map((line, index) => [index + 1, line])
        .filter(([lineNumber]) => /SCORE_LEAF_EXACT/.test(originalSource.split("\n")[lineNumber - 1]))
        .map(([lineNumber]) => `${lineNumber}: SCORE_LEAF_EXACT changed 0.95 -> 0.94`)
        .join("\n");
      assert.match(diff, /SCORE_LEAF_EXACT changed/);

      const native = await runNativeQuery({
        webRoot: web,
        related: [branchPath],
        timeoutMs: 300_000,
        maxOldSpaceMb: 12_288,
      });
      assert.equal(native.status, "ok", native.error ?? "");
      assert.equal(native.queries[0].status, "ok", native.error ?? "");
      assert.ok(native.catalog.count > 1000);
      const catalogIdentities = new Set(native.catalog.entries.map((entry) => entry.identity));
      for (const control of [
        "node:lib/utils/branch-filter.test.ts",
        "node:lib/utils/repo-filter.test.ts",
        "node:lib/utils/ansi.test.ts",
      ]) {
        assert.ok(catalogIdentities.has(control), `missing discovered control ${control}`);
      }
      const matches = native.queries[0].matches;
      assert.ok(matches.includes("node:lib/utils/branch-filter.test.ts"), "direct consumer missing");
      assert.ok(matches.includes("node:lib/utils/repo-filter.test.ts"), "transitive consumer missing");
      assert.ok(!matches.includes("node:lib/utils/ansi.test.ts"), "unrelated control matched");
      assert.ok(matches.length < native.catalog.count, "native query selected the full catalog");
      assert.ok(matches.length >= 2);
      assert.equal(native.queries[0].related.length, 1);
      assert.equal(native.queries[0].related[0], branchPath);

      const graph = buildWebGraph({
        webRoot: web,
        extraFiles: ["lib/utils/branch-filter.ts"],
        catalogPaths: native.catalog.entries.map((entry) => entry.path),
      });
      assert.equal(graph.complete, true, JSON.stringify(graph.unresolved.slice(0, 5)));
      assert.deepEqual(graph.graph.get("lib/utils/branch-filter.test.ts"), ["lib/utils/branch-filter.ts"]);
      assert.ok(graph.graph.get("lib/utils/repo-filter.ts").includes("lib/utils/branch-filter.ts"));
      assert.ok(graph.graph.get("lib/utils/repo-filter.test.ts").includes("lib/utils/repo-filter.ts"));
      const closure = consumers([graph.graph], ["lib/utils/branch-filter.ts"]);
      assert.ok(closure.includes("lib/utils/branch-filter.test.ts"));
      assert.ok(closure.includes("lib/utils/repo-filter.test.ts"));
      assert.ok(!closure.includes("lib/utils/ansi.test.ts"));

      const analysis = analyzeCandidate({
        webRoot: web,
        candidate: syntheticCandidate(["apps/web/lib/utils/branch-filter.ts"]),
        baseContents: { "apps/web/lib/utils/branch-filter.ts": originalSource },
        catalog: native.catalog,
        native,
      });
      assert.deepEqual(analysis.native.matches, matches);
      assert.ok(analysis.proposal.conservativeMatches.includes("node:lib/utils/branch-filter.test.ts"));
      assert.ok(analysis.proposal.conservativeMatches.includes("node:lib/utils/repo-filter.test.ts"));
      assert.ok(!analysis.proposal.conservativeMatches.includes("node:lib/utils/ansi.test.ts"));
      assert.ok(analysis.proposal.conservativeMatches.length < native.catalog.count);
      assert.equal(analysis.proposal.mode, "full");
      assert.deepEqual(analysis.proposal.reasons.map((reason) => reason.code), ["host-importer-unbounded"]);
      assert.equal(analysis.hostImporter.status, "sole");
      assert.equal(analysis.proposal.selected.length, native.catalog.count);
      const independentClosure = new Set(closure);
      const expectedIndependent = native.catalog.entries
        .filter((entry) => independentClosure.has(entry.path))
        .map((entry) => entry.identity)
        .sort();
      assert.deepEqual(analysis.proposal.independentMatches, expectedIndependent);
      const expectedConservative = [...new Set([...expectedIndependent, ...matches])].sort();
      assert.deepEqual(analysis.proposal.conservativeMatches, expectedConservative);
    } finally {
      rmSync(root, { recursive: true, force: true });
    }
  },
);

// @covers AC-PLATFORM-VITEST-SELECTION-001.2
test("seeded-misses compares real changed and related exits with full and extended triggers", async (t) => {
  const root = makeTemp("vs-");
  t.after(() => rmSync(root, { recursive: true, force: true }));
  const web = path.join(root, "apps/web");
  const sensitive = [
    "../../CHANGELOG.md", "../pnpm-lock.yaml", "../pnpm-workspace.yaml", "../package.json",
    "package.json", "vitest.config.mjs", "vite.config.ts", "tsconfig.json", "vitest.setup.ts",
    "scripts/vitest-reviewed-projects.json", "scripts/generate-example.ts", "src/generated/output.ts",
    "src/locales/en/task.json", "src/locales/pseudo/task.json", "src/settings-routes.tsx",
  ];
  const files = {
    ".gitignore": "node_modules/\n",
    "package.json": '{"type":"module"}',
    "vitest.config.mjs": `import { configDefaults } from "vitest/config";
      export default { test: { name: "node", globals: true, pool: "threads", maxWorkers: 1,
        passWithNoTests: false, retry: 1, setupFiles: ["./setup.js"],
        forceRerunTriggers: [...configDefaults.forceRerunTriggers, process.cwd() + "/configured.txt",
          ...(process.env.EXTEND ? ${JSON.stringify(["fixture.txt", ...sensitive].map(p => path.resolve(web, p)))} : [])] } };`,
    "retries.mjs": `export default class {
      onTestCaseResult(test) { console.error("RETRY=" + test.diagnostic().retryCount) }
    }`,
    "setup.js": "",
    "fixture.txt": "ok",
    "configured.txt": "ok",
    "leaf.js": "export const value = 1",
    "middle.js": 'export { value } from "./leaf.js"',
    "owner.test.js": 'import { value } from "./middle.js"; it("transitive", () => expect(value).toBe(1))',
    "reader.test.js": 'import { readFileSync } from "node:fs"; it("runtime", () => expect(readFileSync("fixture.txt","utf8")).toBe("ok"))',
    "other.test.js": 'it("other", () => expect(true).toBe(true))',
  };
  const base = initFixtureGit(root, Object.fromEntries(Object.entries(files).map(([k,v]) => ["apps/web/" + k,v])));
  symlinkModules(web, root);
  const all = ["other", "owner", "reader"];
  const cli = path.join(REAL_WEB_ROOT, "node_modules/vitest/vitest.mjs");
  function run(args, names, failed, extended = false) {
    const result = spawnSync(process.execPath, [cli, ...args, "--reporter=json", "--reporter=./retries.mjs"], {
      cwd: web, encoding: "utf8", timeout: 30000,
      env: fixtureGitEnvironment({ PATH: process.env.PATH, TMPDIR: root, HOME: root, ...(extended && { EXTEND: "1" }) }),
    });
    assert.equal(result.status, failed || (!names.length && args[0] === "run") ? 1 : 0, result.stderr + result.stdout.slice(-600));
    const report = JSON.parse(result.stdout);
    assert.deepEqual(report.testResults.map(r => path.relative(web, r.name)).sort(), names.map(n => n + ".test.js"));
    const retries = [...result.stderr.matchAll(/RETRY=(\d+)/g)].map(match => Number(match[1]));
    assert.equal(retries.reduce((a, b) => a + b, 0), Number(failed !== "collection" && failed !== undefined));
    assert.equal(report.numTotalTests, names.length - Number(failed === "collection"));
    assert.equal(report.numFailedTests, Number(Boolean(failed && failed !== "collection")));
    if (failed) {
      const file = report.testResults.find(r => r.status === "failed");
      if (failed === "collection") assert.match(file.message, /seeded collection/);
      else assert.equal(file.assertionResults[0].fullName, failed);
    }
  }
  run(["run"], all);
  for (const [edits, subset, failure] of [
    [{ "setup.js": "// setup" }, all, undefined],
    [{ "configured.txt": "changed" }, all, undefined],
    [{ "fixture.txt": "bad" }, [], "runtime"],
    [{ "fixture.txt": "bad", "other.test.js": files["other.test.js"] + "\n" }, ["other"], "runtime"],
    [{ "leaf.js": "export const value = 0" }, ["owner"], "transitive"],
    [{ "leaf.js": 'throw Error("seeded collection")' }, ["owner"], "collection"],
    [{ "leaf.js": "let calls = 0; export const value = { valueOf: () => ++calls }",
       "owner.test.js": files["owner.test.js"].replace("expect(value)", "expect(+value)").replace("toBe(1)", "toBe(2)") }, ["owner"], null],
  ]) {
    runGit(root, ["restore", "."]);
    const paths = Object.keys(edits).map(file => path.join(web, file));
    for (const [file, value] of Object.entries(edits)) writeFile(path.join(web, file), value);
    assert.deepEqual(runGit(root, ["diff", "--name-only"]).split("\n"), Object.keys(edits).map(p => "apps/web/" + p).sort());
    run(["run"], all, failure);
    for (const args of [["run", "--changed=" + base], ["related", "--run", ...paths]]) {
      run(args, subset, failure === "runtime" ? undefined : failure);
      if (failure === "runtime") run(args, all, failure, true);
    }
  }
  runGit(root, ["restore", "."]);
  for (const file of sensitive) {
    const absolute = path.resolve(web, file);
    if (!existsSync(absolute)) writeFile(absolute, file.endsWith(".json") ? "{}" : "");
    run(["related", "--run", absolute], all, undefined, true);
  }
});

// @covers AC-PLATFORM-VITEST-SELECTION-001.3
test("feasibility requires a real attributable strict subset after mandatory coverage", async (t) => {
  const { selectionFeasibility } = await import("./affected-vitest.mjs");
  const { fixture } = costFixture();
  const root = makeTemp("vs-feasibility-");
  t.after(() => rmSync(root, { recursive: true, force: true }));
  for (const [index, pair] of fixture.pairs.entries()) {
    writeFile(path.join(root, `test-results-${index + 1}.json`), JSON.stringify(pair.native));
    writeFile(path.join(root, `frontend-timing-${index + 1}.json`), JSON.stringify(pair.timing));
  }
  writeFile(path.join(root, "frontend-timing-input.json"), JSON.stringify(fixture.snapshot));
  const ids = fixture.catalog.map(x => x.identity);
  const selected = ids.slice(0, 2);
  const selection = { changed: [ids[0]], native: [ids[0]], conservative: selected };
  const loadEvidence = () => {
    const loaded = loadShardArtifacts(root);
    return analyzeShardReports({ ...fixture, pairs: loaded.pairs, inputErrors: loaded.inputErrors, selection });
  };
  const evidence = loadEvidence();
  const producer = {
    runId: fixture.snapshot.runId, attempt: fixture.snapshot.attempt, event: "pull_request",
    repository: "kdlbs/kandev", merge: fixture.snapshot.sourceSha, workflowId: 10,
    workflowPath: ".github/workflows/frontend-tests.yml", snapshotDigest: fixture.snapshot.digest,
  };
  const jobs = [1, 2].map(shard => ({
    ...producer, shard, jobId: shard + 10,
    digest: sha256(JSON.stringify([
      hashFile(path.join(root, `frontend-timing-${shard}.json`)),
      hashFile(path.join(root, `test-results-${shard}.json`)),
    ])),
  }));
  const provenance = { producer, jobs, artifacts: structuredClone(jobs) };
  const input = {
    kind: "pr", verified: true, reasons: [], catalog: fixture.catalog, evidence,
    policy: { version: 1, mandatory: [ids[1]] }, manifest: selected,
    sources: { changed: selection.changed, related: selection.native, independent: [ids[0]] },
    provenance, bounded: true,
  };
  const result = selectionFeasibility(input);
  assert.equal(result.decision, "go");
  assert.deepEqual(result.excluded, ids.slice(2));
  for (const change of [
    { kind: "control" }, { verified: false }, { reasons: [{ code: "unsupported-path" }] },
    { policy: null }, { policy: { version: 1, mandatory: ids } },
    { policy: { version: 1, mandatory: ["node:unknown.test.ts"] } },
    { manifest: [ids[0], ids[2]] }, { manifest: [...selected, ids[1]] },
    { provenance: { ...provenance, artifacts: [jobs[0], { ...jobs[1], workflowId: 99 }] } },
    { provenance: { ...provenance, artifacts: [jobs[0], { ...jobs[1], attempt: "2" }] } },
    { provenance: { ...provenance, producer: { ...producer, event: "push" } } },
    { manifest: [ids[0], ids[2]], policy: { version: 1, mandatory: [ids[2]] } },
    { provenance: false }, { bounded: false }, { evidence: { ...evidence, complete: false } },
    { evidence: { ...evidence, shards: [evidence.shards[0], { ...evidence.shards[1], reportDigest: null }] } },
    { sources: { ...input.sources, changed: [] } },
  ]) assert.equal(selectionFeasibility({ ...input, ...change }).decision, "no-go", Object.keys(change)[0]);
  for (const file of ["test-results-2.json", "frontend-timing-1.json"]) {
    const filename = path.join(root, file);
    const original = readFileSync(filename, "utf8");
    // Whitespace preserves report semantics while changing the bytes.
    writeFile(filename, original + "\n");
    const replacement = loadEvidence();
    assert.equal(replacement.complete, true, file);
    assert.ok(selectionFeasibility({ ...input, evidence: replacement }).blockers.includes("unverified-producers"), file);
    writeFile(filename, original);
  }
});

// @covers AC-PLATFORM-VITEST-SELECTION-001.1
test("broad-fallback executes the real boot default importer with a local sentinel", t => {
  const { root, web } = createPolicyFixture();
  t.after(() => rmSync(root, { recursive: true, force: true }));
  symlinkModules(web, root);
  const plugins = path.join(web, "lib/plugins");
  cpSync(path.join(REAL_WEB_ROOT, "lib/plugins/boot.ts"), path.join(plugins, "boot.ts"));
  writeFile(path.join(plugins, "host-api.ts"), "export const buildHostApi = () => ({})");
  writeFile(path.join(plugins, "sidebar-grouping-catalog.ts"), "export const seedSidebarGroupingCatalog = () => {}");
  writeFile(path.join(plugins, "registry.ts"), "export const pluginRegistry = new Proxy({}, {get: () => () => {}})");
  writeFile(path.join(web, "lib/config.ts"), "export const getBackendConfig = () => ({apiBaseUrl: globalThis.originOverride})");
  writeFile(path.join(web, "vitest.config.ts"), `export default {
    resolve: { alias: { "@": process.cwd() } }, test: { environment: "happy-dom", pool: "threads", maxWorkers: 1 }
  }`);
  writeFile(path.join(plugins, "dependency.ts"), "export const value = 'loaded'");
  for (const id of ["relative", "file", "alias", "root", "encoded", "normalized"]) {
    writeFile(path.join(plugins, id + ".ts"), `import { value } from "./dependency";
      globalThis.seen = value + "${id}";`);
  }
  writeFile(path.join(plugins, "host.test.ts"), `
    import { it, expect, vi } from "vitest";
    import { bootPlugins } from "./boot";
    import { pathToFileURL } from "node:url";
    it("loads caller supplied URLs", async () => {
      for (const [id, bundleUrl, origin] of [
        ["relative", "./relative.ts", ""],
        ["file", pathToFileURL(process.cwd() + "/lib/plugins/file.ts").href, "https://invalid.invalid"],
        ["alias", "@/lib/plugins/alias.ts", ""],
        ["root", "/lib/plugins/root.ts", ""],
        ["encoded", pathToFileURL(process.cwd() + "/lib/plugins/encoded.ts").href.replace("/encoded.ts", "/%65ncoded.ts"), ""],
        ["normalized", "./unused/../normalized.ts", ""],
      ]) {
        globalThis.originOverride = origin;
        bootPlugins({plugins: [{id, name:id, bundleUrl}]}, {});
        await vi.waitFor(() => expect(globalThis.seen).toBe("loaded" + id));
      }
    });
  `);
  const result = spawnSync(process.execPath, [path.join(REAL_WEB_ROOT, "node_modules/vitest/vitest.mjs"), "run", "host.test.ts"], {
    cwd: web, timeout: 30000, encoding: "utf8", env: { PATH: process.env.PATH, HOME: root, TMPDIR: root },
  });
  assert.equal(result.status, 0, result.stderr.slice(-2500));
});

// @covers AC-PLATFORM-VITEST-SELECTION-001.1
test("native-candidate separates two-tree exclusions, missing units and project drift", () => {
  const fixture = createPolicyFixture();
  try {
    const paths = ["e2e/tests/example.spec.ts", "e2e/helpers/example.test.ts", "src/settings-routes.tsx"];
    for (const file of paths) writeFile(path.join(fixture.web, file), "export {};");
    const baseCatalog = structuredClone(fixture.catalogEntries);
    baseCatalog[0].identity = baseCatalog[0].identity.replace("node:", "browser:");
    const candidate = syntheticCandidate(paths.map(file => "apps/web/" + file));
    const result = analyzeCandidate({
      webRoot: fixture.web, candidate, baseCatalog, verifiedExclusions: [paths[0]],
      baseContents: Object.fromEntries(candidate.changedPaths.map(p => [p, "export {};"])),
      catalog: fixture.catalogEntries, native: { status: "ok", matches: [] },
    });
    for (const [code, file] of [["excluded-e2e-spec", paths[0]], ["discovery-mismatch", paths[1]],
      ["runtime-input", paths[2]], ["project-drift", baseCatalog[0].path]]) {
      assert.ok(result.reasons.some(r => r.code === code && r.path === "apps/web/" + file), code);
    }
    assert.equal(result.proposal.mode, "full");
  } finally {
    rmSync(fixture.root, { recursive: true, force: true });
  }
});

// @covers AC-PLATFORM-VITEST-SELECTION-001.1
test("Git comparison rejects incomplete history and unsafe paths", (t) => {
  const root = makeTemp("vs-history-");
  t.after(() => rmSync(root, { recursive: true, force: true }));
  const base = initFixtureGit(root, { "apps/web/src/a.test.ts": "export {};\n" });
  writeFile(path.join(root, "apps/web/src/a.test.ts"), "export const test = true;\n");
  runGit(root, ["commit", "-qam", "edit test"]);
  const head = runGit(root, ["rev-parse", "HEAD"]);
  const merge = makeMergeCommit(root, base, head);
  const event = { pull_request: { base: { sha: base }, head: { sha: head } } };
  const input = { repoRoot: root, event, merge };
  assert.equal(verifyCumulativeCandidate(input).verified, true);
  writeFile(path.join(root, ".git/shallow"), base + "\n");
  assert.equal(verifyCumulativeCandidate(input).reasons[0].code, "unverified-history");
  rmSync(path.join(root, ".git/shallow"));
  writeFile(path.join(root, "apps/web/src/unsafe\nname.test.ts"), "export {};\n");
  runGit(root, ["add", "."]);
  runGit(root, ["commit", "-qm", "add unsafe path"]);
  const unsafe = runGit(root, ["rev-parse", "HEAD"]);
  const blocked = verifyCumulativeCandidate({
    repoRoot: root,
    event: { pull_request: { base: { sha: base }, head: { sha: unsafe } } },
    merge: makeMergeCommit(root, base, unsafe),
  });
  assert.equal(blocked.reasons[0].code, "unsafe-path");
});

// @covers AC-PLATFORM-VITEST-SELECTION-001.1
test("Git tree inventory compares project paths and rejects unrepresentable entries", { skip: process.platform === "win32" }, (t) => {
  const root = makeTemp("vs-trees-");
  t.after(() => rmSync(root, { recursive: true, force: true }));
  const rules = ["scripts/vitest-project-selection.ts", "vitest.config.ts"];
  const file = "src/café space.test.ts";
  const excluded = "e2e/tests/example.spec.ts";
  const base = initFixtureGit(root, {
    ...Object.fromEntries(rules.map(rule => ["apps/web/" + rule, readFileSync(path.join(REAL_WEB_ROOT, rule))])),
    "apps/web/scripts/vitest-reviewed-projects.json": JSON.stringify({ node: [file], browser: [] }),
    ["apps/web/" + file]: "export {};\n",
    "apps/web/src/old.test.ts": "export {};\n",
  });
  rmSync(path.join(root, "apps/web/src/old.test.ts"));
  writeFile(path.join(root, "apps/web", excluded), "export {};\n");
  runGit(root, ["add", "-A"]);
  runGit(root, ["commit", "-qm", "replace unit with E2E spec"]);
  const merge = runGit(root, ["rev-parse", "HEAD"]);
  const candidate = { verified: true, base, merge, changedPaths: ["apps/web/" + excluded, "README.md"] };
  const catalog = [{ identity: "node:" + file, path: file }];
  const unknown = { baseCatalog: null, verifiedExclusions: [] };
  assert.deepEqual(compareProjectTrees(root, candidate, catalog), {
    baseCatalog: [catalog[0], { identity: "browser-english:src/old.test.ts", path: "src/old.test.ts" }],
    verifiedExclusions: [excluded],
  });
  assert.deepEqual(compareProjectTrees(root, candidate, [{ ...catalog[0], path: "src/wrong.test.ts" }]), unknown);

  const commitVariant = () => {
    runGit(root, ["add", "-A"]);
    runGit(root, ["commit", "-qm", "vary tree inputs"]);
    return { ...candidate, merge: runGit(root, ["rev-parse", "HEAD"]) };
  };
  writeFile(path.join(root, "apps/web", rules[1]), "export default {};\n");
  assert.deepEqual(compareProjectTrees(root, commitVariant(), catalog), unknown);
  runGit(root, ["checkout", "--detach", merge]);

  // A non-UTF-8 Git path is distinct from a string containing U+FFFD.
  const unrepresentable = Buffer.concat([Buffer.from(root + "/apps/web/src/"), Buffer.from([255]), Buffer.from(".test.ts")]);
  writeFileSync(unrepresentable, "export {};\n");
  const invalid = commitVariant();
  assert.deepEqual(compareProjectTrees(root, invalid, [
    ...catalog, { identity: "browser-locales:src/�.test.ts", path: "src/�.test.ts" },
  ]), unknown);
  runGit(root, ["checkout", "--detach", merge]);
  writeFile(path.join(root, "apps/web/e2e/tests", "unsafe\\name.spec.ts"), "export {};\n");
  assert.deepEqual(compareProjectTrees(root, commitVariant(), catalog), unknown);
});

// @covers AC-PLATFORM-VITEST-SELECTION-001.3
test("replay rejects foreign metadata before running candidate tests", async (t) => {
  const root = makeTemp("vs-replay-metadata-");
  t.after(() => rmSync(root, { recursive: true, force: true }));
  const { fixture, run, jobs } = costFixture();
  const writeJson = (file, value) => writeFile(path.join(root, file), JSON.stringify(value));
  for (const [index, pair] of fixture.pairs.entries()) {
    writeJson("test-results-" + (index + 1) + ".json", pair.native);
    writeJson("frontend-timing-" + (index + 1) + ".json", pair.timing);
  }
  writeJson("frontend-timing-input.json", fixture.snapshot);
  writeJson("run.json", { ...run, workflow_id: 20 });
  writeJson("jobs.json", jobs);
  const metadata = { runId: run.id, attempt: run.run_attempt, sourceSha: fixture.snapshot.sourceSha,
    eventName: run.event, workflowId: 20, headSha: run.head_sha };
  for (const [override, reason] of [
    [{ eventName: "push" }, "foreign-event"],
    [{ workflowId: 21 }, "foreign-workflow"],
    [{ headSha: "b".repeat(40) }, "foreign-head"],
    [{ attempt: 2 }, "run-attempt-mismatch"],
    [{ artifacts: [{ files: [{ path: "test-results-2.json", sha256: SHA_A }] }] }, "artifact-file-digest-mismatch"],
  ]) {
    writeJson("metadata.json", { ...metadata, ...override });
    const sample = await replayPrSample({ inputDir: root, entry: { dir: "." } });
    assert.ok(sample.blocked.some(item => item.code === reason), reason);
  }
});

// @covers AC-PLATFORM-VITEST-SELECTION-002.1
test("qualified full-CI shard jobs are diagnostic until the admitted producer is verified", () => {
  const { run, jobs } = costFixture();
  const parent = { ...run, path: ".github/workflows/full-ci.yml", repository: { full_name: "kdlbs/kandev" } };
  const children = jobs.jobs.map(job => ({ ...job, name: "Frontend full suite / " + job.name }));
  const reported = extractJobEvidence({ run: parent, jobs: children });
  assert.equal(reported.available, false);
  assert.deepEqual([reported.shards[1].jobId, reported.shards[2].jobId], children.map(job => job.id));
  assert.ok(reported.missing.includes("admitted frontend producer proof unavailable"));
  for (const wrong of [{ ...parent, path: ".github/workflows/other.yml" }, { ...parent, event: "push" }]) {
    assert.equal(extractJobEvidence({ run: wrong, jobs: children }).shards[1], null);
  }
  const foreignJob = { ...children[1], name: "Foreign suite / Frontend Tests (2/2)" };
  assert.equal(extractJobEvidence({ run: parent, jobs: [children[0], foreignJob] }).shards[2], null);
  const earlier = { ...children[1], run_attempt: 2 };
  assert.equal(extractJobEvidence({ run: parent, jobs: [children[0], earlier] }).available, false);
});
