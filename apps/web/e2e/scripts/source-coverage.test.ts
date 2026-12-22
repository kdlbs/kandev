import { createHash } from "node:crypto";
import { EventEmitter } from "node:events";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { afterEach, describe, expect, it, vi } from "vitest";
import {
  CoverageAttemptState,
  PageCoverageRecorder,
  SourceCoverageController,
  executedSpansForFunctions,
  type CoverageEntry,
  type CoveragePageLike,
  type CoverageSessionLike,
} from "../fixtures/source-coverage";
import type { SourceMapLookup } from "./source-map";
import {
  decodeCoverageSources,
  encodeCoverageSources,
  parseCoverageEnvelope,
  writeCoverageEnvelope,
  type CoverageEnvelope,
} from "./source-coverage-format";

class FakePage implements CoveragePageLike {
  currentUrl = "about:blank";
  events = new EventEmitter();
  url(): string {
    return this.currentUrl;
  }
  on(event: string, listener: (...args: unknown[]) => void): void {
    this.events.on(event, listener);
  }
  off(event: string, listener: (...args: unknown[]) => void): void {
    this.events.off(event, listener);
  }
  emit(event: string): void {
    this.events.emit(event);
  }
}

class FakeSession implements CoverageSessionLike {
  events = new EventEmitter();
  calls: Array<{ method: string; params?: Record<string, unknown> }> = [];
  snapshots: Array<{ result: CoverageEntry[] } | Promise<never>> = [];
  sources = new Map<string, string>();
  detached = false;
  private hanging = false;

  on(event: string, listener: (params: unknown) => void): void {
    this.events.on(event, listener);
  }
  off(event: string, listener: (params: unknown) => void): void {
    this.events.off(event, listener);
  }
  emit(event: string, params?: unknown): void {
    this.events.emit(event, params);
  }
  async send(method: string, params?: Record<string, unknown>): Promise<unknown> {
    this.calls.push({ method, params });
    if (this.hanging) return new Promise(() => {});
    if (method === "Debugger.getScriptSource") {
      const source = this.sources.get(String(params?.scriptId));
      if (!source) throw new Error("script source unavailable");
      return { scriptSource: source };
    }
    if (method === "Profiler.takePreciseCoverage") {
      const next = this.snapshots.shift();
      if (!next) return { result: [] };
      return await next;
    }
    return {};
  }
  async detach(): Promise<void> {
    this.detached = true;
  }
  hangAll(): void {
    this.hanging = true;
  }
}

function asset(pathName: string, code: string, sourceId: number) {
  const bytes = Buffer.from(code, "utf8");
  return {
    path: pathName,
    sha256: createHash("sha256").update(bytes).digest("hex"),
    bytes: bytes.length,
    length: code.length,
    segments: [[0, code.length, sourceId] as [number, number, number]],
  };
}

const codeA = "a".repeat(100);
const codeB = "b".repeat(60);
const codeC = "c".repeat(40);
const lookup: SourceMapLookup = {
  version: 1,
  source: { repository: "kdlbs/kandev", revision: "a".repeat(40) },
  producer: { runId: "1", runAttempt: 1, job: "build" },
  paths: ["apps/web/src/a.ts", "apps/web/src/b.ts", "apps/web/src/c.ts"],
  assets: [
    asset("assets/a.js", codeA, 0),
    asset("assets/b.js", codeB, 1),
    asset("assets/c.js", codeC, 2),
  ],
};

const build = {
  repository: "kdlbs/kandev",
  revision: "a".repeat(40),
  digest: "d".repeat(64),
  lookupBytes: 100,
};
const producer = { cohort: "normal", shard: 1, partition: 1, attempt: 1 };

afterEach(() => {
  vi.unstubAllEnvs();
});

function attemptState(timeouts?: { setupMs?: number; teardownMs?: number }) {
  return new CoverageAttemptState({
    lookup,
    frontendOrigin: "http://localhost:3000",
    build,
    producer,
    timeouts,
  });
}

function sourceRecordForTest() {
  return { path: "apps/web/src/a.ts", startup: 1, postLoad: 0, loaded: 10 };
}

