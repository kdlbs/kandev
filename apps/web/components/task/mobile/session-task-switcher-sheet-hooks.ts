/* eslint-disable max-lines -- the mobile task switcher owns its complete data and action boundary */
"use client";

import { reconcileTaskWorkflowCoverage } from "@/lib/state/slices/task-workflow-coverage";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";
import { useToast } from "@/components/toast-provider";
import { taskRemovalFailureTitleKey } from "@/lib/tasks/task-removal-error";
import { linkToTask } from "@/lib/links";
import { useRouter } from "@/lib/routing/client-router";
import { mapWorkflowItem } from "@/lib/routing/route-bootstrap";
import { fetchWorkflowSnapshot, listWorkflows } from "@/lib/api";
import { useWorkspaceSidebarTasks } from "@/hooks/domains/kanban/use-workspace-sidebar-tasks";
import {
  useTaskActions,
  useArchiveAndSwitchTask,
  type TaskActionOptions,
} from "@/hooks/use-task-actions";
import { useTaskDetachDialog } from "@/hooks/use-detach-task";
import { useUnarchiveTask } from "@/hooks/use-unarchive-task";
import { announceTaskUnarchived } from "@/lib/tasks/task-unarchived-events";
import { useNestTaskByDrag } from "@/hooks/use-nest-task";
import { usePendingTaskRemovalIds, useTaskRemoval } from "@/hooks/use-task-removal";
import { workspaceModeFromMetadata } from "@/lib/kanban/map-task";
import { type Repository, type SidebarTaskPageResponse, type Task } from "@/lib/types/http";
import type { KanbanState } from "@/lib/state/slices";
import { findTaskInSnapshots } from "@/lib/kanban/find-task";
import { repositorySlug } from "@/lib/repository-slug";
import {
  mapSnapshotToKanban,
  reconcileMobileSnapshot,
  sortByUpdatedAtDesc,
} from "./session-task-switcher-sheet-helpers";
import { toSheetItem, type SheetItemCtx } from "./session-task-switcher-sheet-item";
import {
  selectTaskFromSheet,
  type TaskSheetSelectionController,
} from "./session-task-switcher-sheet-selection";
import { taskPendingSelectionSnapshot } from "../task-select-helpers";
import { useTranslation } from "react-i18next";
import type { TaskSwitcherItem } from "../task-switcher";
import {
  classifyWorkspaceContextReadError,
  isCurrentWorkspaceContext,
  retryAfterMilliseconds,
} from "@/lib/state/workspace-context";
import { generateUUID } from "@/lib/utils";
import type { AggregatedSidebarTasks } from "../task-session-sidebar-aggregate";
import { applySidebarPageMetadata } from "../sidebar-page-metadata";
import type { SidebarTaskQueryOverrides } from "@/hooks/domains/kanban/use-sidebar-page-context";

function findSheetTask(
  state: ReturnType<ReturnType<typeof useAppStoreApi>["getState"]>,
  taskId: string,
) {
  const activeTask = findTaskInSnapshots(taskId, state.kanbanMulti.snapshots, state.kanban.tasks);
  if (activeTask) return activeTask;
  for (const tasks of Object.values(state.sidebarArchivedTasks?.itemsByWorkspaceId ?? {})) {
    const archivedTask = tasks.find((task) => task.id === taskId);
    if (archivedTask) return archivedTask;
  }
  return undefined;
}

