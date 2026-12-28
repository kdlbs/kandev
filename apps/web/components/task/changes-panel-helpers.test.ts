import {
  branchPullRequestUrls,
  groupRootPullRequests,
  resolveChangesRoots,
} from "./changes-root-pull-requests";
import { describe, it, expect } from "vitest";
import {
  computeReviewProgress,
  mapToChangedFiles,
  mapPRFilesToChangedFiles,
  selectPRFilesForReviewProgress,
  type ReviewProgressPRFile,
} from "./changes-panel-helpers";
import { hashDiff, resolvePRReviewRepositoryName, reviewFileKey } from "@/components/review/types";
import type { PRDiffFile } from "@/lib/types/github";

const PRIMARY_PR_ID = "primary-pr";
const RENAMED_PATH = "src/renamed.ts";

describe("mapToChangedFiles", () => {
  it("preserves symlink identity", () => {
    const file = { path: "link", status: "modified" as const, staged: false, is_symlink: true };
    expect(mapToChangedFiles([file])[0]).toHaveProperty("isSymlink", true);
  });
  it("preserves a projected mixed-change layer", () => {
    expect(
      mapToChangedFiles([
        {
          path: "src/mixed.ts",
          status: "modified",
          staged: true,
          change_layer: "staged",
        },
      ]),
    ).toEqual([
      expect.objectContaining({
        path: "src/mixed.ts",
        staged: true,
        changeLayer: "staged",
      }),
    ]);
  });
  it("preserves pending detail state for the row placeholder", () => {
    expect(
      mapToChangedFiles([
        {
          path: "src/pending.ts",
          status: "modified",
          staged: false,
          diff_state: "pending",
        },
      ])[0],
    ).toMatchObject({ diffState: "pending" });
  });
});

function diffFile(overrides: Partial<PRDiffFile>): PRDiffFile {
  return {
    filename: "src/app.ts",
    status: "modified",
    additions: 1,
    deletions: 0,
    old_path: undefined,
    ...overrides,
  } as PRDiffFile;
}

function progressPRFile(
  overrides: Partial<PRDiffFile> & { repository_name?: string },
): ReviewProgressPRFile {
  return {
    ...diffFile(overrides),
    repository_name: overrides.repository_name,
  };
}

function progressPRSource(repositoryName: string, filename: string) {
  return { repositoryName, files: [diffFile({ filename })] };
}

type ProgressLocalFile = Parameters<typeof computeReviewProgress>[0][number];

function progressLocalFile(
  path: string,
  overrides: Partial<ProgressLocalFile> = {},
): ProgressLocalFile {
  return { path, status: "modified", staged: false, diff: "", ...overrides };
}

describe("mapPRFilesToChangedFiles", () => {
  it("maps GitHub status strings to FileInfo statuses", () => {
    const out = mapPRFilesToChangedFiles([
      diffFile({ filename: "a.ts", status: "added" }),
      diffFile({ filename: "b.ts", status: "removed" }),
      diffFile({ filename: "c.ts", status: "renamed", old_path: "old/c.ts" }),
      diffFile({ filename: "d.ts", status: "modified" }),
      diffFile({ filename: "e.ts", status: "copied" }),
      diffFile({ filename: "f.ts", status: "changed" }),
      diffFile({ filename: "g.ts", status: "unchanged" }),
      diffFile({ filename: "h.ts", status: "weird" as PRDiffFile["status"] }),
    ]);
    expect(out.map((f) => f.status)).toEqual([
      "added",
      "deleted",
      "renamed",
      "modified",
      "modified",
      "modified",
      "modified",
      "modified",
    ]);
  });

  it("forwards path, additions, deletions, and old_path", () => {
    const [out] = mapPRFilesToChangedFiles([
      diffFile({
        filename: "src/x.ts",
        status: "renamed",
        additions: 7,
        deletions: 3,
        old_path: "old/x.ts",
      }),
    ]);
    expect(out.path).toBe("src/x.ts");
    expect(out.plus).toBe(7);
    expect(out.minus).toBe(3);
    expect(out.oldPath).toBe("old/x.ts");
  });

  it("stamps repository_name on every row when supplied (multi-repo path)", () => {
    const out = mapPRFilesToChangedFiles(
      [diffFile({ filename: "a.ts" }), diffFile({ filename: "b.ts" })],
      "frontend",
    );
    expect(out.every((f) => f.repository_name === "frontend")).toBe(true);
  });

  it("stamps the exact PR key on every row", () => {
    const [out] = mapPRFilesToChangedFiles(
      [diffFile({ filename: "README.md" })],
      "frontend",
      "acme/widgets/42",
    );

    expect(out.prKey).toBe("acme/widgets/42");
  });

  it("defaults repository_name to '' when caller omits it (single-repo path)", () => {
    // Empty string is meaningful: PRFilesGroupedList treats one group with
    // empty name as the single-repo case and skips per-repo sub-headers.
    const out = mapPRFilesToChangedFiles([diffFile({ filename: "a.ts" })]);
    expect(out[0].repository_name).toBe("");
  });

  it("returns an empty array for empty input", () => {
    expect(mapPRFilesToChangedFiles([])).toEqual([]);
    expect(mapPRFilesToChangedFiles([], "frontend")).toEqual([]);
  });
});

