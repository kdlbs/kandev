import { execFileSync } from "node:child_process";
import { createHash } from "node:crypto";
import fs from "node:fs";
import path from "node:path";
import { TraceMap, decodedMappings } from "@jridgewell/trace-mapping";

export const LOOKUP_VERSION = 1 as const;
export const MAX_LOOKUP_BYTES = 64 * 1024 * 1024;
export const MAX_ATTEMPT_BYTES = 256 * 1024;
export const MAX_SHARD_BYTES = 8 * 1024 * 1024;
export const MAX_INDEX_BYTES = 16 * 1024 * 1024;
const MAX_PATH_LENGTH = 512;
const MAX_PATHS = 200_000;
const MAX_SOURCES = 200_000;
const MAX_SEGMENTS = 2_000_000;
const EXCLUDED_IDS = {
  vendor: -1,
  virtual: -2,
  generated: -3,
  rejected: -4,
} as const;

export type SourceMapErrorCode =
  | "lookup-invalid"
  | "lookup-too-large"
  | "lookup-digest-mismatch"
  | "lookup-asset-missing"
  | "lookup-asset-mismatch"
  | "lookup-map-present"
  | "lookup-reference-present"
  | "map-missing"
  | "map-invalid"
  | "offset-invalid"
  | "offset-ambiguous";

export class SourceMapError extends Error {
  readonly code: SourceMapErrorCode;

  constructor(code: SourceMapErrorCode) {
    super(`source map ${code}`);
    this.name = "SourceMapError";
    this.code = code;
  }
}

export type LookupSegment = [generatedStart: number, generatedEnd: number, sourceId: number];
export type LookupAsset = {
  path: string;
  sha256: string;
  bytes: number;
  length: number;
  segments: LookupSegment[];
};
export type SourceMapLookup = {
  version: typeof LOOKUP_VERSION;
  source: { repository: string; revision: string };
  producer: { runId: string; runAttempt: number; job: string };
  paths: string[];
  assets: LookupAsset[];
};
export type SourcePathKind = "source" | "vendor" | "virtual" | "generated" | "rejected";
export type SourcePathResolver = {
  repoRoot: string;
  isTracked: (repoRelativePath: string) => boolean;
  classify: (
    rawSource: string,
    mapDir: string,
    sourceRoot: string,
  ) => { kind: SourcePathKind; path?: string };
};

const ALLOWED_ROOTS = ["apps/web/", "apps/packages/"];

function hasInvalidPathEncoding(value: string): boolean {
  if (/[\u0000-\u001f\u007f]/.test(value)) return true;
  if (/[\ud800-\udbff](?![\udc00-\udfff])|(?:^|[^\ud800-\udbff])[\udc00-\udfff]/.test(value)) {
    return true;
  }
  return value.includes("\ufffd") || /%[0-9a-fA-F]{2}/.test(value);
}

function hasInvalidPathShape(value: string): boolean {
  if (value.startsWith("/") || /^[a-zA-Z]:/.test(value)) return true;
  if (/^[a-zA-Z][a-zA-Z0-9+.-]*:/.test(value) && !value.startsWith("virtual:")) return true;
  return value.includes("?") || value.includes("#") || value.includes("//");
}

function isSafeRelativeSource(value: string): boolean {
  if (!value || value.length > MAX_PATH_LENGTH * 8) return false;
  if (value.includes("\\") || value.includes("\0")) return false;
  if (hasInvalidPathEncoding(value) || hasInvalidPathShape(value)) return false;
  return true;
}

export function isSafeSourcePath(value: string): boolean {
  if (!isSafeRelativeSource(value)) return false;
  return !/(^|\/)(?:\.|\.\.)(?:\/|$)/.test(value);
}

function isVirtualSource(value: string): boolean {
  return (
    value.startsWith("\0") ||
    value.startsWith("\u0000") ||
    value.startsWith("virtual:") ||
    value.startsWith("vite/") ||
    value.startsWith("webpack/") ||
    value.startsWith("rolldown/") ||
    value.includes("commonjsHelpers") ||
    value.includes("@vite/client")
  );
}

