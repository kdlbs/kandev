"use client";

import { useCallback, useEffect, useMemo, useRef } from "react";
import { useAppStore } from "@/components/state-provider";
import type { Task } from "@/components/kanban-card";
import { mapSelectedRepositoryIds, type RepositorySearchLookup } from "@/lib/kanban/filters";
import { projectWorkflowTasks } from "@/lib/kanban/task-projections";
import {
  selectBoardDemandCandidates,
  selectMobileNavigatorWorkflows,
  selectWorkflowSwimlanes,
} from "@/lib/kanban/workflow-swimlanes";
import type { WorkflowSnapshotData, WorkflowsState } from "@/lib/state/slices/kanban/types";
import type { Repository, TaskPriority } from "@/lib/types/http";

export const EMPTY_HIDDEN_STEP_IDS: string[] = [];

type TaskProjectionCacheEntry = {
  snapshot: WorkflowSnapshotData | undefined;
  hiddenStepIds: string[] | undefined;
  repoFilter: Set<string>;
  searchQuery: string;
  vcsSearchTextByTaskId: Record<string, string> | undefined;
  matchesPluginTaskFilters: ((taskId: string) => boolean) | undefined;
  priorityFilterTokens: TaskPriority[];
  repositoriesById: RepositorySearchLookup | undefined;
  visibleTasks: Task[];
};

function useStableList<T>(items: T[], itemEqual: (previous: T, next: T) => boolean): T[] {
  const previousRef = useRef(items);
  const previous = previousRef.current;
  const isUnchanged =
    previous.length === items.length &&
    previous.every((previousItem, index) => itemEqual(previousItem, items[index]));
  if (!isUnchanged) previousRef.current = items;
  return isUnchanged ? previous : items;
}

export function useStableWorkflowList<T extends { id: string }>(workflows: T[]): T[] {
  return useStableList(workflows, Object.is);
}

function stringSetsEqual(previous: Set<string>, value: Set<string>): boolean {
  if (previous.size !== value.size) return false;
  for (const item of previous) {
    if (!value.has(item)) return false;
  }
  return true;
}

export function useStableStringSet(value: Set<string>): Set<string> {
  const previousRef = useRef(value);
  const previous = previousRef.current;
  const isUnchanged = stringSetsEqual(previous, value);
  if (!isUnchanged) previousRef.current = value;
  return isUnchanged ? previous : value;
}

function useStableWorkflowOptions(
  options: Array<{ id: string; name: string; taskCount: number | null }>,
): Array<{ id: string; name: string; taskCount: number | null }> {
  return useStableList(
    options,
    (previous, next) =>
      previous.id === next.id &&
      previous.name === next.name &&
      previous.taskCount === next.taskCount,
  );
}

function useOrderedWorkflowLists(
  workflowFilterIds: readonly string[],
  workflows: Parameters<typeof selectWorkflowSwimlanes>[1],
  snapshots: Record<string, unknown>,
) {
  const allOrderedWorkflows = useStableWorkflowList(
    useMemo(() => selectWorkflowSwimlanes([], workflows, snapshots, true), [workflows, snapshots]),
  );
  const orderedWorkflows = useStableWorkflowList(
    useMemo(
      () =>
        workflowFilterIds.length > 0
          ? selectWorkflowSwimlanes(workflowFilterIds, workflows, snapshots, true)
          : allOrderedWorkflows,
      [allOrderedWorkflows, workflowFilterIds, workflows, snapshots],
    ),
  );
  return { allOrderedWorkflows, orderedWorkflows };
}

function useWorkflowRepositoryLookups(
  workflows: WorkflowsState["items"],
  repositoriesByWorkspace: Record<string, Repository[]>,
): Record<string, RepositorySearchLookup | undefined> {
  return useMemo(() => {
    const byWorkspace = new Map(
      Object.entries(repositoriesByWorkspace).map(([workspaceId, repositories]) => [
        workspaceId,
        new Map(repositories.map((repository) => [repository.id, repository])),
      ]),
    );
    return Object.fromEntries(
      workflows.map((workflow) => [workflow.id, byWorkspace.get(workflow.workspaceId)]),
    );
  }, [workflows, repositoriesByWorkspace]);
}