function buildSheetItems(params: {
  workspaceId: string | null;
  repositoriesByWorkspace: Record<string, Repository[]>;
  allTasks: AggregatedSidebarTasks["allTasks"];
  allSteps: AggregatedSidebarTasks["allSteps"];
  pageEntries: SidebarTaskPageResponse["entries"] | undefined;
  workflows: Array<{ id: string; name: string }>;
  wipQueueByTaskId: NonNullable<ReturnType<typeof useWorkspaceSidebarTasks>["wipQueueByTaskId"]>;
  acknowledgedAgentErrors: Record<string, string>;
  dismissedAgentErrors: Record<string, string>;
  automaticColorSettings: SheetItemCtx["automaticColorSettings"];
  manualColors: SheetItemCtx["manualColors"];
  pendingRemovalTaskIds: ReadonlySet<string>;
  workspaceContextAccessDenied: boolean;
}): TaskSwitcherItem[] {
  const {
    workspaceId,
    repositoriesByWorkspace,
    allTasks,
    allSteps,
    pageEntries,
    workflows,
    wipQueueByTaskId,
    acknowledgedAgentErrors,
    dismissedAgentErrors,
    automaticColorSettings,
    manualColors,
    pendingRemovalTaskIds,
    workspaceContextAccessDenied,
  } = params;
  if (workspaceContextAccessDenied) return [];
  const repositories = workspaceId ? (repositoriesByWorkspace[workspaceId] ?? []) : [];
  const repositoriesById = new Map(
    Object.values(repositoriesByWorkspace)
      .flat()
      .map((repo) => [repo.id, repo]),
  );
  const workflowNameById = new Map(workflows.map((workflow) => [workflow.id, workflow.name]));
  const stepTitleById = new Map(allSteps.map((step) => [step.id, step.title]));
  const stepColorById = new Map(allSteps.map((step) => [step.id, step.color]));
  const titleById = new Map(allTasks.map((task) => [task.id, task.title]));
  applySidebarPageMetadata(pageEntries ?? [], {
    titleById,
    workflowNameById,
    stepTitleById,
    stepColorById,
  });
  const context: SheetItemCtx = {
    repositoryPathsById: new Map(repositories.map((repo) => [repo.id, repositorySlug(repo)])),
    workflowNameById,
    stepTitleById,
    acknowledgedAgentErrors,
    dismissedAgentErrors,
    wipQueueByTaskId,
    workspaceId: workspaceId ?? undefined,
    repositoriesById,
    stepColorById,
    automaticColorSettings,
    manualColors,
    pendingRemovalTaskIds,
  };
  return allTasks.map((task) => toSheetItem(task, context));
}

// eslint-disable-next-line max-lines-per-function -- task projection and recovery status share one memoized view model
export function useSheetData(
  workspaceId: string | null,
  queryOverrides?: SidebarTaskQueryOverrides,
  enabled = true,
) {
  const activeTaskId = useAppStore((state) => state.tasks.activeTaskId);
  const {
    allTasks,
    pendingRemovalTaskIds,
    allSteps,
    stepsByWorkflowId,
    page,
    pageEntries,
    wipQueueByTaskId,
    workflows,
    isLoading: tasksLoading,
    archivedError,
    retryArchivedTasks,
    workspaceContextError,
    workspaceContextPending,
    workspaceContextAccessDenied,
    retryWorkspaceContext,
  } = useWorkspaceSidebarTasks(workspaceId, !enabled, queryOverrides);
  const steps = useAppStore((state) => state.kanban.steps);
  const workspaces = useAppStore((state) => state.workspaces.items);
  const repositoriesByWorkspace = useAppStore((state) => state.repositories.itemsByWorkspaceId);
  const automaticColorSettings = useAppStore(
    (state) => state.userSettings.sidebarTaskColorAutomation,
  );
  const manualColors = useAppStore((state) => state.userSettings.sidebarTaskColors);
  const acknowledgedAgentErrors = useAppStore((state) => state.acknowledgedAgentErrors);
  const dismissedAgentErrors = useAppStore((state) => state.dismissedAgentErrors);

  const selectedTaskId = activeTaskId;

  const tasksWithRepositories = useMemo(
    () =>
      buildSheetItems({
        workspaceId,
        repositoriesByWorkspace,
        allTasks,
        allSteps,
        pageEntries,
        workflows,
        wipQueueByTaskId,
        acknowledgedAgentErrors,
        dismissedAgentErrors,
        automaticColorSettings,
        manualColors,
        pendingRemovalTaskIds,
        workspaceContextAccessDenied,
      }),
    [
      repositoriesByWorkspace,
      allTasks,
      pageEntries,
      allSteps,
      workflows,
      workspaceId,
      acknowledgedAgentErrors,
      dismissedAgentErrors,
      wipQueueByTaskId,
      automaticColorSettings,
      manualColors,
      pendingRemovalTaskIds,
      workspaceContextAccessDenied,
    ],
  );

  const dialogSteps = useMemo(
    () =>
      steps.map((step: KanbanState["steps"][number]) => ({
        id: step.id,
        title: step.title,
        color: step.color,
        events: step.events,
      })),
    [steps],
  );

  return {
    allTasks,
    activeTaskId,
    selectedTaskId,
    workspaces,
    workflows,
    stepsByWorkflowId,
    // Skeleton while the first snapshot fetch is in flight — otherwise shows "No tasks yet." even when tasks exist.
    tasksLoading,
    archivedError,
    retryArchivedTasks,
    workspaceContextError,
    workspaceContextPending,
    workspaceContextAccessDenied,
    retryWorkspaceContext,
    tasksWithRepositories,
    page,
    pageEntries,
    dialogSteps,
  };
}

