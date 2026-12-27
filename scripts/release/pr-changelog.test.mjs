import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { chmodSync } from "node:fs";
import { join } from "node:path";
import test from "node:test";
import {
  fixtureRepository,
  composer,
} from "./fixtures/pr-changelog-repository.mjs";
import {
  enrichEntries,
  publishedSection,
  versionSection,
} from "./pr-changelog.mjs";

test("squash entries stay grouped and deterministic across releases", (t) => {
  const fixture = fixtureRepository(t);
  fixture.git("checkout", "-b", "feature");
  fixture.write("auth.ts", "fixture");
  fixture.fragment(42, {
    summary: "Reconnects remote agents.",
    category: "warning",
  });
  fixture.commit("docs: add review notes");
  fixture.git("checkout", "main");
  fixture.git("merge", "--squash", "feature");
  fixture.commit("fix: title to replace (#42)");
  fixture.write("dialog.ts", "fixture");
  fixture.fragment(43, {
    summary: "Open the replacement dialog.",
    category: "breaking",
  });
  fixture.commit("feat: unmodified title (#43)");
  fixture.write("fallback.ts", "fixture");
  const source = fixture.commit("perf: keeps the generated title (#44)");
  const notes = fixture.compose();
  assert.equal(notes, fixture.compose("v1.0.1", "v1.0.0", source));
  assert.match(notes, /### Warnings\n\n- \*\*Warning\*\* · Reconnects/);
  assert.ok(
    notes.includes("**Breaking change** · Open the replacement dialog"),
  );

  assert.doesNotMatch(notes, /keeps the generated title/);
  assert.equal([...notes.matchAll(/\/pull\/42\)/g)].length, 1);
  assert.ok(notes.endsWith("## 1.0.0\n\n- Prior change.\n"));
  fixture.write("CHANGELOG.md", notes);
  fixture.commit("release: publish 1.0.1");
  fixture.git("tag", "-a", "v1.0.1", "-m", "fixture Stable tag");
  const tagged = fixture.run(process.execPath, [
    composer.pathname,
    "tagged-section",
    "v1.0.1",
  ]);
  assert.equal(
    tagged.trimEnd(),
    publishedSection(versionSection(notes, "v1.0.1").body),
  );
  assert.throws(
    () =>
      fixture.run(process.execPath, [
        composer.pathname,
        "tagged-section",
        "v1.0.0",
      ]),
    { status: 3 },
  );

  fixture.write("next.ts", "fixture");
  fixture.fragment(45, { summary: "A change for the next release." });
  fixture.commit("fix: separate release (#45)");
  const retry = fixture.compose("v1.0.2", "v1.0.1");
  assert.match(versionSection(retry, "v1.0.2").body, /\/pull\/45\)/);
  assert.doesNotMatch(versionSection(retry, "v1.0.2").body, /\/pull\/42\)/);
  assert.equal(
    publishedSection(versionSection(retry, "v1.0.1").body),
    tagged.trimEnd(),
  );
  assert.equal(fixture.compose("v1.0.1", "v1.0.0", source), notes);
});

test("rejects provenance and fragment changes unless a same-range revert fully withdraws them", (t) => {
  const fixture = fixtureRepository(t);
  fixture.write("a.ts", "fixture");
  fixture.fragment(42, { summary: "Issue fixed" });
  const bad = fixture.commit("fix: wrong PR provenance (#98)");
  assert.throws(
    () => fixture.compose(),
    /PR #98.*matching squash PR provenance/,
  );
  fixture.git("revert", "--no-edit", bad);
  assert.doesNotMatch(fixture.compose(), /\/pull\/98\)/);
  fixture.write("a.ts", "fixture");
  fixture.fragment(42, { summary: "Issue fixed" });
  const valid = fixture.commit("fix: recorded PR (#42)");
  fixture.git("rm", ".changelog/pr-42.json");
  fixture.commit(`fix: partial revert\n\nThis reverts commit ${valid}.`);
  assert.throws(() => fixture.compose(), /matching squash PR provenance/);
});

