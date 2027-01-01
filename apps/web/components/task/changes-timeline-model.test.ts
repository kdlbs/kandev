import { describe, expect, it } from "vitest";
import { changesFileSelectionKey } from "./changes-timeline-selection";
import type { ChangedFile } from "./changes-panel-helpers";
import {
  buildChangesHistoryTimelineRows,
  buildChangesTimelineRows,
  changesCommitExpansionKey,
  changesDirectoryExpansionKey,
  changesRepositoryExpansionKey,
} from "./changes-timeline-model";
import type { CommitItem } from "./commit-row";
import type { CommitInlineDetailSnapshot } from "./changes-inline-commit-state";

const MODIFIED_STATUS = "modified" as const;
const BACKEND_REPOSITORY = "backend";
const COMMITS_SECTION_TEST_ID = "commits-section";
const HISTORY_SECTION_ROW_KIND = "history-section";
const HISTORY_REPOSITORY_ROW_KIND = "history-repository";
const COMMIT_FILE_ROW_KIND = "commit-file";
const PR_FILES_LABEL = "Pull request files";
const BUTTON_FILE = "button.tsx";
const PROVIDER_SECTION_KEY = "current-pr";
const PROVIDER_SECTION_TEST_ID = "pr-files-section";

function file(path: string, repositoryName?: string): ChangedFile {
  return {
    path,
    repositoryName,
    status: MODIFIED_STATUS,
    staged: false,
    plus: 1,
    minus: 0,
    oldPath: undefined,
  };
}

describe("buildChangesTimelineRows", () => {
  it("keeps the complete ordered file collection in flat layout", () => {
    const files = Array.from({ length: 50_000 }, (_, index) =>
      file(`file-${String(index).padStart(5, "0")}.ts`),
    );
    const rows = buildChangesTimelineRows({
      layout: "flat",
      sections: [{ variant: "unstaged", files, collapsed: false, selectedKeys: [] }],
      collapsedRepositories: new Set(),
      collapsedDirectories: new Set(),
    });

    expect(rows).toHaveLength(50_001);
    expect(rows[1]).toMatchObject({ kind: "file", file: files[0] });
    expect(rows.at(-1)).toMatchObject({ kind: "file", file: files.at(-1) });
    expect(new Set(rows.map((row) => row.key)).size).toBe(rows.length);
  });

  it("keeps root rows independent", () => {
    const rows = buildChangesTimelineRows({
      layout: "flat",
      sections: [
        {
          variant: "unstaged",
          files: [file("same.ts", "frontend"), file("same.ts", "backend")],
          collapsed: false,
          selectedKeys: ["frontend", "backend"].map((name) =>
            changesFileSelectionKey("unstaged", file("same.ts", name)),
          ),
        },
      ],
      collapsedRepositories: new Set(),
      collapsedDirectories: new Set(),
    });

    expect(rows.map((row) => row.kind)).toEqual([
      "repository",
      "section",
      "file",
      "selection",
      "repository",
      "section",
      "file",
      "selection",
    ]);
    expect(rows.filter((row) => row.kind === "selection").map((row) => row.selectedKeys)).toEqual([
      [changesFileSelectionKey("unstaged", file("same.ts", "frontend"))],
      [changesFileSelectionKey("unstaged", file("same.ts", "backend"))],
    ]);
    expect(new Set(rows.map((row) => row.key)).size).toBe(rows.length);
    expect(
      rows.filter((row) => row.kind === "repository").map((row) => row.repositoryName),
    ).toEqual(["frontend", "backend"]);
    expect(rows.filter((row) => row.kind === "file").map((row) => row.file.repositoryName)).toEqual(
      ["frontend", "backend"],
    );
  });
});

