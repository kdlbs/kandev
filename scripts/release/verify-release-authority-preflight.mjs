#!/usr/bin/env node
import { randomBytes } from "node:crypto";
import { readFile } from "node:fs/promises";
import { resolve } from "node:path";
import { pathToFileURL } from "node:url";
import { isDeepStrictEqual, parseArgs } from "node:util";
import {
  isCommit,
  isDigest,
  loadEvidenceKey,
  verifiedEvidence,
} from "./signed-evidence.mjs";

const repos = ["kdlbs/kandev", "kdlbs/kandev-plugin-oidc"];
const outcomes = [
  "completion",
  "fencing",
  "lostResponseCorrelation",
  "terminalNonCreation",
];
const runtimeChecks = [
  "backend-tests.yml",
  "frontend-tests.yml",
  "e2e-tests.yml",
  "architecture-lint.yml",
  "lint-action-pinning.yml",
  "lint-harness-files.yml",
];
const existingOperations = {
  "kdlbs/kandev": [
    "stale-release-branch.delete",
    "stale-release-pr.close",
    "release-branch.push",
    "release-pr.create",
    "release-pr.merge",
    "release-tag.sign",
    "stable-draft.create",
    "stable-asset.upload",
    "stable-assets.upload-multiple",
    "stable-draft.finalize",
    "stable-backfill.run",
    "sdk-draft.create",
    "sdk-asset.upload",
    "sdk-tag.sign",
    "sdk-draft.finalize",
    "runtime-pin-branch.push",
    "runtime-pin-pr.create",
    "runtime-pin-pr.refresh",
  ],
  "kdlbs/kandev-plugin-oidc": [
    "oidc-tag.sign",
    "oidc-draft.create",
    "oidc-asset.upload",
    "oidc-draft.finalize",
  ],
};

function invariant(ok, message) {
  if (!ok) throw new Error(message);
}

function match(left, right, message) {
  invariant(isDeepStrictEqual(left, right), message);
}

function uniqueRows(list, selector, description) {
  invariant(Array.isArray(list), `missing ${description} records`);
  const map = new Map();
  for (const row of list) {
    invariant(row && typeof row === "object", `invalid ${description} record`);
    const key = selector(row);
    invariant(
      key && !map.has(key),
      `invalid or duplicate ${description}: ${key}`,
    );
    map.set(key, row);
  }
  return map;
}

function fresh(timestamp, now, maxSeconds, description) {
  const issued = Date.parse(timestamp);
  invariant(
    Number.isFinite(issued) &&
      issued <= now &&
      now - issued <= maxSeconds * 1000,
    `${description} is stale or future-dated`,
  );
}

function verifyIdentityEpoch(row, description) {
  invariant(
    repos.includes(row.repository) &&
      Number.isSafeInteger(row.repositoryID) &&
      row.repositoryID > 0 &&
      typeof row.principal === "string" &&
      row.principal.length > 0 &&
      isDigest(row.credentialEpoch),
    `invalid ${description} identity or epoch`,
  );
}

const writerKey = (row) =>
  JSON.stringify([row.repository, row.principal, row.credentialEpoch]);
const operationKey = (row) =>
  JSON.stringify([
    row.repository,
    row.principal,
    row.credentialEpoch,
    row.operation,
  ]);

function verifyDisplacedOperations(pre) {
  const legacy = uniqueRows(pre.displacedWriters, writerKey, "legacy writer");
  const displaced = new Set();
  const proofMatrix = new Set();
  for (const row of legacy.values()) {
    verifyIdentityEpoch(row, "legacy writer");
    invariant(
      row.repositoryID === pre.repositoryIDs[row.repository] &&
        Array.isArray(row.operations) &&
        row.operations.length > 0 &&
        new Set(row.operations).size === row.operations.length,
      "legacy writer has no unique provider-derived operation inventory",
    );
    for (const operation of row.operations) {
      invariant(
        typeof operation === "string" && operation.length > 0,
        "invalid displaced operation",
      );
      displaced.add(`${row.repository}/${operation}`);
      proofMatrix.add(operationKey({ ...row, operation }));
    }
  }
  for (const repository of repos) {
    for (const operation of existingOperations[repository])
      invariant(
        displaced.has(`${repository}/${operation}`),
        `missing displaced operation ${repository}/${operation}`,
      );
  }
  return proofMatrix;
}