function hasNodeModules(value: string): boolean {
  return value.split(/[\\/]/).includes("node_modules");
}

function isRegularNonSymlink(repoRoot: string, relativePath: string): boolean {
  const parts = relativePath.split("/");
  let current = repoRoot;
  for (const [index, part] of parts.entries()) {
    current = path.join(current, part);
    let stat: fs.Stats;
    try {
      stat = fs.lstatSync(current);
    } catch {
      return false;
    }
    if (stat.isSymbolicLink()) return false;
    const isLast = index === parts.length - 1;
    if (isLast ? !stat.isFile() : !stat.isDirectory()) return false;
  }
  return true;
}

function classifyAllowedRelative(
  repoRoot: string,
  isTracked: (relativePath: string) => boolean,
  relative: string,
): { kind: SourcePathKind; path?: string } {
  if (hasNodeModules(relative)) return { kind: "vendor" };
  if (!ALLOWED_ROOTS.some((root) => relative.startsWith(root))) {
    return { kind: /\.(?:m?js|json|css)$/.test(relative) ? "generated" : "rejected" };
  }
  if (!/\.(?:ts|tsx)$/.test(relative)) return { kind: "generated" };
  if (!isTracked(relative) || !isRegularNonSymlink(repoRoot, relative)) return { kind: "rejected" };
  return { kind: "source", path: relative };
}

function classifySourcePath(
  repoRoot: string,
  isTracked: (relativePath: string) => boolean,
  rawSource: string,
  mapDir: string,
  sourceRoot: string,
): { kind: SourcePathKind; path?: string } {
  if (isVirtualSource(rawSource) || isVirtualSource(sourceRoot)) return { kind: "virtual" };
  if (!isSafeRelativeSource(rawSource) || (sourceRoot && !isSafeRelativeSource(sourceRoot))) {
    return { kind: "rejected" };
  }
  if (hasNodeModules(rawSource) || hasNodeModules(sourceRoot)) return { kind: "vendor" };
  const combined = path.resolve(path.resolve(repoRoot, mapDir), sourceRoot || "", rawSource);
  const relative = path.relative(repoRoot, combined).split(path.sep).join("/");
  if (!relative || relative === ".." || relative.startsWith("../") || path.isAbsolute(relative)) {
    return { kind: "rejected" };
  }
  return classifyAllowedRelative(repoRoot, isTracked, relative);
}

export function createRepoSourcePathResolver(
  repoRootInput: string,
  trackedPaths?: ReadonlySet<string>,
): SourcePathResolver {
  const repoRoot = fs.realpathSync(path.resolve(repoRootInput));
  let tracked = trackedPaths;
  const getTracked = () => {
    if (tracked) return tracked;
    const output = execFileSync("git", ["ls-files", "-z", "--", "apps/web", "apps/packages"], {
      cwd: repoRoot,
      encoding: "utf8",
      maxBuffer: 64 * 1024 * 1024,
    });
    tracked = new Set(output.split("\0").filter(Boolean));
    return tracked;
  };
  return {
    repoRoot,
    isTracked: (relativePath) => getTracked().has(relativePath),
    classify: (rawSource, mapDir, sourceRoot) =>
      classifySourcePath(
        repoRoot,
        (relativePath) => getTracked().has(relativePath),
        rawSource,
        mapDir,
        sourceRoot,
      ),
  };
}

type RawSourceMap = {
  version?: unknown;
  sources?: unknown;
  sourceRoot?: unknown;
  mappings?: unknown;
  sourcesContent?: unknown;
};
type DecodedAsset = { asset: LookupAsset; paths: string[] };

function excludedSourceId(kind: SourcePathKind): number {
  if (kind === "source") return EXCLUDED_IDS.rejected;
  return EXCLUDED_IDS[kind];
}

