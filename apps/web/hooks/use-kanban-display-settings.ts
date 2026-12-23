"use client";

import { useCallback, useMemo } from "react";
import { useAppStore } from "@/components/state-provider";
import { useUserDisplaySettings } from "@/hooks/use-user-display-settings";
import { useTaskListingView } from "@/hooks/use-task-listing-view";
import type { TaskListingView } from "@/lib/task-listing/view-preference";
import { appWrittenWorkflowUrlState } from "@/lib/kanban/workflow-selection-url";
import { listingHistoryHref } from "@/lib/task-listing/view-navigation";
import type { WorkflowsState } from "@/lib/state/slices";
import { toggleId } from "@/lib/kanban/workflow-selection";
import { selectWorkflowSwimlanes } from "@/lib/kanban/workflow-swimlanes";
import type { KanbanSort } from "@/lib/kanban/kanban-sort";
import { toggleKanbanPriorityFilterToken } from "@/lib/kanban/priority-filter-tokens";
import type { TaskPriority } from "@/lib/types/http";

type UserSettingsFields = {
  workspaceId: string | null;
  workflowFilterIds: string[];
  repositoryIds: string[];
  hiddenWorkflowStepIds?: Record<string, string[]>;
  workflowIdsWithAutoHideEmptySteps?: string[];
  kanbanSort?: KanbanSort;
  kanbanPriorityFilterTokens?: TaskPriority[];
};

type CommitSettingsFn = (
  payload: UserSettingsFields & {
    enablePreviewOnClick?: boolean;
    tasksListShowDetails?: boolean;
  },
) => void;

/** Build the base settings payload from current user settings. */
function baseSettingsPayload(settings: UserSettingsFields): UserSettingsFields {
  return {
    workspaceId: settings.workspaceId,
    workflowFilterIds: settings.workflowFilterIds,
    repositoryIds: settings.repositoryIds,
    hiddenWorkflowStepIds: settings.hiddenWorkflowStepIds,
    workflowIdsWithAutoHideEmptySteps: settings.workflowIdsWithAutoHideEmptySteps,
    kanbanSort: settings.kanbanSort,
    kanbanPriorityFilterTokens: settings.kanbanPriorityFilterTokens,
  };
}

function taskListingViewFor(mode: string): TaskListingView {
  if (mode === "graph2" || mode === "pipeline") return "pipeline";
  if (mode === "graph") return "graph";
  if (mode === "list") return "list";
  if (mode === "threads") return "threads";
  return "kanban";
}

function useViewModeChange() {
  const { effectiveView, setView } = useTaskListingView();
  const onViewModeChange = useCallback(
    (mode: string) => setView(taskListingViewFor(mode)),
    [setView],
  );
  return { effectiveView, onViewModeChange };
}

/**
 * Reflects a scope change in the URL without routing. Route-aware because the
 * board, the Tasks list and the Threads deck all share these handlers: pushing
 * a task-overview URL from a routed view leaves that view rendered under Home.
 */
function replaceTaskOverviewHistory(workspaceId?: string, workflowId?: string) {
  const href = listingHistoryHref(window.location.pathname, { workspaceId, workflowId });
  window.history.pushState(appWrittenWorkflowUrlState(), "", href);
}

type WorkspaceWorkflowHandlersInput = {
  activeWorkspaceId: string | null;
  workflows: WorkflowsState["items"];
  userSettings: UserSettingsFields;
  commitSettings: CommitSettingsFn;
  setActiveWorkspace: (id: string | null) => void;
  setActiveWorkflow: (id: string | null) => void;
};

