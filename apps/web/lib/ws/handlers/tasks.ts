import { sidebarTaskPageCache } from "@/lib/sidebar/sidebar-task-page-cache";
import type { StoreApi } from "zustand";
import { retireSessionReads } from "@/lib/state/session-read-coordinator";
import { invalidateTaskSessionMembership } from "@/lib/state/task-session-reads";
import { createDebugLogger, isDebug } from "@/lib/debug/log";
import type { AppState } from "@/lib/state/store";
import type { WsHandlers } from "@/lib/ws/handlers/types";
import { cleanupTaskStorage } from "@/lib/local-storage";
import { removeRecentTask } from "@/lib/recent-tasks";
import { useContextFilesStore } from "@/lib/state/context-files-store";
import { toKanbanTask } from "@/lib/kanban/map-task";
import { sessionId as toSessionId } from "@/lib/types/http";
import { hasPayloadField, mergeTaskUpdate } from "@/lib/ws/handlers/task-merge";
import { syncQuickChatFromTaskEvent } from "@/lib/ws/handlers/quick-chat";
import {
  archivedTaskWorkspaceId,
  bumpSidebarTaskQueryRevision,
  findArchivedTaskInCache,
  removeTaskFromActiveKanbans,
  removeTaskFromBothKanbans,
  type KanbanTask,
  type TaskEventPayload,
} from "@/lib/ws/handlers/task-archive-cache";
import {
  clearDeletedTaskWalkthrough,
  clearRemovedTaskSelection,
  redirectAwayFromRemovedTask,
  removedTaskRedirectHref,
} from "@/lib/ws/handlers/task-lifecycle-side-effects";
import {
  forgetTaskRunningFlag,
  removeArchivedTaskFromCache,
  taskRunningFlagChanged,
  updateTaskStatusSummaryInBothKanbans,
} from "@/lib/ws/handlers/task-status-summary";
import { taskRemovalOwnsDepartureForTask } from "@/lib/state/task-removal";
import { publishAgentProjectTaskEvent } from "@/lib/ws/handlers/agent-project-events";
import { applyTaskOverviewEvent, applyTaskOverviewPatch } from "./task-overview";
import {
  admitTaskEvent,
  invalidateTaskMembership,
  retireTaskMembership,
  type MembershipReconcileOutcome,
} from "./task-transfer";
import { forgetTaskAutomation } from "./task-transfer-automation";
import { taskOverviewPatch } from "@/lib/state/slices/task-overview-patch";
import { followUpdatedTaskPrimary } from "./task-primary-focus";
import { findTaskInState } from "./task-lookup";
const lifecycleDebug = createDebugLogger("task-lifecycle:ws");

function upsertTask(
  tasks: KanbanTask[],
  nextTask: KanbanTask,
  payload: TaskEventPayload,
): KanbanTask[] {
  const existing = tasks.find((task) => task.id === nextTask.id);
  const incoming = existing ? { ...existing, ...taskOverviewPatch(payload) } : nextTask;
  const merged = mergeTaskUpdate(existing, incoming, payload);
  return existing
    ? tasks.map((task) => (task.id === nextTask.id ? merged : task))
    : [...tasks, merged];
}

function upsertMultiTask(
  state: AppState,
  workflowId: string,
  task: KanbanTask,
  payload: TaskEventPayload,
): AppState {
  const snapshot = state.kanbanMulti.snapshots[workflowId];
  if (!snapshot) {
    const workflowName =
      state.workflows?.items.find((item) => item.id === workflowId)?.name ?? workflowId;
    return {
      ...state,
      kanbanMulti: {
        ...state.kanbanMulti,
        snapshots: {
          ...state.kanbanMulti.snapshots,
          [workflowId]: {
            workflowId,
            workflowName,
            steps: [],
            tasks: upsertTask([], task, payload),
            isPlaceholder: true,
          },
        },
      },
    };
  }
  return {
    ...state,
    kanbanMulti: {
      ...state.kanbanMulti,
      snapshots: {
        ...state.kanbanMulti.snapshots,
        [workflowId]: {
          ...snapshot,
          tasks: upsertTask(snapshot.tasks, task, payload),
        },
      },
    },
  };
}

