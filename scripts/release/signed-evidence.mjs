import { createHash, createPublicKey, verify } from "node:crypto";
import { createReadStream } from "node:fs";
import { readFile } from "node:fs/promises";

export const sha256 = (bytes) =>
  createHash("sha256").update(bytes).digest("hex");
export const isDigest = (value) =>
  typeof value === "string" && /^[a-f0-9]{64}$/.test(value);
export const isCommit = (value) =>
  typeof value === "string" && /^[a-f0-9]{40}$/.test(value);
export const stableVersion = (value) =>
  typeof value === "string" &&
  /^(?:0|[1-9]\d*)\.(?:0|[1-9]\d*)\.(?:0|[1-9]\d*)$/.test(value);

export async function fileDigest(path) {
  const hash = createHash("sha256");
  for await (const chunk of createReadStream(path)) hash.update(chunk);
  return hash.digest("hex");
}

export async function loadEvidenceKey(path, fingerprint) {
  if (!path || !isDigest(fingerprint))
    throw new Error(
      "a configured evidence key and pinned key fingerprint are required",
    );
  const key = createPublicKey(await readFile(path));
  if (
    key.asymmetricKeyType !== "ed25519" ||
    sha256(key.export({ type: "spki", format: "der" })) !== fingerprint
  ) {
    throw new Error(
      "evidence key does not match the pinned Ed25519 fingerprint",
    );
  }
  return key;
}

function decodeBase64(value) {
  if (typeof value !== "string")
    throw new Error("missing signed evidence field");
  const bytes = Buffer.from(value, "base64");
  if (!bytes.length || bytes.toString("base64") !== value)
    throw new Error("non-canonical signed evidence encoding");
  return bytes;
}

export function verifiedEvidence(text, key, kind) {
  const envelope = JSON.parse(text);
  const payload = decodeBase64(envelope.payload);
  const signature = decodeBase64(envelope.signature);
  if (signature.length !== 64 || !verify(null, payload, key, signature))
    throw new Error("invalid evidence signature");
  const document = JSON.parse(payload.toString("utf8"));
  if (document?.schema !== 1 || document.kind !== kind)
    throw new Error(`expected ${kind} evidence`);
  return { document, digest: sha256(payload) };
}