function useWorkspaceWorkflowHandlers({
  activeWorkspaceId,
  workflows,
  userSettings,
  commitSettings,
  setActiveWorkspace,
  setActiveWorkflow,
}: WorkspaceWorkflowHandlersInput) {
  const onWorkspaceChange = useCallback(
    (nextWorkspaceId: string | null) => {
      setActiveWorkspace(nextWorkspaceId);
      replaceTaskOverviewHistory(nextWorkspaceId ?? undefined);
      commitSettings({ workspaceId: nextWorkspaceId, workflowFilterIds: [], repositoryIds: [] });
    },
    [setActiveWorkspace, commitSettings],
  );
  const onWorkflowChange = useCallback(
    (nextWorkflowId: string | null) => {
      setActiveWorkflow(nextWorkflowId);
      if (nextWorkflowId) {
        const wsId = workflows.find(
          (wf: WorkflowsState["items"][number]) => wf.id === nextWorkflowId,
        )?.workspaceId;
        replaceTaskOverviewHistory(wsId, nextWorkflowId);
      } else if (activeWorkspaceId) {
        replaceTaskOverviewHistory(activeWorkspaceId);
      }
      commitSettings({
        workspaceId: userSettings.workspaceId,
        workflowFilterIds: nextWorkflowId ? [nextWorkflowId] : [],
        repositoryIds: userSettings.repositoryIds,
      });
    },
    [
      setActiveWorkflow,
      workflows,
      commitSettings,
      userSettings.workspaceId,
      userSettings.repositoryIds,
      activeWorkspaceId,
    ],
  );
  return { onWorkspaceChange, onWorkflowChange };
}

function useStepVisibilityHandlers(
  workflows: WorkflowsState["items"],
  snapshots: Record<string, unknown>,
  userSettings: UserSettingsFields,
  commitSettings: CommitSettingsFn,
  workflowFilterIds: readonly string[],
) {
  const eligibleWorkflows = useMemo(
    () => selectWorkflowSwimlanes(workflowFilterIds, workflows, snapshots),
    [workflowFilterIds, workflows, snapshots],
  );
  const onToggleStepVisibility = useCallback(
    (workflowId: string, stepId: string) => {
      const current = userSettings.hiddenWorkflowStepIds ?? {};
      const currentHidden = current[workflowId] ?? [];
      const isHidden = currentHidden.includes(stepId);
      const nextHidden = isHidden
        ? currentHidden.filter((id) => id !== stepId)
        : [...currentHidden, stepId];
      commitSettings({
        ...baseSettingsPayload(userSettings),
        hiddenWorkflowStepIds: { ...current, [workflowId]: nextHidden },
      });
    },
    [commitSettings, userSettings],
  );
  const onToggleAutoHideEmpty = useCallback(
    (workflowId: string) => {
      const current = userSettings.workflowIdsWithAutoHideEmptySteps ?? [];
      const next = current.includes(workflowId)
        ? current.filter((id) => id !== workflowId)
        : [...current, workflowId];
      commitSettings({
        ...baseSettingsPayload(userSettings),
        workflowIdsWithAutoHideEmptySteps: next,
      });
    },
    [commitSettings, userSettings],
  );
  return { eligibleWorkflows, onToggleStepVisibility, onToggleAutoHideEmpty };
}

function useFilterSelectionHandlers(
  userSettings: UserSettingsFields,
  commitSettings: CommitSettingsFn,
  setActiveWorkflow: (id: string | null) => void,
) {
  const onRepositoryToggle = useCallback(
    (id: string) => {
      commitSettings({
        ...baseSettingsPayload(userSettings),
        repositoryIds: toggleId(userSettings.repositoryIds, id),
      });
    },
    [commitSettings, userSettings],
  );
  const onRepositoryClear = useCallback(() => {
    commitSettings({ ...baseSettingsPayload(userSettings), repositoryIds: [] });
  }, [commitSettings, userSettings]);
  const onWorkflowToggle = useCallback(
    (id: string) => {
      commitSettings({
        ...baseSettingsPayload(userSettings),
        workflowFilterIds: toggleId(userSettings.workflowFilterIds, id),
      });
      if (toggleId(userSettings.workflowFilterIds, id).length === 0) setActiveWorkflow(null);
    },
    [commitSettings, userSettings, setActiveWorkflow],
  );
  const onWorkflowClear = useCallback(() => {
    commitSettings({ ...baseSettingsPayload(userSettings), workflowFilterIds: [] });
    setActiveWorkflow(null);
  }, [commitSettings, userSettings, setActiveWorkflow]);

  const onTogglePreviewOnClick = useCallback(
    (enabled: boolean) => {
      commitSettings({ ...baseSettingsPayload(userSettings), enablePreviewOnClick: enabled });
    },
    [commitSettings, userSettings],
  );
  const onToggleTasksListShowDetails = useCallback(
    (enabled: boolean) => {
      commitSettings({ ...baseSettingsPayload(userSettings), tasksListShowDetails: enabled });
    },
    [commitSettings, userSettings],
  );
  return {
    onRepositoryToggle,
    onRepositoryClear,
    onWorkflowToggle,
    onWorkflowClear,
    onTogglePreviewOnClick,
    onToggleTasksListShowDetails,
  };
}

