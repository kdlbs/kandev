"use client";

import { useState, useCallback, useMemo, useEffect, useRef } from "react";
import { useRouter, useSearchParams } from "@/lib/routing/client-router";
import type { PaginationState } from "@tanstack/react-table";
import { deleteTask, unarchiveTask, updateUserSettings } from "@/lib/api";
import type { DeleteTaskParams } from "@/lib/api/domains/kanban-api";
import type { Task, Workspace, Repository } from "@/lib/types/http";
import { useToast } from "@/components/toast-provider";
// Module-level `t` is only used at invocation time in callbacks and helpers.
import { t } from "@/lib/i18n";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";
import { useKanbanDisplaySettings } from "@/hooks/use-kanban-display-settings";
import { useDebounce } from "@/hooks/use-debounce";
import { useWorkflowSnapshot } from "@/hooks/use-workflow-snapshot";
import { useWorkspacePRs } from "@/hooks/domains/github/use-task-pr";
import { useWorkspaceMRs } from "@/hooks/domains/gitlab/use-task-mr";
import { useTaskListFacets } from "@/hooks/use-task-list-facets";
import { useTaskListFacetSelection } from "@/hooks/use-task-list-facet-selection";
import { useTasksListStepRefresh } from "@/hooks/use-task-list-workflow-steps";
import { useTaskActions } from "@/hooks/use-task-actions";
import { linkToTask } from "@/lib/links";
import { unarchiveToastPayload } from "@/lib/tasks/unarchive-feedback";
import { isTaskDeleteDirtyWorktreeError } from "@/lib/api/task-delete-errors";
import { useTasksListQueryState } from "@/hooks/use-tasks-list-query-state";
import { useTasksListData } from "@/hooks/use-tasks-list-data";
import { useUserDisplaySettings } from "@/hooks/use-user-display-settings";
import {
  canUseTasksListBootData,
  tasksListFilterStatus,
  type TasksListScope,
  type TasksListMetadataReady,
} from "@/lib/tasks/tasks-list-query";
import { TasksPageContent } from "./tasks-page-content";
import {
  parseTasksListGroup,
  parseTasksListSort,
  type TasksListGroupPreference,
  type TasksListSortPreference,
} from "@/lib/tasks/tasks-list-options";

import { useTaskListingView } from "@/hooks/use-task-listing-view";
import { resolveTaskListingNavigation } from "@/lib/task-listing/view-navigation";
import { TasksListHeaderToolbar } from "./tasks-list-controls";
import { TasksListArchiveModes } from "./tasks-list-archive-modes";
import { TasksListScopeFields, type TasksListFilterProps } from "./tasks-list-filters";
export interface TasksPageClientProps {
  workspaces: Workspace[];
  initialWorkspaceId?: string;
  initialRepositories: Repository[];
  initialTasks: Task[];
  initialTotal: number;
  initialDataLoaded?: boolean;
  initialMetadataLoaded?: TasksListMetadataReady;
  initialSort: TasksListSortPreference;
  initialGroup: TasksListGroupPreference;
}

function errorDescription(err: unknown): string {
  return err instanceof Error ? err.message : t("common:unknownError");
}

