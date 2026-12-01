#!/usr/bin/env node
import { execFile } from "node:child_process";
import {
  chmod,
  mkdir,
  mkdtemp,
  readFile,
  readdir,
  realpath,
  rename,
  rm,
  stat,
  writeFile,
} from "node:fs/promises";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";
import { parseArgs, promisify } from "node:util";
import { downloadReleaseAsset } from "./release/existing-release.mjs";
import { verifiedFingerprint } from "./release/sdk-artifact.mjs";
import {
  fileDigest,
  isCommit,
  isDigest,
  loadEvidenceKey,
  stableVersion,
  verifiedEvidence,
} from "./release/signed-evidence.mjs";

const run = promisify(execFile);
const repository = "kdlbs/kandev";
const root = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const api = "https://api.github.com";
const maxArchiveBytes = 250 * 1024 ** 2;
const archiveName = "kandev-linux-x64.tar.gz";
const slots = ["v2", "pre-v2"];

function orderedVersions(older, newer) {
  const left = older.split(".").map(BigInt),
    right = newer.split(".").map(BigInt);
  const part = left.findIndex((value, i) => value !== right[i]);
  return part >= 0 && left[part] < right[part];
}

function validAsset(asset, name, limit) {
  return (
    asset?.name === name &&
    Number.isSafeInteger(asset.id) &&
    asset.id > 0 &&
    Number.isSafeInteger(asset.size) &&
    asset.size > 0 &&
    asset.size <= limit &&
    isDigest(asset.sha256)
  );
}

export function validateSmokeManifest(m) {
  const hosts = m?.hosts;
  if (
    m?.repository !== repository ||
    !stableVersion(m.floor) ||
    !stableVersion(m.predecessor) ||
    !orderedVersions(m.predecessor, m.floor) ||
    !isDigest(m.plannedFloorSHA256) ||
    !hosts ||
    Object.keys(hosts).length !== 2
  )
    throw new Error("invalid signed Stable smoke floor and predecessor");
  for (const [slot, version] of [
    ["v2", m.floor],
    ["pre-v2", m.predecessor],
  ]) {
    const h = hosts[slot];
    if (
      !h ||
      h.tag !== `v${version}` ||
      h.stamp !== `v${version}` ||
      !isCommit(h.commit) ||
      !Number.isSafeInteger(h.releaseID) ||
      h.releaseID <= 0 ||
      !isDigest(h.executableSHA256) ||
      !validAsset(h.archive, archiveName, maxArchiveBytes) ||
      !validAsset(h.checksum, `${archiveName}.sha256`, 1024) ||
      h.archive.id === h.checksum.id
    ) {
      throw new Error(`invalid signed Stable host binding: ${slot}`);
    }
  }
  if (
    hosts.v2.releaseID === hosts["pre-v2"].releaseID ||
    hosts.v2.archive.id === hosts["pre-v2"].archive.id
  ) {
    throw new Error(
      "v2 and pre-v2 must refer to distinct Stable releases and assets",
    );
  }
  return hosts;
}

export function bindSmokeAssets(release, host) {
  if (
    release?.id !== host.releaseID ||
    release.tag_name !== host.tag ||
    release.draft !== false ||
    release.prerelease !== false ||
    !Number.isFinite(Date.parse(release.published_at)) ||
    !Array.isArray(release.assets)
  ) {
    throw new Error(`published Stable identity changed for ${host.tag}`);
  }
  const bound = [host.archive, host.checksum].map((expected) => {
    const matches = release.assets.filter(
      (asset) => asset?.id === expected.id || asset?.name === expected.name,
    );
    const [asset] = matches;
    const url = `https://github.com/${repository}/releases/download/${host.tag}/${expected.name}`;
    if (
      matches.length !== 1 ||
      asset.id !== expected.id ||
      asset.name !== expected.name ||
      asset.size !== expected.size ||
      asset.digest !== `sha256:${expected.sha256}` ||
      asset.browser_download_url !== url
    ) {
      throw new Error(
        `published Stable asset changed for ${host.tag}/${expected.name}`,
      );
    }
    return asset;
  });
  return { archive: bound[0], checksum: bound[1] };
}

