import { randomBytes } from "node:crypto";
import {
  sha256,
  verifiedEvidence,
} from "../scripts/release/signed-evidence.mjs";
import { readResponseBytes } from "./build-index.mjs";

const limit = 60 * 1024 ** 2;

export function pagesObserver({
  origin,
  credential,
  key,
  fetchResponse = fetch,
  now = Date.now,
}) {
  const base = new URL(origin);
  if (
    base.protocol !== "https:" ||
    base.origin !== origin ||
    !credential ||
    key?.asymmetricKeyType !== "ed25519"
  ) {
    throw new Error("a protected Pages read-only observer is required");
  }
  return async (kind, input) => {
    const request = JSON.stringify({
      kind,
      input,
      challenge: randomBytes(32).toString("hex"),
    });
    const response = await fetchResponse(
      new URL("/v1/pages/observation", base),
      {
        method: "POST",
        redirect: "error",
        signal: AbortSignal.timeout(30_000),
        body: request,
        headers: {
          authorization: `Bearer ${credential}`,
          "content-type": "application/json",
          accept: "application/json",
        },
      },
    );
    if (!response.ok)
      throw new Error(
        `independent Pages observation denied (HTTP ${response.status})`,
      );
    const { document, digest } = verifiedEvidence(
      (await readResponseBytes(response, limit)).toString("utf8"),
      key,
      "pages-observation",
    );
    const age = now() - Date.parse(document.observedAt);
    if (
      document.requestSHA256 !== sha256(request) ||
      !(age >= 0 && age <= 120_000)
    )
      throw new Error("stale or unbound Pages observation");
    const evidence = { ...document.fact, receiptSHA256: digest };
    if (kind === "uploaded-snapshots") {
      evidence.indexBytes = Buffer.from(document.fact.indexBytes, "base64");
      evidence.allowlistBytes = Buffer.from(
        document.fact.allowlistBytes,
        "base64",
      );
    }
    return evidence;
  };
}
