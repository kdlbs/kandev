import { describe, expect, it } from "vitest";
import { groupOfficeTaskNodes } from "./task-grouping";
import type { FlatTaskNode } from "./use-tasks-tree";
import type { OfficeTask, TaskGroupBy } from "@/lib/state/slices/office/types";

const LABELS = {
  unassigned: "Unassigned",
  noParent: "No parent",
  parentUnavailable: "Parent unavailable",
  statuses: { todo: "To do" },
  priorities: { high: "High", low: "Low" },
  assignees: { agent: "Agent A" },
  projects: { project: "Project A" },
};

function task(
  id: string,
  priority: OfficeTask["priority"],
  options: Partial<OfficeTask> = {},
): OfficeTask {
  return {
    id,
    workspaceId: "workspace-1",
    identifier: id.toUpperCase(),
    title: id,
    status: "todo",
    priority,
    createdAt: "2026-01-01T00:00:00.000Z",
    updatedAt: "2026-01-01T00:00:00.000Z",
    ...options,
  };
}

function node(taskValue: OfficeTask, level = 0, hasChildren = false): FlatTaskNode {
  return { task: taskValue, level, hasChildren };
}

function group(
  groupBy: Exclude<TaskGroupBy, "none">,
  matchingTasks: OfficeTask[],
  visibleNodes: FlatTaskNode[],
  options: {
    nestingEnabled?: boolean;
    loadedTasks?: OfficeTask[];
    order?: string[];
  } = {},
) {
  return groupOfficeTaskNodes({
    groupBy,
    matchingTasks,
    visibleNodes,
    loadedTasks: options.loadedTasks ?? matchingTasks,
    nestingEnabled: options.nestingEnabled ?? false,
    labels: LABELS,
    order: options.order,
  });
}

describe("groupOfficeTaskNodes", () => {
  it("groups matching loaded tasks in metadata order and counts the matching records", () => {
    const high = task("high", "high");
    const low = task("low", "low");

    const groups = group("priority", [low, high], [node(low), node(high)], {
      order: ["high", "low"],
    });

    expect(
      groups.map(({ label, count, nodes }) => [label, count, nodes.map((item) => item.task.id)]),
    ).toEqual([
      ["High", 1, ["high"]],
      ["Low", 1, ["low"]],
    ]);
  });

  it("keeps a visible child with its matching loaded parent when nesting is enabled", () => {
    const parent = task("parent", "high");
    const child = task("child", "low", { parentId: parent.id });

    const groups = group("priority", [parent, child], [node(parent, 0, true), node(child, 1)], {
      nestingEnabled: true,
      order: ["high", "low"],
    });

    expect(
      groups.map(({ key, count, nodes }) => [key, count, nodes.map((item) => item.task.id)]),
    ).toEqual([["priority:high", 2, ["parent", "child"]]]);
  });

  it("groups children by parent and labels missing and unparented parents", () => {
    const parent = task("parent", "high");
    const child = task("child", "low", { parentId: parent.id });
    const orphan = task("orphan", "low", { parentId: "unloaded-parent" });
    const root = task("root", "low");

    const groups = group(
      "parent",
      [parent, child, orphan, root],
      [node(parent), node(child), node(orphan), node(root)],
      { loadedTasks: [parent, child, orphan, root] },
    );

    expect(
      groups.map(({ label, count, nodes }) => [label, count, nodes.map((item) => item.task.id)]),
    ).toEqual([
      ["No parent", 2, ["parent", "root"]],
      ["parent", 1, ["child"]],
      ["Parent unavailable", 1, ["orphan"]],
    ]);
  });
});