describe("buildChangesTimelineRows with collapsed or filtered content", () => {
  it("flattens expanded tree rows and omits children of collapsed directories", () => {
    const files = [file("src/a.ts"), file("src/b.ts")];
    const expandedRows = buildChangesTimelineRows({
      layout: "tree",
      sections: [{ variant: "unstaged", files, collapsed: false, selectedKeys: [] }],
      collapsedRepositories: new Set(),
      collapsedDirectories: new Set(),
    });
    const collapsedRows = buildChangesTimelineRows({
      layout: "tree",
      sections: [{ variant: "unstaged", files, collapsed: false, selectedKeys: [] }],
      collapsedRepositories: new Set(),
      collapsedDirectories: new Set([changesDirectoryExpansionKey("unstaged", "", "src")]),
    });

    expect(expandedRows.map((row) => row.kind)).toEqual(["section", "directory", "file", "file"]);
    expect(collapsedRows.map((row) => row.kind)).toEqual(["section", "directory"]);
  });

  it("omits files when a repository is collapsed", () => {
    const rows = buildChangesTimelineRows({
      layout: "flat",
      sections: [
        {
          variant: "unstaged",
          files: [file("a.ts", "frontend"), file("b.ts", "backend")],
          collapsed: false,
          selectedKeys: [],
        },
      ],
      collapsedRepositories: new Set([changesRepositoryExpansionKey("frontend")]),
      collapsedDirectories: new Set(),
    });

    expect(rows.filter((row) => row.kind === "file").map((row) => row.file.path)).toEqual(["b.ts"]);
  });

  it("keeps the complete section count when the file list is a filtered projection", () => {
    const rows = buildChangesTimelineRows({
      layout: "flat",
      sections: [
        {
          variant: "unstaged",
          files: [file(BUTTON_FILE)],
          count: 12,
          collapsed: false,
          selectedKeys: [],
        },
      ],
      collapsedRepositories: new Set(),
      collapsedDirectories: new Set(),
    });

    expect(rows[0]).toMatchObject({ kind: "section", count: 12 });
    expect(rows.filter((row) => row.kind === "file")).toHaveLength(1);
  });
});

describe("buildChangesHistoryTimelineRows", () => {
  it("bounds expanded historical files as individual rows in a full target scope", () => {
    const files = Array.from({ length: 50_000 }, (_, index) => ({
      path: `src/file-${String(index).padStart(5, "0")}.ts`,
      status: MODIFIED_STATUS,
      plus: 2,
      minus: 1,
      repositoryName: BACKEND_REPOSITORY,
    }));
    const commit = historyCommit("same-sha", BACKEND_REPOSITORY);
    const rows = buildChangesHistoryTimelineRows(
      [
        {
          kind: "commits",
          sectionKey: "local",
          label: "Commits",
          testId: COMMITS_SECTION_TEST_ID,
          collapsed: false,
          commits: [{ commit, detail: { expanded: true, status: "loaded", files } }],
          collapsedRepositories: new Set(),
          collapsedDirectories: new Set(),
          layout: "flat",
        },
      ],
      new Set(),
    );

    const fileRows = rows.filter((row) => row.kind === COMMIT_FILE_ROW_KIND);
    expect(fileRows).toHaveLength(50_000);
    expect(fileRows[0]).toMatchObject({ kind: COMMIT_FILE_ROW_KIND, file: files[0] });
    expect(fileRows.at(-1)).toMatchObject({ kind: COMMIT_FILE_ROW_KIND, file: files.at(-1) });
    expect(new Set(rows.map((row) => row.key)).size).toBe(rows.length);
    expect(fileRows[0]?.groups).toHaveLength(4);
  });
});

