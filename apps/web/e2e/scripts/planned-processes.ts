import { spawn as spawnProcess, type ChildProcess } from "node:child_process";
import { createHash } from "node:crypto";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { killProcessGroup } from "../fixtures/process-group";
import type { Shard, ShardManifest } from "./plan-shards";
import { partitionShard } from "./planned-subshards";
import { atomicWriteJson, compactCoverageDirectory } from "./source-index";

export function writeShardMetadata(
  manifest: ShardManifest,
  shard: Shard,
  startedAt: string,
  exitCode: number,
  options: { outputDir?: string; processCount?: number } = {},
) {
  const outputDir = options.outputDir ?? path.resolve("e2e/blob-report");
  fs.mkdirSync(outputDir, { recursive: true });
  const metadata = {
    cohort: manifest.cohort,
    shard: shard.index,
    shardCount: manifest.shardCount,
    startedAt,
    finishedAt: new Date().toISOString(),
    exitCode,
    predictedSeconds: shard.predictedSeconds,
    unitIds: shard.units.map((unit) => unit.id),
    processCount: options.processCount ?? 1,
  };
  fs.writeFileSync(
    path.join(outputDir, `shard-${manifest.cohort}-${shard.index}-metadata.json`),
    `${JSON.stringify(metadata, null, 2)}\n`,
  );
}

export function buildPlaywrightArgs(
  manifest: ShardManifest,
  shard: Shard,
  extraArgs: string[] = [],
): string[] {
  const selectedProjects = manifest.projects.filter((project) =>
    shard.units.some((unit) => unit.project === project),
  );
  if (selectedProjects.length === 0) {
    throw new Error(
      `Planned shard ${shard.index} has no units for a configured Playwright project`,
    );
  }
  if (selectedProjects.length > 1) {
    throw new Error(
      `Planned shard ${shard.index} must contain units from one Playwright project per process`,
    );
  }
  return [
    "playwright",
    "test",
    "--config",
    "e2e/playwright.config.ts",
    "--workers=1",
    ...selectedProjects.map((project) => `--project=${project}`),
    ...new Set(shard.units.map((unit) => unit.file)),
    ...extraArgs,
  ];
}

type ExecutionOptions = {
  spawn?: typeof spawnProcess;
  outputDir?: string;
  extraArgs?: string[];
};

type CoverageSpawnOptions = {
  scratch?: string;
  disableCoverage?: boolean;
};

function partitionCoverageEnv(
  coverage: CoverageSpawnOptions,
  parentShard: Shard,
  part: Shard,
  cohort: string,
): Record<string, string> {
  if (!coverage.scratch) {
    return coverage.disableCoverage ? { E2E_SOURCE_COVERAGE: "0" } : {};
  }
  try {
    const scratch = path.join(coverage.scratch, String(part.index));
    fs.mkdirSync(scratch, { recursive: true, mode: 0o700 });
    return {
      E2E_SOURCE_COHORT: cohort,
      E2E_SOURCE_SHARD: String(parentShard.index),
      E2E_SOURCE_PARTITION: String(part.index),
      E2E_SOURCE_SCRATCH: scratch,
      E2E_SOURCE_ATTEMPT: process.env.KANDEV_E2E_SHARD_PRODUCER_ATTEMPT ?? "1",
    };
  } catch {
    // Coverage scratch allocation is optional observation infrastructure.
    return { E2E_SOURCE_COVERAGE: "0" };
  }
}

function startPartition(
  manifest: ShardManifest,
  parent: Shard,
  part: Shard,
  options: Required<ExecutionOptions> & {
    cacheRoot: string;
    coverage: CoverageSpawnOptions;
  },
  children: ChildProcess[],
): Promise<number> {
  const { spawn, outputDir, extraArgs, coverage } = options;
  return new Promise((resolve) => {
    const name = `${manifest.cohort}-${parent.index}-${part.index}`;
    try {
      const coverageEnv = partitionCoverageEnv(coverage, parent, part, manifest.cohort);
      const child = spawn(
        "pnpm",
        [
          "exec",
          ...buildPlaywrightArgs(manifest, part, extraArgs),
          `--output=${path.resolve("e2e/test-results", name)}`,
        ],
        {
          stdio: "inherit",
          detached: process.platform !== "win32",
          env: {
            ...process.env,
            E2E_PLANNED_SHARD: String(parent.index),
            E2E_PORT_OFFSET: String(part.index - 1),
            PWTEST_CACHE_DIR: path.join(options.cacheRoot, String(part.index)),
            PLAYWRIGHT_BLOB_OUTPUT_FILE: undefined,
            PLAYWRIGHT_BLOB_OUTPUT_DIR: path.join(outputDir, ".parts", String(part.index)),
            PLAYWRIGHT_BLOB_OUTPUT_NAME: `report-${name}.zip`,
            ...coverageEnv,
          },
        },
      );
      children.push(child);
      let failed = false;
      child.once("error", (error) => {
        failed = true;
        console.error(error);
      });
      child.once("close", (code) => resolve(failed ? 1 : (code ?? 1)));
    } catch (error) {
      console.error(error);
      resolve(1);
    }
  });
}

function collectReports(
  manifest: ShardManifest,
  parent: Shard,
  parts: Shard[],
  outputDir: string,
): boolean {
  let complete = true;
  for (const part of parts) {
    const directory = path.join(outputDir, ".parts", String(part.index));
    const reports = fs.existsSync(directory)
      ? fs.readdirSync(directory).filter((file) => file.endsWith(".zip"))
      : [];
    if (process.env.CI && reports.length !== 1) {
      console.error(
        `Missing or ambiguous blob report for partition ${part.index}: ${reports.length}`,
      );
      complete = false;
    }
    for (const [index, file] of reports.entries()) {
      fs.renameSync(
        path.join(directory, file),
        path.join(
          outputDir,
          `report-${manifest.cohort}-${parent.index}-${part.index}-${index}.zip`,
        ),
      );
    }
  }
  return complete;
}

