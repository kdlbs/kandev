import { buildIndex, parsePluginsYaml } from "./build-index.mjs";
import { isCommit, sha256 } from "../scripts/release/signed-evidence.mjs";

// The caller obtains allowlist bytes at the protected default branch after
// entering the publish slot. The independent journal rechecks the branch,
// uploaded artifact and run attempt before granting a single create.
export async function publishPages({
  journal,
  grant,
  allowlist,
  upload,
  create,
  verifyPackage,
  buildEntryFn,
}) {
  const start = journal.head();
  if (
    (start.mode !== "open" && start.mode !== "recovery") ||
    start.owner ||
    start.intent
  ) {
    throw new Error(
      "Pages publication is closed or a prior sender retains authority",
    );
  }
  if (!isCommit(allowlist.revision) || !Buffer.isBuffer(allowlist.bytes))
    throw new Error("missing protected allowlist revision");
  const prior = await journal.baseline();
  const result = await buildIndex(
    parsePluginsYaml(allowlist.bytes.toString("utf8")),
    {
      priorDocument: prior?.document,
      reconcilePublication: true,
      verifyPackage,
      buildEntryFn,
    },
  );
  if (!result.publishable)
    return { state: "preserved", errors: result.fatalErrors };
  const indexBytes = Buffer.from(`${JSON.stringify(result.document)}\n`);
  const admitted = await journal.admit(start.version, grant);
  const uploaded = await upload({
    sender: admitted.owner,
    allowlistRevision: allowlist.revision,
    indexBytes,
    allowlistBytes: allowlist.bytes,
  });
  const reserved = await journal.reserve(
    admitted.version,
    grant,
    uploaded.artifactID,
  );
  const binding = reserved.intent.binding;
  if (
    binding.allowlistRevision !== allowlist.revision ||
    binding.allowlistSHA256 !== sha256(allowlist.bytes) ||
    binding.indexSHA256 !== sha256(indexBytes)
  )
    throw new Error("uploaded Pages snapshots differ from the built catalog");
  const permission = await journal.permitCreate(reserved.version, grant);
  const deployment = await create(binding);
  const acknowledged = await journal.acknowledge(
    permission.version,
    grant,
    deployment.handle,
  );
  return {
    state: "acknowledged",
    attempt: acknowledged.intent,
    version: acknowledged.version,
  };
}