describe("buildChangesHistoryTimelineRows: provider files", () => {
  it("allocates sibling spacing and content inset inside expanded provider row shells", () => {
    const files = ["one.ts", "two.ts", "three.ts"].map((path) => ({
      path,
      status: MODIFIED_STATUS,
    }));
    const rows = buildChangesHistoryTimelineRows(
      [
        {
          kind: "pr",
          sectionKey: PROVIDER_SECTION_KEY,
          label: PR_FILES_LABEL,
          testId: PROVIDER_SECTION_TEST_ID,
          collapsed: false,
          files,
          collapsedRepositories: new Set(),
        },
      ],
      new Set(),
    );
    const fileRows = rows.filter((row) => row.kind === "pr-file");

    expect(fileRows).toMatchObject([
      { paddingInlineStartPx: 16, paddingBlockEndPx: 2 },
      { paddingInlineStartPx: 16, paddingBlockEndPx: 2 },
      { paddingInlineStartPx: 16, paddingBlockEndPx: 10 },
    ]);

    const collapsed = buildChangesHistoryTimelineRows(
      [
        {
          kind: "pr",
          sectionKey: PROVIDER_SECTION_KEY,
          label: PR_FILES_LABEL,
          testId: PROVIDER_SECTION_TEST_ID,
          collapsed: true,
          files,
          collapsedRepositories: new Set(),
        },
      ],
      new Set(),
    );
    expect(collapsed[0]).not.toHaveProperty("paddingBlockEndPx");
  });

  it("preserves 50,000 provider files in one repository scope", () => {
    const files = Array.from({ length: 50_000 }, (_, index) => ({
      path: `src/provider-file-${String(index).padStart(5, "0")}.ts`,
      prKey: "github:workspace/repository#42",
      status: MODIFIED_STATUS,
      plus: 1,
      minus: 0,
      repository_name: BACKEND_REPOSITORY,
    }));
    const rows = buildChangesHistoryTimelineRows(
      [
        {
          kind: "pr",
          sectionKey: PROVIDER_SECTION_KEY,
          label: PR_FILES_LABEL,
          testId: PROVIDER_SECTION_TEST_ID,
          collapsed: false,
          files,
          collapsedRepositories: new Set(),
        },
      ],
      new Set(),
    );

    const fileRows = rows.filter((row) => row.kind === "pr-file");
    expect(rows[0]).toMatchObject({ kind: HISTORY_SECTION_ROW_KIND, count: 50_000 });
    expect(fileRows).toHaveLength(50_000);
    expect(fileRows[0]).toMatchObject({
      path: files[0]?.path,
      prKey: "github:workspace/repository#42",
    });
    expect(fileRows.at(-1)).toMatchObject({
      path: files.at(-1)?.path,
      repositoryName: BACKEND_REPOSITORY,
    });
    expect(fileRows[0]?.groups).toContainEqual({
      key: "history-pr-files-list:current-pr",
      testId: "pr-files-list",
      attributes: { role: "list" },
    });
    expect(new Set(rows.map((row) => row.key)).size).toBe(rows.length);
  });
});