type SheetNavOptions = {
  navigate: (taskId: string, sessionId?: string) => void;
  workspaceId: string | null;
  store: ReturnType<typeof useAppStoreApi>;
  loadTaskSessionsForTask: (
    taskId: string,
    options?: { force?: boolean },
  ) => Promise<Array<{ id: string; updated_at?: string | null }>>;
  setActiveSession: (taskId: string, sessionId: string) => void;
  setActiveTask: (taskId: string) => void;
  onOpenChange: (open: boolean) => void;
};

export type WorkspaceTaskSession = {
  id: string;
  updated_at?: string | null;
};

export async function loadWorkspaceTaskSessions(
  loader: SheetNavOptions["loadTaskSessionsForTask"],
  taskId: string,
): Promise<WorkspaceTaskSession[]> {
  try {
    return await loader(taskId);
  } catch {
    return [];
  }
}

// eslint-disable-next-line max-lines-per-function -- workspace switching keeps its generation guard around every async phase
async function switchWorkspace(newWorkspaceId: string, opts: SheetNavOptions) {
  const { store, loadTaskSessionsForTask, setActiveSession, setActiveTask, onOpenChange } = opts;
  store.getState().setActiveWorkspace(newWorkspaceId);
  const generation = store.getState().workspaceContextGeneration;
  const requestId = generateUUID();
  const overviewRead = store.getState().beginTaskOverviewRead?.();
  store
    .getState()
    .setWorkspaceContextRead(
      "workflows",
      newWorkspaceId,
      generation,
      "pending",
      undefined,
      requestId,
    );
  store.setState((state) => ({ ...state, kanban: { ...state.kanban, isLoading: true } }));
  try {
    const workflowsResponse = await listWorkflows(newWorkspaceId, {
      cache: "no-store",
      includeHidden: true,
    });
    if (!isCurrentWorkspaceContext(store.getState(), newWorkspaceId, generation)) return;
    const newWorkspaceWorkflows = workflowsResponse.workflows ?? [];
    const firstWorkflow = newWorkspaceWorkflows.find((w) => !w.hidden);
    if (!firstWorkflow) {
      store
        .getState()
        .setWorkspaceContextRead(
          "workflows",
          newWorkspaceId,
          generation,
          "success",
          undefined,
          requestId,
        );
      store.setState((state) => ({ ...state, kanban: { ...state.kanban, isLoading: false } }));
      return;
    }
    const snapshot = await fetchWorkflowSnapshot(firstWorkflow.id);
    if (!isCurrentWorkspaceContext(store.getState(), newWorkspaceId, generation)) return;
    const kanban = reconcileMobileSnapshot(
      store.getState(),
      mapSnapshotToKanban(snapshot, firstWorkflow.id),
      overviewRead,
    );
    if (!kanban) return;
    const taskWorkflowCoverage = reconcileTaskWorkflowCoverage(
      store.getState(),
      workflowsResponse.task_workflow_coverage,
      overviewRead,
    );
    if (overviewRead) store.getState().finishTaskOverviewRead(overviewRead);
    store
      .getState()
      .setWorkspaceContextRead(
        "workflows",
        newWorkspaceId,
        generation,
        "success",
        undefined,
        requestId,
      );
    store.setState((state) => ({
      ...state,
      workflows: {
        ...state.workflows,
        items: [
          ...state.workflows.items.filter(
            (w: { workspaceId: string }) => w.workspaceId !== newWorkspaceId,
          ),
          ...newWorkspaceWorkflows.map(mapWorkflowItem),
        ],
        activeId: firstWorkflow.id,
        taskWorkflowCoverage,
      },
      kanban,
      kanbanMulti: {
        ...state.kanbanMulti,
        snapshots: {
          ...state.kanbanMulti.snapshots,
          [firstWorkflow.id]: { ...kanban, workflowName: firstWorkflow.name },
        },
      },
    }));
    const mostRecentTask = sortByUpdatedAtDesc(
      kanban.tasks.map((task) => ({ id: task.id, updated_at: task.updatedAt })),
    )[0];
    if (mostRecentTask) {
      const sessions = await loadWorkspaceTaskSessions(loadTaskSessionsForTask, mostRecentTask.id);
      if (!isCurrentWorkspaceContext(store.getState(), newWorkspaceId, generation)) return;
      const mostRecentSession = sortByUpdatedAtDesc(sessions)[0];
      if (mostRecentSession) {
        setActiveSession(mostRecentTask.id, mostRecentSession.id);
      } else {
        setActiveTask(mostRecentTask.id);
      }
      opts.navigate(mostRecentTask.id);
    }
    onOpenChange(false);
  } catch (error) {
    console.error("Failed to switch workspace:", error);
    const state = store.getState();
    if (!isCurrentWorkspaceContext(state, newWorkspaceId, generation)) return;
    state.setWorkspaceContextRead(
      "workflows",
      newWorkspaceId,
      generation,
      classifyWorkspaceContextReadError(error),
      retryAfterMilliseconds(error),
      requestId,
    );
    store.setState((current) => ({
      ...current,
      kanban: { ...current.kanban, isLoading: false },
    }));
  } finally {
    if (overviewRead) store.getState().finishTaskOverviewRead(overviewRead);
  }
}

