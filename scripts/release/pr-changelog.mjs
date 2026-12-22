import { execFileSync, spawnSync } from "node:child_process";
import { writeFileSync } from "node:fs";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import {
  fragmentPattern,
  parseFragment,
  rejectDuplicateKeys,
  pluginChangelogBytes,
  pluginChangelogEntryLimit,
  pluginChangelogReleaseLimit,
} from "./pr-changelog-format.mjs";
import {
  changedFiles,
  commitSHA,
  fragmentChanges,
  git,
  readAddedFragment,
  validatePR,
  exactRevertReference,
  withTempDirectory,
} from "./pr-changelog-git.mjs";

const sectionMarker = "<!-- kandev-stable-notes:v1 -->";
const stableTag = /^v\d+\.\d+(?:\.\d+)?$/;
const cliff = (...args) =>
  execFileSync("git-cliff", args, {
    encoding: "utf8",
    maxBuffer: 64 * 1024 * 1024,
  });
const escapeMarkdown = (text) => text.replace(/[!-/:-@\[-`{-~]/g, "\\$&");

function collectFragments(commits, includeReverts = false) {
  const changes = new Map();
  for (const sha of commits) {
    const parents = git("show", "-s", "--format=%P", sha)
      .trim()
      .split(" ")
      .filter(Boolean);
    const parent =
      parents[0] ?? git("hash-object", "-t", "tree", "/dev/null").trim();
    const files = changedFiles(parent, sha);
    const fragments = fragmentChanges(files);
    if (fragments.length || includeReverts)
      changes.set(sha, { fragments, parents });
  }

  const withdrawn = new Set();
  for (const [sha, { parents }] of [...changes].reverse()) {
    if (parents.length !== 1 || withdrawn.has(sha)) continue;
    const original = exactRevertReference(parents[0], sha);
    if (original) {
      withdrawn.add(original);
      withdrawn.add(sha);
    }
  }

  const notes = new Map();
  const usedPRs = new Set();
  for (const [sha, { fragments, parents }] of changes) {
    if (!fragments.length || withdrawn.has(sha)) continue;
    const subject = git("show", "-s", "--format=%s", sha).trimEnd();
    const number = / \(#([1-9][0-9]*)\)$/.exec(subject)?.[1];
    const change = fragments[0];
    try {
      if (
        parents.length !== 1 ||
        !number ||
        fragments.length !== 1 ||
        fragmentPattern.exec(change.path)?.[1] !== number ||
        usedPRs.has(number)
      ) {
        throw new Error(
          "expected one new fragment with matching squash PR provenance",
        );
      }
      notes.set(sha, { number, ...readAddedFragment(change, sha) });
      usedPRs.add(number);
    } catch (error) {
      throw new Error(
        `PR #${number ?? "unknown"} at ${sha} (${change.path}): ${error.message}`,
      );
    }
  }
  return { notes, withdrawn };
}

export function enrichEntries(entries, notes, releaseURL, prs = new Map()) {
  const metadata = new Map(entries.map((entry) => [entry.id, entry]));
  return [...notes].reverse().map(([sha, note]) => {
    const entry = retainGitHubCredit(
      metadata.get(sha) ?? {
        id: sha,
        message: "",
        group: "<!-- 5 -->Other changes",
        conventional: false,
        merge_commit: false,
      },
      prs.get(sha),
    );
    const prLink = `([#${note.number}](https://github.com/kdlbs/kandev/pull/${note.number}))`;
    const label =
      { warning: "**Warning** · ", breaking: "**Breaking change** · " }[
        note.category
      ] ?? "";
    const group =
      {
        breaking: "<!-- !0 -->Breaking Changes",
        warning: "<!-- !1 -->Warnings",
      }[note.category] ?? entry.group;
    const details = note.media
      ? `  ![${escapeMarkdown(note.media.alt)}](${note.media.url})`
      : "";
    return {
      ...entry,
      group,
      extra: {
        ...entry.extra,
        pr_changelog_title: `${label}${escapeMarkdown(note.summary)} [Release](${releaseURL}) ${prLink}`,
        pr_changelog_media: details,
      },
    };
  });
}