function useTaskMutations(fetchTasks: () => void) {
  const { toast } = useToast();
  const { archiveTaskById } = useTaskActions();
  const [deletingTaskId, setDeletingTaskId] = useState<string | null>(null);

  const handleArchive = useCallback(
    async (taskId: string, opts?: { cascade?: boolean }) => {
      try {
        await archiveTaskById(taskId, opts);
        fetchTasks();
      } catch (err) {
        toast({
          title: t("tasks:failedToArchiveTask"),
          description: errorDescription(err),
          variant: "error",
        });
      }
    },
    [archiveTaskById, fetchTasks, toast],
  );

  const handleUnarchive = useCallback(
    async (taskId: string) => {
      try {
        const result = await unarchiveTask(taskId);
        toast(unarchiveToastPayload(result));
        fetchTasks();
      } catch (err) {
        toast({
          title: t("tasks:failedToUnarchiveTask"),
          description: errorDescription(err),
          variant: "error",
        });
      }
    },
    [fetchTasks, toast],
  );

  const handleDelete = useCallback(
    async (taskId: string, opts?: DeleteTaskParams) => {
      setDeletingTaskId(taskId);
      try {
        const result = await deleteTask(taskId, opts);
        if (result?.workspace_cleanup === "retain") {
          toast({
            title: t("task:deleteKeptFilesTitle"),
            description: t(
              result.runtime_stop_pending
                ? "task:deleteKeptFilesPending"
                : "task:deleteKeptFilesComplete",
            ),
          });
        } else if (result?.workspace_cleanup_pending) {
          toast({
            title: t("task:deleteCleanupPendingTitle"),
            description: t("task:deleteCleanupPendingDescription"),
          });
        }
        fetchTasks();
      } catch (err) {
        toast({
          title: isTaskDeleteDirtyWorktreeError(err)
            ? t("task:deleteDirtyWorktreeTitle")
            : t("tasks:failedToDeleteTask"),
          description: isTaskDeleteDirtyWorktreeError(err)
            ? t("task:deleteDirtyWorktreeDescription")
            : errorDescription(err),
          variant: "error",
        });
      } finally {
        setDeletingTaskId(null);
      }
    },
    [fetchTasks, t, toast],
  );

  return { deletingTaskId, handleArchive, handleUnarchive, handleDelete };
}

function useTasksListMetadata(
  workspaceId: string | null,
  initialWorkspaceId: string | undefined,
  repositories: Repository[],
  query: TasksListScope,
  metadataLoaded: TasksListMetadataReady | undefined,
) {
  const workflows = useAppStore((state) => state.workflows.items);
  const context = useAppStore((state) => state.workspaceContextRead);
  const hiddenLoaded = useAppStore((state) =>
    workspaceId ? state.workflows.hiddenLoadedByWorkspaceId?.[workspaceId] === true : false,
  );
  const workspaceMatches = Boolean(workspaceId && initialWorkspaceId === workspaceId);
  const currentContext = context.workspaceId === workspaceId;
  return tasksListFilterStatus({
    query,
    workflowIds: workflows.filter((w) => w.workspaceId === workspaceId).map((w) => w.id),
    repositoryIds: repositories.map((r) => r.id),
    workflowReady: workspaceMatches && hiddenLoaded && Boolean(metadataLoaded?.workflows),
    repositoryReady: workspaceMatches && Boolean(metadataLoaded?.repositories),
    workflowFailed: currentContext && Boolean(context.errors.workflows),
    repositoryFailed: currentContext && Boolean(context.errors.repositories),
  });
}

