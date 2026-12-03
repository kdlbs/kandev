import { mkdtemp, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { parseArgs } from "node:util";
import { pathToFileURL } from "node:url";
import { artifactDigest, SDKUploadAttempts } from "./sdk-upload-attempts.mjs";

const probeFileName = "probe.json";
const probeVersion = "evidence probe";

function parseProbeArgs(args) {
  let parsed;
  try {
    parsed = parseArgs({
      args,
      options: {
        "artifact-id": { type: "string" },
        "artifact-digest": { type: "string" },
        name: { type: "string" },
      },
      strict: true,
    });
  } catch {
    throw new Error("SDK evidence probe arguments are invalid");
  }
  const { values, positionals } = parsed;
  if (
    positionals.length ||
    !values["artifact-id"] ||
    !values["artifact-digest"] ||
    !values.name
  )
    throw new Error(
      "SDK evidence probe requires artifact ID, digest, and name",
    );
  return {
    artifactId: values["artifact-id"],
    artifactDigest: values["artifact-digest"],
    name: values.name,
  };
}

function normalizeProbeDigest(value) {
  try {
    return artifactDigest(value);
  } catch {
    throw new Error("SDK evidence probe artifact digest is invalid");
  }
}

function asProbeReadError(error) {
  if (error?.reason !== "unreadable") return error;
  const readName = error.readName ?? "github_read";
  const readStatus = error.readStatus ?? "transport";
  const readRateLimited =
    error.readRateLimited === true || readStatus === "HTTP 429";
  const failure = new Error(
    `SDK evidence probe: ${readName} failed with ${readStatus}${readRateLimited ? " (rate limited)" : ""}`,
  );
  failure.readName = readName;
  failure.readStatus = readStatus;
  failure.readRateLimited = readRateLimited;
  return failure;
}

function currentRunIdentity(env) {
  const identity = {
    run_id: String(env.GITHUB_RUN_ID ?? ""),
    run_attempt: String(env.GITHUB_RUN_ATTEMPT ?? ""),
    workflow_sha: String(env.GITHUB_WORKFLOW_SHA ?? ""),
  };
  if (
    !/^[1-9]\d*$/.test(identity.run_id) ||
    !/^[1-9]\d*$/.test(identity.run_attempt) ||
    !/^[a-f0-9]{40}$/.test(identity.workflow_sha)
  )
    throw new Error("SDK evidence probe workflow identity is invalid");
  return identity;
}

export async function runEvidenceProbe({
  artifactId,
  artifactDigest,
  name,
  env = process.env,
  root = process.cwd(),
  run,
} = {}) {
  const expectedId = String(artifactId ?? "");
  if (!/^[1-9]\d*$/.test(expectedId))
    throw new Error("SDK evidence probe artifact ID is invalid");
  const expectedDigest = normalizeProbeDigest(artifactDigest);
  const identity = currentRunIdentity(env);
  const expectedName = `sdk-evidence-probe-${identity.run_id}-${identity.run_attempt}`;
  if (name !== expectedName)
    throw new Error("SDK evidence probe name does not match the current run");

  const directory = await mkdtemp(join(tmpdir(), "sdk-evidence-probe-"));
  try {
    const adapter = new SDKUploadAttempts({
      root,
      directory,
      repository: null,
      env,
      ...(run ? { run } : {}),
    });
    let artifacts;
    try {
      artifacts = await adapter.listArtifacts(name, probeVersion);
    } catch (error) {
      throw asProbeReadError(error);
    }
    const matches = artifacts.filter(
      (artifact) =>
        String(artifact?.id) === expectedId && artifact?.name === expectedName,
    );
    if (matches.length !== 1)
      throw new Error("SDK evidence probe artifact ID was not found by name");
    const artifact = matches[0];
    const actualDigest = normalizeProbeDigest(artifact.digest);
    if (actualDigest !== expectedDigest)
      throw new Error(
        "SDK evidence probe digest differs from the upload output",
      );

    let downloaded;
    try {
      downloaded = await adapter.downloadArtifactArchive({
        id: artifact.id,
        sizeInBytes: artifact.size_in_bytes,
        digest: actualDigest,
        version: probeVersion,
      });
    } catch (error) {
      throw asProbeReadError(error);
    }
    const { archive, entries } = downloaded;
    if (entries.length !== 1 || entries[0] !== probeFileName)
      throw new Error(
        "SDK evidence probe archive must contain exactly one probe.json entry",
      );

    let recordBytes;
    try {
      recordBytes = Buffer.from(
        (
          await adapter.run("unzip", ["-p", archive, probeFileName], {
            cwd: root,
            encoding: "buffer",
            maxBuffer: 16 * 1024,
            timeout: 30_000,
          })
        ).stdout,
      );
    } catch {
      throw new Error("SDK evidence probe record could not be read");
    }
    let record;
    try {
      record = JSON.parse(recordBytes.toString("utf8"));
    } catch {
      throw new Error("SDK evidence probe record is not valid JSON");
    }
    if (
      !record ||
      typeof record !== "object" ||
      Array.isArray(record) ||
      Object.keys(record).sort().join("\n") !==
        ["run_id", "run_attempt", "workflow_sha"].sort().join("\n") ||
      record.run_id !== identity.run_id ||
      record.run_attempt !== identity.run_attempt ||
      record.workflow_sha !== identity.workflow_sha
    )
      throw new Error(
        "SDK evidence probe identity does not match the current run",
      );

    return {
      status: "passed",
      artifact_id: expectedId,
      name: expectedName,
      size_in_bytes: artifact.size_in_bytes,
      digest: actualDigest,
    };
  } finally {
    await rm(directory, { recursive: true, force: true });
  }
}

async function main() {
  try {
    const result = await runEvidenceProbe(
      parseProbeArgs(process.argv.slice(2)),
    );
    process.stdout.write(`${JSON.stringify(result)}\n`);
  } catch (error) {
    process.stdout.write(
      `${JSON.stringify({ status: "failed", error: error?.message ?? "SDK evidence probe failed" })}\n`,
    );
    process.exitCode = 1;
  }
}

if (
  process.argv[1] &&
  import.meta.url === pathToFileURL(resolve(process.argv[1])).href
)
  await main();
