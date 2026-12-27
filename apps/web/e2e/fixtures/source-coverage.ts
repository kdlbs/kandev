import { createHash } from "node:crypto";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import type { Browser, BrowserContext, Page, TestInfo } from "@playwright/test";
import {
  MAX_LOOKUP_BYTES,
  SourceMapError,
  loadedSourceUnits,
  mapExecutedSpans,
  parseLookup,
  verifyLookupFiles,
  type ExecutedSpan,
  type LookupAsset,
  type SourceMapErrorCode,
  type SourceMapLookup,
} from "../scripts/source-map";
import {
  COVERAGE_REASONS,
  COVERAGE_VERSION,
  encodeCoverageSources,
  normalizeSourceReasons,
  writeCoverageEnvelope,
  type BuildIdentity,
  type CoverageAttemptRecord,
  type CoverageCounts,
  type CoverageEnvelope,
  type CoverageProducer,
  type CoverageReason,
  type CoverageStatus,
} from "../scripts/source-coverage-format";

export type CoverageRange = { startOffset: number; endOffset: number; count: number };
export type CoverageFunction = { functionName?: string; ranges?: CoverageRange[] };
export type CoverageEntry = { scriptId?: string; url?: string; functions?: CoverageFunction[] };
export type CoverageInterval = { start: number; end: number };
export type CoverageSpan = { start: number; end: number; kind: "evaluation" | "activity" };

export type CoveragePageLike = {
  url(): string;
  on(event: "load" | "close" | "crash", listener: (...args: unknown[]) => void): void;
  off?(event: string, listener: (...args: unknown[]) => void): void;
};
export type CoverageSessionLike = {
  on(event: string, listener: (params: unknown) => void): void;
  off?(event: string, listener: (params: unknown) => void): void;
  send(method: string, params?: Record<string, unknown>): Promise<unknown>;
  detach?(): Promise<void>;
};

export type CoverageTimeouts = { setupMs: number; teardownMs: number };
const DEFAULT_TIMEOUTS: CoverageTimeouts = { setupMs: 5_000, teardownMs: 5_000 };

const MAP_REASON: Record<SourceMapErrorCode, CoverageReason> = {
  "lookup-invalid": "lookup-invalid",
  "lookup-too-large": "lookup-too-large",
  "lookup-digest-mismatch": "lookup-digest-mismatch",
  "lookup-asset-missing": "lookup-asset-missing",
  "lookup-asset-mismatch": "lookup-asset-mismatch",
  "lookup-map-present": "lookup-map-present",
  "lookup-reference-present": "lookup-reference-present",
  "map-missing": "lookup-missing",
  "map-invalid": "lookup-invalid",
  "offset-invalid": "offset-invalid",
  "offset-ambiguous": "offset-ambiguous",
};

function mergeIntervals(intervals: readonly CoverageInterval[]): CoverageInterval[] {
  const sorted = [...intervals].sort(
    (left, right) => left.start - right.start || left.end - right.end,
  );
  const merged: CoverageInterval[] = [];
  for (const interval of sorted) {
    const last = merged.at(-1);
    if (last && interval.start <= last.end) last.end = Math.max(last.end, interval.end);
    else merged.push({ ...interval });
  }
  return merged;
}

function subtractIntervals(
  intervals: readonly CoverageInterval[],
  removed: readonly CoverageInterval[],
): CoverageInterval[] {
  const result: CoverageInterval[] = [];
  let removeIndex = 0;
  for (const interval of intervals) {
    let cursor = interval.start;
    while (removeIndex < removed.length && removed[removeIndex]!.end <= cursor) removeIndex += 1;
    let index = removeIndex;
    while (index < removed.length && removed[index]!.start < interval.end) {
      const cut = removed[index]!;
      if (cut.start > cursor)
        result.push({ start: cursor, end: Math.min(cut.start, interval.end) });
      cursor = Math.max(cursor, cut.end);
      if (cursor >= interval.end) break;
      index += 1;
    }
    if (cursor < interval.end) result.push({ start: cursor, end: interval.end });
  }
  return result;
}

type CoverageRunRange = CoverageRange & { kind: "evaluation" | "activity" };

function validCoverageRange(range: CoverageRange, length: number): boolean {
  return (
    Boolean(range) &&
    Number.isInteger(range.startOffset) &&
    Number.isInteger(range.endOffset) &&
    Number.isInteger(range.count) &&
    range.startOffset >= 0 &&
    range.endOffset <= length &&
    range.endOffset > range.startOffset &&
    range.count >= 0
  );
}

function collectCoverageRanges(
  length: number,
  functions: readonly CoverageFunction[],
): CoverageRunRange[] | null {
  const ranges: CoverageRunRange[] = [];
  for (const fn of functions) {
    if (!fn || !Array.isArray(fn.ranges)) return null;
    const root =
      fn.functionName === "" &&
      fn.ranges[0]?.startOffset === 0 &&
      fn.ranges[0]?.endOffset === length;
    for (const range of fn.ranges) {
      if (!validCoverageRange(range, length)) return null;
      ranges.push({
        startOffset: range.startOffset,
        endOffset: range.endOffset,
        count: range.count,
        kind: root ? "evaluation" : "activity",
      });
    }
  }
  return ranges;
}