function classifyMapSources(
  rawSources: unknown,
  sourceRoot: string,
  mapDir: string,
  resolver: SourcePathResolver,
): { paths: string[]; sourceIds: number[] } {
  if (!Array.isArray(rawSources) || rawSources.length > MAX_SOURCES) {
    throw new SourceMapError("map-invalid");
  }
  const paths: string[] = [];
  const sourceIds: number[] = [];
  const pathIds = new Map<string, number>();
  for (const raw of rawSources) {
    if (typeof raw !== "string") throw new SourceMapError("map-invalid");
    const classified = resolver.classify(raw, mapDir, sourceRoot);
    if (classified.kind !== "source" || !classified.path) {
      sourceIds.push(excludedSourceId(classified.kind));
      continue;
    }
    let id = pathIds.get(classified.path);
    if (id === undefined) {
      id = paths.length;
      paths.push(classified.path);
      pathIds.set(classified.path, id);
    }
    sourceIds.push(id);
  }
  return { paths, sourceIds };
}

function lineLayout(code: string): { starts: number[]; ends: number[] } {
  const starts = [0];
  const ends: number[] = [];
  for (let index = 0; index < code.length; index += 1) {
    if (code.charCodeAt(index) !== 10) continue;
    ends.push(index > 0 && code.charCodeAt(index - 1) === 13 ? index - 1 : index);
    starts.push(index + 1);
  }
  ends.push(code.endsWith("\r") ? code.length - 1 : code.length);
  return { starts, ends };
}

function parseMap(rawMap: unknown): RawSourceMap {
  try {
    const parsed = typeof rawMap === "string" ? (JSON.parse(rawMap) as unknown) : rawMap;
    if (!parsed || typeof parsed !== "object") throw new Error();
    const map = parsed as RawSourceMap;
    if (map.version !== 3 || typeof map.mappings !== "string") throw new Error();
    return map;
  } catch {
    throw new SourceMapError("map-invalid");
  }
}

function decodeTraceMap(map: RawSourceMap): TraceMap {
  try {
    return new TraceMap({
      version: 3,
      names: [],
      sources: Array.isArray(map.sources) ? (map.sources as string[]) : [],
      mappings: map.mappings as string,
    });
  } catch {
    throw new SourceMapError("map-invalid");
  }
}

function mappedSegmentRange(
  segment: ReturnType<typeof decodedMappings>[number][number],
  nextColumn: number,
  lineLength: number,
  sourceCount: number,
): { startColumn: number; endColumn: number; sourceIndex: number } | null {
  if (segment.length === 1) return null;
  const sourceIndex = segment[1];
  const startColumn = segment[0];
  if (
    !Number.isInteger(sourceIndex) ||
    sourceIndex < 0 ||
    sourceIndex >= sourceCount ||
    !Number.isInteger(startColumn) ||
    startColumn < 0
  ) {
    throw new SourceMapError("map-invalid");
  }
  const endColumn = Math.min(nextColumn, lineLength);
  if (startColumn >= lineLength || endColumn <= startColumn) return null;
  return { startColumn, endColumn, sourceIndex };
}

function appendLookupSegment(
  segments: LookupSegment[],
  start: number,
  end: number,
  sourceId: number,
): void {
  const previous = segments.at(-1);
  if (previous && previous[1] === start && previous[2] === sourceId) previous[1] = end;
  else segments.push([start, end, sourceId]);
  if (segments.length > MAX_SEGMENTS) throw new SourceMapError("lookup-too-large");
}

function decodeSegments(
  code: string,
  lines: ReturnType<typeof decodedMappings>,
  sourceIds: number[],
): LookupSegment[] {
  const { starts, ends } = lineLayout(code);
  const segments: LookupSegment[] = [];
  for (const [lineIndex, lineSegments] of lines.entries()) {
    if (lineSegments.length === 0) continue;
    if (lineIndex >= starts.length) throw new SourceMapError("map-invalid");
    const lineStart = starts[lineIndex]!;
    const lineLength = ends[lineIndex]! - lineStart;
    for (const [index, segment] of lineSegments.entries()) {
      const nextColumn = lineSegments[index + 1]?.[0] ?? lineLength;
      const range = mappedSegmentRange(segment, nextColumn, lineLength, sourceIds.length);
      if (!range) continue;
      const start = lineStart + range.startColumn;
      const end = lineStart + range.endColumn;
      if (start < 0 || end > code.length || end <= start) throw new SourceMapError("map-invalid");
      appendLookupSegment(segments, start, end, sourceIds[range.sourceIndex]!);
    }
  }
  return segments;
}

