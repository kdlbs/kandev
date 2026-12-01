import assert from "node:assert/strict";
import test, { afterEach } from "node:test";
import { buildEntry, buildIndex } from "./build-index.mjs";
import { detectReleaseChanges } from "./check-releases.mjs";

const originalFetch = globalThis.fetch;
afterEach(() => {
  globalThis.fetch = originalFetch;
});

const id = "kandev-plugin-oidc";
const repo = `kdlbs/${id}`;
const tag = "v1.0.0";
const digest = "a".repeat(64);
const pin = {
  id,
  repo,
  approved_release_tag: tag,
  approved_package_sha256: digest,
};
const packageName = `${id}-1.0.0.tar.gz`;
const packageURL = `https://github.com/${repo}/releases/download/${tag}/${packageName}`;
const published = {
  tag_name: tag,
  draft: false,
  prerelease: false,
  immutable: true,
  published_at: "2026-11-28T15:00:00Z",
  assets: [{ name: packageName, browser_download_url: packageURL }],
};
const verified = { id, version: "1.0.0", sha256: digest };
const pinnedPrevious = {
  id,
  version: "1.0.0",
  package_url: packageURL,
  package_sha256: digest,
  repo_url: `https://github.com/${repo}`,
  approved_release_tag: tag,
};
const ordinary = { id: "utility", repo: "example/utility" };
const ordinaryPrevious = {
  id: ordinary.id,
  version: "2.0.1",
  package_url: "https://example.test/utility.tar.gz",
  package_sha256: "b".repeat(64),
  repo_url: `https://github.com/${ordinary.repo}`,
};
const priorDocument = {
  schema_version: 1,
  plugins: [pinnedPrevious, ordinaryPrevious],
};

function mockRelease(value = published, status = 200) {
  let requested = 0;
  globalThis.fetch = async (input) => {
    const url = new URL(input);
    if (url.pathname === `/repos/${repo}/releases/tags/${tag}`) {
      requested += 1;
      return Response.json(value, { status });
    }
    if (url.pathname.endsWith("/manifest.yaml"))
      return new Response("display_name: OIDC");
    if (url.pathname === `/repos/${repo}`)
      return Response.json({ stargazers_count: 7 });
    throw new Error(`unexpected request: ${url}`);
  };
  return () => requested;
}

const verifyPackage = async () => verified;

test("official OIDC verifies the exact approved Stable tag and archive, never latest", async () => {
  const requested = mockRelease();
  const result = await buildEntry(pin, { verifyPackage });
  assert.equal(result.error, undefined);
  assert.equal(result.record.approved_release_tag, tag);
  assert.equal(result.record.package_sha256, digest);
  assert.equal(result.record.package_url, packageURL);
  assert.equal(requested(), 1);
});

test("refuses missing, malformed, relabelled, conflicting or mutable approvals", async () => {
  for (const spec of [
    { id, repo },
    { ...pin, approved_package_sha256: "not-a-hash" },
    { ...pin, repo: "other/plugin" },
    { ...pin, id: "different" },
    { ...pin, approved_release_tag: "v1.0.0-rc.1" },
  ]) {
    const requested = mockRelease();
    assert.match(
      (await buildEntry(spec, { verifyPackage })).error,
      /approval|pin/i,
    );
    assert.equal(requested(), 0);
  }
  for (const badRelease of [
    { ...published, immutable: false },
    { ...published, prerelease: true },
    { ...published, tag_name: "v1.0.1" },
    { ...published, draft: true },
    {
      ...published,
      assets: [
        {
          name: packageName,
          browser_download_url: "https://example.test/wrong",
        },
      ],
    },
  ]) {
    mockRelease(badRelease);
    const result = await buildEntry(pin, { verifyPackage });
    assert.ok(result.error);
    assert.equal(result.withdraw, true);
  }
  mockRelease();
  const mismatch = await buildEntry(pin, {
    verifyPackage: async () => ({ ...verified, sha256: "c".repeat(64) }),
  });
  assert.match(mismatch.error, /approved.*digest/i);
  assert.equal(mismatch.withdraw, true);
});

test("only the same trusted pin is retained on transient failure; confirmed mismatch withdraws it", async () => {
  const buildEntryFn = async (spec) =>
    spec.id === ordinary.id
      ? { error: "ordinary outage" }
      : buildEntry(spec, { verifyPackage });
  mockRelease({}, 503);
  let result = await buildIndex([pin, ordinary], {
    priorDocument,
    reconcilePublication: true,
    buildEntryFn,
  });
  assert.deepEqual(result.retained, [id, ordinary.id]);
  assert.equal(
    result.publishable,
    false,
    "unchanged all-failed build preserves published bytes",
  );
  result = await buildIndex(
    [{ ...pin, approved_package_sha256: "c".repeat(64) }, ordinary],
    { priorDocument, reconcilePublication: true, buildEntryFn },
  );
  assert.equal(result.publishable, true);
  assert.deepEqual(
    result.document.plugins,
    [ordinaryPrevious].map((row) => ({ ...row, author: "example" })),
  );
  mockRelease({}, 404);
  result = await buildIndex([pin, ordinary], {
    priorDocument,
    reconcilePublication: true,
    buildEntryFn,
  });
  assert.equal(result.publishable, true);
  assert.deepEqual(
    result.document.plugins.map((row) => row.id),
    [ordinary.id],
  );
});

test("trusted reconciliation withdraws delistings even if all replacements fail", async () => {
  const buildEntryFn = async () => ({ error: "no verified replacement" });
  const delisted = await buildIndex([ordinary], {
    priorDocument,
    reconcilePublication: true,
    buildEntryFn,
  });
  assert.equal(delisted.publishable, true);
  assert.deepEqual(
    delisted.document.plugins.map((row) => row.id),
    [ordinary.id],
  );
  const noBaseline = await buildIndex([pin, ordinary], {
    reconcilePublication: true,
    buildEntryFn,
  });
  assert.equal(noBaseline.publishable, true);
  assert.deepEqual(noBaseline.document.plugins, []);
  const invalidPR = await buildIndex([pin], { priorDocument, buildEntryFn });
  assert.equal(invalidPR.publishable, false);
  assert.deepEqual(invalidPR.retained, []);
});

test("release polling skips pinned entries", async () => {
  const requests = [];
  const result = await detectReleaseChanges([pin, ordinary], priorDocument, {
    fetchLatestRelease: async (spec) => {
      requests.push(spec.id);
      return { tag_name: "v2.0.1", assets: [] };
    },
  });
  assert.deepEqual(requests, [ordinary.id]);
  assert.equal(result.rebuild, false);
});
