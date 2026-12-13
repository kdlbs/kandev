import assert from "node:assert/strict";
import test from "node:test";
import { compareVersions } from "./build-index.mjs";
import { pluginChangelogReleases } from "./plugin-changelog.mjs";

const repo = "fixture/diagrams";
const version = "1.1.0";
const asset = {
  schema_version: 1,
  plugin_id: "fixture-diagrams",
  repository: repo,
  version,
  releases: [
    {
      version,
      date: "2026-12-08",
      release_url: `https://github.com/${repo}/releases/tag/v${version}`,
      entries: [
        {
          pr: 13,
          summary: "Migrate diagrams in Settings.",
          category: "breaking",
        },
      ],
    },
    {
      version: "1.0.0",
      date: "2026-11-07",
      release_url: `https://github.com/${repo}/releases/tag/v1.0.0`,
      entries: [
        { pr: 9, summary: "Large diagrams open slowly.", category: "warning" },
      ],
    },
  ],
};

const collect = (raw) =>
  pluginChangelogReleases(
    raw,
    "fixture-diagrams",
    repo,
    version,
    compareVersions,
  );

test("optional registry history is bound to the verified release and preserves entry categories", () => {
  assert.deepEqual(collect(asset), asset.releases);
  assert.deepEqual(collect({ ...asset, plugin_id: "another-plugin" }), []);
  assert.deepEqual(collect({ ...asset, repository: "fixture/fork" }), []);
  assert.deepEqual(collect({ ...asset, version: "1.0.0" }), []);
  assert.deepEqual(collect(null), []);
  const [current, previous] = asset.releases;
  assert.deepEqual(
    collect({
      ...asset,
      releases: [
        {
          ...current,
          release_url: "https://github.com/other/plugin/releases/tag/v1.1.0",
        },
        previous,
      ],
    }),
    [previous],
  );
});
