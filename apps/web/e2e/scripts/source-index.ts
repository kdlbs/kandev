import { createHash } from "node:crypto";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { MAX_INDEX_BYTES, MAX_SHARD_BYTES, isSafeSourcePath } from "./source-map";
import {
  parseBlobReportJsonl,
  readBlobReportJsonl,
  readShardMetadata,
  type TimingObservation,
} from "./e2e-timings";
import { assertCatalogCoverage, readCatalogSnapshot, type CatalogCase } from "./native-catalog";
import {
  CONTAINER_SHARD_COUNT,
  NORMAL_SHARD_COUNT,
  catalogUnitsFromCases,
  validateShardManifest,
  type Cohort,
  type ShardManifest,
} from "./plan-shards";
import {
  COVERAGE_REASONS,
  COVERAGE_VERSION,
  SourceIndexError,
  compactCoverageMetadata,
  decodeCoverageSources,
  normalizeSourceReasons,
  parseCoverageEnvelope,
  type BuildIdentity,
  type CoverageAttemptRecord,
  type CoverageCounts,
  type CoverageEnvelope,
  type CoverageProducer,
  type CoverageReason,
  type CoverageShardMetadata,
  type CoverageStatus,
} from "./source-coverage-format";

export * from "./source-coverage-format";

export type IndexProducer = CoverageProducer & { blobDigest: string };
export type IndexAttempt = {
  retry: number;
  repeat: number;
  status: CoverageStatus;
  expectedStatus: CoverageStatus | null;
  complete: boolean;
  reasons: CoverageReason[];
  counts: CoverageCounts;
};
export type IndexCase = {
  project: string;
  file: string;
  testId: string;
  producer: IndexProducer;
  attempts: IndexAttempt[];
  eligible: boolean;
  primary: boolean;
  unknown: boolean;
  reasons: CoverageReason[];
};
export type IndexSource = {
  path: string;
  startup: number[];
  postLoad: number[];
  loaded: number[];
  loadedCount: number;
};
export type IndexShared = {
  project: string;
  path: string;
  eligibleCases: number;
  startupCases: number;
  postLoadCases: number;
  frequency: number;
  ubiquitous: boolean;
};
export type IndexOverlap = {
  project: string;
  distinctJourneys: number;
  commonStartupPaths: number;
  loadedIntersection: number;
  loadedDifference: number;
  loadedJaccard: number | null;
  postLoadIntersection: number;
  postLoadDifference: number;
  postLoadJaccard: number | null;
  weakSeparation: boolean;
};
export type SourceIndex = {
  version: typeof COVERAGE_VERSION;
  state: "complete" | "partial" | "unknown";
  source: {
    repository: string;
    workflow: string;
    sha: string;
    runId: string;
    reportAttempt: number;
    catalogAttempt: number;
    buildAttempt: number;
    buildDigest: string;
    catalogDigest: string;
  };
  producers: IndexProducer[];
  cases: IndexCase[];
  sources: IndexSource[];
  metrics: {
    expectedCases: number;
    eligibleCases: number;
    unknownCases: number;
    skippedCases: number;
    retryCases: number;
    missingObservationCases: number;
    reasonCounts: Record<string, number>;
    counts: {
      mapped: number;
      unmapped: number;
      excluded: number;
      total: number;
      mappedFraction: number | null;
    };
    bytes: { lookup: number | null; shards: number; index: number };
    timing: { collectionMs: number; mergeMs: number };
    shared: IndexShared[];
    ubiquitous: Record<string, string[]>;
    overlap: IndexOverlap[];
  };
};

const UBIQUITOUS_THRESHOLD = 0.8;
const ZERO_COUNTS: CoverageCounts = {
  mapped: 0,
  unmapped: 0,
  excluded: 0,
  total: 0,
  evaluation: 0,
  activity: 0,
  pages: 0,
};

type ParsedMetadata = {
  metadata: CoverageShardMetadata;
  bytes: number;
};

function parsePositiveInt(value: string | undefined, code: string): number {
  if (!value || !/^[1-9][0-9]*$/.test(value)) throw new SourceIndexError(code);
  const parsed = Number(value);
  if (!Number.isSafeInteger(parsed) || parsed > 1_000_000) throw new SourceIndexError(code);
  return parsed;
}

function validShardMetadataHeader(data: Record<string, unknown>): boolean {
  const keys = Object.keys(data).sort().join(",");
  if (
    keys !==
    "attempt,build,cohort,collectionMs,complete,envelopes,partitions,reasons,shard,shardCount,version"
  ) {
    return false;
  }
  return (
    data.version === COVERAGE_VERSION &&
    typeof data.cohort === "string" &&
    typeof data.shard === "number" &&
    typeof data.shardCount === "number" &&
    typeof data.attempt === "number" &&
    typeof data.collectionMs === "number" &&
    typeof data.complete === "boolean" &&
    Array.isArray(data.partitions) &&
    Array.isArray(data.envelopes) &&
    Array.isArray(data.reasons)
  );
}

function parseShardMetadataReasons(value: unknown): CoverageReason[] {
  const reasons = normalizeSourceReasons(value as CoverageReason[]);
  if (reasons.some((reason) => !(COVERAGE_REASONS as readonly string[]).includes(reason))) {
    throw new SourceIndexError("invalid-shard-metadata");
  }
  return reasons;
}

function parseCoverageShardMetadata(
  raw: string,
  maxBytes = MAX_SHARD_BYTES,
): CoverageShardMetadata {
  if (Buffer.byteLength(raw, "utf8") > maxBytes) throw new SourceIndexError("shard-overflow");
  let value: unknown;
  try {
    value = JSON.parse(raw);
  } catch {
    throw new SourceIndexError("invalid-shard-metadata");
  }
  if (!value || typeof value !== "object") throw new SourceIndexError("invalid-shard-metadata");
  const data = value as Record<string, unknown>;
  if (!validShardMetadataHeader(data)) throw new SourceIndexError("invalid-shard-metadata");
  const reasons = parseShardMetadataReasons(data.reasons);
  if (data.complete !== true || reasons.length > 0)
    throw new SourceIndexError("untrusted-shard-metadata");
  return {
    version: COVERAGE_VERSION,
    cohort: data.cohort as string,
    shard: data.shard as number,
    shardCount: data.shardCount as number,
    attempt: data.attempt as number,
    build: data.build as BuildIdentity,
    complete: true,
    reasons: [],
    partitions: data.partitions as CoverageShardMetadata["partitions"],
    envelopes: (data.envelopes as unknown[]).map((item) =>
      parseCoverageEnvelope(JSON.stringify(item), MAX_SHARD_BYTES),
    ),
    collectionMs: data.collectionMs as number,
  };
}
function readCoverageMetadata(filePath: string): ParsedMetadata {
  let raw: string;
  try {
    const stat = fs.lstatSync(filePath);
    if (!stat.isFile() || stat.isSymbolicLink() || stat.size > MAX_SHARD_BYTES) {
      throw new SourceIndexError("invalid-shard-metadata");
    }
    raw = fs.readFileSync(filePath, "utf8");
  } catch (error) {
    if (error instanceof SourceIndexError) throw error;
    throw new SourceIndexError("missing-shard-metadata");
  }
  return { metadata: parseCoverageShardMetadata(raw), bytes: Buffer.byteLength(raw, "utf8") };
}

