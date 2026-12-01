import assert from "node:assert/strict";
import { generateKeyPairSync, sign } from "node:crypto";
import test from "node:test";
import { authorizeActionsRelease } from "./actions-release-identity.mjs";

const { privateKey, publicKey } = generateKeyPairSync("rsa", {
  modulusLength: 2048,
});
const keyID = "disposable-signer";
const issuer = "https://token.actions.githubusercontent.com";
const jwks = {
  keys: [
    {
      ...publicKey.export({ format: "jwk" }),
      use: "sig",
      kid: keyID,
      alg: "RS256",
    },
  ],
};
const now = 1_800_000_000;

function fixture(trigger = "push") {
  const target = trigger === "push" ? "stable-tag" : "branch";
  const ref = trigger === "push" ? "refs/tags/v1.0.0" : "refs/heads/main";
  const audience = "release-authority.disposable.invalid";
  const role = {
    name: "plugin-publisher",
    callerRepositoryID: "42",
    repositoryID: "42",
    callerRef: `kdlbs/kandev-plugin-oidc/.github/workflows/release.yml@${ref}`,
    callerSHA: "a".repeat(40),
    roleRef: `fixture/control/.github/workflows/publish.yml@${"b".repeat(40)}`,
    roleSHA: "b".repeat(40),
    target,
    protectedRef: ref,
    events: [trigger],
    operations: ["plugin.promote"],
  };
  const claims = {
    iss: issuer,
    aud: audience,
    iat: now - 60,
    nbf: now - 60,
    exp: now + 240,
    jti: "provider-role-id",
    repository_id: "42",
    actor_id: "100",
    event_name: trigger,
    ref,
    run_id: "43",
    run_attempt: "2",
    workflow_ref: role.callerRef,
    workflow_sha: role.callerSHA,
    job_workflow_ref: role.roleRef,
    job_workflow_sha: role.roleSHA,
  };
  function authorize(change = {}, override = {}) {
    const inputs = `${Buffer.from(JSON.stringify({ alg: "RS256", kid: keyID })).toString("base64url")}.${Buffer.from(JSON.stringify({ ...claims, ...change })).toString("base64url")}`;
    const token = `${inputs}.${sign("RSA-SHA256", Buffer.from(inputs), privateKey).toString("base64url")}`;
    return authorizeActionsRelease({
      token,
      jwks,
      audience,
      roles: [role],
      operation: "plugin.promote",
      repositoryID: "42",
      destination: "v1.0.0",
      now,
      ...override,
    });
  }
  return { authorize };
}

for (const trigger of ["push", "workflow_dispatch"]) {
  test(`${trigger} requires the pinned caller and separately pinned reusable job inside the same attempt`, () => {
    const { authorize } = fixture(trigger);
    assert.deepEqual(authorize(), {
      role: "plugin-publisher",
      principal: "42:100",
      repositoryID: "42",
      runID: "43",
      runAttempt: "2",
      requestID: "provider-role-id",
      operation: "plugin.promote",
      destination: "v1.0.0",
    });
    for (const change of [
      {
        job_workflow_ref:
          "fixture/control/.github/workflows/build.yml@refs/heads/main",
      },
      { job_workflow_sha: "c".repeat(40) },
      { workflow_sha: "d".repeat(40) },
      { repository_id: "403" },
      { ref: "refs/heads/untrusted" },
    ]) {
      assert.throws(() => authorize(change), /not admitted/);
    }
    assert.throws(
      () => authorize({}, { operation: "host.withdraw" }),
      /not admitted/,
    );
    assert.throws(() => authorize({}, { repositoryID: "43" }), /not admitted/);
    assert.throws(
      () => authorize({ run_attempt: undefined }),
      /exact role and attempt/,
    );
  });
}

test("wrong tag, audience, signature key and expiry cannot authorize a release", () => {
  const { authorize } = fixture();
  assert.throws(() => authorize({}, { destination: "v1.0.1" }), /not admitted/);
  assert.throws(
    () => authorize({ aud: "other service" }),
    /expired or unscoped/,
  );
  assert.throws(() => authorize({ exp: now }), /expired or unscoped/);
  assert.throws(() => authorize({}, { jwks: { keys: [] } }), /unverified/);
});
