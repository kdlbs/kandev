"use client";

import { useCallback, useMemo, useRef } from "react";
import { useKanbanCardDetails } from "@/hooks/use-kanban-card-details";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";
import { useRouteWorkflowOverride } from "@/hooks/use-route-workflow-override";
import { normalizePathname } from "@/lib/links";
import { useUserDisplaySettings } from "@/hooks/use-user-display-settings";
import { useTaskListingView } from "@/hooks/use-task-listing-view";
import type { TaskListingView } from "@/lib/task-listing/view-preference";
import {
  appWrittenWorkflowUrlState,
  isAppWrittenWorkflowUrl,
} from "@/lib/kanban/workflow-selection-url";
import { listingHistoryHref } from "@/lib/task-listing/view-navigation";
import type { WorkflowsState } from "@/lib/state/slices";
import {
  effectiveWorkflowSelection,
  resolveSelection,
  scopedSelection,
  toggleId,
} from "@/lib/kanban/workflow-selection";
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
export function baseSettingsPayload(settings: UserSettingsFields): UserSettingsFields {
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
  commitSettings: CommitSettingsFn;
  setActiveWorkspace: (id: string | null) => void;
  setActiveWorkflow: (id: string | null) => void;
};

function useWorkspaceWorkflowHandlers({
  activeWorkspaceId,
  workflows,
  commitSettings,
  setActiveWorkspace,
  setActiveWorkflow,
}: WorkspaceWorkflowHandlersInput) {
  const latestSettings = useLatestSettings();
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
        ...baseSettingsPayload(latestSettings()),
        workflowFilterIds: nextWorkflowId ? [nextWorkflowId] : [],
      });
    },
    [setActiveWorkflow, workflows, commitSettings, latestSettings, activeWorkspaceId],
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
  const latestSettings = useLatestSettings();
  const onToggleStepVisibility = useCallback(
    (workflowId: string, stepId: string) => {
      const latest = latestSettings();
      const current = latest.hiddenWorkflowStepIds ?? {};
      const currentHidden = current[workflowId] ?? [];
      const isHidden = currentHidden.includes(stepId);
      const nextHidden = isHidden
        ? currentHidden.filter((id) => id !== stepId)
        : [...currentHidden, stepId];
      commitSettings({
        ...baseSettingsPayload(latest),
        hiddenWorkflowStepIds: { ...current, [workflowId]: nextHidden },
      });
    },
    [commitSettings, latestSettings],
  );
  const onToggleAutoHideEmpty = useCallback(
    (workflowId: string) => {
      const latest = latestSettings();
      const current = latest.workflowIdsWithAutoHideEmptySteps ?? [];
      const next = current.includes(workflowId)
        ? current.filter((id) => id !== workflowId)
        : [...current, workflowId];
      commitSettings({
        ...baseSettingsPayload(latest),
        workflowIdsWithAutoHideEmptySteps: next,
      });
    },
    [commitSettings, latestSettings],
  );
  return { eligibleWorkflows, onToggleStepVisibility, onToggleAutoHideEmpty };
}

/**
 * Latest display settings with selections scoped to the active workspace, read when a handler runs.
 * The workspace is the active one, because the selections it returns belong to it.
 */
export function useLatestSettings(): () => UserSettingsFields {
  const store = useAppStoreApi();
  return useCallback(() => {
    const state = store.getState();
    const settings = state.userSettings;
    const workspaceId = state.workspaces.activeId;
    return {
      ...settings,
      workspaceId,
      workflowFilterIds: scopedSelection(
        settings.workflowFilterIds,
        settings.selectionWorkspaceId,
        workspaceId,
      ),
      repositoryIds: scopedSelection(
        settings.repositoryIds,
        settings.selectionWorkspaceId,
        workspaceId,
      ),
    };
  }, [store]);
}

/** Routes that render the board, so their `workflowId` follows the selection. */
const BOARD_PATHS = new Set(["/", "/kanban"]);

/**
 * Rewrites `workflowId` on a board route: one selected workflow names it, anything else removes
 * it. The current history entry is replaced, so Back does not replay selection changes. An entry
 * already marked as app-written and naming the desired workflow is left as it is.
 */
export function rewriteBoardWorkflowUrl(soleWorkflowId: string | null, workspaceId?: string) {
  if (!BOARD_PATHS.has(normalizePathname(window.location.pathname))) return;
  const params = new URLSearchParams(window.location.search);
  const alreadyWritten =
    (params.get("workflowId") ?? null) === soleWorkflowId &&
    isAppWrittenWorkflowUrl(window.history.state);
  if (alreadyWritten) return;
  params.delete("workflowId");
  if (soleWorkflowId) {
    params.set("workflowId", soleWorkflowId);
    if (workspaceId) params.set("workspaceId", workspaceId);
  }
  const query = params.toString();
  const href = `${window.location.pathname}${query ? `?${query}` : ""}`;
  window.history.replaceState(appWrittenWorkflowUrlState(window.history.state), "", href);
}

/**
 * Applies a user-chosen workflow selection: computed from the selection the board
 * displays (route override included) at call time, committed, focus aligned, and the
 * board URL rewritten, which also ends any route override.
 */
