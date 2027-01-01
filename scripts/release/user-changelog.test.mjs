import { test } from "node:test";
import assert from "node:assert/strict";
import { fixtureRepository } from "./fixtures/pr-changelog-repository.mjs";
import { addPluginRelease } from "./pr-changelog.mjs";

test("plugin history only charges bytes for releases and entries it keeps", () => {
  const releases = [];
  const release = {
    version: "1.2.0",
    date: "2026-12-10",
    release_url: "https://github.com/fixture/diagrams/releases/tag/v1.2.0",
    entries: [],
  };
  const smallEntry = { pr: 1, summary: "Preview diagrams." };
  const largeEntry = { pr: 2, summary: "Long".repeat(70) };
  const budget = Buffer.byteLength(JSON.stringify({ ...release, entries: [smallEntry] }));
  assert.equal(addPluginRelease(releases, { ...release, entries: [] }, [largeEntry], budget), 0);
  assert.deepEqual(releases, []);
  assert.equal(addPluginRelease(releases, release, [smallEntry, largeEntry], budget), budget);
  assert.deepEqual(releases, [{ ...release, entries: [smallEntry] }]);
});

test("host and plugin releases include only authored entries with their own release links", (t) => {
  const host = fixtureRepository(t);
  host.fragment(12, {
    schemaVersion: 2,
    summary: "Try the new Settings page.",
  });
  host.commit("feat: host settings (#12)");
  host.write("internal.txt", "maintenance");
  host.commit("fix: internal housekeeping (#13)");
  const page = host.compose();
  assert.match(page, /Try the new Settings page/);
  assert.match(page, /kdlbs\/kandev\/releases\/tag\/v1\.0\.1/);
  assert.doesNotMatch(page, /housekeeping|\/pull\/13/);

  const plugin = fixtureRepository(t);
  plugin.fragment(12, {
    schemaVersion: 2,
    summary: "Preview a diagram from Changes.",
  });
  plugin.commit("feat: plugin preview (#12)");
  plugin.git("tag", "v2.3.0");
  const asset = plugin.run(process.execPath, [
    new URL("./pr-changelog.mjs", import.meta.url).pathname,
    "plugin",
    "fixture-diagrams",
    "fixture/diagrams",
    "v2.3.0",
  ]);
  assert.deepEqual(
    JSON.parse(asset).releases[0].entries.map((entry) => entry.pr),
    [12],
  );
  assert.match(asset, /fixture\/diagrams\/releases\/tag\/v2\.3\.0/);
  assert.doesNotMatch(asset, /kdlbs\/kandev|Settings page/);
});

test("plugin release history uses the published tag boundary", (t) => {
  const fixture = fixtureRepository(t);
  fixture.fragment(20, {
    summary: "Try the feature shipped in this release.",
    category: "warning",
  });
  fixture.commit("feat: preview (#20)");
  fixture.git("tag", "v1.1.0");
  fixture.fragment(21, {
    summary: "Switch diagram formats in Settings.",
    category: "breaking",
  });
  fixture.commit("feat: format (#21)");
  fixture.git("tag", "v1.2.0");

  const script = new URL("./pr-changelog.mjs", import.meta.url).href;
  const output = fixture.run(process.execPath, [
    "--input-type=module",
    "-e",
    `import { pluginChangelog } from ${JSON.stringify(script)};
    console.log(JSON.stringify(pluginChangelog("fixture-diagrams", "fixture/diagrams", "v1.2.0", ["v1.0.0"])));`,
  ]);
  const [shipped] = JSON.parse(output).releases;
  assert.equal(shipped.version, "1.2.0");
  assert.deepEqual(
    shipped.entries.map(({ pr, category }) => [pr, category]),
    [
      [21, "breaking"],
      [20, "warning"],
    ],
  );
  assert.doesNotMatch(output, /releases\/tag\/v1\.1\.0/);
});