function readManifest(
  manifestDir: string,
  cohort: Cohort,
  cases: CatalogCase[],
  webRoot: string,
): ShardManifest {
  const filePath = path.join(manifestDir, `${cohort}-summary.json`);
  let manifest: ShardManifest;
  try {
    manifest = JSON.parse(fs.readFileSync(filePath, "utf8")) as ShardManifest;
  } catch {
    throw new SourceIndexError("missing-manifest");
  }
  const expectedCount = cohort === "normal" ? NORMAL_SHARD_COUNT : CONTAINER_SHARD_COUNT;
  if (manifest.cohort !== cohort || manifest.shardCount !== expectedCount) {
    throw new SourceIndexError("invalid-manifest");
  }
  validateShardManifest(manifest, catalogUnitsFromCases(webRoot, cohort, cases));
  return manifest;
}

function eligibility(options: {
  env: NodeJS.ProcessEnv;
  buildDigest: string | null;
  catalogAttempt: number;
  reportAttempt: number;
}): {
  sha: string;
  runId: string;
  buildAttempt: number;
  catalogAttempt: number;
  reportAttempt: number;
} {
  const { env } = options;
  const requiredResults = [
    "CHANGES_RESULT",
    "HELPER_COMPILE_RESULT",
    "BUILD_RESULT",
    "PLAYWRIGHT_IMAGE_RESULT",
    "E2E_RESULT",
    "E2E_CONTAINERS_RESULT",
    "E2E_KUBERNETES_COMPATIBILITY_RESULT",
    "DESKTOP_E2E_RESULT",
    "REQUIRED_EVIDENCE_OUTCOME",
    "COMPARE_OUTCOME",
  ];
  if (
    env.GITHUB_REPOSITORY !== "kdlbs/kandev" ||
    env.GITHUB_WORKFLOW !== "E2E Tests" ||
    env.GITHUB_EVENT_NAME !== "push" ||
    env.GITHUB_REF !== "refs/heads/main" ||
    env.KANDEV_E2E_SELECTION !== "" ||
    !env.GITHUB_SHA ||
    !/^[a-f0-9]{40}$/.test(env.GITHUB_SHA) ||
    !env.GITHUB_RUN_ID ||
    !/^[1-9][0-9]*$/.test(env.GITHUB_RUN_ID) ||
    !options.buildDigest ||
    !/^[a-f0-9]{64}$/.test(options.buildDigest) ||
    requiredResults.some((key) => env[key] !== "success") ||
    options.buildAttempt !== options.reportAttempt ||
    options.catalogAttempt !== options.reportAttempt
  ) {
    throw new SourceIndexError("not-eligible");
  }
  return {
    sha: env.GITHUB_SHA,
    runId: env.GITHUB_RUN_ID,
    buildAttempt: options.buildAttempt,
    catalogAttempt: options.catalogAttempt,
    reportAttempt: options.reportAttempt,
  };
}

function findZipFiles(inputDir: string): string[] {
  return fs
    .readdirSync(inputDir)
    .filter((name) => name.endsWith(".zip"))
    .map((name) => path.join(inputDir, name))
    .sort();
}

function hashFile(filePath: string): string {
  return createHash("sha256").update(fs.readFileSync(filePath)).digest("hex");
}

function ownerForCase(catalog: CatalogCase[], project: string, testId: string): CatalogCase | null {
  const matches = catalog.filter((item) => item.project === project && item.testId === testId);
  return matches.length === 1 ? matches[0]! : null;
}

type ObservationEntry = { observation: TimingObservation; producer: IndexProducer };

type ScannedZip = {
  cohort: Cohort;
  shard: number;
  partition: number;
  file: string;
  digest: string;
};

function scanZipFiles(inputDir: string): {
  zips: ScannedZip[];
  partitionsByShard: Map<string, number[]>;
} {
  const zips: ScannedZip[] = [];
  const seenZips = new Set<string>();
  const partitionsByShard = new Map<string, number[]>();
  for (const file of findZipFiles(inputDir)) {
    const match = /^report-(normal|containers)-(\d+)-(\d+)-(\d+)\.zip$/.exec(path.basename(file));
    if (!match) throw new SourceIndexError("unexpected-zip");
    if (Number(match[4]) !== 0) throw new SourceIndexError("invalid-partition-zip");
    const cohort = match[1] as Cohort;
    const shard = Number(match[2]);
    const partition = Number(match[3]);
    const key = `${cohort}:${shard}:${partition}`;
    if (seenZips.has(key)) throw new SourceIndexError("duplicate-partition");
    seenZips.add(key);
    zips.push({ cohort, shard, partition, file, digest: hashFile(file) });
    const shardKey = `${cohort}:${shard}`;
    partitionsByShard.set(shardKey, [...(partitionsByShard.get(shardKey) ?? []), partition]);
  }
  return { zips, partitionsByShard };
}

function manifestShardSets(manifests: Record<Cohort, ShardManifest>): {
  expected: Set<string>;
  required: Set<string>;
} {
  const expected = new Set<string>();
  const required = new Set<string>();
  for (const cohort of ["normal", "containers"] as const) {
    for (const shard of manifests[cohort].shards) {
      const key = `${cohort}:${shard.index}`;
      expected.add(key);
      if (shard.files.length > 0) required.add(key);
    }
  }
  return { expected, required };
}

function validShardMetadataEntry(
  metadata: ReturnType<typeof readShardMetadata>[number],
  manifests: Record<Cohort, ShardManifest>,
): boolean {
  const manifest = manifests[metadata.cohort as Cohort];
  if (!manifest) return false;
  const shard = manifest.shards.find((item) => item.index === metadata.shard);
  if (!shard) return false;
  return (
    metadata.shardCount === manifest.shardCount &&
    metadata.exitCode === 0 &&
    metadata.predictedSeconds === shard.predictedSeconds &&
    metadata.unitIds.join("\u0000") === shard.units.map((unit) => unit.id).join("\u0000")
  );
}

