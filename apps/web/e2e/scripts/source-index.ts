import { createHash } from "node:crypto";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import {
  createRepoSourcePathResolver,
  MAX_INDEX_BYTES,
  MAX_SHARD_BYTES,
  type SourcePathResolver,
} from "./source-map";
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
  COVERAGE_VERSION,
  SourceIndexError,
  compactCoverageMetadata,
  decodeCompactRecordSources,
  decodeCoverageSources,
  decodeVarints,
  encodeVarints,
  expandShardEnvelope,
  normalizeSourceReasons,
  parseCoverageEnvelope,
  parseCoverageShardMetadata,
  type BuildIdentity,
  type CompactCoverageRecord,
  type CoverageAttemptRecord,
  type CoverageCounts,
  type CoverageEnvelope,
  type CoverageProducer,
  type CoverageReason,
  type CoverageShardEnvelope,
  type CoverageShardMetadata,
  type CoverageStatus,
  type DecodedCoverageSource,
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
  startup: string;
  postLoad: string;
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
  comparedJourneys: number;
  comparedPairs: number;
  sampled: boolean;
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

export const REPORT_BUDGET_SECONDS = 480;
export const REPORT_MIN_REMAINING_SECONDS = 60;
export const REPORT_STEP_TIMEOUT_MINUTES = 2;
const REPORT_OPTIONAL_CAP_MS = (REPORT_STEP_TIMEOUT_MINUTES * 60 - 10) * 1000;
const UBIQUITOUS_THRESHOLD = 0.8;
const MAX_OVERLAP_JOURNEYS = 24;
const MAX_DECODED_CASE_INDEXES = 1_000_000;
const EMPTY_COUNTS: CoverageCounts = {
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

type CoverageRecordSummary = Omit<CoverageAttemptRecord, "sources">;
type CoverageEvidence = { record: CoverageRecordSummary; producer: IndexProducer };
type ObservationEntry = { observation: TimingObservation; producer: IndexProducer };

type ScannedZip = {
  cohort: Cohort;
  shard: number;
  partition: number;
  file: string;
  digest: string;
};

function comparePaths(left: string, right: string): number {
  if (left < right) return -1;
  return left > right ? 1 : 0;
}

function encodeRunValues(indexes: readonly number[]): string {
  const values: number[] = [];
  let previousEnd = -1;
  let index = 0;
  while (index < indexes.length) {
    const start = indexes[index]!;
    if (
      !Number.isSafeInteger(start) ||
      start < 0 ||
      start <= previousEnd ||
      (index > 0 && indexes[index - 1]! >= start)
    ) {
      throw new SourceIndexError("invalid-posting");
    }
    let end = start;
    while (index + 1 < indexes.length && indexes[index + 1] === end + 1) {
      index += 1;
      end += 1;
    }
    values.push(start - (previousEnd + 1), end - start + 1);
    previousEnd = end;
    index += 1;
  }
  return encodeVarints(values);
}

export function encodeCaseIndexes(indexes: readonly number[]): string {
  return `r${encodeRunValues(indexes)}`;
}

function decodeRunValues(encoded: string, caseCount?: number): number[] {
  const values = decodeVarints(encoded);
  if (!values || values.length % 2 !== 0) throw new SourceIndexError("invalid-posting");
  const indexes: number[] = [];
  let cursor = 0;
  for (let index = 0; index < values.length; index += 2) {
    const gap = values[index]!;
    const length = values[index + 1]!;
    if (!Number.isSafeInteger(gap) || gap < 0 || !Number.isSafeInteger(length) || length < 1) {
      throw new SourceIndexError("invalid-posting");
    }
    const start = cursor + gap;
    const end = start + length - 1;
    if (!Number.isSafeInteger(start) || start < 0) throw new SourceIndexError("invalid-posting");
    if (caseCount !== undefined && end >= caseCount) throw new SourceIndexError("invalid-posting");
    if (indexes.length + length > MAX_DECODED_CASE_INDEXES) {
      throw new SourceIndexError("invalid-posting");
    }
    for (let value = start; value <= end; value += 1) indexes.push(value);
    cursor = end + 1;
  }
  return indexes;
}

function decodeBitSetValues(encoded: string, caseCount?: number): number[] {
  if (!/^(?:[A-Za-z0-9+/]{4})*(?:[A-Za-z0-9+/]{2}==|[A-Za-z0-9+/]{3}=)?$/.test(encoded)) {
    throw new SourceIndexError("invalid-posting");
  }
  const bytes = Buffer.from(encoded, "base64");
  if (bytes.toString("base64") !== encoded) throw new SourceIndexError("invalid-posting");
  const bitCount = caseCount ?? bytes.length * 8;
  const expectedBytes = Math.ceil(bitCount / 8);
  if (bytes.length !== expectedBytes || bitCount > MAX_DECODED_CASE_INDEXES) {
    throw new SourceIndexError("invalid-posting");
  }
  if (bitCount % 8 !== 0) {
    const unusedMask = 0xff << (bitCount % 8);
    if ((bytes.at(-1)! & unusedMask) !== 0) throw new SourceIndexError("invalid-posting");
  }
  const indexes: number[] = [];
  for (let byteIndex = 0; byteIndex < bytes.length; byteIndex += 1) {
    const byte = bytes[byteIndex]!;
    for (let bit = 0; bit < 8; bit += 1) {
      if ((byte & (1 << bit)) !== 0) {
        const index = byteIndex * 8 + bit;
        if (index < bitCount) indexes.push(index);
      }
    }
  }
  return indexes;
}

export function decodeCaseIndexes(encoded: string, caseCount?: number): number[] {
  if (encoded === "") return [];
  if (encoded.startsWith("b")) return decodeBitSetValues(encoded.slice(1), caseCount);
  if (encoded.startsWith("r")) return decodeRunValues(encoded.slice(1), caseCount);
  return decodeRunValues(encoded, caseCount);
}
function parsePositiveInt(value: string | undefined, code: string): number {
  if (!value || !/^[1-9][0-9]*$/.test(value)) throw new SourceIndexError(code);
  const parsed = Number(value);
  if (!Number.isSafeInteger(parsed) || parsed > 1_000_000) throw new SourceIndexError(code);
  return parsed;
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

function validEnvelopeBuild(envelope: CoverageShardEnvelope, build: BuildIdentity): boolean {
  return (
    envelope.build.repository === build.repository &&
    envelope.build.revision === build.revision &&
    envelope.build.digest === build.digest &&
    envelope.build.lookupBytes === build.lookupBytes
  );
}

function compactRecordSummary(record: CompactCoverageRecord): CoverageRecordSummary {
  const { postings: _postings, ...summary } = record;
  return summary;
}

function caseKey(project: string, file: string, testId: string): string {
  return `${project}::${file}::${testId}`;
}

function coverageAttemptKey(
  project: string,
  file: string,
  testId: string,
  repeat: number,
  retry: number,
): string {
  return `${caseKey(project, file, testId)}::${repeat}::${retry}`;
}

function groupObservations(
  catalog: CatalogCase[],
  observations: ObservationEntry[],
): Map<string, ObservationEntry[]> {
  const grouped = new Map<string, ObservationEntry[]>();
  for (const entry of observations) {
    const owner = ownerForCase(catalog, entry.observation.project, entry.observation.testId ?? "");
    if (!owner) throw new SourceIndexError("unknown-observation-case");
    const key = caseKey(owner.project, owner.file, owner.testId);
    grouped.set(key, [...(grouped.get(key) ?? []), entry]);
  }
  return grouped;
}

function isExpectedSkip(observation: TimingObservation): boolean {
  return observation.status === "skipped" && (observation.expectedStatus ?? "passed") === "skipped";
}

function validCoverageEnvelopeLineage(context: {
  metadata: CoverageShardMetadata;
  envelope: CoverageShardEnvelope;
  reportAttempt: number;
  partition: CoverageShardMetadata["partitions"][number] | undefined;
}): void {
  const { metadata, envelope, reportAttempt, partition } = context;
  if (
    !partition ||
    partition.attempt !== reportAttempt ||
    envelope.producer.cohort !== metadata.cohort ||
    envelope.producer.shard !== metadata.shard ||
    envelope.producer.partition !== partition.partition ||
    envelope.producer.attempt !== reportAttempt
  ) {
    throw new SourceIndexError("partition-lineage-mismatch");
  }
  if (!validEnvelopeBuild(envelope, metadata.build)) {
    throw new SourceIndexError("build-lineage-mismatch");
  }
  if (envelope.record.repeat !== 0) throw new SourceIndexError("unsupported-repeat");
}

function resolveEnvelopeOwner(context: {
  envelope: CoverageShardEnvelope;
  catalog: CatalogCase[];
  shard: ShardManifest["shards"][number];
}): CatalogCase {
  const { envelope, catalog, shard } = context;
  const resolved = ownerForCase(catalog, envelope.record.project, envelope.record.testId);
  if (!resolved) throw new SourceIndexError("unknown-coverage-case");
  if (!shard.units.some((unit) => unit.id === `${resolved.project}::${resolved.file}`)) {
    throw new SourceIndexError("assignment-mismatch");
  }
  return resolved;
}

function recordPotentialPrimary(
  entries: ObservationEntry[] | undefined,
  record: CoverageRecordSummary,
): boolean {
  if (!entries || entries.length !== 1) return false;
  const observation = entries[0]!.observation;
  return (
    (observation.retry ?? 0) === 0 &&
    (observation.expectedStatus ?? "passed") === "passed" &&
    observation.status === "passed" &&
    record.retry === 0 &&
    record.repeat === 0 &&
    record.complete &&
    record.reasons.length === 0 &&
    record.status === "passed" &&
    (record.expectedStatus ?? "passed") === "passed"
  );
}

type SourceBuilder = {
  startupBits: Uint8Array | null;
  postLoadBits: Uint8Array | null;
  loadedCount: number;
};
type ProjectPathCount = { startup: number; postLoad: number };
type JourneySets = { startup: Set<string>; postLoad: Set<string>; loaded: Set<string> };
type JourneySample = { caseIndex: number; sets: JourneySets };

function setBit(bits: Uint8Array, index: number): void {
  bits[index >> 3] = bits[index >> 3]! | (1 << (index & 7));
}

function hasBit(bits: Uint8Array, index: number): boolean {
  return (bits[index >> 3]! & (1 << (index & 7))) !== 0;
}

function encodeBitSetRuns(bits: Uint8Array, caseCount: number): string {
  const values: number[] = [];
  let previousEnd = -1;
  let runStart = -1;
  for (let index = 0; index < caseCount; index += 1) {
    if (hasBit(bits, index)) {
      if (runStart < 0) runStart = index;
      continue;
    }
    if (runStart >= 0) {
      values.push(runStart - (previousEnd + 1), index - runStart);
      previousEnd = index - 1;
      runStart = -1;
    }
  }
  if (runStart >= 0) values.push(runStart - (previousEnd + 1), caseCount - runStart);
  return encodeVarints(values);
}

function encodeCaseIndexSet(bits: Uint8Array | null, caseCount: number): string {
  if (!bits) return "";
  const runs = `r${encodeBitSetRuns(bits, caseCount)}`;
  const bitSet = `b${Buffer.from(bits).toString("base64")}`;
  return bitSet.length <= runs.length ? bitSet : runs;
}

function journeySets(sources: DecodedCoverageSource[]): JourneySets {
  return {
    startup: new Set(sources.filter((item) => item.startup > 0).map((item) => item.path)),
    postLoad: new Set(sources.filter((item) => item.postLoad > 0).map((item) => item.path)),
    loaded: new Set(sources.filter((item) => item.loaded > 0).map((item) => item.path)),
  };
}

class PrimaryCoverageAccumulator {
  private readonly sourceBuilders = new Map<string, SourceBuilder>();
  private readonly projectPaths = new Map<string, Map<string, ProjectPathCount>>();
  private readonly projectTotals = new Map<string, number>();
  private readonly samples = new Map<string, JourneySample[]>();
  private readonly validatedPaths = new Set<string>();
  readonly primaryCases = new Set<number>();

  constructor(
    private readonly resolver: SourcePathResolver,
    private readonly caseIndexes: Map<string, number>,
    private readonly caseCount: number,
  ) {}

  validateSources(sources: DecodedCoverageSource[]): void {
    for (const source of sources) {
      if (!source.path || source.loaded <= 0) {
        throw new SourceIndexError("source-lineage-mismatch");
      }
      if (this.validatedPaths.has(source.path)) continue;
      const classified = this.resolver.classify(source.path, "", "");
      if (classified.kind !== "source" || classified.path !== source.path) {
        throw new SourceIndexError("source-lineage-mismatch");
      }
      this.validatedPaths.add(source.path);
    }
  }

  private sampleForProject(project: string, caseIndex: number, sets: JourneySets): void {
    const list = this.samples.get(project) ?? [];
    this.samples.set(project, list);
    if (list.length < MAX_OVERLAP_JOURNEYS) {
      list.push({ caseIndex, sets });
      return;
    }
    const largest = list.reduce(
      (current, item) => (item.caseIndex > current.caseIndex ? item : current),
      list[0]!,
    );
    if (caseIndex >= largest.caseIndex) return;
    const replacement = list.indexOf(largest);
    list[replacement] = { caseIndex, sets };
  }

  private addSource(
    project: string,
    pathCounts: Map<string, ProjectPathCount>,
    caseIndex: number,
    source: DecodedCoverageSource,
  ): void {
    const bitsetBytes = Math.ceil(this.caseCount / 8);
    const builder =
      this.sourceBuilders.get(source.path) ??
      ({ startupBits: null, postLoadBits: null, loadedCount: 0 } satisfies SourceBuilder);
    if (source.startup > 0) {
      builder.startupBits ??= new Uint8Array(bitsetBytes);
      setBit(builder.startupBits, caseIndex);
    }
    if (source.postLoad > 0) {
      builder.postLoadBits ??= new Uint8Array(bitsetBytes);
      setBit(builder.postLoadBits, caseIndex);
    }
    if (source.loaded > 0) builder.loadedCount += 1;
    this.sourceBuilders.set(source.path, builder);
    const counts = pathCounts.get(source.path) ?? { startup: 0, postLoad: 0 };
    if (source.startup > 0) counts.startup += 1;
    if (source.postLoad > 0) counts.postLoad += 1;
    pathCounts.set(source.path, counts);
  }

  addPrimary(
    catalogCase: CatalogCase,
    record: CoverageRecordSummary,
    sources: DecodedCoverageSource[],
  ): void {
    const caseIndex = this.caseIndexes.get(
      caseKey(catalogCase.project, catalogCase.file, catalogCase.testId),
    );
    if (caseIndex === undefined || this.primaryCases.has(caseIndex)) {
      throw new SourceIndexError("duplicate-coverage");
    }
    this.primaryCases.add(caseIndex);
    const project = catalogCase.project;
    this.projectTotals.set(project, (this.projectTotals.get(project) ?? 0) + 1);
    const pathCounts = this.projectPaths.get(project) ?? new Map<string, ProjectPathCount>();
    this.projectPaths.set(project, pathCounts);
    this.validateSources(sources);
    for (const source of sources) {
      this.addSource(project, pathCounts, caseIndex, source);
    }
    if (
      record.counts.mapped !== sources.reduce((sum, item) => sum + item.startup + item.postLoad, 0)
    ) {
      throw new SourceIndexError("count-mismatch");
    }
    const list = this.samples.get(project) ?? [];
    const canSample =
      list.length < MAX_OVERLAP_JOURNEYS ||
      caseIndex < Math.max(...list.map((item) => item.caseIndex), -1);
    if (canSample) this.sampleForProject(project, caseIndex, journeySets(sources));
  }

  finalize(): {
    sources: IndexSource[];
    shared: IndexShared[];
    ubiquitous: Record<string, string[]>;
    overlap: IndexOverlap[];
  } {
    const sources: IndexSource[] = [...this.sourceBuilders.keys()]
      .sort(comparePaths)
      .map((sourcePath) => {
        const builder = this.sourceBuilders.get(sourcePath)!;
        return {
          path: sourcePath,
          startup: encodeCaseIndexSet(builder.startupBits, this.caseCount),
          postLoad: encodeCaseIndexSet(builder.postLoadBits, this.caseCount),
          loadedCount: builder.loadedCount,
        };
      });
    const shared: IndexShared[] = [];
    const ubiquitous: Record<string, string[]> = {};
    const commonStartup = new Map<string, Set<string>>();
    for (const project of [...this.projectPaths.keys()].sort()) {
      const total = this.projectTotals.get(project) ?? 0;
      ubiquitous[project] = [];
      const common = new Set<string>();
      const paths = this.projectPaths.get(project)!;
      for (const sourcePath of [...paths.keys()].sort(comparePaths)) {
        const counts = paths.get(sourcePath)!;
        const frequency = total === 0 ? 0 : counts.postLoad / total;
        const isUbiquitous = total >= 2 && frequency >= UBIQUITOUS_THRESHOLD;
        shared.push({
          project,
          path: sourcePath,
          eligibleCases: total,
          startupCases: counts.startup,
          postLoadCases: counts.postLoad,
          frequency: Number(frequency.toFixed(6)),
          ubiquitous: isUbiquitous,
        });
        if (isUbiquitous) ubiquitous[project].push(sourcePath);
        if (total > 0 && counts.startup === total) common.add(sourcePath);
      }
      commonStartup.set(project, common);
    }
    return {
      sources,
      shared,
      ubiquitous,
      overlap: overlapMetricsFromSamples(this.projectTotals, this.samples, commonStartup),
    };
  }
}

type ReducedJourney = { postLoad: Set<string>; loaded: Set<string> };

function filterOutCommon(values: Set<string>, common: Set<string>): Set<string> {
  return new Set([...values].filter((item) => !common.has(item)));
}

function setIntersection(left: Set<string>, right: Set<string>): number {
  return [...left].filter((item) => right.has(item)).length;
}

function setDifference(left: Set<string>, right: Set<string>): number {
  return [...new Set([...left, ...right])].filter((item) => left.has(item) !== right.has(item))
    .length;
}

function setJaccard(left: Set<string>, right: Set<string>, intersection: number): number | null {
  const union = left.size + right.size - intersection;
  return union === 0 ? null : intersection / union;
}

function pairJourneyOverlap(a: ReducedJourney, b: ReducedJourney) {
  const loadedIntersection = setIntersection(a.loaded, b.loaded);
  const postLoadIntersection = setIntersection(a.postLoad, b.postLoad);
  return {
    loadedIntersection,
    loadedDifference: setDifference(a.loaded, b.loaded),
    loadedJaccard: setJaccard(a.loaded, b.loaded, loadedIntersection),
    postLoadIntersection,
    postLoadDifference: setDifference(a.postLoad, b.postLoad),
    postLoadJaccard: setJaccard(a.postLoad, b.postLoad, postLoadIntersection),
  };
}

function average(values: number[]): number {
  return values.length === 0 ? 0 : values.reduce((sum, value) => sum + value, 0) / values.length;
}

function averageNullable(values: Array<number | null>): number | null {
  if (values.length === 0 || values.some((value) => value === null)) return null;
  return average(values as number[]);
}

function overlapMetricForProject(
  project: string,
  distinctJourneys: number,
  sampled: JourneySample[],
  commonStartup: Set<string>,
): IndexOverlap {
  const reduced = sampled.map((item) => ({
    postLoad: filterOutCommon(item.sets.postLoad, commonStartup),
    loaded: filterOutCommon(item.sets.loaded, commonStartup),
  }));
  const pairs = [];
  for (let left = 0; left < reduced.length; left += 1) {
    for (let right = left + 1; right < reduced.length; right += 1) {
      pairs.push(pairJourneyOverlap(reduced[left]!, reduced[right]!));
    }
  }
  const postLoadJaccard = averageNullable(pairs.map((pair) => pair.postLoadJaccard));
  return {
    project,
    distinctJourneys,
    comparedJourneys: sampled.length,
    comparedPairs: pairs.length,
    sampled: sampled.length < distinctJourneys,
    commonStartupPaths: commonStartup.size,
    loadedIntersection: average(pairs.map((pair) => pair.loadedIntersection)),
    loadedDifference: average(pairs.map((pair) => pair.loadedDifference)),
    loadedJaccard: averageNullable(pairs.map((pair) => pair.loadedJaccard)),
    postLoadIntersection: average(pairs.map((pair) => pair.postLoadIntersection)),
    postLoadDifference: average(pairs.map((pair) => pair.postLoadDifference)),
    postLoadJaccard,
    weakSeparation: postLoadJaccard === null || postLoadJaccard >= 0.5,
  };
}

function overlapMetricsFromSamples(
  totals: Map<string, number>,
  samples: Map<string, JourneySample[]>,
  commonStartup: Map<string, Set<string>>,
): IndexOverlap[] {
  return [...totals.keys()]
    .sort()
    .map((project) =>
      overlapMetricForProject(
        project,
        totals.get(project) ?? 0,
        samples.get(project) ?? [],
        commonStartup.get(project) ?? new Set<string>(),
      ),
    );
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

type MetadataSummary = { build: BuildIdentity; collectionMs: number };

function validateCollectedLineage(
  metadataList: MetadataSummary[],
  options: { buildDigest: string; lookupBytes?: number | null },
  source: SourceContext["source"],
): void {
  for (const metadata of metadataList) {
    if (metadata.build.revision !== source.sha) {
      throw new SourceIndexError("revision-lineage-mismatch");
    }
    if (metadata.build.digest !== options.buildDigest) {
      throw new SourceIndexError("build-lineage-mismatch");
    }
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

function validateCoverageMatch(
  observation: TimingObservation,
  coverage: CoverageEvidence,
  producer: IndexProducer,
): void {
  const record = coverage.record;
  const expected = observation.expectedStatus ?? "passed";
  const recordExpected = record.expectedStatus ?? "passed";
  if (
    record.status !== observation.status ||
    recordExpected !== expected ||
    coverage.producer.cohort !== producer.cohort ||
    coverage.producer.shard !== producer.shard ||
    coverage.producer.partition !== producer.partition ||
    coverage.producer.attempt !== producer.attempt ||
    coverage.producer.blobDigest !== producer.blobDigest
  ) {
    throw new SourceIndexError("attempt-conflict");
  }
}

function buildCaseAttempt(context: {
  entry: ObservationEntry;
  catalogCase: CatalogCase;
  producer: IndexProducer;
  coverageByKey: Map<string, CoverageEvidence>;
  consumed: Set<string>;
  reasonCounts: Record<string, number>;
}): {
  attempt: IndexAttempt;
  record?: CoverageRecordSummary;
  gap: boolean;
} {
  const { entry, catalogCase, producer, coverageByKey, consumed, reasonCounts } = context;
  const observation = entry.observation;
  const retry = observation.retry ?? 0;
  const coverageKey = coverageAttemptKey(
    catalogCase.project,
    catalogCase.file,
    catalogCase.testId,
    0,
    retry,
  );
  const coverage = coverageByKey.get(coverageKey);
  if (coverage) {
    consumed.add(coverageKey);
    validateCoverageMatch(observation, coverage, producer);
  }
  const expectedSkip = isExpectedSkip(observation);
  const record = coverage?.record;
  let reasons: CoverageReason[];
  if (record) reasons = [...record.reasons];
  else if (expectedSkip) reasons = [];
  else reasons = ["missing-record"];
  for (const reason of reasons) reasonCounts[reason] = (reasonCounts[reason] ?? 0) + 1;
  return {
    attempt: {
      retry,
      repeat: 0,
      status: observation.status,
      expectedStatus: observation.expectedStatus ?? null,
      complete: record?.complete ?? expectedSkip,
      reasons,
      counts: record ? { ...record.counts } : { ...EMPTY_COUNTS },
    },
    record,
    gap: record ? !record.complete : !expectedSkip,
  };
}

function buildIndexCase(
  catalogCase: CatalogCase,
  entries: ObservationEntry[],
  coverageByKey: Map<string, CoverageEvidence>,
  consumed: Set<string>,
  reasonCounts: Record<string, number>,
): { item: IndexCase; record?: CoverageRecordSummary; gap: boolean } {
  const sorted = [...entries].sort(
    (left, right) => (left.observation.retry ?? 0) - (right.observation.retry ?? 0),
  );
  const producer = sorted[0]!.producer;
  if (sorted.some((entry) => JSON.stringify(entry.producer) !== JSON.stringify(producer))) {
    throw new SourceIndexError("producer-conflict");
  }
  const attempts: IndexAttempt[] = [];
  let gap = false;
  let primaryRecord: CoverageRecordSummary | undefined;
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

function aggregateCounts(records: CoverageRecordSummary[]): SourceIndex["metrics"]["counts"] {
  const totals = { mapped: 0, unmapped: 0, excluded: 0, total: 0 };
  for (const record of records) {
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
  coverages: Map<string, CoverageEvidence>,
): {
  cases: IndexCase[];
  primaryRecords: Map<number, CoverageRecordSummary>;
  reasonCounts: Record<string, number>;
  partial: boolean;
} {
  const consumed = new Set<string>();
  const reasonCounts: Record<string, number> = {};
  const cases: IndexCase[] = [];
  const primaryRecords = new Map<number, CoverageRecordSummary>();
  let partial = false;
  for (const catalogCase of sortCatalogCases(catalog)) {
    const key = caseKey(catalogCase.project, catalogCase.file, catalogCase.testId);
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

type CollectOptions = {
  inputDir: string;
  catalog: CatalogCase[];
  manifests: Record<Cohort, ShardManifest>;
  partitionsByShard: Map<string, number[]>;
  zipDigests: Map<string, string>;
  reportAttempt: number;
  entriesByCase: Map<string, ObservationEntry[]>;
  accumulator: PrimaryCoverageAccumulator;
  deadlineMs?: number;
};

function assertDeadline(deadlineMs?: number): void {
  if (deadlineMs !== undefined && Date.now() > deadlineMs) {
    throw new SourceIndexError("report-budget-exceeded");
  }
}

function collectShardEnvelopeCoverage(context: {
  metadata: CoverageShardMetadata;
  envelope: CoverageShardEnvelope;
  options: CollectOptions;
  cohort: Cohort;
  shard: ShardManifest["shards"][number];
  recordsByPartition: Map<number, number>;
  coverages: Map<string, CoverageEvidence>;
}): void {
  const { metadata, envelope, options, cohort, shard, recordsByPartition, coverages } = context;
  const partition = metadata.partitions.find(
    (part) => part.partition === envelope.producer.partition,
  );
  validCoverageEnvelopeLineage({
    metadata,
    envelope,
    reportAttempt: options.reportAttempt,
    partition,
  });
  const blobDigest = partition!.blobDigest;
  if (!blobDigest) throw new SourceIndexError("partition-lineage-mismatch");
  recordsByPartition.set(
    envelope.producer.partition,
    (recordsByPartition.get(envelope.producer.partition) ?? 0) + 1,
  );
  const resolved = resolveEnvelopeOwner({ envelope, catalog: options.catalog, shard });
  const coverageKey = coverageAttemptKey(
    resolved.project,
    resolved.file,
    resolved.testId,
    envelope.record.repeat,
    envelope.record.retry,
  );
  if (coverages.has(coverageKey)) throw new SourceIndexError("duplicate-coverage");
  const producer: IndexProducer = {
    cohort,
    shard: shard.index,
    partition: envelope.producer.partition,
    attempt: options.reportAttempt,
    blobDigest,
  };
  const summary = compactRecordSummary(envelope.record);
  coverages.set(coverageKey, { record: summary, producer });
  const sources = decodeCompactRecordSources(metadata.paths, envelope.record);
  options.accumulator.validateSources(sources);
  const entries = options.entriesByCase.get(
    caseKey(resolved.project, resolved.file, resolved.testId),
  );
  if (recordPotentialPrimary(entries, summary)) {
    options.accumulator.addPrimary(resolved, summary, sources);
  }
}

function readShardCoverage(
  options: CollectOptions,
  cohort: Cohort,
  shard: ShardManifest["shards"][number],
  coverages: Map<string, CoverageEvidence>,
): { metadata: MetadataSummary; bytes: number } {
  const parsed = readCoverageMetadata(
    path.join(options.inputDir, `coverage-${cohort}-${shard.index}-metadata.json`),
  );
  const metadata = parsed.metadata;
  const manifest = options.manifests[cohort];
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
  for (const part of metadata.partitions) {
    const zipDigest = options.zipDigests.get(`${cohort}:${shard.index}:${part.partition}`);
    if (part.attempt !== options.reportAttempt || !zipDigest || part.blobDigest !== zipDigest) {
      throw new SourceIndexError("partition-lineage-mismatch");
    }
  }
  const recordsByPartition = new Map<number, number>();
  for (const envelope of metadata.envelopes) {
    assertDeadline(options.deadlineMs);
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
  return {
    metadata: { build: metadata.build, collectionMs: metadata.collectionMs },
    bytes: parsed.bytes,
  };
}

function readShardCoverages(options: CollectOptions): {
  coverages: Map<string, CoverageEvidence>;
  metadata: MetadataSummary[];
  shardBytes: number;
} {
  const coverages = new Map<string, CoverageEvidence>();
  const metadata: MetadataSummary[] = [];
  let shardBytes = 0;
  for (const cohort of ["normal", "containers"] as const) {
    for (const shard of options.manifests[cohort].shards) {
      if (shard.files.length === 0) continue;
      assertDeadline(options.deadlineMs);
      const parsed = readShardCoverage(options, cohort, shard, coverages);
      shardBytes += parsed.bytes;
      metadata.push(parsed.metadata);
    }
  }
  return { coverages, metadata, shardBytes };
}

function readZipObservations(
  options: {
    catalog: CatalogCase[];
    manifests: Record<Cohort, ShardManifest>;
    reportAttempt: number;
    deadlineMs?: number;
  },
  zips: ScannedZip[],
): ObservationEntry[] {
  const observations: ObservationEntry[] = [];
  for (const zip of zips) {
    assertDeadline(options.deadlineMs);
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
  webRoot: string;
  deadlineMs?: number;
}): {
  observations: ObservationEntry[];
  coverages: Map<string, CoverageEvidence>;
  metadata: MetadataSummary[];
  shardBytes: number;
  accumulator: PrimaryCoverageAccumulator;
} {
  const scanned = scanZipFiles(options.inputDir);
  const zipDigests = new Map<string, string>();
  for (const zip of scanned.zips) {
    zipDigests.set(`${zip.cohort}:${zip.shard}:${zip.partition}`, zip.digest);
  }
  validateShardMetadata(options);
  const observations = readZipObservations(options, scanned.zips);
  try {
    assertCatalogCoverage(
      options.catalog,
      observations.map(({ observation }) => observation),
    );
  } catch {
    throw new SourceIndexError("native-coverage-mismatch");
  }
  const entriesByCase = groupObservations(options.catalog, observations);
  const resolver = createRepoSourcePathResolver(path.resolve(options.webRoot, "../.."));
  const sortedCatalog = sortCatalogCases(options.catalog);
  const caseIndexes = new Map(
    sortedCatalog.map((item, index) => [caseKey(item.project, item.file, item.testId), index]),
  );
  const accumulator = new PrimaryCoverageAccumulator(resolver, caseIndexes, sortedCatalog.length);
  const coverage = readShardCoverages({
    ...options,
    partitionsByShard: scanned.partitionsByShard,
    zipDigests,
    entriesByCase,
    accumulator,
  });
  return { observations, ...coverage, accumulator };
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
  deadlineMs?: number;
}): SourceIndex {
  const started = Date.now();
  assertDeadline(options.deadlineMs);
  const env = options.env ?? process.env;
  const context = resolveSourceContext({ ...options, env });
  let collected: ReturnType<typeof collectObservations>;
  try {
    collected = collectObservations({
      inputDir: options.inputDir,
      catalog: context.catalog,
      manifests: context.manifests,
      reportAttempt: context.source.reportAttempt,
      webRoot: options.webRoot,
      deadlineMs: options.deadlineMs,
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
  const indexedPrimary = [...primaryRecords.keys()].sort((a, b) => a - b);
  const collectedPrimary = [...collected.accumulator.primaryCases].sort((a, b) => a - b);
  if (indexedPrimary.join(",") !== collectedPrimary.join(",")) {
    throw new SourceIndexError("invalid-record");
  }
  assertDeadline(options.deadlineMs);
  const accumulated = collected.accumulator.finalize();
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
    sources: accumulated.sources,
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
      shared: accumulated.shared,
      ubiquitous: accumulated.ubiquitous,
      overlap: accumulated.overlap,
    },
  };
  assertDeadline(options.deadlineMs);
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
    return parseCoverageEnvelope(path.join(attemptsPath, firstFile));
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
      pages: cases.reduce((sum, item) => sum + item.counts.pages, 0),
    },
    bytes: {
      lookup: metadata.build.lookupBytes,
      attempts: attemptBytes,
      compacted: Buffer.byteLength(JSON.stringify(metadata), "utf8"),
    },
  };
}

type LocalPair = {
  left: string;
  right: string;
  loadedIntersection: number;
  loadedDifference: number;
  loadedJaccard: number | null;
  postLoadIntersection: number;
  postLoadDifference: number;
  postLoadJaccard: number | null;
};

function localCaseLabel(record: CoverageAttemptRecord): string {
  return `${record.project} ${record.declaredFile ?? "unknown"} ${record.testId} retry=${record.retry}`;
}

function localProjectOverlaps(
  records: CoverageAttemptRecord[],
): Record<string, IndexOverlap & { journeys: unknown[]; pairs: LocalPair[] }> {
  const byProject = new Map<string, CoverageAttemptRecord[]>();
  for (const record of records) {
    byProject.set(record.project, [...(byProject.get(record.project) ?? []), record]);
  }
  const result: Record<string, IndexOverlap & { journeys: unknown[]; pairs: LocalPair[] }> = {};
  for (const project of [...byProject.keys()].sort()) {
    const sorted = [...byProject.get(project)!].sort(
      (left, right) =>
        (left.declaredFile ?? "").localeCompare(right.declaredFile ?? "") ||
        left.testId.localeCompare(right.testId) ||
        left.retry - right.retry,
    );
    const selected = sorted.slice(0, MAX_OVERLAP_JOURNEYS);
    const decoded = selected.map((record) => decodeCoverageSources(record.sources));
    const commonStartup = new Set<string>();
    const firstStartup = journeySets(decoded[0] ?? []).startup;
    for (const sourcePath of firstStartup) {
      if (decoded.every((sources) => journeySets(sources).startup.has(sourcePath))) {
        commonStartup.add(sourcePath);
      }
    }
    const samples: JourneySample[] = decoded.map((sources, index) => ({
      caseIndex: index,
      sets: journeySets(sources),
    }));
    const overlap = overlapMetricForProject(project, sorted.length, samples, commonStartup);
    const reduced = samples.map((sample) => ({
      postLoad: filterOutCommon(sample.sets.postLoad, commonStartup),
      loaded: filterOutCommon(sample.sets.loaded, commonStartup),
    }));
    const pairs: LocalPair[] = [];
    for (let left = 0; left < selected.length; left += 1) {
      for (let right = left + 1; right < selected.length; right += 1) {
        const pair = pairJourneyOverlap(reduced[left]!, reduced[right]!);
        pairs.push({
          left: localCaseLabel(selected[left]!),
          right: localCaseLabel(selected[right]!),
          loadedIntersection: pair.loadedIntersection,
          loadedDifference: pair.loadedDifference,
          loadedJaccard: pair.loadedJaccard,
          postLoadIntersection: pair.postLoadIntersection,
          postLoadDifference: pair.postLoadDifference,
          postLoadJaccard: pair.postLoadJaccard,
        });
      }
    }
    const journeys = selected.map((record, index) => {
      const sets = samples[index]!.sets;
      return {
        label: localCaseLabel(record),
        startup: sets.startup.size,
        postLoad: sets.postLoad.size,
        loaded: sets.loaded.size,
      };
    });
    result[project] = { ...overlap, journeys, pairs };
  }
  return result;
}

function localComparisons(sets: Map<string, CoverageAttemptRecord[]>): Record<string, unknown> {
  const bySample: Record<string, unknown> = {};
  const all: CoverageAttemptRecord[] = [];
  for (const name of [...sets.keys()].sort()) {
    const records = sets.get(name)!;
    bySample[name] = localProjectOverlaps(records);
    all.push(...records);
  }
  return { bySample, combined: localProjectOverlaps(all) };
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
    const records = envelopes.map((item) => expandShardEnvelope(metadata, item));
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

export function remainingReportBudgetSeconds(
  env: NodeJS.ProcessEnv,
  nowMs = Date.now(),
): number | null {
  const raw = env.KANDEV_E2E_REPORT_STARTED_AT;
  if (raw === undefined || raw === "") return REPORT_BUDGET_SECONDS;
  if (!/^[0-9]+$/.test(raw)) return null;
  const startedSeconds = Number(raw);
  if (!Number.isSafeInteger(startedSeconds) || startedSeconds <= 0) return null;
  const elapsedSeconds = Math.max(0, nowMs / 1000 - startedSeconds);
  return Math.floor(REPORT_BUDGET_SECONDS - elapsedSeconds);
}

function optionalDeadlineMs(remainingSeconds: number, nowMs: number): number {
  const fromReport = Math.max(1, remainingSeconds - 2) * 1000;
  return nowMs + Math.min(REPORT_OPTIONAL_CAP_MS, fromReport);
}

function reportOutputPath(args: Record<string, string>): string | null {
  return args.output ? path.resolve(args.output) : null;
}

function runReportCli(args: Record<string, string>): void {
  const outputPath = reportOutputPath(args);
  if (outputPath) fs.rmSync(outputPath, { force: true });
  if (!args.input || !outputPath || !args["manifest-dir"] || !args.catalog) {
    throw new Error(
      "Usage: source-index.ts --input <blob-dir> --manifest-dir <dir> --catalog <file> --output <file> --build-digest <sha256>",
    );
  }
  const now = Date.now();
  const remaining = remainingReportBudgetSeconds(process.env, now);
  if (remaining === null || remaining < REPORT_MIN_REMAINING_SECONDS) {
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
      deadlineMs: optionalDeadlineMs(remaining, now),
    });
    const json = serializeSourceIndex(index);
    fs.mkdirSync(path.dirname(outputPath), { recursive: true });
    const temporary = `${outputPath}.${process.pid}.tmp`;
    fs.writeFileSync(temporary, `${json}\n`);
    fs.renameSync(temporary, outputPath);
    console.log(
      `source coverage index: state=${index.state} eligible=${index.metrics.eligibleCases}/${index.metrics.expectedCases}`,
    );
  } catch (error) {
    const code = error instanceof SourceIndexError ? error.code : "invalid";
    console.log(`source coverage index: not published (${code})`);
    process.exitCode = 1;
  }
}

function runCli(): void {
  const args = parseArguments(process.argv.slice(2));
  if (args.local) {
    process.stdout.write(`${JSON.stringify(localReadback(path.resolve(args.local)), null, 2)}\n`);
    return;
  }
  runReportCli(args);
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  runCli();
}