function chosenRange(
  rangeList: CoverageRunRange[],
  start: number,
  end: number,
): CoverageRunRange | null | "ambiguous" {
  const covering = rangeList.filter(
    (range) => range.startOffset <= start && range.endOffset >= end,
  );
  if (covering.length === 0) return null;
  const smallest = Math.min(...covering.map((range) => range.endOffset - range.startOffset));
  const innermost = covering.filter((range) => range.endOffset - range.startOffset === smallest);
  if (new Set(innermost.map((range) => range.count)).size > 1) return "ambiguous";
  return innermost[0]!;
}

export function executedSpansForFunctions(
  length: number,
  functions: readonly CoverageFunction[],
): { spans: CoverageSpan[]; error?: CoverageReason } {
  const ranges = collectCoverageRanges(length, functions);
  if (!ranges) return { spans: [], error: "offset-invalid" };
  const boundaries = [
    ...new Set([0, length, ...ranges.flatMap((range) => [range.startOffset, range.endOffset])]),
  ].sort((left, right) => left - right);
  const spans: CoverageSpan[] = [];
  for (let index = 0; index < boundaries.length - 1; index += 1) {
    const start = boundaries[index]!;
    const end = boundaries[index + 1]!;
    if (end <= start) continue;
    const chosen = chosenRange(ranges, start, end);
    if (chosen === "ambiguous") return { spans: [], error: "offset-ambiguous" };
    if (!chosen || chosen.count <= 0) continue;
    const previous = spans.at(-1);
    if (previous && previous.end === start && previous.kind === chosen.kind) previous.end = end;
    else spans.push({ start, end, kind: chosen.kind });
  }
  return { spans };
}
const ALL_REASONS = new Set<string>(COVERAGE_REASONS);

function errorReason(error: unknown, fallback: CoverageReason): CoverageReason {
  if (error instanceof SourceMapError) return MAP_REASON[error.code];
  if (error instanceof Error && ALL_REASONS.has(error.message))
    return error.message as CoverageReason;
  return fallback;
}

function withTimeout<T>(promise: Promise<T>, ms: number, message: CoverageReason): Promise<T> {
  return new Promise<T>((resolve, reject) => {
    const timer = setTimeout(() => reject(new Error(message)), Math.max(1, ms));
    timer.unref?.();
    promise.then(
      (value) => {
        clearTimeout(timer);
        resolve(value);
      },
      (error) => {
        clearTimeout(timer);
        reject(error);
      },
    );
  });
}

type AssetState = {
  startup: { evaluation: CoverageInterval[]; activity: CoverageInterval[] };
  postLoad: { evaluation: CoverageInterval[]; activity: CoverageInterval[] };
  loaded: boolean;
};

function emptyAssetState(): AssetState {
  return {
    startup: { evaluation: [], activity: [] },
    postLoad: { evaluation: [], activity: [] },
    loaded: false,
  };
}

type SourceAccumulator = { path: string; startup: number; postLoad: number; loaded: number };

export type AttemptMeta = {
  project: string;
  testId: string;
  repeat: number;
  retry: number;
  declaredFile: string | null;
};

export class CoverageAttemptState {
  readonly lookup: SourceMapLookup | null;
  readonly frontendOrigin: string;
  readonly build: BuildIdentity;
  readonly producer: CoverageProducer;
  readonly timeouts: CoverageTimeouts;
  readonly now: () => number;
  readonly startTime: number;
  private readonly reasons = new Set<CoverageReason>();
  private readonly assets = new Map<string, AssetState>();
  private readonly assetByPath = new Map<string, LookupAsset>();
  private pageCount = 0;
  private profilerMs = 0;
  private browserChecked = false;

  constructor(options: {
    lookup: SourceMapLookup | null;
    lookupReasons?: CoverageReason[];
    frontendOrigin: string;
    build: BuildIdentity;
    producer: CoverageProducer;
    timeouts?: Partial<CoverageTimeouts>;
    now?: () => number;
  }) {
    this.lookup = options.lookup;
    this.frontendOrigin = options.frontendOrigin;
    this.build = options.build;
    this.producer = options.producer;
    this.timeouts = { ...DEFAULT_TIMEOUTS, ...options.timeouts };
    this.now = options.now ?? Date.now;
    this.startTime = this.now();
    (options.lookupReasons ?? []).forEach((reason) => this.reasons.add(reason));
    for (const asset of options.lookup?.assets ?? []) this.assetByPath.set(asset.path, asset);
  }

  addReason(reason: CoverageReason): void {
    this.reasons.add(reason);
  }

  reasonsList(): CoverageReason[] {
    return normalizeSourceReasons(this.reasons);
  }

  addPageCount(): void {
    this.pageCount += 1;
  }

  addProfilerMs(ms: number): void {
    if (Number.isFinite(ms) && ms > 0) this.profilerMs += ms;
  }

  noteBrowser(browserName: string | undefined): boolean {
    this.browserChecked = true;
    if (browserName && browserName !== "chromium") {
      this.reasons.add("unsupported-browser");
      return false;
    }
    return true;
  }