function validateShardMetadata(options: {
  inputDir: string;
  manifests: Record<Cohort, ShardManifest>;
}): void {
  const { expected, required } = manifestShardSets(options.manifests);
  const seen = new Set<string>();
  for (const metadata of readShardMetadata(options.inputDir)) {
    const key = `${metadata.cohort}:${metadata.shard}`;
    if (!expected.has(key) || seen.has(key)) throw new SourceIndexError("duplicate-shard");
    if (!validShardMetadataEntry(metadata, options.manifests)) {
      throw new SourceIndexError("shard-lineage-mismatch");
    }
    seen.add(key);
  }
  for (const key of required) {
    if (!seen.has(key)) throw new SourceIndexError("missing-shard");
  }
}

function validCoverageMetadataLineage(
  metadata: CoverageShardMetadata,
  cohort: Cohort,
  shard: number,
  shardCount: number,
  reportAttempt: number,
): boolean {
  return (
    metadata.cohort === cohort &&
    metadata.shard === shard &&
    metadata.shardCount === shardCount &&
    metadata.attempt === reportAttempt &&
    metadata.build.repository === "kdlbs/kandev" &&
    metadata.build.digest !== null &&
    /^[a-f0-9]{64}$/.test(metadata.build.digest)
  );
}

function validPartitionSet(expected: number[], recorded: number[]): boolean {
  const sortedExpected = [...expected].sort((a, b) => a - b);
  if (sortedExpected.length === 0 || sortedExpected.join(",") !== recorded.join(",")) return false;
  return sortedExpected.every((part, index) => part === index + 1);
}

function validEnvelopeBuild(envelope: CoverageEnvelope, build: BuildIdentity): boolean {
  return (
    envelope.build.repository === build.repository &&
    envelope.build.revision === build.revision &&
    envelope.build.digest === build.digest &&
    envelope.build.lookupBytes === build.lookupBytes
  );
}

function collectShardEnvelopeCoverage(context: {
  metadata: CoverageShardMetadata;
  envelope: CoverageEnvelope;
  options: {
    catalog: CatalogCase[];
    partitionsByShard: Map<string, number[]>;
    zipDigests: Map<string, string>;
    reportAttempt: number;
  };
  cohort: Cohort;
  shard: ShardManifest["shards"][number];
  recordsByPartition: Map<number, number>;
  coverages: Map<string, { envelope: CoverageEnvelope; producer: IndexProducer }>;
}): void {
  const { metadata, envelope, options, cohort, shard, recordsByPartition, coverages } = context;
  const partition = metadata.partitions.find(
    (part) => part.partition === envelope.producer.partition,
  );
  if (!partition || partition.attempt !== options.reportAttempt) {
    throw new SourceIndexError("partition-lineage-mismatch");
  }
  if (!validEnvelopeBuild(envelope, metadata.build))
    throw new SourceIndexError("build-lineage-mismatch");
  recordsByPartition.set(
    envelope.producer.partition,
    (recordsByPartition.get(envelope.producer.partition) ?? 0) + 1,
  );
  const resolved = ownerForCase(options.catalog, envelope.record.project, envelope.record.testId);
  if (!resolved) throw new SourceIndexError("unknown-coverage-case");
  if (!shard.units.some((unit) => unit.id === `${resolved.project}::${resolved.file}`)) {
    throw new SourceIndexError("assignment-mismatch");
  }
  const coverageKey = `${envelope.record.project}::${resolved.file}::${envelope.record.testId}::${envelope.record.repeat}::${envelope.record.retry}`;
  if (coverages.has(coverageKey)) throw new SourceIndexError("duplicate-coverage");
  const blobDigest = options.zipDigests.get(
    `${cohort}:${shard.index}:${envelope.producer.partition}`,
  );
  if (!blobDigest) throw new SourceIndexError("partition-lineage-mismatch");
  coverages.set(coverageKey, { envelope, producer: { ...envelope.producer, blobDigest } });
}

function readShardCoverage(
  options: {
    inputDir: string;
    catalog: CatalogCase[];
    manifests: Record<Cohort, ShardManifest>;
    partitionsByShard: Map<string, number[]>;
    zipDigests: Map<string, string>;
    reportAttempt: number;
  },
  cohort: Cohort,
  shard: ShardManifest["shards"][number],
  coverages: Map<string, { envelope: CoverageEnvelope; producer: IndexProducer }>,
): ParsedMetadata {
  const parsed = readCoverageMetadata(
    path.join(options.inputDir, `coverage-${cohort}-${shard.index}-metadata.json`),
  );
  const manifest = options.manifests[cohort];
  const metadata = parsed.metadata;
  if (
    !validCoverageMetadataLineage(
      metadata,
      cohort,
      shard.index,
      manifest.shardCount,
      options.reportAttempt,
    )
  ) {
    throw new SourceIndexError("shard-lineage-mismatch");
  }
  const recorded = metadata.partitions.map((part) => part.partition).sort((a, b) => a - b);
  if (
    !validPartitionSet(options.partitionsByShard.get(`${cohort}:${shard.index}`) ?? [], recorded)
  ) {
    throw new SourceIndexError("partition-lineage-mismatch");
  }
  const recordsByPartition = new Map<number, number>();
  for (const envelope of metadata.envelopes) {
    collectShardEnvelopeCoverage({
      metadata,
      envelope,
      options,
      cohort,
      shard,
      recordsByPartition,
      coverages,
    });
  }
  for (const part of metadata.partitions) {
    if ((recordsByPartition.get(part.partition) ?? 0) !== part.records) {
      throw new SourceIndexError("partition-record-count-mismatch");
    }
  }
  return parsed;
}