describe("selectPRFilesForReviewProgress", () => {
  it("selects only the primary PR and qualifies it in a multi-repo task", () => {
    const repositoryName = resolvePRReviewRepositoryName(
      { repository_id: "repo-frontend", repo: "widgets" },
      "acme/widgets",
    );
    const files = selectPRFilesForReviewProgress(
      new Map([
        [PRIMARY_PR_ID, progressPRSource(repositoryName ?? "widgets", "README.md")],
        ["secondary-pr", progressPRSource("backend", "README.md")],
      ]),
      PRIMARY_PR_ID,
      true,
    );

    expect(files.map((file) => reviewFileKey({ path: file.filename, ...file }))).toEqual([
      "acme-widgets\u0000README.md",
    ]);
  });

  it("keeps the selected primary PR bare in a legacy single-repo task", () => {
    const files = selectPRFilesForReviewProgress(
      new Map([[PRIMARY_PR_ID, progressPRSource("kandev", "README.md")]]),
      PRIMARY_PR_ID,
      false,
    );

    expect(files.map((file) => reviewFileKey({ path: file.filename, ...file }))).toEqual([
      "README.md",
    ]);
  });
});

describe("computeReviewProgress PR files", () => {
  it("keeps retained files in the total without certifying their old patch", () => {
    const key = reviewFileKey({ path: "src/retained.ts" });
    const retained = progressLocalFile("src/retained.ts", {
      diff: "previous patch",
      diff_state: "pending",
      display_stale: true,
    });

    expect(
      computeReviewProgress(
        [retained],
        { files: { "src/retained.ts": { diff: "previous patch" } } },
        new Map([[key, { reviewed: true, diffHash: hashDiff("previous patch") }]]),
      ),
    ).toEqual({ reviewedCount: 0, totalFileCount: 1 });
  });

  it("does not count a pending diff as reviewable progress", () => {
    const pending = progressLocalFile("src/pending.ts", { diff_state: "pending" });
    const key = reviewFileKey({ path: pending.path });

    expect(computeReviewProgress([pending], null, new Map([[key, { reviewed: true }]]))).toEqual({
      reviewedCount: 0,
      totalFileCount: 0,
    });
  });

  it("counts same-path PR reviews per repository using each patch hash", () => {
    const path = "README.md";
    const frontendPatch = "@@ -1 +1 @@\n-frontend old\n+frontend new";
    const backendPatch = "@@ -1 +1 @@\n-backend old\n+backend new";
    const frontendKey = reviewFileKey({ path, repository_name: "frontend" });
    const backendKey = reviewFileKey({ path, repository_name: "backend" });

    const progress = computeReviewProgress(
      [],
      null,
      new Map([
        [frontendKey, { reviewed: true, diffHash: hashDiff(frontendPatch) }],
        [backendKey, { reviewed: true, diffHash: hashDiff(backendPatch) }],
      ]),
      [
        progressPRFile({ filename: path, patch: frontendPatch, repository_name: "frontend" }),
        progressPRFile({ filename: path, patch: backendPatch, repository_name: "backend" }),
      ],
    );

    expect(progress).toEqual({ reviewedCount: 2, totalFileCount: 2 });
  });

  it("keeps a same-repo uncommitted file over PR data without dropping another repo", () => {
    const path = "README.md";
    const frontendDiff = "@@ -1 +1 @@\n-local old\n+local new";
    const backendPatch = "@@ -1 +1 @@\n-backend old\n+backend new";
    const frontendKey = reviewFileKey({ path, repository_name: "frontend" });
    const backendKey = reviewFileKey({ path, repository_name: "backend" });

    const progress = computeReviewProgress(
      [progressLocalFile(path, { diff: frontendDiff, repository_name: "frontend" })],
      null,
      new Map([
        [frontendKey, { reviewed: true, diffHash: hashDiff(frontendDiff) }],
        [backendKey, { reviewed: true, diffHash: hashDiff(backendPatch) }],
      ]),
      [
        progressPRFile({
          filename: path,
          patch: "@@ -1 +1 @@\n-pr old\n+pr new",
          repository_name: "frontend",
        }),
        progressPRFile({ filename: path, patch: backendPatch, repository_name: "backend" }),
      ],
    );

    expect(progress).toEqual({ reviewedCount: 2, totalFileCount: 2 });
  });
});