  asset(pathName: string): LookupAsset | undefined {
    return this.assetByPath.get(pathName);
  }

  markLoaded(pathName: string): void {
    const state = this.assets.get(pathName) ?? emptyAssetState();
    state.loaded = true;
    this.assets.set(pathName, state);
  }

  addExecuted(
    pathName: string,
    phase: "startup" | "postLoad",
    spans: readonly CoverageSpan[],
  ): void {
    const state = this.assets.get(pathName) ?? emptyAssetState();
    for (const span of spans) {
      state[phase][span.kind].push({ start: span.start, end: span.end });
    }
    this.assets.set(pathName, state);
  }

  markBrowserCheckNeeded(): void {
    this.browserChecked = false;
  }

  isBrowserChecked(): boolean {
    return this.browserChecked;
  }

  finalize(
    meta: AttemptMeta,
    status: CoverageStatus,
    expectedStatus: CoverageStatus | null,
  ): CoverageAttemptRecord {
    const counts: CoverageCounts = {
      mapped: 0,
      unmapped: 0,
      excluded: 0,
      total: 0,
      evaluation: 0,
      activity: 0,
      pages: this.pageCount,
    };
    const sourceMap = new Map<string, SourceAccumulator>();
    const loadedPaths = new Set<string>();
    for (const [assetPath, state] of this.assets) {
      if (state.loaded) loadedPaths.add(assetPath);
      if (!this.lookup) continue;
      const spans: ExecutedSpan[] = [];
      for (const phase of ["startup", "postLoad"] as const) {
        const evaluation = mergeIntervals(state[phase].evaluation);
        const activity = subtractIntervals(mergeIntervals(state[phase].activity), evaluation);
        spans.push(
          ...evaluation.map((range) => ({ ...range, phase, kind: "evaluation" as const })),
        );
        spans.push(...activity.map((range) => ({ ...range, phase, kind: "activity" as const })));
      }
      if (spans.length === 0) continue;
      try {
        const mapped = mapExecutedSpans(this.lookup, assetPath, spans);
        counts.mapped += mapped.counts.mapped;
        counts.unmapped += mapped.counts.unmapped;
        counts.excluded += mapped.counts.excluded;
        counts.total += mapped.counts.total;
        for (const entry of mapped.sources.values()) {
          counts.evaluation += entry.evaluation;
          counts.activity += entry.activity;
          const existing =
            sourceMap.get(entry.path) ??
            ({ path: entry.path, startup: 0, postLoad: 0, loaded: 0 } satisfies SourceAccumulator);
          existing.startup += entry.startup;
          existing.postLoad += entry.postLoad;
          sourceMap.set(entry.path, existing);
        }
      } catch (error) {
        this.reasons.add(errorReason(error, "offset-invalid"));
      }
    }
    if (this.lookup && loadedPaths.size > 0) {
      const loadedAssets = [...loadedPaths]
        .map((assetPath) => this.assetByPath.get(assetPath))
        .filter((asset): asset is LookupAsset => Boolean(asset));
      for (const [sourcePath, units] of loadedSourceUnits(this.lookup, loadedAssets)) {
        const existing =
          sourceMap.get(sourcePath) ??
          ({ path: sourcePath, startup: 0, postLoad: 0, loaded: 0 } satisfies SourceAccumulator);
        existing.loaded += units;
        sourceMap.set(sourcePath, existing);
      }
    }
    const sources = encodeCoverageSources(
      [...sourceMap.values()]
        .filter((entry) => entry.loaded > 0 || entry.startup > 0 || entry.postLoad > 0)
        .sort((left, right) => {
          if (left.path < right.path) return -1;
          return left.path > right.path ? 1 : 0;
        }),
    );
    const reasons = this.reasonsList();
    return {
      version: COVERAGE_VERSION,
      ...meta,
      status,
      expectedStatus,
      complete: reasons.length === 0,
      reasons,
      counts,
      sources,
      collectionMs: Math.max(0, Math.round(this.now() - this.startTime)),
      profilerMs: Math.max(0, Math.round(this.profilerMs)),
    };
  }
}

type ScriptInfo = { assetPath: string; promise: Promise<boolean> };

export class PageCoverageRecorder {
  private readonly page: CoveragePageLike;
  private readonly session: CoverageSessionLike;
  private readonly attempt: CoverageAttemptState;
  private readonly pageIndex: number;
  private readonly listeners: Array<() => void> = [];
  private readonly scriptInfos = new Map<string, ScriptInfo>();
  private readonly pendingScripts = new Set<Promise<boolean>>();
  private queue: Promise<void> = Promise.resolve();
  private flushPromise?: Promise<void>;
  private armed = false;
  private failed = false;
  private closed = false;
  private crashed = false;
  private detached = false;
  private boundaryReached = false;
  private boundaryCaptured = false;
  private flushing = false;
  private setupMs = 0;

  constructor(options: {
    page: CoveragePageLike;
    session: CoverageSessionLike;
    attempt: CoverageAttemptState;
    pageIndex: number;
  }) {
    this.page = options.page;
    this.session = options.session;
    this.attempt = options.attempt;
    this.pageIndex = options.pageIndex;
    this.attempt.addPageCount();
  }

