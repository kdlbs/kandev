import { createHash } from "node:crypto";
import { EventEmitter } from "node:events";
import type { ChildProcess, spawn as Spawn } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { afterEach, describe, expect, it, vi } from "vitest";
import { buildPlaywrightArgs, executeSubshards } from "./planned-processes";
import type { ShardManifest } from "./plan-shards";
import { writeCoverageEnvelope } from "./source-index";

const directories: string[] = [];
afterEach(() => {
  vi.restoreAllMocks();
  for (const dir of directories.splice(0)) fs.rmSync(dir, { recursive: true, force: true });
  vi.unstubAllEnvs();
});

describe("planned runner transform cache ownership", () => {
  it("isolates four concurrent writers and retains their caches until every child closes", async () => {
    const current = fixture(4);
    const inherited = fs.mkdtempSync(path.join(os.tmpdir(), "kandev-inherited-transform-"));
    directories.push(inherited);
    const moduleName = "compiled-module.js";
    fs.writeFileSync(path.join(inherited, moduleName), "ordinary runner");
    vi.stubEnv("PWTEST_CACHE_DIR", inherited);
    const spawn = current.spawn.getMockImplementation()!;
    current.spawn.mockImplementation((command, args, options) => {
      const child = spawn(command, args, options);
      const cache = options.env.PWTEST_CACHE_DIR ?? inherited;
      fs.mkdirSync(cache, { recursive: true });
      fs.writeFileSync(path.join(cache, moduleName), `partition-${current.children.length}`);
      return child;
    });

    const pending = current.start();
    const caches = current.spawn.mock.calls.map((call) => call[2].env.PWTEST_CACHE_DIR);
    expect(caches.every((cache) => cache && path.isAbsolute(cache))).toBe(true);
    expect(new Set(caches).size).toBe(4);
    for (const [index, cache] of caches.entries()) {
      expect(cache).not.toBe(inherited);
      expect(fs.readFileSync(path.join(cache!, moduleName), "utf8")).toBe(`partition-${index + 1}`);
    }
    current.children[0]!.emit("close", 9);
    for (const child of current.children.slice(1, 3)) child.emit("close", 0);
    await Promise.resolve();
    expect(caches.every((cache) => fs.existsSync(cache!))).toBe(true);
    current.children[3]!.emit("close", 0);
    expect(await pending).toBe(9);
    expect(caches.every((cache) => !fs.existsSync(cache!))).toBe(true);
    expect(fs.readFileSync(path.join(inherited, moduleName), "utf8")).toBe("ordinary runner");
    expect(process.env.PWTEST_CACHE_DIR).toBe(inherited);
  });

  it("keeps overlapping shard invocations independent when one cannot spawn a child", async () => {
    const first = fixture();
    const second = fixture();
    first.spawn.mockImplementationOnce(() => {
      throw new Error("spawn unavailable");
    });
    const firstPending = first.start();
    const secondPending = second.start();
    const firstCache = first.spawn.mock.calls[1]![2].env.PWTEST_CACHE_DIR;
    const secondCaches = second.spawn.mock.calls.map((call) => call[2].env.PWTEST_CACHE_DIR);
    expect(firstCache).toBeTruthy();
    expect(secondCaches.every((cache) => cache && cache !== firstCache)).toBe(true);
    expect(new Set(secondCaches).size).toBe(2);
    const firstRoot = path.dirname(firstCache!);
    const secondRoot = path.dirname(secondCaches[0]!);
    expect(firstRoot).not.toBe(secondRoot);
    first.children[0]!.emit("close", 0);
    expect(await firstPending).toBe(1);
    expect(fs.existsSync(firstRoot)).toBe(false);
    expect(fs.existsSync(secondRoot)).toBe(true);
    for (const child of second.children) child.emit("close", 0);
    expect(await secondPending).toBe(0);
    expect(fs.existsSync(secondRoot)).toBe(false);
  });
});

describe("planned runner project selection", () => {
  it("runs only projects represented by a shard's planned units", () => {
    const current = fixture(1);
    const chromiumArgs = buildPlaywrightArgs(current.manifest, current.shard);
    const mobileShard = {
      ...current.shard,
      units: current.shard.units.map((unit) => ({
        ...unit,
        id: `mobile:${unit.file}`,
        project: "mobile-chrome",
      })),
    };
    const mobileArgs = buildPlaywrightArgs(current.manifest, mobileShard);

    expect(chromiumArgs.filter((arg) => arg.startsWith("--project="))).toEqual([
      "--project=chromium",
    ]);
    expect(mobileArgs.filter((arg) => arg.startsWith("--project="))).toEqual([
      "--project=mobile-chrome",
    ]);
    expect(() =>
      buildPlaywrightArgs(current.manifest, {
        ...current.shard,
        units: [...current.shard.units, ...mobileShard.units],
      }),
    ).toThrow(/one Playwright project/);
  });
});

