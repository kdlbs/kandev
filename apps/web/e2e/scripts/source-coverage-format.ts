import { createHash } from "node:crypto";
import fs from "node:fs";
import path from "node:path";
import { MAX_ATTEMPT_BYTES, MAX_SHARD_BYTES, isSafeSourcePath } from "./source-map";
import type { TimingStatus } from "./e2e-timings";

export const COVERAGE_VERSION = 1 as const;
export const COVERAGE_REASONS = [
  "unsupported-browser",
  "unsupported-engine",
  "profiler-setup-failed",
  "profiler-timeout",
  "profiler-error",
  "profiler-invalid",
  "missing-load-boundary",
  "snapshot-order",
  "early-close",
  "page-crash",
  "target-lost",
  "late-page",
  "unobserved-context",
  "lookup-missing",
  "lookup-invalid",
  "lookup-too-large",
  "lookup-digest-mismatch",
  "lookup-revision-mismatch",
  "lookup-asset-missing",
  "lookup-asset-mismatch",
  "lookup-map-present",
  "lookup-reference-present",
  "script-unknown",
  "script-origin-rejected",
  "script-source-unavailable",
  "script-bytes-mismatch",
  "offset-invalid",
  "offset-ambiguous",
  "record-overflow",
  "invalid-record",
  "shard-overflow",
  "missing-shard",
  "missing-record",
  "passed-after-retry",
  "skipped",
  "failed",
  "timed-out",
  "interrupted",
  "incomplete-coverage",
  "partial",
  "unknown",
] as const;
export type CoverageReason = (typeof COVERAGE_REASONS)[number];
export type CoverageStatus = TimingStatus;
export type BuildIdentity = {
  repository: string;
  revision: string;
  digest: string | null;
  lookupBytes: number | null;
};
export type CoverageProducer = {
  cohort: string;
  shard: number;
  partition: number;
  attempt: number;
};
export type CoverageCounts = {
  mapped: number;
  unmapped: number;
  excluded: number;
  total: number;
  evaluation: number;
  activity: number;
  pages: number;
};
export type CoverageSource = [
  prefixLength: number,
  suffix: string,
  startup: number,
  postLoad: number,
  loaded: number,
];
export type DecodedCoverageSource = {
  path: string;
  startup: number;
  postLoad: number;
  loaded: number;
};

export function encodeCoverageSources(entries: DecodedCoverageSource[]): CoverageSource[] {
  let previous = "";
  return entries.map((entry) => {
    let prefix = 0;
    while (
      prefix < previous.length &&
      prefix < entry.path.length &&
      previous[prefix] === entry.path[prefix]
    ) {
      prefix += 1;
    }
    const encoded: CoverageSource = [
      prefix,
      entry.path.slice(prefix),
      entry.startup,
      entry.postLoad,
      entry.loaded,
    ];
    previous = entry.path;
    return encoded;
  });
}

export function decodeCoverageSources(sources: CoverageSource[]): DecodedCoverageSource[] {
  let previous = "";
  return sources.map((source) => {
    const path = previous.slice(0, source[0]) + source[1];
    previous = path;
    return { path, startup: source[2], postLoad: source[3], loaded: source[4] };
  });
}
export type CoverageAttemptRecord = {
  version: 1;
  project: string;
  testId: string;
  repeat: number;
  retry: number;
  declaredFile: string | null;
  status: CoverageStatus;
  expectedStatus: CoverageStatus | null;
  complete: boolean;
  reasons: CoverageReason[];
  counts: CoverageCounts;
  sources: CoverageSource[];
  collectionMs: number;
  profilerMs: number;
};
export type CoverageEnvelope = {
  version: 1;
  producer: CoverageProducer;
  build: BuildIdentity;
  record: CoverageAttemptRecord;
};
export type CoverageShardPosting = { startup: string; postLoad: string; loaded: string };
export type CompactCoverageRecord = Omit<CoverageAttemptRecord, "sources"> & {
  postings: CoverageShardPosting;
};
export type CoverageShardEnvelope = {
  version: 1;
  producer: CoverageProducer;
  build: BuildIdentity;
  record: CompactCoverageRecord;
};
export type CoverageShardPartition = {
  partition: number;
  attempt: number;
  records: number;
  blobDigest: string | null;
};
export type CoverageShardMetadata = {
  version: 1;
  cohort: string;
  shard: number;
  shardCount: number;
  attempt: number;
  build: BuildIdentity;
  complete: boolean;
  reasons: CoverageReason[];
  partitions: CoverageShardPartition[];
  paths: string[];
  envelopes: CoverageShardEnvelope[];
  collectionMs: number;
};