type TaskProjectionCacheOptions = {
  snapshots: Record<string, WorkflowSnapshotData>;
  repositoryLookups: Record<string, RepositorySearchLookup | undefined>;
  hiddenWorkflowStepIds: Record<string, string[] | undefined>;
  repoFilter: Set<string>;
  searchQuery: string;
  vcsSearchTextByTaskId: Record<string, string> | undefined;
  matchesPluginTaskFilters?: (taskId: string) => boolean;
  priorityFilterTokens: TaskPriority[];
};

function useTaskProjectionCache({
  snapshots,
  repositoryLookups,
  hiddenWorkflowStepIds,
  repoFilter,
  searchQuery,
  vcsSearchTextByTaskId,
  matchesPluginTaskFilters,
  priorityFilterTokens,
}: TaskProjectionCacheOptions): (workflowId: string) => Task[] {
  const projectionCacheRef = useRef(new Map<string, TaskProjectionCacheEntry>());
  useEffect(() => {
    for (const workflowId of projectionCacheRef.current.keys()) {
      if (!(workflowId in snapshots)) projectionCacheRef.current.delete(workflowId);
    }
  }, [snapshots]);
  return useCallback(
    (workflowId: string) => {
      const snapshot = snapshots[workflowId];
      const hiddenStepIds = hiddenWorkflowStepIds[workflowId];
      const repositoriesById = repositoryLookups[workflowId];
      const cached = projectionCacheRef.current.get(workflowId);
      if (
        cached &&
        cached.snapshot === snapshot &&
        cached.repositoriesById === repositoriesById &&
        cached.hiddenStepIds === hiddenStepIds &&
        cached.repoFilter === repoFilter &&
        cached.searchQuery === searchQuery &&
        cached.vcsSearchTextByTaskId === vcsSearchTextByTaskId &&
        cached.matchesPluginTaskFilters === matchesPluginTaskFilters &&
        cached.priorityFilterTokens === priorityFilterTokens
      ) {
        return cached.visibleTasks;
      }
      const visibleTasks = projectWorkflowTasks(snapshots, workflowId, repoFilter, {
        searchQuery,
        repositoriesById,
        vcsSearchTextByTaskId,
        matchesPluginTaskFilters,
        hiddenStepIds: hiddenStepIds?.length ? new Set(hiddenStepIds) : undefined,
        priorityFilterTokens,
      }).visibleTasks;
      projectionCacheRef.current.set(workflowId, {
        snapshot,
        hiddenStepIds,
        repoFilter,
        searchQuery,
        repositoriesById,
        vcsSearchTextByTaskId,
        matchesPluginTaskFilters,
        priorityFilterTokens,
        visibleTasks,
      });
      return visibleTasks;
    },
    [
      hiddenWorkflowStepIds,
      matchesPluginTaskFilters,
      priorityFilterTokens,
      repoFilter,
      repositoryLookups,
      searchQuery,
      vcsSearchTextByTaskId,
      snapshots,
    ],
  );
}

function useBoardCandidates(
  options: Parameters<typeof selectBoardDemandCandidates>[1] & {
    workflows: Parameters<typeof selectBoardDemandCandidates>[0];
  },
) {
  const {
    workflows,
    workflowFilterIds,
    workspaceId,
    coverage,
    snapshots,
    hiddenStepIds,
    autoHideIds,
  } = options;
  return useMemo(
    () =>
      selectBoardDemandCandidates(workflows, {
        workflowFilterIds,
        workspaceId,
        coverage,
        snapshots,
        hiddenStepIds,
        autoHideIds,
      }),
    [workflows, workflowFilterIds, workspaceId, coverage, snapshots, hiddenStepIds, autoHideIds],
  );
}

function useHiddenStepDemand(
  hiddenWorkflowStepIds: Record<string, string[]>,
  snapshots: Record<string, WorkflowSnapshotData>,
  workflowIdsWithAutoHideEmptySteps: string[],
) {
  return useCallback(
    (workflowId: string) => {
      const hidden = hiddenWorkflowStepIds[workflowId];
      if (workflowIdsWithAutoHideEmptySteps.includes(workflowId)) return true;
      if (!hidden?.length) return false;
      const liveStepIds = new Set((snapshots[workflowId]?.steps ?? []).map((step) => step.id));
      return hidden.some((id) => liveStepIds.has(id));
    },
    [hiddenWorkflowStepIds, snapshots, workflowIdsWithAutoHideEmptySteps],
  );
}