function fixture(count = 2) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "kandev-subshards-"));
  directories.push(dir);
  const units = Array.from({ length: count }, (_, index) => `file-${index}.spec.ts`).map(
    (file) => ({
      id: `chromium:${file}`,
      file,
      project: "chromium",
      fileHash: "hash",
      testCount: 1,
      estimatedSeconds: 1,
      classification: "profile" as const,
    }),
  );
  const shard = { index: 7, files: units.map((unit) => unit.file), units, predictedSeconds: count };
  const manifest = {
    cohort: "normal",
    projects: ["chromium", "mobile-chrome"],
    shardCount: 14,
  } as ShardManifest;
  const children: EventEmitter[] = [];
  const spawn = vi.fn((_command: string, _args: string[], options: { env: NodeJS.ProcessEnv }) => {
    const child = new EventEmitter();
    children.push(child);
    const reportDir = options.env.PLAYWRIGHT_BLOB_OUTPUT_DIR!;
    fs.mkdirSync(reportDir, { recursive: true });
    fs.writeFileSync(path.join(reportDir, "report.zip"), `part-${children.length}`);
    const scratch = options.env.E2E_SOURCE_SCRATCH;
    if (scratch) {
      fs.mkdirSync(scratch, { recursive: true, mode: 0o700 });
      writeCoverageEnvelope(scratch, {
        version: 1,
        producer: {
          cohort: options.env.E2E_SOURCE_COHORT!,
          shard: Number(options.env.E2E_SOURCE_SHARD),
          partition: Number(options.env.E2E_SOURCE_PARTITION),
          attempt: Number(options.env.E2E_SOURCE_ATTEMPT),
        },
        build: {
          repository: "kdlbs/kandev",
          revision: "a".repeat(40),
          digest: "d".repeat(64),
          lookupBytes: 10,
        },
        record: {
          version: 1,
          project: "chromium",
          testId: `case-${children.length}`,
          repeat: 0,
          retry: 0,
          declaredFile: "tests/example.spec.ts",
          status: "passed",
          expectedStatus: "passed",
          complete: true,
          reasons: [],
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
          collectionMs: 1,
          profilerMs: 0,
        },
      });
    }
    return child as ChildProcess;
  });
  vi.stubEnv("CI", "1");
  return {
    dir,
    shard,
    manifest,
    children,
    spawn,
    start: () =>
      executeSubshards(manifest, shard, count, {
        spawn: spawn as unknown as typeof Spawn,
        outputDir: dir,
      }),
  };
}