function useTasksPageSetup(props: TasksPageClientProps) {
  const router = useRouter();
  const searchParams = useSearchParams();
  const display = useKanbanDisplaySettings();
  const { activeWorkspaceId } = display;
  const store = useAppStoreApi();
  const { commitSettings } = useUserDisplaySettings({
    workspaceId: activeWorkspaceId,
    workflowId: display.activeWorkflowId,
  });
  const persistScope = useCallback(
    (patch: Partial<TasksListScope>) => {
      const current = store.getState().userSettings;
      const workflowFilterIds = patch.workflowIds ?? current.workflowFilterIds;
      const repositoryIds = patch.repositoryIds ?? current.repositoryIds;
      commitSettings({
        ...current,
        workspaceId: activeWorkspaceId,
        workflowFilterIds,
        repositoryIds,
      });
      if (patch.workflowIds !== undefined) {
        store
          .getState()
          .setActiveWorkflow(workflowFilterIds.length === 1 ? workflowFilterIds[0] : null);
      }
    },
    [store, commitSettings, activeWorkspaceId],
  );
  const query = useTasksListQueryState({
    workspaceId: activeWorkspaceId,
    workflowIds: display.workflowFilterIds,
    repositoryIds: display.repositoryIds,
    persistScope,
  });
  const [tasksListSort, setTasksListSort] = useState<TasksListSortPreference>(props.initialSort);
  const [tasksListGroup, setTasksListGroup] = useState<TasksListGroupPreference>(
    props.initialGroup,
  );
  const fallbackRepositories =
    props.initialWorkspaceId === activeWorkspaceId ? props.initialRepositories : [];
  const repositories =
    display.repositories.length > 0 ? display.repositories : fallbackRepositories;
  const metadata = useTasksListMetadata(
    activeWorkspaceId,
    props.initialWorkspaceId,
    repositories,
    query,
    props.initialMetadataLoaded,
  );
  const debouncedQuery = useDebounce(query.searchQuery, 300);
  const requestedWorkspace = searchParams.get("workspace") ?? activeWorkspaceId;
  const onPageChange = useCallback(
    (pageIndex: number) => query.setPagination((prev) => ({ ...prev, pageIndex })),
    [query.setPagination],
  );
  const data = useTasksListData({
    workspaceId: activeWorkspaceId,
    query,
    sort: tasksListSort,
    pagination: query.pagination,
    enabled: Boolean(
      activeWorkspaceId &&
      requestedWorkspace === activeWorkspaceId &&
      !metadata.unavailableFilter &&
      !metadata.metadataLoading &&
      !metadata.metadataError &&
      (query.searchQuery === "" || debouncedQuery === query.searchQuery),
    ),
    onPageChange,
    initialData:
      props.initialDataLoaded &&
      canUseTasksListBootData(searchParams, props.initialWorkspaceId, activeWorkspaceId)
        ? { tasks: props.initialTasks, total: props.initialTotal }
        : undefined,
  });
  const mutations = useTaskMutations(data.fetchTasks);
  const pageCount = Math.ceil(data.total / query.pagination.pageSize);
  const handleRowClick = useCallback((task: Task) => router.push(linkToTask(task.id)), [router]);
  return {
    ...query,
    ...data,
    ...mutations,
    activeWorkspaceId,
    activeWorkflowId: query.workflowIds.length === 1 ? query.workflowIds[0] : null,
    tasksListSort,
    setTasksListSort,
    tasksListGroup,
    setTasksListGroup,
    repositories,
    persistScope,
    ...metadata,
    debouncedQuery,
    pageCount,
    handleRowClick,
  };
}

function useTasksListPreferenceSync({
  tasksListSort,
  setTasksListSort,
  tasksListGroup,
  setTasksListGroup,
  setPagination,
}: {
  tasksListSort: TasksListSortPreference;
  setTasksListSort: (sort: TasksListSortPreference) => void;
  tasksListGroup: TasksListGroupPreference;
  setTasksListGroup: (group: TasksListGroupPreference) => void;
  setPagination: (next: PaginationState | ((prev: PaginationState) => PaginationState)) => void;
}) {
  const router = useRouter();
  const searchParams = useSearchParams();
  const store = useAppStoreApi();

  // Preference snapshots must reach the server in selection order; a
  // fire-and-forget write can otherwise land after a newer one and restore the
  // previous sort/group pair.
  const pendingWrite = useRef<Promise<unknown>>(Promise.resolve());

  const persistPreferences = useCallback(
    (sort: TasksListSortPreference, group: TasksListGroupPreference) => {
      const current = store.getState().userSettings;
      const setUserSettings = store.getState().setUserSettings;
      if (current.tasksListSort === sort && current.tasksListGroup === group) {
        return;
      }
      setUserSettings({
        ...current,
        tasksListSort: sort,
        tasksListGroup: group,
        loaded: true,
      });
      pendingWrite.current = pendingWrite.current
        .catch(() => undefined)
        .then(() =>
          updateUserSettings(
            {
              tasks_list_sort: sort,
              tasks_list_group: group,
            },
            { cache: "no-store" },
          ),
        )
        .catch(() => undefined);
    },
    [store],
  );

  useEffect(() => {
    const hasSortParam = searchParams.has("sort");
    const hasGroupParam = searchParams.has("group");
    if (!hasSortParam && !hasGroupParam) return;

    const nextSort = hasSortParam ? parseTasksListSort(searchParams.get("sort")) : tasksListSort;
    const nextGroup = hasGroupParam
      ? parseTasksListGroup(searchParams.get("group"))
      : tasksListGroup;
    if (nextSort !== tasksListSort) {
      setTasksListSort(nextSort);
      setPagination((prev) => ({ ...prev, pageIndex: 0 }));
    }
    if (nextGroup !== tasksListGroup) {
      setTasksListGroup(nextGroup);
    }
    persistPreferences(nextSort, nextGroup);
  }, [
    persistPreferences,
    searchParams,
    setPagination,
    setTasksListGroup,
    setTasksListSort,
    tasksListGroup,
    tasksListSort,
  ]);

  const writeUrl = useCallback(
    (sort: TasksListSortPreference, group: TasksListGroupPreference) => {
      const params = new URLSearchParams(window.location.search);
      params.set("sort", sort);
      params.set("group", group);
      const query = params.toString();
      router.replace(`${window.location.pathname}${query ? `?${query}` : ""}`, { scroll: false });
    },
    [router],
  );

  const handleSortChange = useCallback(
    (sort: TasksListSortPreference) => {
      setTasksListSort(sort);
      setPagination((prev) => ({ ...prev, pageIndex: 0 }));
      writeUrl(sort, tasksListGroup);
      persistPreferences(sort, tasksListGroup);
    },
    [persistPreferences, setPagination, setTasksListSort, tasksListGroup, writeUrl],
  );

  const handleGroupChange = useCallback(
    (group: TasksListGroupPreference) => {
      setTasksListGroup(group);
      writeUrl(tasksListSort, group);
      persistPreferences(tasksListSort, group);
    },
    [persistPreferences, setTasksListGroup, tasksListSort, writeUrl],
  );

  return { handleSortChange, handleGroupChange };
}

