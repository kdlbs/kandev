"use client";

import { useCallback, useMemo, useState } from "react";
import { Button } from "@kandev/ui/button";
import { useAppStore } from "@/components/state-provider";
import {
  selectOfficeAgentProfiles,
  selectOfficeProjects,
} from "@/lib/state/slices/office/selectors";
import { useOfficeRefetch } from "@/hooks/use-office-refetch";
import type { OfficeTask, OfficeTaskStatus } from "@/lib/state/slices/office/types";
import { NewTaskDialog } from "../components/new-task-dialog";
import { TasksToolbar } from "./tasks-toolbar";
import { TasksContent } from "./tasks-content";
import { useServerSearch } from "./use-server-search";
import { usePaginatedTasks } from "./use-paginated-tasks";
import { useTranslation } from "react-i18next";
import { groupOfficeTaskNodes, type OfficeTaskGroup } from "./task-grouping";
import {
  defaultsForGroup,
  defaultsFromFilters,
  makeGroupLabels,
  NewTaskDefaults,
  persistFilters,
  sortOrderForGroup,
  useCollapsedTaskGroups,
  useRehydratePersistedFilters,
  useShowSystemPref,
  useTaskListRows,
  useTaskTreeExpansion,
} from "./task-list-model";
import { OFFICE_TASK_CREATION_STATUSES } from "../components/new-task-draft";
import { filterOfficeTasks } from "./use-tasks-tree";

function useTaskListStoreState() {
  const workspaceId = useAppStore((state) => state.workspaces.activeId);
  const tasks = useAppStore((state) => state.office.tasks.items);
  const filters = useAppStore((state) => state.office.tasks.filters);
  const viewMode = useAppStore((state) => state.office.tasks.viewMode);
  const sortField = useAppStore((state) => state.office.tasks.sortField);
  const sortDir = useAppStore((state) => state.office.tasks.sortDir);
  const groupBy = useAppStore((state) => state.office.tasks.groupBy);
  const nestingEnabled = useAppStore((state) => state.office.tasks.nestingEnabled);
  const isLoading = useAppStore((state) => state.office.tasks.isLoading);
  const agents = useAppStore(selectOfficeAgentProfiles);
  const projects = useAppStore(selectOfficeProjects);
  const meta = useAppStore((state) => state.office.meta);
  return {
    workspaceId,
    tasks,
    filters,
    viewMode,
    sortField,
    sortDir,
    groupBy,
    nestingEnabled,
    isLoading,
    agents,
    projects,
    meta,
    setTaskFilters: useAppStore((state) => state.setTaskFilters),
    setTaskViewMode: useAppStore((state) => state.setTaskViewMode),
    setTaskSortField: useAppStore((state) => state.setTaskSortField),
    setTaskSortDir: useAppStore((state) => state.setTaskSortDir),
    setTaskGroupBy: useAppStore((state) => state.setTaskGroupBy),
    toggleNesting: useAppStore((state) => state.toggleNesting),
  };
}

type TaskListStoreState = ReturnType<typeof useTaskListStoreState>;

function useTaskListRuntime(
  workspaceId: string | null,
  showSystem: boolean,
  agents: TaskListStoreState["agents"],
) {
  const { collapsedIds, handleToggleExpand } = useTaskTreeExpansion();
  const { collapsedGroupKeys, toggleGroup } = useCollapsedTaskGroups(workspaceId);
  const [newTaskOpen, setNewTaskOpen] = useState(false);
  const [newTaskDefaults, setNewTaskDefaults] = useState<NewTaskDefaults>({});
  const { searchResults, triggerSearch, patchSearchResult } = useServerSearch(workspaceId);
  const { loadMore, hasMore, isLoadingMore, refetch } = usePaginatedTasks(workspaceId, showSystem);
  const agentMap = useMemo(() => new Map(agents.map((agent) => [agent.id, agent.name])), [agents]);

  useRehydratePersistedFilters(workspaceId);
  useOfficeRefetch("tasks", refetch);

  return {
    collapsedIds,
    handleToggleExpand,
    collapsedGroupKeys,
    toggleGroup,
    newTaskOpen,
    setNewTaskOpen,
    newTaskDefaults,
    setNewTaskDefaults,
    searchResults,
    triggerSearch,
    patchSearchResult,
    loadMore,
    hasMore,
    isLoadingMore,
    agentMap,
  };
}

