import assert from "node:assert/strict";
import test from "node:test";
import { digest } from "./sdk-artifact.mjs";
import { runEvidenceProbe } from "./sdk-evidence-probe.mjs";
import { artifactNames } from "./sdk-upload-attempts.mjs";

const workflowSha = "a".repeat(40);
const environment = {
  GITHUB_RUN_ID: "900",
  GITHUB_RUN_ATTEMPT: "2",
  GITHUB_WORKFLOW_SHA: workflowSha,
};
const name = "sdk-evidence-probe-900-2";
const artifactId = "12345";

function makeProbeFixture({
  entries = ["probe.json"],
  listedId = artifactId,
  identity = {
    run_id: environment.GITHUB_RUN_ID,
    run_attempt: environment.GITHUB_RUN_ATTEMPT,
    workflow_sha: workflowSha,
  },
  listedDigest,
  listedSize,
  listFailure = null,
  readFailure = null,
} = {}) {
  const archiveBytes = Buffer.from("probe archive bytes");
  const expectedDigest = `sha256:${digest(archiveBytes)}`;
  const recordBytes = Buffer.from(JSON.stringify(identity));
  let requestedName = null;
  const run = async (command, args) => {
    if (command === "gh") {
      const endpoint = args.find((value) => value.includes("/actions/"));
      if (
        endpoint.includes("/actions/artifacts?") &&
        endpoint.includes("name=")
      ) {
        if (listFailure) throw listFailure;
        requestedName = new URLSearchParams(endpoint.split("?")[1]).get("name");
        return {
          stdout: Buffer.from(
            JSON.stringify({
              id: Number(listedId),
              name,
              size_in_bytes: listedSize ?? archiveBytes.length,
              digest: listedDigest ?? expectedDigest,
            }),
          ).toString("base64"),
        };
      }
      if (/\/actions\/artifacts\/\d+\/zip$/.test(endpoint)) {
        if (readFailure) throw readFailure;
        return { stdout: archiveBytes };
      }
      throw new Error("unexpected GitHub endpoint");
    }
    if (command === "unzip") {
      if (args[0] === "-Z1") return { stdout: `${entries.join("\n")}\n` };
      return { stdout: recordBytes };
    }
    throw new Error(`unexpected command: ${command}`);
  };

  return {
    archiveBytes,
    expectedDigest,
    get requestedName() {
      return requestedName;
    },
    run,
  };
}

function probe(fixture, overrides = {}) {
  return runEvidenceProbe({
    artifactId,
    artifactDigest: fixture.expectedDigest,
    name,
    env: environment,
    root: "/repo",
    run: fixture.run,
    ...overrides,
  });
}

test("reads and validates the retained probe artifact", async () => {
  const fixture = makeProbeFixture();
  const result = await probe(fixture);

  assert.equal(fixture.requestedName, name);
  assert.deepEqual(result, {
    status: "passed",
    artifact_id: artifactId,
    name,
    size_in_bytes: fixture.archiveBytes.length,
    digest: fixture.expectedDigest,
  });
});

test("rejects an artifact digest that differs from the upload output", async () => {
  const fixture = makeProbeFixture({
    listedDigest: `sha256:${"f".repeat(64)}`,
  });
  await assert.rejects(probe(fixture), /digest differs from the upload output/);
});

test("rejects an artifact ID that differs from the upload output", async () => {
  const fixture = makeProbeFixture({ listedId: "12346" });
  await assert.rejects(probe(fixture), /artifact ID was not found by name/);
});

test("rejects an archive size that differs from GitHub metadata", async () => {
  const fixture = makeProbeFixture({ listedSize: 1 });
  await assert.rejects(probe(fixture), /digest conflicts with GitHub metadata/);
});

test("requires a single probe.json archive entry", async () => {
  const fixture = makeProbeFixture({ entries: ["probe.json", "extra.txt"] });
  await assert.rejects(probe(fixture), /exactly one probe.json entry/);
});

test("requires the probe identity to match the current run", async () => {
  const fixture = makeProbeFixture({
    identity: {
      run_id: "901",
      run_attempt: environment.GITHUB_RUN_ATTEMPT,
      workflow_sha: workflowSha,
    },
  });
  await assert.rejects(probe(fixture), /does not match the current run/);
});

test("reports an unreadable archive with the artifact download status", async () => {
  const failure = Object.assign(new Error("request rejected"), {
    stderr: Buffer.from("HTTP 415: unsupported media type"),
  });
  const fixture = makeProbeFixture({ readFailure: failure });
  await assert.rejects(probe(fixture), (error) => {
    assert.equal(
      error.message,
      "SDK evidence probe: artifact_download failed with HTTP 415",
    );
    assert.equal(error.readName, "artifact_download");
    assert.equal(error.readStatus, "HTTP 415");
    return true;
  });
});

test("reports an unreadable artifact list as an evidence probe failure", async () => {
  const failure = Object.assign(new Error("request rejected"), {
    stderr: Buffer.from("HTTP 503: service unavailable"),
  });
  const fixture = makeProbeFixture({ listFailure: failure });
  await assert.rejects(probe(fixture), (error) => {
    assert.equal(
      error.message,
      "SDK evidence probe: artifact_list failed with HTTP 503",
    );
    assert.equal(error.readName, "artifact_list");
    assert.equal(error.readStatus, "HTTP 503");
    return true;
  });
});

test("labels HTTP 429 and rate-limited HTTP 403 probe reads", async () => {
  for (const [status, response] of [
    ["HTTP 429", "Too Many Requests"],
    ["HTTP 403", "API rate limit exceeded"],
  ]) {
    const fixture = makeProbeFixture({
      readFailure: Object.assign(new Error("request rejected"), {
        stderr: Buffer.from(`${status}: ${response}`),
      }),
    });
    await assert.rejects(probe(fixture), (error) => {
      assert.equal(
        error.message,
        `SDK evidence probe: artifact_download failed with ${status} (rate limited)`,
      );
      assert.equal(error.readName, "artifact_download");
      assert.equal(error.readStatus, status);
      assert.equal(error.readRateLimited, true);
      return true;
    });
  }
});

test("attempt artifact names cannot overlap the probe namespace", () => {
  assert.ok(
    Object.values(artifactNames("0.6.0")).every(
      (artifactName) => !artifactName.startsWith("sdk-evidence-probe-"),
    ),
  );
});
