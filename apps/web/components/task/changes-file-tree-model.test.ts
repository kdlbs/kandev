import { describe, expect, it } from "vitest";
import type { WorkspaceRootFile } from "@/lib/types/workspace-files";
import { buildChangesTree, flattenChangesTree } from "./changes-file-tree-model";

describe("buildChangesTree", () => {
  it("builds a deeply nested path without recursive stack overflow", () => {
    const path = `${Array.from({ length: 12_000 }, () => "d").join("/")}/leaf.ts`;

    expect(() =>
      buildChangesTree([
        { path, status: "modified", staged: false, plus: 1, minus: 0, oldPath: undefined },
      ]),
    ).not.toThrow();
  });

  it("sorts directories before files and keeps pathless entries out", () => {
    const tree = buildChangesTree([
      { path: "z.ts", status: "modified", staged: false, plus: 1, minus: 0, oldPath: undefined },
      {
        path: "src/a.ts",
        status: "modified",
        staged: false,
        plus: 1,
        minus: 0,
        oldPath: undefined,
      },
      {
        path: "src/b.ts",
        status: "modified",
        staged: false,
        plus: 1,
        minus: 0,
        oldPath: undefined,
      },
      { path: "", status: "modified", staged: false, plus: 1, minus: 0, oldPath: undefined },
    ]);

    expect(tree.map((node) => node.path)).toEqual(["src", "z.ts"]);
    expect(tree[0].children?.map((node) => node.path)).toEqual(["src/a.ts", "src/b.ts"]);
  });

  it("retains path-bearing input records without converting their type", () => {
    const outsideFile: WorkspaceRootFile = {
      path: "reports/daily/summary.md",
      size: 12,
      modified_at: "2026-11-23T10:00:00Z",
    };

    const tree = buildChangesTree([outsideFile]);

    expect(tree[0].children?.[0].children?.[0].file).toBe(outsideFile);
  });

  it("keeps an embedded checkout as one named leaf", () => {
    const nested = {
      path: "nested/",
      status: "untracked",
      staged: false,
      plus: 0,
      minus: 0,
      oldPath: undefined,
      repositoryName: "frontend",
    };
    const toolsNested = {
      ...nested,
      path: "tools/nested/",
    };
    const sibling = {
      ...nested,
      path: "tools/a.ts",
    };

    const tree = buildChangesTree([nested, toolsNested, sibling]);

    expect(tree.map(({ name, path, isDir }) => ({ name, path, isDir }))).toEqual([
      { name: "tools", path: "tools", isDir: true },
      { name: "nested/", path: "nested/", isDir: false },
    ]);
    const tools = tree[0];
    expect(tools.children?.map(({ name, path, isDir }) => ({ name, path, isDir })) ?? []).toEqual([
      { name: "a.ts", path: "tools/a.ts", isDir: false },
      { name: "nested/", path: "tools/nested/", isDir: false },
    ]);
    expect(tools.children?.[0].file).toBe(sibling);
    expect(tools.children?.[1].file).toBe(toolsNested);
    expect(tree[1].file).toBe(nested);
    expect(tree.some((node) => node.isDir && node.name === "nested")).toBe(false);

    const flattened = flattenChangesTree(tree, () => false);
    expect(flattened.map((row) => row.displayName)).toEqual([
      "tools",
      "a.ts",
      "nested/",
      "nested/",
    ]);
    expect(flattened.every((row) => row.node.name.length > 0 && row.node.path.length > 0)).toBe(
      true,
    );
  });
});