function useApplyWorkflowSelection(
  commitSettings: CommitSettingsFn,
  setActiveWorkflow: (id: string | null) => void,
  routeOverride: string | null,
) {
  const store = useAppStoreApi();
  const latestSettings = useLatestSettings();
  const overrideRef = useRef(routeOverride);
  overrideRef.current = routeOverride;
  return useCallback(
    (change: (current: string[]) => string[]) => {
      const state = store.getState();
      const settings = latestSettings();
      const workspaceId = state.workspaces.activeId;
      const workspaceWorkflowIds = state.workflows.items
        .filter((wf) => wf.workspaceId === workspaceId)
        .map((wf) => wf.id);
      const authoritativeIds = state.workflows.hiddenLoadedByWorkspaceId?.[workspaceId ?? ""]
        ? workspaceWorkflowIds
        : undefined;
      const current = effectiveWorkflowSelection(
        overrideRef.current,
        settings.workflowFilterIds,
        authoritativeIds,
      );
      // The first choice ends the route override for every later call before the next render.
      overrideRef.current = null;
      const next = change(current);
      // Clearing an empty selection changes nothing and must not touch the URL.
      if (next.length === 0 && current.length === 0) return;
      commitSettings({
        ...baseSettingsPayload(settings),
        workflowFilterIds: next,
      });
      const resolved = resolveSelection(next, authoritativeIds);
      const sole = resolved.length === 1 ? resolved[0] : null;
      setActiveWorkflow(sole);
      rewriteBoardWorkflowUrl(sole, workspaceId ?? undefined);
    },
    [commitSettings, latestSettings, setActiveWorkflow, store],
  );
}

function useFilterSelectionHandlers(
  userSettings: UserSettingsFields,
  commitSettings: CommitSettingsFn,
  setActiveWorkflow: (id: string | null) => void,
  routeOverride: string | null,
) {
  const latestSettings = useLatestSettings();
  const applyWorkflowSelection = useApplyWorkflowSelection(
    commitSettings,
    setActiveWorkflow,
    routeOverride,
  );
  const onRepositoryToggle = useCallback(
    (id: string) => {
      const latest = latestSettings();
      commitSettings({
        ...baseSettingsPayload(latest),
        repositoryIds: toggleId(latest.repositoryIds, id),
      });
    },
    [commitSettings, latestSettings],
  );
  const onRepositoryClear = useCallback(() => {
    commitSettings({ ...baseSettingsPayload(latestSettings()), repositoryIds: [] });
  }, [commitSettings, latestSettings]);
  const onWorkflowToggle = useCallback(
    (id: string) => applyWorkflowSelection((current) => toggleId(current, id)),
    [applyWorkflowSelection],
  );
  const onWorkflowClear = useCallback(
    () => applyWorkflowSelection(() => []),
    [applyWorkflowSelection],
  );

  const onTogglePreviewOnClick = useCallback(
    (enabled: boolean) => {
      commitSettings({ ...baseSettingsPayload(latestSettings()), enablePreviewOnClick: enabled });
    },
    [commitSettings, latestSettings],
  );
  const onToggleTasksListShowDetails = useCallback(
    (enabled: boolean) => {
      commitSettings({ ...baseSettingsPayload(latestSettings()), tasksListShowDetails: enabled });
    },
    [commitSettings, latestSettings],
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

function useBoardSortHandlers(commitSettings: CommitSettingsFn) {
  const latestSettings = useLatestSettings();
  const onBoardSortChange = useCallback(
    (sort: KanbanSort) => {
      commitSettings({ ...baseSettingsPayload(latestSettings()), kanbanSort: sort });
    },
    [commitSettings, latestSettings],
  );
  const onPriorityFilterChange = useCallback(
    (token: TaskPriority) => {
      const latest = latestSettings();
      commitSettings({
        ...baseSettingsPayload(latest),
        kanbanPriorityFilterTokens: toggleKanbanPriorityFilterToken(
          latest.kanbanPriorityFilterTokens ?? [],
          token,
        ),
      });
    },
    [commitSettings, latestSettings],
  );
  return { onBoardSortChange, onPriorityFilterChange };
}

/** The workflow selection the board displays: the route override, else the persisted set. */
function useEffectiveWorkflowIds(
  routeOverride: string | null,
  persistedIds: string[],
  workflows: WorkflowsState["items"],
  activeWorkspaceId: string | null,
): string[] {
  const hiddenLoaded = useAppStore((state) =>
    activeWorkspaceId
      ? state.workflows.hiddenLoadedByWorkspaceId?.[activeWorkspaceId] === true
      : false,
  );
  return useMemo(() => {
    const known = workflows.filter((wf) => wf.workspaceId === activeWorkspaceId).map((wf) => wf.id);
    return effectiveWorkflowSelection(
      routeOverride,
      persistedIds,
      hiddenLoaded ? known : undefined,
    );
  }, [routeOverride, persistedIds, workflows, activeWorkspaceId, hiddenLoaded]);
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
    showCardDetails: kanbanShowCardDetails,
    setShowCardDetails: onToggleKanbanShowCardDetails,
  } = useKanbanCardDetails();
  const routeOverride = useRouteWorkflowOverride();
  const {
    settings: userSettings,
    workflowFilterIds: persistedWorkflowIds,
    repositoryIds,
    commitSettings,
    repositories,
    repositoriesLoading,
    allRepositoriesSelected,
  } = useUserDisplaySettings({ workspaceId: activeWorkspaceId, workflowId: activeWorkflowId });

  const workflowFilterIds = useEffectiveWorkflowIds(
    routeOverride,
    persistedWorkflowIds,
    workflows,
    activeWorkspaceId,
  );

  const { onWorkspaceChange, onWorkflowChange } = useWorkspaceWorkflowHandlers({
    activeWorkspaceId,
    workflows,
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
  } = useFilterSelectionHandlers(userSettings, commitSettings, setActiveWorkflow, routeOverride);
  const { onBoardSortChange, onPriorityFilterChange } = useBoardSortHandlers(commitSettings);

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
    kanbanShowCardDetails,
    onToggleKanbanShowCardDetails,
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
