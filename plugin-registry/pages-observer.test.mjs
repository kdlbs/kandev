import assert from "node:assert/strict";
import { generateKeyPairSync, sign } from "node:crypto";
import test from "node:test";
import { sha256 } from "../scripts/release/signed-evidence.mjs";
import { pagesObserver } from "./pages-observer.mjs";

const now = Date.parse("2026-11-28T15:00:00Z");
const { publicKey, privateKey } = generateKeyPairSync("ed25519");
const origin = "https://disposable-observer.invalid";

function envelope(record) {
  const payload = Buffer.from(JSON.stringify(record));
  return JSON.stringify({
    payload: payload.toString("base64"),
    signature: sign(null, payload, privateKey).toString("base64"),
  });
}

test("observer signs the precise challenged action and permits no later replay", async () => {
  let response;
  const observe = pagesObserver({
    origin,
    credential: "read-only",
    key: publicKey,
    now: () => now,
    async fetchResponse(url, { body, headers, redirect }) {
      assert.equal(url.href, `${origin}/v1/pages/observation`);
      assert.equal(headers.authorization, "Bearer read-only");
      assert.equal(redirect, "error");
      const { challenge, input, kind } = JSON.parse(body);
      assert.match(challenge, /^[0-9a-f]{64}$/);
      assert.equal(kind, "uploaded-snapshots");
      assert.equal(input.artifactID, "21");
      response ??= envelope({
        kind: "pages-observation",
        schema: 1,
        observedAt: new Date(now).toISOString(),
        requestSHA256: sha256(body),
        fact: {
          indexBytes: Buffer.from("index").toString("base64"),
          allowlistBytes: Buffer.from("allowlist").toString("base64"),
        },
      });
      return new Response(response);
    },
  });
  const result = await observe("uploaded-snapshots", { artifactID: "21" });
  assert.equal(result.indexBytes.toString(), "index");
  assert.equal(result.allowlistBytes.toString(), "allowlist");
  await assert.rejects(
    observe("uploaded-snapshots", { artifactID: "21" }),
    /unbound/,
  );
});

test("protected observer cannot be replaced with a non-HTTPS or stale observation", async () => {
  assert.throws(
    () =>
      pagesObserver({
        origin: "http://disposable-observer.invalid",
        credential: "read-only",
        key: publicKey,
      }),
    /read-only observer/,
  );
  const observe = pagesObserver({
    origin,
    credential: "read-only",
    key: publicKey,
    now: () => now,
    async fetchResponse(_url, { body }) {
      return new Response(
        envelope({
          kind: "pages-observation",
          schema: 1,
          observedAt: new Date(now - 121_000).toISOString(),
          requestSHA256: sha256(body),
          fact: { current: true },
        }),
      );
    },
  });
  await assert.rejects(observe("served-baseline", { receipt: {} }), /stale/);
});