function useTasksListPresentation(s: ReturnType<typeof useTasksPageSetup>) {
  const { facets, values: facetValues } = useTaskListFacets(s.tasks, s.activeWorkspaceId);
  const facetOptions = useMemo(
    () => facets.map((facet) => ({ value: facet.key, label: facet.label })),
    [facets],
  );
  useWorkflowSnapshot(s.activeWorkflowId);
  const { handleSortChange, handleGroupChange } = useTasksListPreferenceSync({
    tasksListSort: s.tasksListSort,
    setTasksListSort: s.setTasksListSort,
    tasksListGroup: s.tasksListGroup,
    setTasksListGroup: s.setTasksListGroup,
    setPagination: s.setPagination,
  });
  const { displayedTasks, sort, group, selectSort, selectGroup } = useTaskListFacetSelection({
    facetKeys: facetOptions.map((facet) => facet.value),
    requestedSort: s.tasksListSort,
    requestedGroup: s.tasksListGroup,
    tasks: s.tasks,
    facetValues,
    onSortChange: handleSortChange,
    onGroupChange: handleGroupChange,
  });
  const stepMetadata = useTasksListStepRefresh(s, displayedTasks, group);

  return {
    displayedTasks,
    facetOptions,
    facetValues,
    sort,
    group,
    selectSort,
    selectGroup,
    stepMetadata,
  };
}