  private listen(
    target: {
      on(event: string, listener: (...args: unknown[]) => void): void;
      off?: (event: string, listener: (...args: unknown[]) => void) => void;
    },
    event: string,
    listener: (...args: unknown[]) => void,
  ): void {
    target.on(event, listener);
    this.listeners.push(() => target.off?.(event, listener));
  }

  private classifyUrl(rawUrl: unknown): {
    kind: "ignore" | "invalid" | "asset";
    assetPath?: string;
    reason?: CoverageReason;
  } {
    if (typeof rawUrl !== "string" || !rawUrl) return { kind: "ignore" };
    let parsed: URL;
    try {
      parsed = new URL(rawUrl);
    } catch {
      return { kind: "invalid", reason: "script-unknown" };
    }
    if (parsed.protocol !== "http:" && parsed.protocol !== "https:") return { kind: "ignore" };
    if (parsed.origin !== this.attempt.frontendOrigin) {
      return { kind: "invalid", reason: "script-origin-rejected" };
    }
    if (!/\.(?:js|mjs)$/.test(parsed.pathname)) return { kind: "ignore" };
    if (!this.attempt.lookup) return { kind: "ignore" };
    if (parsed.pathname.includes("..") || parsed.pathname.includes("%")) {
      return { kind: "invalid", reason: "script-unknown" };
    }
    const assetPath = parsed.pathname.replace(/^\/+/, "");
    if (!this.attempt.asset(assetPath)) return { kind: "invalid", reason: "script-unknown" };
    return { kind: "asset", assetPath };
  }

  private validateScript(scriptId: string, assetPath: string): Promise<boolean> {
    const asset = this.attempt.asset(assetPath);
    const promise = (async () => {
      if (!asset) return false;
      try {
        const response = (await this.session.send("Debugger.getScriptSource", {
          scriptId,
        })) as { scriptSource?: unknown };
        if (!response || typeof response.scriptSource !== "string") {
          this.attempt.addReason("script-source-unavailable");
          return false;
        }
        const bytes = Buffer.from(response.scriptSource, "utf8");
        const hash = createHash("sha256").update(bytes).digest("hex");
        if (
          hash !== asset.sha256 ||
          bytes.length !== asset.bytes ||
          response.scriptSource.length !== asset.length
        ) {
          this.attempt.addReason("script-bytes-mismatch");
          return false;
        }
        return true;
      } catch (error) {
        this.attempt.addReason(errorReason(error, "script-source-unavailable"));
        return false;
      }
    })();
    this.scriptInfos.set(scriptId, { assetPath, promise });
    this.pendingScripts.add(promise);
    void promise.finally(() => this.pendingScripts.delete(promise));
    return promise;
  }

  private handleScriptParsed(rawParams: unknown): void {
    if (!rawParams || typeof rawParams !== "object") return;
    const params = rawParams as { scriptId?: unknown; url?: unknown };
    if (typeof params.scriptId !== "string") return;
    const classified = this.classifyUrl(params.url);
    if (classified.kind === "invalid") {
      this.attempt.addReason(classified.reason ?? "script-unknown");
      return;
    }
    if (classified.kind === "asset" && classified.assetPath) {
      // Each scriptParsed event belongs to a new document. Revalidate its
      // bytes even when the URL or script ID was seen before a reload.
      void this.validateScript(params.scriptId, classified.assetPath);
    }
  }
  private handleFrameStartedLoading(): void {
    if (this.failed || this.flushPromise) return;
    this.enqueue("pre-navigation");
  }

  private handleLoad(): void {
    if (this.failed || this.boundaryCaptured) return;
    this.boundaryReached = true;
    this.boundaryCaptured = true;
    this.enqueue("load");
  }

  private handleClose(): void {
    this.closed = true;
    if (!this.flushing && !this.flushPromise) this.attempt.addReason("early-close");
  }

  private handleCrash(): void {
    this.crashed = true;
    this.attempt.addReason("page-crash");
  }

  private handleDetached(): void {
    this.detached = true;
    if (!this.flushing) this.attempt.addReason("target-lost");
  }

  async arm(): Promise<void> {
    if (this.armed || this.failed) return;
    const started = this.attempt.now();
    const work = (async () => {
      this.listen(this.page, "load", this.handleLoad.bind(this));
      this.listen(this.page, "close", this.handleClose.bind(this));
      this.listen(this.page, "crash", this.handleCrash.bind(this));
      this.listen(this.session, "Debugger.scriptParsed", this.handleScriptParsed.bind(this));
      this.listen(
        this.session,
        "Page.frameStartedLoading",
        this.handleFrameStartedLoading.bind(this),
      );
      this.listen(this.session, "Inspector.detached", this.handleDetached.bind(this));
      await this.session.send("Page.enable");
      await this.session.send("Debugger.enable");
      await this.session.send("Profiler.enable");
      await this.session.send("Profiler.startPreciseCoverage", { callCount: true, detailed: true });
    })();
    try {
      await withTimeout(work, this.attempt.timeouts.setupMs, "profiler-timeout");
      this.armed = true;
      if (this.page.url() && this.page.url() !== "about:blank") {
        this.attempt.addReason("late-page");
      }
    } catch (error) {
      this.failed = true;
      this.attempt.addReason(errorReason(error, "profiler-setup-failed"));
      this.cleanup();
      try {
        await withTimeout(this.detach(), this.attempt.timeouts.setupMs, "profiler-timeout");
      } catch {
        this.attempt.addReason("profiler-timeout");
      }
    } finally {
      this.setupMs = Math.max(0, this.attempt.now() - started);
      this.attempt.addProfilerMs(this.setupMs);
    }
  }