describe("computeReviewProgress rejected source precedence", () => {
  const uncommittedWinner: Parameters<typeof computeReviewProgress>[0] = [
    progressLocalFile(RENAMED_PATH, { status: "renamed", old_path: "src/old.ts" }),
  ];
  const cumulativeWinner: Parameters<typeof computeReviewProgress>[1] = {
    files: { [RENAMED_PATH]: { path: RENAMED_PATH, status: "renamed", diff: "" } },
  };

  it.each([
    { name: "uncommitted", uncommittedFiles: uncommittedWinner, cumulativeDiff: null },
    { name: "cumulative", uncommittedFiles: [], cumulativeDiff: cumulativeWinner },
  ])("does not hash a rejected PR patch past a patchless $name winner", (winner) => {
    const progress = computeReviewProgress(
      winner.uncommittedFiles,
      winner.cumulativeDiff,
      new Map([[RENAMED_PATH, { reviewed: true, diffHash: hashDiff("") }]]),
      [diffFile({ filename: RENAMED_PATH, patch: "@@rejected@@" })],
    );

    expect(progress).toEqual({ reviewedCount: 1, totalFileCount: 1 });
  });
});

describe("computeReviewProgress source precedence", () => {
  it("keeps bare uncommitted precedence over a stamped cumulative file at the same path", () => {
    const path = RENAMED_PATH;
    const progress = computeReviewProgress(
      [
        {
          path,
          status: "renamed",
          staged: false,
          additions: 0,
          deletions: 0,
          old_path: "src/old.ts",
          diff: "",
        },
      ],
      {
        files: {
          [`frontend\u0000${path}`]: {
            path,
            repository_name: "frontend",
            diff: "@@ -1 +1 @@\n-old\n+new",
          },
        },
      },
      new Map([[path, { reviewed: true }]]),
    );

    expect(progress).toEqual({ reviewedCount: 1, totalFileCount: 1 });
  });

  it("keeps same-path composite keys from different repositories distinct", () => {
    const path = "README.md";
    const progress = computeReviewProgress(
      [
        {
          path,
          status: "modified",
          staged: false,
          diff: "",
          repository_name: "frontend",
        },
      ],
      {
        files: {
          [`backend\u0000${path}`]: {
            path,
            repository_name: "backend",
            diff: "",
          },
        },
      },
      new Map(),
    );

    expect(progress.totalFileCount).toBe(2);
  });

  it("counts a reviewed patchless file under its repository-qualified review key", () => {
    const file = {
      path: RENAMED_PATH,
      status: "renamed" as const,
      staged: false,
      additions: 0,
      deletions: 0,
      old_path: "src/old.ts",
      diff: "",
      repository_name: "frontend",
    };
    const key = reviewFileKey(file);

    expect(computeReviewProgress([file], null, new Map([[key, { reviewed: true }]]))).toEqual({
      reviewedCount: 1,
      totalFileCount: 1,
    });
  });

  it("counts patchless-only status and PR files", () => {
    const progress = computeReviewProgress(
      [
        {
          path: "src/local-renamed.ts",
          status: "renamed",
          staged: false,
          additions: 0,
          deletions: 0,
          old_path: "src/local-old.ts",
          diff: "",
        },
      ],
      null,
      new Map(),
      [
        diffFile({
          filename: "src/pr-renamed.ts",
          status: "renamed",
          additions: 0,
          deletions: 0,
          old_path: "src/pr-old.ts",
          patch: "",
        }),
      ],
    );

    expect(progress.totalFileCount).toBe(2);
  });
});