/** Upsert a task in both single-kanban and multi-kanban snapshots. */
function upsertTaskInBothKanbans(
  state: AppState,
  wfId: string,
  payload: TaskEventPayload,
): AppState {
  // Skip ephemeral tasks - they should never be added to kanban
  if (
    payload.is_ephemeral ||
    (payload.workspace_id &&
      state.workspaces?.activeId &&
      payload.workspace_id !== state.workspaces.activeId)
  ) {
    return state;
  }

  const nextTask = toKanbanTask(payload);
  let next = applyTaskOverviewEvent(state, payload);

  if (state.kanban.workflowId === wfId) {
    next = {
      ...next,
      kanban: { ...next.kanban, tasks: upsertTask(next.kanban.tasks, nextTask, payload) },
    };
  }

  next = upsertMultiTask(next, wfId, nextTask, payload);

  return next;
}

function taskEventIdForLog(payload: TaskEventPayload): string {
  return payload.task_id ?? payload.id ?? "";
}

function valueForLog(value: string | null | undefined): string {
  return value ?? "-";
}

function payloadPrimaryStateForLog(payload: TaskEventPayload): string {
  if (payload.primary_session_state === undefined) return "-";
  return payload.primary_session_state ?? "null";
}

function taskStateForLog(task: KanbanTask | undefined): string {
  return task?.state ?? "-";
}

function taskPrimaryStateForLog(task: KanbanTask | undefined): string {
  return task?.primarySessionState ?? "-";
}

export function didPreservePrimaryState(
  payload: TaskEventPayload,
  beforeTask: KanbanTask | undefined,
  afterTask: KanbanTask | undefined,
): boolean {
  if (payload.primary_session_state !== undefined) return false;
  const previousPrimaryState = beforeTask?.primarySessionState;
  if (previousPrimaryState === undefined) return false;
  return previousPrimaryState === afterTask?.primarySessionState;
}

function logTaskMerge(
  action: "task.created" | "task.updated" | "task.state_changed",
  beforeState: AppState,
  afterState: AppState,
  payload: TaskEventPayload,
): void {
  if (!isDebug()) return;
  const taskId = taskEventIdForLog(payload);
  const beforeTask = findTaskInState(beforeState, taskId);
  const afterTask = findTaskInState(afterState, taskId);
  lifecycleDebug(`${action} merge`, {
    task_id: taskId,
    payloadState: valueForLog(payload.state),
    payloadPrimarySessionId: valueForLog(payload.primary_session_id),
    payloadPrimarySessionState: payloadPrimaryStateForLog(payload),
    beforeTaskState: taskStateForLog(beforeTask),
    beforeTaskPrimaryState: taskPrimaryStateForLog(beforeTask),
    afterTaskState: taskStateForLog(afterTask),
    afterTaskPrimaryState: taskPrimaryStateForLog(afterTask),
    preservedPrimaryState: didPreservePrimaryState(payload, beforeTask, afterTask),
  });
}

function upsertArchivedTaskInCache(
  state: AppState,
  payload: TaskEventPayload,
  resolvedWorkspaceId?: string,
): AppState {
  const workspaceId = resolvedWorkspaceId ?? archivedTaskWorkspaceId(state, payload);
  if (!workspaceId || payload.is_ephemeral) return state;
  const task = { ...toKanbanTask(payload), workspaceId, isArchived: true };
  const sidebarArchivedTasks = state.sidebarArchivedTasks ?? {
    itemsByWorkspaceId: {},
    loadedByWorkspaceId: {},
    loadingByWorkspaceId: {},
    errorByWorkspaceId: {},
    revisionByWorkspaceId: {},
  };
  const items = sidebarArchivedTasks.itemsByWorkspaceId[workspaceId] ?? [];
  const existing = items.find((item) => item.id === task.id);
  const next = existing
    ? {
        ...state,
        sidebarArchivedTasks: {
          ...sidebarArchivedTasks,
          itemsByWorkspaceId: {
            ...sidebarArchivedTasks.itemsByWorkspaceId,
            [workspaceId]: items.map((item) =>
              item.id === task.id
                ? mergeTaskUpdate(item, { ...item, ...taskOverviewPatch(payload) }, payload)
                : item,
            ),
          },
        },
      }
    : state;
  return next;
}