function verifyProofMatrix(pre, expected) {
  const mappedRoles = uniqueRows(
    pre.replacementRoles,
    ({ role }) => role,
    "replacement role",
  );
  for (const role of mappedRoles.values()) {
    invariant(
      repos.includes(role.repository) &&
        typeof role.callerWorkflow === "string" &&
        typeof role.roleWorkflow === "string" &&
        role.callerWorkflow !== role.roleWorkflow &&
        role.ref === "refs/heads/main" &&
        isCommit(role.callerSHA) &&
        isCommit(role.roleSHA) &&
        Array.isArray(role.operations) &&
        role.operations.length > 0 &&
        new Set(role.operations).size === role.operations.length,
      "invalid pinned replacement role",
    );
  }
  const usedEvidence = new Set();
  const proofs = uniqueRows(
    pre.operationProofs,
    operationKey,
    "displaced operation proof",
  );
  match(
    [...proofs.keys()].sort(),
    [...expected].sort(),
    "replacement proof matrix differs from the displaced writer inventory",
  );
  for (const proof of proofs.values()) {
    invariant(
      proof.repositoryID === pre.repositoryIDs[proof.repository],
      "matrix repository identity changed",
    );
    const role = mappedRoles.get(proof.role);
    invariant(
      role?.repository === proof.repository &&
        role.operations.includes(proof.operation),
      "matrix row has no matching replacement role",
    );
    for (const name of outcomes) {
      const p = proof[name];
      invariant(
        p?.result === "passed" &&
          isDigest(p.providerEvidenceSHA256) &&
          typeof p.providerEvidenceID === "string" &&
          p.providerEvidenceID.length > 0 &&
          !usedEvidence.has(p.providerEvidenceID) &&
          p.provenBy === "independent-provider",
        `missing independent proof: ${proof.operation}/${name}`,
      );
      if (
        name === "lostResponseCorrelation" ||
        name === "terminalNonCreation"
      ) {
        invariant(
          p.discardedEntireResponse === true && isDigest(p.preSendIntentSHA256),
          "proof must use the pre-send intent without the provider response",
        );
      }
      usedEvidence.add(p.providerEvidenceID);
    }
  }
}

function verifyRuntimeChecks(proof) {
  invariant(
    proof?.branch === "automation/update-managed-runtime-pins" &&
      proof.merged === false &&
      proof.legacyGrantDenied === true &&
      Number.isSafeInteger(proof.prNumber) &&
      proof.prNumber > 0 &&
      isCommit(proof.trustedMainSHA) &&
      isCommit(proof.initial?.head) &&
      isCommit(proof.refresh?.head) &&
      proof.initial.head !== proof.refresh.head,
    "missing real scoped runtime-pin writer proof",
  );
  for (const run of [proof.initial, proof.refresh]) {
    const checks = uniqueRows(
      run.checks,
      ({ workflow }) => workflow,
      "runtime-pin check",
    );
    match(
      [...checks.keys()].sort(),
      [...runtimeChecks, "pr-docs.yml"].sort(),
      "runtime-pin check set is incomplete or duplicated",
    );
    const runIDs = new Set();
    for (const check of checks.values()) {
      const doc = check.workflow === "pr-docs.yml";
      invariant(
        check.head === (doc ? proof.trustedMainSHA : run.head) &&
          check.conclusion === "success" &&
          check.prNumber === proof.prNumber &&
          ["push", "pull_request", "workflow_dispatch"].includes(check.event) &&
          (!doc || check.event === "workflow_dispatch") &&
          Number.isSafeInteger(check.runID) &&
          check.runID > 0 &&
          !runIDs.has(check.runID),
        "runtime-pin check is not for the exact trusted head and PR",
      );
      runIDs.add(check.runID);
    }
  }
}

function verifySnapshot(snapshot, pre, now, description) {
  invariant(
    snapshot?.complete === true && snapshot.freezeID === pre.freezeID,
    `${description} has incomplete inventory or wrong freeze`,
  );
  fresh(snapshot.capturedAt, now, 300, description);
  match(
    snapshot.repositoryIDs,
    pre.repositoryIDs,
    `${description} repository identities differ`,
  );
  const grants = uniqueRows(snapshot.grants, writerKey, `${description} grant`);
  for (const grant of grants.values()) {
    verifyIdentityEpoch(grant, `${description} grant`);
    invariant(
      grant.repositoryID === pre.repositoryIDs[grant.repository] &&
        Array.isArray(grant.scopes) &&
        grant.scopes.length > 0,
      `${description} contains a grant without verified scopes`,
    );
  }
  const attempts = uniqueRows(
    snapshot.attempts,
    ({ attemptID }) => attemptID,
    `${description} attempt`,
  );
  for (const attempt of attempts.values()) {
    verifyIdentityEpoch(attempt, `${description} attempt`);
    invariant(
      attempt.repositoryID === pre.repositoryIDs[attempt.repository] &&
        isDigest(attempt.intentSHA256),
      "unbound attempt identity",
    );
    if (attempt.status === "admitted") {
      invariant(
        attempt.reconciliationAvailable === true &&
          isDigest(attempt.providerEvidenceSHA256),
        "admitted attempt lacks retained reconciliation evidence",
      );
    } else {
      invariant(
        ["completed", "not_created", "denied_before_issuance"].includes(
          attempt.status,
        ) &&
          attempt.providerTerminal === true &&
          isDigest(attempt.providerEvidenceSHA256) &&
          attempt.credentialFenced === true,
        "ended attempt is unresolved or sender still has provider authority",
      );
    }
  }
  return { grants, attempts };
}