function useWorkspaceWorkflows(
  workflows: WorkflowsState["items"],
  activeWorkspaceId: string | null,
) {
  return useMemo(
    () =>
      activeWorkspaceId
        ? workflows.filter((workflow) => workflow.workspaceId === activeWorkspaceId)
        : workflows,
    [activeWorkspaceId, workflows],
  );
}

function useSwimlaneDisplayPrefs() {
  const hiddenWorkflowStepIds = useAppStore((state) => state.userSettings.hiddenWorkflowStepIds);
  const workflowIdsWithAutoHideEmptySteps = useAppStore(
    (state) => state.userSettings.workflowIdsWithAutoHideEmptySteps,
  );
  const priorityFilterTokens = useAppStore(
    (state) => state.userSettings.kanbanPriorityFilterTokens,
  );
  return { hiddenWorkflowStepIds, workflowIdsWithAutoHideEmptySteps, priorityFilterTokens };
}

function useRepoFilter(
  repositoriesByWorkspace: Record<string, Repository[]>,
  selectedRepositoryIds: string[],
  activeWorkspaceId: string | null,
) {
  const repositories = useMemo(
    () => Object.values(repositoriesByWorkspace).flat() as Repository[],
    [repositoriesByWorkspace],
  );
  const loaded = useAppStore((state) =>
    activeWorkspaceId
      ? (state.repositories.loadedByWorkspaceId[activeWorkspaceId] ?? false)
      : false,
  );
  return useMemo(
    () => mapSelectedRepositoryIds(repositories, selectedRepositoryIds, loaded),
    [repositories, selectedRepositoryIds, loaded],
  );
}

export function useSwimlaneRenderData(
  workflowFilterIds: readonly string[],
  selectedRepositoryIds: string[],
  searchQuery: string,
  matchesPluginTaskFilters?: (taskId: string) => boolean,
  vcsSearchTextByTaskId?: Record<string, string>,
) {
  const snapshots = useAppStore((state) => state.kanbanMulti.snapshots);
  const isLoading = useAppStore((state) => state.kanbanMulti.isLoading);
  const workflows = useAppStore((state) => state.workflows.items);
  const activeWorkspaceId = useAppStore((state) => state.workspaces.activeId);
  const workflowCoverage = useAppStore((state) => state.workflows.taskWorkflowCoverage);
  const repositoriesByWorkspace = useAppStore((state) => state.repositories.itemsByWorkspaceId);
  const { hiddenWorkflowStepIds, workflowIdsWithAutoHideEmptySteps, priorityFilterTokens } =
    useSwimlaneDisplayPrefs();

  const repoFilter = useRepoFilter(
    repositoriesByWorkspace,
    selectedRepositoryIds,
    activeWorkspaceId,
  );
  const workspaceWorkflows = useWorkspaceWorkflows(workflows, activeWorkspaceId);
  const boardCandidates = useBoardCandidates({
    workflows: workspaceWorkflows,
    workflowFilterIds,
    workspaceId: activeWorkspaceId,
    coverage: workflowCoverage,
    snapshots,
    hiddenStepIds: hiddenWorkflowStepIds,
    autoHideIds: workflowIdsWithAutoHideEmptySteps,
  });
  const { orderedWorkflows } = useOrderedWorkflowLists(
    workflowFilterIds,
    boardCandidates,
    snapshots,
  );
  const repositoryLookups = useWorkflowRepositoryLookups(workflows, repositoriesByWorkspace);
  const getFilteredTasks = useTaskProjectionCache({
    snapshots,
    repositoryLookups,
    hiddenWorkflowStepIds,
    repoFilter,
    searchQuery,
    vcsSearchTextByTaskId,
    matchesPluginTaskFilters,
    priorityFilterTokens,
  });

  const hasLiveHiddenSteps = useHiddenStepDemand(
    hiddenWorkflowStepIds,
    snapshots,
    workflowIdsWithAutoHideEmptySteps,
  );

  const workflowOptions = useStableWorkflowOptions(
    useMemo(() => {
      const offered =
        workflowFilterIds.length > 1
          ? workspaceWorkflows.filter((workflow) => workflowFilterIds.includes(workflow.id))
          : workspaceWorkflows;
      const candidates =
        workflowFilterIds.length > 0
          ? offered
          : workspaceWorkflows.filter((workflow) => !workflow.hidden);
      return selectMobileNavigatorWorkflows(
        candidates,
        offered,
        getFilteredTasks,
        hasLiveHiddenSteps,
        (workflowId) =>
          !snapshots[workflowId] &&
          workflowCoverage?.workspace_id === activeWorkspaceId &&
          workflowCoverage.workflow_ids.includes(workflowId),
      ).map(({ workflow, tasks }) => ({
        id: workflow.id,
        name: workflow.name,
        taskCount: snapshots[workflow.id] ? tasks.length : null,
      }));
    }, [
      activeWorkspaceId,
      getFilteredTasks,
      hasLiveHiddenSteps,
      snapshots,
      workflowCoverage,
      workflowFilterIds,
      workspaceWorkflows,
    ]),
  );

  return {
    snapshots,
    isLoading,
    orderedWorkflows,
    workflowOptions,
    getFilteredTasks,
    hasLiveHiddenSteps,
    repoFilter,
  };
}