/**
 * Custom hook that consolidates all kanban display settings and eliminates prop drilling.
 * This hook provides access to workspaces, workflows, repositories, and preview settings,
 * along with handlers for changing these settings.
 */
function useDisplayScopeStore() {
  return {
    workspaces: useAppStore((state) => state.workspaces.items),
    activeWorkspaceId: useAppStore((state) => state.workspaces.activeId),
    workflows: useAppStore((state) => state.workflows.items),
    activeWorkflowId: useAppStore((state) => state.workflows.activeId),
    snapshots: useAppStore((state) => state.kanbanMulti.snapshots),
    setActiveWorkspace: useAppStore((state) => state.setActiveWorkspace),
    setActiveWorkflow: useAppStore((state) => state.setActiveWorkflow),
    enablePreviewOnClick: useAppStore((state) => state.userSettings.enablePreviewOnClick),
  };
}

export function useKanbanDisplaySettings() {
  const {
    workspaces,
    activeWorkspaceId,
    workflows,
    activeWorkflowId,
    snapshots,
    setActiveWorkspace,
    setActiveWorkflow,
    enablePreviewOnClick,
  } = useDisplayScopeStore();

  const {
    settings: userSettings,
    workflowFilterIds,
    repositoryIds,
    commitSettings,
    repositories,
    repositoriesLoading,
    allRepositoriesSelected,
  } = useUserDisplaySettings({ workspaceId: activeWorkspaceId, workflowId: activeWorkflowId });

  const { onWorkspaceChange, onWorkflowChange } = useWorkspaceWorkflowHandlers({
    activeWorkspaceId,
    workflows,
    userSettings,
    commitSettings,
    setActiveWorkspace,
    setActiveWorkflow,
  });

  const {
    onRepositoryToggle,
    onRepositoryClear,
    onWorkflowToggle,
    onWorkflowClear,
    onTogglePreviewOnClick,
    onToggleTasksListShowDetails,
  } = useFilterSelectionHandlers(userSettings, commitSettings, setActiveWorkflow);
  const onBoardSortChange = useCallback(
    (sort: KanbanSort) => {
      commitSettings({ ...baseSettingsPayload(userSettings), kanbanSort: sort });
    },
    [commitSettings, userSettings],
  );
  const onPriorityFilterChange = useCallback(
    (token: TaskPriority) => {
      commitSettings({
        ...baseSettingsPayload(userSettings),
        kanbanPriorityFilterTokens: toggleKanbanPriorityFilterToken(
          userSettings.kanbanPriorityFilterTokens ?? [],
          token,
        ),
      });
    },
    [commitSettings, userSettings],
  );

  const { eligibleWorkflows, onToggleStepVisibility, onToggleAutoHideEmpty } =
    useStepVisibilityHandlers(
      workflows,
      snapshots,
      userSettings,
      commitSettings,
      workflowFilterIds,
    );

  const { effectiveView, onViewModeChange } = useViewModeChange();

  return {
    workspaces,
    workflows,
    activeWorkspaceId,
    activeWorkflowId,
    repositories,
    repositoriesLoading,
    allRepositoriesSelected,
    workflowFilterIds,
    repositoryIds,
    enablePreviewOnClick,
    tasksListShowDetails: userSettings.tasksListShowDetails ?? false,
    effectiveTaskListingView: effectiveView,
    eligibleWorkflows,
    snapshots,
    hiddenWorkflowStepIds: userSettings.hiddenWorkflowStepIds ?? {},
    workflowIdsWithAutoHideEmptySteps: userSettings.workflowIdsWithAutoHideEmptySteps ?? [],
    boardSort: userSettings.kanbanSort,
    priorityFilterTokens: userSettings.kanbanPriorityFilterTokens ?? [],
    onWorkspaceChange,
    onWorkflowChange,
    onRepositoryToggle,
    onRepositoryClear,
    onWorkflowToggle,
    onWorkflowClear,
    onTogglePreviewOnClick,
    onToggleTasksListShowDetails,
    onToggleStepVisibility,
    onToggleAutoHideEmpty,
    onBoardSortChange,
    onPriorityFilterChange,
    onViewModeChange,
  };
}