export function qualifyReleaseAuthority({
  phase,
  pre,
  preSHA256,
  authorization,
  live,
  drain,
  now = Date.now(),
}) {
  invariant(
    phase === "pre-lock" || phase === "post-lock",
    "phase must be pre-lock or post-lock",
  );
  fresh(pre.issuedAt, now, 3600, "pre-lock receipt");
  fresh(live.observedAt, now, 120, "independent provider observation");
  fresh(authorization.issuedAt, now, 3600, "maintainer authorization");
  invariant(
    authorization.preflightSHA256 === preSHA256 &&
      authorization.decision === "approve-cutover" &&
      authorization.freezeID === pre.freezeID &&
      pre.freezeID &&
      live.phase === phase,
    "maintainer authorization or policy freeze does not bind this operation",
  );
  match(
    Object.keys(pre.repositoryIDs ?? {}).sort(),
    [...repos].sort(),
    "release authority scope is not the two approved repositories",
  );
  const ids = repos.map((name) => pre.repositoryIDs[name]);
  invariant(
    new Set(ids).size === 2 &&
      ids.every((id) => Number.isSafeInteger(id) && id > 0),
    "invalid provider repository IDs",
  );
  verifyProofMatrix(pre, verifyDisplacedOperations(pre));
  verifyRuntimeChecks(pre.runtimePinProof);
  const current = verifySnapshot(live, pre, now, "current provider");
  if (phase === "pre-lock") {
    const before = verifySnapshot(pre.before, pre, now, "pre-lock receipt");
    match(
      current.grants,
      before.grants,
      "grant or credential epoch drift before lock",
    );
    match(
      current.attempts,
      before.attempts,
      "attempt drift before lock; reconcile and obtain new authorization",
    );
    const rows = (items) =>
      uniqueRows(items, writerKey, "provider-derived legacy inventory");
    match(
      rows(live.displacedWriters),
      rows(pre.displacedWriters),
      "displaced writer or operation inventory drift before lock",
    );
    for (const writer of pre.displacedWriters)
      invariant(
        current.grants.has(writerKey(writer)),
        "legacy inventory is not backed by a current credential grant",
      );
    invariant(
      live.policy?.authorityFrozen === true &&
        live.policy.promotionAdmission === "closed",
      "promotion or policy changes are not closed during preflight",
    );
    match(
      live.policy,
      pre.before.policy,
      "effective provider policy drift before lock",
    );
    return { phase, preflightSHA256: preSHA256, freezeID: pre.freezeID };
  }
  invariant(
    drain?.preflightSHA256 === preSHA256 && drain.freezeID === pre.freezeID,
    "post-lock drain evidence does not bind the approved receipt",
  );
  const after = verifySnapshot(
    drain.after,
    pre,
    now,
    "post-lock reconciliation",
  );
  const successor = uniqueRows(
    pre.successorGrants,
    writerKey,
    "approved successor grant",
  );
  match(
    current.grants,
    successor,
    "effective successor grants differ from the approved set",
  );
  match(current.grants, after.grants, "recorded post-lock grants are stale");
  match(
    current.attempts,
    after.attempts,
    "post-lock attempt delta is unresolved",
  );
  const former = uniqueRows(
    pre.before.attempts,
    ({ attemptID }) => attemptID,
    "pre-lock attempt",
  );
  for (const id of former.keys())
    invariant(
      current.attempts.has(id),
      "post-lock inventory omitted a pre-lock attempt",
    );
  for (const attempt of current.attempts.values())
    invariant(attempt.status !== "admitted", "post-lock writer not drained");
  match(
    live.policy,
    pre.successorPolicy,
    "effective successor policy differs from approved policy",
  );
  match(live.policy, drain.after.policy, "recorded post-lock policy is stale");
  invariant(
    live.policy.legacyAdmission === "denied" &&
      live.policy.legacyFullRerunDenied === true &&
      live.policy.legacyPartialRerunDenied === true &&
      live.policy.promotionAdmission === "closed" &&
      live.policy.administrationReadAppSeparate === true &&
      live.policy.policyHold === true,
    "production admission has not established provider denial and the exclusive policy boundary",
  );
  return { phase, preflightSHA256: preSHA256, freezeID: pre.freezeID };
}