describe("planned shard process supervision", () => {
  it("runs project-specific partitions sequentially when the process limit is one", async () => {
    const current = fixture(1);
    const mobileUnit = {
      ...current.shard.units[0]!,
      id: "mobile-chrome:file-mobile.spec.ts",
      project: "mobile-chrome",
      file: "file-mobile.spec.ts",
    };
    current.shard.files.push(mobileUnit.file);
    current.shard.units.push(mobileUnit);
    current.shard.predictedSeconds += mobileUnit.estimatedSeconds;

    const pending = current.start();
    expect(current.children).toHaveLength(1);
    expect(current.spawn.mock.calls[0]![1]).toContain("--project=chromium");
    expect(current.spawn.mock.calls[0]![1]).not.toContain("--project=mobile-chrome");
    current.children[0]!.emit("close", 0);
    await new Promise<void>((resolve) => setImmediate(resolve));
    expect(current.children).toHaveLength(2);
    expect(current.spawn.mock.calls[1]![1]).toContain("--project=mobile-chrome");
    expect(current.spawn.mock.calls[1]![1]).not.toContain("--project=chromium");
    current.children[1]!.emit("close", 0);
    expect(await pending).toBe(0);
  });

  it("starts all four partitions, joins failed siblings, and preserves every report", async () => {
    vi.stubEnv("E2E_SOURCE_COVERAGE", "0");
    const current = fixture(4);
    const pending = current.start();
    expect(current.children).toHaveLength(4);
    const [first, second] = current.children;
    const metadataPath = path.join(current.dir, "shard-normal-7-metadata.json");
    first!.emit("close", 7);
    await Promise.resolve();
    expect(fs.existsSync(metadataPath)).toBe(false);
    second!.emit("close", 0);
    current.children[2]!.emit("close", 0);
    await Promise.resolve();
    expect(fs.existsSync(metadataPath)).toBe(false);
    current.children[3]!.emit("close", 0);
    expect(await pending).toBe(7);
    expect(fs.existsSync(path.join(current.dir, "coverage-normal-7-metadata.json"))).toBe(false);
    expect(JSON.parse(fs.readFileSync(metadataPath, "utf8"))).toMatchObject({
      shard: 7,
      shardCount: 14,
      exitCode: 7,
      processCount: 4,
      unitIds: current.shard.units.map((unit) => unit.id),
    });
    const reports = fs.readdirSync(current.dir).filter((file) => file.endsWith(".zip"));
    expect(reports).toHaveLength(4);
    expect(
      reports.map((file) => fs.readFileSync(path.join(current.dir, file), "utf8")).sort(),
    ).toEqual(["part-1", "part-2", "part-3", "part-4"]);
    const calls = current.spawn.mock.calls;
    expect(calls.map((call) => call[2].env.E2E_PORT_OFFSET)).toEqual(["0", "1", "2", "3"]);
    expect(new Set(calls.map((call) => call[2].env.PLAYWRIGHT_BLOB_OUTPUT_DIR)).size).toBe(4);
    for (const call of calls) {
      expect(call[2].env.E2E_SOURCE_SCRATCH).toBeUndefined();
      expect(call[1]).toContain("--workers=1");
      expect(call[1]).toContain("--project=chromium");
      expect(call[1]).not.toContain("--project=mobile-chrome");
    }
    expect(
      calls.flatMap((call) => call[1].filter((arg) => arg.endsWith(".spec.ts"))).sort(),
    ).toEqual([...current.shard.files].sort());
  });

  it("isolates shard coverage scratch and compacts one optional sidecar after children exit", async () => {
    vi.stubEnv("E2E_SOURCE_COVERAGE", "1");
    vi.stubEnv("KANDEV_E2E_SHARD_PRODUCER_ATTEMPT", "3");
    const current = fixture(2);
    const pending = current.start();
    const calls = current.spawn.mock.calls;
    expect(calls.map((call) => call[2].env.E2E_SOURCE_COHORT)).toEqual(["normal", "normal"]);
    expect(calls.map((call) => call[2].env.E2E_SOURCE_SHARD)).toEqual(["7", "7"]);
    expect(calls.map((call) => call[2].env.E2E_SOURCE_PARTITION)).toEqual(["1", "2"]);
    expect(calls.map((call) => call[2].env.E2E_SOURCE_ATTEMPT)).toEqual(["3", "3"]);
    const scratchDirs = calls.map((call) => call[2].env.E2E_SOURCE_SCRATCH!);
    expect(scratchDirs.every((dir) => dir && !dir.startsWith(current.dir))).toBe(true);
    expect(new Set(scratchDirs).size).toBe(2);
    expect(scratchDirs.every((dir) => fs.existsSync(dir))).toBe(true);
    for (const child of current.children) child.emit("close", 0);
    expect(await pending).toBe(0);
    expect(scratchDirs.every((dir) => !fs.existsSync(dir))).toBe(true);
    expect(scratchDirs.every((dir) => !fs.existsSync(path.dirname(dir)))).toBe(true);
    const metadata = JSON.parse(
      fs.readFileSync(path.join(current.dir, "coverage-normal-7-metadata.json"), "utf8"),
    );
    expect(metadata).toMatchObject({
      version: 1,
      cohort: "normal",
      shard: 7,
      shardCount: 14,
      attempt: 3,
      complete: true,
      reasons: [],
      partitions: [
        { partition: 1, attempt: 3, records: 1 },
        { partition: 2, attempt: 3, records: 1 },
      ],
    });
    for (const part of metadata.partitions as Array<{ partition: number; blobDigest: string }>) {
      const zip = path.join(current.dir, `report-normal-7-${part.partition}-0.zip`);
      expect(part.blobDigest).toBe(createHash("sha256").update(fs.readFileSync(zip)).digest("hex"));
    }
    expect(
      metadata.envelopes.map(
        (item: { producer: { partition: number } }) => item.producer.partition,
      ),
    ).toEqual([1, 2]);
  });

  it("disables coverage without changing the shard outcome when scratch allocation fails", async () => {
    vi.stubEnv("E2E_SOURCE_COVERAGE", "1");
    const current = fixture(2);
    const original = fs.mkdtempSync;
    vi.spyOn(fs, "mkdtempSync").mockImplementation(((
      prefix: fs.PathLike,
      options?: fs.MakeDirectoryOptions,
    ) => {
      if (String(prefix).includes("kandev-source-coverage-")) {
        throw new Error("injected coverage scratch failure");
      }
      return original(prefix, options);
    }) as typeof fs.mkdtempSync);
    const pending = current.start();
    expect(current.children).toHaveLength(2);
    expect(current.spawn.mock.calls.every((call) => call[2].env.E2E_SOURCE_COVERAGE === "0")).toBe(
      true,
    );
    expect(
      current.spawn.mock.calls.every((call) => call[2].env.E2E_SOURCE_SCRATCH === undefined),
    ).toBe(true);
    for (const child of current.children) child.emit("close", 0);
    expect(await pending).toBe(0);
    expect(fs.existsSync(path.join(current.dir, "coverage-normal-7-metadata.json"))).toBe(false);
    expect(fs.existsSync(path.join(current.dir, "shard-normal-7-metadata.json"))).toBe(true);
  });

  it("disables coverage for a partition when its directory cannot be created", async () => {
    vi.stubEnv("E2E_SOURCE_COVERAGE", "1");
    const current = fixture(2);
    const original = fs.mkdirSync;
    vi.spyOn(fs, "mkdirSync").mockImplementation(((
      target: fs.PathLike,
      options?: fs.MakeDirectoryOptions,
    ) => {
      if (String(target).includes("kandev-source-coverage-")) {
        throw new Error("injected partition directory failure");
      }
      return original(target, options);
    }) as typeof fs.mkdirSync);
    const pending = current.start();
    expect(current.children).toHaveLength(2);
    expect(current.spawn.mock.calls.every((call) => call[2].env.E2E_SOURCE_COVERAGE === "0")).toBe(
      true,
    );
    expect(
      current.spawn.mock.calls.every((call) => call[2].env.E2E_SOURCE_SCRATCH === undefined),
    ).toBe(true);
    for (const child of current.children) child.emit("close", 0);
    expect(await pending).toBe(0);
    expect(fs.existsSync(path.join(current.dir, "shard-normal-7-metadata.json"))).toBe(true);
  });

  it("treats coverage scratch cleanup as best effort after tests and reports finish", async () => {
    vi.stubEnv("E2E_SOURCE_COVERAGE", "1");
    const current = fixture(2);
    const pending = current.start();
    const scratchRoot = path.dirname(current.spawn.mock.calls[0]![2].env.E2E_SOURCE_SCRATCH!);
    const original = fs.rmSync;
    vi.spyOn(fs, "rmSync").mockImplementation(((target: fs.PathLike, options?: fs.RmDirOptions) => {
      if (String(target).includes("kandev-source-coverage-")) {
        throw new Error("injected cleanup failure");
      }
      return original(target, options);
    }) as typeof fs.rmSync);
    for (const child of current.children) child.emit("close", 0);
    expect(await pending).toBe(0);
    expect(fs.existsSync(path.join(current.dir, "coverage-normal-7-metadata.json"))).toBe(true);
    expect(fs.existsSync(path.join(current.dir, "shard-normal-7-metadata.json"))).toBe(true);
    vi.restoreAllMocks();
    original(scratchRoot, { recursive: true, force: true });
  });

  it("fails when a nominally successful child omits its blob report", async () => {
    const current = fixture(4);
    const pending = current.start();
    const missing = current.spawn.mock.calls[3]![2].env.PLAYWRIGHT_BLOB_OUTPUT_DIR!;
    fs.rmSync(missing, { recursive: true });
    for (const child of current.children) child.emit("close", 0);
    expect(await pending).toBe(1);
  });

  it("joins started siblings when another process cannot spawn", async () => {
    const current = fixture();
    current.spawn.mockImplementationOnce(() => {
      throw new Error("spawn unavailable");
    });
    const pending = current.start();
    expect(current.spawn).toHaveBeenCalledTimes(2);
    expect(current.children).toHaveLength(1);
    current.children[0]!.emit("close", 0);
    expect(await pending).toBe(1);
  });

  it("does not finish an errored child until its close event", async () => {
    const current = fixture();
    const pending = current.start();
    current.children[0]!.emit("error", new Error("launch failed"));
    current.children[1]!.emit("close", 0);
    await Promise.resolve();
    expect(fs.existsSync(path.join(current.dir, "shard-normal-7-metadata.json"))).toBe(false);
    current.children[0]!.emit("close", 0);
    expect(await pending).toBe(1);
  });
});