type TaskListRuntime = ReturnType<typeof useTaskListRuntime>;

function useTaskListActions(state: TaskListStoreState, runtime: TaskListRuntime) {
  const handleFilterChange = useCallback(
    (patch: Record<string, unknown>) => {
      state.setTaskFilters(patch);
      persistFilters(state.workspaceId, { ...state.filters, ...patch });
    },
    [state.setTaskFilters, state.filters, state.workspaceId],
  );
  const handleSearchChange = useCallback(
    (search: string) => {
      state.setTaskFilters({ search });
      runtime.triggerSearch(search);
    },
    [state.setTaskFilters, runtime.triggerSearch],
  );
  const searchResultFilters = useMemo(() => ({ ...state.filters, search: "" }), [state.filters]);
  const handleSearchResultPatch = useCallback(
    (taskId: string, patch: Partial<OfficeTask>) => {
      runtime.patchSearchResult(
        taskId,
        patch,
        (candidate) => filterOfficeTasks([candidate], searchResultFilters).length > 0,
      );
    },
    [runtime.patchSearchResult, searchResultFilters],
  );
  const openNewTask = useCallback(
    (defaults: NewTaskDefaults) => {
      runtime.setNewTaskDefaults(defaults);
      runtime.setNewTaskOpen(true);
    },
    [runtime.setNewTaskDefaults, runtime.setNewTaskOpen],
  );
  const handleAddTaskToGroup = useCallback(
    (group: OfficeTaskGroup) => {
      if (state.groupBy === "none") return;
      const loadedTasks = runtime.searchResults
        ? [...state.tasks, ...runtime.searchResults]
        : state.tasks;
      openNewTask(
        defaultsForGroup(group, state.groupBy, state.filters, loadedTasks, runtime.agentMap),
      );
    },
    [
      state.groupBy,
      state.filters,
      state.tasks,
      runtime.searchResults,
      runtime.agentMap,
      openNewTask,
    ],
  );
  const handleAddTaskForStatus = useCallback(
    (status: OfficeTaskStatus) => {
      if (
        !OFFICE_TASK_CREATION_STATUSES.includes(
          status as (typeof OFFICE_TASK_CREATION_STATUSES)[number],
        )
      )
        return;
      openNewTask({ ...defaultsFromFilters(state.filters), status });
    },
    [state.filters, openNewTask],
  );
  const handleNewTask = useCallback(
    () => openNewTask(defaultsFromFilters(state.filters)),
    [state.filters, openNewTask],
  );
  return {
    handleFilterChange,
    handleSearchChange,
    handleSearchResultPatch,
    handleAddTaskToGroup,
    handleAddTaskForStatus,
    handleNewTask,
  };
}

type TaskListActions = ReturnType<typeof useTaskListActions>;

function useTaskListViewModel(state: TaskListStoreState, runtime: TaskListRuntime) {
  const { t } = useTranslation();
  const rows = useTaskListRows({
    tasks: state.tasks,
    searchResults: runtime.searchResults,
    filters: state.filters,
    sortField: state.sortField,
    sortDir: state.sortDir,
    groupBy: state.groupBy,
    nestingEnabled: state.nestingEnabled,
    collapsedIds: runtime.collapsedIds,
  });
  const loadedTasks = runtime.searchResults
    ? [...state.tasks, ...runtime.searchResults]
    : state.tasks;
  const labels = useMemo(
    () => makeGroupLabels(t, state.meta, runtime.agentMap, state.projects),
    [t, state.meta, runtime.agentMap, state.projects],
  );
  const groups = useMemo(
    () =>
      state.groupBy === "none"
        ? []
        : groupOfficeTaskNodes({
            groupBy: state.groupBy,
            matchingTasks: rows.filteredTasks,
            visibleNodes: rows.flatNodes,
            loadedTasks,
            nestingEnabled: rows.treeNestingEnabled,
            labels,
            order: sortOrderForGroup(state.groupBy, state.meta),
          }),
    [
      state.groupBy,
      state.meta,
      rows.filteredTasks,
      rows.flatNodes,
      rows.treeNestingEnabled,
      loadedTasks,
      labels,
    ],
  );
  return { ...rows, groups };
}