async function readFreshObservation(phase, evidenceSHA256, key) {
  const configured = process.env.SSO_RELEASE_VERIFIER_ORIGIN;
  if (!configured)
    throw new Error(
      "protected independent provider observer is not configured",
    );
  const origin = new URL(configured);
  if (
    origin.protocol !== "https:" ||
    origin.origin !== configured ||
    origin.username ||
    origin.password
  )
    throw new Error("invalid provider observer HTTPS origin");
  const challenge = randomBytes(32).toString("hex");
  const endpoint = new URL("/v1/release-authority/observation", origin);
  endpoint.search = new URLSearchParams({
    phase,
    challenge,
    evidence: evidenceSHA256,
  });
  const token = process.env.SSO_RELEASE_VERIFIER_READ_TOKEN;
  if (!token)
    throw new Error("protected observer read credential is not configured");
  const response = await fetch(endpoint, {
    redirect: "error",
    signal: AbortSignal.timeout(30_000),
    headers: {
      accept: "application/json",
      authorization: `Bearer ${token}`,
    },
  });
  if (!response.ok)
    throw new Error(
      `independent provider observation refused (HTTP ${response.status})`,
    );
  const { document } = verifiedEvidence(
    await response.text(),
    key,
    "release-authority-observation",
  );
  invariant(
    document.challenge === challenge &&
      document.preflightSHA256 === evidenceSHA256,
    "stale or unbound provider observation",
  );
  return document;
}

async function main() {
  const { values } = parseArgs({
    options: {
      phase: { type: "string" },
      evidence: { type: "string" },
      "drain-evidence": { type: "string" },
    },
  });
  invariant(
    ["pre-lock", "post-lock"].includes(values.phase) &&
      values.evidence &&
      (values.phase !== "post-lock" || values["drain-evidence"]),
    "phase, evidence, and post-lock drain evidence are required",
  );
  const [evidenceKey, maintainerKey, observerKey] = await Promise.all([
    loadEvidenceKey(
      process.env.SSO_RELEASE_EVIDENCE_KEY,
      process.env.SSO_RELEASE_EVIDENCE_KEY_SHA256,
    ),
    loadEvidenceKey(
      process.env.SSO_RELEASE_MAINTAINER_KEY,
      process.env.SSO_RELEASE_MAINTAINER_KEY_SHA256,
    ),
    loadEvidenceKey(
      process.env.SSO_RELEASE_VERIFIER_KEY,
      process.env.SSO_RELEASE_VERIFIER_KEY_SHA256,
    ),
  ]);
  invariant(
    new Set([
      process.env.SSO_RELEASE_EVIDENCE_KEY_SHA256,
      process.env.SSO_RELEASE_MAINTAINER_KEY_SHA256,
      process.env.SSO_RELEASE_VERIFIER_KEY_SHA256,
    ]).size === 3,
    "evidence, maintainer and observer identities must be independent",
  );
  const pre = verifiedEvidence(
    await readFile(values.evidence, "utf8"),
    evidenceKey,
    "release-authority-preflight",
  );
  invariant(
    process.env.SSO_RELEASE_MAINTAINER_AUTHORIZATION,
    "missing maintainer authorization for the receipt",
  );
  const { document: authorization } = verifiedEvidence(
    await readFile(process.env.SSO_RELEASE_MAINTAINER_AUTHORIZATION, "utf8"),
    maintainerKey,
    "release-authority-authorization",
  );
  const drain = values["drain-evidence"]
    ? verifiedEvidence(
        await readFile(values["drain-evidence"], "utf8"),
        evidenceKey,
        "release-authority-drain",
      ).document
    : undefined;
  const live = await readFreshObservation(
    values.phase,
    pre.digest,
    observerKey,
  );
  const receipt = qualifyReleaseAuthority({
    phase: values.phase,
    pre: pre.document,
    preSHA256: pre.digest,
    authorization,
    drain,
    live,
  });
  console.log(JSON.stringify(receipt));
}

if (
  process.argv[1] &&
  pathToFileURL(resolve(process.argv[1])).href === import.meta.url
) {
  main().catch((error) => {
    console.error(`release authority gate closed: ${error.message}`);
    process.exitCode = 1;
  });
}