function comparePaths(left: string, right: string): number {
  if (left < right) return -1;
  return left > right ? 1 : 0;
}

export function encodeVarints(values: number[]): string {
  const bytes: number[] = [];
  for (const value of values) {
    let remaining = value;
    do {
      let byte = remaining % 128;
      remaining = Math.floor(remaining / 128);
      if (remaining > 0) byte |= 128;
      bytes.push(byte);
    } while (remaining > 0);
  }
  return Buffer.from(bytes).toString("base64");
}

export function decodeVarints(encoded: string): number[] | null {
  if (typeof encoded !== "string" || encoded.length > 4 * 1024 * 1024) return null;
  if (!/^(?:[A-Za-z0-9+/]{4})*(?:[A-Za-z0-9+/]{2}==|[A-Za-z0-9+/]{3}=)?$/.test(encoded)) {
    return null;
  }
  const bytes = Buffer.from(encoded, "base64");
  if (bytes.toString("base64") !== encoded) return null;
  const values: number[] = [];
  let current = 0;
  let shift = 0;
  for (const byte of bytes) {
    current += (byte & 127) * 2 ** shift;
    if (!Number.isSafeInteger(current)) return null;
    shift += 7;
    if (shift > 49) return null;
    if ((byte & 128) === 0) {
      values.push(current);
      current = 0;
      shift = 0;
    }
  }
  if (shift !== 0) return null;
  return values;
}

export function encodeCoveragePosting(entries: Array<[id: number, units: number]>): string {
  const values: number[] = [];
  let previous = 0;
  for (const [id, units] of [...entries].sort((left, right) => left[0] - right[0])) {
    if (!isInt(id) || id < 0 || !isInt(units, 1, Number.MAX_SAFE_INTEGER)) {
      throw new SourceIndexError("invalid-posting");
    }
    values.push(id - previous, units);
    previous = id;
  }
  return encodeVarints(values);
}

export function decodeCoveragePosting(
  encoded: string,
  pathCount: number,
): Array<[id: number, units: number]> {
  const values = decodeVarints(encoded);
  if (!values || values.length % 2 !== 0) throw new SourceIndexError("invalid-posting");
  const entries: Array<[id: number, units: number]> = [];
  let previous = 0;
  for (let index = 0; index < values.length; index += 2) {
    const delta = values[index]!;
    const units = values[index + 1]!;
    if (
      !isInt(delta) ||
      (index > 0 && delta < 1) ||
      (index === 0 && delta < 0) ||
      !isInt(units, 1, Number.MAX_SAFE_INTEGER)
    ) {
      throw new SourceIndexError("invalid-posting");
    }
    const id = previous + delta;
    if (!isInt(id, 0, pathCount - 1)) throw new SourceIndexError("invalid-posting");
    entries.push([id, units]);
    previous = id;
  }
  return entries;
}

export function decodeCompactRecordSources(
  paths: string[],
  record: CompactCoverageRecord,
): DecodedCoverageSource[] {
  const byId = new Map<number, DecodedCoverageSource>();
  const add = (posting: Array<[number, number]>, field: "startup" | "postLoad" | "loaded") => {
    for (const [id, units] of posting) {
      const sourcePath = paths[id];
      if (sourcePath === undefined) throw new SourceIndexError("invalid-posting");
      const existing =
        byId.get(id) ??
        ({ path: sourcePath, startup: 0, postLoad: 0, loaded: 0 } satisfies DecodedCoverageSource);
      existing[field] = units;
      byId.set(id, existing);
    }
  };
  add(decodeCoveragePosting(record.postings.startup, paths.length), "startup");
  add(decodeCoveragePosting(record.postings.postLoad, paths.length), "postLoad");
  add(decodeCoveragePosting(record.postings.loaded, paths.length), "loaded");
  return [...byId.values()].sort((left, right) => comparePaths(left.path, right.path));
}

