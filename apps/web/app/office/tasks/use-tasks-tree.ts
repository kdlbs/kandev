import { useMemo } from "react";
import { useAppStore } from "@/components/state-provider";
import type {
  OfficeTask,
  OfficeTaskStatus,
  TaskGroupBy,
  TaskSortField,
  TaskSortDir,
  TaskFilterState,
} from "@/lib/state/slices/office/types";

const FALLBACK_STATUS_ORDER: Record<OfficeTaskStatus, number> = {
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
  const matchesUnassigned = assigneeIds.includes("__unassigned__") && !assignedToSomeone;
  const matchesAssignee = Boolean(
    (task.assigneeAgentProfileId && assigneeIds.includes(task.assigneeAgentProfileId)) ||
    (task.assigneeUserId && assigneeIds.includes(task.assigneeUserId)),
  );
  return matchesUnassigned || matchesAssignee;
}

function matchesProject(task: OfficeTask, projectIds: string[]): boolean {
  if (projectIds.length === 0) return true;
  const matchesNoProject = projectIds.includes("__unassigned__") && !task.projectId;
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

export function buildTaskTreeNodes({
  tasks,
  filters,
  sortField,
  sortDir,
  nestingEnabled,
  expandedIds,
  statusOrder,
  priorityOrder,
}: UseIssuesTreeOptions & {
  statusOrder: Record<string, number>;
  priorityOrder: Record<string, number>;
}): FlatTaskNode[] {
  const filtered = filterOfficeTasks(tasks, filters);
  const sortCtx: SortContext = {
    field: sortField,
    dir: sortDir,
    statusOrder,
    priorityOrder,
  };
  const sorted = [...filtered].sort((a, b) => compareIssues(a, b, sortCtx));

  if (!nestingEnabled) {
    return sorted.map((task) => ({ task, level: 0, hasChildren: false }));
  }

  const sortedIds = new Set(sorted.map((task) => task.id));
  const childrenMap = new Map<string | undefined, OfficeTask[]>();
  for (const task of sorted) {
    const key = task.parentId && sortedIds.has(task.parentId) ? task.parentId : undefined;
    const list = childrenMap.get(key);
    if (list) {
      list.push(task);
    } else {
      childrenMap.set(key, [task]);
    }
  }

  const result: FlatTaskNode[] = [];
  function walk(parentId: string | undefined, level: number) {
    const children = childrenMap.get(parentId) ?? [];
    for (const task of children) {
      const kids = childrenMap.get(task.id) ?? [];
      const hasChildren = kids.length > 0;
      result.push({ task, level, hasChildren });
      if (hasChildren && expandedIds.has(task.id)) {
        walk(task.id, level + 1);
      }
    }
  }
  walk(undefined, 0);

  return result;
}

const groupFields = {
  status: "status",
  priority: "priority",
  project: "projectId",
  assignee: "assigneeAgentProfileId",
  parent: "parentId",
} as const;

export function partitionTasks(tasks: OfficeTask[], groupBy: TaskGroupBy) {
  if (groupBy === "none") return new Map([["", tasks]]);
  const groups = new Map<string, OfficeTask[]>();
  for (const task of tasks) {
    const key = task[groupFields[groupBy]] ?? "";
    const group = groups.get(key);
    if (group) group.push(task);
    else groups.set(key, [task]);
  }
  return groups;
}

export function useIssuesTree(opts: UseIssuesTreeOptions, groupBy: TaskGroupBy) {
  const { tasks, filters, sortField, sortDir, nestingEnabled, expandedIds } = opts;
  const meta = useAppStore((s) => s.office.meta);

  const STATUS_ORDER = useMemo(() => {
    if (!meta) return FALLBACK_STATUS_ORDER;
    const map: Record<string, number> = {};
    for (const s of meta.statuses) map[s.id] = s.order;
    return map;
  }, [meta]);

  const PRIORITY_ORDER = useMemo(() => {
    if (!meta) return FALLBACK_PRIORITY_ORDER;
    const map: Record<string, number> = {};
    for (const p of meta.priorities) map[p.id] = p.order;
    return map;
  }, [meta]);

  return useMemo(() => {
    const groups = Array.from(partitionTasks(tasks, groupBy), ([key, members]) => ({
      key,
      nodes: buildTaskTreeNodes({
        tasks: members,
        filters,
        sortField,
        sortDir,
        nestingEnabled,
        expandedIds,
        statusOrder: STATUS_ORDER,
        priorityOrder: PRIORITY_ORDER,
      }),
    })).filter((group) => group.nodes.length);
    if (groupBy === "status" || groupBy === "priority") {
      const order: Partial<Record<string, number>> =
        groupBy === "status" ? STATUS_ORDER : PRIORITY_ORDER;
      groups.sort(
        (a, b) =>
          (order[a.key] ?? Number.MAX_SAFE_INTEGER) - (order[b.key] ?? Number.MAX_SAFE_INTEGER),
      );
    }
    return groups;
  }, [
    tasks,
    filters,
    sortField,
    sortDir,
    nestingEnabled,
    expandedIds,
    groupBy,
    STATUS_ORDER,
    PRIORITY_ORDER,
  ]);
}