  private enqueue(trigger: "load" | "pre-navigation" | "teardown"): void {
    const phase = trigger !== "load" && this.boundaryReached ? "postLoad" : "startup";
    if (trigger === "teardown" && !this.boundaryReached)
      this.attempt.addReason("missing-load-boundary");
    this.queue = this.queue.then(async () => {
      if (this.failed) return;
      const snapshotStarted = this.attempt.now();
      try {
        const remaining = this.attempt.timeouts.teardownMs;
        const response = (await withTimeout(
          this.session.send("Profiler.takePreciseCoverage"),
          remaining,
          "profiler-timeout",
        )) as { result?: unknown };
        await this.processSnapshot(response, phase);
      } catch (error) {
        this.attempt.addReason(errorReason(error, "profiler-error"));
        if (error instanceof Error && error.message === "profiler-timeout") this.failed = true;
      } finally {
        this.attempt.addProfilerMs(this.attempt.now() - snapshotStarted);
      }
    });
  }

  private async processEntry(entry: CoverageEntry, phase: "startup" | "postLoad"): Promise<void> {
    const classified = this.classifyUrl(entry.url);
    if (classified.kind === "ignore") return;
    if (classified.kind === "invalid") {
      this.attempt.addReason(classified.reason ?? "script-unknown");
      return;
    }
    const assetPath = classified.assetPath!;
    const asset = this.attempt.asset(assetPath);
    if (!asset || typeof entry.scriptId !== "string") return;
    const existing = this.scriptInfos.get(entry.scriptId);
    const info =
      existing && existing.assetPath === assetPath
        ? existing.promise
        : this.validateScript(entry.scriptId, assetPath);
    if (!(await info)) return;
    this.attempt.markLoaded(assetPath);
    const functions = Array.isArray(entry.functions) ? entry.functions : null;
    if (!functions) {
      this.attempt.addReason("profiler-invalid");
      return;
    }
    const executed = executedSpansForFunctions(asset.length, functions);
    if (executed.error) {
      this.attempt.addReason(executed.error);
      return;
    }
    this.attempt.addExecuted(assetPath, phase, executed.spans);
  }

  private async processSnapshot(
    response: { result?: unknown } | undefined,
    phase: "startup" | "postLoad",
  ): Promise<void> {
    if (!response || !Array.isArray(response.result)) {
      this.attempt.addReason("profiler-invalid");
      return;
    }
    for (const rawEntry of response.result) {
      if (!rawEntry || typeof rawEntry !== "object") {
        this.attempt.addReason("profiler-invalid");
        continue;
      }
      await this.processEntry(rawEntry as CoverageEntry, phase);
    }
  }
  private cleanup(): void {
    for (const remove of this.listeners.splice(0)) {
      try {
        remove();
      } catch {
        // Listener removal during teardown must not alter test outcomes.
      }
    }
  }

  private async detach(): Promise<void> {
    if (this.detached) return;
    this.detached = true;
    try {
      if (this.session.detach) {
        await withTimeout(
          this.session.detach(),
          this.attempt.timeouts.teardownMs,
          "profiler-timeout",
        );
      }
    } catch (error) {
      if (error instanceof Error && error.message === "profiler-timeout") {
        this.attempt.addReason("profiler-timeout");
      }
      // Detaching a vanished target is already accounted for by lifecycle reasons.
    }
  }

  async flush(): Promise<void> {
    if (this.flushPromise) return this.flushPromise;
    this.flushPromise = this.doFlush();
    return this.flushPromise;
  }

  private async doFlush(): Promise<void> {
    if (!this.armed && this.failed) {
      this.cleanup();
      try {
        await withTimeout(this.detach(), this.attempt.timeouts.teardownMs, "profiler-timeout");
      } catch {
        this.attempt.addReason("profiler-timeout");
      }
      return;
    }
    if (!this.armed) return;
    this.flushing = true;
    if (this.closed) this.attempt.addReason("early-close");
    if (this.crashed) this.attempt.addReason("page-crash");
    if (this.detached) this.attempt.addReason("target-lost");
    this.enqueue("teardown");
    const deadlineAt = Date.now() + this.attempt.timeouts.teardownMs;
    const remaining = () => Math.max(1, deadlineAt - Date.now());
    try {
      await withTimeout(this.queue, remaining(), "profiler-timeout");
      await withTimeout(
        Promise.allSettled([...this.pendingScripts]).then(() => undefined),
        remaining(),
        "profiler-timeout",
      );
    } catch (error) {
      this.attempt.addReason(errorReason(error, "profiler-timeout"));
      this.failed = true;
    } finally {
      this.cleanup();
      if (!this.failed) {
        try {
          await withTimeout(
            this.session.send("Profiler.stopPreciseCoverage"),
            remaining(),
            "profiler-timeout",
          );
        } catch {
          this.attempt.addReason("profiler-timeout");
        }
      }
      try {
        await withTimeout(this.detach(), remaining(), "profiler-timeout");
      } catch {
        this.attempt.addReason("profiler-timeout");
      }
      this.flushing = false;
    }
  }
}

