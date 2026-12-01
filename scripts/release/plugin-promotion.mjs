import { isDeepStrictEqual } from "node:util";
import {
  bindSmokeAssets,
  validateSmokeManifest,
} from "../verify-sso-smoke-hosts.mjs";
import {
  isCommit,
  isDigest,
  sha256,
  stableVersion,
} from "./signed-evidence.mjs";

const pluginRepository = "kdlbs/kandev-plugin-oidc";
const providerID = (value) =>
  typeof value === "string" && /^[1-9]\d{0,30}$/.test(value);
const operations = [
  "plugin.promote",
  "plugin.create-draft",
  "plugin.upload-archive",
  "plugin.finalize-draft",
];

function check(ok, message) {
  if (!ok) throw new Error(message);
}

async function checkPublicationState(reader, bindings, hold, hosts) {
  const policy = await reader.policy(hold, bindings);
  check(
    policy?.immutableReleases === true &&
      policy.tagUpdateDenied === true &&
      policy.tagDeletionDenied === true &&
      policy.publisherCannotCreateTag === true &&
      policy.publisherCannotOverridePolicy === true &&
      policy.exclusiveHeld === true &&
      policy.policyHeld === true &&
      policy.policyReadSeparate === true,
    "provider policy or exclusive authority is unavailable",
  );
  const ref = await reader.tag(bindings.destination);
  check(
    ref?.commit === bindings.tagCommit &&
      ref.tag === bindings.destination &&
      ref.signatureVerified === true,
    "protected destination tag is absent or points to a different commit",
  );
  await Promise.all(
    Object.values(hosts).map(async (host) => {
      const [release, tag] = await Promise.all([
        reader.hostRelease(host.tag),
        reader.hostTag(host.tag),
      ]);
      bindSmokeAssets(release, host);
      check(
        tag?.commit === host.commit && tag.signatureVerified === true,
        "published Stable tag binding changed",
      );
    }),
  );
}

function verifyQualification(
  qualification,
  identity,
  request,
  archive,
  manifests,
) {
  const q = qualification;
  check(
    q?.repository === pluginRepository &&
      stableVersion(q.version) &&
      request.destination === `v${q.version}` &&
      request.destination === identity.destination &&
      q.tag === request.destination &&
      isCommit(q.tagCommit) &&
      request.tagCommit === q.tagCommit &&
      q.sourceCommit === q.tagCommit &&
      providerID(q.artifactID) &&
      request.artifactID === q.artifactID &&
      isDigest(q.archiveSHA256) &&
      sha256(archive) === q.archiveSHA256,
    "plugin release approval does not bind this destination, commit and staged archive",
  );
  const hosts = validateSmokeManifest(manifests.hosts);
  check(
    manifests.hostManifestSHA256 === q.hostManifestSHA256 &&
      isDigest(q.hostManifestSHA256) &&
      manifests.hosts.plannedFloorSHA256 === q.floorSHA256 &&
      isDigest(q.floorSHA256) &&
      manifests.hosts.floor === q.minimum &&
      manifests.hosts.predecessor === q.predecessor &&
      manifests.stagedFloor.minimum === q.minimum &&
      manifests.stagedFloor.sha256 === q.floorSHA256 &&
      manifests.package.version === q.version &&
      manifests.package.minimum === q.minimum &&
      manifests.package.repository === pluginRepository &&
      manifests.package.sha256 === q.archiveSHA256,
    "signed host and staged candidate floor, version or archive binding differs",
  );
  const smoke = manifests.smoke;
  for (const [slot, outcome, expected] of [
    ["v2", "signed-in", q.v2Smoke],
    ["pre-v2", "version-rejected", q.preV2Smoke],
  ]) {
    check(
      isDigest(expected?.provenanceSHA256) &&
        smoke[slot]?.sha256 === expected.provenanceSHA256 &&
        smoke[slot].archiveSHA256 === q.archiveSHA256 &&
        smoke[slot].outcome === outcome &&
        smoke[slot].launcherSHA256 === hosts[slot].executableSHA256 &&
        smoke[slot].stamp === hosts[slot].stamp &&
        smoke[slot].hostManifestSHA256 === q.hostManifestSHA256,
      "qualification lacks the verified browser outcomes and exact host bytes",
    );
  }
  check(
    isDigest(q.authentikSmoke?.receiptSHA256) &&
      smoke.authentik?.sha256 === q.authentikSmoke.receiptSHA256 &&
      smoke.authentik.archiveSHA256 === q.archiveSHA256 &&
      smoke.authentik.outcome === "signed-in",
    "qualified archive lacks dedicated Authentik evidence",
  );
  return hosts;
}

// Only the protected authority passes authenticated Actions identity and independently
// verified qualification into this driver. The adapter owns the provider barrier.
export async function publishQualifiedPlugin({
  journal,
  identity,
  request,
  archive,
  qualify,
  reader,
  writer,
}) {
  check(
    journal.head().enabled &&
      identity.operation === "plugin.promote" &&
      Buffer.isBuffer(archive),
    "promotion admission is closed",
  );
  const { qualification, manifests } = await qualify(request, archive);
  const hosts = verifyQualification(
    qualification,
    identity,
    request,
    archive,
    manifests,
  );
  let state = await journal.admit(journal.head().version, identity, operations);
  const hold = state.writer.credentialEpoch;
  const bindings = {
    repositoryID: identity.repositoryID,
    destination: request.destination,
    tagCommit: request.tagCommit,
    archiveSHA256: qualification.archiveSHA256,
    artifactID: request.artifactID,
  };
  let draftID, assetID;
  async function mutate(operation, send, inspect) {
    await checkPublicationState(reader, bindings, hold, hosts);
    if (inspect) await inspect();
    const binding = {
      ...bindings,
      operation,
      draftID: draftID ?? null,
      assetID: assetID ?? null,
    };
    state = await journal.reserve(state.version, hold, binding);
    const handle = await send(binding, hold);
    state = await journal.acknowledge(state.version, hold, handle);
    state = await journal.resolve(state.version, identity);
    check(
      state.receipts.at(-1)?.status === "success",
      `provider did not complete ${operation}`,
    );
    return handle;
  }
  await mutate(operations[1], async (binding, lease) => {
    draftID = await writer.createDraft(binding, lease);
    check(providerID(draftID), "provider did not acknowledge a draft ID");
    return draftID;
  });
  await mutate(operations[2], async (binding, lease) => {
    assetID = await writer.uploadArchive(binding, lease, archive);
    check(providerID(assetID), "provider did not acknowledge an asset ID");
    return assetID;
  });
  await mutate(
    operations[3],
    async (binding, lease) => {
      const final = await writer.finalizeDraft(binding, lease);
      check(
        final === draftID,
        "provider did not acknowledge the original draft at finalization",
      );
      return final;
    },
    async () => {
      const draft = await reader.draft(draftID);
      check(
        isDeepStrictEqual(draft, {
          id: draftID,
          tag: bindings.destination,
          commit: bindings.tagCommit,
          draft: true,
          asset: { id: assetID, sha256: bindings.archiveSHA256 },
        }),
        "draft or uploaded archive differs from immutable approval",
      );
    },
  );
  const verified = await reader.immutableRelease(draftID);
  const result = {
    immutable: true,
    repository: pluginRepository,
    tag: bindings.destination,
    tagCommit: bindings.tagCommit,
    archiveSHA256: bindings.archiveSHA256,
    draftID,
    assetID,
  };
  check(
    isDeepStrictEqual(verified, result),
    "provider did not confirm the exact immutable release",
  );
  return result;
}
