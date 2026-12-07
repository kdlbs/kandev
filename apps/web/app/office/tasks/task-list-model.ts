"use client";

import { useCallback, useEffect, useMemo, useState, useSyncExternalStore } from "react";
import { useAppStore } from "@/components/state-provider";
import { useTranslation } from "react-i18next";
import type {
  OfficeMeta,
  OfficeTask,
  OfficeTaskPriority,
  OfficeTaskStatus,
  Project,
  TaskFilterState,
  TaskGroupBy,
  TaskSortDir,
  TaskSortField,
} from "@/lib/state/slices/office/types";
import { filterOfficeTasks, getExpandableTaskIds, useTaskTree } from "./use-tasks-tree";
import type { OfficeTaskGroup } from "./task-grouping";
import { OFFICE_TASK_CREATION_STATUSES } from "../components/new-task-draft";
import { PRIORITY_LABEL_KEYS, STATUS_LABEL_KEYS } from "../lib/label-keys";

const STORAGE_KEY_PREFIX = "kandev-tasks-filters-";
const SHOW_SYSTEM_STORAGE_KEY = "kandev-tasks-show-system";
const SHOW_SYSTEM_EVENT = "kandev:tasks-show-system";
const FALLBACK_STATUS_GROUP_ORDER: OfficeTaskStatus[] = [
  "backlog",
  "todo",
  "in_progress",
  "in_review",
  "blocked",
  "done",
  "cancelled",
];
const FALLBACK_PRIORITY_GROUP_ORDER: OfficeTaskPriority[] = [
  "critical",
  "high",
  "medium",
  "low",
  "none",
];
const EMPTY_GROUP_KEYS = new Set<string>();

function readShowSystemPref(): boolean {
  if (typeof window === "undefined") return false;
  try {
    return localStorage.getItem(SHOW_SYSTEM_STORAGE_KEY) === "true";
  } catch {
    return false;
  }
}

function subscribeShowSystem(callback: () => void): () => void {
  const onStorage = (event: StorageEvent) => {
    if (event.key === SHOW_SYSTEM_STORAGE_KEY) callback();
  };
  const onCustom = () => callback();
  window.addEventListener("storage", onStorage);
  window.addEventListener(SHOW_SYSTEM_EVENT, onCustom);
  return () => {
    window.removeEventListener("storage", onStorage);
    window.removeEventListener(SHOW_SYSTEM_EVENT, onCustom);
  };
}

export function useShowSystemPref(): [boolean, (next: boolean) => void] {
  const value = useSyncExternalStore(subscribeShowSystem, readShowSystemPref, () => false);
  const set = useCallback((next: boolean) => {
    if (typeof window === "undefined") return;
    try {
      localStorage.setItem(SHOW_SYSTEM_STORAGE_KEY, next ? "true" : "false");
    } catch {
      // ignore storage errors
    }
    window.dispatchEvent(new Event(SHOW_SYSTEM_EVENT));
  }, []);
  return [value, set];
}

function loadPersistedFilters(workspaceId: string | null) {
  if (!workspaceId || typeof window === "undefined") return {};
  try {
    const raw = localStorage.getItem(`${STORAGE_KEY_PREFIX}${workspaceId}`);
    return raw ? JSON.parse(raw) : {};
  } catch {
    return {};
  }
}

export function persistFilters(workspaceId: string | null, filters: Record<string, unknown>) {
  if (!workspaceId || typeof window === "undefined") return;
  try {
    localStorage.setItem(`${STORAGE_KEY_PREFIX}${workspaceId}`, JSON.stringify(filters));
  } catch {
    // ignore storage errors
  }
}

export function useRehydratePersistedFilters(workspaceId: string | null) {
  const setTaskFilters = useAppStore((state) => state.setTaskFilters);
  useEffect(() => {
    const persisted = loadPersistedFilters(workspaceId);
    if (Object.keys(persisted).length > 0) setTaskFilters(persisted);
  }, [workspaceId, setTaskFilters]);
}

function useExpandedTaskIds(
  tasks: OfficeTask[],
  collapsedIds: Set<string>,
  nestingEnabled: boolean,
) {
  return useMemo(() => {
    if (!nestingEnabled) return new Set<string>();
    const expandableIds = getExpandableTaskIds(tasks);
    for (const id of collapsedIds) expandableIds.delete(id);
    return expandableIds;
  }, [tasks, collapsedIds, nestingEnabled]);
}

export function useTaskTreeExpansion() {
  const [collapsedIds, setCollapsedIds] = useState<Set<string>>(new Set());
  const handleToggleExpand = useCallback((id: string) => {
    setCollapsedIds((previous) => {
      const next = new Set(previous);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });
  }, []);
  return { collapsedIds, handleToggleExpand };
}

export function useTaskListRows({
  tasks,
  searchResults,
  filters,
  sortField,
  sortDir,
  groupBy,
  nestingEnabled,
  collapsedIds,
}: {
  tasks: OfficeTask[];
  searchResults: OfficeTask[] | null;
  filters: TaskFilterState;
  sortField: TaskSortField;
  sortDir: TaskSortDir;
  groupBy: TaskGroupBy;
  nestingEnabled: boolean;
  collapsedIds: Set<string>;
}) {
  const activeIssues = searchResults ?? tasks;
  const treeFilters = searchResults ? { ...filters, search: "" } : filters;
  const matchingTasks = filterOfficeTasks(activeIssues, treeFilters);
  const treeNestingEnabled = nestingEnabled && groupBy !== "parent";
  const expandedIds = useExpandedTaskIds(matchingTasks, collapsedIds, treeNestingEnabled);
  const { orderedTasks, flatNodes } = useTaskTree({
    tasks: activeIssues,
    filters: treeFilters,
    sortField,
    sortDir,
    nestingEnabled: treeNestingEnabled,
    expandedIds,
  });
  return { expandedIds, filteredTasks: orderedTasks, flatNodes, treeNestingEnabled };
}