type TaskListViewModel = ReturnType<typeof useTaskListViewModel>;

function TaskListBody({
  state,
  runtime,
  actions,
  view,
  showSystem,
  setShowSystem,
  peekTaskId,
  openTask,
}: {
  state: TaskListStoreState;
  runtime: TaskListRuntime;
  actions: TaskListActions;
  view: TaskListViewModel;
  showSystem: boolean;
  setShowSystem: (value: boolean) => void;
  peekTaskId: string | null;
  openTask: (taskId: string) => void;
}) {
  return (
    <>
      <TasksToolbar
        viewMode={state.viewMode}
        nestingEnabled={state.nestingEnabled}
        filters={state.filters}
        sortField={state.sortField}
        sortDir={state.sortDir}
        groupBy={state.groupBy}
        showSystem={showSystem}
        onViewModeChange={state.setTaskViewMode}
        onToggleNesting={state.toggleNesting}
        onFilterChange={actions.handleFilterChange}
        onSortFieldChange={state.setTaskSortField}
        onSortDirChange={state.setTaskSortDir}
        onGroupByChange={state.setTaskGroupBy}
        onSearchChange={actions.handleSearchChange}
        onShowSystemChange={setShowSystem}
        onNewIssue={actions.handleNewTask}
      />
      <TasksContent
        viewMode={state.viewMode}
        isLoading={state.isLoading}
        flatNodes={view.flatNodes}
        filteredTasks={view.filteredTasks}
        expandedIds={view.expandedIds}
        collapsedGroupKeys={runtime.collapsedGroupKeys}
        groups={view.groups}
        groupBy={state.groupBy}
        hasMore={runtime.hasMore && !runtime.searchResults}
        onToggleExpand={runtime.handleToggleExpand}
        onToggleGroup={runtime.toggleGroup}
        agentMap={runtime.agentMap}
        onTaskPatch={runtime.searchResults ? actions.handleSearchResultPatch : undefined}
        selectedTaskId={peekTaskId}
        onOpenTask={openTask}
        onAddTask={actions.handleAddTaskToGroup}
        onAddTaskForStatus={actions.handleAddTaskForStatus}
      />
      <LoadMoreButton
        visible={runtime.hasMore && !runtime.searchResults}
        loading={runtime.isLoadingMore}
        onClick={runtime.loadMore}
      />
      <NewTaskDialog
        open={runtime.newTaskOpen}
        onOpenChange={runtime.setNewTaskOpen}
        parentTaskId={runtime.newTaskDefaults.parentTaskId}
        defaultProjectId={runtime.newTaskDefaults.projectId}
        defaultAssigneeId={runtime.newTaskDefaults.assigneeId}
        defaultStatus={runtime.newTaskDefaults.status}
        defaultPriority={runtime.newTaskDefaults.priority}
      />
    </>
  );
}

export function TasksListContent({
  peekTaskId,
  openTask,
}: {
  peekTaskId: string | null;
  openTask: (taskId: string) => void;
}) {
  const state = useTaskListStoreState();
  const [showSystem, setShowSystem] = useShowSystemPref();
  const runtime = useTaskListRuntime(state.workspaceId, showSystem, state.agents);
  const actions = useTaskListActions(state, runtime);
  const view = useTaskListViewModel(state, runtime);
  return (
    <TaskListBody
      state={state}
      runtime={runtime}
      actions={actions}
      view={view}
      showSystem={showSystem}
      setShowSystem={setShowSystem}
      peekTaskId={peekTaskId}
      openTask={openTask}
    />
  );
}

function LoadMoreButton({
  visible,
  loading,
  onClick,
}: {
  visible: boolean;
  loading: boolean;
  onClick: () => void;
}) {
  const { t } = useTranslation();
  if (!visible) return null;
  return (
    <div className="flex justify-center pt-2">
      <Button
        variant="outline"
        size="sm"
        onClick={onClick}
        disabled={loading}
        className="cursor-pointer"
      >
        {loading ? t("common:loading") : t("office:loadMore")}
      </Button>
    </div>
  );
}
