import assert from "node:assert/strict";
import { generateKeyPairSync, sign } from "node:crypto";
import test from "node:test";
import { pluginQualification } from "./plugin-qualification.mjs";
import { sha256 } from "./signed-evidence.mjs";

const team = generateKeyPairSync("ed25519");
const operator = generateKeyPairSync("ed25519");
const repository = "kdlbs/kandev-plugin-oidc";
const artifactID = "20";
const sourceCommit = "a".repeat(40);
const tag = "v0.1.0";
const archive = Buffer.from("protected staged artifact bytes");
const archiveSHA256 = sha256(archive);
const minimum = "0.120.0";
const now = Date.parse("2026-11-28T15:00:00Z");

function signed(kind, doc, signer = team) {
  const payload = Buffer.from(JSON.stringify({ kind, schema: 1, ...doc }));
  return JSON.stringify({
    payload: payload.toString("base64"),
    signature: sign(null, payload, signer.privateKey).toString("base64"),
  });
}

function fixture() {
  const floorBytes = Buffer.from(
    JSON.stringify({
      schema: 1,
      id: "planned-sso",
      firstStableVersion: minimum,
    }),
  );
  const floorSHA256 = sha256(floorBytes);
  const approval = signed("oidc-release-approval", {
    artifactID,
    sourceCommit,
    archiveSHA256,
    floorSHA256,
    repository,
    tag,
    minimum,
    expiresAt: "2026-11-28T16:00:00Z",
  });
  const request = { approval, artifactID };
  const claim = (slot, fields = {}, signer = operator) =>
    signed(
      "sso-browser-smoke",
      {
        slot,
        artifactID,
        sourceCommit,
        destination: tag,
        archiveSHA256,
        ...fields,
      },
      signer,
    );
  const staged = {
    artifactID,
    sourceCommit,
    archive: Buffer.from(archive),
    floorBytes,
    floorSignature: sign(null, floorBytes, team.privateKey),
    receipt: {
      artifactID,
      sourceCommit,
      archiveSHA256,
      repository,
      floor: { id: "planned-sso", sha256: floorSHA256, minimum },
    },
    hostEnvelope: signed("sso-smoke-hosts", { floor: minimum }),
    smokeEnvelopes: Object.fromEntries(
      ["v2", "pre-v2", "authentik"].map((slot) => [slot, claim(slot)]),
    ),
  };
  const qualify = pluginQualification({
    releaseTeam: team.publicKey,
    smokeOperator: operator.publicKey,
    now: () => now,
    async readStaged(id) {
      assert.deepEqual(id, { repository, artifactID });
      return staged;
    },
    async verifyPackage(bytes) {
      assert.deepEqual(bytes, archive);
      return { sha256: sha256(bytes) };
    },
  });
  return { request, staged, qualify, claim };
}

test("qualification binds independently signed smoke and floor to the byte-exact staged artifact", async () => {
  const { qualify, request } = fixture();
  const { qualification, manifests } = await qualify(request, archive);
  assert.equal(qualification.artifactID, artifactID);
  assert.equal(manifests.package.sha256, archiveSHA256);
  assert.equal(manifests.stagedFloor.minimum, minimum);
  assert.equal(manifests.smoke.v2.artifactID, artifactID);
  assert.equal(manifests.smoke.authentik.destination, tag);
});

test("approval cannot substitute a signed wrong artifact, wrong smoke role, or changed floor", async () => {
  const stagedBytes = fixture();
  stagedBytes.staged.archive = Buffer.from("other bytes");
  await assert.rejects(
    stagedBytes.qualify(stagedBytes.request, archive),
    /read-back differs/,
  );
  const wrongSmoke = fixture();
  wrongSmoke.staged.smokeEnvelopes.v2 = wrongSmoke.claim("v2", {
    artifactID: "21",
  });
  await assert.rejects(
    wrongSmoke.qualify(wrongSmoke.request, archive),
    /does not bind this artifact/,
  );
  wrongSmoke.staged.smokeEnvelopes.v2 = wrongSmoke.claim("v2", {}, team);
  await assert.rejects(
    wrongSmoke.qualify(wrongSmoke.request, archive),
    /signature/,
  );
  const floor = fixture();
  floor.staged.floorBytes = Buffer.from("another floor");
  floor.staged.floorSignature = sign(
    null,
    floor.staged.floorBytes,
    team.privateKey,
  );
  await assert.rejects(
    floor.qualify(floor.request, archive),
    /signed compatibility floor/,
  );
});
