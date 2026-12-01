import assert from "node:assert/strict";
import test from "node:test";
import { qualifyReleaseAuthority } from "./verify-release-authority-preflight.mjs";
import { sha256 } from "./signed-evidence.mjs";

const now = Date.parse("2026-11-28T15:00:00Z");
const time = new Date(now).toISOString();
const main = "c".repeat(40);
const scope = {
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
    "other-admitted-writer.operation",
  ],
  "kdlbs/kandev-plugin-oidc": [
    "oidc-tag.sign",
    "oidc-draft.create",
    "oidc-asset.upload",
    "oidc-draft.finalize",
  ],
};

function exactChecks(head, offset) {
  const workflow = [
    "backend-tests.yml",
    "frontend-tests.yml",
    "e2e-tests.yml",
    "architecture-lint.yml",
    "lint-action-pinning.yml",
    "lint-harness-files.yml",
    "pr-docs.yml",
  ];
  return {
    head,
    checks: workflow.map((name, i) => ({
      workflow: name,
      head: i === 6 ? main : head,
      conclusion: "success",
      prNumber: 14,
      event:
        i === 6 ? "workflow_dispatch" : i % 2 === 0 ? "push" : "pull_request",
      runID: offset + i,
    })),
  };
}

function fixture(phase = "pre-lock") {
  const preflightSHA256 = sha256("preflight");
  const freezeID = "approval-hold";
  const operations = Object.entries(scope);
  const repositoryIDs = Object.fromEntries(
    operations.map(([repo], n) => [repo, n + 21]),
  );
  const displacedWriters = operations.map(([repository, operation], i) => ({
    repository,
    repositoryID: repositoryIDs[repository],
    principal: `legacy-writer-${i}`,
    credentialEpoch: sha256(`displaced-${i}`),
    operations: operation,
  }));
  const roles = displacedWriters.map((writer, i) => ({
    role: `replacement-role-${i}`,
    repository: writer.repository,
    ref: "refs/heads/main",
    callerWorkflow: `.github/workflows/release-${i}.yml`,
    roleWorkflow: `.github/workflows/broker-role-${i}.yml`,
    callerSHA: "b".repeat(40),
    roleSHA: "d".repeat(40),
    operations: writer.operations,
  }));
  const sets = [
    "completion",
    "fencing",
    "lostResponseCorrelation",
    "terminalNonCreation",
  ];
  const proofs = displacedWriters.flatMap((writer, n) =>
    writer.operations.map((operation) => ({
      ...writer,
      operation,
      role: roles[n].role,
      ...Object.fromEntries(
        sets.map((outcome) => {
          const handle = `${writer.principal}/${operation}/${outcome}`;
          return [
            outcome,
            {
              result: "passed",
              provenBy: "independent-provider",
              providerEvidenceSHA256: sha256(handle),
              providerEvidenceID: handle,
              preSendIntentSHA256: sha256(operation),
              discardedEntireResponse: true,
            },
          ];
        }),
      ),
    })),
  );
  const beforeGrants = displacedWriters.map(
    ({ operations: _ops, ...writer }) => ({
      ...writer,
      scopes: ["contents:write"],
    }),
  );
  const successorGrants = beforeGrants.map((grant, i) => ({
    ...grant,
    principal: `protected-app-${i}`,
    credentialEpoch: sha256(`admitted-${i}`),
  }));
  const attempt = {
    ...beforeGrants[0],
    attemptID: "provider-job-1",
    intentSHA256: sha256("intent"),
    providerEvidenceSHA256: sha256("callback"),
  };
  const authPolicy = { authorityFrozen: true, promotionAdmission: "closed" };
  const successorPolicy = {
    ...authPolicy,
    legacyAdmission: "denied",
    legacyFullRerunDenied: true,
    legacyPartialRerunDenied: true,
    administrationReadAppSeparate: true,
    policyHold: true,
  };
  const base = { freezeID, repositoryIDs, complete: true, capturedAt: time };
  const before = {
    ...base,
    grants: beforeGrants,
    attempts: [
      { ...attempt, status: "admitted", reconciliationAvailable: true },
    ],
    policy: authPolicy,
  };
  const after = {
    ...base,
    grants: successorGrants,
    attempts: [
      {
        ...attempt,
        status: "completed",
        providerTerminal: true,
        credentialFenced: true,
      },
    ],
    policy: successorPolicy,
  };
  const authorization = {
    issuedAt: time,
    decision: "approve-cutover",
    preflightSHA256,
    freezeID,
  };
  const pre = {
    issuedAt: time,
    freezeID,
    repositoryIDs,
    before,
    successorPolicy,
    successorGrants,
    replacementRoles: roles,
    displacedWriters,
    operationProofs: proofs,
    runtimePinProof: {
      branch: "automation/update-managed-runtime-pins",
      merged: false,
      legacyGrantDenied: true,
      prNumber: 14,
      trustedMainSHA: main,
      initial: exactChecks("1".repeat(40), 100),
      refresh: exactChecks("2".repeat(40), 110),
    },
  };
  return {
    phase,
    pre,
    preSHA256: preflightSHA256,
    authorization,
    now,
    live: structuredClone({
      ...(phase === "pre-lock" ? before : after),
      phase,
      observedAt: time,
      displacedWriters,
    }),
    drain: { after, preflightSHA256, freezeID },
  };
}

