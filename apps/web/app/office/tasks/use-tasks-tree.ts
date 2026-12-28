import { useMemo } from "react";
import { useAppStore } from "@/components/state-provider";
import type {
  OfficeTask,
  TaskFilterState,
  TaskGroupBy,
  TaskSortDir,
  TaskSortField,
} from "@/lib/state/slices/office/types";

const FALLBACK_STATUS_ORDER: Record<string, number> = {
  backlog: 0,
  todo: 1,
  in_progress: 2,
  in_review: 3,
  blocked: 4,
  done: 5,
  cancelled: 6,
};

const FALLBACK_PRIORITY_ORDER: Record<string, number> = {
  critical: 0,
  high: 1,
  medium: 2,
  low: 3,
  none: 4,
};

const NO_FILTERS: TaskFilterState = {
  statuses: [],
  priorities: [],
  assigneeIds: [],
  projectIds: [],
  search: "",
};

export const UNASSIGNED_GROUP_VALUE = "__unassigned__";
export const NO_PARENT_GROUP_VALUE = "__no_parent__";

export function filterOfficeTasks(tasks: OfficeTask[], filters: TaskFilterState): OfficeTask[] {
  return tasks.filter((task) => matchesFilters(task, filters));
}

function matchesFilters(task: OfficeTask, filters: TaskFilterState): boolean {
  return (
    matchesSearch(task, filters.search) &&
    matchesStatusAndPriority(task, filters) &&
    matchesAssigneeAndProject(task, filters)
  );
}

function matchesSearch(task: OfficeTask, search: string): boolean {
  return !search || task.title.toLowerCase().includes(search.toLowerCase());
}

function matchesStatusAndPriority(task: OfficeTask, filters: TaskFilterState): boolean {
  const statusMatches = filters.statuses.length === 0 || filters.statuses.includes(task.status);
  const priorityMatches =
    filters.priorities.length === 0 || filters.priorities.includes(task.priority);
  return statusMatches && priorityMatches;
}

function matchesAssigneeAndProject(task: OfficeTask, filters: TaskFilterState): boolean {
  return matchesAssignee(task, filters.assigneeIds) && matchesProject(task, filters.projectIds);
}

function matchesAssignee(task: OfficeTask, assigneeIds: string[]): boolean {
  if (assigneeIds.length === 0) return true;
  const assignedToSomeone = Boolean(task.assigneeAgentProfileId || task.assigneeUserId);
  const matchesUnassigned = assigneeIds.includes(UNASSIGNED_GROUP_VALUE) && !assignedToSomeone;
  const matchesAssignee = Boolean(
    (task.assigneeAgentProfileId && assigneeIds.includes(task.assigneeAgentProfileId)) ||
    (task.assigneeUserId && assigneeIds.includes(task.assigneeUserId)),
  );
  return matchesUnassigned || matchesAssignee;
}

function matchesProject(task: OfficeTask, projectIds: string[]): boolean {
  if (projectIds.length === 0) return true;
  const matchesNoProject = projectIds.includes(UNASSIGNED_GROUP_VALUE) && !task.projectId;
  const matchesProject = Boolean(task.projectId && projectIds.includes(task.projectId));
  return matchesNoProject || matchesProject;
}

type SortContext = {
  field: TaskSortField;
  dir: TaskSortDir;
  statusOrder: Record<string, number>;
  priorityOrder: Record<string, number>;
};

function compareIssues(a: OfficeTask, b: OfficeTask, ctx: SortContext): number {
  let cmp = 0;
  switch (ctx.field) {
    case "status":
      cmp = (ctx.statusOrder[a.status] ?? 99) - (ctx.statusOrder[b.status] ?? 99);
      break;
    case "priority":
      cmp = (ctx.priorityOrder[a.priority] ?? 4) - (ctx.priorityOrder[b.priority] ?? 4);
      break;
    case "title":
      cmp = a.title.localeCompare(b.title);
      break;
    case "created":
      cmp = a.createdAt.localeCompare(b.createdAt);
      break;
    case "updated":
    default:
      cmp = a.updatedAt.localeCompare(b.updatedAt);
      break;
  }
  return ctx.dir === "asc" ? cmp : -cmp;
}

export type FlatTaskNode = {
  task: OfficeTask;
  level: number;
  hasChildren: boolean;
};

export type UseIssuesTreeOptions = {
  tasks: OfficeTask[];
  filters: TaskFilterState;
  sortField: TaskSortField;
  sortDir: TaskSortDir;
  nestingEnabled: boolean;
  expandedIds: Set<string>;
};

type BuildTaskTreeOptions = UseIssuesTreeOptions & {
  statusOrder: Record<string, number>;
  priorityOrder: Record<string, number>;
};

export type TaskTree = {
  orderedTasks: OfficeTask[];
  flatNodes: FlatTaskNode[];
};