describe("buildChangesHistoryTimelineRows: commit headers", () => {
  it("moves expanded commit footer space after its visible file rows", () => {
    const commit = historyCommit("expanded-detail", "");
    const rows = buildChangesHistoryTimelineRows(
      [
        {
          kind: "commits",
          sectionKey: "local",
          label: "Commits",
          testId: COMMITS_SECTION_TEST_ID,
          collapsed: false,
          commits: [
            {
              commit,
              detail: {
                expanded: true,
                status: "loaded",
                files: [
                  { path: "one.ts", status: MODIFIED_STATUS, plus: 1, minus: 0 },
                  { path: "two.ts", status: MODIFIED_STATUS, plus: 1, minus: 0 },
                ],
              },
            },
          ],
          collapsedRepositories: new Set(),
          collapsedDirectories: new Set(),
          layout: "flat",
        },
      ],
      new Set(),
    );
    const commitRow = rows.find((row) => row.kind === "commit");
    const fileRows = rows.filter((row) => row.kind === COMMIT_FILE_ROW_KIND);

    expect(commitRow).toMatchObject({ expanded: true });
    expect(fileRows).toMatchObject([
      { paddingInlineStartPx: 16, paddingBlockEndPx: 2 },
      { paddingInlineStartPx: 16, paddingBlockEndPx: 10 },
    ]);
  });

  it("preserves 50,000 commit headers in their complete source scope", () => {
    const commits = Array.from({ length: 50_000 }, (_, index) => ({
      commit: historyCommit(`sha-${String(index).padStart(5, "0")}`, BACKEND_REPOSITORY),
      detail: emptyDetail(),
    }));
    const collapsedCommitKeys = new Set(
      commits.map(({ commit }) => changesCommitExpansionKey("local", commit.detailTarget)),
    );
    const rows = buildChangesHistoryTimelineRows(
      [
        {
          kind: "commits",
          sectionKey: "local",
          label: "Commits",
          testId: COMMITS_SECTION_TEST_ID,
          collapsed: false,
          commits,
          collapsedRepositories: new Set(),
          collapsedDirectories: new Set(),
          layout: "flat",
        },
      ],
      collapsedCommitKeys,
    );

    const commitRows = rows.filter((row) => row.kind === "commit");
    expect(rows[0]).toMatchObject({ kind: HISTORY_SECTION_ROW_KIND, count: 50_000 });
    expect(commitRows).toHaveLength(50_000);
    expect(commitRows[0]).toMatchObject({ target: commits[0]?.commit.detailTarget });
    expect(commitRows.at(-1)).toMatchObject({ target: commits.at(-1)?.commit.detailTarget });
    expect(new Set(rows.map((row) => row.key)).size).toBe(rows.length);
  });

  it("keeps an expanded loading commit without adding a virtual status row", () => {
    const commit = historyCommit("pending-commit", BACKEND_REPOSITORY);
    const rows = buildChangesHistoryTimelineRows(
      [
        {
          kind: "commits",
          sectionKey: "local",
          label: "Commits",
          testId: COMMITS_SECTION_TEST_ID,
          collapsed: false,
          commits: [{ commit, detail: { expanded: true, status: "loading", files: [] } }],
          collapsedRepositories: new Set(),
          collapsedDirectories: new Set(),
          layout: "flat",
        },
      ],
      new Set(),
    );

    expect(rows.map((row) => row.kind)).toEqual([
      HISTORY_SECTION_ROW_KIND,
      HISTORY_REPOSITORY_ROW_KIND,
      "commit",
    ]);
  });
});

describe("buildChangesHistoryTimelineRows: file query", () => {
  type QueryFile = { path: string; status: typeof MODIFIED_STATUS; plus: number; minus: number };
  const queryFiles = (rows: string[]): QueryFile[] =>
    rows.map((path) => ({ path, status: MODIFIED_STATUS, plus: 1, minus: 0 }));

  function queryRows(files: QueryFile[], layout: "flat" | "tree", fileQuery: string) {
    return buildChangesHistoryTimelineRows(
      [
        {
          kind: "commits",
          sectionKey: "local",
          label: "Commits",
          testId: COMMITS_SECTION_TEST_ID,
          collapsed: false,
          commits: [
            {
              commit: historyCommit("query-commit", ""),
              detail: { expanded: true, status: "loaded", files },
            },
          ],
          collapsedRepositories: new Set(),
          collapsedDirectories: new Set(),
          layout,
          fileQuery,
        },
      ],
      new Set(),
    );
  }

  it("keeps matching commit files and their ancestor directories in tree layout", () => {
    const rows = queryRows(
      queryFiles(["apps/web/button.tsx", "apps/web/button/button-group.tsx", "docs/button.md"]),
      "tree",
      "WEB/BUTTON",
    );

    expect(
      rows.filter((row) => row.kind === COMMIT_FILE_ROW_KIND).map((row) => row.file.path),
    ).toEqual(["apps/web/button/button-group.tsx", "apps/web/button.tsx"]);
    expect(
      rows.filter((row) => row.kind === "commit-directory").map((row) => row.row.path),
    ).toEqual(["apps/web", "apps/web/button"]);
  });

  it("shows a no-match status when a loaded commit has files but none match", () => {
    const rows = queryRows(queryFiles(["src/a.ts"]), "flat", "zzz");

    expect(rows.filter((row) => row.kind === "commit-status")).toMatchObject([
      { status: "no-match" },
    ]);
    expect(rows.filter((row) => row.kind === COMMIT_FILE_ROW_KIND)).toHaveLength(0);
  });

  it("keeps the empty status for a commit with no files while a query is active", () => {
    const rows = queryRows([], "flat", "zzz");

    expect(rows.filter((row) => row.kind === "commit-status")).toMatchObject([{ status: "empty" }]);
  });

  it("keeps the complete provider section count for a filtered file list", () => {
    const rows = buildChangesHistoryTimelineRows(
      [
        {
          kind: "pr",
          sectionKey: PROVIDER_SECTION_KEY,
          label: PR_FILES_LABEL,
          testId: PROVIDER_SECTION_TEST_ID,
          collapsed: false,
          files: [{ path: BUTTON_FILE, status: MODIFIED_STATUS }],
          count: 10,
          collapsedRepositories: new Set(),
        },
      ],
      new Set(),
    );

    expect(rows[0]).toMatchObject({ kind: HISTORY_SECTION_ROW_KIND, count: 10 });
    expect(rows.filter((row) => row.kind === "pr-file")).toHaveLength(1);
  });
});

