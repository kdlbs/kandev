import { describe, expect, it } from "vitest";
import type { TaskSwitcherItem } from "../task-switcher-types";
import { buildMobileFacetGroupedPage, sortMobileFacetPageGroups } from "./mobile-task-list-facets";

function task(id: string, parentTaskId?: string, subtaskCount?: number): TaskSwitcherItem {
  return { id, title: id, parentTaskId, subtaskCount };
}

describe("mobile plugin facet grouping", () => {
  const tasks = [task("multi"), task("single"), task("empty")];
  const values = {
    "facet:plugin:tags:multi": [
      { value: "alpha", label: "Alpha" },
      { value: "beta", label: "Beta" },
    ],
    "facet:plugin:tags:single": [{ value: "beta", label: "Beta" }],
  };

  it("groups multi-value tasks in every section and keeps unassigned rows", () => {
    const grouped = buildMobileFacetGroupedPage(
      tasks,
      tasks.map(({ id }) => ({ kind: "task" as const, task_id: id })),
      "facet:plugin:tags",
      { facetValues: values, unassignedLabel: "Unassigned" },
    );

    expect(
      grouped.groups.map((group) => [group.label, group.tasks.map((item) => item.id)]),
    ).toEqual([
      ["Alpha", ["multi"]],
      ["Beta", ["multi", "single"]],
      ["Unassigned", ["empty"]],
    ]);
  });

  it("sorts only the supplied page and retains the unassigned order last", () => {
    const pageOrder = [tasks[1]!, tasks[0]!, tasks[2]!];
    const grouped = {
      groupKey: "none" as const,
      groups: [{ key: "all", label: "", tasks: pageOrder, matchingCount: pageOrder.length }],
      subTasksByParentId: new Map<string, TaskSwitcherItem[]>(),
    };
    const sorted = sortMobileFacetPageGroups(grouped, "facet:plugin:tags", values);

    expect(sorted.groups[0]?.tasks.map((item) => item.id)).toEqual(["multi", "single", "empty"]);
  });

  it("keeps each task's child membership inside its own facet group", () => {
    const parent = { ...task("parent", undefined, 1), runningSubtaskCount: 1 };
    const child = { ...task("child", "parent"), hasRunningSession: true };
    const grouped = buildMobileFacetGroupedPage(
      [parent, child],
      [
        { kind: "task", task_id: "parent", depth: 0 },
        { kind: "task", task_id: "child", parent_id: "parent", depth: 1 },
      ],
      "tags",
      {
        facetValues: {
          "tags:parent": [
            { value: "alpha", label: "Alpha" },
            { value: "beta", label: "Beta" },
          ],
          "tags:child": [{ value: "alpha", label: "Alpha" }],
        },
        unassignedLabel: "Unassigned",
      },
    );

    const alpha = grouped.groups.find((group) => group.label === "Alpha");
    const beta = grouped.groups.find((group) => group.label === "Beta");
    expect(alpha?.tasks.map((item) => item.id)).toEqual(["parent"]);
    expect(alpha?.subTasksByParentId?.get("parent")?.map((item) => item.id)).toEqual(["child"]);
    expect(beta?.tasks.map((item) => item.id)).toEqual(["parent"]);
    expect(beta?.subTasksByParentId?.get("parent")).toBeUndefined();
    expect(beta?.tasks[0]?.subtaskCount).toBe(0);
    expect(alpha?.tasks[0]?.runningSubtaskCount).toBe(1);
    expect(beta?.tasks[0]?.runningSubtaskCount).toBe(0);
  });

  it("keeps the server's running count when descendants are not on the page", () => {
    const grouped = buildMobileFacetGroupedPage(
      [task("parent")],
      [{ kind: "task", task_id: "parent", depth: 0, subtask_count: 2, running_subtask_count: 2 }],
      "tags",
      { facetValues: {}, unassignedLabel: "Unassigned" },
    );

    expect(grouped.groups[0]?.tasks[0]?.runningSubtaskCount).toBe(2);
  });
});

describe("mobile plugin facet running counts", () => {
  it("shows the running count on both nested parent rows of a three-level group", () => {
    const root = task("root", undefined, 2);
    const mid = task("mid", "root", 1);
    const leaf = { ...task("leaf", "mid"), hasRunningSession: true };
    const alpha = [{ value: "alpha", label: "Alpha" }];
    const grouped = buildMobileFacetGroupedPage(
      [root, mid, leaf],
      [
        { kind: "task", task_id: "root", depth: 0 },
        { kind: "task", task_id: "mid", parent_id: "root", depth: 1 },
        { kind: "task", task_id: "leaf", parent_id: "mid", depth: 2 },
      ],
      "tags",
      {
        facetValues: { "tags:root": alpha, "tags:mid": alpha, "tags:leaf": alpha },
        unassignedLabel: "Unassigned",
      },
    );

    const group = grouped.groups.find((item) => item.label === "Alpha");
    expect(group?.tasks[0]?.runningSubtaskCount).toBe(1);
    expect(group?.subTasksByParentId?.get("root")?.[0]?.runningSubtaskCount).toBe(1);
  });

  it("uses the server count rather than counting an unknown running state as stopped", () => {
    const parent = task("parent", undefined, 1);
    const child = task("child", "parent");
    const grouped = buildMobileFacetGroupedPage(
      [parent, child],
      [
        {
          kind: "task",
          task_id: "parent",
          depth: 0,
          subtask_count: 1,
          running_subtask_count: 1,
        },
        { kind: "task", task_id: "child", parent_id: "parent", depth: 1 },
      ],
      "tags",
      {
        facetValues: {
          "tags:parent": [{ value: "alpha", label: "Alpha" }],
          "tags:child": [{ value: "alpha", label: "Alpha" }],
        },
        unassignedLabel: "Unassigned",
      },
    );

    expect(grouped.groups[0]?.tasks[0]?.runningSubtaskCount).toBe(1);
  });

  it("leaves a running descendant from another facet out of an unknown-state row", () => {
    const parent = task("parent", undefined, 2);
    const unknownChild = task("unknown", "parent");
    const runningChild = { ...task("running", "parent"), hasRunningSession: true };
    const grouped = buildMobileFacetGroupedPage(
      [parent, unknownChild, runningChild],
      [
        { kind: "task", task_id: "parent", depth: 0, subtask_count: 2, running_subtask_count: 1 },
        { kind: "task", task_id: "unknown", parent_id: "parent", depth: 1 },
        { kind: "task", task_id: "running", parent_id: "parent", depth: 1 },
      ],
      "tags",
      {
        facetValues: {
          "tags:parent": [{ value: "alpha", label: "Alpha" }],
          "tags:unknown": [{ value: "alpha", label: "Alpha" }],
          "tags:running": [{ value: "beta", label: "Beta" }],
        },
        unassignedLabel: "Unassigned",
      },
    );

    const alpha = grouped.groups.find((group) => group.label === "Alpha");
    expect(alpha?.tasks[0]?.runningSubtaskCount).toBe(0);
  });
});