export function expandShardEnvelope(
  metadata: CoverageShardMetadata,
  envelope: CoverageShardEnvelope,
): CoverageAttemptRecord {
  const { postings: _postings, ...record } = envelope.record;
  return {
    ...record,
    sources: encodeCoverageSources(decodeCompactRecordSources(metadata.paths, envelope.record)),
  };
}

export class SourceIndexError extends Error {
  readonly code: string;

  constructor(code: string) {
    super(`source index ${code}`);
    this.name = "SourceIndexError";
    this.code = code;
  }
}

const REASON_SET = new Set<string>(COVERAGE_REASONS);
const STATUS_SET = new Set<string>([
  "passed",
  "failed",
  "timedOut",
  "skipped",
  "interrupted",
  "unknown",
]);
const isInt = (value: unknown, min = 0, max = Number.MAX_SAFE_INTEGER): value is number =>
  typeof value === "number" && Number.isInteger(value) && value >= min && value <= max;
const isHex64 = (value: unknown): value is string =>
  typeof value === "string" && /^[a-f0-9]{64}$/.test(value);
const isShortString = (value: unknown, max = 512): value is string =>
  typeof value === "string" &&
  value.length > 0 &&
  value.length <= max &&
  !/[\u0000-\u001f]/.test(value);

function sortedUniqueReasons(value: unknown): CoverageReason[] {
  if (!Array.isArray(value) || value.length > COVERAGE_REASONS.length) {
    throw new SourceIndexError("invalid-reasons");
  }
  const reasons: CoverageReason[] = [];
  for (const item of value) {
    if (typeof item !== "string" || !REASON_SET.has(item))
      throw new SourceIndexError("invalid-reason");
    if (reasons.at(-1) === item) throw new SourceIndexError("duplicate-reason");
    if (reasons.length && item < reasons.at(-1)!) throw new SourceIndexError("unsorted-reasons");
    reasons.push(item as CoverageReason);
  }
  return reasons;
}

export function normalizeSourceReasons(values: Iterable<CoverageReason>): CoverageReason[] {
  return [...new Set(values)].sort() as CoverageReason[];
}

function validBuild(value: unknown): value is BuildIdentity {
  if (!value || typeof value !== "object") return false;
  const build = value as Record<string, unknown>;
  return (
    Object.keys(build).sort().join(",") === "digest,lookupBytes,repository,revision" &&
    isShortString(build.repository) &&
    isShortString(build.revision) &&
    (build.digest === null || isHex64(build.digest)) &&
    (build.lookupBytes === null || isInt(build.lookupBytes, 0, 64 * 1024 * 1024))
  );
}

function validProducer(value: unknown): value is CoverageProducer {
  if (!value || typeof value !== "object") return false;
  const producer = value as Record<string, unknown>;
  return (
    Object.keys(producer).sort().join(",") === "attempt,cohort,partition,shard" &&
    isShortString(producer.cohort, 32) &&
    isInt(producer.shard, 1, 100_000) &&
    isInt(producer.partition, 1, 1000) &&
    isInt(producer.attempt, 1, 1_000_000)
  );
}

function validCounts(value: unknown): value is CoverageCounts {
  if (!value || typeof value !== "object") return false;
  const counts = value as Record<string, unknown>;
  if (
    Object.keys(counts).sort().join(",") !==
    "activity,evaluation,excluded,mapped,pages,total,unmapped"
  ) {
    return false;
  }
  const fields = Object.values(counts);
  if (!fields.every((field) => isInt(field, 0, Number.MAX_SAFE_INTEGER))) return false;
  const executesAnything =
    counts.total !== 0 ||
    counts.mapped !== 0 ||
    counts.unmapped !== 0 ||
    counts.excluded !== 0 ||
    counts.evaluation !== 0 ||
    counts.activity !== 0;
  return (
    !(counts.pages === 0 && executesAnything) &&
    (counts.mapped as number) + (counts.unmapped as number) + (counts.excluded as number) ===
      counts.total &&
    (counts.evaluation as number) + (counts.activity as number) === counts.mapped
  );
}

function validDeclaredFile(value: unknown): boolean {
  if (value === null) return true;
  if (typeof value !== "string" || value.length > 512) return false;
  return !value.startsWith("/") && !value.includes("..") && !value.includes("\\");
}