function sessionFor(entries: Record<string, string>) {
  const session = new FakeSession();
  for (const [id, source] of Object.entries(entries)) session.sources.set(id, source);
  return session;
}

function rootAndFunctions(
  functions: Array<{ name: string; ranges: Array<{ start: number; end: number; count: number }> }>,
): CoverageEntry["functions"] {
  return functions.map((fn) => ({
    functionName: fn.name,
    ranges: fn.ranges.map((range) => ({
      startOffset: range.start,
      endOffset: range.end,
      count: range.count,
    })),
  }));
}

class ControllerFakePage extends FakePage {
  contextRef: ControllerFakeContext | null = null;
  async close(): Promise<void> {
    this.events.emit("close");
  }
  context(): ControllerFakeContext {
    return this.contextRef!;
  }
  setContext(context: ControllerFakeContext): void {
    this.contextRef = context;
  }
}

class ControllerFakeContext extends EventEmitter {
  readonly pagesList: ControllerFakePage[] = [];
  readonly sessions = new Map<ControllerFakePage, FakeSession>();
  closed = false;
  detachedAtClose: boolean[] = [];
  async newPage(): Promise<ControllerFakePage> {
    const page = new ControllerFakePage();
    page.setContext(this);
    this.pagesList.push(page);
    this.emit("page", page);
    return page;
  }
  pages(): ControllerFakePage[] {
    return this.pagesList;
  }
  browser(): { browserType: () => { name: () => string } } {
    return { browserType: () => ({ name: () => "chromium" }) };
  }
  async newCDPSession(page: ControllerFakePage): Promise<FakeSession> {
    const session = sessionFor({});
    this.sessions.set(page, session);
    return session;
  }
  async close(): Promise<void> {
    this.closed = true;
    this.detachedAtClose = [...this.sessions.values()].map((session) => session.detached);
    this.emit("close");
  }
}

class ControllerFakeBrowser {
  readonly contextsList: ControllerFakeContext[] = [];
  async newContext(): Promise<ControllerFakeContext> {
    const context = new ControllerFakeContext();
    this.contextsList.push(context);
    return context;
  }
  contexts(): ControllerFakeContext[] {
    return this.contextsList;
  }
  browserType(): { name: () => string } {
    return { name: () => "chromium" };
  }
}