export async function verifySmokeHosts({
  manifest,
  manifestSHA256,
  output,
  provider = githubStableProvider,
}) {
  if (!isDigest(manifestSHA256))
    throw new Error("signed manifest digest is required");
  const hosts = validateSmokeManifest(manifest);
  const target = await realpath(output);
  const status = await stat(target);
  if (
    !status.isDirectory() ||
    (status.mode & 0o077) !== 0 ||
    (await readdir(target)).length
  ) {
    throw new Error("smoke staging must be a private, empty directory");
  }
  const work = await mkdtemp(join(target, ".host-verification-"));
  try {
    for (const slot of slots) {
      const directory = join(work, slot);
      await mkdir(directory, { mode: 0o700 });
      await stageHost(provider, hosts[slot], directory);
    }
    // Do not execute either launcher before both release bindings and binaries verify.
    const evidence = {
      schema: 1,
      repository,
      manifestSHA256,
      floor: manifest.floor,
      predecessor: manifest.predecessor,
      plannedFloorSHA256: manifest.plannedFloorSHA256,
      hosts: {},
    };
    for (const slot of slots) {
      const directory = join(work, slot);
      const stamp = await provider.readStamp(join(directory, "kandev"));
      if (stamp !== hosts[slot].stamp)
        throw new Error(`raw launcher version stamp mismatch: ${slot}`);
      evidence.hosts[slot] = { ...hosts[slot], stamp };
    }
    for (const slot of slots)
      await rename(join(work, slot), join(target, slot));
    await writeFile(
      join(target, "host-evidence.json"),
      `${JSON.stringify(evidence, null, 2)}\n`,
      { flag: "wx", mode: 0o600 },
    );
    return evidence;
  } finally {
    await rm(work, { recursive: true, force: true });
  }
}

async function stageHost(provider, host, directory) {
  const release = await provider.release(host.tag);
  const assets = bindSmokeAssets(release, host);
  await provider.verifyTag(host, directory);
  const archive = join(directory, assets.archive.name),
    checksum = join(directory, assets.checksum.name);
  await provider.download(assets.archive, archive);
  await provider.download(assets.checksum, checksum);
  if (
    (await fileDigest(archive)) !== host.archive.sha256 ||
    (await fileDigest(checksum)) !== host.checksum.sha256
  ) {
    throw new Error(`archive or checksum digest mismatch at ${host.tag}`);
  }
  const declaration = await readFile(checksum, "utf8");
  const line = /^([a-f0-9]{64}) [ *]([^\r\n]+)\r?\n?$/.exec(declaration);
  if (!line || line[1] !== host.archive.sha256 || line[2] !== host.archive.name)
    throw new Error(`invalid archive checksum at ${host.tag}`);
  await extractLauncher(archive, directory);
  if ((await fileDigest(join(directory, "kandev"))) !== host.executableSHA256)
    throw new Error(`executable digest mismatch at ${host.tag}`);
}

const githubStableProvider = {
  async release(tag) {
    const response = await fetch(
      `${api}/repos/${repository}/releases/tags/${encodeURIComponent(tag)}`,
      {
        redirect: "error",
        signal: AbortSignal.timeout(30_000),
        headers: {
          accept: "application/vnd.github+json",
          "x-github-api-version": "2022-11-28",
          ...(process.env.GITHUB_TOKEN
            ? { authorization: `Bearer ${process.env.GITHUB_TOKEN}` }
            : {}),
        },
      },
    );
    if (!response.ok)
      throw new Error(
        `cannot read published Stable tag ${tag} (HTTP ${response.status})`,
      );
    return response.json();
  },
  verifyTag: verifyOfficialTag,
  download: downloadReleaseAsset,
  async readStamp(launcher) {
    const { stdout } = await run(launcher, ["--version"], {
      timeout: 15_000,
      maxBuffer: 16_384,
      env: { PATH: process.env.PATH, HOME: dirname(launcher) },
    });
    return stdout.replace(/\r?\n$/, "");
  },
};

