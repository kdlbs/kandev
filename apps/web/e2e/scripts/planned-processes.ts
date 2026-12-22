import { spawn as spawnProcess, type ChildProcess } from "node:child_process";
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

function startPartition(
  manifest: ShardManifest,
  parent: Shard,
  part: Shard,
  options: Required<ExecutionOptions> & {
    cacheRoot: string;
    coverageScratch?: string;
  },
  children: ChildProcess[],
): Promise<number> {
  const { spawn, outputDir, extraArgs, coverageScratch } = options;
  return new Promise((resolve) => {
    const name = `${manifest.cohort}-${parent.index}-${part.index}`;
    try {
      const coverageEnv = coverageScratch
        ? {
            E2E_SOURCE_COHORT: manifest.cohort,
            E2E_SOURCE_SHARD: String(parent.index),
            E2E_SOURCE_PARTITION: String(part.index),
            E2E_SOURCE_SCRATCH: path.join(coverageScratch, String(part.index)),
            E2E_SOURCE_ATTEMPT: process.env.KANDEV_E2E_SHARD_PRODUCER_ATTEMPT ?? "1",
          }
        : {};
      if (coverageEnv.E2E_SOURCE_SCRATCH) {
        fs.mkdirSync(coverageEnv.E2E_SOURCE_SCRATCH, { recursive: true, mode: 0o700 });
      }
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
  const coverageEnabled = process.env.E2E_SOURCE_COVERAGE === "1";
  const coverageScratch = coverageEnabled
    ? fs.mkdtempSync(path.join(os.tmpdir(), "kandev-source-coverage-"))
    : undefined;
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
            startPartition(
              manifest,
              shard,
              part,
              { ...execution, cacheRoot, coverageScratch },
              children,
            ),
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
    if (coverageScratch) fs.rmSync(coverageScratch, { recursive: true, force: true });
  }
}