function validStatus(value: unknown): boolean {
  return typeof value === "string" && STATUS_SET.has(value);
}

function validRecordIdentity(record: Record<string, unknown>): boolean {
  return (
    record.version === 1 &&
    isShortString(record.project, 128) &&
    isShortString(record.testId, 512) &&
    isInt(record.repeat, 0, 10_000) &&
    isInt(record.retry, 0, 10_000) &&
    validDeclaredFile(record.declaredFile)
  );
}

function validRecordHeader(record: Record<string, unknown>): boolean {
  if (
    Object.keys(record).sort().join(",") !==
    "collectionMs,complete,counts,declaredFile,expectedStatus,profilerMs,project,reasons,repeat,retry,sources,status,testId,version"
  ) {
    return false;
  }
  if (!validRecordIdentity(record)) return false;
  return (
    validStatus(record.status) &&
    (record.expectedStatus === null || validStatus(record.expectedStatus)) &&
    typeof record.complete === "boolean" &&
    isInt(record.collectionMs, 0, 86_400_000) &&
    isInt(record.profilerMs, 0, 86_400_000) &&
    validCounts(record.counts) &&
    Array.isArray(record.sources) &&
    record.sources.length <= 50_000
  );
}

function isSafeRelativeSourceForRecord(value: string): boolean {
  return !/[\u0000-\u001f\u007f\\]/.test(value);
}

function validRecordSourceCounts(startup: unknown, postLoad: unknown, loaded: unknown): boolean {
  if (!isInt(startup, 0, Number.MAX_SAFE_INTEGER)) return false;
  if (!isInt(postLoad, 0, Number.MAX_SAFE_INTEGER)) return false;
  if (!isInt(loaded, 1, Number.MAX_SAFE_INTEGER)) return false;
  return startup + postLoad <= Number.MAX_SAFE_INTEGER;
}

function validRecordSource(rawSource: unknown, previous: string): string | null {
  if (!Array.isArray(rawSource) || rawSource.length !== 5) return null;
  const [prefixLength, suffix, startup, postLoad, loaded] = rawSource;
  if (
    !isInt(prefixLength, 0, previous.length) ||
    typeof suffix !== "string" ||
    !suffix ||
    !isSafeRelativeSourceForRecord(suffix) ||
    !validRecordSourceCounts(startup, postLoad, loaded)
  ) {
    return null;
  }
  const sourcePath = previous.slice(0, prefixLength) + suffix;
  if (!isSafeSourcePath(sourcePath) || sourcePath <= previous) return null;
  return sourcePath;
}

function validRecord(value: unknown): value is CoverageAttemptRecord {
  if (!value || typeof value !== "object") return false;
  const record = value as Record<string, unknown>;
  if (!validRecordHeader(record)) return false;
  if (!Array.isArray(record.sources)) return false;
  if ((record.counts as CoverageCounts).pages === 0 && record.sources.length > 0) return false;
  try {
    sortedUniqueReasons(record.reasons);
  } catch {
    return false;
  }
  let previous = "";
  let executedUnits = 0;
  for (const rawSource of record.sources) {
    const current = validRecordSource(rawSource, previous);
    if (current === null) return false;
    previous = current;
    const source = rawSource as CoverageSource;
    executedUnits += source[2] + source[3];
    if (!Number.isSafeInteger(executedUnits)) return false;
  }
  return executedUnits === (record.counts as CoverageCounts).mapped;
}

function validEnvelope(value: unknown): value is CoverageEnvelope {
  if (!value || typeof value !== "object") return false;
  const envelope = value as Record<string, unknown>;
  return (
    Object.keys(envelope).sort().join(",") === "build,producer,record,version" &&
    envelope.version === 1 &&
    validProducer(envelope.producer) &&
    validBuild(envelope.build) &&
    validRecord(envelope.record)
  );
}

function encodeJson(value: unknown, maxBytes: number, code: string): string {
  let json: string;
  try {
    json = JSON.stringify(value);
  } catch {
    throw new SourceIndexError(code);
  }
  if (Buffer.byteLength(json, "utf8") > maxBytes) throw new SourceIndexError(code);
  return json;
}

