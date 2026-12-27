import { execFileSync } from "node:child_process";
import { copyFileSync, mkdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import assert from "node:assert/strict";
import test from "node:test";
import { splitChangelogSection } from "../../apps/web/scripts/changelog-section.mjs";
import {
  composer,
  fixtureRepository,
} from "./fixtures/pr-changelog-repository.mjs";

test("in-app notes link every known author and omit the repeated release link", () => {
  const pull = "([#42](https://github.com/kdlbs/kandev/pull/42))";
  const release = "[Release](https://github.com/kdlbs/kandev/releases/tag/v1.0.1)";
  const related = "([#12](https://github.com/kdlbs/kandev/pull/12))";
  const index = Buffer.from(
    `### Features\n- Related ${related} by @other\n- Add language support ${pull} by @zeval`,
  ).toString("base64");
  const message = `- French locale ${related} ${pull}`;
  const encoded = Buffer.from(message).toString("base64");
  const { notes, commits } = splitChangelogSection(
    `<!-- kandev-stable-notes:v1 -->\n<!-- kandev-commits:${encoded} -->\n<!-- kandev-prs:v1:${index} -->\n` +
      `### Features\n- Choose French. ${release} ${pull}\n- Find saved prompts. by @octocat`,
  );
  assert.equal(commits, `${message} by [@zeval](https://github.com/zeval)`);
  assert.match(notes, /by \[@zeval\]\(https:\/\/github\.com\/zeval\)/);
  assert.match(notes, /by \[@octocat\]\(https:\/\/github\.com\/octocat\)/);
  assert.ok(notes.includes(pull));
  assert.ok(!notes.includes(release));
  const shortTag = release.replace("v1.0.1", "v1.0");
  const legacy = splitChangelogSection(`- Update dependencies ${shortTag} ${pull} by @dependabot[bot]`);
  assert.equal(legacy.notes, `- Update dependencies ${pull} by [@dependabot\\[bot\\]](https://github.com/apps/dependabot)`);
});

test("the signed-tag publication selector and both in-app generators share the same body", (t) => {
  const fixture = fixtureRepository(t);
  fixture.write("auth.ts", "fixture");
  fixture.fragment(42, {
    summary: "Reconnects remote agents.",
    category: "warning",
  });
  fixture.commit("fix: reconnect (#42)");
  fixture.write("CHANGELOG.md", fixture.compose());
  fixture.commit("release: publish 1.0.1");
  const gpg = execFileSync("which", ["gpg"], { encoding: "utf8" }).trim();
  const gpgHome = join(fixture.cwd, ".gnupg");
  mkdirSync(gpgHome, { mode: 0o700 });
  const env = { ...process.env, GNUPGHOME: gpgHome, KANDEV_VERSION: "v1.0.1" };
  execFileSync(
    gpg,
    [
      "--batch",
      "--passphrase",
      "",
      "--quick-generate-key",
      "Fixture Author <fixture@example.com>",
      "ed25519",
      "sign",
      "0",
    ],
    { env, stdio: "pipe" },
  );
  const git = (...args) => execFileSync("git", args, { cwd: fixture.cwd, env, stdio: "pipe" });
  git("-c", `gpg.program=${gpg}`, "tag", "-s", "v1.0.1", "-m", "signed fixture");
  git("-c", `gpg.program=${gpg}`, "tag", "-v", "v1.0.1");
  const key = execFileSync(gpg, ["--armor", "--export", "fixture@example.com"], {
    env,
    encoding: "utf8",
  });
  fixture.write(".github/release-signing-key.asc", key);
  execFileSync(
    process.execPath,
    [
      new URL("./existing-release.mjs", import.meta.url).pathname,
      "verify-source",
      "--tag",
      "v1.0.1",
      "--commit",
      fixture.git("rev-parse", "HEAD"),
    ],
    { cwd: fixture.cwd, env, stdio: "pipe" },
  );
  const body = fixture
    .run(process.execPath, [composer.pathname, "tagged-section", "v1.0.1"])
    .trimEnd();

  const web = join(fixture.cwd, "apps/web");
  mkdirSync(join(web, "scripts"), { recursive: true });
  copyFileSync(
    new URL("../../apps/web/scripts/changelog-section.mjs", import.meta.url),
    join(web, "scripts", "changelog-section.mjs"),
  );
  for (const script of ["generate-release-notes.mjs", "generate-changelog.mjs"]) {
    const target = join(web, "scripts", script);
    copyFileSync(new URL(`../../apps/web/scripts/${script}`, import.meta.url), target);
    execFileSync(process.execPath, [target], { cwd: web, env, stdio: "pipe" });
  }
  const read = (name) => JSON.parse(readFileSync(join(web, "generated", name), "utf8"));
  const { notes, commits } = read("release-notes.json");
  assert.match(notes, /Warning/);
  assert.doesNotMatch(notes, /kandev-prs|All merged PRs/);
  assert.match(commits, /reconnect/);
  assert.equal(read("changelog.json")[0].notes, notes);
  assert.equal(read("changelog.json")[0].commits, commits);
  assert.equal([...body.matchAll(/\/pull\/42\)/g)].length, 2);
  assert.match(body, /Reconnects remote agents/);

  const encoded = Buffer.from("- A commit-only release").toString("base64");
  fixture.write(
    "CHANGELOG.md",
    `# Changelog\n\n## 1.0.2\n\n<!-- kandev-stable-notes:v1 -->\n<!-- kandev-commits:${encoded} -->\n\n## 1.0.1\n\n${body}`,
  );
  execFileSync(process.execPath, [join(web, "scripts", "generate-release-notes.mjs")], {
    cwd: web,
    env: { ...env, KANDEV_VERSION: "v1.0.3" },
    stdio: "pipe",
  });
  const fallback = read("release-notes.json");
  assert.equal(fallback.version, "1.0.2");
  assert.equal(fallback.notes, "");
  assert.match(fallback.commits, /A commit-only release/);
});