function useTasksPageHeader({
  state: s,
  presentation,

  setView,
}: {
  state: ReturnType<typeof useTasksPageSetup>;
  presentation: ReturnType<typeof useTasksListPresentation>;

  setView: ReturnType<typeof useTaskListingView>["setView"];
}) {
  const router = useRouter();
  const { stepMetadata, sort, group, selectSort, selectGroup, facetOptions } = presentation;
  const filters: TasksListFilterProps = {
    searchQuery: s.searchQuery,
    onSearchChange: s.setSearchQuery,
    workflowIds: s.workflowIds,
    onWorkflowChange: s.setWorkflowIds,
    repositoryIds: s.repositoryIds,
    onRepositoryChange: s.setRepositoryIds,
    workflows: stepMetadata.workflows,
    repositories: s.repositories,
    onClearFilters: s.clearFilters,
  };
  const handleListingViewChange = useCallback(
    (view: "board" | "list") => {
      const next = resolveTaskListingNavigation({
        view: view === "board" ? "kanban" : "list",
        currentPage: "tasks",
        workspaceId: s.activeWorkspaceId ?? undefined,
        searchQuery: s.searchQuery,
      });
      if (!next) return;
      setView(next.view);
      if (view === "board" && s.repositoryIds.length > 0) {
        const repositoryIds = s.repositoryIds.filter((id) =>
          s.repositories.some((repository) => repository.id === id),
        );
        if (repositoryIds.length > 0) s.persistScope({ repositoryIds });
      }
      if (next.href) router.push(next.href);
    },
    [
      router,
      s.activeWorkspaceId,
      s.persistScope,
      s.repositories,
      s.repositoryIds,
      s.searchQuery,
      setView,
    ],
  );
  const header = {
    workspaceId: s.activeWorkspaceId ?? undefined,
    currentPage: "tasks" as const,
    searchQuery: s.searchQuery,
    onSearchChange: s.setSearchQuery,
    isSearchLoading: s.isLoading,
    taskListFilterContent: (
      <div className="space-y-4" data-testid="tasks-list-mobile-toolbar-filters">
        <TasksListArchiveModes value={s.archiveMode} onChange={s.setArchiveMode} />
        <TasksListScopeFields {...filters} />
      </div>
    ),
    taskListingControls: (
      <TasksListHeaderToolbar
        archiveMode={s.archiveMode}
        onArchiveModeChange={s.setArchiveMode}
        filters={filters}
        tasksListSort={sort}
        onTasksListSortChange={selectSort}
        tasksListGroup={group}
        onTasksListGroupChange={selectGroup}
        facetOptions={facetOptions}
        onViewChange={handleListingViewChange}
      />
    ),
    tasksListOptions: {
      sort,
      onSortChange: selectSort,
      group,
      onGroupChange: selectGroup,
      facetOptions,
    },
  };
  return { filters, header };
}

export function TasksPageDesktopClient(props: TasksPageClientProps) {
  const s = useTasksPageSetup(props);
  const store = useAppStoreApi();
  const isMobileSearchOpen = useAppStore((state) => state.mobileKanban.isSearchOpen);
  const showTaskDetails = useAppStore((state) => state.userSettings.tasksListShowDetails ?? false);
  const presentation = useTasksListPresentation(s);
  const { setView } = useTaskListingView();
  const { filters, header } = useTasksPageHeader({ state: s, presentation, setView });
  const {
    displayedTasks,
    facetOptions,
    facetValues,
    sort,
    group,
    selectSort,
    selectGroup,
    stepMetadata,
  } = presentation;
  useWorkspacePRs(s.activeWorkspaceId);
  useWorkspaceMRs(s.activeWorkspaceId);

  return (
    <TasksPageContent
      filters={filters}
      readError={Boolean(s.error || s.metadataError)}
      unavailableFilter={s.unavailableFilter}
      onRetry={() => {
        if (s.metadataError) store.getState().requestWorkspaceContextRefresh();
        else void s.fetchTasks();
      }}
      header={header}
      isMobile={false}
      isMobileSearchOpen={isMobileSearchOpen}
      tasks={displayedTasks}
      workflows={stepMetadata.workflows}
      repositories={s.repositories}
      facetOptions={facetOptions}
      facetValues={facetValues}
      workflowStepPreviews={stepMetadata.previews}
      total={s.total}
      pageCount={s.pageCount}
      pagination={s.pagination}
      setPagination={s.setPagination}
      isLoading={s.isLoading}
      archiveMode={s.archiveMode}
      showTaskDetails={showTaskDetails}
      sort={sort}
      group={group}
      onSortChange={selectSort}
      onGroupChange={selectGroup}
      onArchiveModeChange={s.setArchiveMode}
      onRowClick={s.handleRowClick}
      deletingTaskId={s.deletingTaskId}
      onArchive={s.handleArchive}
      onUnarchive={s.handleUnarchive}
      onDelete={s.handleDelete}
      onRefresh={stepMetadata.refresh}
      mobileActions={null}
    />
  );
}
