import { useMemo } from "react";
import { useAppStore } from "@/components/state-provider";
import type {
  OfficeTask,
  OfficeTaskStatus,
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

function computeTaskLevels(sorted: OfficeTask[]): Map<string, number> {
  const byID = new Map(sorted.map((task) => [task.id, task]));
  const levels = new Map<string, number>();

  function levelFor(task: OfficeTask, seen: Set<string>): number {
    const cached = levels.get(task.id);
    if (cached !== undefined) return cached;
    if (!task.parentId || !byID.has(task.parentId) || seen.has(task.id)) {
      levels.set(task.id, 0);
      return 0;
    }
    seen.add(task.id);
    const parent = byID.get(task.parentId);
    const level = parent ? levelFor(parent, seen) + 1 : 0;
    seen.delete(task.id);
    levels.set(task.id, level);
    return level;
  }

  for (const task of sorted) {
    levelFor(task, new Set());
  }
  return levels;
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

export function buildTaskTree({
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
}): { orderedTasks: OfficeTask[]; flatNodes: FlatTaskNode[] } {
  const filtered = filterOfficeTasks(tasks, filters);
  const sortCtx: SortContext = {
    field: sortField,
    dir: sortDir,
    statusOrder,
    priorityOrder,
  };
  const sorted = filtered.sort((a, b) => compareIssues(a, b, sortCtx));

  if (!nestingEnabled) {
    return {
      orderedTasks: sorted,
      flatNodes: sorted.map((task) => ({ task, level: 0, hasChildren: false })),
    };
  }

  const sortedIds = new Set(sorted.map((task) => task.id));
  const levels = computeTaskLevels(sorted);
  const childrenMap = new Map<string | undefined, OfficeTask[]>();
  for (const task of sorted) {
    const key = task.parentId ?? "__root__";
    const list = childrenMap.get(key);
    if (list) {
      list.push(task);
    } else {
      childrenMap.set(key, [task]);
    }
  }

  const result: FlatTaskNode[] = [];
  function walk(parentId: string | undefined, level: number) {
    const key = parentId ?? "__root__";
    const children = childrenMap.get(key) ?? [];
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

  const renderedIds = new Set(result.map((n) => n.task.id));
  function appendOrphanSubtree(task: OfficeTask) {
    if (renderedIds.has(task.id)) return;
    const kids = childrenMap.get(task.id) ?? [];
    const hasChildren = kids.length > 0;
    result.push({ task, level: levels.get(task.id) ?? 0, hasChildren });
    renderedIds.add(task.id);
    if (hasChildren && expandedIds.has(task.id)) {
      for (const child of kids) appendOrphanSubtree(child);
    }
  }
  for (const task of sorted) {
    if (!renderedIds.has(task.id) && task.parentId && !sortedIds.has(task.parentId)) {
      appendOrphanSubtree(task);
    }
  }

  return { orderedTasks: sorted, flatNodes: result };
}

export function useTaskTree(opts: UseIssuesTreeOptions) {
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
    return buildTaskTree({
      tasks,
      filters,
      sortField,
      sortDir,
      nestingEnabled,
      expandedIds,
      statusOrder: STATUS_ORDER,
      priorityOrder: PRIORITY_ORDER,
    });
  }, [
    tasks,
    filters,
    sortField,
    sortDir,
    nestingEnabled,
    expandedIds,
    STATUS_ORDER,
    PRIORITY_ORDER,
  ]);
}