function isVirtualModuleId(id: string): boolean {
  return (
    id.startsWith("\0") ||
    id.startsWith("vite/") ||
    id.startsWith("rolldown/") ||
    id.includes("commonjsHelpers") ||
    id.includes("@vite/client")
  );
}

export function isProvenGeneratedChunk(
  modules: Record<string, { renderedLength?: unknown } | undefined>,
): boolean {
  const entries = Object.entries(modules);
  if (entries.length === 0) return false;
  if (entries.every(([, module]) => module?.renderedLength === 0)) return true;
  return entries.every(([id]) => isVirtualModuleId(id));
}

function generatedAsset(assetPath: string, code: string): DecodedAsset {
  const bytes = Buffer.from(code, "utf8");
  return {
    paths: [],
    asset: {
      path: assetPath,
      sha256: createHash("sha256").update(bytes).digest("hex"),
      bytes: bytes.length,
      length: code.length,
      segments: code.length > 0 ? [[0, code.length, EXCLUDED_IDS.generated]] : [],
    },
  };
}

export function decodeSourceMapAsset(input: {
  assetPath: string;
  code: string;
  map?: unknown;
  generated?: boolean;
  mapDir: string;
  resolver: SourcePathResolver;
}): DecodedAsset {
  const { assetPath, code, mapDir, resolver } = input;
  if (input.generated === true) return generatedAsset(assetPath, code);
  if (input.map === null || input.map === undefined) throw new SourceMapError("map-missing");
  const map = parseMap(input.map);
  const sanitized: RawSourceMap = {
    version: 3,
    sources: map.sources,
    sourceRoot: map.sourceRoot,
    mappings: map.mappings,
  };
  const trace = decodeTraceMap(sanitized);
  const lines = decodedMappings(trace);
  const sourceRoot = typeof sanitized.sourceRoot === "string" ? sanitized.sourceRoot : "";
  const { paths, sourceIds } = classifyMapSources(sanitized.sources, sourceRoot, mapDir, resolver);
  const segments = decodeSegments(code, lines, sourceIds);
  const bytes = Buffer.from(code, "utf8");
  return {
    paths,
    asset: {
      path: assetPath,
      sha256: createHash("sha256").update(bytes).digest("hex"),
      bytes: bytes.length,
      length: code.length,
      segments,
    },
  };
}

function comparePaths(left: string, right: string): number {
  if (left < right) return -1;
  return left > right ? 1 : 0;
}

function remapSegment(
  segment: LookupSegment,
  paths: string[],
  pathIds: Map<string, number>,
): LookupSegment {
  const [start, end, sourceId] = segment;
  if (sourceId < 0) return [start, end, sourceId];
  return [start, end, pathIds.get(paths[sourceId]!)!];
}

export function buildSourceMapLookup(input: {
  source: SourceMapLookup["source"];
  producer: SourceMapLookup["producer"];
  assets: Array<{
    assetPath: string;
    code: string;
    map?: unknown;
    generated?: boolean;
    mapDir: string;
  }>;
  resolver: SourcePathResolver;
}): { lookup: SourceMapLookup; json: string; digest: string; bytes: number } {
  const decoded = input.assets.map((asset) =>
    decodeSourceMapAsset({ ...asset, resolver: input.resolver }),
  );
  const sortedPaths = [...new Set(decoded.flatMap((item) => item.paths))].sort();
  if (sortedPaths.length > MAX_PATHS) throw new SourceMapError("lookup-too-large");
  const pathIds = new Map(sortedPaths.map((sourcePath, index) => [sourcePath, index]));
  const assets = decoded
    .map(({ asset, paths }) => ({
      ...asset,
      segments: asset.segments.map((segment) => remapSegment(segment, paths, pathIds)),
    }))
    .sort((left, right) => comparePaths(left.path, right.path));
  const lookup: SourceMapLookup = {
    version: LOOKUP_VERSION,
    source: input.source,
    producer: input.producer,
    paths: sortedPaths,
    assets,
  };
  const { json, digest, bytes } = encodeLookup(lookup);
  validateLookup(lookup);
  return { lookup, json, digest, bytes };
}