export function useCollapsedTaskGroups(workspaceId: string | null) {
  const [collapsedByWorkspace, setCollapsedByWorkspace] = useState<Record<string, Set<string>>>({});
  const workspaceKey = workspaceId ?? "none";
  const collapsedGroupKeys = collapsedByWorkspace[workspaceKey] ?? EMPTY_GROUP_KEYS;
  const toggleGroup = useCallback(
    (groupKey: string) => {
      setCollapsedByWorkspace((previous) => {
        const nextForWorkspace = new Set(previous[workspaceKey] ?? []);
        if (nextForWorkspace.has(groupKey)) nextForWorkspace.delete(groupKey);
        else nextForWorkspace.add(groupKey);
        return { ...previous, [workspaceKey]: nextForWorkspace };
      });
    },
    [workspaceKey],
  );
  return { collapsedGroupKeys, toggleGroup };
}

export type NewTaskDefaults = {
  parentTaskId?: string;
  projectId?: string;
  assigneeId?: string;
  status?: OfficeTaskStatus;
  priority?: Exclude<OfficeTaskPriority, "none">;
};

export function makeGroupLabels(
  translate: ReturnType<typeof useTranslation>["t"],
  meta: OfficeMeta | null,
  agentMap: Map<string, string>,
  projects: Project[],
) {
  const statuses = Object.fromEntries(
    Object.entries(STATUS_LABEL_KEYS).map(([id, key]) => [id, translate(key)]),
  );
  const priorities = Object.fromEntries(
    Object.entries(PRIORITY_LABEL_KEYS).map(([id, key]) => [id, translate(key)]),
  );
  for (const status of meta?.statuses ?? []) statuses[status.id] = status.label;
  for (const priority of meta?.priorities ?? []) priorities[priority.id] = priority.label;
  return {
    unassigned: translate("office:unassigned"),
    noParent: translate("task:noParent"),
    parentUnavailable: translate("office:parentUnavailable"),
    statuses,
    priorities,
    assignees: Object.fromEntries(agentMap),
    projects: Object.fromEntries(projects.map((project) => [project.id, project.name])),
  };
}

export function sortOrderForGroup(groupBy: TaskGroupBy, meta: OfficeMeta | null) {
  if (groupBy === "status") {
    return meta
      ? meta.statuses
          .slice()
          .sort((a, b) => a.order - b.order)
          .map((status) => status.id)
      : FALLBACK_STATUS_GROUP_ORDER;
  }
  if (groupBy === "priority") {
    return meta
      ? meta.priorities
          .slice()
          .sort((a, b) => a.order - b.order)
          .map((priority) => priority.id)
      : FALLBACK_PRIORITY_GROUP_ORDER;
  }
  return [];
}

export function defaultsFromFilters(filters: TaskFilterState): NewTaskDefaults {
  return {
    projectId:
      filters.projectIds.length === 1 && filters.projectIds[0] !== "__unassigned__"
        ? filters.projectIds[0]
        : undefined,
    assigneeId:
      filters.assigneeIds.length === 1 && filters.assigneeIds[0] !== "__unassigned__"
        ? filters.assigneeIds[0]
        : undefined,
  };
}

export function defaultsForGroup(
  group: OfficeTaskGroup,
  groupBy: Exclude<TaskGroupBy, "none">,
  filters: TaskFilterState,
  loadedTasks: OfficeTask[],
  agentMap: Map<string, string>,
): NewTaskDefaults {
  const defaults = defaultsFromFilters(filters);
  switch (groupBy) {
    case "status":
      if (
        OFFICE_TASK_CREATION_STATUSES.includes(
          group.value as (typeof OFFICE_TASK_CREATION_STATUSES)[number],
        )
      ) {
        defaults.status = group.value as OfficeTaskStatus;
      }
      break;
    case "priority":
      if (group.value !== "none") {
        defaults.priority = group.value as Exclude<OfficeTaskPriority, "none">;
      }
      break;
    case "assignee":
      if (agentMap.has(group.value)) defaults.assigneeId = group.value;
      break;
    case "project":
      if (group.value !== "__unassigned__") defaults.projectId = group.value;
      break;
    case "parent":
      applyParentGroupDefaults(defaults, group.value, loadedTasks);
      break;
  }
  return defaults;
}

function applyParentGroupDefaults(
  defaults: NewTaskDefaults,
  parentTaskId: string,
  loadedTasks: OfficeTask[],
): void {
  if (parentTaskId === "__parent_unavailable__" || parentTaskId === "__no_parent__") return;
  defaults.parentTaskId = parentTaskId;
  const parent = loadedTasks.find((task) => task.id === parentTaskId);
  defaults.projectId = parent?.projectId ?? defaults.projectId;
  defaults.assigneeId = parent?.assigneeAgentProfileId ?? defaults.assigneeId;
}