export function getExpandableTaskIds(tasks: OfficeTask[]): Set<string> {
  const ids = new Set(tasks.map((task) => task.id));
  const expandableIds = new Set<string>();
  for (const task of tasks) {
    if (task.parentId && ids.has(task.parentId)) {
      expandableIds.add(task.parentId);
    }
  }
  return expandableIds;
}

export function buildTaskTree({
  tasks,
  filters,
  sortField,
  sortDir,
  nestingEnabled,
  expandedIds,
  statusOrder,
  priorityOrder,
}: BuildTaskTreeOptions): TaskTree {
  const sorted = filterOfficeTasks(tasks, filters).sort((a, b) =>
    compareIssues(a, b, { field: sortField, dir: sortDir, statusOrder, priorityOrder }),
  );

  if (!nestingEnabled) {
    return {
      orderedTasks: sorted,
      flatNodes: sorted.map((task) => ({ task, level: 0, hasChildren: false })),
    };
  }

  const sortedIds = new Set(sorted.map((task) => task.id));
  const childrenMap = new Map<string | undefined, OfficeTask[]>();
  for (const task of sorted) {
    const key = task.parentId && sortedIds.has(task.parentId) ? task.parentId : undefined;
    const children = childrenMap.get(key);
    if (children) children.push(task);
    else childrenMap.set(key, [task]);
  }

  const flatNodes: FlatTaskNode[] = [];
  function walk(parentId: string | undefined, level: number) {
    for (const task of childrenMap.get(parentId) ?? []) {
      const hasChildren = (childrenMap.get(task.id)?.length ?? 0) > 0;
      flatNodes.push({ task, level, hasChildren });
      if (hasChildren && expandedIds.has(task.id)) walk(task.id, level + 1);
    }
  }
  walk(undefined, 0);

  return { orderedTasks: sorted, flatNodes };
}

export function buildTaskTreeNodes(options: BuildTaskTreeOptions): FlatTaskNode[] {
  return buildTaskTree(options).flatNodes;
}

export function taskGroupValue(task: OfficeTask, groupBy: Exclude<TaskGroupBy, "none">): string {
  switch (groupBy) {
    case "status":
      return task.status;
    case "priority":
      return task.priority;
    case "project":
      return task.projectId || UNASSIGNED_GROUP_VALUE;
    case "assignee":
      return task.assigneeAgentProfileId || task.assigneeUserId || UNASSIGNED_GROUP_VALUE;
    case "parent":
      return task.parentId || NO_PARENT_GROUP_VALUE;
  }
}

export function partitionTasks(tasks: OfficeTask[], groupBy: TaskGroupBy) {
  if (groupBy === "none") return new Map([["", tasks]]);
  const groups = new Map<string, OfficeTask[]>();
  for (const task of tasks) {
    const key = taskGroupValue(task, groupBy);
    const group = groups.get(key);
    if (group) group.push(task);
    else groups.set(key, [task]);
  }
  return groups;
}

function buildTaskTreesByGroup(
  options: BuildTaskTreeOptions,
  groupBy: Exclude<TaskGroupBy, "none">,
): TaskTree {
  const matchingTasks = filterOfficeTasks(options.tasks, options.filters);
  const orderedTasks: OfficeTask[] = [];
  const flatNodes: FlatTaskNode[] = [];

  for (const members of partitionTasks(matchingTasks, groupBy).values()) {
    const tree = buildTaskTree({ ...options, tasks: members, filters: NO_FILTERS });
    orderedTasks.push(...tree.orderedTasks);
    flatNodes.push(...tree.flatNodes);
  }

  return { orderedTasks, flatNodes };
}

export function useTaskTree(opts: UseIssuesTreeOptions, groupBy: TaskGroupBy = "none"): TaskTree {
  const { tasks, filters, sortField, sortDir, nestingEnabled, expandedIds } = opts;
  const meta = useAppStore((state) => state.office.meta);

  const statusOrder = useMemo(() => {
    if (!meta) return FALLBACK_STATUS_ORDER;
    return Object.fromEntries(meta.statuses.map((status) => [status.id, status.order]));
  }, [meta]);

  const priorityOrder = useMemo(() => {
    if (!meta) return FALLBACK_PRIORITY_ORDER;
    return Object.fromEntries(meta.priorities.map((priority) => [priority.id, priority.order]));
  }, [meta]);

  return useMemo(() => {
    const options = {
      tasks,
      filters,
      sortField,
      sortDir,
      nestingEnabled,
      expandedIds,
      statusOrder,
      priorityOrder,
    };
    return groupBy === "none" ? buildTaskTree(options) : buildTaskTreesByGroup(options, groupBy);
  }, [
    tasks,
    filters,
    sortField,
    sortDir,
    nestingEnabled,
    expandedIds,
    groupBy,
    statusOrder,
    priorityOrder,
  ]);
}