async function verifyOfficialTag(host, directory) {
  const gitdir = join(directory, ".source");
  const keyring = join(directory, ".gpg");
  await mkdir(gitdir, { mode: 0o700 });
  await mkdir(keyring, { mode: 0o700 });
  const env = {
    PATH: process.env.PATH,
    HOME: directory,
    GNUPGHOME: keyring,
    LC_ALL: "C",
    GIT_CONFIG_GLOBAL: "/dev/null",
    GIT_CONFIG_NOSYSTEM: "1",
    GIT_TERMINAL_PROMPT: "0",
  };
  const options = {
    cwd: gitdir,
    env,
    timeout: 120_000,
    maxBuffer: 1024 * 1024,
  };
  const key = join(root, ".github/release-signing-key.asc");
  const publicKeys = (
    await run("gpg", ["--batch", "--with-colons", "--show-keys", key], options)
  ).stdout;
  const rows = publicKeys.split("\n");
  const fingerprint = rows
    .find((line) => line.startsWith("fpr:"))
    ?.split(":")[9];
  if (
    rows.filter((line) => line.startsWith("pub:")).length !== 1 ||
    !/^[A-F0-9]{40}$/.test(fingerprint ?? "")
  ) {
    throw new Error("invalid pinned Kandev release tag signing key");
  }
  try {
    await run("gpg", ["--batch", "--import", key], options);
    await run("git", ["init", "--bare", "--quiet"], options);
    const ref = `refs/tags/${host.tag}`;
    await run(
      "git",
      [
        "fetch",
        "--quiet",
        "--depth=1",
        "--no-tags",
        `https://github.com/${repository}.git`,
        `${ref}:${ref}`,
      ],
      options,
    );
    const peeled = (
      await run("git", ["rev-parse", `${ref}^{commit}`], options)
    ).stdout.trim();
    const signature = (await run("git", ["verify-tag", "--raw", ref], options))
      .stderr;
    if (peeled !== host.commit)
      throw new Error(`signed Stable tag commit mismatch at ${host.tag}`);
    verifiedFingerprint(signature, fingerprint);
  } finally {
    await rm(gitdir, { recursive: true, force: true });
    await rm(keyring, { recursive: true, force: true });
  }
}

async function extractLauncher(archive, directory) {
  await run(
    "python3",
    [
      "-c",
      String.raw`
import os, shutil, sys, tarfile
archive, destination = sys.argv[1:]
with tarfile.open(archive, "r:gz") as source:
    for name in ("kandev", "agentctl"):
        members = [member for member in source.getmembers() if member.name == "kandev/bin/" + name]
        if len(members) != 1 or not members[0].isreg() or not (0 < members[0].size <= 250 * 1024 ** 2):
            raise ValueError("unexpected runtime executable member: " + name)
        with source.extractfile(members[0]) as data, open(os.path.join(destination, name), "xb") as out:
            shutil.copyfileobj(data, out)
`,
      archive,
      directory,
    ],
    { timeout: 120_000, maxBuffer: 16_384 },
  );
  for (const name of ["kandev", "agentctl"])
    await chmod(join(directory, name), 0o700);
}

async function main() {
  if (process.platform !== "linux" || process.arch !== "x64")
    throw new Error("this smoke manifest requires a Linux x64 runner");
  const { values } = parseArgs({
    options: { manifest: { type: "string" }, output: { type: "string" } },
  });
  if (!values.manifest || !values.output)
    throw new Error("--manifest and --output are required");
  const key = await loadEvidenceKey(
    process.env.SSO_SMOKE_SIGNING_KEY,
    process.env.SSO_SMOKE_SIGNING_KEY_SHA256,
  );
  const { document, digest } = verifiedEvidence(
    await readFile(values.manifest, "utf8"),
    key,
    "sso-smoke-hosts",
  );
  await verifySmokeHosts({
    manifest: document,
    manifestSHA256: digest,
    output: values.output,
  });
}

if (
  process.argv[1] &&
  pathToFileURL(resolve(process.argv[1])).href === import.meta.url
) {
  main().catch((error) => {
    console.error(`SSO smoke hosts: ${error.message}`);
    process.exitCode = 1;
  });
}