describe("mapped page lifecycle", () => {
  it("keeps initial, reload and second-page hits in one healthy attempt", async () => {
    const attempt = attemptState({ setupMs: 500, teardownMs: 500 });
    const page = new FakePage();
    const session = sessionFor({ "1": codeA, "2": codeB, "3": codeC });
    const recorder = new PageCoverageRecorder({ page, session, attempt, pageIndex: 1 });
    await recorder.arm();
    expect(session.calls.slice(0, 4).map((call) => call.method)).toEqual([
      "Page.enable",
      "Debugger.enable",
      "Profiler.enable",
      "Profiler.startPreciseCoverage",
    ]);

    const nestedFunctions = rootAndFunctions([
      { name: "", ranges: [{ start: 0, end: 100, count: 1 }] },
      {
        name: "alpha",
        ranges: [
          { start: 10, end: 40, count: 1 },
          { start: 20, end: 30, count: 0 },
        ],
      },
      { name: "beta", ranges: [{ start: 60, end: 90, count: 0 }] },
    ]);
    const nested = executedSpansForFunctions(100, nestedFunctions);
    expect(nested.error).toBeUndefined();
    expect(nested.spans).toEqual([
      { start: 0, end: 10, kind: "evaluation" },
      { start: 10, end: 20, kind: "activity" },
      { start: 30, end: 40, kind: "activity" },
      { start: 40, end: 60, kind: "evaluation" },
      { start: 90, end: 100, kind: "evaluation" },
    ]);
    expect(nested.spans.reduce((sum, span) => sum + span.end - span.start, 0)).toBe(60);

    session.emit("Debugger.scriptParsed", {
      scriptId: "1",
      url: "http://localhost:3000/assets/a.js",
    });
    session.emit("Debugger.scriptParsed", {
      scriptId: "2",
      url: "http://localhost:3000/assets/b.js",
    });
    session.snapshots.push(
      { result: [] },
      {
        result: [
          {
            scriptId: "1",
            url: "http://localhost:3000/assets/a.js",
            functions: nestedFunctions,
          },
        ],
      },
      {
        result: [
          {
            scriptId: "1",
            url: "http://localhost:3000/assets/a.js",
            functions: rootAndFunctions([
              { name: "alpha", ranges: [{ start: 10, end: 40, count: 1 }] },
            ]),
          },
        ],
      },
      {
        result: [
          {
            scriptId: "2",
            url: "http://localhost:3000/assets/b.js",
            functions: rootAndFunctions([
              { name: "reload", ranges: [{ start: 5, end: 25, count: 1 }] },
            ]),
          },
        ],
      },
    );
    session.emit("Page.frameStartedLoading");
    page.emit("load");
    page.currentUrl = "http://localhost:3000/";
    await new Promise((resolve) => setImmediate(resolve));
    session.emit("Page.frameStartedLoading");
    page.emit("load");
    await recorder.flush();
    expect(session.calls.some((call) => call.method === "Profiler.takePreciseCoverage")).toBe(true);
    expect(session.detached).toBe(true);

    const page2 = new FakePage();
    const session2 = sessionFor({ "9": codeC });
    const recorder2 = new PageCoverageRecorder({
      page: page2,
      session: session2,
      attempt,
      pageIndex: 2,
    });
    await recorder2.arm();
    session2.emit("Debugger.scriptParsed", {
      scriptId: "9",
      url: "http://localhost:3000/assets/c.js",
    });
    session2.snapshots.push(
      {
        result: [
          {
            scriptId: "9",
            url: "http://localhost:3000/assets/c.js",
            functions: rootAndFunctions([
              { name: "second", ranges: [{ start: 0, end: 20, count: 1 }] },
            ]),
          },
        ],
      },
      { result: [] },
    );
    page2.emit("load");
    await recorder2.flush();

    const record = attempt.finalize(
      {
        project: "chromium",
        testId: "case-1",
        repeat: 0,
        retry: 0,
        declaredFile: "tests/example.spec.ts",
      },
      "passed",
      "passed",
    );
    expect(record.complete).toBe(true);
    expect(record.reasons).toEqual([]);
    expect(record.counts.pages).toBe(2);
    const decoded = decodeCoverageSources(record.sources);
    expect(decoded.map((source) => source.path)).toEqual([
      "apps/web/src/a.ts",
      "apps/web/src/b.ts",
      "apps/web/src/c.ts",
    ]);
    const a = decoded.find((source) => source.path === "apps/web/src/a.ts")!;
    expect(a.startup).toBe(60);
    expect(a.postLoad).toBe(30);
    expect(a.loaded).toBe(100);
    expect(record.counts.evaluation).toBeGreaterThan(0);
    expect(record.counts.activity).toBeGreaterThan(0);
    const b = decoded.find((source) => source.path === "apps/web/src/b.ts")!;
    expect(b.postLoad).toBe(20);
    expect(b.loaded).toBe(60);
    const c = decoded.find((source) => source.path === "apps/web/src/c.ts")!;
    expect(c.startup).toBe(20);
    expect(c.loaded).toBe(40);
    expect(record.counts.mapped).toBeGreaterThan(0);
    expect(record.counts.total).toBe(
      record.counts.mapped + record.counts.unmapped + record.counts.excluded,
    );
    expect(JSON.stringify(record)).not.toContain("http://");
    expect(JSON.stringify(record)).not.toContain("aaaa");

    const ordered = session.calls
      .map((call) => call.method)
      .filter((method) => method.startsWith("Profiler."));
    expect(ordered.slice(0, 2)).toEqual(["Profiler.enable", "Profiler.startPreciseCoverage"]);
    expect(ordered.at(-1)).toBe("Profiler.stopPreciseCoverage");
  });

  it("marks lifecycle faults unknown and starts retries empty", async () => {
    const earlyAttempt = attemptState({ setupMs: 200, teardownMs: 200 });
    const earlyPage = new FakePage();
    const earlySession = sessionFor({ "1": codeA });
    const earlyRecorder = new PageCoverageRecorder({
      page: earlyPage,
      session: earlySession,
      attempt: earlyAttempt,
      pageIndex: 1,
    });
    await earlyRecorder.arm();
    earlyPage.emit("close");
    await earlyRecorder.flush();
    const early = earlyAttempt.finalize(
      {
        project: "chromium",
        testId: "case-2",
        repeat: 0,
        retry: 0,
        declaredFile: "tests/example.spec.ts",
      },
      "failed",
      "passed",
    );
    expect(early.complete).toBe(false);
    expect(early.reasons).toContain("early-close");
    expect(early.reasons).toContain("missing-load-boundary");
    expect(earlySession.detached).toBe(true);
    expect(earlySession.events.listenerCount("Page.frameStartedLoading")).toBe(0);

    const unsupported = attemptState();
    expect(unsupported.noteBrowser("webkit")).toBe(false);
    const unsupportedRecord = unsupported.finalize(
      {
        project: "chromium",
        testId: "case-3",
        repeat: 0,
        retry: 0,
        declaredFile: "tests/example.spec.ts",
      },
      "passed",
      "passed",
    );
    expect(unsupportedRecord.complete).toBe(false);
    expect(unsupportedRecord.reasons).toContain("unsupported-browser");

    const timeoutAttempt = attemptState({ setupMs: 40, teardownMs: 40 });
    const timeoutPage = new FakePage();
    const timeoutSession = sessionFor({ "1": codeA });
    const timeoutRecorder = new PageCoverageRecorder({
      page: timeoutPage,
      session: timeoutSession,
      attempt: timeoutAttempt,
      pageIndex: 1,
    });
    await timeoutRecorder.arm();
    timeoutSession.hangAll();
    timeoutPage.emit("load");
    const started = Date.now();
    await timeoutRecorder.flush();
    expect(Date.now() - started).toBeLessThan(1500);
    const timedOut = timeoutAttempt.finalize(
      {
        project: "chromium",
        testId: "case-4",
        repeat: 0,
        retry: 0,
        declaredFile: "tests/example.spec.ts",
      },
      "passed",
      "passed",
    );
    expect(timedOut.complete).toBe(false);
    expect(timedOut.reasons).toContain("profiler-timeout");
    expect(timeoutSession.detached).toBe(true);
    expect(timeoutSession.events.listenerCount("Debugger.scriptParsed")).toBe(0);

    const retryAttempt = attemptState({ setupMs: 200, teardownMs: 200 });
    const retryPage = new FakePage();
    const retrySession = sessionFor({ "1": codeB });
    const retryRecorder = new PageCoverageRecorder({
      page: retryPage,
      session: retrySession,
      attempt: retryAttempt,
      pageIndex: 1,
    });
    await retryRecorder.arm();
    retrySession.emit("Debugger.scriptParsed", {
      scriptId: "1",
      url: "http://localhost:3000/assets/b.js",
    });
    retrySession.snapshots.push(
      {
        result: [
          {
            scriptId: "1",
            url: "http://localhost:3000/assets/b.js",
            functions: rootAndFunctions([{ name: "", ranges: [{ start: 0, end: 60, count: 1 }] }]),
          },
        ],
      },
      { result: [] },
    );
    retryPage.emit("load");
    await retryRecorder.flush();
    const retry = retryAttempt.finalize(
      {
        project: "chromium",
        testId: "case-5",
        repeat: 0,
        retry: 1,
        declaredFile: "tests/example.spec.ts",
      },
      "passed",
      "passed",
    );
    expect(retry.retry).toBe(1);
    expect(retry.complete).toBe(true);
    const retrySources = decodeCoverageSources(retry.sources);
    expect(retrySources.map((source) => source.path)).toEqual(["apps/web/src/b.ts"]);
    expect(retrySources[0]!.startup).toBe(60);
  });

  it("writes atomic bounded attempt records without raw source or URLs", () => {
    const directory = fs.mkdtempSync(path.join(os.tmpdir(), "kandev-source-attempt-"));
    try {
      const body = "const secretSourceText = 'PRIVATE';\n".repeat(5000);
      const largeLookup: SourceMapLookup = {
        version: 1,
        source: lookup.source,
        producer: lookup.producer,
        paths: ["apps/web/src/big.ts"],
        assets: [asset("assets/big.js", body, 0)],
      };
      const attempt = new CoverageAttemptState({
        lookup: largeLookup,
        frontendOrigin: "http://localhost:3000",
        build,
        producer,
      });
      attempt.markLoaded("assets/big.js");
      const record = attempt.finalize(
        {
          project: "chromium",
          testId: "case-6",
          repeat: 0,
          retry: 0,
          declaredFile: "tests/example.spec.ts",
        },
        "passed",
        "passed",
      );
      const envelope: CoverageEnvelope = {
        version: 1,
        producer,
        build,
        record: { ...record, counts: { ...record.counts, pages: 1 } },
      };
      writeCoverageEnvelope(directory, envelope);
      const files = fs.readdirSync(directory);
      expect(files).toHaveLength(1);
      expect(files[0]).toMatch(/^attempt-[a-f0-9]{40}\.json$/);
      const parsed = parseCoverageEnvelope(fs.readFileSync(path.join(directory, files[0]!)));
      expect(parsed.record.testId).toBe("case-6");
      expect(JSON.stringify(parsed)).not.toContain("PRIVATE");
      expect(JSON.stringify(parsed)).not.toContain("localhost");
    } finally {
      fs.rmSync(directory, { recursive: true, force: true });
    }
  });
});

