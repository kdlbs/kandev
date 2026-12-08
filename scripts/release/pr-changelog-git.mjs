import { execFileSync, spawnSync } from "node:child_process";
import { mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import {
  fragmentBytes,
  isFragmentPath,
  parseFragment,
} from "./pr-changelog-format.mjs";

export const git = (...args) =>
  execFileSync("git", args, { encoding: "utf8", maxBuffer: 64 * 1024 * 1024 });
export const commitSHA = (ref) =>
  git("rev-parse", "--verify", "--end-of-options", `${ref}^{commit}`).trim();

export function changedFiles(parent, head) {
  const records = git(
    "diff",
    "--no-ext-diff",
    "--no-textconv",
    "--raw",
    "-z",
    "-M",
    parent,
    head,
    "--",
  ).split("\0");
  const files = [];
  for (let i = 0; i < records.length - 1; ) {
    const [oldMode, mode, , , status] = records[i++].slice(1).split(" ");
    const original = records[i++];
    const renamed = status.startsWith("R");
    const path = renamed ? records[i++] : original;
    files.push({
      status: status[0],
      original,
      path,
      mode: status === "D" ? oldMode : mode,
    });
  }
  return files;
}

export function fragmentChanges(files) {
  return files.filter(
    (file) => isFragmentPath(file.path) || isFragmentPath(file.original),
  );
}

export function readAddedFragment(change, sha) {
  if (change.status !== "A" || !/^100(?:644|755)$/.test(change.mode)) {
    throw new Error("only a regular fragment addition is allowed");
  }
  const object = `${sha}:${change.path}`;
  if (Number(git("cat-file", "-s", object)) > fragmentBytes)
    throw new Error("fragment exceeds 32 KiB");
  const raw = execFileSync("git", ["cat-file", "blob", object], {
    maxBuffer: fragmentBytes + 1,
  });
  return parseFragment(raw);
}

export function withTempDirectory(run) {
  const dir = mkdtempSync(join(tmpdir(), "kandev-release-"));
  try {
    return run(dir);
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
}

export function revertReference(commit) {
  const message = git("show", "-s", "--format=%B", commit);
  const refs = [
    ...message.matchAll(/^This reverts commit ([0-9a-f]{40})\.$/gm),
  ];
  return refs.length === 1 ? refs[0][1] : null;
}

export function exactRevert(original, parent, revert) {
  return withTempDirectory((dir) => {
    const env = { ...process.env, GIT_INDEX_FILE: join(dir, "index") };
    const patch = execFileSync(
      "git",
      [
        "diff",
        "--no-ext-diff",
        "--no-textconv",
        "--binary",
        `${original}^`,
        original,
      ],
      {
        maxBuffer: 64 * 1024 * 1024,
      },
    );
    execFileSync("git", ["read-tree", parent], { env });
    const applied = spawnSync(
      "git",
      ["apply", "--cached", "--reverse", "--3way"],
      { env, input: patch },
    );
    return (
      applied.status === 0 &&
      execFileSync("git", ["write-tree"], { env, encoding: "utf8" }).trim() ===
        git("rev-parse", `${revert}^{tree}`).trim()
    );
  });
}

function isUnpublishedRevert(base, head) {
  if (git("show", "-s", "--format=%P", head).trim() !== base) return false;
  const original = revertReference(head);
  if (!original) return false;
  const baseline = git("tag", "--merged", base, "--sort=-version:refname")
    .split("\n")
    .find((tag) => /^v\d+\.\d+(?:\.\d+)?$/.test(tag));
  const history = git(
    "rev-list",
    "--first-parent",
    baseline ? `${baseline}..${base}` : base,
  );
  return (
    history.split("\n").includes(original) &&
    git("show", "-s", "--format=%P", original).trim().split(" ").length === 1 &&
    exactRevert(original, base, head)
  );
}

export function validatePR(number, baseRef, headRef) {
  if (!/^[1-9][0-9]*$/.test(number)) throw new Error("invalid PR number");
  const base = commitSHA(baseRef);
  const head = commitSHA(headRef);
  const files = changedFiles(git("merge-base", base, head).trim(), head);
  const fragments = fragmentChanges(files);
  if (!fragments.length || isUnpublishedRevert(base, head)) return;
  for (const change of fragments) {
    try {
      if (change.path !== `.changelog/pr-${number}.json`)
        throw new Error("fragment belongs to another PR");
      readAddedFragment(change, head);
    } catch (error) {
      throw new Error(`PR #${number} at ${head}: ${error.message}`);
    }
  }
}