function mapTaskRepositories(
  repositories: Task["repositories"],
): KanbanState["tasks"][number]["repositories"] {
  return repositories?.map((r) => ({
    id: r.id,
    repository_id: r.repository_id,
    base_branch: r.base_branch,
    checkout_branch: r.checkout_branch,
    branch_policy_id: r.branch_policy_id,
    branch_policy_name: r.branch_policy_name,
    branch_policy_base_branch: r.branch_policy_base_branch,
    branch_policy_branch_template: r.branch_policy_branch_template,
    branch_policy_pull_request_target: r.branch_policy_pull_request_target,
    position: r.position,
  }));
}

function mergeSessionFields(
  task: Task,
  existing: KanbanState["tasks"][number] | undefined,
  taskSessionId: string | null,
) {
  return {
    primarySessionId: resolvePrimarySessionId(task, existing, taskSessionId),
    primarySessionState: resolvePrimarySessionState(task, existing),
    primarySessionPendingAction: resolvePrimarySessionPendingAction(task, existing),
    taskPendingAction: resolveTaskPendingAction(task, existing),
    sessionCount: resolveSessionCount(task, existing, taskSessionId),
    reviewStatus: resolveReviewStatus(task, existing),
  };
}

function resolveTaskPendingAction(task: Task, existing: KanbanState["tasks"][number] | undefined) {
  if ("task_pending_action" in task) return task.task_pending_action ?? undefined;
  return existing?.taskPendingAction ?? undefined;
}

function resolvePrimarySessionId(
  task: Task,
  existing: KanbanState["tasks"][number] | undefined,
  taskSessionId: string | null,
) {
  return taskSessionId ?? task.primary_session_id ?? existing?.primarySessionId ?? undefined;
}

function resolvePrimarySessionState(
  task: Task,
  existing: KanbanState["tasks"][number] | undefined,
) {
  return task.primary_session_state ?? existing?.primarySessionState ?? undefined;
}

function resolvePrimarySessionPendingAction(
  task: Task,
  existing: KanbanState["tasks"][number] | undefined,
) {
  if ("primary_session_pending_action" in task) {
    return task.primary_session_pending_action ?? undefined;
  }
  return existing?.primarySessionPendingAction ?? undefined;
}

function resolveSessionCount(
  task: Task,
  existing: KanbanState["tasks"][number] | undefined,
  taskSessionId: string | null,
) {
  return task.session_count ?? existing?.sessionCount ?? (taskSessionId ? 1 : undefined);
}

function resolveReviewStatus(task: Task, existing: KanbanState["tasks"][number] | undefined) {
  return task.review_status ?? existing?.reviewStatus ?? undefined;
}

/**
 * Build the kanban-store representation of a task for an upsert. Session-
 * derived fields (primarySessionId, sessionCount, etc.) fall through new
 * DTO → existing entry → meta.taskSessionId — that way an "edit" call doesn't
 * wipe sessions the existing entry carried, and "create with session" still
 * sets the primary correctly.
 */
