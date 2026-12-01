import assert from "node:assert/strict";
import { execFile } from "node:child_process";
import { generateKeyPairSync, sign } from "node:crypto";
import {
  copyFile,
  mkdir,
  mkdtemp,
  readFile,
  readdir,
  rm,
  writeFile,
} from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import test from "node:test";
import { promisify } from "node:util";
import { fileDigest, sha256, verifiedEvidence } from "./signed-evidence.mjs";
import { verifySmokeHosts } from "../verify-sso-smoke-hosts.mjs";

const run = promisify(execFile);
const archiveName = "kandev-linux-x64.tar.gz";
const repository = "kdlbs/kandev";

async function fixtures(t) {
  const root = await mkdtemp(join(tmpdir(), "sso-smoke-verifier-"));
  t.after(() => rm(root, { force: true, recursive: true }));
  const output = join(root, "output");
  await mkdir(output, { mode: 0o700 });
  const hosts = {},
    releases = {},
    files = new Map(),
    stamps = [];
  for (const [slot, version, id] of [
    ["v2", "1.2.0", 10],
    ["pre-v2", "1.1.0", 20],
  ]) {
    const source = join(root, slot);
    await mkdir(join(source, "kandev", "bin"), { recursive: true });
    const stamp = `v${version}`;
    const binary = join(source, "kandev", "bin", "kandev");
    await writeFile(binary, `#!/bin/sh\nprintf '%s\\n' '${stamp}'\n`, {
      mode: 0o700,
    });
    await writeFile(
      join(source, "kandev", "bin", "agentctl"),
      "not executed\n",
      { mode: 0o700 },
    );
    const archive = join(source, archiveName),
      checksum = `${archive}.sha256`;
    await run("tar", ["-czf", archive, "-C", source, "kandev"]);
    await writeFile(checksum, `${await fileDigest(archive)}  ${archiveName}\n`);
    const assets = [];
    for (const [offset, [name, file]] of [
      [archiveName, archive],
      [`${archiveName}.sha256`, checksum],
    ].entries()) {
      const bytes = await readFile(file);
      const asset = {
        id: id + offset,
        name,
        size: bytes.length,
        sha256: sha256(bytes),
      };
      files.set(asset.id, file);
      assets.push(asset);
    }
    hosts[slot] = {
      stamp,
      tag: stamp,
      commit: String(id).repeat(20),
      releaseID: id,
      archive: assets[0],
      checksum: assets[1],
      executableSHA256: await fileDigest(binary),
    };
    releases[stamp] = {
      id,
      tag_name: stamp,
      draft: false,
      prerelease: false,
      published_at: "2026-11-28T15:00:00Z",
      assets: assets.map(({ sha256: hash, ...asset }) => ({
        ...asset,
        digest: `sha256:${hash}`,
        browser_download_url: `https://github.com/${repository}/releases/download/${stamp}/${asset.name}`,
      })),
    };
  }
  const manifest = {
    kind: "sso-smoke-hosts",
    schema: 1,
    repository,
    hosts,
    floor: "1.2.0",
    predecessor: "1.1.0",
    plannedFloorSHA256: sha256("fixture floor"),
  };
  const provider = {
    release(tag) {
      return releases[tag];
    },
    verifyTag(host) {
      assert.match(host.commit, /^[a-f0-9]{40}$/);
    },
    download(asset, destination) {
      return copyFile(files.get(asset.id), destination);
    },
    async readStamp(path) {
      stamps.push(path);
      return (await run(path, ["--version"])).stdout.trim();
    },
  };
  return {
    manifest,
    manifestSHA256: sha256("fixture manifest"),
    output,
    provider,
    releases,
    stamps,
  };
}

test("checks both signed Stable assets and actual executable stamps before handoff", async (t) => {
  const fixture = await fixtures(t);
  const result = await verifySmokeHosts(fixture);
  assert.equal(result.hosts.v2.stamp, "v1.2.0");
  assert.equal(result.hosts["pre-v2"].stamp, "v1.1.0");
  assert.deepEqual((await readdir(fixture.output)).sort(), [
    "host-evidence.json",
    "pre-v2",
    "v2",
  ]);
  assert.equal(fixture.stamps.length, 2);
});

test("replacement or reclassification of the predecessor stops both binaries before execution", async (t) => {
  for (const change of ["asset", "prerelease", "digest"]) {
    const fixture = await fixtures(t);
    if (change === "asset") fixture.releases["v1.1.0"].assets[0].id += 100;
    if (change === "prerelease") fixture.releases["v1.1.0"].prerelease = true;
    if (change === "digest")
      fixture.manifest.hosts["pre-v2"].executableSHA256 =
        sha256("different launcher");
    await assert.rejects(verifySmokeHosts(fixture), /changed|digest mismatch/);
    assert.deepEqual(fixture.stamps, []);
    assert.deepEqual(await readdir(fixture.output), []);
  }
});

test("a correctly formed envelope cannot switch signer or contents", () => {
  const { privateKey, publicKey } = generateKeyPairSync("ed25519");
  const other = generateKeyPairSync("ed25519");
  const payload = Buffer.from(
    JSON.stringify({ kind: "sso-smoke-hosts", schema: 1, floor: "1.2.0" }),
  );
  const envelope = {
    payload: payload.toString("base64"),
    signature: sign(null, payload, privateKey).toString("base64"),
  };
  assert.equal(
    verifiedEvidence(JSON.stringify(envelope), publicKey, "sso-smoke-hosts")
      .document.floor,
    "1.2.0",
  );
  assert.throws(
    () =>
      verifiedEvidence(
        JSON.stringify(envelope),
        other.publicKey,
        "sso-smoke-hosts",
      ),
    /signature/,
  );
  envelope.payload = Buffer.from(
    payload.toString().replace("1.2.0", "1.1.0"),
  ).toString("base64");
  assert.throws(
    () =>
      verifiedEvidence(JSON.stringify(envelope), publicKey, "sso-smoke-hosts"),
    /signature/,
  );
});