describe("computeReviewProgress repository key mode", () => {
  it("uses bare local, cumulative, and PR keys for a single named repository", () => {
    const localPath = "src/local.ts";
    const cumulativePath = "src/cumulative.ts";
    const prPath = "src/pr.ts";
    const progress = computeReviewProgress(
      [progressLocalFile(localPath, { repository_name: "frontend", diff: "@@local@@" })],
      {
        files: {
          [`frontend\u0000${cumulativePath}`]: {
            path: cumulativePath,
            repository_name: "frontend",
            diff: "@@cumulative@@",
          },
        },
      },
      new Map([
        [localPath, { reviewed: true }],
        [cumulativePath, { reviewed: true }],
        [prPath, { reviewed: true }],
      ]),
      [progressPRFile({ filename: prPath, patch: "@@pr@@" })],
      false,
    );

    expect(progress).toEqual({ reviewedCount: 3, totalFileCount: 3 });
  });
});

describe("computeReviewProgress scalability", () => {
  it("indexes cumulative file identities once for large review sets", () => {
    const fileCount = 80;
    let pathReads = 0;
    const files = Object.fromEntries(
      Array.from({ length: fileCount }, (_, index) => {
        const path = `src/file-${index}.ts`;
        return [
          `frontend\u0000${path}`,
          {
            get path() {
              pathReads++;
              return path;
            },
            repository_name: "frontend",
            diff: `@@ -1 +1 @@\n-old-${index}\n+new-${index}`,
          },
        ];
      }),
    );
    const reviews = new Map(
      Array.from({ length: fileCount }, (_, index) => [
        `frontend\u0000src/file-${index}.ts`,
        { reviewed: true },
      ]),
    );

    expect(computeReviewProgress([], { files }, reviews)).toEqual({
      reviewedCount: fileCount,
      totalFileCount: fileCount,
    });
    expect(pathReads).toBeLessThanOrEqual(fileCount * 4);
  });
});

describe("groupRootPullRequests", () => {
  it("fills unique pending links and leaves ambiguous pending ownership unassigned", () => {
    const roots = [
      { repositoryId: "a", trackerName: "one" },
      { repositoryId: "b", trackerName: "two" },
    ];
    const pr = { repository_id: "a", pr_url: "https://github.com/o/r/pull/1", pr_number: 1 };
    const url = "https://github.com/o/s/pull/23";
    const links = groupRootPullRequests([pr], roots, true, { one: url, two: url, unknown: url });
    expect(links.get("one")).toEqual([pr]);
    expect(links.get(null)?.[0].pr_number).toBe(23);
    expect(links.has("two")).toBe(false);
    expect(links.has("unknown")).toBe(false);
  });
  it("uses the empty key only for single-root legacy PRs", () => {
    const pr = { pr_url: "https://dev.azure.com/o/p/_git/r/pullrequest/9", pr_number: 9 };
    expect(groupRootPullRequests([pr], []).get("")).toEqual([pr]);
    expect(groupRootPullRequests([pr], [], true).get(null)).toEqual([pr]);
  });

  it("matches repeated checkouts by branch and leaves ambiguous links unassigned", () => {
    const pr = { repository_id: "a", pr_url: "https://github.com/o/r/pull/1", pr_number: 1 };
    const roots = [
      { repositoryId: "a", trackerName: "one", branch: "fix" },
      { repositoryId: "a", trackerName: "two", branch: "main" },
    ];
    const matched = { ...pr, head_branch: "fix" };
    expect(groupRootPullRequests([pr], roots).get(null)).toEqual([pr]);
    expect(groupRootPullRequests([matched, matched], roots).get("one")).toEqual([matched]);
  });
});

import { firstVisibleSection, PR_CHANGES_AUTO_EXPAND_MAX_FILES } from "./changes-panel-helpers";