describe("coverage controller and reload validation", () => {
  it("arms the explicit helper page and wrapped context pages before use", async () => {
    const output = fs.mkdtempSync(path.join(os.tmpdir(), "kandev-source-controller-"));
    try {
      vi.stubEnv("E2E_SOURCE_COVERAGE", "1");
      vi.stubEnv("E2E_SOURCE_OUTPUT", output);
      vi.stubEnv("E2E_SOURCE_LOOKUP", path.join(output, "missing-lookup.json"));
      const controller = new SourceCoverageController({
        backendFrontendUrl: "http://localhost:3000",
        webRoot: output,
      });
      controller.bindBrowser({
        browserType: () => ({ name: () => "chromium" }),
        contexts: () => [],
      } as never);
      const context = new ControllerFakeContext();
      const first = await controller.newPage(context as never);
      const second = await context.newPage();
      const firstSession = context.sessions.get(first as unknown as ControllerFakePage)!;
      const secondSession = context.sessions.get(second)!;
      expect(
        firstSession.calls.some((call) => call.method === "Profiler.startPreciseCoverage"),
      ).toBe(true);
      expect(
        secondSession.calls.some((call) => call.method === "Profiler.startPreciseCoverage"),
      ).toBe(true);
      await controller.flushContext(context as never);
      expect(firstSession.detached).toBe(true);
      expect(secondSession.detached).toBe(true);
      await controller.finalize({
        file: "",
        status: "passed",
        expectedStatus: "passed",
        project: { name: "chromium" },
        testId: "controller-case",
        repeatEachIndex: 0,
        retry: 0,
      } as never);
      const attempts = path.join(output, "attempts");
      const files = fs.readdirSync(attempts);
      expect(files).toHaveLength(1);
      const envelope = parseCoverageEnvelope(fs.readFileSync(path.join(attempts, files[0]!)));
      expect(envelope.record.counts.pages).toBe(2);
    } finally {
      fs.rmSync(output, { recursive: true, force: true });
    }
  });

  it("covers built-in context pages before navigation and flushes before close", async () => {
    const output = fs.mkdtempSync(path.join(os.tmpdir(), "kandev-source-builtin-page-"));
    try {
      vi.stubEnv("E2E_SOURCE_COVERAGE", "1");
      vi.stubEnv("E2E_SOURCE_OUTPUT", output);
      vi.stubEnv("E2E_SOURCE_LOOKUP", path.join(output, "missing-lookup.json"));
      const controller = new SourceCoverageController({
        backendFrontendUrl: "http://localhost:3000",
        webRoot: output,
      });
      const browser = new ControllerFakeBrowser();
      controller.bindBrowser(browser as never);
      const context = await browser.newContext();
      const page = await context.newPage();
      const session = context.sessions.get(page)!;
      expect(session.calls.some((call) => call.method === "Profiler.startPreciseCoverage")).toBe(
        true,
      );
      await context.close();
      expect(context.closed).toBe(true);
      expect(session.detached).toBe(true);
      expect(context.detachedAtClose.every(Boolean)).toBe(true);
      await controller.finalize({
        file: "",
        status: "passed",
        expectedStatus: "passed",
        project: { name: "chromium" },
        testId: "builtin-page",
        repeatEachIndex: 0,
        retry: 0,
      } as never);
      const attempts = path.join(output, "attempts");
      const envelope = parseCoverageEnvelope(
        fs.readFileSync(path.join(attempts, fs.readdirSync(attempts)[0]!)),
      );
      expect(envelope.record.counts.pages).toBe(1);
    } finally {
      fs.rmSync(output, { recursive: true, force: true });
    }
  });

  it("observes test-created browser contexts and flushes them before close", async () => {
    const output = fs.mkdtempSync(path.join(os.tmpdir(), "kandev-source-cross-context-"));
    try {
      vi.stubEnv("E2E_SOURCE_COVERAGE", "1");
      vi.stubEnv("E2E_SOURCE_OUTPUT", output);
      vi.stubEnv("E2E_SOURCE_LOOKUP", path.join(output, "missing-lookup.json"));
      const controller = new SourceCoverageController({
        backendFrontendUrl: "http://localhost:3000",
        webRoot: output,
      });
      const browser = new ControllerFakeBrowser();
      controller.bindBrowser(browser as never);
      const primary = await controller.createRawContext(browser as never);
      const first = await controller.newPage(primary as never);
      const secondContext = await browser.newContext();
      const second = await secondContext.newPage();
      expect(primary.sessions.get(first as unknown as ControllerFakePage)).toBeTruthy();
      const secondSession = secondContext.sessions.get(second)!;
      expect(
        secondSession.calls.some((call) => call.method === "Profiler.startPreciseCoverage"),
      ).toBe(true);
      await secondContext.close();
      expect(secondSession.detached).toBe(true);
      expect(secondContext.detachedAtClose.every(Boolean)).toBe(true);
      await controller.finalize({
        file: "",
        status: "passed",
        expectedStatus: "passed",
        project: { name: "chromium" },
        testId: "cross-context",
        repeatEachIndex: 0,
        retry: 0,
      } as never);
      const attempts = path.join(output, "attempts");
      const envelope = parseCoverageEnvelope(
        fs.readFileSync(path.join(attempts, fs.readdirSync(attempts)[0]!)),
      );
      expect(envelope.record.counts.pages).toBe(2);
    } finally {
      fs.rmSync(output, { recursive: true, force: true });
    }
  });

  it("revalidates script bytes for every parsed script after reload", async () => {
    const attempt = attemptState({ setupMs: 500, teardownMs: 500 });
    const page = new FakePage();
    const session = sessionFor({ "1": codeA, "2": "tampered source bytes" });
    const recorder = new PageCoverageRecorder({ page, session, attempt, pageIndex: 1 });
    await recorder.arm();
    session.emit("Debugger.scriptParsed", {
      scriptId: "1",
      url: "http://localhost:3000/assets/a.js",
    });
    session.emit("Debugger.scriptParsed", {
      scriptId: "2",
      url: "http://localhost:3000/assets/a.js",
    });
    session.snapshots.push(
      { result: [] },
      {
        result: [
          {
            scriptId: "2",
            url: "http://localhost:3000/assets/a.js",
            functions: rootAndFunctions([
              { name: "reload", ranges: [{ start: 0, end: 20, count: 1 }] },
            ]),
          },
        ],
      },
    );
    page.emit("load");
    await recorder.flush();
    const record = attempt.finalize(
      {
        project: "chromium",
        testId: "reload-mismatch",
        repeat: 0,
        retry: 0,
        declaredFile: "tests/example.spec.ts",
      },
      "passed",
      "passed",
    );
    expect(record.complete).toBe(false);
    expect(record.reasons).toContain("script-bytes-mismatch");
    expect(record.sources).toEqual([]);
    const fetched = session.calls
      .filter((call) => call.method === "Debugger.getScriptSource")
      .map((call) => call.params?.scriptId);
    expect(fetched).toContain("2");
  });

  it("bounds a hanging CDP detach during teardown", async () => {
    const attempt = attemptState({ setupMs: 200, teardownMs: 40 });
    const page = new FakePage();
    const session = sessionFor({ "1": codeA });
    session.detach = () => new Promise<void>(() => {});
    const recorder = new PageCoverageRecorder({ page, session, attempt, pageIndex: 1 });
    await recorder.arm();
    page.emit("load");
    const started = Date.now();
    await recorder.flush();
    expect(Date.now() - started).toBeLessThan(1500);
    const record = attempt.finalize(
      {
        project: "chromium",
        testId: "detach-timeout",
        repeat: 0,
        retry: 0,
        declaredFile: "tests/example.spec.ts",
      },

      "passed",
      "passed",
    );
    expect(record.complete).toBe(false);
    expect(record.reasons).toContain("profiler-timeout");
  });
  it("rejects inconsistent mapped counts and source execution sums", () => {
    const attempt = attemptState();
    const record = attempt.finalize(
      {
        project: "chromium",
        testId: "counts",
        repeat: 0,
        retry: 0,
        declaredFile: "tests/example.spec.ts",
      },
      "passed",
      "passed",
    );
    const envelope: CoverageEnvelope = {
      version: 1,
      producer,
      build,
      record: { ...record, counts: { ...record.counts, mapped: 0, evaluation: 0, activity: 0 } },
    };
    const parsed = parseCoverageEnvelope(JSON.stringify(envelope));
    expect(parsed.record.counts.mapped).toBe(0);
    const evalMismatch: CoverageEnvelope = {
      ...envelope,
      record: {
        ...envelope.record,
        counts: {
          ...envelope.record.counts,
          mapped: 1,
          evaluation: 2,
          activity: 0,
          unmapped: 0,
          excluded: 0,
          total: 1,
        },
      },
    };
    expect(() => parseCoverageEnvelope(JSON.stringify(evalMismatch))).toThrowError(
      expect.objectContaining({ code: "invalid-record" }),
    );
    const source = sourceRecordForTest();
    const sumMismatch: CoverageEnvelope = {
      version: 1,
      producer,
      build,
      record: {
        ...record,
        counts: {
          mapped: 2,
          unmapped: 0,
          excluded: 0,
          total: 2,
          evaluation: 1,
          activity: 1,
          pages: 1,
        },
        sources: encodeCoverageSources([source]),
      },
    };
    expect(() => parseCoverageEnvelope(JSON.stringify(sumMismatch))).toThrowError(
      expect.objectContaining({ code: "invalid-record" }),
    );
    const apiOnlyAttempt = attemptState();
    const apiOnly = apiOnlyAttempt.finalize(
      {
        project: "chromium",
        testId: "api-only",
        repeat: 0,
        retry: 0,
        declaredFile: "tests/example.spec.ts",
      },
      "passed",
      "passed",
    );
    expect(apiOnly.counts.pages).toBe(0);
    expect(apiOnly.complete).toBe(true);
    expect(
      parseCoverageEnvelope(JSON.stringify({ version: 1, producer, build, record: apiOnly })).record
        .counts.pages,
    ).toBe(0);
    const zeroPages: CoverageEnvelope = {
      version: 1,
      producer,
      build,
      record: {
        ...record,
        counts: {
          mapped: 1,
          unmapped: 0,
          excluded: 0,
          total: 1,
          evaluation: 1,
          activity: 0,
          pages: 0,
        },
        sources: encodeCoverageSources([source]),
      },
    };
    expect(() => parseCoverageEnvelope(JSON.stringify(zeroPages))).toThrowError(
      expect.objectContaining({ code: "invalid-record" }),
    );
    const zeroPagesLoadedOnly: CoverageEnvelope = {
      version: 1,
      producer,
      build,
      record: {
        ...record,
        counts: {
          mapped: 0,
          unmapped: 0,
          excluded: 0,
          total: 0,
          evaluation: 0,
          activity: 0,
          pages: 0,
        },
        sources: encodeCoverageSources([
          { path: source.path, startup: 0, postLoad: 0, loaded: 10 },
        ]),
      },
    };
    expect(() => parseCoverageEnvelope(JSON.stringify(zeroPagesLoadedOnly))).toThrowError(
      expect.objectContaining({ code: "invalid-record" }),
    );
  });
});