export function parseCoverageEnvelope(
  raw: string | Buffer,
  maxBytes = MAX_ATTEMPT_BYTES,
): CoverageEnvelope {
  const bytes = Buffer.isBuffer(raw) ? raw : Buffer.from(raw, "utf8");
  if (bytes.length > maxBytes) throw new SourceIndexError("record-overflow");
  let parsed: unknown;
  try {
    parsed = JSON.parse(bytes.toString("utf8"));
  } catch {
    throw new SourceIndexError("invalid-record");
  }
  if (!validEnvelope(parsed)) throw new SourceIndexError("invalid-record");
  return parsed;
}

let tempCounter = 0;

export function atomicWriteJson(filePath: string, json: string, mode = 0o600): void {
  const directory = path.dirname(filePath);
  fs.mkdirSync(directory, { recursive: true, mode: 0o700 });
  const temporary = path.join(
    directory,
    `.${path.basename(filePath)}.${process.pid}.${tempCounter++}.tmp`,
  );
  try {
    fs.writeFileSync(temporary, json, { encoding: "utf8", mode });
    fs.renameSync(temporary, filePath);
  } catch (error) {
    fs.rmSync(temporary, { force: true });
    throw error;
  }
}

export function coverageRecordFileName(key: {
  producer: Pick<CoverageProducer, "cohort" | "shard" | "partition" | "attempt">;
  project: string;
  testId: string;
  repeat: number;
  retry: number;
}): string {
  const hash = createHash("sha256").update(JSON.stringify(key)).digest("hex").slice(0, 40);
  return `attempt-${hash}.json`;
}

function fallbackOverflowEnvelope(envelope: CoverageEnvelope): CoverageEnvelope {
  const record = envelope.record;
  return {
    ...envelope,
    record: {
      ...record,
      complete: false,
      reasons: normalizeSourceReasons([...record.reasons, "record-overflow"]),
      counts: {
        mapped: 0,
        unmapped: 0,
        excluded: 0,
        total: 0,
        evaluation: 0,
        activity: 0,
        pages: record.counts.pages,
      },
      sources: [],
    },
  };
}

export function writeCoverageEnvelope(directory: string, envelope: CoverageEnvelope): void {
  const key = {
    producer: envelope.producer,
    ...envelope.record,
  };
  let current = envelope;
  let json: string;
  try {
    json = encodeJson(current, MAX_ATTEMPT_BYTES, "record-overflow");
  } catch {
    current = fallbackOverflowEnvelope(current);
    json = encodeJson(current, MAX_ATTEMPT_BYTES, "record-overflow");
  }
  const fileName = coverageRecordFileName(key);
  atomicWriteJson(path.join(directory, fileName), json);
}

function validCompactPostingFields(value: unknown): value is CoverageShardPosting {
  if (!value || typeof value !== "object") return false;
  const posting = value as Record<string, unknown>;
  return (
    Object.keys(posting).sort().join(",") === "loaded,postLoad,startup" &&
    typeof posting.startup === "string" &&
    typeof posting.postLoad === "string" &&
    typeof posting.loaded === "string"
  );
}

function validCompactRecordHeader(record: Record<string, unknown>): boolean {
  if (
    Object.keys(record).sort().join(",") !==
    "collectionMs,complete,counts,declaredFile,expectedStatus,postings,profilerMs,project,reasons,repeat,retry,status,testId,version"
  ) {
    return false;
  }
  return (
    validRecordIdentity(record) &&
    validStatus(record.status) &&
    (record.expectedStatus === null || validStatus(record.expectedStatus)) &&
    typeof record.complete === "boolean" &&
    isInt(record.collectionMs, 0, 86_400_000) &&
    isInt(record.profilerMs, 0, 86_400_000) &&
    validCounts(record.counts) &&
    validCompactPostingFields(record.postings)
  );
}

function validCompactPostings(
  postings: CoverageShardPosting,
  pathCount: number,
  mapped: number,
): boolean {
  const startup = decodeCoveragePosting(postings.startup, pathCount);
  const postLoad = decodeCoveragePosting(postings.postLoad, pathCount);
  const loaded = decodeCoveragePosting(postings.loaded, pathCount);
  const loadedIds = new Set(loaded.map(([id]) => id));
  let executedUnits = 0;
  for (const [id, units] of startup) {
    if (!loadedIds.has(id)) return false;
    executedUnits += units;
  }
  for (const [id, units] of postLoad) {
    if (!loadedIds.has(id)) return false;
    executedUnits += units;
  }
  return executedUnits === mapped;
}