test("keeps released history on revert and includes a feature restored before release", (t) => {
  const fixture = fixtureRepository(t);
  fixture.write("feature.ts", "feature\n");
  fixture.fragment(42, { summary: "Open the feature in Settings." });
  const feature = fixture.commit("feat: follow up on (#12) (#42)");
  const publishedSectionBody = versionSection(fixture.compose(), "v1.0.1").body;
  fixture.git("revert", "--no-edit", feature);
  const revert = fixture.git("rev-parse", "HEAD");
  fixture.git("revert", "--no-edit", revert);
  assert.match(versionSection(fixture.compose(), "v1.0.1").body, /\/pull\/42\)/);

  fixture.git("reset", "--hard", feature);
  fixture.write("CHANGELOG.md", `# Changelog\n\n## 1.0.1\n\n${publishedSectionBody}\n`);
  fixture.commit("release: publish 1.0.1");
  fixture.git("tag", "v1.0.1");
  fixture.git("revert", "--no-edit", feature);
  const next = fixture.compose("v1.0.2", "v1.0.1");
  assert.doesNotMatch(versionSection(next, "v1.0.2").body, /\/pull\/42\)/);
  assert.equal(versionSection(next, "v1.0.1").body, publishedSectionBody);
});

test("preserves remote attribution and escapes public notes", (t) => {
  const fixture = fixtureRepository(t);
  fixture.write("new.ts", "fixture");
  const sha = fixture.commit("feat: title (#42)");
  const [context] = JSON.parse(
    fixture.run("git-cliff", ["--context", "--tag", "v1.0.1", "v1.0.0..HEAD"]),
  );
  context.commits[0].github.username = "zeval";
  const entries = enrichEntries(
    context.commits,
    new Map([
      [
        sha,
        {
          number: "42",
          summary: "# heading @name https://example.com <b>",
        },
      ],
    ]),
    "https://github.com/kdlbs/kandev/releases/tag/v1.0.1",
  );
  fixture.write(
    "context.json",
    JSON.stringify([{ ...context, commits: entries }]),
  );
  const rendered = fixture.run("git-cliff", ["--from-context", "context.json"]);
  assert.ok(
    rendered.includes(
      "\\# heading \\@name https\\:\\/\\/example\\.com \\<b\\>",
    ),
  );
  assert.match(rendered, /\/pull\/42\)\) by @zeval/);
});

test("Stable credits the matched PR author across highlights, index and commits", (t) => {
  const fixture = fixtureRepository(t);
  fixture.write("chore.txt", "fixture");
  const botSHA = fixture.commit("chore: update dependencies (#41)");
  fixture.write("missing.txt", "fixture");
  fixture.commit("chore: missing reference (#40)");
  fixture.fragment(42, { summary: "You can now choose French." });
  const sha = fixture.commit("feat: French locale (#12) (#42)");
  const [context] = JSON.parse(
    fixture.run("git-cliff", ["--context", "--tag", "v1.0.1", "v1.0.0..HEAD"]),
  );
  context.commits[0].github.username = "zeval";
  const bin = join(fixture.cwd, "bin");
  fixture.write("context.json", JSON.stringify([context]));
  fixture.write("bin/git-cliff", `#!/bin/sh
if [ "$1" = --context ]; then cat context.json; else exec "$CLIFF" "$@"; fi
`);
  fixture.write("bin/gh", `#!/bin/sh
set -eu
[ "$1" = api ] && [ "$2" = graphql ] || exit 1
case "$*" in *"pullRequest(number:42)"*) printf '%s' "$RESPONSE";; *) exit 2;; esac
exit 1
`);
  for (const name of ["gh", "git-cliff"]) chmodSync(join(bin, name), 0o755);
  const render = (oid) => {
    const repository = {
      pr40: null,
      pr41: { author: { login: "dependabot", __typename: "Bot" }, mergeCommit: { oid: botSHA } },
      pr42: { author: { login: "octocat", __typename: "User" }, mergeCommit: { oid } },
    };
    const output = fixture.run(process.execPath, [
      composer.pathname, "compose", "v1.0.1", "v1.0.0", sha,
    ], {
      PATH: `${bin}:${process.env.PATH}`,
      CLIFF: fixture.run("which", ["git-cliff"]).trim(),
      GITHUB_TOKEN: "fixture",
      RESPONSE: JSON.stringify({ data: { repository }, errors: [{ type: "NOT_FOUND" }] }),
    });
    const body = versionSection(output, "v1.0.1").body;
    const encoded = /<!-- kandev-commits:(\S+) -->/.exec(body)[1];
    return publishedSection(body) + "\n" + Buffer.from(encoded, "base64").toString();
  };
  const output = render(sha);
  assert.equal(output.match(/by @octocat/g)?.length, 3);
  assert.doesNotMatch(output, /by @zeval/);
  assert.match(output, /by @dependabot\[bot\]/);
  assert.doesNotMatch(render("0".repeat(40)), /by @(zeval|octocat)/);
});