function buildKanbanTaskUpsert(
  task: Task,
  existing: KanbanState["tasks"][number] | undefined,
  meta: { taskSessionId?: string | null } | undefined,
): KanbanState["tasks"][number] {
  const taskSessionId = meta?.taskSessionId ?? null;
  return {
    id: task.id,
    workspaceId: task.workspace_id,
    parentTaskId: task.parent_id ?? undefined,
    workspaceMode: workspaceModeFromMetadata(task.metadata),
    workflowId: task.workflow_id,
    workflowStepId: task.workflow_step_id,
    title: task.title,
    description: task.description,
    flagNote: task.flag_note ?? existing?.flagNote,
    position: task.position ?? 0,
    state: task.state,
    priority: task.priority,
    origin: task.origin,
    repositoryId: task.repositories?.[0]?.repository_id ?? undefined,
    repositories: mapTaskRepositories(task.repositories),
    updatedAt: task.updated_at,
    ...mergeSessionFields(task, existing, taskSessionId),
    primaryExecutorId: task.primary_executor_id ?? undefined,
    primaryExecutorProfileId: task.primary_executor_profile_id ?? undefined,
    primaryExecutorType: task.primary_executor_type ?? undefined,
    primaryExecutorName: task.primary_executor_name ?? undefined,
    isRemoteExecutor: task.is_remote_executor ?? false,
  };
}

function useWorkspaceAndTaskCreatedActions(opts: SheetNavOptions) {
  const {
    navigate,
    workspaceId,
    store,
    loadTaskSessionsForTask,
    setActiveSession,
    setActiveTask,
    onOpenChange,
  } = opts;

  const handleWorkspaceChange = useCallback(
    async (newWorkspaceId: string) => {
      if (newWorkspaceId === workspaceId) return;
      await switchWorkspace(newWorkspaceId, {
        navigate,
        workspaceId,
        store,
        loadTaskSessionsForTask,
        setActiveSession,
        setActiveTask,
        onOpenChange,
      });
    },
    // Spread the individual fields rather than the `opts` object so callers
    // re-passing a fresh literal each render don't defeat memoization.
    [
      workspaceId,
      store,
      loadTaskSessionsForTask,
      setActiveSession,
      setActiveTask,
      onOpenChange,
      navigate,
    ],
  );

  const handleTaskCreated = useCallback(
    (
      task: Task,
      _mode: "create" | "edit",
      meta?: { taskSessionId?: string | null; autoFocus?: boolean },
    ) => {
      store.setState((state) => {
        if (state.kanban.workflowId !== task.workflow_id) return state;
        const existing = state.kanban.tasks.find(
          (item: KanbanState["tasks"][number]) => item.id === task.id,
        );
        const nextTask = buildKanbanTaskUpsert(task, existing, meta);
        return {
          ...state,
          kanban: {
            ...state.kanban,
            tasks: state.kanban.tasks.some(
              (item: KanbanState["tasks"][number]) => item.id === task.id,
            )
              ? state.kanban.tasks.map((item: KanbanState["tasks"][number]) =>
                  item.id === task.id ? nextTask : item,
                )
              : [...state.kanban.tasks, nextTask],
          },
        };
      });
      if (meta?.autoFocus === false) {
        onOpenChange(false);
        return;
      }
      setActiveTask(task.id);
      if (meta?.taskSessionId) {
        setActiveSession(task.id, meta.taskSessionId);
      }
      navigate(task.id);
      onOpenChange(false);
    },
    [store, setActiveTask, setActiveSession, onOpenChange, navigate],
  );

  return { handleWorkspaceChange, handleTaskCreated };
}

type SheetActionErrorHandlers = {
  onStart?: () => void;
  onError?: (message: string) => void;
};

