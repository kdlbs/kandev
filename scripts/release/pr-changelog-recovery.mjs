import { execFileSync, spawnSync } from "node:child_process";
import { fileURLToPath } from "node:url";
import { commitSHA, git } from "./pr-changelog-git.mjs";

const versionAt = (sha) =>
  JSON.parse(git("show", `${sha}:apps/cli/package.json`)).version;
const semver = /^\d+\.\d+\.\d+$/;

export function verifyReleaseRecovery(pr, sourceRef, latest, repository) {
  const source = commitSHA(sourceRef);
  const version = versionAt(source);
  if (!semver.test(version) || !semver.test(latest))
    throw new Error("invalid stamped release version");
  const tag = `v${version}`;
  const merge = pr.merge_commit_sha ?? "";
  const msg = `release: publish ${version}`;
  const isNewer = version.localeCompare(latest, "en", { numeric: true }) > 0;
  if (
    !isNewer ||
    pr.merged !== true ||
    pr.user?.type !== "Bot" ||
    pr.user.login !== "github-actions[bot]" ||
    pr.base?.repo?.full_name !== repository ||
    pr.head?.repo?.full_name !== repository ||
    pr.base.ref !== "main" ||
    pr.head.ref !== `release/${tag}` ||
    pr.title !== msg ||
    !/^[0-9a-f]{40}$/.test(merge) ||
    !git("rev-list", "--first-parent", source).split("\n").includes(merge) ||
    git("show", "-s", "--format=%s", merge).trimEnd() !== msg ||
    versionAt(merge) !== version
  ) {
    throw new Error(
      `The prior release PR does not prove an unpublished version at ${source}`,
    );
  }
  return version;
}

function recover(number, source, latest) {
  if (!/^[1-9][0-9]*$/.test(number))
    throw new Error("recover_release_pr must be a PR number");
  const repository = process.env.GITHUB_REPOSITORY ?? "";
  if (!/^[a-zA-Z0-9_.-]+\/[a-zA-Z0-9_.-]+$/.test(repository))
    throw new Error("invalid release repository");
  const raw = execFileSync(
    "gh",
    ["api", `repos/${repository}/pulls/${number}`],
    { encoding: "utf8" },
  );
  const version = verifyReleaseRecovery(
    JSON.parse(raw),
    source,
    latest,
    repository,
  );
  const tag = `v${version}`;
  const existing = spawnSync(
    "gh",
    ["api", "--include", `repos/${repository}/releases/tags/${tag}`],
    { encoding: "utf8" },
  );
  if (
    existing.status !== 1 ||
    !/^HTTP\/\S+ 404(?:\s|$)/.test(existing.stdout ?? "")
  ) {
    throw new Error(`Could not confirm absence of GitHub release ${tag}`);
  }
  process.stdout.write(version);
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  try {
    recover(...process.argv.slice(2));
  } catch (error) {
    console.error(error.message);
    process.exitCode = 1;
  }
}