function readShardCoverages(options: {
  inputDir: string;
  catalog: CatalogCase[];
  manifests: Record<Cohort, ShardManifest>;
  partitionsByShard: Map<string, number[]>;
  zipDigests: Map<string, string>;
  reportAttempt: number;
}): {
  coverages: Map<string, { envelope: CoverageEnvelope; producer: IndexProducer }>;
  metadata: CoverageShardMetadata[];
  shardBytes: number;
} {
  const coverages = new Map<string, { envelope: CoverageEnvelope; producer: IndexProducer }>();
  const metadataList: CoverageShardMetadata[] = [];
  let shardBytes = 0;
  for (const cohort of ["normal", "containers"] as const) {
    for (const shard of options.manifests[cohort].shards) {
      if (shard.files.length === 0) continue;
      const parsed = readShardCoverage(options, cohort, shard, coverages);
      shardBytes += parsed.bytes;
      metadataList.push(parsed.metadata);
    }
  }
  return { coverages, metadata: metadataList, shardBytes };
}
function readZipObservations(
  options: {
    catalog: CatalogCase[];
    manifests: Record<Cohort, ShardManifest>;
    reportAttempt: number;
  },
  zips: ScannedZip[],
): ObservationEntry[] {
  const observations: ObservationEntry[] = [];
  for (const zip of zips) {
    const manifest = options.manifests[zip.cohort];
    const shard = manifest.shards.find((item) => item.index === zip.shard);
    if (!shard) throw new SourceIndexError("unknown-partition-zip");
    const producer: IndexProducer = {
      cohort: zip.cohort,
      shard: zip.shard,
      partition: zip.partition,
      attempt: options.reportAttempt,
      blobDigest: zip.digest,
    };
    let parsedObservations: TimingObservation[];
    try {
      parsedObservations = parseBlobReportJsonl(readBlobReportJsonl(zip.file));
    } catch {
      throw new SourceIndexError("invalid-zip");
    }
    if (parsedObservations.length === 0) throw new SourceIndexError("empty-zip");
    for (const observation of parsedObservations) {
      const owner = ownerForCase(options.catalog, observation.project, observation.testId ?? "");
      if (!owner) throw new SourceIndexError("unknown-observation-case");
      if (!shard.units.some((unit) => unit.id === `${owner.project}::${owner.file}`)) {
        throw new SourceIndexError("assignment-mismatch");
      }
      observations.push({ observation: { ...observation, file: owner.file }, producer });
    }
  }
  return observations;
}

function collectObservations(options: {
  inputDir: string;
  catalog: CatalogCase[];
  manifests: Record<Cohort, ShardManifest>;
  reportAttempt: number;
}): {
  observations: ObservationEntry[];
  coverages: Map<string, { envelope: CoverageEnvelope; producer: IndexProducer }>;
  metadata: CoverageShardMetadata[];
  shardBytes: number;
} {
  const scanned = scanZipFiles(options.inputDir);
  const zipDigests = new Map<string, string>();
  for (const zip of scanned.zips) {
    zipDigests.set(`${zip.cohort}:${zip.shard}:${zip.partition}`, zip.digest);
  }
  validateShardMetadata(options);
  const coverage = readShardCoverages({
    inputDir: options.inputDir,
    catalog: options.catalog,
    manifests: options.manifests,
    partitionsByShard: scanned.partitionsByShard,
    zipDigests,
    reportAttempt: options.reportAttempt,
  });
  const observations = readZipObservations(options, scanned.zips);
  try {
    assertCatalogCoverage(
      options.catalog,
      observations.map(({ observation }) => observation),
    );
  } catch {
    throw new SourceIndexError("native-coverage-mismatch");
  }
  return { observations, ...coverage };
}
function caseReasons(
  attempts: IndexAttempt[],
  primary: boolean,
  statuses: CoverageStatus[],
): CoverageReason[] {
  if (primary) return [];
  const reasons = new Set<CoverageReason>();
  for (const attempt of attempts) {
    attempt.reasons.forEach((reason) => reasons.add(reason));
    if (!attempt.complete) reasons.add("incomplete-coverage");
  }
  if (attempts.length > 1 && statuses.at(-1) === "passed") reasons.add("passed-after-retry");
  if (statuses.length === 1 && statuses[0] === "skipped") reasons.add("skipped");
  if (statuses.at(-1) === "failed") reasons.add("failed");
  if (statuses.at(-1) === "timedOut") reasons.add("timed-out");
  if (statuses.at(-1) === "interrupted") reasons.add("interrupted");
  return normalizeSourceReasons(reasons);
}

function aggregateCounts(
  records: Array<CoverageAttemptRecord | undefined>,
): SourceIndex["metrics"]["counts"] {
  const totals = { mapped: 0, unmapped: 0, excluded: 0, total: 0 };
  for (const record of records) {
    if (!record) continue;
    totals.mapped += record.counts.mapped;
    totals.unmapped += record.counts.unmapped;
    totals.excluded += record.counts.excluded;
    totals.total += record.counts.total;
  }
  return {
    ...totals,
    mappedFraction: totals.total === 0 ? null : Number((totals.mapped / totals.total).toFixed(6)),
  };
}

function sharedMetrics(
  cases: IndexCase[],
  primarySources: Map<number, CoverageAttemptRecord>,
): { shared: IndexShared[]; ubiquitous: Record<string, string[]> } {
  const projects = new Map<
    string,
    { total: number; paths: Map<string, { startup: number; postLoad: number }> }
  >();
  for (const [caseIndex, record] of primarySources) {
    const project = cases[caseIndex]!.project;
    const entry = projects.get(project) ?? { total: 0, paths: new Map() };
    entry.total += 1;
    for (const source of decodeCoverageSources(record.sources)) {
      const counts = entry.paths.get(source.path) ?? { startup: 0, postLoad: 0 };
      if (source.startup > 0) counts.startup += 1;
      if (source.postLoad > 0) counts.postLoad += 1;
      entry.paths.set(source.path, counts);
    }
    projects.set(project, entry);
  }
  const shared: IndexShared[] = [];
  const ubiquitous: Record<string, string[]> = {};
  for (const project of [...projects.keys()].sort()) {
    const entry = projects.get(project)!;
    ubiquitous[project] = [];
    for (const sourcePath of [...entry.paths.keys()].sort()) {
      const counts = entry.paths.get(sourcePath)!;
      const frequency = entry.total === 0 ? 0 : counts.postLoad / entry.total;
      const isUbiquitous = entry.total >= 2 && frequency >= UBIQUITOUS_THRESHOLD;
      shared.push({
        project,
        path: sourcePath,
        eligibleCases: entry.total,
        startupCases: counts.startup,
        postLoadCases: counts.postLoad,
        frequency: Number(frequency.toFixed(6)),
        ubiquitous: isUbiquitous,
      });
      if (isUbiquitous) ubiquitous[project]!.push(sourcePath);
    }
  }
  return { shared, ubiquitous };
}

function average(values: number[]): number {
  return values.length === 0 ? 0 : values.reduce((sum, value) => sum + value, 0) / values.length;
}

type JourneySets = { startup: Set<string>; postLoad: Set<string>; loaded: Set<string> };

function setIntersection(left: Set<string>, right: Set<string>): number {
  return [...left].filter((item) => right.has(item)).length;
}

