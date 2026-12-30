import { expect, it } from "vitest";
import type { ChangedFile } from "./changes-panel-helpers";
import { buildChangesTimelineRows } from "./changes-timeline-model";

function file(path: string, repositoryName: string): ChangedFile {
  return {
    path,
    repositoryName,
    status: "modified",
    staged: false,
    plus: 1,
    minus: 0,
    oldPath: undefined,
  };
}

// @covers AC-PLUGINS-CHANGES-VIEWS-001.3
it("keeps grouped working files inside their repository and stage even in compact tree mode", () => {
  const files = [file("src/index.ts", "web"), file("src/index.ts", "api")];
  const grouped = new Map(
    files.map((item) => [
      item.repositoryName ?? "",
      [{ id: "code", label: "Code", files: [item] }],
    ]),
  );
  const rows = buildChangesTimelineRows({
    compactFolders: true,
    layout: "tree",
    sections: [
      {
        variant: "unstaged",
        files,
        collapsed: false,
        selectedKeys: [],
        viewKey: "a",
        groupsByRepository: grouped,
      },
    ],
    collapsedRepositories: new Set(),
    collapsedDirectories: new Set(),
  });
  expect(rows.map((row) => row.kind)).toEqual([
    "repository",
    "section",
    "view-group",
    "file",
    "repository",
    "section",
    "view-group",
    "file",
  ]);
  expect(new Set(rows.map((row) => row.key)).size).toBe(rows.length);
  expect(rows[2]).toMatchObject({ label: "Code", skipFocus: true });
  expect(rows[3]).toMatchObject({ file: files[0], treeMode: false });
  expect(rows[7]).toMatchObject({ file: files[1], treeMode: false });
});

// @covers AC-UI-IGNORED-FILES-VISIBILITY-002.5
it("keeps ignored entries after the plugin groups without counting them", () => {
  const changed = file("src/index.ts", "");
  const rows = buildChangesTimelineRows({
    compactFolders: true,
    layout: "tree",
    sections: [
      {
        variant: "unstaged",
        files: [changed],
        collapsed: false,
        selectedKeys: [],
        viewKey: "a",
        groupsByRepository: new Map([["", [{ id: "code", label: "Code", files: [changed] }]]]),
        ignored: [
          { repositoryName: "", path: ".env", treePath: ".env", isDir: false, expanded: false },
        ],
      },
    ],
    collapsedRepositories: new Set(),
    collapsedDirectories: new Set(),
  });
  expect(rows.map((row) => row.kind)).toEqual(["section", "view-group", "file", "ignored-file"]);
  expect(rows[0]).toMatchObject({ count: 1, inlineFile: undefined });
});