type TaskUpdatedMessage = Parameters<NonNullable<WsHandlers["task.updated"]>>[0];
type TaskCreatedMessage = Parameters<NonNullable<WsHandlers["task.created"]>>[0];
type TaskStateChangedMessage = Parameters<NonNullable<WsHandlers["task.state_changed"]>>[0];
type TaskUpsertMessage = TaskCreatedMessage | TaskStateChangedMessage;
type TaskUpsertAction = "task.created" | "task.state_changed";

type TaskUpdatedCacheContext = {
  state: AppState;
  taskId: string;
  workflowId: string;
  oldWorkflowId?: string | null;
  payload: TaskEventPayload;
  isArchivedUpdate: boolean;
  partialArchivedTask?: KanbanTask;
  archivedAt?: string | null;
  archivedWorkspaceId?: string;
};

function applyTaskUpdatedCache({
  state,
  taskId,
  workflowId,
  oldWorkflowId,
  payload,
  isArchivedUpdate,
  partialArchivedTask,
  archivedAt,
  archivedWorkspaceId,
}: TaskUpdatedCacheContext): AppState {
  let next = isArchivedUpdate ? applyTaskOverviewEvent(state, payload) : state;

  if (isArchivedUpdate) {
    next =
      partialArchivedTask && !archivedAt
        ? removeTaskFromActiveKanbans(next, taskId)
        : removeTaskFromBothKanbans(next, taskId);
  }

  if (isArchivedUpdate) {
    const archivedState = upsertArchivedTaskInCache(next, payload, archivedWorkspaceId);
    return archivedAt ? clearRemovedTaskSelection(archivedState, taskId) : archivedState;
  }

  if (oldWorkflowId && oldWorkflowId !== workflowId) {
    next = removeTaskFromBothKanbans(next, taskId);
  }

  return upsertTaskInBothKanbans(removeArchivedTaskFromCache(next, taskId), workflowId, payload);
}

type TaskUpdatedArchiveContext = {
  archivedAt?: string | null;
  partialArchivedTask?: KanbanTask;
  isArchivedUpdate: boolean;
  archivedWorkspaceId?: string;
};

function getTaskUpdatedArchiveContext(
  state: AppState,
  payload: TaskEventPayload,
  taskId: string,
): TaskUpdatedArchiveContext {
  const hasArchivedAt = hasPayloadField(payload, "archived_at");
  const archivedAt = payload.archived_at;
  const partialArchivedTask = !hasArchivedAt ? findArchivedTaskInCache(state, taskId) : undefined;
  const isArchivedUpdate = Boolean(archivedAt || partialArchivedTask);
  const archivedWorkspaceId = archivedAt
    ? archivedTaskWorkspaceId(state, payload)
    : partialArchivedTask?.workspaceId;
  return { archivedAt, partialArchivedTask, isArchivedUpdate, archivedWorkspaceId };
}

function removeArchivedTaskSideEffects(store: StoreApi<AppState>, taskId: string): void {
  removeRecentTask(taskId);
  const state = store.getState();
  state.removeTaskFromSidebarPrefs(taskId);
  state.setOfficeRefetchTrigger("tasks");
}

/** Applies an accepted canonical task row through the ordinary update path. */
function applyCanonicalTask(store: StoreApi<AppState>, payload: TaskEventPayload): void {
  handleTaskUpdated(store, { payload } as unknown as TaskUpdatedMessage);
}

/**
 * Reconciles one task's active-workspace membership from a canonical read.
 * Settles after the accepted result (or a superseding one) is applied, and reports
 * "pending" when a transient read left a retry scheduled.
 */