const REASON_CODES = new Set<CoverageReason>([
  "lookup-missing",
  "lookup-invalid",
  "lookup-too-large",
  "lookup-digest-mismatch",
  "lookup-revision-mismatch",
  "lookup-asset-missing",
  "lookup-asset-mismatch",
  "lookup-map-present",
  "lookup-reference-present",
]);

function parsePositiveInt(value: string | undefined, fallback: number): number {
  if (!value) return fallback;
  const parsed = Number(value);
  return Number.isInteger(parsed) && parsed > 0 && parsed <= 1_000_000 ? parsed : fallback;
}

function normalizeDeclaredFile(webRoot: string, file: string): string | null {
  const normalized = path.relative(path.join(webRoot, "e2e"), file).split(path.sep).join("/");
  if (
    !normalized ||
    normalized.startsWith("../") ||
    normalized.startsWith("/") ||
    normalized.includes("..")
  ) {
    return null;
  }
  return normalized.slice(0, 512);
}

const IMPORT_PATTERN = /(?:import|export)[^"']*?from\s*["'](\.[^"']+)["']/g;

function sourceFileUsesDirectBrowser(filePath: string, seen = new Set<string>()): boolean {
  const resolved = path.resolve(filePath);
  if (seen.has(resolved) || seen.size > 64) return false;
  if (/[\\/]e2e[\\/](?:fixtures|scripts)[\\/]/.test(resolved)) return false;
  seen.add(resolved);
  let content: string;
  try {
    const stat = fs.statSync(resolved);
    if (!stat.isFile() || stat.size > 2 * 1024 * 1024) return false;
    content = fs.readFileSync(resolved, "utf8");
  } catch {
    return false;
  }
  if (
    /\b(?:chromium|firefox|webkit)\s*\.\s*(?:launch|launchPersistentContext|connect)\s*\(/.test(
      content,
    ) ||
    /\.connectOverCDP\s*\(/.test(content)
  ) {
    return true;
  }
  for (const match of content.matchAll(IMPORT_PATTERN)) {
    const imported = match[1]!;
    const base = path.resolve(path.dirname(resolved), imported);
    const candidate = [base, `${base}.ts`, `${base}.tsx`, path.join(base, "index.ts")].find(
      (value) => {
        try {
          return fs.statSync(value).isFile();
        } catch {
          return false;
        }
      },
    );
    if (candidate && sourceFileUsesDirectBrowser(candidate, seen)) return true;
  }
  return false;
}

function resolveOutputDirectory(): string {
  if (process.env.E2E_SOURCE_SCRATCH) return process.env.E2E_SOURCE_SCRATCH;
  if (process.env.E2E_SOURCE_OUTPUT) {
    return path.join(path.resolve(process.env.E2E_SOURCE_OUTPUT), "attempts");
  }
  return path.join(os.tmpdir(), `kandev-source-coverage-${process.pid}`);
}

function lookupFailureReason(error: unknown): CoverageReason {
  if (error instanceof SourceMapError) return MAP_REASON[error.code];
  if (error instanceof Error && error.message.includes("ENOENT")) return "lookup-missing";
  return "lookup-invalid";
}

function loadLookup(
  webRoot: string,
  expectedDigest: string | undefined,
  expectedRevision: string | undefined,
): {
  lookup: SourceMapLookup | null;
  digest: string | null;
  lookupBytes: number | null;
  reasons: CoverageReason[];
} {
  const lookupPath = process.env.E2E_SOURCE_LOOKUP ?? path.join(webRoot, "source-map-lookup.json");
  try {
    const stat = fs.lstatSync(lookupPath);
    if (!stat.isFile() || stat.isSymbolicLink()) throw new SourceMapError("lookup-invalid");
    if (stat.size > MAX_LOOKUP_BYTES) throw new SourceMapError("lookup-too-large");
    const raw = fs.readFileSync(lookupPath);
    const lookup = parseLookup(raw);
    const lookupBytes = raw.length;
    verifyLookupFiles(lookup, path.join(webRoot, "dist"), expectedDigest);
    const digest = createHash("sha256").update(raw).digest("hex");
    const reasons: CoverageReason[] = [];
    if (expectedRevision && lookup.source.revision !== expectedRevision) {
      reasons.push("lookup-revision-mismatch");
    }
    return { lookup, digest, lookupBytes, reasons };
  } catch (error) {
    return { lookup: null, digest: null, lookupBytes: null, reasons: [lookupFailureReason(error)] };
  }
}

function resolveProducer(): CoverageProducer {
  return {
    cohort: process.env.E2E_SOURCE_COHORT ?? "local",
    shard: parsePositiveInt(process.env.E2E_SOURCE_SHARD, 1),
    partition: parsePositiveInt(process.env.E2E_SOURCE_PARTITION, 1),
    attempt: parsePositiveInt(
      process.env.E2E_SOURCE_ATTEMPT ?? process.env.KANDEV_E2E_SHARD_PRODUCER_ATTEMPT,
      1,
    ),
  };
}

async function flushRecorders(
  pageRecorders: Map<Page, Promise<PageCoverageRecorder | null>>,
): Promise<void> {
  for (const pending of [...pageRecorders.values()]) {
    const recorder = await pending.catch(() => null);
    await recorder?.flush();
  }
}

function auditBypassingSources(
  boundBrowser: Browser | null,
  trackedContexts: WeakSet<object>,
  webRoot: string,
  testFile: string,
): boolean {
  if (boundBrowser && boundBrowser.contexts().some((context) => !trackedContexts.has(context))) {
    return true;
  }
  const e2eRoot = path.join(webRoot, "e2e");
  const resolvedTest = path.resolve(testFile);
  return (
    resolvedTest.startsWith(`${e2eRoot}${path.sep}`) && sourceFileUsesDirectBrowser(resolvedTest)
  );
}

export const SOURCE_COVERAGE_TIMEOUT_MS = 20_000;

export async function withObservedPage(
  rawPage: { page: Page },
  sourceCoverage: SourceCoverageController,
  browser: Browser,
  use: (page: Page) => Promise<void>,
): Promise<void> {
  const page = rawPage.page;
  sourceCoverage.bindBrowser(browser);
  await sourceCoverage.armPage(page);
  try {
    await use(page);
  } finally {
    await sourceCoverage.flushContext(page.context());
  }
}

const activeSourceCoverageControllers = new Set<SourceCoverageController>();
const hookedBrowsers = new WeakSet<object>();
const originalBrowserNewContext = new WeakMap<object, Browser["newContext"]>();

function installBrowserHook(browser: Browser): void {
  if (hookedBrowsers.has(browser)) return;
  if (typeof browser.newContext !== "function") return;
  hookedBrowsers.add(browser);
  const original = browser.newContext.bind(browser);
  originalBrowserNewContext.set(browser, original);
  browser.newContext = (async (...args: Parameters<Browser["newContext"]>) => {
    const context = await original(...args);
    for (const controller of activeSourceCoverageControllers) {
      controller.bindBrowser(browser);
      controller.trackContext(context);
    }
    return context;
  }) as Browser["newContext"];
}

export function observeBrowserFixture(browser: Browser): void {
  installBrowserHook(browser);
  for (const controller of activeSourceCoverageControllers) controller.bindBrowser(browser);
}

export class SourceCoverageController {
  readonly enabled: boolean;
  readonly attempt: CoverageAttemptState | null;
  private readonly outputDirectory: string | null;
  private readonly webRoot: string;
  private readonly pageRecorders = new Map<Page, Promise<PageCoverageRecorder | null>>();
  private readonly trackedContexts = new WeakSet<object>();
  private readonly trackedPages = new WeakSet<object>();
  private readonly pendingPages = new Set<Promise<void>>();
  private boundBrowser: Browser | null = null;
  private nextPageIndex = 1;

  constructor(options: { backendFrontendUrl: string; webRoot?: string; testFile?: string }) {
    this.enabled = process.env.E2E_SOURCE_COVERAGE === "1";
    this.webRoot = options.webRoot ?? path.resolve(__dirname, "../..");
    this.outputDirectory = this.enabled ? resolveOutputDirectory() : null;
    if (!this.enabled) {
      this.attempt = null;
      return;
    }
    const expectedDigest = process.env.KANDEV_E2E_SOURCE_LOOKUP_DIGEST || undefined;
    const expectedRevision = process.env.KANDEV_E2E_SOURCE_REVISION || undefined;
    const loaded = loadLookup(this.webRoot, expectedDigest, expectedRevision);
    const build: BuildIdentity = {
      repository: process.env.GITHUB_REPOSITORY || "kdlbs/kandev",
      revision: loaded.lookup?.source.revision ?? process.env.KANDEV_E2E_SOURCE_REVISION ?? "local",
      digest: loaded.digest,
      lookupBytes: loaded.lookupBytes,
    };
    const parsedOrigin = new URL(options.backendFrontendUrl);
    this.attempt = new CoverageAttemptState({
      lookup: loaded.lookup,
      lookupReasons: loaded.reasons.filter((reason) => REASON_CODES.has(reason)),
      frontendOrigin: parsedOrigin.origin,
      build,
      producer: resolveProducer(),
    });
    activeSourceCoverageControllers.add(this);
  }
  bindBrowser(browser: Browser): void {
    this.boundBrowser = browser;
    if (!this.enabled || !this.attempt) return;
    installBrowserHook(browser);
    this.attempt.noteBrowser(browser.browserType().name());
  }

  trackContext(context: BrowserContext): void {
    if (!this.enabled || !this.attempt || this.trackedContexts.has(context)) return;
    this.trackedContexts.add(context);
    const navigator = context as unknown as {
      newPage: (...args: never[]) => Promise<Page>;
      close?: (options?: unknown) => Promise<void>;
    };
    const originalNewPage = navigator.newPage.bind(context);
    navigator.newPage = (async (...args: never[]) => {
      const page = await originalNewPage(...args);
      await this.armPage(page);
      return page;
    }) as typeof navigator.newPage;
    if (typeof navigator.close === "function") {
      const originalClose = navigator.close.bind(context);
      navigator.close = async (options?: unknown) => {
        try {
          await this.flushContext(context);
        } catch {
          // Context close must not be blocked by observation cleanup.
        }
        return originalClose(options);
      };
    }
    context.on("page", (page) => {
      if (this.trackedPages.has(page) || this.pageRecorders.has(page)) return;
      const pending = this.armPage(page).then(() => undefined);
      this.pendingPages.add(pending);
      void pending.finally(() => this.pendingPages.delete(pending));
    });
  }

  async createRawContext(
    browser: Browser,
    options?: Parameters<Browser["newContext"]>[0],
  ): Promise<BrowserContext> {
    if (!this.enabled || !this.attempt) return browser.newContext(options);
    installBrowserHook(browser);
    const original = originalBrowserNewContext.get(browser) ?? browser.newContext.bind(browser);
    return original(options as never);
  }

  async armPage(page: Page): Promise<void> {
    if (!this.enabled || !this.attempt) return;
    if (this.trackedPages.has(page) || this.pageRecorders.has(page)) {
      await this.pageRecorders.get(page);
      return;
    }
    const record = this.startPage(page);
    this.pageRecorders.set(page, record);
    await record;
  }

  private async startPage(page: Page): Promise<PageCoverageRecorder | null> {
    const attempt = this.attempt!;
    this.trackContext(page.context());
    this.trackedPages.add(page);
    const browserName = page.context().browser()?.browserType().name();
    if (!attempt.noteBrowser(browserName ?? "chromium")) {
      attempt.addPageCount();
      return null;
    }
    const pageClose = page as unknown as { close: (options?: unknown) => Promise<void> };
    const originalClose = pageClose.close.bind(page);
    pageClose.close = async (options?: unknown) => {
      await this.flushPage(page);
      return originalClose(options);
    };
    let session: CoverageSessionLike | null = null;
    try {
      session = (await withTimeout(
        page.context().newCDPSession(page),
        attempt.timeouts.setupMs,
        "profiler-timeout",
      )) as unknown as CoverageSessionLike;
    } catch {
      attempt.addReason("profiler-setup-failed");
      return null;
    }
    const recorder = new PageCoverageRecorder({
      page: page as unknown as CoveragePageLike,
      session,
      attempt,
      pageIndex: this.nextPageIndex++,
    });
    await recorder.arm();
    return recorder;
  }

  async newPage(context: BrowserContext): Promise<Page> {
    this.trackContext(context);
    const page = await context.newPage();
    await this.armPage(page);
    return page;
  }

  async flushPage(page: Page): Promise<void> {
    const recorder = this.pageRecorders.get(page);
    if (!recorder) return;
    const resolved = await recorder;
    await resolved?.flush();
  }

  async flushContext(context: BrowserContext): Promise<void> {
    await Promise.allSettled([...this.pendingPages]);
    const pages = typeof context.pages === "function" ? context.pages() : [];
    await Promise.all(pages.map((page) => this.flushPage(page)));
  }

  async finalize(testInfo: TestInfo): Promise<void> {
    if (!this.enabled || !this.attempt) return;
    try {
      await Promise.allSettled([...this.pendingPages]);
      await flushRecorders(this.pageRecorders);
      if (
        testInfo.file &&
        auditBypassingSources(this.boundBrowser, this.trackedContexts, this.webRoot, testInfo.file)
      ) {
        this.attempt.addReason("unobserved-context");
      }
      const status = (testInfo.status ?? "unknown") as CoverageStatus;
      const expected = (testInfo.expectedStatus ?? null) as CoverageStatus | null;
      const record = this.attempt.finalize(
        {
          project: testInfo.project.name,
          testId: testInfo.testId,
          repeat: testInfo.repeatEachIndex ?? 0,
          retry: testInfo.retry,
          declaredFile: normalizeDeclaredFile(this.webRoot, testInfo.file),
        },
        status,
        expected,
      );
      const envelope: CoverageEnvelope = {
        version: COVERAGE_VERSION,
        producer: this.attempt.producer,
        build: this.attempt.build,
        record,
      };
      if (this.outputDirectory) {
        try {
          writeCoverageEnvelope(this.outputDirectory, envelope);
        } catch {
          // Reporting failures must never alter the test outcome.
        }
      }
    } catch {
      // Observation failures must never alter the test outcome.
    } finally {
      activeSourceCoverageControllers.delete(this);
    }
  }
}

export function createSourceCoverageFixture() {
  return async (
    { backend }: { backend: { frontendUrl: string } },
    use: (controller: SourceCoverageController) => Promise<void>,
    testInfo: TestInfo,
  ): Promise<void> => {
    const controller = new SourceCoverageController({ backendFrontendUrl: backend.frontendUrl });
    try {
      await use(controller);
    } finally {
      await controller.finalize(testInfo);
    }
  };
}