describe("buildChangesHistoryTimelineRows: collapsed scopes", () => {
  it("omits descendants for collapsed sections, repositories, and commits", () => {
    const commit = historyCommit("same-sha", BACKEND_REPOSITORY);
    const detail: CommitInlineDetailSnapshot = {
      expanded: true,
      status: "loaded",
      files: [{ path: "src/a.ts", status: MODIFIED_STATUS, plus: 1, minus: 0 }],
    };
    const commitSection = {
      kind: "commits" as const,
      sectionKey: "local",
      label: "Commits",
      testId: COMMITS_SECTION_TEST_ID,
      collapsed: false,
      commits: [{ commit, detail }],
      collapsedRepositories: new Set<string>(),
      collapsedDirectories: new Set<string>(),
      layout: "flat" as const,
    };
    const collapsedCommit = buildChangesHistoryTimelineRows(
      [commitSection],
      new Set([changesCommitExpansionKey("local", commit.detailTarget)]),
    );
    const collapsedRepository = buildChangesHistoryTimelineRows(
      [
        {
          ...commitSection,
          collapsedRepositories: new Set([
            JSON.stringify(["changes", HISTORY_REPOSITORY_ROW_KIND, "local", BACKEND_REPOSITORY]),
          ]),
        },
      ],
      new Set(),
    );
    const collapsedSection = buildChangesHistoryTimelineRows(
      [{ ...commitSection, collapsed: true }],
      new Set(),
    );

    expect(collapsedCommit.map((row) => row.kind)).toEqual([
      HISTORY_SECTION_ROW_KIND,
      HISTORY_REPOSITORY_ROW_KIND,
      "commit",
    ]);
    expect(collapsedRepository.map((row) => row.kind)).toEqual([
      HISTORY_SECTION_ROW_KIND,
      HISTORY_REPOSITORY_ROW_KIND,
    ]);
    expect(collapsedSection.map((row) => row.kind)).toEqual([HISTORY_SECTION_ROW_KIND]);
  });
});

describe("buildChangesHistoryTimelineRows: repository identity", () => {
  it("does not merge same-SHA commits from different repositories", () => {
    const rows = buildChangesHistoryTimelineRows(
      [
        {
          kind: "commits",
          sectionKey: "local",
          label: "Commits",
          testId: COMMITS_SECTION_TEST_ID,
          collapsed: false,
          commits: [
            { commit: historyCommit("same-sha", "frontend"), detail: emptyDetail() },
            { commit: historyCommit("same-sha", BACKEND_REPOSITORY), detail: emptyDetail() },
          ],
          collapsedRepositories: new Set(),
          collapsedDirectories: new Set(),
          layout: "flat",
        },
      ],
      new Set(),
    );

    const commitRows = rows.filter((row) => row.kind === "commit");
    expect(commitRows.map((row) => row.targetKey)).toHaveLength(2);
    expect(new Set(commitRows.map((row) => row.key)).size).toBe(2);
    expect(commitRows[0]?.groups.map((group) => group.testId)).toContain("commits-list");
  });
});

