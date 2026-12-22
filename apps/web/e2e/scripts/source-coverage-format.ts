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
export type CoverageShardMetadata = {
  version: 1;
  cohort: string;
  shard: number;
  shardCount: number;
  attempt: number;
  build: BuildIdentity;
  complete: boolean;
  reasons: CoverageReason[];
  partitions: Array<{ partition: number; attempt: number; records: number }>;
  envelopes: CoverageEnvelope[];
  collectionMs: number;
};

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
  return (
    fields.every((field) => isInt(field, 0, Number.MAX_SAFE_INTEGER)) &&
    (counts.mapped as number) + (counts.unmapped as number) + (counts.excluded as number) ===
      counts.total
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

function validRecordSource(rawSource: unknown, previous: string): string | null {
  if (!Array.isArray(rawSource) || rawSource.length !== 5) return null;
  const [prefixLength, suffix, startup, postLoad, loaded] = rawSource;
  if (
    !isInt(prefixLength, 0, previous.length) ||
    typeof suffix !== "string" ||
    !suffix ||
    !isSafeRelativeSourceForRecord(suffix)
  ) {
    return null;
  }
  for (const value of [startup, postLoad, loaded]) {
    if (!isInt(value, 0, Number.MAX_SAFE_INTEGER)) return null;
  }
  const sourcePath = previous.slice(0, prefixLength) + suffix;
  if (!isSafeSourcePath(sourcePath) || sourcePath <= previous) return null;
  return sourcePath;
}

function isSafeRelativeSourceForRecord(value: string): boolean {
  return !/[\u0000-\u001f\u007f\\]/.test(value);
}

function validRecord(value: unknown): value is CoverageAttemptRecord {
  if (!value || typeof value !== "object") return false;
  const record = value as Record<string, unknown>;
  if (!validRecordHeader(record)) return false;
  sortedUniqueReasons(record.reasons);
  let previous = "";
  for (const rawSource of record.sources as unknown[]) {
    const current = validRecordSource(rawSource, previous);
    if (current === null) return false;
    previous = current;
  }
  return true;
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

function sortedEnvelopes(values: CoverageEnvelope[]): CoverageEnvelope[] {
  return values.sort(
    (left, right) =>
      left.record.project.localeCompare(right.record.project) ||
      left.record.testId.localeCompare(right.record.testId) ||
      left.record.repeat - right.record.repeat ||
      left.record.retry - right.record.retry ||
      left.producer.partition - right.producer.partition,
  );
}

function readPartitionEnvelopes(directory: string): {
  envelopes: CoverageEnvelope[];
  invalid: CoverageReason[];
  bytes: number;
} {
  if (!fs.existsSync(directory)) return { envelopes: [], invalid: [], bytes: 0 };
  const envelopes: CoverageEnvelope[] = [];
  const invalid = new Set<CoverageReason>();
  let bytes = 0;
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
    bytes += stat.size;
    if (stat.size > MAX_ATTEMPT_BYTES || bytes > MAX_SHARD_BYTES) {
      invalid.add("shard-overflow");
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
  return { envelopes, invalid: [...invalid], bytes };
}

export function compactCoverageMetadata(options: {
  cohort: string;
  shard: number;
  shardCount: number;
  partitions: Array<{ partition: number; directory: string }>;
  attempt: number;
  build: BuildIdentity;
  collectionMs: number;
  lookupBytes?: number | null;
}): CoverageShardMetadata {
  const all: CoverageEnvelope[] = [];
  const partitions: CoverageShardMetadata["partitions"] = [];
  const invalid = new Set<CoverageReason>();
  const seen = new Set<string>();
  let totalBytes = 0;
  for (const part of options.partitions) {
    const result = readPartitionEnvelopes(part.directory);
    totalBytes += result.bytes;
    result.invalid.forEach((reason) => invalid.add(reason));
    let records = 0;
    for (const envelope of result.envelopes) {
      const { producer } = envelope;
      if (
        producer.cohort !== options.cohort ||
        producer.shard !== options.shard ||
        producer.partition !== part.partition ||
        producer.attempt !== options.attempt
      ) {
        invalid.add("invalid-record");
        continue;
      }
      const key = JSON.stringify([
        envelope.record.project,
        envelope.record.testId,
        envelope.record.repeat,
        envelope.record.retry,
      ]);
      if (seen.has(key)) {
        invalid.add("invalid-record");
        continue;
      }
      seen.add(key);
      all.push(envelope);
      records += 1;
    }
    partitions.push({
      partition: part.partition,
      attempt: options.attempt,
      records,
    });
  }
  const build = all[0]?.build ?? options.build;
  const consistent = all.every(
    (envelope) =>
      envelope.build.repository === build.repository &&
      envelope.build.revision === build.revision &&
      envelope.build.digest === build.digest &&
      envelope.build.lookupBytes === build.lookupBytes,
  );
  if (!consistent) invalid.add("invalid-record");
  const reasons = normalizeSourceReasons(invalid);
  const complete = reasons.length === 0 && totalBytes <= MAX_SHARD_BYTES;
  if (!complete) {
    const metadata: CoverageShardMetadata = {
      version: COVERAGE_VERSION,
      cohort: options.cohort,
      shard: options.shard,
      shardCount: options.shardCount,
      attempt: options.attempt,
      build,
      complete: false,
      reasons: normalizeSourceReasons([
        ...reasons,
        ...(totalBytes > MAX_SHARD_BYTES ? ["shard-overflow" as const] : []),
      ]),
      partitions,
      envelopes: [],
      collectionMs: options.collectionMs,
    };
    return metadata;
  }
  const metadata: CoverageShardMetadata = {
    version: COVERAGE_VERSION,
    cohort: options.cohort,
    shard: options.shard,
    shardCount: options.shardCount,
    attempt: options.attempt,
    build,
    complete: true,
    reasons: [],
    partitions,
    envelopes: sortedEnvelopes(all),
    collectionMs: options.collectionMs,
  };
  encodeJson(metadata, MAX_SHARD_BYTES, "shard-overflow");
  return metadata;
}

export function compactCoverageDirectory(options: {
  cohort: string;
  shard: number;
  shardCount: number;
  partitions: Array<{ partition: number; directory: string }>;
  attempt: number;
  build: BuildIdentity;
  collectionMs: number;
}): { metadata: CoverageShardMetadata; json: string; bytes: number } {
  let metadata = compactCoverageMetadata(options);
  let json = JSON.stringify(metadata);
  if (Buffer.byteLength(json, "utf8") > MAX_SHARD_BYTES) {
    metadata = { ...metadata, complete: false, reasons: ["shard-overflow"], envelopes: [] };
    metadata.partitions = metadata.partitions.map((part) => ({ ...part, records: 0 }));
    json = JSON.stringify(metadata);
  }
  return { metadata, json, bytes: Buffer.byteLength(json, "utf8") };
}