function setDifference(left: Set<string>, right: Set<string>): number {
  return [...new Set([...left, ...right])].filter((item) => left.has(item) !== right.has(item))
    .length;
}

function setJaccard(left: Set<string>, right: Set<string>, intersection: number): number {
  const union = left.size + right.size - intersection;
  return union === 0 ? 0 : intersection / union;
}

function pairJourneyOverlap(a: JourneySets, b: JourneySets, commonStartup: Set<string>) {
  const loadedIntersection = setIntersection(a.loaded, b.loaded);
  const postA = new Set([...a.postLoad].filter((item) => !commonStartup.has(item)));
  const postB = new Set([...b.postLoad].filter((item) => !commonStartup.has(item)));
  const postIntersection = setIntersection(postA, postB);
  return {
    loadedIntersection,
    loadedDifference: setDifference(a.loaded, b.loaded),
    loadedJaccard: setJaccard(a.loaded, b.loaded, loadedIntersection),
    postIntersection,
    postDifference: setDifference(postA, postB),
    postJaccard: setJaccard(postA, postB, postIntersection),
  };
}

function overlapMetricForProject(project: string, journeys: JourneySets[]): IndexOverlap {
  const commonStartup = new Set<string>();
  for (const sourcePath of journeys[0]?.startup ?? []) {
    if (journeys.every((journey) => journey.startup.has(sourcePath))) commonStartup.add(sourcePath);
  }
  const pairs = [];
  for (let left = 0; left < journeys.length; left += 1) {
    for (let right = left + 1; right < journeys.length; right += 1) {
      pairs.push(pairJourneyOverlap(journeys[left]!, journeys[right]!, commonStartup));
    }
  }
  const distinct = journeys.length;
  const postJaccard = distinct < 2 ? null : average(pairs.map((pair) => pair.postJaccard));
  return {
    project,
    distinctJourneys: distinct,
    commonStartupPaths: commonStartup.size,
    loadedIntersection: average(pairs.map((pair) => pair.loadedIntersection)),
    loadedDifference: average(pairs.map((pair) => pair.loadedDifference)),
    loadedJaccard: distinct < 2 ? null : average(pairs.map((pair) => pair.loadedJaccard)),
    postLoadIntersection: average(pairs.map((pair) => pair.postIntersection)),
    postLoadDifference: average(pairs.map((pair) => pair.postDifference)),
    postLoadJaccard: postJaccard,
    weakSeparation: postJaccard === null || postJaccard >= 0.5,
  };
}

function journeySets(sources: ReturnType<typeof decodeCoverageSources>): JourneySets {
  return {
    startup: new Set(sources.filter((item) => item.startup > 0).map((item) => item.path)),
    postLoad: new Set(sources.filter((item) => item.postLoad > 0).map((item) => item.path)),
    loaded: new Set(sources.filter((item) => item.loaded > 0).map((item) => item.path)),
  };
}

function overlapMetrics(
  cases: IndexCase[],
  primarySources: Map<number, CoverageAttemptRecord>,
): IndexOverlap[] {
  const byProject = new Map<string, JourneySets[]>();
  for (const [caseIndex, record] of primarySources) {
    const project = cases[caseIndex]!.project;
    byProject.set(project, [
      ...(byProject.get(project) ?? []),
      journeySets(decodeCoverageSources(record.sources)),
    ]);
  }
  return [...byProject.keys()]
    .sort()
    .map((project) => overlapMetricForProject(project, byProject.get(project)!));
}
function encodeIndex(index: SourceIndex): { json: string; bytes: number } {
  let bytes = 0;
  let json = "";
  for (let pass = 0; pass < 4; pass += 1) {
    index.metrics.bytes.index = bytes;
    json = JSON.stringify(index);
    const next = Buffer.byteLength(json, "utf8");
    if (next === bytes) break;
    bytes = next;
  }
  if (bytes > MAX_INDEX_BYTES) throw new SourceIndexError("index-too-large");
  return { json, bytes };
}

type SourceContext = {
  source: {
    sha: string;
    runId: string;
    buildAttempt: number;
    catalogAttempt: number;
    reportAttempt: number;
  };
  catalog: CatalogCase[];
  catalogDigest: string;
  manifests: Record<Cohort, ShardManifest>;
};

function resolveSourceContext(options: {
  webRoot: string;
  manifestDir: string;
  catalogPath: string;
  buildDigest: string;
  env: NodeJS.ProcessEnv;
}): SourceContext {
  const reportAttempt = parsePositiveInt(options.env.GITHUB_RUN_ATTEMPT, "not-eligible");
  const catalogAttempt = parsePositiveInt(
    options.env.KANDEV_E2E_CATALOG_PRODUCER_ATTEMPT,
    "not-eligible",
  );
  const buildAttempt = parsePositiveInt(
    options.env.KANDEV_E2E_BUILD_ATTEMPT ?? options.env.KANDEV_E2E_CATALOG_PRODUCER_ATTEMPT,
    "not-eligible",
  );
  const source = eligibility({
    env: options.env,
    buildDigest: options.buildDigest,
    buildAttempt,
    catalogAttempt,
    reportAttempt,
  });
  let catalogRaw: Buffer;
  try {
    catalogRaw = fs.readFileSync(options.catalogPath);
  } catch {
    throw new SourceIndexError("missing-catalog");
  }
  const catalogDigest = createHash("sha256").update(catalogRaw).digest("hex");
  let catalog: CatalogCase[];
  try {
    catalog = readCatalogSnapshot(options.catalogPath, options.webRoot, {
      sha: source.sha,
      runId: source.runId,
      runAttempt: String(catalogAttempt),
    });
  } catch {
    throw new SourceIndexError("invalid-catalog");
  }
  const manifests = {
    normal: readManifest(options.manifestDir, "normal", catalog, options.webRoot),
    containers: readManifest(options.manifestDir, "containers", catalog, options.webRoot),
  };
  return { source, catalog, catalogDigest, manifests };
}

function validateCollectedLineage(
  metadataList: CoverageShardMetadata[],
  options: { buildDigest: string; lookupBytes?: number | null },
  source: SourceContext["source"],
): void {
  for (const metadata of metadataList) {
    if (metadata.build.revision !== source.sha)
      throw new SourceIndexError("revision-lineage-mismatch");
    if (metadata.build.digest !== options.buildDigest)
      throw new SourceIndexError("build-lineage-mismatch");
    if (
      options.lookupBytes !== undefined &&
      options.lookupBytes !== null &&
      metadata.build.lookupBytes !== null &&
      metadata.build.lookupBytes !== options.lookupBytes
    ) {
      throw new SourceIndexError("lookup-lineage-mismatch");
    }
  }
}

