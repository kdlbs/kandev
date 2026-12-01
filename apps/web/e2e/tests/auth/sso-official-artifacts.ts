import { execFileSync } from "node:child_process";
import { createHash, createPublicKey, verify } from "node:crypto";
import { readFileSync, realpathSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import { parse } from "yaml";

export const officialOIDC = "kandev-plugin-oidc";
type HostSlot = "v2" | "pre-v2";
type HostProof = { tag: string; stamp: string; executableSHA256: string; commit: string };
const repository = `kdlbs/${officialOIDC}`;
const hostSlots = ["v2", "pre-v2"] as const;

export function requiredInput(name: string) {
  const value = process.env[name];
  if (!value) throw new Error(`Official-package smoke requires ${name}`);
  return value;
}

const digest = (data: Buffer) => createHash("sha256").update(data).digest("hex");
const fileDigest = (file: string) => digest(readFileSync(file));
const same = (left: unknown, right: unknown, message: string) => {
  if (left !== right) throw new Error(message);
};

function signedHosts() {
  const envelope = JSON.parse(readFileSync(requiredInput("SSO_HOST_MANIFEST"), "utf8")) as {
    payload: string;
    signature: string;
  };
  const payload = Buffer.from(envelope.payload, "base64");
  const key = createPublicKey(readFileSync(requiredInput("SSO_SMOKE_SIGNING_KEY")));
  same(
    digest(key.export({ type: "spki", format: "der" })),
    requiredInput("SSO_SMOKE_SIGNING_KEY_SHA256"),
    "unapproved Stable smoke signing key",
  );
  if (
    key.asymmetricKeyType !== "ed25519" ||
    !verify(null, payload, key, Buffer.from(envelope.signature, "base64"))
  ) {
    throw new Error("host smoke manifest signature is invalid");
  }
  const manifest = JSON.parse(payload.toString("utf8")) as {
    schema: number;
    kind: string;
    repository: string;
    floor: string;
    predecessor: string;
    plannedFloorSHA256: string;
    hosts: Record<HostSlot, HostProof>;
  };
  if (
    manifest.schema !== 1 ||
    manifest.kind !== "sso-smoke-hosts" ||
    manifest.repository !== "kdlbs/kandev"
  ) {
    throw new Error("expected signed official Stable host manifest");
  }
  return { manifest, manifestSHA256: digest(payload) };
}

export function verifyOfficialArtifacts() {
  const { manifest, manifestSHA256 } = signedHosts();
  const binaries = {
    v2: realpathSync(requiredInput("V2_KANDEV")),
    "pre-v2": realpathSync(requiredInput("PRE_V2_KANDEV")),
  };
  const stage = dirname(dirname(binaries.v2));
  const observed = JSON.parse(readFileSync(join(stage, "host-evidence.json"), "utf8")) as {
    manifestSHA256: string;
    hosts: Record<HostSlot, HostProof>;
  };
  same(
    observed.manifestSHA256,
    manifestSHA256,
    "staged hosts were not verified against this manifest",
  );
  for (const slot of hostSlots) {
    same(
      binaries[slot],
      join(stage, slot, "kandev"),
      "binary is outside the verified host staging layout",
    );
    const host = manifest.hosts[slot];
    same(
      observed.hosts[slot].executableSHA256,
      host.executableSHA256,
      "host receipt binary digest mismatch",
    );
    same(observed.hosts[slot].commit, host.commit, "host receipt commit mismatch");
    same(observed.hosts[slot].stamp, host.stamp, "host receipt version stamp mismatch");
    same(
      fileDigest(binaries[slot]),
      host.executableSHA256,
      "verified release executable bytes changed",
    );
    same(
      host.stamp,
      `v${slot === "v2" ? manifest.floor : manifest.predecessor}`,
      "host does not match the signed Stable versions",
    );
  }
  const archive = realpathSync(requiredInput("OIDC_ARCHIVE"));
  const candidate = JSON.parse(readFileSync(requiredInput("SSO_CANDIDATE_RECEIPT"), "utf8")) as {
    schema: number;
    repository: string;
    artifactID: string;
    sourceCommit: string;
    version: string;
    floor: { sha256: string; minimum: string };
    archiveSHA256: string;
  };
  if (
    candidate.schema !== 1 ||
    candidate.repository !== repository ||
    !/^[1-9]\d*$/.test(candidate.artifactID) ||
    !/^[a-f0-9]{40}$/.test(candidate.sourceCommit)
  ) {
    throw new Error("invalid staged candidate provenance");
  }
  same(
    candidate.floor.minimum,
    manifest.floor,
    "staged candidate floor differs from actual Stable floor",
  );
  same(
    candidate.floor.sha256,
    manifest.plannedFloorSHA256,
    "staged candidate refers to another planned compatibility floor",
  );
  same(fileDigest(archive), candidate.archiveSHA256, "official staged package bytes changed");
  const verifier = resolve(__dirname, "../../../../backend/.build/plugin-package-verify");
  execFileSync(verifier, [
    "--archive",
    archive,
    "--expected-id",
    officialOIDC,
    "--expected-version",
    candidate.version,
  ]);
  const releaseManifest = parse(
    execFileSync("tar", ["-xOzf", archive, "manifest.yaml"], {
      encoding: "utf8",
      maxBuffer: 128 * 1024,
    }),
    { maxAliasCount: 0 },
  ) as {
    min_kandev_version: string;
  };
  same(
    releaseManifest.min_kandev_version?.replace(/^v(?=\d)/, ""),
    manifest.floor,
    "archive minimum differs from exact approved Stable floor",
  );
  return { binaries, archive, candidate, manifest, manifestSHA256 };
}
