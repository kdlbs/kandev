import type { OfficeTask, TaskGroupBy } from "@/lib/state/slices/office/types";
import type { FlatTaskNode } from "./use-tasks-tree";

export type OfficeTaskGroupLabels = {
  unassigned: string;
  noParent: string;
  parentUnavailable: string;
  statuses: Record<string, string>;
  priorities: Record<string, string>;
  assignees: Record<string, string>;
  projects: Record<string, string>;
};

export type OfficeTaskGroup = {
  key: string;
  value: string;
  label: string;
  count: number;
  nodes: FlatTaskNode[];
};

type GroupOfficeTaskNodesOptions = {
  groupBy: Exclude<TaskGroupBy, "none">;
  matchingTasks: OfficeTask[];
  visibleNodes: FlatTaskNode[];
  loadedTasks: OfficeTask[];
  nestingEnabled: boolean;
  labels: OfficeTaskGroupLabels;
  order?: string[];
};

type GroupIdentity = {
  key: string;
  value: string;
  label: string;
  unavailableParent: boolean;
  noParent: boolean;
};

type GroupingContext = {
  groupBy: Exclude<TaskGroupBy, "none">;
  byId: Map<string, OfficeTask>;
  loadedById: Map<string, OfficeTask>;
  nestingEnabled: boolean;
  labels: OfficeTaskGroupLabels;
};

const UNASSIGNED = "__unassigned__";
const NO_PARENT = "__no_parent__";
const UNAVAILABLE_PARENT = "__parent_unavailable__";

function rawGroupValue(task: OfficeTask, groupBy: Exclude<TaskGroupBy, "none">): string {
  switch (groupBy) {
    case "status":
      return task.status;
    case "priority":
      return task.priority;
    case "assignee":
      return task.assigneeAgentProfileId || task.assigneeUserId || UNASSIGNED;
    case "project":
      return task.projectId || UNASSIGNED;
    case "parent":
      return task.parentId || NO_PARENT;
  }
}

function rootTask(task: OfficeTask, byId: Map<string, OfficeTask>): OfficeTask {
  const seen = new Set([task.id]);
  let current = task;
  while (current.parentId) {
    const parent = byId.get(current.parentId);
    if (!parent || seen.has(parent.id)) break;
    seen.add(parent.id);
    current = parent;
  }
  return current;
}

function identityFor(task: OfficeTask, context: GroupingContext): GroupIdentity {
  const { groupBy, byId, loadedById, nestingEnabled, labels } = context;
  if (groupBy !== "parent" && nestingEnabled) {
    task = rootTask(task, byId);
  }

  const value = rawGroupValue(task, groupBy);
  if (groupBy === "parent") {
    if (value === NO_PARENT) {
      return {
        key: "parent:no-parent",
        value,
        label: labels.noParent,
        unavailableParent: false,
        noParent: true,
      };
    }
    const parent = loadedById.get(value);
    if (!parent) {
      return {
        key: "parent:unavailable",
        value: UNAVAILABLE_PARENT,
        label: labels.parentUnavailable,
        unavailableParent: true,
        noParent: false,
      };
    }
    return {
      key: `parent:${parent.id}`,
      value: parent.id,
      label: parent.title,
      unavailableParent: false,
      noParent: false,
    };
  }

  let label = value;
  if (value === UNASSIGNED) label = labels.unassigned;
  else if (groupBy === "status") label = labels.statuses[value] ?? value;
  else if (groupBy === "priority") label = labels.priorities[value] ?? value;
  else if (groupBy === "assignee") label = labels.assignees[value] ?? value;
  else if (groupBy === "project") label = labels.projects[value] ?? value;

  return {
    key: `${groupBy}:${value}`,
    value,
    label,
    unavailableParent: false,
    noParent: false,
  };
}

function compareGroups(
  a: OfficeTaskGroup & { unavailableParent: boolean; noParent: boolean },
  b: OfficeTaskGroup & { unavailableParent: boolean; noParent: boolean },
  order: string[],
): number {
  if (a.noParent !== b.noParent) return a.noParent ? -1 : 1;
  if (a.unavailableParent !== b.unavailableParent) return a.unavailableParent ? 1 : -1;
  const aOrder = order.indexOf(a.value);
  const bOrder = order.indexOf(b.value);
  if (aOrder >= 0 && bOrder >= 0 && aOrder !== bOrder) return aOrder - bOrder;
  if (aOrder >= 0 && bOrder < 0) return -1;
  if (bOrder >= 0 && aOrder < 0) return 1;
  return a.label.localeCompare(b.label);
}

export function groupOfficeTaskNodes({
  groupBy,
  matchingTasks,
  visibleNodes,
  loadedTasks,
  nestingEnabled,
  labels,
  order = [],
}: GroupOfficeTaskNodesOptions): OfficeTaskGroup[] {
  const matchingById = new Map(matchingTasks.map((task) => [task.id, task]));
  const loadedById = new Map(loadedTasks.map((task) => [task.id, task]));
  const context = { groupBy, byId: matchingById, loadedById, nestingEnabled, labels };
  const groups = new Map<
    string,
    OfficeTaskGroup & { unavailableParent: boolean; noParent: boolean }
  >();

  for (const task of matchingTasks) {
    const identity = identityFor(task, context);
    const existing = groups.get(identity.key);
    if (existing) {
      existing.count += 1;
      continue;
    }
    groups.set(identity.key, {
      key: identity.key,
      value: identity.value,
      label: identity.label,
      count: 1,
      nodes: [],
      unavailableParent: identity.unavailableParent,
      noParent: identity.noParent,
    });
  }

  for (const node of visibleNodes) {
    if (!matchingById.has(node.task.id)) continue;
    const identity = identityFor(node.task, context);
    groups.get(identity.key)?.nodes.push(node);
  }

  return [...groups.values()]
    .sort((a, b) => compareGroups(a, b, order))
    .map(({ unavailableParent: _unavailable, noParent: _noParent, ...group }) => group);
}
