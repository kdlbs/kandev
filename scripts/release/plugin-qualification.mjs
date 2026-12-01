import { verify } from "node:crypto";
import {
  isDigest,
  sha256,
  stableVersion,
  verifiedEvidence,
} from "./signed-evidence.mjs";

function check(ok, message) {
  if (!ok) throw new Error(message);
}

function stagedFloor(staged, key, expected, minimum) {
  const { floorBytes, floorSignature, receipt } = staged;
  check(
    Buffer.isBuffer(floorBytes) &&
      floorBytes.length <= 16_384 &&
      sha256(floorBytes) === expected &&
      Buffer.isBuffer(floorSignature) &&
      floorSignature.length === 64 &&
      verify(null, floorBytes, key, floorSignature),
    "candidate does not bind the independently signed compatibility floor",
  );
  const floor = JSON.parse(floorBytes);
  check(
    floor.schema === 1 &&
      typeof floor.id === "string" &&
      floor.id.length > 0 &&
      floor.id === receipt?.floor?.id &&
      stableVersion(floor.firstStableVersion) &&
      floor.firstStableVersion === minimum &&
      receipt.floor.minimum === minimum &&
      receipt.floor.sha256 === expected,
    "staged candidate receipt differs from the signed compatibility floor",
  );
  return { sha256: expected, minimum };
}

// Read staged bytes by artifact ID through the separate read authority. A
// writable release credential and data supplied by the caller are not proofs.
export function pluginQualification({
  releaseTeam,
  smokeOperator,
  readStaged,
  verifyPackage,
  now = Date.now,
}) {
  check(
    releaseTeam?.asymmetricKeyType === "ed25519" &&
      smokeOperator?.asymmetricKeyType === "ed25519" &&
      !releaseTeam
        .export({ type: "spki", format: "der" })
        .equals(smokeOperator.export({ type: "spki", format: "der" })),
    "independent release-team and smoke keys are required",
  );
  return async (request, archive) => {
    const { document: qualification } = verifiedEvidence(
      request.approval,
      releaseTeam,
      "oidc-release-approval",
    );
    const expires = Date.parse(qualification.expiresAt);
    check(
      Number.isFinite(expires) &&
        expires > now() &&
        isDigest(qualification.archiveSHA256) &&
        sha256(archive) === qualification.archiveSHA256 &&
        qualification.artifactID === request.artifactID,
      "signed qualification expired or does not bind the requested artifact bytes",
    );
    const staged = await readStaged({
      repository: qualification.repository,
      artifactID: qualification.artifactID,
    });
    check(
      staged?.artifactID === qualification.artifactID &&
        staged.sourceCommit === qualification.sourceCommit &&
        staged.receipt?.artifactID === qualification.artifactID &&
        staged.receipt.sourceCommit === qualification.sourceCommit &&
        staged.receipt.repository === qualification.repository &&
        staged.receipt.archiveSHA256 === qualification.archiveSHA256 &&
        Buffer.isBuffer(staged.archive) &&
        staged.archive.equals(archive),
      "independent artifact read-back differs from the release approval",
    );
    const floor = stagedFloor(
      staged,
      releaseTeam,
      qualification.floorSHA256,
      qualification.minimum,
    );
    const { document: hosts, digest: hostManifestSHA256 } = verifiedEvidence(
      staged.hostEnvelope,
      releaseTeam,
      "sso-smoke-hosts",
    );
    const smoke = {};
    for (const slot of ["v2", "pre-v2", "authentik"]) {
      const { document, digest } = verifiedEvidence(
        staged.smokeEnvelopes?.[slot],
        smokeOperator,
        "sso-browser-smoke",
      );
      check(
        document.slot === slot &&
          document.artifactID === qualification.artifactID &&
          document.sourceCommit === qualification.sourceCommit &&
          document.destination === qualification.tag,
        "operator smoke evidence does not bind this artifact, source and destination",
      );
      smoke[slot] = { ...document, sha256: digest };
    }
    const packageInfo = await verifyPackage(archive);
    return {
      qualification,
      manifests: {
        hosts,
        hostManifestSHA256,
        smoke,
        package: packageInfo,
        stagedFloor: floor,
      },
    };
  };
}