export function reconcileTaskMembership(
  store: StoreApi<AppState>,
  taskId: string,
): Promise<MembershipReconcileOutcome> {
  return invalidateTaskMembership(store, taskId, applyCanonicalTask);
}
function handleTaskUpdated(store: StoreApi<AppState>, message: TaskUpdatedMessage): void {
  // Ephemeral tasks never reach the Kanban board, but quick chats are shared
  // across devices — mirror them into the tab strip before bailing out.
  if (message.payload.is_ephemeral) {
    syncQuickChatFromTaskEvent(store, message.payload);
    return;
  }

  // Capture the previous primary session id BEFORE the upsert so we can
  // detect a primary-session swap (e.g. workflow profile switch reusing a
  // different session) and follow focus to the new primary.
  const beforeState = store.getState();
  const taskId = message.payload.task_id;
  const localRemovalOwnsDeparture = taskRemovalOwnsDepartureForTask(
    beforeState.taskRemoval,
    taskId,
  );
  const previousPrimary = findTaskInState(beforeState, taskId)?.primarySessionId ?? null;
  const { archivedAt, partialArchivedTask, isArchivedUpdate, archivedWorkspaceId } =
    getTaskUpdatedArchiveContext(beforeState, message.payload, taskId);

  if (archivedAt) {
    removeArchivedTaskSideEffects(store, taskId);
  }

  store.setState((state) =>
    bumpSidebarTaskQueryRevision(
      applyTaskUpdatedCache({
        state,
        taskId,
        workflowId: message.payload.workflow_id,
        oldWorkflowId: message.payload.old_workflow_id,
        payload: message.payload,
        isArchivedUpdate,
        partialArchivedTask,
        archivedAt,
        archivedWorkspaceId,
      }),
      message.payload.workspace_id ??
        archivedTaskWorkspaceId(state, message.payload) ??
        state.workspaces?.activeId ??
        undefined,
    ),
  );

  store.getState().reconcileWorkflowSessionFocus?.(taskId);

  if (archivedAt) {
    if (!localRemovalOwnsDeparture) redirectAwayFromRemovedTask(taskId);
    return;
  }

  logTaskMerge("task.updated", beforeState, store.getState(), message.payload);
  followUpdatedTaskPrimary(store, taskId, previousPrimary);
}

function handleTaskUpsert(
  action: TaskUpsertAction,
  store: StoreApi<AppState>,
  message: TaskUpsertMessage,
): void {
  // See handleTaskUpdated: off the board, but still a quick-chat tab.
  if (message.payload.is_ephemeral) {
    syncQuickChatFromTaskEvent(store, message.payload);
    return;
  }

  const beforeState = store.getState();
  const previousPrimary =
    action === "task.state_changed"
      ? (findTaskInState(beforeState, message.payload.task_id)?.primarySessionId ?? null)
      : null;
  store.setState((state) =>
    bumpSidebarTaskQueryRevision(
      upsertTaskInBothKanbans(state, message.payload.workflow_id, message.payload),
      message.payload.workspace_id ??
        archivedTaskWorkspaceId(state, message.payload) ??
        state.workspaces?.activeId ??
        undefined,
    ),
  );
  logTaskMerge(action, beforeState, store.getState(), message.payload);
  store.getState().reconcileWorkflowSessionFocus?.(message.payload.task_id);
  followUpdatedTaskPrimary(
    store,
    message.payload.task_id,
    previousPrimary,
    action === "task.created",
  );
}

/** Setup task links have their own list, so a deleted setup task must leave it too. */
function refreshSetupTaskLinks(store: StoreApi<AppState>, taskId: string): void {
  const lists = Object.values(store.getState().environmentSetup?.tasksByWorkspaceId ?? {});
  if (!lists.some((list) => list.items.some((task) => task.task_id === taskId))) return;
  store.getState().invalidateEnvironmentSetupTasks();
}

type TaskDeletedMessage = Parameters<NonNullable<WsHandlers["task.deleted"]>>[0];