function groupObservations(
  catalog: CatalogCase[],
  observations: ObservationEntry[],
): Map<string, ObservationEntry[]> {
  const grouped = new Map<string, ObservationEntry[]>();
  for (const entry of observations) {
    const owner = ownerForCase(catalog, entry.observation.project, entry.observation.testId ?? "");
    if (!owner) throw new SourceIndexError("unknown-observation-case");
    const key = `${owner.project}::${owner.file}::${owner.testId}`;
    grouped.set(key, [...(grouped.get(key) ?? []), entry]);
  }
  return grouped;
}

function validateCoverageMatch(
  observation: TimingObservation,
  coverage: { envelope: CoverageEnvelope },
  producer: IndexProducer,
): void {
  const record = coverage.envelope.record;
  const expected = observation.expectedStatus ?? "passed";
  const recordExpected = record.expectedStatus ?? "passed";
  if (
    record.status !== observation.status ||
    recordExpected !== expected ||
    coverage.envelope.producer.cohort !== producer.cohort ||
    coverage.envelope.producer.shard !== producer.shard ||
    coverage.envelope.producer.partition !== producer.partition
  ) {
    throw new SourceIndexError("attempt-conflict");
  }
}

function buildCaseAttempt(context: {
  entry: ObservationEntry;
  catalogCase: CatalogCase;
  producer: IndexProducer;
  coverageByKey: Map<string, { envelope: CoverageEnvelope; producer: IndexProducer }>;
  consumed: Set<string>;
  reasonCounts: Record<string, number>;
}): { attempt: IndexAttempt; record?: CoverageAttemptRecord; gap: boolean } {
  const { entry, catalogCase, producer, coverageByKey, consumed, reasonCounts } = context;
  const observation = entry.observation;
  const retry = observation.retry ?? 0;
  const coverageKey = `${catalogCase.project}::${catalogCase.file}::${catalogCase.testId}::0::${retry}`;
  const coverage = coverageByKey.get(coverageKey);
  if (coverage) {
    consumed.add(coverageKey);
    validateCoverageMatch(observation, coverage, producer);
  }
  const record = coverage?.envelope.record;
  const reasons = record ? record.reasons : (["missing-record"] as CoverageReason[]);
  for (const reason of reasons) reasonCounts[reason] = (reasonCounts[reason] ?? 0) + 1;
  return {
    attempt: {
      retry,
      repeat: 0,
      status: observation.status,
      expectedStatus: observation.expectedStatus ?? null,
      complete: record?.complete ?? false,
      reasons,
      counts: record?.counts ?? { ...ZERO_COUNTS },
    },
    record,
    gap: !record || !record.complete,
  };
}
function buildIndexCase(
  catalogCase: CatalogCase,
  entries: ObservationEntry[],
  coverageByKey: Map<string, { envelope: CoverageEnvelope; producer: IndexProducer }>,
  consumed: Set<string>,
  reasonCounts: Record<string, number>,
): { item: IndexCase; record?: CoverageAttemptRecord; gap: boolean } {
  const sorted = [...entries].sort(
    (left, right) => (left.observation.retry ?? 0) - (right.observation.retry ?? 0),
  );
  const producer = sorted[0]!.producer;
  if (sorted.some((entry) => JSON.stringify(entry.producer) !== JSON.stringify(producer))) {
    throw new SourceIndexError("producer-conflict");
  }
  const attempts: IndexAttempt[] = [];
  let gap = false;
  let primaryRecord: CoverageAttemptRecord | undefined;
  for (const entry of sorted) {
    const built = buildCaseAttempt({
      entry,
      catalogCase,
      producer,
      coverageByKey,
      consumed,
      reasonCounts,
    });
    attempts.push(built.attempt);
    gap ||= built.gap;
    if (built.record) primaryRecord = built.record;
  }
  const statuses = attempts.map((attempt) => attempt.status);
  const finalStatus = statuses.at(-1) ?? "unknown";
  const expectedFinal = attempts.at(-1)?.expectedStatus ?? "passed";
  const primary =
    attempts.length === 1 &&
    attempts[0]!.retry === 0 &&
    finalStatus === "passed" &&
    expectedFinal === "passed" &&
    attempts[0]!.complete &&
    attempts[0]!.reasons.length === 0;
  return {
    item: {
      project: catalogCase.project,
      file: catalogCase.file,
      testId: catalogCase.testId,
      producer,
      attempts,
      eligible: primary,
      primary,
      unknown: !primary,
      reasons: caseReasons(attempts, primary, statuses),
    },
    record: primary ? primaryRecord : undefined,
    gap,
  };
}

function addSourcePosting(
  postings: Map<string, { startup: number[]; postLoad: number[]; loaded: number[] }>,
  sourceEntry: { path: string; startup: number; postLoad: number; loaded: number },
  caseIndex: number,
): void {
  const posting = postings.get(sourceEntry.path) ?? { startup: [], postLoad: [], loaded: [] };
  if (sourceEntry.startup > 0) posting.startup.push(caseIndex);
  if (sourceEntry.postLoad > 0) posting.postLoad.push(caseIndex);
  if (sourceEntry.loaded > 0) posting.loaded.push(caseIndex);
  postings.set(sourceEntry.path, posting);
}

function buildIndexSources(primaryRecords: Map<number, CoverageAttemptRecord>): IndexSource[] {
  const postings = new Map<string, { startup: number[]; postLoad: number[]; loaded: number[] }>();
  for (const [caseIndex, record] of primaryRecords) {
    for (const sourceEntry of decodeCoverageSources(record.sources)) {
      addSourcePosting(postings, sourceEntry, caseIndex);
    }
  }
  return [...postings.keys()]
    .filter((sourcePath) => isSafeSourcePath(sourcePath))
    .sort()
    .map((sourcePath) => {
      const posting = postings.get(sourcePath)!;
      const loaded = [...new Set(posting.loaded)].sort((a, b) => a - b);
      return {
        path: sourcePath,
        startup: [...new Set(posting.startup)].sort((a, b) => a - b),
        postLoad: [...new Set(posting.postLoad)].sort((a, b) => a - b),
        loaded,
        loadedCount: loaded.length,
      };
    });
}

function buildProducers(observations: ObservationEntry[]): IndexProducer[] {
  const producers = new Map<string, IndexProducer>();
  for (const entry of observations) producers.set(JSON.stringify(entry.producer), entry.producer);
  return [...producers.values()].sort(
    (left, right) =>
      left.cohort.localeCompare(right.cohort) ||
      left.shard - right.shard ||
      left.partition - right.partition ||
      left.attempt - right.attempt ||
      left.blobDigest.localeCompare(right.blobDigest),
  );
}