test("pre-lock checks independently observed writes, full operation matrix, and maintainer authorization", () => {
  const good = fixture();
  assert.equal(qualifyReleaseAuthority(good).phase, "pre-lock");
  const drift = fixture();
  drift.live.grants[0].credentialEpoch = sha256(
    "unexpected rotation without a request",
  );
  assert.throws(() => qualifyReleaseAuthority(drift), /credential epoch drift/);
  const missing = fixture();
  missing.pre.operationProofs.pop();
  assert.throws(() => qualifyReleaseAuthority(missing), /proof matrix differs/);
  const lost = fixture();
  lost.pre.operationProofs[0].lostResponseCorrelation.discardedEntireResponse = false;
  assert.throws(
    () => qualifyReleaseAuthority(lost),
    /without the provider response/,
  );
  const unrelated = fixture();
  unrelated.authorization.preflightSHA256 = sha256("different evidence");
  assert.throws(
    () => qualifyReleaseAuthority(unrelated),
    /authorization.*does not bind/,
  );
});

test("stale synthetic-merge or duplicate runtime-pin checks do not qualify", () => {
  const merged = fixture();
  merged.pre.runtimePinProof.refresh.checks[0].head = "f".repeat(40);
  assert.throws(() => qualifyReleaseAuthority(merged), /exact trusted head/);
  const duplicate = fixture();
  duplicate.pre.runtimePinProof.initial.checks.push(
    duplicate.pre.runtimePinProof.initial.checks[0],
  );
  assert.throws(
    () => qualifyReleaseAuthority(duplicate),
    /duplicate runtime-pin check/,
  );
});

test("post-lock rechecks successor grants, new attempts, and credential drain", () => {
  const good = fixture("post-lock");
  assert.equal(qualifyReleaseAuthority(good).phase, "post-lock");
  const added = fixture("post-lock");
  added.live.attempts.push({
    ...added.live.attempts[0],
    attemptID: "late-job",
  });
  assert.throws(
    () => qualifyReleaseAuthority(added),
    /attempt delta is unresolved/,
  );
  const unfenced = fixture("post-lock");
  unfenced.live.attempts[0].credentialFenced = false;
  assert.throws(
    () => qualifyReleaseAuthority(unfenced),
    /still has provider authority/,
  );
  const drift = fixture("post-lock");
  drift.live.grants[0].principal = "unexpected-app";
  assert.throws(
    () => qualifyReleaseAuthority(drift),
    /successor grants differ/,
  );
});