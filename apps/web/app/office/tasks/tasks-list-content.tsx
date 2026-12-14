"use client";

import { useCallback, useMemo, useState } from "react";
import { Button } from "@kandev/ui/button";
import { useAppStore } from "@/components/state-provider";
import {
  selectOfficeAgentProfiles,
  selectOfficeProjects,
} from "@/lib/state/slices/office/selectors";
import { useOfficeRefetch } from "@/hooks/use-office-refetch";
import type { OfficeTaskStatus, TaskFilterState } from "@/lib/state/slices/office/types";
import { NewTaskDialog } from "../components/new-task-dialog";
import { TasksToolbar } from "./tasks-toolbar";
import { TasksContent } from "./tasks-content";
import { useServerSearch } from "./use-server-search";
import { usePaginatedTasks } from "./use-paginated-tasks";
import { useOfficeTaskFilters } from "./task-filter-settings";
import { useTranslation } from "react-i18next";
import { groupOfficeTaskNodes, type OfficeTaskGroup } from "./task-grouping";
import {
  defaultsForGroup,
  defaultsFromFilters,
  makeGroupLabels,
  sortOrderForGroup,
  useCollapsedTaskGroups,
  useShowSystemPref,
  useTaskListRows,
  useTaskTreeExpansion,
  type NewTaskDefaults,
} from "./task-list-model";
import { OFFICE_TASK_CREATION_STATUSES } from "../components/new-task-draft";

function useTaskListStoreState(workspaceId: string) {
  const tasks = useAppStore((state) => state.office.tasks.items);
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
    viewMode,
    sortField,
    sortDir,
    groupBy,
    nestingEnabled,
    isLoading,
    agents,
    projects,
    meta,
    setTaskViewMode: useAppStore((state) => state.setTaskViewMode),
    setTaskSortField: useAppStore((state) => state.setTaskSortField),
    setTaskSortDir: useAppStore((state) => state.setTaskSortDir),
    setTaskGroupBy: useAppStore((state) => state.setTaskGroupBy),
    toggleNesting: useAppStore((state) => state.toggleNesting),
  };
}

type TaskListStoreState = ReturnType<typeof useTaskListStoreState>;

function useTaskListRuntime(
  workspaceId: string,
  showSystem: boolean,
  filters: TaskFilterState,
  agents: TaskListStoreState["agents"],
) {
  const { collapsedIds, handleToggleExpand } = useTaskTreeExpansion();
  const { collapsedGroupKeys, toggleGroup } = useCollapsedTaskGroups(workspaceId);
  const [newTaskOpen, setNewTaskOpen] = useState(false);
  const [newTaskDefaults, setNewTaskDefaults] = useState<NewTaskDefaults>({});
  const { searchResults, triggerSearch, patchSearchResult } = useServerSearch(workspaceId);
  const { loadMore, hasMore, isLoadingMore, refetch } = usePaginatedTasks(
    workspaceId,
    showSystem,
    filters,
  );
  const agentMap = useMemo(() => new Map(agents.map((agent) => [agent.id, agent.name])), [agents]);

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

function useTaskListActions(
  state: TaskListStoreState,
  runtime: TaskListRuntime,
  filters: TaskFilterState,
  changeFilters: (patch: Partial<Omit<TaskFilterState, "search">>) => void,
  setSearch: (search: string) => void,
) {
  const handleFilterChange = useCallback(
    (patch: Partial<TaskFilterState>) => {
      const filterPatch = { ...patch };
      delete filterPatch.search;
      changeFilters(filterPatch);
    },
    [changeFilters],
  );
  const handleSearchChange = useCallback(
    (search: string) => {
      setSearch(search);
      runtime.triggerSearch(search);
    },
    [setSearch, runtime.triggerSearch],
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
        defaultsForGroup(
          group,
          state.groupBy,
          filters,
          loadedTasks.filter((task) => task.workspaceId === state.workspaceId),
          runtime.agentMap,
        ),
      );
    },
    [
      state.groupBy,
      state.workspaceId,
      state.tasks,
      runtime.searchResults,
      runtime.agentMap,
      openNewTask,
      filters,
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
      openNewTask({ ...defaultsFromFilters(filters), status });
    },
    [filters, openNewTask],
  );
  const handleNewTask = useCallback(
    () => openNewTask(defaultsFromFilters(filters)),
    [filters, openNewTask],
  );
  return {
    handleFilterChange,
    handleSearchChange,
    handleAddTaskToGroup,
    handleAddTaskForStatus,
    handleNewTask,
  };
}

type TaskListActions = ReturnType<typeof useTaskListActions>;

function useTaskListViewModel(
  state: TaskListStoreState,
  runtime: TaskListRuntime,
  filters: TaskFilterState,
) {
  const { t } = useTranslation();
  const rows = useTaskListRows({
    workspaceId: state.workspaceId,
    tasks: state.tasks,
    searchResults: runtime.searchResults,
    filters,
    sortField: state.sortField,
    sortDir: state.sortDir,
    groupBy: state.viewMode === "list" ? state.groupBy : "none",
    nestingEnabled: state.nestingEnabled,
    collapsedIds: runtime.collapsedIds,
  });
  const loadedTasks = runtime.searchResults
    ? [...state.tasks, ...runtime.searchResults]
    : state.tasks;
  const workspaceTasks = loadedTasks.filter((task) => task.workspaceId === state.workspaceId);
  const labels = useMemo(
    () => makeGroupLabels(t, state.meta, runtime.agentMap, state.projects),
    [t, state.meta, runtime.agentMap, state.projects],
  );
  const groups = useMemo(
    () =>
      state.viewMode !== "list" || state.groupBy === "none"
        ? []
        : groupOfficeTaskNodes({
            groupBy: state.groupBy,
            matchingTasks: rows.filteredTasks,
            visibleNodes: rows.flatNodes,
            loadedTasks: workspaceTasks,
            labels,
            order: sortOrderForGroup(state.groupBy, state.meta),
          }),
    [
      state.groupBy,
      state.viewMode,
      state.meta,
      rows.filteredTasks,
      rows.flatNodes,
      workspaceTasks,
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
  filters,
  showSystem,
  setShowSystem,
  peekTaskId,
  openTask,
}: {
  state: TaskListStoreState;
  runtime: TaskListRuntime;
  actions: TaskListActions;
  view: TaskListViewModel;
  filters: TaskFilterState;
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
        filters={filters}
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
        filters={filters}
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
        onTaskPatch={runtime.searchResults ? runtime.patchSearchResult : undefined}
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
  workspaceId,
  peekTaskId,
  openTask,
}: {
  workspaceId: string;
  peekTaskId: string | null;
  openTask: (taskId: string) => void;
}) {
  const state = useTaskListStoreState(workspaceId);
  const { filters: savedFilters, changeFilters } = useOfficeTaskFilters(workspaceId);
  const [search, setSearch] = useState("");
  const filters = useMemo(() => ({ ...savedFilters, search }), [savedFilters, search]);
  const [showSystem, setShowSystem] = useShowSystemPref();
  const runtime = useTaskListRuntime(workspaceId, showSystem, filters, state.agents);
  const actions = useTaskListActions(state, runtime, filters, changeFilters, setSearch);
  const view = useTaskListViewModel(state, runtime, filters);
  return (
    <TaskListBody
      state={state}
      runtime={runtime}
      actions={actions}
      view={view}
      filters={filters}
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