function sortCatalogCases(catalog: CatalogCase[]): CatalogCase[] {
  return [...catalog].sort(
    (left, right) =>
      left.project.localeCompare(right.project) ||
      left.file.localeCompare(right.file) ||
      left.testId.localeCompare(right.testId),
  );
}

function collectIndexCases(
  catalog: CatalogCase[],
  observationsByCase: Map<string, ObservationEntry[]>,
  coverages: Map<string, { envelope: CoverageEnvelope; producer: IndexProducer }>,
): {
  cases: IndexCase[];
  primaryRecords: Map<number, CoverageAttemptRecord>;
  reasonCounts: Record<string, number>;
  partial: boolean;
} {
  const consumed = new Set<string>();
  const reasonCounts: Record<string, number> = {};
  const cases: IndexCase[] = [];
  const primaryRecords = new Map<number, CoverageAttemptRecord>();
  let partial = false;
  for (const catalogCase of sortCatalogCases(catalog)) {
    const key = `${catalogCase.project}::${catalogCase.file}::${catalogCase.testId}`;
    const entries = observationsByCase.get(key) ?? [];
    if (entries.length === 0) throw new SourceIndexError("missing-observation");
    const built = buildIndexCase(catalogCase, entries, coverages, consumed, reasonCounts);
    const caseIndex = cases.length;
    cases.push(built.item);
    partial ||= built.gap;
    if (built.item.primary && built.record) primaryRecords.set(caseIndex, built.record);
  }
  if (consumed.size !== coverages.size) throw new SourceIndexError("extra-coverage-record");
  return { cases, primaryRecords, reasonCounts, partial };
}

export function buildSourceIndex(options: {
  webRoot: string;
  inputDir: string;
  manifestDir: string;
  catalogPath: string;
  buildDigest: string;
  lookupBytes?: number | null;
  env?: NodeJS.ProcessEnv;
  mergeMs?: number;
}): SourceIndex {
  const started = Date.now();
  const env = options.env ?? process.env;
  const context = resolveSourceContext({ ...options, env });
  let collected: ReturnType<typeof collectObservations>;
  try {
    collected = collectObservations({
      inputDir: options.inputDir,
      catalog: context.catalog,
      manifests: context.manifests,
      reportAttempt: context.source.reportAttempt,
    });
  } catch (error) {
    if (error instanceof SourceIndexError) throw error;
    throw new SourceIndexError("invalid-observations");
  }
  validateCollectedLineage(collected.metadata, options, context.source);
  const observationsByCase = groupObservations(context.catalog, collected.observations);
  const { cases, primaryRecords, reasonCounts, partial } = collectIndexCases(
    context.catalog,
    observationsByCase,
    collected.coverages,
  );
  const sources = buildIndexSources(primaryRecords);
  const { shared, ubiquitous } = sharedMetrics(cases, primaryRecords);
  const sortedReasons = Object.fromEntries(
    Object.entries(reasonCounts).sort(([left], [right]) => left.localeCompare(right)),
  );
  const metadataCollectionMs = collected.metadata.reduce(
    (total, metadata) => total + metadata.collectionMs,
    0,
  );
  const index: SourceIndex = {
    version: COVERAGE_VERSION,
    state: partial ? "partial" : "complete",
    source: {
      repository: "kdlbs/kandev",
      workflow: "E2E Tests",
      sha: context.source.sha,
      runId: context.source.runId,
      reportAttempt: context.source.reportAttempt,
      catalogAttempt: context.source.catalogAttempt,
      buildAttempt: context.source.buildAttempt,
      buildDigest: options.buildDigest,
      catalogDigest: context.catalogDigest,
    },
    producers: buildProducers(collected.observations),
    cases,
    sources,
    metrics: {
      expectedCases: context.catalog.length,
      eligibleCases: primaryRecords.size,
      unknownCases: cases.filter((item) => item.unknown).length,
      skippedCases: cases.filter((item) => item.attempts.at(-1)?.status === "skipped").length,
      retryCases: cases.filter((item) => item.attempts.length > 1).length,
      missingObservationCases: cases.filter((item) =>
        item.attempts.some((attempt) => attempt.reasons.includes("missing-record")),
      ).length,
      reasonCounts: sortedReasons,
      counts: aggregateCounts([...primaryRecords.values()]),
      bytes: {
        lookup: options.lookupBytes ?? collected.metadata[0]?.build.lookupBytes ?? null,
        shards: collected.shardBytes,
        index: 0,
      },
      timing: {
        collectionMs: metadataCollectionMs,
        mergeMs: options.mergeMs ?? Math.max(0, Date.now() - started),
      },
      shared,
      ubiquitous,
      overlap: overlapMetrics(cases, primaryRecords),
    },
  };
  encodeIndex(index);
  return index;
}
export function serializeSourceIndex(index: SourceIndex): string {
  return encodeIndex(index).json;
}

function localAttemptsPath(samplePath: string): string {
  return fs.existsSync(path.join(samplePath, "attempts"))
    ? path.join(samplePath, "attempts")
    : samplePath;
}

function localIdentity(attemptsPath: string, rawNames: string[]): CoverageEnvelope | null {
  const firstFile = rawNames.find((name) => /^attempt-[a-f0-9]{40}\.json$/.test(name));
  if (!firstFile) return null;
  try {
    return parseCoverageEnvelope(fs.readFileSync(path.join(attemptsPath, firstFile)));
  } catch {
    return null;
  }
}

function localSourceFlags(
  records: CoverageAttemptRecord[],
): Map<string, { startup: boolean; postLoad: boolean; loaded: boolean }> {
  const flags = new Map<string, { startup: boolean; postLoad: boolean; loaded: boolean }>();
  for (const record of records) {
    for (const source of decodeCoverageSources(record.sources)) {
      const value = flags.get(source.path) ?? { startup: false, postLoad: false, loaded: false };
      value.startup ||= source.startup > 0;
      value.postLoad ||= source.postLoad > 0;
      value.loaded ||= source.loaded > 0;
      flags.set(source.path, value);
    }
  }
  return flags;
}

