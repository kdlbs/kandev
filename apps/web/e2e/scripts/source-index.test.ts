import { execFileSync, spawnSync } from "node:child_process";
import { createHash } from "node:crypto";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { afterEach, describe, expect, it } from "vitest";
import { MAX_ATTEMPT_BYTES } from "./source-map";
import {
  COVERAGE_VERSION,
  SourceIndexError,
  buildSourceIndex,
  compactCoverageDirectory,
  decodeCaseIndexes,
  encodeCaseIndexes,
  encodeCoverageSources,
  localReadback,
  parseCoverageEnvelope,
  remainingReportBudgetSeconds,
  serializeSourceIndex,
  writeCoverageEnvelope,
  type BuildIdentity,
  type CoverageAttemptRecord,
  type CoverageEnvelope,
  type CoverageProducer,
  type SourceIndex,
} from "./source-index";
import type { CatalogCase } from "./native-catalog";
import {
  CONTAINER_SHARD_COUNT,
  NORMAL_SHARD_COUNT,
  createShardPlan,
  catalogUnitsFromCases,
  validateShardManifest,
  type Cohort,
  type ShardManifest,
} from "./plan-shards";
import { writeShardMetadata } from "./planned-processes";

const directories: string[] = [];
afterEach(() => {
  for (const directory of directories.splice(0))
    fs.rmSync(directory, { recursive: true, force: true });
});

const buildDigest = "d".repeat(64);
const cases: CatalogCase[] = [
  { project: "chromium", file: "tests/example.spec.ts", testId: "desktop-id" },
  { project: "mobile-chrome", file: "tests/mobile.spec.ts", testId: "phone-id" },
  { project: "containers", file: "tests/docker.spec.ts", testId: "docker-id" },
];
const sourceRecord = (
  retry: number,
  pathName: string,
  units: number,
  status: CoverageAttemptRecord["status"] = "passed",
): CoverageAttemptRecord => ({
  version: COVERAGE_VERSION,
  project: "chromium",
  testId: "desktop-id",
  repeat: 0,
  retry,
  declaredFile: "tests/example.spec.ts",
  status,
  expectedStatus: status === "skipped" ? "skipped" : "passed",
  complete: true,
  reasons: [],
  counts: {
    mapped: units,
    unmapped: 0,
    excluded: 0,
    total: units,
    evaluation: Math.floor(units / 2),
    activity: units - Math.floor(units / 2),
    pages: 1,
  },
  sources: encodeCoverageSources([
    {
      path: pathName,
      startup: Math.floor(units / 3),
      postLoad: units - Math.floor(units / 3),
      loaded: units + 13,
    },
  ]),
  collectionMs: 10,
  profilerMs: 5,
});

type AttemptFixture = {
  caseIndex: number;
  cohort: Cohort;
  partition: number;
  retry: number;
  status: CoverageAttemptRecord["status"];
  expectedStatus: string;
  record?: CoverageAttemptRecord;
};

function crc32(data: Buffer): number {
  let crc = 0xffffffff;
  for (const byte of data) {
    crc ^= byte;
    for (let bit = 0; bit < 8; bit += 1) {
      crc = (crc >>> 1) ^ (crc & 1 ? 0xedb88320 : 0);
    }
  }
  return (crc ^ 0xffffffff) >>> 0;
}

function writeStoredZip(filePath: string, entries: Array<{ name: string; data: Buffer }>): void {
  const localParts: Buffer[] = [];
  const centralParts: Buffer[] = [];
  let offset = 0;
  for (const entry of entries) {
    const name = Buffer.from(entry.name, "utf8");
    const crc = crc32(entry.data);
    const local = Buffer.alloc(30);
    local.writeUInt32LE(0x04034b50, 0);
    local.writeUInt16LE(20, 4);
    local.writeUInt16LE(0x0800, 6);
    local.writeUInt16LE(0, 8);
    local.writeUInt16LE(0, 10);
    local.writeUInt16LE(0, 12);
    local.writeUInt32LE(crc, 14);
    local.writeUInt32LE(entry.data.length, 18);
    local.writeUInt32LE(entry.data.length, 22);
    local.writeUInt16LE(name.length, 26);
    local.writeUInt16LE(0, 28);
    localParts.push(local, name, entry.data);

    const central = Buffer.alloc(46);
    central.writeUInt32LE(0x02014b50, 0);
    central.writeUInt16LE(20, 4);
    central.writeUInt16LE(20, 6);
    central.writeUInt16LE(0x0800, 8);
    central.writeUInt16LE(0, 10);
    central.writeUInt16LE(0, 12);
    central.writeUInt16LE(0, 14);
    central.writeUInt32LE(crc, 16);
    central.writeUInt32LE(entry.data.length, 20);
    central.writeUInt32LE(entry.data.length, 24);
    central.writeUInt16LE(name.length, 28);
    central.writeUInt16LE(0, 30);
    central.writeUInt16LE(0, 32);
    central.writeUInt16LE(0, 34);
    central.writeUInt16LE(0, 36);
    central.writeUInt32LE(0, 38);
    central.writeUInt32LE(offset, 42);
    centralParts.push(central, name);
    offset += local.length + name.length + entry.data.length;
  }
  const centralDirectory = Buffer.concat(centralParts);
  const end = Buffer.alloc(22);
  end.writeUInt32LE(0x06054b50, 0);
  end.writeUInt16LE(0, 4);
  end.writeUInt16LE(0, 6);
  end.writeUInt16LE(entries.length, 8);
  end.writeUInt16LE(entries.length, 10);
  end.writeUInt32LE(centralDirectory.length, 12);
  end.writeUInt32LE(offset, 16);
  end.writeUInt16LE(0, 20);
  fs.writeFileSync(filePath, Buffer.concat([...localParts, centralDirectory, end]));
}