export function encodeLookup(lookup: SourceMapLookup): {
  json: string;
  digest: string;
  bytes: number;
} {
  let json: string;
  try {
    json = JSON.stringify(lookup);
  } catch {
    throw new SourceMapError("lookup-invalid");
  }
  const bytes = Buffer.byteLength(json, "utf8");
  if (bytes > MAX_LOOKUP_BYTES) throw new SourceMapError("lookup-too-large");
  const digest = createHash("sha256").update(json, "utf8").digest("hex");
  return { json, digest, bytes };
}

function isSafeAssetPath(value: unknown): value is string {
  return (
    typeof value === "string" &&
    value.length > 0 &&
    value.length <= MAX_PATH_LENGTH &&
    !value.startsWith("/") &&
    !value.includes("\\") &&
    !value.split("/").some((part) => !part || part === "." || part === "..")
  );
}

function validLookupHeader(lookup: SourceMapLookup): boolean {
  return (
    Boolean(lookup) &&
    lookup.version === LOOKUP_VERSION &&
    Boolean(lookup.source) &&
    typeof lookup.source.repository === "string" &&
    typeof lookup.source.revision === "string" &&
    Boolean(lookup.producer) &&
    typeof lookup.producer.runId === "string" &&
    Number.isInteger(lookup.producer.runAttempt) &&
    lookup.producer.runAttempt >= 1 &&
    typeof lookup.producer.job === "string" &&
    Array.isArray(lookup.paths) &&
    Array.isArray(lookup.assets) &&
    lookup.paths.length <= MAX_PATHS
  );
}

function validSourcePathEntry(sourcePath: unknown, previous: string): previous is string {
  return (
    typeof sourcePath === "string" &&
    isSafeSourcePath(sourcePath) &&
    sourcePath > previous &&
    ALLOWED_ROOTS.some((root) => sourcePath.startsWith(root)) &&
    /\.(?:ts|tsx)$/.test(sourcePath)
  );
}

function validAssetHeader(asset: LookupAsset, previous: string): boolean {
  return (
    Boolean(asset) &&
    isSafeAssetPath(asset.path) &&
    asset.path > previous &&
    typeof asset.sha256 === "string" &&
    /^[a-f0-9]{64}$/.test(asset.sha256) &&
    Number.isInteger(asset.bytes) &&
    asset.bytes >= 0 &&
    Number.isInteger(asset.length) &&
    asset.length >= 0 &&
    Array.isArray(asset.segments) &&
    asset.segments.length <= MAX_SEGMENTS
  );
}

function validSegment(
  segment: unknown,
  previousEnd: number,
  pathCount: number,
  length: number,
): boolean {
  if (!Array.isArray(segment) || segment.length !== 3) return false;
  if (!segment.every((value) => Number.isInteger(value))) return false;
  return (
    segment[0]! >= previousEnd &&
    segment[1]! > segment[0]! &&
    segment[1]! <= length &&
    segment[2]! >= -4 &&
    segment[2]! < pathCount
  );
}

function validateLookup(lookup: SourceMapLookup): void {
  if (!validLookupHeader(lookup)) throw new SourceMapError("lookup-invalid");
  let previousPath = "";
  for (const sourcePath of lookup.paths) {
    if (!validSourcePathEntry(sourcePath, previousPath)) throw new SourceMapError("lookup-invalid");
    previousPath = sourcePath;
  }
  let previousAsset = "";
  for (const asset of lookup.assets) {
    if (!validAssetHeader(asset, previousAsset)) throw new SourceMapError("lookup-invalid");
    previousAsset = asset.path;
    let previousEnd = 0;
    for (const segment of asset.segments) {
      if (!validSegment(segment, previousEnd, lookup.paths.length, asset.length)) {
        throw new SourceMapError("lookup-invalid");
      }
      previousEnd = segment[1]!;
    }
  }
}