export function useWorkflowSwimlaneData(
  workflowId: string,
  repoFilter: Set<string>,
  searchQuery: string,
  matchesPluginTaskFilters?: (taskId: string) => boolean,
  vcsSearchTextByTaskId?: Record<string, string>,
): {
  snapshot: WorkflowSnapshotData | undefined;
  tasks: Task[];
  occupancyTasks: Task[];
  hiddenStepIds: string[];
  hiddenSet: Set<string>;
  autoHideEmpty: boolean;
} {
  const snapshot = useAppStore((state) => state.kanbanMulti.snapshots[workflowId]);
  const workflows = useAppStore((state) => state.workflows.items);
  const repositoriesByWorkspace = useAppStore((state) => state.repositories.itemsByWorkspaceId);
  const repositoryLookups = useWorkflowRepositoryLookups(workflows, repositoriesByWorkspace);
  const repositoriesById = repositoryLookups[workflowId];
  const hiddenStepIds = useAppStore(
    (state) => state.userSettings.hiddenWorkflowStepIds[workflowId] ?? EMPTY_HIDDEN_STEP_IDS,
  );
  const autoHideEmpty = useAppStore((state) =>
    state.userSettings.workflowIdsWithAutoHideEmptySteps.includes(workflowId),
  );
  const priorityFilterTokens = useAppStore(
    (state) => state.userSettings.kanbanPriorityFilterTokens,
  );
  const derivedHiddenSet = useMemo(() => {
    if (!snapshot || hiddenStepIds.length === 0) return new Set<string>();
    const liveStepIds = new Set(snapshot.steps.map((step) => step.id));
    return new Set(hiddenStepIds.filter((id) => liveStepIds.has(id)));
  }, [hiddenStepIds, snapshot]);
  const hiddenSet = useStableStringSet(derivedHiddenSet);
  const projection = useMemo(() => {
    if (!snapshot) return { visibleTasks: [], occupancyTasks: [] };
    return projectWorkflowTasks({ [workflowId]: snapshot }, workflowId, repoFilter, {
      searchQuery,
      repositoriesById,
      vcsSearchTextByTaskId,
      matchesPluginTaskFilters,
      hiddenStepIds: hiddenSet,
      priorityFilterTokens,
    });
  }, [
    hiddenSet,
    matchesPluginTaskFilters,
    priorityFilterTokens,
    repoFilter,
    repositoriesById,
    searchQuery,
    vcsSearchTextByTaskId,
    snapshot,
    workflowId,
  ]);

  return {
    snapshot,
    tasks: projection.visibleTasks,
    occupancyTasks: projection.occupancyTasks,
    hiddenStepIds,
    hiddenSet,
    autoHideEmpty,
  };
}
