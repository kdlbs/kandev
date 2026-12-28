import { describe, expect, it } from "vitest";
import type { ChangedFile } from "./changes-panel-helpers";
import { filterIgnoredItems, type ChangesIgnoredItem } from "./changes-ignored-model";
import {
  buildChangesTimelineRows,
  type ChangesTimelineRow,
  type ChangesTimelineSectionInput,
} from "./changes-timeline-model";

const file = (path: string, repositoryName = ""): ChangedFile => ({
  path,
  status: "modified",
  staged: false,
  plus: 1,
  minus: 0,
  oldPath: undefined,
  repositoryName,
});

const ignored = (path: string, extra: Partial<ChangesIgnoredItem> = {}): ChangesIgnoredItem => ({
  repositoryName: "",
  path,
  treePath: path,
  isDir: false,
  expanded: false,
  ...extra,
});

const unstaged = (
  files: ChangedFile[],
  items: ChangesIgnoredItem[],
): ChangesTimelineSectionInput => ({
  variant: "unstaged",
  files,
  ignored: items,
  collapsed: false,
  selectedKeys: [],
});

function build(layout: "tree" | "flat", section: ChangesTimelineSectionInput) {
  return buildChangesTimelineRows({
    layout,
    compactFolders: true,
    sections: [section],
    collapsedRepositories: new Set(),
    collapsedDirectories: new Set(),
  });
}

function labels(rows: ChangesTimelineRow[]) {
  return rows.map((row) => {
    if (row.kind === "file") return row.file.path;
    if (row.kind === "directory") return `${row.row.displayName}/`;
    if (row.kind === "ignored-file" || row.kind === "ignored-directory")
      return `~${row.displayName}`;
    return row.kind === "section" ? `${row.variant}:${row.count}` : row.kind;
  });
}

// @covers AC-UI-IGNORED-FILES-VISIBILITY-002.1, 002.5, 002.6, 002.8
describe("ignored rows in the Changes timeline", () => {
  const items = [
    ignored("apps/node_modules", { isDir: true }),
    ignored(".shots/a/b", { isDir: true }),
    ignored("apps/web/.env"),
  ];

  it("merges ignored entries into the unstaged tree without compacting through them", () => {
    const rows = build("tree", unstaged([file("apps/web/main.ts")], items));

    expect(labels(rows)).toEqual([
      "unstaged:1",
      ".shots/a/",
      "~b",
      "apps/",
      "~node_modules",
      "web/",
      "~.env",
      "apps/web/main.ts",
    ]);
  });

  it("lists ignored entries after the files in the flat layout", () => {
    const rows = build("flat", unstaged([file("z.ts")], [ignored("out", { isDir: true })]));

    expect(labels(rows)).toEqual(["unstaged:1", "z.ts", "~out"]);
  });

  it("keeps every row for a section that only holds ignored entries", () => {
    const rows = build("tree", unstaged([], [ignored("only.log")]));

    expect(labels(rows)).toEqual(["unstaged:0", "~only.log"]);
  });

  it("does not place a section's only file in the header when ignored rows exist", () => {
    const rows = build("tree", unstaged([file("main.ts")], [ignored("only.log")]));

    expect(rows[0]).toMatchObject({ kind: "section", inlineFile: undefined });
    expect(labels(rows)).toEqual(["unstaged:1", "main.ts", "~only.log"]);
  });

  it("groups ignored entries under their own repository with unchanged counts", () => {
    const rows = build(
      "tree",
      unstaged([file("main.ts", "one")], [ignored("x.log", { repositoryName: "two" })]),
    );

    expect(rows.filter((row) => row.kind === "section").map((row) => row.count)).toEqual([1, 0]);
  });

  it("filters to matches and the folders that contain them", () => {
    const folder = ignored("out", { isDir: true, expanded: true });
    const filtered = filterIgnoredItems([folder, ignored("out/shot.png"), ignored("x")], "shot");

    expect(filtered.map((item) => item.path)).toEqual(["out", "out/shot.png"]);
  });
});
