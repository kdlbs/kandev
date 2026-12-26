#!/usr/bin/env node
import { createHash } from "node:crypto";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const MAX_LOOKUP_BYTES = 64 * 1024 * 1024;
const EXPECTED_BUILD_JOB = "build";
const REFERENCE_PATTERN = /\/\/[#@]\s*sourceMappingURL=|\/\*[#@]\s*sourceMappingURL=/;

function parseArgs(argv) {
  const args = {};
  for (let index = 0; index < argv.length; index += 1) {
    const value = argv[index];
    if (!value.startsWith("--")) continue;
    args[value.slice(2)] = argv[index + 1];
    index += 1;
  }
  return args;
}

function lookupFailure(error, fallback) {
  return error instanceof Error && error.message ? error.message : fallback;
}

function validHeader(lookup, env) {
  return (
    lookup &&
    typeof lookup === "object" &&
    lookup.version === 1 &&
    lookup.source?.repository === "kdlbs/kandev" &&
    lookup.source?.revision === env.GITHUB_SHA &&
    lookup.producer?.runId === env.GITHUB_RUN_ID &&
    lookup.producer?.runAttempt === Number(env.GITHUB_RUN_ATTEMPT) &&
    lookup.producer?.job === EXPECTED_BUILD_JOB &&
    Array.isArray(lookup.assets) &&
    Array.isArray(lookup.paths)
  );
}

function verifyDistAssets(lookup, dist) {
  const failures = [];
  for (const asset of lookup.assets) {
    if (!asset || typeof asset.path !== "string") {
      failures.push("E2E source map lookup has an invalid asset entry.");
      continue;
    }
    const file = path.resolve(dist, asset.path);
    if (!file.startsWith(dist + path.sep)) {
      failures.push("E2E source map lookup asset escapes dist.");
      continue;
    }
    const bytes = fs.readFileSync(file);
    const text = bytes.toString("utf8");
    if (
      bytes.length !== asset.bytes ||
      createHash("sha256").update(bytes).digest("hex") !== asset.sha256 ||
      text.length !== asset.length
    ) {
      failures.push("E2E source map lookup does not match dist bytes.");
      continue;
    }
    if (REFERENCE_PATTERN.test(text)) {
      failures.push("E2E source map reference remains in dist.");
    }
  }
  return failures;
}

function verifyNoRawMaps(dist) {
  const walk = (directory) => {
    for (const entry of fs.readdirSync(directory, { withFileTypes: true })) {
      const child = path.join(directory, entry.name);
      if (entry.isDirectory()) {
        if (verifyNoRawMaps(child) === false) return false;
      } else if (entry.name.endsWith(".map")) {
        return false;
      }
    }
    return true;
  };
  return walk(dist);
}

function readLookup(lookupPath) {
  const stat = fs.lstatSync(lookupPath);
  if (!stat.isFile() || stat.isSymbolicLink()) {
    throw new Error("E2E source map lookup is not a regular file.");
  }
  if (stat.size > MAX_LOOKUP_BYTES) {
    throw new Error("E2E source map lookup exceeds its bound.");
  }
  const raw = fs.readFileSync(lookupPath);
  if (raw.length > MAX_LOOKUP_BYTES) {
    throw new Error("E2E source map lookup exceeds its bound.");
  }
  return { raw, lookup: JSON.parse(raw.toString("utf8")) };
}

function verifyBuild(appDir, env) {
  const lookupPath = path.resolve(appDir, "source-map-lookup.json");
  if (env.KANDEV_E2E_SOURCE_MAPS !== "1") {
    return {
      failure: "E2E source map observation is disabled for this event.",
      removeLookup: true,
    };
  }
  const dist = path.resolve(appDir, "dist");
  const { raw, lookup } = readLookup(lookupPath);
  if (!validHeader(lookup, env)) {
    return { failure: "E2E source map lookup does not match this build.", removeLookup: true };
  }
  const failures = verifyDistAssets(lookup, dist);
  if (!verifyNoRawMaps(dist)) failures.push("Raw source map remains in dist.");
  if (failures.length > 0) {
    return { failure: failures[0], removeLookup: true };
  }
  return {
    valid: true,
    digest: createHash("sha256").update(raw).digest("hex"),
    bytes: String(raw.length),
  };
}

function verifyShard(appDir, env) {
  const lookupPath = path.resolve(appDir, "source-map-lookup.json");
  const dist = path.resolve(appDir, "dist");
  const expectedDigest = env.KANDEV_E2E_SOURCE_LOOKUP_DIGEST ?? "";
  const expectedBytes = env.KANDEV_E2E_SOURCE_LOOKUP_BYTES ?? "";
  if (!expectedDigest || !/^[0-9]+$/.test(expectedBytes)) {
    return { failure: "Extracted E2E source map lookup digest mismatch.", disable: true };
  }
  const { raw, lookup } = readLookup(lookupPath);
  if (
    raw.length !== Number(expectedBytes) ||
    createHash("sha256").update(raw).digest("hex") !== expectedDigest
  ) {
    return { failure: "Extracted E2E source map lookup digest mismatch.", disable: true };
  }
  if (!validHeader(lookup, env)) {
    return { failure: "Extracted E2E source map lookup provenance mismatch.", disable: true };
  }
  const failures = verifyDistAssets(lookup, dist);
  if (!verifyNoRawMaps(dist)) failures.push("Raw source map remains in dist.");
  if (failures.length > 0) {
    return { failure: failures[0], disable: true };
  }
  return { valid: true };
}

export function verifySourceMapLookup({ mode, appDir = process.cwd(), env = process.env }) {
  if (mode !== "build" && mode !== "shard") {
    throw new Error(`Unsupported mode: ${mode}`);
  }
  try {
    return mode === "build" ? verifyBuild(appDir, env) : verifyShard(appDir, env);
  } catch (error) {
    return {
      failure:
        mode === "build"
          ? "E2E source map lookup verification failed."
          : "Extracted E2E source map lookup is unreadable.",
      ...(mode === "build" ? { removeLookup: true } : { disable: true }),
      detail: lookupFailure(error, ""),
    };
  }
}

function appendLines(filePath, lines) {
  if (!filePath) return;
  fs.appendFileSync(filePath, `${lines.join("\n")}\n`);
}

function applyBuildResult(appDir, env, result) {
  if (result.valid) {
    if (env.GITHUB_OUTPUT) {
      appendLines(env.GITHUB_OUTPUT, [
        "valid=true",
        `digest=${result.digest}`,
        `bytes=${result.bytes}`,
      ]);
    }
    return;
  }
  console.log(`::warning::${result.failure}`);
  if (result.removeLookup) {
    try {
      fs.rmSync(path.resolve(appDir, "source-map-lookup.json"), { force: true });
    } catch {
      // Removing stale private lookup metadata is best effort.
    }
  }
  if (env.GITHUB_OUTPUT) {
    appendLines(env.GITHUB_OUTPUT, ["valid=false", "digest=", "bytes="]);
  }
}

function applyShardResult(appDir, env, result) {
  if (result.valid) return;
  console.log(`::warning::${result.failure} Source coverage disabled for this shard.`);
  if (result.disable) {
    try {
      fs.rmSync(path.resolve(appDir, "source-map-lookup.json"), { force: true });
    } catch {
      // Removing stale private lookup metadata is best effort.
    }
    if (env.GITHUB_ENV) appendLines(env.GITHUB_ENV, ["E2E_SOURCE_COVERAGE="]);
  }
}

export function main(argv = process.argv.slice(2), env = process.env) {
  const args = parseArgs(argv);
  const mode = args.mode;
  const result = verifySourceMapLookup({ mode, appDir: process.cwd(), env });
  if (mode === "build") applyBuildResult(process.cwd(), env, result);
  else applyShardResult(process.cwd(), env, result);
  return result;
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  main();
}