function useSheetDeleteActions(
  store: ReturnType<typeof useAppStoreApi>,
  runTaskRemoval: ReturnType<typeof useTaskRemoval>["runTaskRemoval"],
  handlers?: SheetActionErrorHandlers,
) {
  const { t } = useTranslation();
  const { deleteTaskById } = useTaskActions();
  const onStart = handlers?.onStart;
  const onError = handlers?.onError;
  const [deletingTask, setDeletingTask] = useState<{
    id: string;
    title: string;
    executorType?: string | null;
  } | null>(null);
  const [isDeleting, setIsDeleting] = useState(false);

  const handleDeleteTask = useCallback(
    (taskId: string) => {
      onStart?.();
      const state = store.getState();
      const task = findSheetTask(state, taskId);
      setDeletingTask({
        id: taskId,
        title: task?.title ?? t("task:thisTask"),
        executorType: task?.primaryExecutorType,
      });
    },
    [store, t, onStart],
  );

  const handleDeleteConfirm = useCallback(
    async (opts?: TaskActionOptions) => {
      if (!deletingTask || isDeleting) return;
      const taskId = deletingTask.id;
      setIsDeleting(true);
      try {
        await runTaskRemoval(
          "delete",
          { taskId, mutate: () => deleteTaskById(taskId, opts) },
          { cascade: opts?.cascade },
        );
      } catch (error) {
        console.error("Failed to delete task:", error);
        const titleKey = taskRemovalFailureTitleKey("delete", error);
        if (titleKey) onError?.(t(titleKey));
      } finally {
        setIsDeleting(false);
        setDeletingTask(null);
      }
    },
    [deletingTask, isDeleting, deleteTaskById, runTaskRemoval, onError, t],
  );

  const deletingTaskId = isDeleting ? (deletingTask?.id ?? null) : null;

  return {
    deletingTaskId,
    deletingTask,
    setDeletingTask,
    isDeleting,
    handleDeleteTask,
    handleDeleteConfirm,
  };
}

/**
 * Re-parent via drag: runs the same composite nest operation the context menu
 * uses, resolving the workflow from the snapshot keys.
 */
function useSheetNestTask(pageTasks: readonly TaskSwitcherItem[]) {
  return useNestTaskByDrag(pageTasks);
}

export function useSheetArchiveActions(
  store: ReturnType<typeof useAppStoreApi>,
  archiveAndSwitch: ReturnType<typeof useArchiveAndSwitchTask>,
  workspaceId: string | null,
  handlers?: SheetActionErrorHandlers,
) {
  const { t } = useTranslation();
  const onStart = handlers?.onStart;
  const onError = handlers?.onError;
  const [archivingTask, setArchivingTask] = useState<{
    id: string;
    title: string;
    executorType?: string | null;
  } | null>(null);
  const pendingRemovalTaskIds = usePendingTaskRemovalIds(store, workspaceId);
  // Each confirmation target reads its own accepted operation, so finishing
  // another archive cannot clear this dialog's busy state.
  const isArchiving = archivingTask !== null && pendingRemovalTaskIds.has(archivingTask.id);

  const runArchive = useCallback(
    async (taskId: string, opts?: TaskActionOptions) => {
      try {
        await archiveAndSwitch(taskId, opts);
      } catch (error) {
        console.error("Failed to archive task:", error);
        const titleKey = taskRemovalFailureTitleKey("archive", error);
        if (titleKey) onError?.(t(titleKey));
      } finally {
        setArchivingTask((current) => (current?.id === taskId ? null : current));
      }
    },
    [archiveAndSwitch, onError, t],
  );

  const handleArchiveTask = useCallback(
    (taskId: string, opts?: TaskActionOptions) => {
      onStart?.();
      if (opts) {
        void runArchive(taskId, opts);
        return;
      }
      const task = findSheetTask(store.getState(), taskId);
      setArchivingTask({
        id: taskId,
        title: task?.title ?? t("task:thisTask"),
        executorType: task?.primaryExecutorType,
      });
    },
    [runArchive, store, t, onStart],
  );

  const handleArchiveConfirm = useCallback(
    async (opts?: TaskActionOptions) => {
      if (!archivingTask) return;
      await runArchive(archivingTask.id, opts);
    },
    [archivingTask, runArchive],
  );

  return {
    handleArchiveTask,
    archivingTask,
    setArchivingTask,
    isArchiving,
    handleArchiveConfirm,
  };
}