function partitionZipDigest(
  manifest: ShardManifest,
  parent: Shard,
  part: Shard,
  outputDir: string,
): string | null {
  const zipPath = path.join(
    outputDir,
    `report-${manifest.cohort}-${parent.index}-${part.index}-0.zip`,
  );
  try {
    return createHash("sha256").update(fs.readFileSync(zipPath)).digest("hex");
  } catch {
    return null;
  }
}

function writeCoverageSidecar(context: {
  manifest: ShardManifest;
  shard: Shard;
  parts: Shard[];
  coverageScratch: string;
  outputDir: string;
  collectionMs: number;
}): void {
  const { manifest, shard, parts, coverageScratch, outputDir, collectionMs } = context;
  try {
    const { json } = compactCoverageDirectory({
      cohort: manifest.cohort,
      shard: shard.index,
      shardCount: manifest.shardCount,
      partitions: parts.map((part) => ({
        partition: part.index,
        directory: path.join(coverageScratch, String(part.index)),
        blobDigest: partitionZipDigest(manifest, shard, part, outputDir),
      })),
      attempt: Number(process.env.KANDEV_E2E_SHARD_PRODUCER_ATTEMPT ?? "1") || 1,
      build: {
        repository: process.env.GITHUB_REPOSITORY || "kdlbs/kandev",
        revision: process.env.KANDEV_E2E_SOURCE_REVISION || "local",
        digest: process.env.KANDEV_E2E_SOURCE_LOOKUP_DIGEST || null,
        lookupBytes: process.env.KANDEV_E2E_SOURCE_LOOKUP_BYTES
          ? Number(process.env.KANDEV_E2E_SOURCE_LOOKUP_BYTES)
          : null,
      },
      collectionMs,
    });
    atomicWriteJson(
      path.join(outputDir, `coverage-${manifest.cohort}-${shard.index}-metadata.json`),
      json,
      0o644,
    );
  } catch {
    // Optional coverage reporting must never alter shard outcomes.
  }
}

function prepareCoverageSpawn(): { coverageScratch?: string; coverage: CoverageSpawnOptions } {
  const requested = process.env.E2E_SOURCE_COVERAGE === "1";
  if (!requested) return { coverage: {} };
  try {
    const scratch = fs.mkdtempSync(path.join(os.tmpdir(), "kandev-source-coverage-"));
    return { coverageScratch: scratch, coverage: { scratch } };
  } catch {
    return { coverage: { disableCoverage: true } };
  }
}

export async function executeSubshards(
  manifest: ShardManifest,
  shard: Shard,
  count: number,
  options: ExecutionOptions = {},
): Promise<number> {
  const execution = {
    spawn: options.spawn ?? spawnProcess,
    outputDir: options.outputDir ?? path.resolve("e2e/blob-report"),
    extraArgs: options.extraArgs ?? [],
  };
  const { outputDir } = execution;
  const parts = partitionShard(shard, count);
  const startedAt = new Date().toISOString();
  fs.rmSync(outputDir, { recursive: true, force: true });
  fs.mkdirSync(outputDir, { recursive: true });
  // Playwright's transform cache permits only one runner invocation per directory.
  const cacheRoot = fs.mkdtempSync(path.join(os.tmpdir(), "kandev-e2e-transform-"));
  const { coverageScratch, coverage } = prepareCoverageSpawn();
  const coverageStartedAt = Date.now();
  const children: ChildProcess[] = [];
  const cleanup: Promise<void>[] = [];
  let interrupted = 0;
  const interrupt = (signal: NodeJS.Signals) => {
    if (interrupted) return;
    interrupted = signal === "SIGINT" ? 130 : 143;
    for (const child of children) {
      if (child.exitCode !== null && child.exitCode !== undefined) continue;
      cleanup.push(killProcessGroup(child).catch((error) => console.error(error)));
    }
  };
  process.on("SIGINT", interrupt);
  process.on("SIGTERM", interrupt);
  try {
    const exits: number[] = [];
    for (let offset = 0; offset < parts.length && !interrupted; offset += count) {
      const batch = parts.slice(offset, offset + count);
      exits.push(
        ...(await Promise.all(
          batch.map((part) =>
            startPartition(manifest, shard, part, { ...execution, cacheRoot, coverage }, children),
          ),
        )),
      );
    }
    const complete = collectReports(manifest, shard, parts, outputDir);
    const exitCode = interrupted || exits.find((code) => code !== 0) || (complete ? 0 : 1);
    if (coverageScratch) {
      writeCoverageSidecar({
        manifest,
        shard,
        parts,
        coverageScratch,
        outputDir,
        collectionMs: Date.now() - coverageStartedAt,
      });
    }
    writeShardMetadata(manifest, shard, startedAt, exitCode, {
      outputDir,
      processCount: Math.min(count, parts.length),
    });
    return exitCode;
  } finally {
    await Promise.all(cleanup);
    process.off("SIGINT", interrupt);
    process.off("SIGTERM", interrupt);
    fs.rmSync(cacheRoot, { recursive: true, force: true });
    if (coverageScratch) {
      try {
        fs.rmSync(coverageScratch, { recursive: true, force: true });
      } catch {
        // Best-effort cleanup must not change the shard outcome.
      }
    }
  }
}