function validCompactRecord(value: unknown, pathCount: number): value is CompactCoverageRecord {
  if (!value || typeof value !== "object") return false;
  const record = value as Record<string, unknown>;
  if (!validCompactRecordHeader(record)) return false;
  try {
    sortedUniqueReasons(record.reasons);
    const postings = record.postings as CoverageShardPosting;
    if (
      (record.counts as CoverageCounts).pages === 0 &&
      (postings.startup !== "" || postings.postLoad !== "" || postings.loaded !== "")
    ) {
      return false;
    }
    return validCompactPostings(postings, pathCount, (record.counts as CoverageCounts).mapped);
  } catch {
    return false;
  }
}

function validShardEnvelope(value: unknown, pathCount: number): value is CoverageShardEnvelope {
  if (!value || typeof value !== "object") return false;
  const envelope = value as Record<string, unknown>;
  return (
    Object.keys(envelope).sort().join(",") === "build,producer,record,version" &&
    envelope.version === 1 &&
    validProducer(envelope.producer) &&
    validBuild(envelope.build) &&
    validCompactRecord(envelope.record, pathCount)
  );
}

function validShardPaths(value: unknown): value is string[] {
  if (!Array.isArray(value) || value.length > 200_000) return false;
  let previous = "";
  for (const item of value) {
    if (typeof item !== "string" || !isSafeSourcePath(item) || item <= previous) return false;
    previous = item;
  }
  return true;
}

function validShardPartition(value: unknown): value is CoverageShardPartition {
  if (!value || typeof value !== "object") return false;
  const part = value as Record<string, unknown>;
  return (
    Object.keys(part).sort().join(",") === "attempt,blobDigest,partition,records" &&
    isInt(part.partition, 1, 1000) &&
    isInt(part.attempt, 1, 1_000_000) &&
    isInt(part.records, 0, 50_000) &&
    (part.blobDigest === null || isHex64(part.blobDigest))
  );
}