function useSheetActionError(surfaceOpen: boolean) {
  const { toast } = useToast();
  const [actionError, setActionError] = useState<string | null>(null);
  const surfaceOpenRef = useRef(surfaceOpen);
  const clearActionError = useCallback(() => setActionError(null), []);
  const reportActionError = useCallback(
    (message: string) => {
      if (surfaceOpenRef.current) {
        setActionError(message);
        return;
      }
      toast({ title: message, variant: "error" });
    },
    [toast],
  );
  useEffect(() => {
    surfaceOpenRef.current = surfaceOpen;
    if (!surfaceOpen) setActionError(null);
    return () => {
      surfaceOpenRef.current = false;
    };
  }, [surfaceOpen]);
  const handlers = useMemo(
    () => ({ onStart: clearActionError, onError: reportActionError }),
    [clearActionError, reportActionError],
  );
  return { actionError, clearActionError, handlers };
}

export function useSheetActions(
  workspaceId: string | null,
  onOpenChange: (open: boolean) => void,
  selection: TaskSheetSelectionController,
  options: {
    navigate?: (taskId: string, sessionId?: string) => void;
    pageTasks?: readonly TaskSwitcherItem[];
    surfaceOpen?: boolean;
    refreshTasks?: () => void;
  } = {},
) {
  const { navigate, pageTasks = [], surfaceOpen = true, refreshTasks } = options;
  const router = useRouter();
  const {
    actionError,
    clearActionError,
    handlers: actionErrorHandlers,
  } = useSheetActionError(surfaceOpen);
  const navigateTask = useCallback(
    (taskId: string, sessionId?: string) => {
      if (navigate) {
        navigate(taskId, sessionId);
        return;
      }
      router.replace(linkToTask(taskId, { sessionId }));
    },
    [navigate, router],
  );
  const setActiveTask = useAppStore((state) => state.setActiveTask);
  const setActiveSession = useAppStore((state) => state.setActiveSession);
  const store = useAppStoreApi();
  const archiveAndSwitch = useArchiveAndSwitchTask();
  const archiveActions = useSheetArchiveActions(
    store,
    archiveAndSwitch,
    workspaceId,
    actionErrorHandlers,
  );
  const { runTaskRemoval, loadTaskSessionsForTask } = useTaskRemoval({ store });
  const deleteActions = useSheetDeleteActions(store, runTaskRemoval, actionErrorHandlers);
  const unarchiveActions = useSheetUnarchiveActions(refreshTasks);
  const detachActions = useTaskDetachDialog(store, pageTasks);
  const handleNestTask = useSheetNestTask(pageTasks);
  const handleSelectTask = useCallback(
    (taskId: string) => {
      const state = store.getState();
      selectTaskFromSheet({
        taskId,
        selectionController: selection,
        task: findSheetTask(state, taskId),
        state: {
          lastSessionByTaskId: state.tasks.lastSessionByTaskId,
          environmentIdBySessionId: state.environmentIdBySessionId,
          taskSessionsById: state.taskSessions.items,
        },
        setActiveTask,
        setActiveSession,
        loadTaskSessionsForTask,
        getTaskPendingSnapshot: (selectedTaskId) => {
          const selectedTask = findSheetTask(store.getState(), selectedTaskId);
          return selectedTask ? taskPendingSelectionSnapshot(selectedTask) : undefined;
        },
        navigate: navigateTask,
        onOpenChange,
      });
    },
    [
      loadTaskSessionsForTask,
      setActiveSession,
      setActiveTask,
      store,
      onOpenChange,
      selection,
      navigateTask,
    ],
  );

  const { handleWorkspaceChange, handleTaskCreated } = useWorkspaceAndTaskCreatedActions({
    navigate: navigateTask,
    workspaceId,
    store,
    loadTaskSessionsForTask,
    setActiveSession,
    setActiveTask,
    onOpenChange,
  });

  return {
    handleSelectTask,
    ...archiveActions,
    ...unarchiveActions,
    handleWorkspaceChange,
    handleTaskCreated,
    handleNestTask,
    ...deleteActions,
    ...detachActions,
    actionError,
    clearActionError,
  };
}

function useSheetUnarchiveActions(refreshTasks?: () => void) {
  const { pendingTaskIds: unarchivingTaskIds, unarchive } = useUnarchiveTask();
  const handleUnarchiveTask = useCallback(
    (taskId: string) => {
      void unarchive(taskId, (settledTaskId, isActive) => {
        refreshTasks?.();
        if (isActive) announceTaskUnarchived(settledTaskId);
      });
    },
    [refreshTasks, unarchive],
  );
  return { handleUnarchiveTask, unarchivingTaskIds };
}