function localSummary(
  records: CoverageAttemptRecord[],
  metadata: CoverageShardMetadata,
  flags: Map<string, unknown>,
  attemptBytes: number,
): Record<string, unknown> {
  const cases = records.map((record) => ({
    project: record.project,
    file: record.declaredFile,
    testId: record.testId,
    retry: record.retry,
    status: record.status,
    complete: record.complete,
    reasons: record.reasons,
    counts: record.counts,
    collectionMs: record.collectionMs,
    profilerMs: record.profilerMs,
    sources: decodeCoverageSources(record.sources),
  }));
  const mapped = cases.reduce((sum, item) => sum + item.counts.mapped, 0);
  const total = cases.reduce((sum, item) => sum + item.counts.total, 0);
  return {
    trusted: false,
    compacted: metadata.complete,
    compactReasons: metadata.reasons,
    cases,
    sources: [...flags.keys()].sort(),
    totals: {
      cases: cases.length,
      complete: cases.filter((item) => item.complete).length,
      unknown: cases.filter((item) => !item.complete).length,
      mapped,
      total,
      mappedFraction: total === 0 ? null : Number((mapped / total).toFixed(6)),
      collectedMs: cases.reduce((sum, item) => sum + item.collectionMs, 0),
      profilerMs: cases.reduce((sum, item) => sum + item.profilerMs, 0),
    },
    bytes: {
      lookup: metadata.build.lookupBytes,
      attempts: attemptBytes,
      compacted: Buffer.byteLength(JSON.stringify(metadata), "utf8"),
    },
  };
}

function localComparisons(sets: Map<string, CoverageAttemptRecord[]>): Record<string, unknown> {
  const comparison: Record<string, unknown> = {};
  const names = [...sets.keys()].sort();
  for (let left = 0; left < names.length; left += 1) {
    for (let right = left + 1; right < names.length; right += 1) {
      const aPaths = new Set(
        sets
          .get(names[left]!)!
          .flatMap((record) => decodeCoverageSources(record.sources).map((source) => source.path)),
      );
      const bPaths = new Set(
        sets
          .get(names[right]!)!
          .flatMap((record) => decodeCoverageSources(record.sources).map((source) => source.path)),
      );
      const intersection = setIntersection(aPaths, bPaths);
      const union = new Set([...aPaths, ...bPaths]).size;
      comparison[`${names[left]}~${names[right]}`] = {
        intersection,
        difference: union - intersection,
        jaccard: union === 0 ? null : Number((intersection / union).toFixed(6)),
      };
    }
  }
  return comparison;
}

export function localReadback(sampleDir: string): Record<string, unknown> {
  const samples: Record<string, unknown> = {};
  const entries = fs
    .readdirSync(sampleDir, { withFileTypes: true })
    .filter((entry) => entry.isDirectory())
    .sort((left, right) => left.name.localeCompare(right.name));
  const sampleSets = new Map<string, CoverageAttemptRecord[]>();
  for (const entry of entries) {
    const attemptsPath = localAttemptsPath(path.join(sampleDir, entry.name));
    const rawNames = fs.existsSync(attemptsPath) ? fs.readdirSync(attemptsPath).sort() : [];
    const first = localIdentity(attemptsPath, rawNames);
    const build: BuildIdentity = first?.build ?? {
      repository: "local",
      revision: "local",
      digest: null,
      lookupBytes: null,
    };
    const metadata = compactCoverageMetadata({
      cohort: first?.producer.cohort ?? "local",
      shard: first?.producer.shard ?? 1,
      shardCount: 1,
      partitions: [{ partition: 1, directory: attemptsPath }],
      attempt: first?.producer.attempt ?? 1,
      build,
      collectionMs: 0,
    });
    const envelopes = metadata.complete ? metadata.envelopes : [];
    const records = envelopes.map((item) => item.record);
    const attemptBytes = rawNames.reduce((sum, name) => {
      try {
        return sum + fs.lstatSync(path.join(attemptsPath, name)).size;
      } catch {
        return sum;
      }
    }, 0);
    samples[entry.name] = localSummary(records, metadata, localSourceFlags(records), attemptBytes);
    sampleSets.set(entry.name, records);
  }
  return {
    version: COVERAGE_VERSION,
    trusted: false,
    source: "local",
    samples,
    comparison: localComparisons(sampleSets),
  };
}
function parseArguments(argv: string[]): Record<string, string> {
  const args: Record<string, string> = {};
  for (let index = 0; index < argv.length; index += 1) {
    const argument = argv[index];
    if (!argument?.startsWith("--")) continue;
    const name = argument.slice(2);
    const value = argv[index + 1];
    if (index + 1 < argv.length && !value!.startsWith("--")) {
      args[name] = value!;
      index += 1;
    } else {
      args[name] = "1";
    }
  }
  return args;
}

function runCli(): void {
  const args = parseArguments(process.argv.slice(2));
  if (args.local) {
    process.stdout.write(`${JSON.stringify(localReadback(path.resolve(args.local)), null, 2)}\n`);
    return;
  }
  if (!args.input || !args.output || !args["manifest-dir"] || !args.catalog) {
    throw new Error(
      "Usage: source-index.ts --input <blob-dir> --manifest-dir <dir> --catalog <file> --output <file> --build-digest <sha256>",
    );
  }
  const remaining = process.env.KANDEV_E2E_REPORT_STARTED_AT
    ? 480 - Math.floor((Date.now() - Number(process.env.KANDEV_E2E_REPORT_STARTED_AT)) / 1000)
    : 480;
  if (!Number.isFinite(remaining) || remaining < 60) {
    console.log("source coverage index: skipped (low remaining report budget)");
    return;
  }
  try {
    const lookupBytesRaw = args["lookup-bytes"];
    const lookupBytes =
      lookupBytesRaw && /^\d+$/.test(lookupBytesRaw) ? Number(lookupBytesRaw) : null;
    const index = buildSourceIndex({
      webRoot: process.cwd(),
      inputDir: path.resolve(args.input),
      manifestDir: path.resolve(args["manifest-dir"]),
      catalogPath: path.resolve(args.catalog),
      buildDigest: args["build-digest"] ?? process.env.KANDEV_E2E_SOURCE_LOOKUP_DIGEST ?? "",
      lookupBytes,
    });
    const json = serializeSourceIndex(index);
    fs.mkdirSync(path.dirname(path.resolve(args.output)), { recursive: true });
    const temporary = `${path.resolve(args.output)}.${process.pid}.tmp`;
    fs.writeFileSync(temporary, `${json}\n`);
    fs.renameSync(temporary, path.resolve(args.output));
    console.log(
      `source coverage index: state=${index.state} eligible=${index.metrics.eligibleCases}/${index.metrics.expectedCases}`,
    );
  } catch (error) {
    const code = error instanceof SourceIndexError ? error.code : "invalid";
    console.log(`source coverage index: not published (${code})`);
  }
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  runCli();
}