describe("firstVisibleSection", () => {
  const flags = (over: Partial<Parameters<typeof firstVisibleSection>[0]>) => ({
    hasPRFiles: false,
    hasUnstaged: false,
    hasStaged: false,
    showCommitsList: false,
    ...over,
  });

  it("returns null when nothing is shown", () => {
    expect(firstVisibleSection(flags({}))).toBeNull();
  });

  it("review mode: PR is first when there are no local changes and few files", () => {
    expect(
      firstVisibleSection(
        flags({
          hasPRFiles: true,
          showCommitsList: true,
          prFileCount: PR_CHANGES_AUTO_EXPAND_MAX_FILES,
        }),
      ),
    ).toBe("pr");
  });

  it("review mode: commits expand instead of PR when diff exceeds file threshold", () => {
    expect(
      firstVisibleSection(
        flags({
          hasPRFiles: true,
          showCommitsList: true,
          prFileCount: PR_CHANGES_AUTO_EXPAND_MAX_FILES + 1,
        }),
      ),
    ).toBe("commits");
  });

  it("review mode: large PR with no commits list auto-expands nothing", () => {
    expect(
      firstVisibleSection(
        flags({
          hasPRFiles: true,
          prFileCount: PR_CHANGES_AUTO_EXPAND_MAX_FILES + 1,
        }),
      ),
    ).toBeNull();
  });

  it("commits is first when it is the only section", () => {
    expect(firstVisibleSection(flags({ showCommitsList: true }))).toBe("commits");
  });

  it("staged precedes unstaged and commits", () => {
    expect(
      firstVisibleSection(flags({ hasUnstaged: true, hasStaged: true, showCommitsList: true })),
    ).toBe("staged");
  });

  it("staged is first when there is no unstaged", () => {
    expect(firstVisibleSection(flags({ hasStaged: true, showCommitsList: true }))).toBe("staged");
  });

  it("hybrid: local changes win over a PR (PR is not first)", () => {
    expect(
      firstVisibleSection(flags({ hasPRFiles: true, hasUnstaged: true, showCommitsList: true })),
    ).toBe("unstaged");
    expect(
      firstVisibleSection(flags({ hasPRFiles: true, hasStaged: true, showCommitsList: true })),
    ).toBe("staged");
  });
});

it("retains matched PR identities", () => {
  const links = groupRootPullRequests(
    [
      { repository_id: "one", pr_url: "https://github.com/x/a/pull/1", pr_number: 1 },
      { repository_id: "one", pr_url: "https://github.com/x/a/pull/2", pr_number: 2 },
      { repository_id: "unknown", pr_url: "https://github.com/x/b/pull/3", pr_number: 3 },
    ],
    [
      { repositoryId: "one", trackerName: "a" },
      { repositoryId: "two", trackerName: "b" },
    ],
  );
  expect(links.get("a")?.map((link) => link.pr_number)).toEqual([1, 2]);
  expect(links.has("b")).toBe(false);
  expect(links.get(null)?.[0].pr_number).toBe(3);
});

it("maps task workspace paths to live Git names while checkouts load", () => {
  const roots = resolveChangesRoots(
    [
      { id: "first", repository_id: "a" },
      { id: "second", repository_id: "b" },
    ],
    [{ taskRepositoryId: "first", repositoryId: "a", trackerName: "task-slug" }],
    { a: "E2E Repo", b: "plugin" },
    ["E2E-Repo", "plugin"],
  );
  expect(roots.map((root) => root.trackerName)).toEqual(["E2E-Repo", "plugin"]);
});

it("keeps historical links visible without blocking the current branch", () => {
  const roots = [{ repositoryId: "a", trackerName: "repo" }];
  const old = {
    repository_id: "a",
    pr_url: "https://github.com/x/a/pull/1",
    pr_number: 1,
    head_branch: "old",
  };
  const current = {
    ...old,
    pr_url: "https://github.com/x/a/pull/2",
    pr_number: 2,
    head_branch: "new",
  };
  const links = groupRootPullRequests([old, current], roots);
  expect(links.get("")).toEqual([old, current]);
  expect(branchPullRequestUrls(links, [])[""]).toBeUndefined();
  expect(branchPullRequestUrls(links, [current])[""]).toBe(current.pr_url);
  expect(branchPullRequestUrls(links, [], { "": current.pr_url })[""]).toBe(current.pr_url);
});

it("keeps primary PRs on the empty Git root alongside submodules", () => {
  const roots = resolveChangesRoots(
    [{ id: "first", repository_id: "a" }],
    [{ taskRepositoryId: "first", repositoryId: "a", trackerName: "workspace", isPrimary: true }],
    { a: "workspace" },
    ["", "vendor/lib"],
    [{ repository_name: "", branch: "switched" }],
  );
  expect(roots[0]).toMatchObject({ trackerName: "", branch: "switched" });
});