function fixture(options: { primaryPath?: string } = {}) {
  const primaryPath = options.primaryPath ?? "apps/web/src/alpha.ts";
  const root = fs.mkdtempSync(path.join(os.tmpdir(), "kandev-source-index-"));
  directories.push(root);
  const webRoot = path.join(root, "apps/web");
  for (const file of [
    "src/alpha.ts",
    "src/beta.ts",
    "src/gamma.ts",
    "e2e/playwright.config.ts",
    "e2e/tests/example.spec.ts",
    "e2e/tests/mobile.spec.ts",
    "e2e/tests/docker.spec.ts",
  ]) {
    fs.mkdirSync(path.dirname(path.join(webRoot, file)), { recursive: true });
    fs.writeFileSync(path.join(webRoot, file), `// ${file}\n`);
  }
  const git = (...args: string[]) =>
    execFileSync("git", args, { cwd: root, encoding: "utf8", stdio: "pipe" }).trim();
  git("init");
  git("add", ".");
  git(
    "-c",
    "user.name=Fixture",
    "-c",
    "user.email=fixture@example.invalid",
    "-c",
    "commit.gpgsign=false",
    "commit",
    "-m",
    "fixture",
  );
  const sha = git("rev-parse", "HEAD");
  const manifestDir = path.join(root, "manifests");
  fs.mkdirSync(manifestDir, { recursive: true });
  const catalogPath = path.join(manifestDir, "native-catalog.json");
  fs.writeFileSync(
    catalogPath,
    JSON.stringify({ version: 1, source: { sha, runId: "100", runAttempt: "1" }, cases }),
  );
  const mergeUnits = (manifest: ShardManifest): ShardManifest => {
    const target = manifest.shards.find((shard) => shard.files.length > 0) ?? manifest.shards[0]!;
    for (const shard of manifest.shards) {
      if (shard === target) continue;
      target.units.push(...shard.units);
      shard.units = [];
      shard.files = [];
      shard.predictedSeconds = 0;
    }
    target.units.sort((left, right) => left.id.localeCompare(right.id));
    target.files = [...new Set(target.units.map((unit) => unit.file))].sort();
    target.predictedSeconds = target.units.reduce(
      (total, unit) => total + unit.estimatedSeconds,
      0,
    );
    return manifest;
  };
  const manifests: Record<Cohort, ShardManifest> = {
    normal: mergeUnits(
      createShardPlan(catalogUnitsFromCases(webRoot, "normal", cases), {
        cohort: "normal",
        shardCount: NORMAL_SHARD_COUNT,
        generatedAt: "2026-12-21T00:00:00Z",
      }),
    ),
    containers: mergeUnits(
      createShardPlan(catalogUnitsFromCases(webRoot, "containers", cases), {
        cohort: "containers",
        shardCount: CONTAINER_SHARD_COUNT,
        generatedAt: "2026-12-21T00:00:00Z",
      }),
    ),
  };
  for (const cohort of ["normal", "containers"] as const) {
    validateShardManifest(manifests[cohort], catalogUnitsFromCases(webRoot, cohort, cases));
    fs.writeFileSync(
      path.join(manifestDir, `${cohort}-summary.json`),
      JSON.stringify(manifests[cohort], null, 2),
    );
  }
  const inputDir = path.join(root, "reports");
  fs.mkdirSync(inputDir, { recursive: true });
  const build: BuildIdentity = {
    repository: "kdlbs/kandev",
    revision: sha,
    digest: buildDigest,
    lookupBytes: 1234,
  };
  const attempts: AttemptFixture[] = [
    {
      caseIndex: 0,
      cohort: "normal",
      partition: 1,
      retry: 0,
      status: "passed",
      expectedStatus: "passed",
      record: sourceRecord(0, primaryPath, 30),
    },
    {
      caseIndex: 1,
      cohort: "normal",
      partition: 2,
      retry: 0,
      status: "skipped",
      expectedStatus: "skipped",
      record: {
        ...sourceRecord(0, "apps/web/src/none.ts", 0, "skipped"),
        project: "mobile-chrome",
        testId: "phone-id",
        declaredFile: "tests/mobile.spec.ts",
        counts: {
          mapped: 0,
          unmapped: 0,
          excluded: 0,
          total: 0,
          evaluation: 0,
          activity: 0,
          pages: 0,
        },
        sources: [],
      },
    },
    {
      caseIndex: 2,
      cohort: "containers",
      partition: 1,
      retry: 0,
      status: "failed",
      expectedStatus: "passed",
      record: {
        ...sourceRecord(0, "apps/web/src/beta.ts", 12, "failed"),
        project: "containers",
        testId: "docker-id",
        declaredFile: "tests/docker.spec.ts",
      },
    },
    {
      caseIndex: 2,
      cohort: "containers",
      partition: 1,
      retry: 1,
      status: "passed",
      expectedStatus: "passed",
      record: {
        ...sourceRecord(1, "apps/web/src/gamma.ts", 18),
        project: "containers",
        testId: "docker-id",
        declaredFile: "tests/docker.spec.ts",
      },
    },
  ];
  const writeZip = (cohort: Cohort, partition: number, entries: AttemptFixture[]) => {
    const jsonl: string[] = [];
    const byProject = new Map<string, CatalogCase[]>();
    for (const attempt of entries) {
      const catalogCase = cases[attempt.caseIndex]!;
      const list = byProject.get(catalogCase.project) ?? [];
      list.push(catalogCase);
      byProject.set(catalogCase.project, list);
      const id = `result-${catalogCase.testId}-${attempt.retry}`;
      jsonl.push(
        JSON.stringify({ method: "onTestBegin", params: { result: { id, retry: attempt.retry } } }),
        JSON.stringify({
          method: "onTestEnd",
          params: {
            test: { testId: catalogCase.testId, expectedStatus: attempt.expectedStatus },
            result: {
              id,
              retry: attempt.retry,
              status: attempt.status,
              duration: 100,
              errors: [],
              attachments: [],
            },
          },
        }),
      );
    }
    const projects = [...byProject.entries()].map(([project, list]) => ({
      name: project,
      suites: [
        {
          title: "",
          entries: list.map((item) => ({
            testId: item.testId,
            location: { file: `tests/${path.basename(item.file)}` },
            title: item.testId,
          })),
        },
      ],
    }));
    jsonl.unshift(
      ...projects.map((project) => JSON.stringify({ method: "onProject", params: { project } })),
    );
    const report = Buffer.from(`${jsonl.join("\n")}\n`, "utf8");
    const zipPath = path.join(inputDir, `report-${cohort}-1-${partition}-0.zip`);
    writeStoredZip(zipPath, [{ name: "report.jsonl", data: report }]);
  };
  const partitions: Record<Cohort, Map<number, AttemptFixture[]>> = {
    normal: new Map(),
    containers: new Map(),
  };
  for (const attempt of attempts) {
    const map = partitions[attempt.cohort];
    map.set(attempt.partition, [...(map.get(attempt.partition) ?? []), attempt]);
  }
  for (const cohort of ["normal", "containers"] as const) {
    const shard = manifests[cohort].shards.find((item) => item.files.length > 0)!;
    writeShardMetadata(manifests[cohort], shard, "2026-12-21T00:00:00Z", 0, {
      outputDir: inputDir,
    });
    const scratch = path.join(root, `scratch-${cohort}`);
    const results: Array<{ partition: number; directory: string }> = [];
    for (const [partition, entries] of [...partitions[cohort].entries()].sort(
      (a, b) => a[0] - b[0],
    )) {
      const directory = path.join(scratch, String(partition));
      fs.mkdirSync(directory, { recursive: true });
      for (const attempt of entries) {
        const producer: CoverageProducer = { cohort, shard: 1, partition, attempt: 1 };
        const envelope: CoverageEnvelope = {
          version: COVERAGE_VERSION,
          producer,
          build,
          record: attempt.record!,
        };
        writeCoverageEnvelope(directory, envelope);
      }
      writeZip(cohort, partition, entries);
      const zipPath = path.join(inputDir, `report-${cohort}-1-${partition}-0.zip`);
      const blobDigest = createHash("sha256").update(fs.readFileSync(zipPath)).digest("hex");
      results.push({ partition, directory, blobDigest });
    }
    const metadata = compactCoverageDirectory({
      cohort,
      shard: 1,
      shardCount: manifests[cohort].shardCount,
      partitions: results,
      attempt: 1,
      build,
      collectionMs: 100,
    });
    fs.writeFileSync(path.join(inputDir, `coverage-${cohort}-1-metadata.json`), metadata.json);
  }
  const env: NodeJS.ProcessEnv = {
    GITHUB_REPOSITORY: "kdlbs/kandev",
    GITHUB_WORKFLOW: "E2E Tests",
    GITHUB_EVENT_NAME: "push",
    GITHUB_REF: "refs/heads/main",
    GITHUB_SHA: sha,
    GITHUB_RUN_ID: "100",
    GITHUB_RUN_ATTEMPT: "1",
    KANDEV_E2E_SELECTION: "",
    KANDEV_E2E_CATALOG_PRODUCER_ATTEMPT: "1",
    KANDEV_E2E_BUILD_ATTEMPT: "1",
    CHANGES_RESULT: "success",
    HELPER_COMPILE_RESULT: "success",
    BUILD_RESULT: "success",
    PLAYWRIGHT_IMAGE_RESULT: "success",
    E2E_RESULT: "success",
    E2E_CONTAINERS_RESULT: "success",
    E2E_KUBERNETES_COMPATIBILITY_RESULT: "success",
    DESKTOP_E2E_RESULT: "success",
    REQUIRED_EVIDENCE_OUTCOME: "success",
    COMPARE_OUTCOME: "success",
  };
  const buildIndex = (
    overrides: { env?: NodeJS.ProcessEnv; inputDir?: string; deadlineMs?: number } = {},
  ): SourceIndex =>
    buildSourceIndex({
      webRoot,
      inputDir: overrides.inputDir ?? inputDir,
      manifestDir,
      catalogPath,
      buildDigest,
      lookupBytes: 1234,
      env: overrides.env ?? env,
      mergeMs: 0,
      deadlineMs: overrides.deadlineMs,
    });
  const rewriteCoverage = (cohort: Cohort, mutate: (metadata: Record<string, unknown>) => void) => {
    const file = path.join(inputDir, `coverage-${cohort}-1-metadata.json`);
    const metadata = JSON.parse(fs.readFileSync(file, "utf8")) as Record<string, unknown>;
    mutate(metadata);
    fs.writeFileSync(file, JSON.stringify(metadata));
  };
  return {
    root,
    webRoot,
    inputDir,
    manifestDir,
    catalogPath,
    sha,
    env,
    build,
    attempts,
    buildIndex,
    rewriteCoverage,
  };
}