function handleTaskDeleted(store: StoreApi<AppState>, message: TaskDeletedMessage): void {
  const deletedId = message.payload.task_id;
  retireTaskMembership(store, deletedId);
  forgetTaskRunningFlag(store, deletedId);
  refreshSetupTaskLinks(store, deletedId);
  const currentState = store.getState();
  currentState.cancelWorkflowSessionFocus?.({ taskId: deletedId });
  removeRecentTask(deletedId);
  // A quick chat closed on another device must not linger here as a tab
  // pointing at a task the backend already deleted.
  store.getState().removeQuickChatSessionsForTask(deletedId);

  const sessionIds = Array.from(
    new Set([
      ...(currentState.taskSessionsByTask.itemsByTaskId[deletedId] ?? []).map(
        (session) => session.id,
      ),
      ...Object.values(currentState.taskSessions?.items ?? {})
        .filter((session) => session.task_id === deletedId)
        .map((session) => session.id),
    ]),
  );
  const task = currentState.kanban.tasks.find((t) => t.id === deletedId);
  if (task?.primarySessionId) {
    const primaryId = toSessionId(task.primarySessionId);
    if (!sessionIds.includes(primaryId)) {
      sessionIds.push(primaryId);
    }
  }
  const envIds = Array.from(
    new Set(
      sessionIds
        .map((sid) => currentState.environmentIdBySessionId[sid])
        .filter((eid): eid is string => Boolean(eid)),
    ),
  );
  cleanupTaskStorage(deletedId, sessionIds, envIds);
  // Remove the deleted task before the next sidebar preference PATCH.
  currentState.removeTaskFromSidebarPrefs(deletedId);
  invalidateTaskSessionMembership(store, deletedId);
  for (const sid of sessionIds) {
    retireSessionReads(store, sid);
    useContextFilesStore.getState().clearSession(sid);
    currentState.clearQueueStatus?.(sid);
    currentState.removeTaskSession?.(deletedId, sid, { confirmed: true });
  }

  const wasActive = currentState.tasks.activeTaskId === deletedId;

  store.setState((state) =>
    bumpSidebarTaskQueryRevision(
      clearDeletedTaskWalkthrough(
        clearRemovedTaskSelection(
          removeTaskFromBothKanbans(
            applyTaskOverviewPatch(state, deletedId, null, message.payload.workspace_id),
            deletedId,
          ),
          deletedId,
        ),
        deletedId,
      ),
      message.payload.workspace_id ??
        archivedTaskWorkspaceId(state, message.payload) ??
        state.workspaces?.activeId ??
        undefined,
    ),
  );

  sidebarTaskPageCache(store).removeTasks(new Set([deletedId]));

  // Capture the route match before any redirect mutates the pathname. This
  // covers a fresh load where the browser is parked on the task's route
  // but TaskPageContent hasn't hydrated `activeTaskId` yet, so `wasActive`
  // is still false.
  const onDeletedRoute =
    typeof window !== "undefined" &&
    removedTaskRedirectHref(window.location.pathname, deletedId) !== null;

  // Only react to genuine auto-deletions, which the backend tags with a
  // reason (e.g. a review task whose PR was approved). User-initiated deletes
  // carry no reason: their local delete flow (useTaskRemoval) owns
  // navigation by switching to the next task, so redirecting here would
  // preempt it and strand the user on the home route. For auto-deletions we
  // move off the now-dead route (helper is route-guarded) and explain why.
  if (message.payload.reason && (wasActive || onDeletedRoute)) {
    redirectAwayFromRemovedTask(deletedId);
    store.getState().setTaskDeletedNotification({
      taskId: deletedId,
      title: message.payload.title,
      reason: message.payload.reason,
    });
  }
}

function taskCountsVisible(payload: TaskEventPayload): boolean {
  return (
    !payload.is_ephemeral &&
    payload.origin !== "automation_run" &&
    payload.origin !== "office_agent_chat"
  );
}

type TransferTaskPayload = TaskEventPayload & {
  transfer_operation_id?: string;
  source_workspace_id?: string;
};