function validShardMetadataHeader(data: Record<string, unknown>): boolean {
  const keys = Object.keys(data).sort().join(",");
  if (
    keys !==
    "attempt,build,cohort,collectionMs,complete,envelopes,partitions,paths,reasons,shard,shardCount,version"
  ) {
    return false;
  }
  return (
    data.version === COVERAGE_VERSION &&
    typeof data.cohort === "string" &&
    isInt(data.shard, 1, 100_000) &&
    isInt(data.shardCount, 1, 100_000) &&
    isInt(data.attempt, 1, 1_000_000) &&
    isInt(data.collectionMs, 0, 86_400_000) &&
    typeof data.complete === "boolean" &&
    validBuild(data.build) &&
    validShardPaths(data.paths) &&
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

export function parseCoverageShardMetadata(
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
  if (data.complete !== true || reasons.length > 0) {
    throw new SourceIndexError("untrusted-shard-metadata");
  }
  const paths = data.paths as string[];
  if (
    !(data.partitions as unknown[]).every(validShardPartition) ||
    !(data.envelopes as unknown[]).every((item) => validShardEnvelope(item, paths.length))
  ) {
    throw new SourceIndexError("invalid-shard-metadata");
  }
  return {
    version: COVERAGE_VERSION,
    cohort: data.cohort as string,
    shard: data.shard as number,
    shardCount: data.shardCount as number,
    attempt: data.attempt as number,
    build: data.build as BuildIdentity,
    complete: true,
    reasons: [],
    partitions: data.partitions as CoverageShardPartition[],
    paths,
    envelopes: data.envelopes as CoverageShardEnvelope[],
    collectionMs: data.collectionMs as number,
  };
}

function readPartitionEnvelopes(directory: string): {
  envelopes: CoverageEnvelope[];
  invalid: CoverageReason[];
} {
  if (!fs.existsSync(directory)) return { envelopes: [], invalid: [] };
  const envelopes: CoverageEnvelope[] = [];
  const invalid = new Set<CoverageReason>();
  for (const name of fs.readdirSync(directory).sort()) {
    if (!/^attempt-[a-f0-9]{40}\.json$/.test(name)) {
      invalid.add("invalid-record");
      continue;
    }
    const filePath = path.join(directory, name);
    const stat = fs.lstatSync(filePath);
    if (!stat.isFile() || stat.isSymbolicLink()) {
      invalid.add("invalid-record");
      continue;
    }
    if (stat.size > MAX_ATTEMPT_BYTES) {
      invalid.add("record-overflow");
      continue;
    }
    try {
      envelopes.push(parseCoverageEnvelope(fs.readFileSync(filePath)));
    } catch (error) {
      invalid.add(
        error instanceof SourceIndexError && error.code === "record-overflow"
          ? "record-overflow"
          : "invalid-record",
      );
    }
  }
  return { envelopes, invalid: [...invalid] };
}

function sortedEnvelopes(
  values: Array<{ record: { project: string; testId: string; repeat: number; retry: number } }>,
): typeof values {
  return values.sort(
    (left, right) =>
      left.record.project.localeCompare(right.record.project) ||
      left.record.testId.localeCompare(right.record.testId) ||
      left.record.repeat - right.record.repeat ||
      left.record.retry - right.record.retry,
  );
}

type ShardMetadataBase = Omit<
  CoverageShardMetadata,
  "complete" | "reasons" | "paths" | "envelopes"
>;

function unknownShardMetadata(
  base: ShardMetadataBase,
  reasons: CoverageReason[],
): CoverageShardMetadata {
  return {
    ...base,
    complete: false,
    reasons: normalizeSourceReasons(reasons),
    paths: [],
    envelopes: [],
  };
}

function compactShardEnvelope(
  envelope: CoverageEnvelope,
  pathIds: Map<string, number>,
): CoverageShardEnvelope {
  const { sources, ...record } = envelope.record;
  const startup: Array<[number, number]> = [];
  const postLoad: Array<[number, number]> = [];
  const loaded: Array<[number, number]> = [];
  for (const source of decodeCoverageSources(sources)) {
    const id = pathIds.get(source.path);
    if (id === undefined) throw new SourceIndexError("invalid-record");
    if (source.startup > 0) startup.push([id, source.startup]);
    if (source.postLoad > 0) postLoad.push([id, source.postLoad]);
    if (source.loaded > 0) loaded.push([id, source.loaded]);
  }
  return {
    version: 1,
    producer: envelope.producer,
    build: envelope.build,
    record: {
      ...record,
      postings: {
        startup: encodeCoveragePosting(startup),
        postLoad: encodeCoveragePosting(postLoad),
        loaded: encodeCoveragePosting(loaded),
      },
    },
  };
}

function shardEnvelopeKey(envelope: CoverageEnvelope): string {
  return JSON.stringify([
    envelope.record.project,
    envelope.record.testId,
    envelope.record.repeat,
    envelope.record.retry,
  ]);
}

function validPartitionEnvelope(
  envelope: CoverageEnvelope,
  options: {
    cohort: string;
    shard: number;
    partition: number;
    attempt: number;
  },
): boolean {
  return (
    envelope.producer.cohort === options.cohort &&
    envelope.producer.shard === options.shard &&
    envelope.producer.partition === options.partition &&
    envelope.producer.attempt === options.attempt
  );
}

function collectPartitionRecords(options: {
  cohort: string;
  shard: number;
  attempt: number;
  partitions: Array<{ partition: number; directory: string; blobDigest?: string | null }>;
}): {
  all: CoverageEnvelope[];
  partitions: CoverageShardPartition[];
  invalid: Set<CoverageReason>;
} {
  const all: CoverageEnvelope[] = [];
  const partitions: CoverageShardPartition[] = [];
  const invalid = new Set<CoverageReason>();
  const seen = new Set<string>();
  for (const part of options.partitions) {
    const result = readPartitionEnvelopes(part.directory);
    result.invalid.forEach((reason) => invalid.add(reason));
    let records = 0;
    for (const envelope of result.envelopes) {
      const matches = validPartitionEnvelope(envelope, {
        cohort: options.cohort,
        shard: options.shard,
        partition: part.partition,
        attempt: options.attempt,
      });
      const key = shardEnvelopeKey(envelope);
      if (!matches || seen.has(key)) {
        invalid.add("invalid-record");
        continue;
      }
      seen.add(key);
      all.push(envelope);
      records += 1;
    }
    let blobDigest: string | null = null;
    if (part.blobDigest === null) {
      invalid.add("invalid-record");
    } else if (part.blobDigest !== undefined) {
      if (isHex64(part.blobDigest)) blobDigest = part.blobDigest;
      else invalid.add("invalid-record");
    }
    partitions.push({ partition: part.partition, attempt: options.attempt, records, blobDigest });
  }
  return { all, partitions, invalid };
}

function consistentBuild(all: CoverageEnvelope[], fallback: BuildIdentity): boolean {
  const build = all[0]?.build ?? fallback;
  return all.every(
    (envelope) =>
      envelope.build.repository === build.repository &&
      envelope.build.revision === build.revision &&
      envelope.build.digest === build.digest &&
      envelope.build.lookupBytes === build.lookupBytes,
  );
}

function compactAllEnvelopes(all: CoverageEnvelope[]): {
  paths: string[];
  envelopes: CoverageShardEnvelope[];
} {
  const pathSet = new Set<string>();
  for (const envelope of all) {
    for (const source of decodeCoverageSources(envelope.record.sources)) pathSet.add(source.path);
  }
  const paths = [...pathSet].sort(comparePaths);
  if (paths.length > 200_000) throw new SourceIndexError("shard-overflow");
  const pathIds = new Map(paths.map((sourcePath, index) => [sourcePath, index]));
  return {
    paths,
    envelopes: sortedEnvelopes(all.map((envelope) => compactShardEnvelope(envelope, pathIds))),
  };
}

export function compactCoverageMetadata(options: {
  cohort: string;
  shard: number;
  shardCount: number;
  partitions: Array<{ partition: number; directory: string; blobDigest?: string | null }>;
  attempt: number;
  build: BuildIdentity;
  collectionMs: number;
  lookupBytes?: number | null;
}): CoverageShardMetadata {
  const collected = collectPartitionRecords(options);
  if (!consistentBuild(collected.all, options.build)) {
    collected.invalid.add("invalid-record");
  }
  const base: ShardMetadataBase = {
    version: COVERAGE_VERSION,
    cohort: options.cohort,
    shard: options.shard,
    shardCount: options.shardCount,
    attempt: options.attempt,
    build: collected.all[0]?.build ?? options.build,
    partitions: collected.partitions,
    collectionMs: options.collectionMs,
  };
  if (collected.invalid.size > 0) {
    return unknownShardMetadata(base, [...collected.invalid]);
  }
  try {
    const compacted = compactAllEnvelopes(collected.all);
    const metadata: CoverageShardMetadata = {
      ...base,
      complete: true,
      reasons: [],
      paths: compacted.paths,
      envelopes: compacted.envelopes,
    };
    if (Buffer.byteLength(JSON.stringify(metadata), "utf8") > MAX_SHARD_BYTES) {
      return unknownShardMetadata(base, ["shard-overflow"]);
    }
    return metadata;
  } catch (error) {
    if (error instanceof SourceIndexError && error.code === "shard-overflow") {
      return unknownShardMetadata(base, ["shard-overflow"]);
    }
    throw error;
  }
}

export function compactCoverageDirectory(options: {
  cohort: string;
  shard: number;
  shardCount: number;
  partitions: Array<{ partition: number; directory: string; blobDigest?: string | null }>;
  attempt: number;
  build: BuildIdentity;
  collectionMs: number;
}): { metadata: CoverageShardMetadata; json: string; bytes: number } {
  let metadata = compactCoverageMetadata(options);
  let json = JSON.stringify(metadata);
  if (Buffer.byteLength(json, "utf8") > MAX_SHARD_BYTES) {
    metadata = unknownShardMetadata(
      {
        version: COVERAGE_VERSION,
        cohort: options.cohort,
        shard: options.shard,
        shardCount: options.shardCount,
        attempt: options.attempt,
        build: metadata.build,
        partitions: metadata.partitions.map((part) => ({ ...part, records: 0 })),
        collectionMs: options.collectionMs,
      },
      ["shard-overflow"],
    );
    json = JSON.stringify(metadata);
  }
  return { metadata, json, bytes: Buffer.byteLength(json, "utf8") };
}
