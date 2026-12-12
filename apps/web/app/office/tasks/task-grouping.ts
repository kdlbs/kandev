import type { OfficeTask, TaskGroupBy } from "@/lib/state/slices/office/types";
import {
  NO_PARENT_GROUP_VALUE,
  taskGroupValue,
  UNASSIGNED_GROUP_VALUE,
  type FlatTaskNode,
} from "./use-tasks-tree";

export type OfficeTaskGroupLabels = {
  unassigned: string;
  noParent: string;
  unknown: string;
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
  loadedById: Map<string, OfficeTask>;
  labels: OfficeTaskGroupLabels;
};

const UNAVAILABLE_PARENT = "__parent_unavailable__";

function identityFor(task: OfficeTask, context: GroupingContext): GroupIdentity {
  const { groupBy, loadedById, labels } = context;
  const value = taskGroupValue(task, groupBy);
  if (groupBy === "parent") {
    if (value === NO_PARENT_GROUP_VALUE) {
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
        label: labels.unknown,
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
  if (value === UNASSIGNED_GROUP_VALUE) label = labels.unassigned;
  else if (groupBy === "status") label = labels.statuses[value] ?? labels.unknown;
  else if (groupBy === "priority") label = labels.priorities[value] ?? labels.unknown;
  else if (groupBy === "assignee") label = labels.assignees[value] ?? labels.unknown;
  else if (groupBy === "project") label = labels.projects[value] ?? labels.unknown;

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
  labels,
  order = [],
}: GroupOfficeTaskNodesOptions): OfficeTaskGroup[] {
  const matchingById = new Map(matchingTasks.map((task) => [task.id, task]));
  const loadedById = new Map(loadedTasks.map((task) => [task.id, task]));
  const context = { groupBy, loadedById, labels };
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