test("recovers only the stamped unpublished version from a verified prior release PR", (t) => {
  const fixture = fixtureRepository(t);
  fixture.write("apps/cli/package.json", '{"version":"1.0.1"}');
  const merge = fixture.commit("release: publish 1.0.1");
  fixture.write("new.ts", "concurrent change");
  const advanced = fixture.commit("fix: concurrent merge (#42)");
  const repository = "kdlbs/kandev";
  const pr = {
    merged: true,
    user: { login: "github-actions[bot]", type: "Bot" },
    base: { ref: "main", repo: { full_name: repository } },
    head: { ref: "release/v1.0.1", repo: { full_name: repository } },
    title: "release: publish 1.0.1",
    merge_commit_sha: merge,
  };
  fixture.write(
    "bin/gh",
    `#!/bin/sh
set -eu
[ "$1" = api ]
case "$2" in
  repos/kdlbs/kandev/pulls/42) printf '%s' "$FIXTURE_PR" ;;
  --include)
    [ "$3" = repos/kdlbs/kandev/releases/tags/v1.0.1 ]
    printf 'HTTP/2 %s\n' "$FIXTURE_STATUS"
    [ "$FIXTURE_STATUS" = 200 ] ;;
  *) exit 2 ;;
esac
`,
  );
  const bin = join(fixture.cwd, "bin");
  chmodSync(join(bin, "gh"), 0o755);
  const recover = (status, overrides = {}) =>
    execFileSync(
      process.execPath,
      [
        new URL("./pr-changelog-recovery.mjs", import.meta.url).pathname,
        "42",
        advanced,
        "1.0.0",
      ],
      {
        cwd: fixture.cwd,
        encoding: "utf8",
        stdio: ["ignore", "pipe", "pipe"],
        env: {
          ...process.env,
          PATH: `${bin}:${process.env.PATH}`,
          GITHUB_REPOSITORY: repository,
          FIXTURE_PR: JSON.stringify({ ...pr, ...overrides }),
          FIXTURE_STATUS: status,
        },
      },
    );
  assert.equal(recover("404"), "1.0.1");
  assert.throws(
    () => recover("404", { user: { login: "other", type: "User" } }),
    /does not prove an unpublished version/,
  );
  assert.throws(() => recover("200"), /Could not confirm absence/);
  assert.throws(() => recover("403"), /Could not confirm absence/);
});

test("the public index includes every squash even without highlights", (t) => {
  const f = fixtureRepository(t);
  f.write("one", "1");
  f.commit("chore(ci): maintain <details> (#7) (#82)");
  f.write("two", "2");
  f.commit("fix: recover (#83)");
  const body = publishedSection(versionSection(f.compose(), "v1.0.1").body);
  assert.match(body, /All merged PRs \(2\)/);
  assert.match(body, /<summary>Bug Fixes \(1\)<\/summary>\n\n- recover /);
  assert.match(body, /Other changes \(1\)/);
  assert.match(body, /pull\/82/);
  assert.doesNotMatch(
    body,
    /Highlights|pull\/7|maintain <details>|kandev-prs:/,
  );
  f.write("three", "3");
  f.commit("fix: duplicate (#83)");
  assert.throws(() => f.compose(), /duplicate merged PR #83/);
});

test("reviewed highlights are pinned to their original merge and baseline", (t) => {
  const f = fixtureRepository(t);
  f.git("tag", "v0.108.0");
  f.write("one", "1");
  const sha = f.commit("feat: saved views (#99)");
  const entry = { schemaVersion: 2, summary: "Use saved views on mobile." };
  const path = "scripts/release/notes/v0.108.0.json";
  f.write(path, JSON.stringify([{ sha, number: "99", entry }]));
  f.commit("chore: curate (#100)");
  const render = () => f.compose("v0.109.0", "v0.108.0");
  assert.match(render(), /Use saved views on mobile/);
  assert.doesNotMatch(f.compose(), /Use saved views on mobile/);
  f.git("revert", "--no-edit", sha);
  assert.doesNotMatch(render(), /Use saved views on mobile/);
  f.git("revert", "--no-edit", "HEAD");
  assert.match(render(), /Use saved views on mobile/);
  f.write(path, JSON.stringify(Array(2).fill({ sha, number: "99", entry })));
  f.commit("chore: duplicate");
  assert.throws(render, /invalid catch-up/);
  f.fragment(102, { summary: "Original." });
  const authored = f.commit("feat: authored (#102)");
  f.write(path, JSON.stringify([{ sha: authored, number: "102", entry }]));
  f.commit("chore: conflict");
  assert.throws(render, /invalid catch-up/);
  f.write(path, JSON.stringify([{ sha, number: "100", entry }]));
  f.commit("chore: tamper (#101)");
  assert.throws(render, /invalid catch-up/);
});
