import { readFileSync } from "node:fs";
import assert from "node:assert/strict";
import test from "node:test";
import { parseFragment } from "./pr-changelog-format.mjs";
import {
  fixtureRepository,
  composer,
} from "./fixtures/pr-changelog-repository.mjs";

const fixtures = JSON.parse(
  readFileSync(new URL("./fixtures/pr-changelog.json", import.meta.url)),
);
for (const { name, raw, valid } of fixtures) {
  test(name, () => {
    const parse = () => parseFragment(Buffer.from(raw));
    if (valid) assert.equal(parse().schemaVersion, 2);
    else assert.throws(parse);
  });
}

test("permits PRs without an entry and checks ownership and immutability", (t) => {
  const fixture = fixtureRepository(t);
  const base = fixture.git("rev-parse", "HEAD");
  const validate = (number, from, to) =>
    fixture.run(process.execPath, [
      composer.pathname,
      "validate",
      number,
      from,
      to,
    ]);
  fixture.write("app.ts", "fixture");
  const noEntry = fixture.commit("feat: change without notes (#42)");
  assert.doesNotThrow(() => validate("42", base, noEntry));
  fixture.fragment(42, { summary: "Open Settings." });
  const head = fixture.commit("feat: settings (#42)");
  assert.doesNotThrow(() => validate("42", base, head));
  assert.throws(() => validate("43", base, head), /another PR/);
  fixture.fragment(42, { summary: "Changed after merge." });
  const stale = fixture.commit("fix: changed existing fragment");
  assert.throws(() => validate("42", head, stale), /regular fragment addition/);
  fixture.git("revert", "--no-edit", stale);
  assert.doesNotThrow(() => validate("45", stale, "HEAD"));
  fixture.git("tag", "v1.0.1", head);
  const published = fixture.git("rev-parse", "HEAD");
  fixture.git("revert", "--no-edit", head);
  assert.doesNotThrow(() => validate("46", published, "HEAD"));
});