describe("buildChangesTimelineRows: complete repository counts", () => {
  it("keeps working-tree repository counts when files are filtered", () => {
    const rows = buildChangesTimelineRows({
      layout: "flat",
      sections: [
        {
          variant: "unstaged",
          files: [file(BUTTON_FILE, "frontend"), file("button.ts", "backend")],
          count: 25,
          repositoryCounts: { frontend: 20, backend: 5 },
          collapsed: false,
          selectedKeys: [],
        },
      ],
      collapsedRepositories: new Set(),
      collapsedDirectories: new Set(),
    });

    expect(rows.filter((row) => row.kind === "repository")).toMatchObject([
      { repositoryName: "frontend", count: 20 },
      { repositoryName: "backend", count: 5 },
    ]);
  });

  it("keeps provider repository counts when files are filtered", () => {
    const rows = buildChangesHistoryTimelineRows(
      [
        {
          kind: "pr",
          sectionKey: PROVIDER_SECTION_KEY,
          label: PR_FILES_LABEL,
          testId: PROVIDER_SECTION_TEST_ID,
          collapsed: false,
          files: [
            { path: BUTTON_FILE, status: MODIFIED_STATUS, repository_name: "frontend" },
            { path: "button.ts", status: MODIFIED_STATUS, repository_name: "backend" },
          ],
          count: 25,
          repositoryCounts: { frontend: 20, backend: 5 },
          collapsedRepositories: new Set(),
        },
      ],
      new Set(),
    );

    expect(rows.filter((row) => row.kind === HISTORY_REPOSITORY_ROW_KIND)).toMatchObject([
      { repositoryName: "frontend", count: 20 },
      { repositoryName: "backend", count: 5 },
    ]);
  });
});

function historyCommit(sha: string, repositoryName: string): CommitItem {
  return {
    commit_sha: sha,
    commit_message: "Historical change",
    insertions: 1,
    deletions: 0,
    statsAvailable: true,
    detailTarget: { source: "local", sha, repo: repositoryName },
    repository_name: repositoryName,
  };
}

function emptyDetail(): CommitInlineDetailSnapshot {
  return { expanded: false, status: "idle", files: [] };
}

function phoneRows(files: ChangedFile[], count = files.length) {
  return buildChangesTimelineRows({
    layout: "tree",
    compactFolders: true,
    sections: [{ variant: "staged", files, count, collapsed: false, selectedKeys: [] }],
    collapsedRepositories: new Set(),
    collapsedDirectories: new Set(),
  });
}

it("shares a phone row only for an expanded top-level folder with one file", () => {
  const leaf = file("src/usage/history.ts");
  const rows = phoneRows([leaf, file("lib/a.ts"), file("lib/nested/b.ts")]);
  expect(rows.map((row) => row.kind)).toEqual([
    "section",
    "directory",
    "directory",
    "file",
    "file",
    "directory",
  ]);
  expect(rows.at(-1)).toMatchObject({ row: { displayName: "src/usage" }, inlineFile: leaf });
});

it("fits a single phone tree entry into its section unless a filter hides other files", () => {
  const change = file("src/usage/history.ts", "core");
  const rows = (count: number) => phoneRows([change], count);
  expect(rows(1).map((row) => row.kind)).toEqual(["repository", "section"]);
  expect(rows(1)[1]).toMatchObject({ inlineFile: change });
  expect(rows(2).map((row) => row.kind)).toEqual(["repository", "section", "directory"]);
});
