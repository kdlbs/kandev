import { createPublicKey, verify } from "node:crypto";
import { isCommit } from "./signed-evidence.mjs";

const issuer = "https://token.actions.githubusercontent.com";
const id = (value) =>
  typeof value === "string" && /^[1-9]\d{0,30}$/.test(value);
const gitTag = /^refs\/tags\/v(?:0|[1-9]\d*)\.(?:0|[1-9]\d*)\.(?:0|[1-9]\d*)$/;

function decodePart(part) {
  const data = Buffer.from(part, "base64url");
  if (!data.length || data.toString("base64url") !== part)
    throw new Error("malformed Actions identity token");
  return data;
}

function verifiedClaims(token, jwks, audience, now) {
  if (typeof token !== "string" || token.length > 32_768)
    throw new Error("invalid Actions identity token");
  const parts = token.split(".");
  if (parts.length !== 3) throw new Error("invalid Actions identity token");
  const header = JSON.parse(decodePart(parts[0]).toString("utf8"));
  const matches = jwks?.keys?.filter(
    (key) => key.kid === header.kid && key.kty === "RSA" && key.use === "sig",
  );
  if (
    header.alg !== "RS256" ||
    typeof header.kid !== "string" ||
    matches?.length !== 1 ||
    !verify(
      "RSA-SHA256",
      Buffer.from(`${parts[0]}.${parts[1]}`),
      createPublicKey({ format: "jwk", key: matches[0] }),
      decodePart(parts[2]),
    )
  ) {
    throw new Error("unverified GitHub Actions identity");
  }
  const signed = JSON.parse(decodePart(parts[1]).toString("utf8"));
  if (
    signed.iss !== issuer ||
    signed.aud !== audience ||
    !Number.isSafeInteger(signed.exp) ||
    !Number.isSafeInteger(signed.nbf) ||
    !Number.isSafeInteger(signed.iat) ||
    signed.iat > now ||
    signed.nbf > now ||
    signed.exp <= now ||
    signed.exp - signed.iat > 600 ||
    typeof signed.jti !== "string" ||
    !/^[A-Za-z0-9._:-]{1,128}$/.test(signed.jti)
  ) {
    throw new Error("expired or unscoped GitHub Actions identity");
  }
  return signed;
}

export function authorizeActionsRelease({
  token,
  jwks,
  audience,
  roles,
  operation,
  repositoryID,
  destination,
  now = Math.floor(Date.now() / 1000),
}) {
  if (!audience || !id(repositoryID))
    throw new Error("invalid release authority configuration or destination");
  const job = verifiedClaims(token, jwks, audience, now);
  if (
    !id(job.repository_id) ||
    !id(job.run_id) ||
    !id(job.run_attempt) ||
    !id(job.actor_id) ||
    !isCommit(job.workflow_sha) ||
    !isCommit(job.job_workflow_sha)
  )
    throw new Error("Actions identity lacks exact role and attempt claims");
  const selected = roles.filter(
    (role) =>
      role.callerRepositoryID === job.repository_id &&
      role.repositoryID === repositoryID &&
      role.callerRef === job.workflow_ref &&
      role.callerSHA === job.workflow_sha &&
      role.roleRef === job.job_workflow_ref &&
      role.roleSHA === job.job_workflow_sha &&
      role.events.includes(job.event_name) &&
      role.operations.includes(operation) &&
      (role.target === "stable-tag"
        ? gitTag.test(job.ref) && job.ref === `refs/tags/${destination}`
        : job.ref === role.protectedRef),
  );
  if (selected.length !== 1)
    throw new Error(
      "Actions caller or pinned reusable release role is not admitted",
    );
  const [role] = selected;
  return {
    role: role.name,
    principal: `${job.repository_id}:${job.actor_id}`,
    repositoryID,
    runID: job.run_id,
    runAttempt: job.run_attempt,
    requestID: job.jti,
    operation,
    destination,
  };
}

export async function fetchActionsSigningKeys() {
  const response = await fetch(`${issuer}/.well-known/jwks`, {
    redirect: "error",
    signal: AbortSignal.timeout(10_000),
  });
  if (!response.ok)
    throw new Error("GitHub Actions signing keys are unavailable");
  return response.json();
}