function exactKeys(value: object, expected: string): boolean {
  return Object.keys(value).sort().join(",") === expected;
}

function validLookupShape(lookup: SourceMapLookup): boolean {
  if (!lookup || typeof lookup !== "object") return false;
  if (!exactKeys(lookup, "assets,paths,producer,source,version")) return false;
  if (!exactKeys(lookup.source ?? {}, "repository,revision")) return false;
  if (!exactKeys(lookup.producer ?? {}, "job,runAttempt,runId")) return false;
  return lookup.assets.every(
    (asset) =>
      exactKeys(asset, "bytes,length,path,segments,sha256") &&
      asset.segments.every((segment) => segment.length === 3),
  );
}

export function parseLookup(raw: string | Buffer, maxBytes = MAX_LOOKUP_BYTES): SourceMapLookup {
  const bytes = Buffer.isBuffer(raw) ? raw.length : Buffer.byteLength(raw, "utf8");
  if (bytes > maxBytes) throw new SourceMapError("lookup-too-large");
  let parsed: unknown;
  try {
    parsed = JSON.parse(Buffer.isBuffer(raw) ? raw.toString("utf8") : raw);
  } catch {
    throw new SourceMapError("lookup-invalid");
  }
  const lookup = parsed as SourceMapLookup;
  if (!validLookupShape(lookup)) throw new SourceMapError("lookup-invalid");
  validateLookup(lookup);
  return lookup;
}