// git-cliff identifies the commit author, who may have merged someone else's PR.
function retainGitHubCredit(entry, pr) {
  const credit = pr ? pr.author : entry.github?.username;
  return credit
    ? { ...entry, extra: { ...entry.extra, pr_changelog_credit: credit } }
    : entry;
}

// Read the section body in the same form as the in-app changelog.
export function versionSection(changelog, tag) {
  if (!stableTag.test(tag)) throw new Error("invalid Stable tag");
  const headings = [
    ...changelog.matchAll(/^## (\S+)(?:[ \t]+-[ \t]+\S+)?[ \t]*$/gm),
  ];
  const version = tag.slice(1);
  const index = headings.findIndex(
    (match) => match[1] === version || `${match[1]}.0` === version,
  );
  if (index < 0) return null;
  const heading = headings[index];
  return {
    start: heading.index,
    body: changelog
      .slice(heading.index + heading[0].length, headings[index + 1]?.index)
      .trim(),
  };
}

function committedChangelog(sha) {
  try {
    return git("show", `${sha}:CHANGELOG.md`);
  } catch {
    return "";
  }
}

const groups = {
  feat: "Features",
  fix: "Bug Fixes",
  perf: "Performance",
  refactor: "Refactoring",
  docs: "Documentation",
};
// Leave room for signing notices and artifact links added by the workflow.
const releaseBodyBudget = 120_000;
const indexMarker = /^<!-- kandev-prs:v1:([A-Za-z0-9+/=]+) -->$/m;

function mergedPRs(range) {
  const prs = new Map();
  const records = git("log", "--first-parent", "--format=%H %s", range);
  const seen = new Set();
  for (const line of records.split("\n")) {
    const match = /^([a-f0-9]{40}) (.+) \(#([1-9]\d*)\)$/.exec(line);
    if (!match) continue;
    const [, sha, subject, number] = match;
    if (seen.has(number)) throw new Error(`duplicate merged PR #${number}`);
    seen.add(number);
    const prefix = /^(\w+)(?:\([^)]+\))?!?:\s+/.exec(subject);
    const title = subject.slice(prefix?.[0].length ?? 0);
    const group =
      prefix && Object.hasOwn(groups, prefix[1])
        ? groups[prefix[1]]
        : "Other changes";
    prs.set(sha, { group, title, number });
  }
  return prs;
}

function catchUp(source, prs, notes, withdrawn) {
  const file = "scripts/release/notes/v0.108.0.json";
  const text = git("show", `${source}:${file}`);
  const records = JSON.parse(text);
  rejectDuplicateKeys(text);
  if (!Array.isArray(records)) throw new Error("invalid catch-up notes");
  const seen = new Set();
  for (const { sha, number, entry } of records) {
    if (
      !number ||
      prs.get(sha)?.number !== number ||
      notes.has(sha) ||
      seen.has(sha)
    )
      throw new Error(`invalid catch-up PR #${number} at ${sha}`);
    seen.add(sha);
    const note = parseFragment(Buffer.from(JSON.stringify(entry)));
    if (!withdrawn.has(sha)) notes.set(sha, { number, ...note });
  }
}

function fetchPRAuthors(batch) {
  const fields = batch.map(
    ([, { number }]) =>
      `pr${number}: pullRequest(number:${number}) { author { login __typename } mergeCommit { oid } }`,
  );
  const query = `query { repository(owner:"kdlbs", name:"kandev") { ${fields.join(" ")} } }`;
  const result = spawnSync(
    "gh",
    ["api", "graphql", "--hostname", "github.com", "-f", `query=${query}`],
    {
      encoding: "utf8",
      env: { ...process.env, GH_TOKEN: process.env.GITHUB_TOKEN },
      timeout: 30000,
    },
  );
  if (result.error) throw result.error;
  // A missing PR produces partial data and a nonzero exit from gh.
  const { data, errors = [] } = JSON.parse(result.stdout || "{}");
  const missingOnly = errors.length > 0 && errors.every((error) => error.type === "NOT_FOUND");
  if (!data?.repository || (!missingOnly && (result.status !== 0 || errors.length)))
    throw new Error("Could not verify GitHub PR authors for the Stable release");
  return data.repository;
}

function resolvePRAuthors(prs) {
  if (!process.env.GITHUB_TOKEN) return;
  // GraphQL Int arguments must fit in a signed 32-bit integer.
  const rows = [...prs].filter(([, pr]) => Number(pr.number) <= 2_147_483_647);
  const batchSize = 50;
  for (let i = 0; i < rows.length; i += batchSize) {
    const batch = rows.slice(i, i + batchSize);
    const repository = fetchPRAuthors(batch);
    for (const [sha, pr] of batch) {
      const match = repository[`pr${pr.number}`];
      if (match?.mergeCommit?.oid !== sha || !match.author?.login) continue;
      pr.author = match.author.login;
      if (match.author.__typename === "Bot") pr.author += "[bot]";
    }
  }
}

function encodeIndex(prs) {
  const sections = [];
  for (const group of [...Object.values(groups), "Other changes"]) {
    const rows = [];
    for (const pr of prs.values()) {
      if (pr.group !== group) continue;
      const credit = pr.author;
      rows.push(
        `- ${escapeMarkdown(pr.title)} ([#${pr.number}](https://github.com/kdlbs/kandev/pull/${pr.number}))${credit ? " by @" + credit : ""}`,
      );
    }
    if (rows.length) sections.push(`### ${group}\n${rows.join("\n")}`);
  }
  return Buffer.from(sections.join("\n\n")).toString("base64");
}

function renderIndex(encoded) {
  const markdown = Buffer.from(encoded, "base64").toString("utf8");
  if (Buffer.from(markdown).toString("base64") !== encoded)
    throw new Error("invalid PR index");
  let total = 0;
  const details = markdown.split("\n\n").map((section) => {
    const [heading, ...rows] = section.split("\n");
    if (
      !heading.startsWith("### ") ||
      !rows.length ||
      rows.some((row) => !row.startsWith("- "))
    )
      throw new Error("invalid PR index section");
    total += rows.length;
    return `<details>\n<summary>${heading.slice(4)} (${rows.length})</summary>\n\n${rows.join("\n")}\n\n</details>`;
  });
  return `<!-- kandev-pr-index:v1 -->\n## All merged PRs (${total})\n\n${details.join("\n\n")}\n<!-- /kandev-pr-index -->`;
}

export function compose(tag, previousTag, sourceRef) {
  if (!stableTag.test(tag) || (previousTag && !stableTag.test(previousTag)))
    throw new Error("invalid Stable tag");
  const source = commitSHA(sourceRef);
  const previous = previousTag ? commitSHA(`refs/tags/${previousTag}`) : null;
  const history = git("rev-list", "--first-parent", source).trim().split("\n");
  const end = previous ? history.indexOf(previous) : history.length;
  if (end < 0)
    throw new Error(
      `Stable baseline ${previousTag} is outside the first-parent history of ${source}`,
    );
  const commits = history.slice(0, end);
  const recover = previousTag === "v0.108.0";
  const { notes, withdrawn } = collectFragments(commits.toReversed(), recover);
  // An explicit range pins context generation to the inputs even after HEAD moves.
  const range = previous ? `${previous}..${source}` : source;
  const prs = mergedPRs(range);
  if (recover) catchUp(source, prs, notes, withdrawn);
  resolvePRAuthors(prs);
  const context = commits.length
    ? JSON.parse(cliff("--context", "--tag", tag, range))
    : [];
  const release = context.find((item) => item.version === tag) ?? {
    version: tag,
    commits: [],
  };
  release.timestamp = Number(git("show", "-s", "--format=%ct", source));
  const commitRelease = {
    ...release,
    commits: release.commits
      .filter((entry) => commits.includes(entry.id))
      .map((entry) => retainGitHubCredit(entry, prs.get(entry.id))),
  };
  const index = encodeIndex(prs);
  release.commits = enrichEntries(
    release.commits,
    new Map(
      commits
        .toReversed()
        .filter((sha) => notes.has(sha))
        .map((sha) => [sha, notes.get(sha)]),
    ),
    `https://github.com/kdlbs/kandev/releases/tag/${tag}`,
    prs,
  );

  const baseline = previous ? committedChangelog(previous) : "";
  const baselineSection = previous
    ? versionSection(baseline, previousTag)
    : null;
  const historical = baselineSection
    ? []
    : context.filter((item) => item.version !== tag && item.version);
  if (previous && !baselineSection) {
    const legacy = JSON.parse(cliff("--context", previous));
    historical.push(...legacy.filter((item) => item.version));
  }
  const header = baselineSection
    ? baseline.slice(0, baselineSection.start).split(/^## /m)[0]
    : "";
  const commitNotes = withTempDirectory((dir) => {
    const file = join(dir, "commits.json");
    writeFileSync(file, JSON.stringify([commitRelease]));
    return (
      versionSection(cliff("--from-context", file, "--strip", "header"), tag)
        ?.body ?? ""
    );
  });
  const output = withTempDirectory((dir) => {
    const file = join(dir, "context.json");
    writeFileSync(
      file,
      JSON.stringify([
        release,
        ...historical.map((item) => ({
          ...item,
          commits: item.commits.map((entry) => retainGitHubCredit(entry)),
        })),
      ]),
    );
    return header
      ? cliff("--from-context", file, "--strip", "header")
      : cliff("--from-context", file);
  });
  const marked = output.replace(
    /^## [^\n]+$/m,
    (heading) =>
      `${heading}\n\n${sectionMarker}\n<!-- kandev-commits:${Buffer.from(commitNotes).toString("base64")} -->${index ? "\n<!-- kandev-prs:v1:" + index + " -->" : ""}`,
  );
  if (!marked.includes(sectionMarker))
    throw new Error(`git-cliff did not render ${tag} at ${source}`);
  const body = publishedSection(versionSection(marked, tag).body);
  if (body.length > releaseBodyBudget)
    throw new Error("Stable release notes exceed the publication budget");
  return (
    header +
    marked.trimEnd() +
    "\n" +
    (baselineSection ? `\n${baseline.slice(baselineSection.start)}` : "")
  );
}

export function publishedSection(body) {
  const notes = body
    .replace(/^<!-- kandev-commits:[A-Za-z0-9+/=]* -->\n?/m, "")
    .trim();
  const index = indexMarker.exec(notes);
  if (!index) {
    if (notes.includes("<!-- kandev-prs:")) throw new Error("invalid PR index");
    return notes;
  }
  const highlights = notes
    .replace(indexMarker, "")
    .replace(sectionMarker, "")
    .trim();
  if (highlights.includes("<!-- kandev-prs:"))
    throw new Error("duplicate PR index");
  return [
    sectionMarker,
    highlights && "## Highlights\n\n" + highlights,
    renderIndex(index[1]),
  ]
    .filter(Boolean)
    .join("\n\n");
}

export function taggedSection(tag) {
  if (!stableTag.test(tag)) throw new Error("invalid Stable tag");
  const changelog = committedChangelog(commitSHA(`refs/tags/${tag}`));
  const section = versionSection(changelog, tag)?.body;
  return section?.startsWith(sectionMarker) ? publishedSection(section) : null;
}

export function addPluginRelease(releases, release, entries, budget) {
  let bytes = Buffer.byteLength(JSON.stringify(release)) + Number(releases.length > 0);
  for (const entry of entries) {
    if (release.entries.length === pluginChangelogEntryLimit) break;
    const entryBytes =
      Buffer.byteLength(JSON.stringify(entry)) + Number(release.entries.length > 0);
    if (bytes + entryBytes > budget) break;
    release.entries.push(entry);
    bytes += entryBytes;
  }
  if (!release.entries.length) return 0;
  releases.push(release);
  return bytes;
}

export function pluginChangelog(pluginID, repository, tag, publishedTags) {
  if (
    !/^[a-z0-9][a-z0-9._-]{0,127}$/.test(pluginID) ||
    !/^[A-Za-z0-9_.-]+\/[A-Za-z0-9_.-]+$/.test(repository) ||
    !/^v?[0-9]+\.[0-9]+\.[0-9]+$/.test(tag)
  )
    throw new Error("invalid plugin release identity");
  const source = commitSHA(`refs/tags/${tag}`);
  const commits = git("rev-list", "--first-parent", source).trim().split("\n");
  const releasesByCommit = new Map([[source, tag]]);
  const tags =
    publishedTags ??
    git("tag", "--list", "--sort=-version:refname").trim().split("\n");
  for (const previous of tags) {
    if (!/^v?[0-9]+\.[0-9]+\.[0-9]+$/.test(previous)) continue;
    const commit = commitSHA(`refs/tags/${previous}`);
    if (!releasesByCommit.has(commit)) releasesByCommit.set(commit, previous);
  }
  const document = {
    schema_version: 1,
    plugin_id: pluginID,
    repository,
    version: tag.replace(/^v/, ""),
    releases: [],
  };
  const { releases } = document;
  let bytes = Buffer.byteLength(JSON.stringify(document)) + 1;
  let start = 0;
  for (let i = 1; i <= commits.length && releases.length < pluginChangelogReleaseLimit; i++) {
    if (i !== commits.length && !releasesByCommit.has(commits[i])) continue;
    const releaseTag = releasesByCommit.get(commits[start]);
    const { notes } = collectFragments(commits.slice(start, i).toReversed());
    if (notes.size) {
      const release = {
        version: releaseTag.replace(/^v/, ""),
        date: git("show", "-s", "--format=%cs", commits[start]).trim(),
        release_url: `https://github.com/${repository}/releases/tag/${releaseTag}`,
        entries: [],
      };
      const entries = [...notes.values()].reverse().map(
        ({ number, summary, media, category }) => ({
          pr: Number(number),
          summary,
          ...(media ? { media } : {}),
          ...(category ? { category } : {}),
        }),
      );
      bytes += addPluginRelease(releases, release, entries, pluginChangelogBytes - bytes);
      if (bytes === pluginChangelogBytes) break;
    }
    start = i;
  }
  return document;
}

function main([command, ...args]) {
  if (command === "compose" && args.length === 3)
    process.stdout.write(compose(...args));
  else if (command === "plugin" && args.length === 3)
    process.stdout.write(
      JSON.stringify(
        pluginChangelog(
          ...args,
          process.env.PLUGIN_PUBLISHED_TAGS?.split("\n"),
        ),
      ) + "\n",
    );
  else if (command === "validate" && args.length === 3) validatePR(...args);
  else if (command === "tagged-section" && args.length === 1) {
    const section = taggedSection(args[0]);
    if (section) process.stdout.write(section + "\n");
    else process.exitCode = 3;
  } else
    throw new Error(
      "expected compose TAG PREVIOUS SOURCE, validate PR BASE HEAD, or tagged-section TAG",
    );
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  try {
    main(process.argv.slice(2));
  } catch (error) {
    console.error(error.message);
    process.exitCode = 1;
  }
}
