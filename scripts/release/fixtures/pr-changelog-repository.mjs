import { execFileSync } from "node:child_process";
import {
  mkdirSync,
  mkdtempSync,
  readFileSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { delimiter, dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const webBin = fileURLToPath(
  new URL("../../../apps/web/node_modules/.bin/", import.meta.url),
);

export const composer = new URL("../pr-changelog.mjs", import.meta.url);

export function fixtureRepository(t) {
  const cwd = mkdtempSync(join(tmpdir(), "kandev-pr-changelog-test-"));
  t.after(() => rmSync(cwd, { force: true, recursive: true }));
  const run = (binary, args, env = {}) =>
    execFileSync(binary, args, {
      cwd,
      env: {
        ...process.env,
        GITHUB_TOKEN: "",
        PATH: [process.env.PATH, webBin].filter(Boolean).join(delimiter),
        ...env,
      },
      encoding: "utf8",
      stdio: ["ignore", "pipe", "pipe"],
    });
  const git = (...args) => run("git", args).trimEnd();
  const write = (file, contents) => {
    const path = join(cwd, file);
    mkdirSync(dirname(path), { recursive: true });
    writeFileSync(path, contents);
  };
  const commit = (subject) => {
    git("add", ".");
    git("commit", "-m", subject);
    return git("rev-parse", "HEAD");
  };
  git("init", "-b", "main");
  git("config", "user.name", "Fixture Author");
  git("config", "user.email", "fixture@example.com");
  git("config", "commit.gpgsign", "false");
  const config = readFileSync(
    new URL("../../../cliff.toml", import.meta.url),
    "utf8",
  );
  write(
    "cliff.toml",
    config.replace(/^\[remote\.github\][\s\S]*?(?=^\[git\])/m, ""),
  );
  write("apps/cli/package.json", JSON.stringify({ version: "1.0.0" }));
  write("CHANGELOG.md", "# Changelog\n\n## 1.0.0\n\n- Prior change.\n");
  commit("chore: initial fixture");
  git("tag", "v1.0.0");
  const fragment = (number, notes) =>
    write(
      `.changelog/pr-${number}.json`,
      JSON.stringify({ schemaVersion: 2, ...notes }),
    );
  return {
    cwd,
    git,
    write,
    commit,
    run,
    fragment,
    compose: (tag = "v1.0.1", previous = "v1.0.0", source = "HEAD") =>
      run(process.execPath, [
        composer.pathname,
        "compose",
        tag,
        previous,
        source,
      ]),
  };
}