describe("source index lineage", () => {
  it("emits stable postings only for complete first-try passes", () => {
    const current = fixture();
    const index = current.buildIndex();
    expect(index.state).toBe("complete");
    expect(index.source).toMatchObject({
      repository: "kdlbs/kandev",
      workflow: "E2E Tests",
      sha: current.sha,
      runId: "100",
      reportAttempt: 1,
      catalogAttempt: 1,
      buildAttempt: 1,
      buildDigest,
    });
    expect(index.cases.map((item) => [item.project, item.file, item.testId])).toEqual([
      ["chromium", "tests/example.spec.ts", "desktop-id"],
      ["containers", "tests/docker.spec.ts", "docker-id"],
      ["mobile-chrome", "tests/mobile.spec.ts", "phone-id"],
    ]);
    expect(index.cases[0]).toMatchObject({
      eligible: true,
      primary: true,
      unknown: false,
      reasons: [],
      producer: { cohort: "normal", shard: 1, partition: 1, attempt: 1 },
    });
    expect(index.cases[0]!.attempts).toHaveLength(1);
    expect(index.cases[0]!.attempts[0]).toMatchObject({
      retry: 0,
      status: "passed",
      complete: true,
    });
    expect(index.cases[1]).toMatchObject({ eligible: false, primary: false, unknown: true });
    expect(index.cases[1]!.attempts.map((attempt) => [attempt.retry, attempt.status])).toEqual([
      [0, "failed"],
      [1, "passed"],
    ]);
    expect(index.cases[1]!.reasons).toContain("passed-after-retry");
    expect(index.cases[2]).toMatchObject({ eligible: false, primary: false, unknown: true });
    expect(index.cases[2]!.reasons).toContain("skipped");
    expect(index.sources).toHaveLength(1);
    expect(index.sources[0]).toMatchObject({
      path: "apps/web/src/alpha.ts",
      loadedCount: 1,
    });
    expect(decodeCaseIndexes(index.sources[0]!.startup, 3)).toEqual([0]);
    expect(decodeCaseIndexes(index.sources[0]!.postLoad, 3)).toEqual([0]);
    expect(decodeCaseIndexes(encodeCaseIndexes([0, 2]), 3)).toEqual([0, 2]);
    expect(index.metrics).toMatchObject({
      expectedCases: 3,
      eligibleCases: 1,
      unknownCases: 2,
      skippedCases: 1,
      retryCases: 1,
      missingObservationCases: 0,
      bytes: { lookup: 1234 },
      timing: { collectionMs: 200, mergeMs: 0 },
    });
    expect(index.metrics.counts.total).toBe(30);
    expect(index.metrics.counts.mappedFraction).toBe(1);
    expect(index.producers).toHaveLength(3);
    expect(index.metrics.shared[0]).toMatchObject({
      project: "chromium",
      path: "apps/web/src/alpha.ts",
      eligibleCases: 1,
    });
    expect(index.metrics.overlap[0]).toMatchObject({
      project: "chromium",
      distinctJourneys: 1,
      comparedJourneys: 1,
      comparedPairs: 0,
      sampled: false,
      loadedJaccard: null,
      postLoadJaccard: null,
      weakSeparation: true,
    });

    const firstJson = serializeSourceIndex(index);
    expect(JSON.parse(firstJson).metrics.bytes.index).toBe(Buffer.byteLength(firstJson, "utf8"));
    const shuffled = fs.mkdtempSync(path.join(current.root, "shuffled-"));
    directories.push(shuffled);
    const files = fs.readdirSync(current.inputDir).reverse();
    for (const file of files)
      fs.copyFileSync(path.join(current.inputDir, file), path.join(shuffled, file));
    const replayed = current.buildIndex({ inputDir: shuffled });
    expect(serializeSourceIndex(replayed)).toBe(firstJson);
  }, 30_000);

  it("leaves missing records unknown and marks the index partial", () => {
    const current = fixture();
    current.rewriteCoverage("normal", (metadata) => {
      const envelopes = metadata.envelopes as Array<{ record: { testId: string } }>;
      metadata.envelopes = envelopes.filter((envelope) => envelope.record.testId !== "desktop-id");
      const partitions = metadata.partitions as Array<{ partition: number; records: number }>;
      for (const partition of partitions) {
        if (partition.partition === 1) partition.records = 0;
      }
    });
    const index = current.buildIndex();
    expect(index.state).toBe("partial");
    expect(index.metrics.eligibleCases).toBe(0);
    expect(index.metrics.missingObservationCases).toBe(1);
    expect(index.sources).toEqual([]);
    const desktop = index.cases[0]!;
    expect(desktop.eligible).toBe(false);
    expect(desktop.unknown).toBe(true);
    expect(desktop.attempts[0]).toMatchObject({
      complete: false,
      reasons: ["missing-record"],
    });
  }, 30_000);

  it("rejects duplicate retries, dropped partitions, swapped producers/build/source and oversized data", () => {
    const duplicate = fixture();
    duplicate.rewriteCoverage("normal", (metadata) => {
      const envelopes = metadata.envelopes as unknown[];
      envelopes.push(envelopes[0]);
    });
    expect(() => duplicate.buildIndex()).toThrowError(SourceIndexError);

    const dropped = fixture();
    fs.rmSync(path.join(dropped.inputDir, "report-normal-1-2-0.zip"));
    expect(() => dropped.buildIndex()).toThrowError(SourceIndexError);

    const producerSwap = fixture();
    producerSwap.rewriteCoverage("normal", (metadata) => {
      const envelopes = metadata.envelopes as Array<{ producer: { partition: number } }>;
      envelopes[0]!.producer.partition = 2;
    });
    expect(() => producerSwap.buildIndex()).toThrowError(SourceIndexError);

    const buildSwap = fixture();
    buildSwap.rewriteCoverage("normal", (metadata) => {
      metadata.build = { ...(metadata.build as object), digest: "e".repeat(64) };
    });
    expect(() => buildSwap.buildIndex()).toThrowError(SourceIndexError);

    const revisionSwap = fixture();
    revisionSwap.rewriteCoverage("normal", (metadata) => {
      metadata.build = { ...(metadata.build as object), revision: "f".repeat(40) };
    });
    expect(() => revisionSwap.buildIndex()).toThrowError(SourceIndexError);

    const sourceSwap = fixture();
    fs.writeFileSync(
      sourceSwap.catalogPath,
      JSON.stringify({
        version: 1,
        source: { sha: "a".repeat(40), runId: "100", runAttempt: "1" },
        cases,
      }),
    );
    expect(() => sourceSwap.buildIndex()).toThrowError(SourceIndexError);

    const oversized = fixture();
    fs.writeFileSync(
      path.join(oversized.inputDir, "coverage-normal-1-metadata.json"),
      "x".repeat(8 * 1024 * 1024 + 1),
    );
    expect(() => oversized.buildIndex()).toThrowError(SourceIndexError);
  }, 30_000);

  it("rejects ineligible events and failed mandatory gates", () => {
    const current = fixture();
    for (const override of [
      { GITHUB_EVENT_NAME: "pull_request" },
      { GITHUB_REF: "refs/heads/feature" },
      { GITHUB_REPOSITORY: "someone/fork" },
      { GITHUB_WORKFLOW: "Other" },
      { KANDEV_E2E_SELECTION: "storage" },
      { BUILD_RESULT: "failure" },
      { E2E_RESULT: "failure" },
      { REQUIRED_EVIDENCE_OUTCOME: "failure" },
      { GITHUB_RUN_ATTEMPT: "2" },
    ]) {
      expect(() => current.buildIndex({ env: { ...current.env, ...override } })).toThrowError(
        expect.objectContaining({
          code: expect.stringMatching(/not-eligible|lineage|invalid-catalog/),
        }),
      );
    }
  }, 30_000);

  it("bounds attempt records and shard metadata without truncating into valid data", () => {
    const directory = fs.mkdtempSync(path.join(os.tmpdir(), "kandev-source-bound-"));
    directories.push(directory);
    const producer: CoverageProducer = { cohort: "normal", shard: 1, partition: 1, attempt: 1 };
    const build: BuildIdentity = {
      repository: "kdlbs/kandev",
      revision: "a".repeat(40),
      digest: buildDigest,
      lookupBytes: 1,
    };
    const huge: CoverageAttemptRecord = {
      ...sourceRecord(0, "apps/web/src/alpha.ts", 1),
      sources: encodeCoverageSources(
        Array.from({ length: 8000 }, (_, index) => ({
          path: `apps/web/src/generated-module-${String(index).padStart(6, "0")}-${"x".repeat(40)}.ts`,
          startup: 1,
          postLoad: 1,
          loaded: 1,
        })),
      ),
    };
    writeCoverageEnvelope(directory, {
      version: COVERAGE_VERSION,
      producer,
      build,
      record: huge,
    });
    const name = fs.readdirSync(directory)[0]!;
    const raw = fs.readFileSync(path.join(directory, name));
    expect(raw.length).toBeLessThanOrEqual(MAX_ATTEMPT_BYTES);
    const parsed = parseCoverageEnvelope(raw);
    expect(parsed.record.complete).toBe(false);
    expect(parsed.record.reasons).toContain("record-overflow");
    expect(parsed.record.sources).toEqual([]);
    expect(() => parseCoverageEnvelope(Buffer.alloc(MAX_ATTEMPT_BYTES + 1, 65))).toThrowError(
      expect.objectContaining({ code: "record-overflow" }),
    );
    const compacted = compactCoverageDirectory({
      cohort: "normal",
      shard: 1,
      shardCount: 28,
      partitions: [{ partition: 1, directory }],
      attempt: 1,
      build,
      collectionMs: 1,
    });
    expect(compacted.bytes).toBeLessThanOrEqual(8 * 1024 * 1024);
    expect(JSON.parse(compacted.json).envelopes).toHaveLength(1);
    fs.writeFileSync(path.join(directory, "unexpected.json"), "{}");
    const invalid = compactCoverageDirectory({
      cohort: "normal",
      shard: 1,
      shardCount: 28,
      partitions: [{ partition: 1, directory }],
      attempt: 1,
      build,
      collectionMs: 1,
    });
    expect(invalid.metadata.complete).toBe(false);
    expect(invalid.metadata.envelopes).toEqual([]);
  }, 30_000);

  it("records expected skips without a coverage envelope as complete unknowns", () => {
    const current = fixture();
    current.rewriteCoverage("normal", (metadata) => {
      const envelopes = metadata.envelopes as Array<{ record: { testId: string } }>;
      metadata.envelopes = envelopes.filter((envelope) => envelope.record.testId !== "phone-id");
      const partitions = metadata.partitions as Array<{ partition: number; records: number }>;
      for (const partition of partitions) {
        if (partition.partition === 2) partition.records = 0;
      }
    });
    const index = current.buildIndex();
    expect(index.state).toBe("complete");
    expect(index.metrics.missingObservationCases).toBe(0);
    expect(index.metrics.skippedCases).toBe(1);
    const skipped = index.cases.find((item) => item.testId === "phone-id")!;
    expect(skipped).toMatchObject({
      eligible: false,
      primary: false,
      unknown: true,
      reasons: ["skipped"],
    });
    expect(skipped.attempts[0]).toMatchObject({
      retry: 0,
      status: "skipped",
      complete: true,
      reasons: [],
    });
  }, 30_000);

  it("rejects untracked sources, swapped attempts, ZIP digest swaps and inconsistent counts", () => {
    const invented = fixture({ primaryPath: "apps/web/never-existed.ts" });
    expect(() => invented.buildIndex()).toThrowError(
      expect.objectContaining({ code: "source-lineage-mismatch" }),
    );

    const attemptSwap = fixture();
    attemptSwap.rewriteCoverage("normal", (metadata) => {
      const envelopes = metadata.envelopes as Array<{ producer: { attempt: number } }>;
      envelopes[0]!.producer.attempt = 9;
    });
    expect(() => attemptSwap.buildIndex()).toThrowError(
      expect.objectContaining({ code: "partition-lineage-mismatch" }),
    );

    const digestSwap = fixture();
    digestSwap.rewriteCoverage("normal", (metadata) => {
      const partitions = metadata.partitions as Array<{ blobDigest: string }>;
      partitions[0]!.blobDigest = "e".repeat(64);
    });
    expect(() => digestSwap.buildIndex()).toThrowError(
      expect.objectContaining({ code: "partition-lineage-mismatch" }),
    );

    const countSwap = fixture();
    countSwap.rewriteCoverage("normal", (metadata) => {
      const envelopes = metadata.envelopes as Array<{
        record: { counts: { mapped: number; evaluation: number; total: number } };
      }>;
      envelopes[0]!.record.counts.mapped += 1;
      envelopes[0]!.record.counts.evaluation += 1;
      envelopes[0]!.record.counts.total += 1;
    });
    expect(() => countSwap.buildIndex()).toThrowError(
      expect.objectContaining({ code: "invalid-shard-metadata" }),
    );

    const zeroPages = fixture();
    zeroPages.rewriteCoverage("normal", (metadata) => {
      const envelopes = metadata.envelopes as Array<{
        record: { counts: { pages: number } };
      }>;
      envelopes[0]!.record.counts.pages = 0;
    });
    expect(() => zeroPages.buildIndex()).toThrowError(
      expect.objectContaining({ code: "invalid-shard-metadata" }),
    );
  }, 30_000);

  it("uses workflow seconds for the report budget and publishes only fresh eligible output", () => {
    const now = Date.UTC(2026, 11, 22, 0, 0, 0);
    expect(
      remainingReportBudgetSeconds({ KANDEV_E2E_REPORT_STARTED_AT: String(now / 1000) }, now),
    ).toBe(480);
    expect(
      remainingReportBudgetSeconds({ KANDEV_E2E_REPORT_STARTED_AT: String(now / 1000 - 5) }, now),
    ).toBe(475);
    expect(
      remainingReportBudgetSeconds({ KANDEV_E2E_REPORT_STARTED_AT: "invalid" }, now),
    ).toBeNull();

    const current = fixture();
    expect(() => current.buildIndex({ deadlineMs: Date.now() - 1 })).toThrowError(
      expect.objectContaining({ code: "report-budget-exceeded" }),
    );
    const output = path.join(current.root, "published-index.json");
    const tsx = path.resolve("node_modules/.bin/tsx");
    const script = path.resolve("e2e/scripts/source-index.ts");
    const args = [
      script,
      "--input",
      current.inputDir,
      "--manifest-dir",
      current.manifestDir,
      "--catalog",
      current.catalogPath,
      "--output",
      output,
      "--build-digest",
      buildDigest,
      "--lookup-bytes",
      "1234",
    ];
    const started = String(Math.floor(Date.now() / 1000) - 2);
    const published = spawnSync(tsx, args, {
      cwd: current.webRoot,
      env: { ...process.env, ...current.env, KANDEV_E2E_REPORT_STARTED_AT: started },
      encoding: "utf8",
      timeout: 30_000,
    });
    expect(published.status, published.stderr || published.stdout).toBe(0);
    expect(published.stdout).toContain("state=complete");
    expect(fs.existsSync(output)).toBe(true);
    expect(JSON.parse(fs.readFileSync(output, "utf8")).state).toBe("complete");

    fs.writeFileSync(output, "stale");
    const rejected = spawnSync(tsx, args, {
      cwd: current.webRoot,
      env: {
        ...process.env,
        ...current.env,
        GITHUB_EVENT_NAME: "pull_request",
        KANDEV_E2E_REPORT_STARTED_AT: started,
      },
      encoding: "utf8",
      timeout: 30_000,
    });
    expect(rejected.status).toBe(1);
    expect(rejected.stdout).toContain("not published (not-eligible)");
    expect(fs.existsSync(output)).toBe(false);

    fs.writeFileSync(output, "stale");
    const skipped = spawnSync(tsx, args, {
      cwd: current.webRoot,
      env: {
        ...process.env,
        ...current.env,
        KANDEV_E2E_REPORT_STARTED_AT: String(Math.floor(Date.now() / 1000) - 500),
      },
      encoding: "utf8",
      timeout: 30_000,
    });
    expect(skipped.status).toBe(0);
    expect(skipped.stdout).toContain("skipped (low remaining report budget)");
    expect(fs.existsSync(output)).toBe(false);
  }, 60_000);

  it("deduplicates 202 full-size attempts into shard metadata under the byte bound", () => {
    const directory = fs.mkdtempSync(path.join(os.tmpdir(), "kandev-source-scale-"));
    directories.push(directory);
    const producer: CoverageProducer = { cohort: "normal", shard: 1, partition: 1, attempt: 1 };
    const build: BuildIdentity = {
      repository: "kdlbs/kandev",
      revision: "a".repeat(40),
      digest: buildDigest,
      lookupBytes: 1,
    };
    const paths = Array.from(
      { length: 1000 },
      (_, index) =>
        `apps/web/src/features/domain-${String(index % 17).padStart(2, "0")}/component-${String(index).padStart(4, "0")}-${"segment/".repeat(3)}module.ts`,
    ).sort();
    for (let index = 0; index < 202; index += 1) {
      const sources = paths.slice(0, 800).map((pathName, offset) => ({
        path: pathName,
        startup: offset % 5 === 0 ? 10 + (index % 3) : 0,
        postLoad: offset % 5 === 0 ? 0 : 4 + (index % 4),
        loaded: 50 + (offset % 7),
      }));
      const mapped = sources.reduce((sum, item) => sum + item.startup + item.postLoad, 0);
      const record: CoverageAttemptRecord = {
        ...sourceRecord(0, paths[0]!, mapped),
        testId: `scale-${String(index).padStart(3, "0")}`,
        counts: {
          mapped,
          unmapped: 0,
          excluded: 0,
          total: mapped,
          evaluation: Math.floor(mapped / 2),
          activity: mapped - Math.floor(mapped / 2),
          pages: 2,
        },
        sources: encodeCoverageSources(sources),
      };
      writeCoverageEnvelope(directory, {
        version: COVERAGE_VERSION,
        producer,
        build,
        record,
      });
    }
    const before = fs
      .readdirSync(directory)
      .reduce((sum, name) => sum + fs.statSync(path.join(directory, name)).size, 0);
    expect(before).toBeGreaterThan(8 * 1024 * 1024);
    const started = Date.now();
    const compacted = compactCoverageDirectory({
      cohort: "normal",
      shard: 1,
      shardCount: 28,
      partitions: [{ partition: 1, directory }],
      attempt: 1,
      build,
      collectionMs: 1,
    });
    expect(Date.now() - started).toBeLessThan(20_000);
    expect(compacted.metadata.complete).toBe(true);
    expect(compacted.metadata.reasons).toEqual([]);
    expect(compacted.metadata.envelopes).toHaveLength(202);
    expect(compacted.bytes).toBeLessThanOrEqual(8 * 1024 * 1024);
    expect(compacted.metadata.paths.length).toBeLessThanOrEqual(1000);
  }, 60_000);

  it("reports local readback overlap per project with unknown empty unions and numeric disjoint pairs", () => {
    const root = fs.mkdtempSync(path.join(os.tmpdir(), "kandev-local-readback-"));
    directories.push(root);
    const producer: CoverageProducer = { cohort: "local", shard: 1, partition: 1, attempt: 1 };
    const build: BuildIdentity = {
      repository: "local",
      revision: "local",
      digest: null,
      lookupBytes: null,
    };
    const writeAttempts = (
      sample: string,
      records: Array<{ testId: string; sources: Array<[string, number, number, number]> }>,
    ) => {
      const directory = path.join(root, sample, "attempts");
      records.forEach((entry, index) => {
        const sources = entry.sources.map(([pathName, startup, postLoad, loaded]) => ({
          path: pathName,
          startup,
          postLoad,
          loaded,
        }));
        const mapped = sources.reduce((sum, item) => sum + item.startup + item.postLoad, 0);
        const record: CoverageAttemptRecord = {
          ...sourceRecord(0, "apps/web/src/alpha.ts", mapped),
          testId: entry.testId,
          declaredFile: "tests/example.spec.ts",
          counts: {
            mapped,
            unmapped: 0,
            excluded: 0,
            total: mapped,
            evaluation: Math.ceil(mapped / 2),
            activity: Math.floor(mapped / 2),
            pages: 1,
          },
          sources: encodeCoverageSources(sources),
        };
        writeCoverageEnvelope(directory, {
          version: COVERAGE_VERSION,
          producer,
          build,
          record: { ...record, project: "chromium", testId: `${entry.testId}-${index}` },
        });
      });
    };
    writeAttempts("empty", [
      { testId: "empty-a", sources: [["apps/web/src/shared.ts", 10, 0, 10]] },
      { testId: "empty-b", sources: [["apps/web/src/shared.ts", 10, 0, 10]] },
    ]);
    writeAttempts("disjoint", [
      {
        testId: "disjoint-a",
        sources: [
          ["apps/web/src/a.ts", 0, 5, 5],
          ["apps/web/src/shared.ts", 10, 0, 10],
        ],
      },
      {
        testId: "disjoint-b",
        sources: [
          ["apps/web/src/b.ts", 0, 5, 5],
          ["apps/web/src/shared.ts", 10, 0, 10],
        ],
      },
    ]);
    const readback = localReadback(root) as {
      comparison: {
        bySample: Record<
          string,
          Record<
            string,
            {
              commonStartupPaths: number;
              loadedJaccard: number | null;
              postLoadJaccard: number | null;
              weakSeparation: boolean;
              pairs: Array<{ postLoadJaccard: number | null; loadedJaccard: number | null }>;
            }
          >
        >;
      };
    };
    const empty = readback.comparison.bySample.empty!.chromium!;
    expect(empty.commonStartupPaths).toBe(1);
    expect(empty.loadedJaccard).toBeNull();
    expect(empty.postLoadJaccard).toBeNull();
    expect(empty.weakSeparation).toBe(true);
    expect(empty.pairs[0]).toMatchObject({ loadedJaccard: null, postLoadJaccard: null });
    const disjoint = readback.comparison.bySample.disjoint!.chromium!;
    expect(disjoint.commonStartupPaths).toBe(1);
    expect(disjoint.loadedJaccard).toBe(0);
    expect(disjoint.postLoadJaccard).toBe(0);
    expect(disjoint.weakSeparation).toBe(false);
  }, 30_000);
});