function hasSourceMapReference(code: string): boolean {
  return /\/\/[#@]\s*sourceMappingURL=|\/\*[#@]\s*sourceMappingURL=/.test(code);
}

function verifyAssetFile(root: string, asset: LookupAsset): void {
  const filePath = path.resolve(root, asset.path);
  if (!filePath.startsWith(`${root}${path.sep}`)) throw new SourceMapError("lookup-asset-missing");
  let bytes: Buffer;
  try {
    const stat = fs.lstatSync(filePath);
    if (!stat.isFile() || stat.isSymbolicLink()) throw new Error();
    bytes = fs.readFileSync(filePath);
  } catch {
    throw new SourceMapError("lookup-asset-missing");
  }
  const digest = createHash("sha256").update(bytes).digest("hex");
  if (bytes.length !== asset.bytes || digest !== asset.sha256) {
    throw new SourceMapError("lookup-asset-mismatch");
  }
  const code = bytes.toString("utf8");
  if (code.length !== asset.length) throw new SourceMapError("lookup-asset-mismatch");
  if (hasSourceMapReference(code)) throw new SourceMapError("lookup-reference-present");
}

function assertNoMapFiles(root: string): void {
  const pending = [root];
  while (pending.length) {
    const current = pending.pop()!;
    for (const entry of fs.readdirSync(current, { withFileTypes: true })) {
      const entryPath = path.join(current, entry.name);
      if (entry.isDirectory()) pending.push(entryPath);
      else if (entry.name.endsWith(".map")) throw new SourceMapError("lookup-map-present");
    }
  }
}

export function verifyLookupFiles(
  lookup: SourceMapLookup,
  distDir: string,
  expectedDigest?: string,
): void {
  const { digest } = encodeLookup(lookup);
  if (expectedDigest && digest !== expectedDigest)
    throw new SourceMapError("lookup-digest-mismatch");
  const root = path.resolve(distDir);
  for (const asset of lookup.assets) verifyAssetFile(root, asset);
  assertNoMapFiles(root);
}

export type ExecutedSpan = {
  start: number;
  end: number;
  phase: "startup" | "postLoad";
  kind: "evaluation" | "activity";
};
export type MappedCoverageCounts = {
  mapped: number;
  unmapped: number;
  excluded: number;
  total: number;
};
export type MappedSourceExecution = {
  path: string;
  startup: number;
  postLoad: number;
  evaluation: number;
  activity: number;
};
export type MappedCoverage = {
  counts: MappedCoverageCounts;
  sources: Map<string, MappedSourceExecution>;
};

function firstOverlappingSegment(segments: readonly LookupSegment[], offset: number): number {
  let low = 0;
  let high = segments.length;
  while (low < high) {
    const middle = (low + high) >> 1;
    if (segments[middle]![1] <= offset) low = middle + 1;
    else high = middle;
  }
  return low;
}

function validateExecutedSpans(asset: LookupAsset, spans: readonly ExecutedSpan[]): void {
  const phaseEnd = new Map<ExecutedSpan["phase"], number>();
  for (const span of spans) {
    const valid =
      Number.isInteger(span.start) &&
      Number.isInteger(span.end) &&
      span.start >= 0 &&
      span.end > span.start &&
      span.end <= asset.length;
    if (!valid) throw new SourceMapError("offset-invalid");
    const previous = phaseEnd.get(span.phase) ?? 0;
    if (span.start < previous) throw new SourceMapError("offset-ambiguous");
    phaseEnd.set(span.phase, span.end);
  }
}

function mapSpanAcrossSegments(
  lookup: SourceMapLookup,
  asset: LookupAsset,
  span: ExecutedSpan,
  coverage: MappedCoverage,
): void {
  let cursor = span.start;
  let segmentIndex = firstOverlappingSegment(asset.segments, cursor);
  const { counts, sources } = coverage;
  while (cursor < span.end) {
    while (segmentIndex < asset.segments.length && asset.segments[segmentIndex]![1] <= cursor) {
      segmentIndex += 1;
    }
    const segment = asset.segments[segmentIndex];
    if (!segment || segment[0] >= span.end) {
      counts.unmapped += span.end - cursor;
      counts.total += span.end - cursor;
      return;
    }
    if (cursor < segment[0]) {
      const gapEnd = Math.min(segment[0], span.end);
      counts.unmapped += gapEnd - cursor;
      counts.total += gapEnd - cursor;
      cursor = gapEnd;
      continue;
    }
    const end = Math.min(segment[1], span.end);
    const units = end - cursor;
    counts.total += units;
    if (segment[2] < 0) {
      counts.excluded += units;
    } else {
      counts.mapped += units;
      const sourcePath = lookup.paths[segment[2]]!;
      const entry =
        sources.get(sourcePath) ??
        ({
          path: sourcePath,
          startup: 0,
          postLoad: 0,
          evaluation: 0,
          activity: 0,
        } satisfies MappedSourceExecution);
      entry[span.phase] += units;
      entry[span.kind] += units;
      sources.set(sourcePath, entry);
    }
    cursor = end;
  }
}

export function mapExecutedSpans(
  lookup: SourceMapLookup,
  assetPath: string,
  spans: readonly ExecutedSpan[],
): MappedCoverage {
  const asset = lookup.assets.find((candidate) => candidate.path === assetPath);
  if (!asset) throw new SourceMapError("lookup-invalid");
  const sorted = [...spans].sort((left, right) => left.start - right.start || left.end - right.end);
  validateExecutedSpans(asset, sorted);
  const coverage: MappedCoverage = {
    counts: { mapped: 0, unmapped: 0, excluded: 0, total: 0 },
    sources: new Map(),
  };
  for (const span of sorted) mapSpanAcrossSegments(lookup, asset, span, coverage);
  return coverage;
}

export function loadedSourceUnits(
  lookup: SourceMapLookup,
  assets: readonly LookupAsset[],
): Map<string, number> {
  const loaded = new Map<string, number>();
  for (const asset of assets) {
    for (const segment of asset.segments) {
      if (segment[2] < 0) continue;
      const sourcePath = lookup.paths[segment[2]];
      if (!sourcePath) continue;
      loaded.set(sourcePath, (loaded.get(sourcePath) ?? 0) + (segment[1] - segment[0]));
    }
  }
  return loaded;
}