function taskTransferWorkspaceIds(payload: TaskEventPayload): string[] {
  const transfer = payload as TransferTaskPayload;
  if (!transfer.transfer_operation_id) return [];
  return [transfer.source_workspace_id, payload.workspace_id].filter(
    (workspaceId): workspaceId is string => Boolean(workspaceId),
  );
}

/** Drops what the transfer of a task made obsolete, in any workspace. */
function invalidateTransferredTask(store: StoreApi<AppState>, payload: TaskEventPayload): boolean {
  const workspaceIds = taskTransferWorkspaceIds(payload);
  if (workspaceIds.length > 0 && payload.task_id) forgetTaskAutomation(store, payload.task_id);
  for (const workspaceId of workspaceIds) invalidateRunningTaskCounts(store, workspaceId);
  return workspaceIds.length > 0;
}

function taskArchiveChangesRunningCounts(state: AppState, payload: TaskEventPayload): boolean {
  if (payload.archived_at) return true;
  const taskId = payload.task_id ?? payload.id;
  if (!taskId) return false;
  return hasPayloadField(payload, "archived_at") && Boolean(findArchivedTaskInCache(state, taskId));
}

function invalidateRunningTaskCounts(store: StoreApi<AppState>, workspaceId?: string): void {
  store.getState().invalidateWorkspaceRunningTaskCounts?.(workspaceId);
}

export function registerTasksHandlers(store: StoreApi<AppState>): WsHandlers {
  return {
    "task.created": (message) => {
      publishAgentProjectTaskEvent(message.payload);
      if (!admitTaskEvent(store, message.payload, applyCanonicalTask)) return;
      handleTaskUpsert("task.created", store, message);
      if (taskCountsVisible(message.payload)) {
        invalidateRunningTaskCounts(store, message.payload.workspace_id);
      }
    },
    "task.updated": (message) => {
      publishAgentProjectTaskEvent(message.payload);
      // A transfer reaches destination readers as task.updated, not the
      // source-only task.deleted marker. Invalidate both sides before
      // admission can turn the event into a deferred canonical read.
      invalidateTransferredTask(store, message.payload);
      const archiveChanged = taskArchiveChangesRunningCounts(store.getState(), message.payload);
      if (archiveChanged && taskCountsVisible(message.payload)) {
        invalidateRunningTaskCounts(store, message.payload.workspace_id);
      }
      if (!admitTaskEvent(store, message.payload, applyCanonicalTask)) return;
      handleTaskUpdated(store, message);
    },
    "task.deleted": (message) => {
      publishAgentProjectTaskEvent(message.payload);
      // A transfer moves the task, it does not delete it: only workspace
      // membership is reconciled, and task-owned data is kept. The transfer
      // marker is not part of the shared task payload type.
      if ("transfer_operation_id" in message.payload && message.payload.transfer_operation_id) {
        void reconcileTaskMembership(store, message.payload.task_id);
        if (!invalidateTransferredTask(store, message.payload)) {
          invalidateRunningTaskCounts(store);
        }
        return;
      }
      handleTaskDeleted(store, message);
      if (taskCountsVisible(message.payload)) {
        invalidateRunningTaskCounts(store, message.payload.workspace_id);
      }
    },
    "task.state_changed": (message) => {
      publishAgentProjectTaskEvent(message.payload);
      if (!admitTaskEvent(store, message.payload, applyCanonicalTask)) return;
      handleTaskUpsert("task.state_changed", store, message);
    },
    "task.status_summary.updated": (message) => {
      const runningChanged = taskRunningFlagChanged(store, message);
      store.setState((state) =>
        updateTaskStatusSummaryInBothKanbans(
          applyTaskOverviewPatch(
            state,
            message.payload.task_id,
            {
              id: message.payload.task_id,
              statusSummary: message.payload.status_summary,
            },
            message.payload.workspace_id,
          ),
          message,
        ),
      );
      if (runningChanged) {
        invalidateRunningTaskCounts(store, message.payload.workspace_id);
      }
    },
  };
}
