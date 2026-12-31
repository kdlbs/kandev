/**
 * Helpers for task selection in the sidebar. Extracted as pure functions so
 * the no-session fallback path can be unit-tested without standing up the
 * dockview runtime.
 */

import type { StoreApi } from "zustand";
import type { AppState } from "@/lib/state/store";
import type { TaskPendingAction, TaskSession } from "@/lib/types/http";
import { performLayoutSwitch, releaseLayoutToDefault } from "@/lib/state/dockview-store";
import { replaceTaskUrl } from "@/lib/links";
import { launchSession } from "@/lib/services/session-launch-service";
import { buildPrepareRequest } from "@/lib/services/session-launch-helpers";
import { createDebugLogger, isDebug } from "@/lib/debug/log";
import { isInputCapableSessionState } from "@/lib/utils/task-pending-input";
import { isAbortError } from "@/lib/utils/abort-error";
import { findTaskInSnapshots } from "@/lib/kanban/find-task";
import { resolveDefaultSessionId } from "@/lib/session/default-session";
import { resolveEntrySessionId } from "@/lib/session/entry-session";
import {
  getLastFocusedSessionId,
  getUnconfirmedLastSessionId,
} from "@/lib/session/last-focused-session";
import { collectPhantomSessionIdsForEnv } from "./dockview-layout-restore";

const debug = createDebugLogger("dockview:task-select");
let taskSelectionSequence = 0;

export type SwitchToSessionFn = (
  taskId: string,
  sessionId: string,
  oldSessionId: string | null | undefined,
  options?: { remember?: boolean },
) => void;

type TaskSessionLoader = (
  taskId: string,
  options?: { force?: boolean; signal?: AbortSignal },
) => Promise<TaskSession[]>;

type PendingTask = {
  taskPendingAction?: TaskPendingAction | null;
  statusSummary?: {
    revision?: number;
    updated_at?: string;
    pending_action?: TaskPendingAction | null;
  } | null;
};

export type TaskPendingSelectionSnapshot = {
  revision: number | null;
  pendingAction: TaskPendingAction | null | undefined;
};

export function taskPendingSelectionMatches(
  initial: TaskPendingSelectionSnapshot,
  current: TaskPendingSelectionSnapshot,
): boolean {
  return current.revision === initial.revision && current.pendingAction === initial.pendingAction;
}

export function effectiveTaskPendingAction(
  task: PendingTask | undefined,
): TaskPendingAction | null | undefined {
  return task?.statusSummary != null ? task.statusSummary.pending_action : task?.taskPendingAction;
}

export function taskPendingSelectionSnapshot(
  task: PendingTask | undefined,
): TaskPendingSelectionSnapshot {
  return {
    revision: task?.statusSummary?.revision ?? null,
    pendingAction: effectiveTaskPendingAction(task),
  };
}

function handlePendingSelectionOwnerChange(
  store: StoreApi<AppState>,
  taskId: string,
  initial: TaskPendingSelectionSnapshot,
  taskProjectionExisted: boolean,
  onChanged: () => void,
): boolean {
  if (!initial.pendingAction) return false;
  const state = store.getState();
  const currentTask = findTaskInSnapshots(
    taskId,
    state.kanbanMulti?.snapshots ?? {},
    state.kanban?.tasks ?? [],
  );
  if (!currentTask) {
    // Callers without an initial store projection cannot revalidate existence.
    // A projected task must fail closed if it disappears during session loading.
    return taskProjectionExisted;
  }
  const current = taskPendingSelectionSnapshot(currentTask);
  if (taskPendingSelectionMatches(initial, current)) return false;
  onChanged();
  return true;
}

function pendingOwnerGuard(
  store: StoreApi<AppState>,
  taskId: string,
  task: PendingTask | undefined,
  onChanged: () => void,
): () => boolean {
  const state = store.getState();
  const initial = taskPendingSelectionSnapshot(task);
  const taskProjectionExisted = Boolean(
    findTaskInSnapshots(taskId, state.kanbanMulti?.snapshots ?? {}, state.kanban?.tasks ?? []),
  );
  return () =>
    handlePendingSelectionOwnerChange(store, taskId, initial, taskProjectionExisted, onChanged);
}

function getTaskSessionIds(state: AppState, taskId: string): string[] {
  return (state.taskSessionsByTask?.itemsByTaskId?.[taskId] ?? []).map((session) => session.id);
}

/** `sessionId` when the loaded list contains it. */
export function listedSessionId(
  sessions: TaskSession[],
  sessionId: string | null | undefined,
): string | null {
  return sessions.find((session) => session.id === sessionId)?.id ?? null;
}

export function resolveLoadedSessionId(
  sessions: TaskSession[],
  preferredSessionId: string,
): string {
  return (
    resolveEntrySessionId(sessions, { rememberedSessionId: preferredSessionId }) ??
    preferredSessionId
  );
}

export function resolveTaskSessionId(args: {
  sessions: TaskSession[];
  preferredSessionId: string;
  taskPendingAction?: TaskPendingAction | null;
}): string {
  const { sessions, preferredSessionId, taskPendingAction } = args;
  if (taskPendingAction) {
    const owner = sessions.find(
      (session) =>
        isInputCapableSessionState(session.state) && session.pending_action === taskPendingAction,
    );
    return owner?.id ?? "";
  }
  return resolveLoadedSessionId(sessions, preferredSessionId);
}

/**
 * The session this device chose for the task, when it can be opened at once.
 * Without one, callers read a fresh session list before choosing.
 */
export function rememberedTaskSessionId(args: {
  taskId: string;
  lastSessionByTaskId: Record<string, string>;
  environmentIdBySessionId: Record<string, string>;
  taskSessionsById: Record<string, TaskSession>;
}): string | null {
  const { taskId, lastSessionByTaskId, environmentIdBySessionId, taskSessionsById } = args;
  const last = getLastFocusedSessionId(taskId, lastSessionByTaskId);
  if (!last || !environmentIdBySessionId[last]) return null;
  const lastTaskId = taskSessionsById[last]?.task_id;
  return !lastTaskId || lastTaskId === taskId ? last : null;
}

/**
 * Pick the session to re-open when the user navigates back to a task.
 *
 * Prefers the user's last-selected session (tracked per task in
 * `lastSessionByTaskId` and kept across reloads) over `primarySessionId`, so opening a non-primary
 * tab then bouncing through another task does not silently snap the user
 * back to primary. Falls back to `primarySessionId` when the remembered
 * session is unknown / missing an env mapping (e.g. it was deleted), OR
 * when it belongs to a different task — the latter guards against a poisoned
 * `lastSessionByTaskId` entry written by a stale dockview panel-activation
 * during a task switch (see `setupSessionTabSync`). Either choice yields to
 * the newest healthy live session when it is dead (`resolveDefaultSessionId`).
 */
export function resolvePreferredSessionId(args: {
  taskId: string;
  primarySessionId: string;
  lastSessionByTaskId: Record<string, string>;
  environmentIdBySessionId: Record<string, string>;
  taskSessionsById: Record<string, TaskSession>;
}): string {
  const { taskId, primarySessionId, taskSessionsById } = args;
  const taskSessions = Object.values(taskSessionsById).filter(
    (session) => session.task_id === taskId,
  );
  const remembered = rememberedTaskSessionId(args);
  // A remembered session holds even before the task's session list has loaded.
  if (remembered) return resolveDefaultSessionId(taskSessions, remembered);
  return resolveEntrySessionId(taskSessions, { taskId, primarySessionId }) ?? primarySessionId;
}

export function buildSwitchToSession(
  store: StoreApi<AppState>,
  setActiveSession: (taskId: string, sessionId: string, options?: { remember?: boolean }) => void,
): SwitchToSessionFn {
  return (taskId, sessionId, oldSessionId, options) => {
    const state = store.getState();
    const oldEnvId = oldSessionId ? (state.environmentIdBySessionId[oldSessionId] ?? null) : null;
    const newEnvId = state.environmentIdBySessionId[sessionId] ?? null;
    if (isDebug()) {
      debug("switchToSession: entry", {
        taskId,
        sessionId,
        oldSessionId: oldSessionId ?? null,
        oldEnvId,
        newEnvId,
        path: newEnvId ? "performLayoutSwitch" : "releaseToDefault",
      });
    }
    if (options) setActiveSession(taskId, sessionId, options);
    else setActiveSession(taskId, sessionId);
    if (newEnvId) {
      performLayoutSwitch(oldEnvId, newEnvId, sessionId, getTaskSessionIds(state, taskId), {
        sessionListRestoreState: {
          loaded: state.taskSessionsByTask?.loadedByTaskId?.[taskId] ?? false,
          knownForeignSessionIds: collectPhantomSessionIdsForEnv(state, newEnvId),
        },
      });
      return;
    }
    // The new session's task_environment_id has not been loaded into the store
    // yet (e.g. auto-started sessions whose WS payload hasn't arrived). If we
    // skip the layout switch entirely, env-scoped panels from the outgoing
    // task (plan, files, vscode, …) remain visible. Release the outgoing env's
    // layout to default so the new task starts from a clean slate; when the
    // new env id arrives, useEnvSwitchCleanup will adopt it without rebuild.
    if (oldEnvId || oldSessionId !== sessionId) {
      if (isDebug()) {
        debug("switchToSession: releasing outgoing env (no newEnvId yet)", { oldEnvId });
      }
      releaseLayoutToDefault();
    }
  };
}

function nextTaskSelectionToken(): number {
  taskSelectionSequence += 1;
  return taskSelectionSequence;
}

function taskSelectionWasSuperseded(selectionToken: number): boolean {
  return selectionToken !== taskSelectionSequence;
}

function createTaskSelectionGuard(
  store: StoreApi<AppState>,
  taskId: string,
  selectionToken: number,
  selectionSignal?: AbortSignal,
) {
  const startActiveTaskId = store.getState().tasks.activeTaskId ?? null;
  let activeTaskChangedExternally = false;
  const unsubscribe = store.subscribe((current, previous) => {
    const currentTaskId = current.tasks.activeTaskId ?? null;
    const previousTaskId = previous.tasks.activeTaskId ?? null;
    if (currentTaskId !== previousTaskId && currentTaskId !== taskId) {
      activeTaskChangedExternally = true;
    }
  });
  return {
    dispose: () => {
      if (typeof unsubscribe === "function") unsubscribe();
    },
    wasSuperseded: () => {
      if (
        selectionSignal?.aborted ||
        taskSelectionWasSuperseded(selectionToken) ||
        activeTaskChangedExternally
      ) {
        return true;
      }
      const activeTaskId = store.getState().tasks.activeTaskId ?? null;
      return activeTaskId !== startActiveTaskId && activeTaskId !== taskId;
    },
  };
}

export async function prepareAndSwitchTask(
  taskId: string,
  store: StoreApi<AppState>,
  switchToSession: SwitchToSessionFn,
  setPreparingTaskId: (id: string | null) => void,
  shouldContinue: () => boolean = () => true,
): Promise<boolean> {
  setPreparingTaskId(taskId);
  // Release the outgoing env BEFORE awaiting `launchSession`. Otherwise the
  // old task's env-scoped panels (file-editor, diff-viewer, commit-detail,
  // browser, vscode, pr-detail) stay mounted in the dockview for the entire
  // round-trip + WS env-id propagation, leaking into the new (preparing)
  // task as stray tabs.
  releaseLayoutToDefault();
  try {
    const { request } = buildPrepareRequest(taskId);
    const resp = await launchSession(request);
    if (!shouldContinue()) return false;
    if (resp.session_id) {
      // Pass `null` instead of the original oldSessionId — releaseLayoutToDefault
      // already saved + released the outgoing env, and the dockview now holds the
      // default layout. If we forwarded oldSessionId, the subsequent
      // switchEnvLayout would call saveOutgoingEnv(envA) a second time and
      // overwrite envA's correctly-persisted layout with the default.
      switchToSession(taskId, resp.session_id, null);
      return true;
    }
    return false;
  } catch {
    return false;
  } finally {
    setPreparingTaskId(null);
  }
}

type SelectTaskWithLayoutParams = {
  taskId: string;
  task:
    | {
        primarySessionId?: string | null;
        taskPendingAction?: TaskPendingAction | null;
        statusSummary?: {
          revision?: number;
          updated_at?: string;
          pending_action?: TaskPendingAction | null;
        } | null;
        isArchived?: boolean;
      }
    | undefined;
  store: StoreApi<AppState>;
  switchToSession: SwitchToSessionFn;
  loadTaskSessionsForTask: TaskSessionLoader;
  setActiveTask: (taskId: string) => void;
  setPreparingTaskId: (id: string | null) => void;
  navigateToTask?: (taskId: string, sessionId?: string) => void;
  selectionSignal?: AbortSignal;
};

function loadTaskSessionsForSelection(
  params: SelectTaskWithLayoutParams,
  force: boolean,
): Promise<TaskSession[]> {
  if (!force && !params.selectionSignal) {
    return params.loadTaskSessionsForTask(params.taskId);
  }
  const options = { force: force || undefined, signal: params.selectionSignal };
  return params.loadTaskSessionsForTask(params.taskId, options);
}

function openTaskWithoutSession(
  params: SelectTaskWithLayoutParams,
  navigateToTask: (taskId: string, sessionId?: string) => void,
): void {
  releaseLayoutToDefault();
  params.setActiveTask(params.taskId);
  navigateToTask(params.taskId);
}

function logTaskSelection(
  taskId: string,
  primarySessionId: string | null | undefined,
  oldSessionId: string | null | undefined,
  previousTaskId: string | null | undefined,
): void {
  if (!isDebug()) return;
  debug("selectTaskWithLayout: entry", {
    taskId,
    primarySessionId: primarySessionId ?? null,
    oldSessionId: oldSessionId ?? null,
    prevActiveTaskId: previousTaskId ?? null,
  });
}

type TaskSelectionRuntime = {
  params: SelectTaskWithLayoutParams;
  task: NonNullable<SelectTaskWithLayoutParams["task"]>;
  state: AppState;
  oldSessionId: string | null | undefined;
  navigateToTask: (taskId: string, sessionId?: string) => void;
  openWithoutSession: () => void;
  taskPendingAction: ReturnType<typeof effectiveTaskPendingAction>;
  pendingOwnerHandled: () => boolean;
  selectionGuard: ReturnType<typeof createTaskSelectionGuard>;
};

function selectArchivedTaskWithLayout(runtime: TaskSelectionRuntime): void {
  const { params, task, navigateToTask, openWithoutSession, pendingOwnerHandled, selectionGuard } =
    runtime;
  const { taskId, store, switchToSession } = params;
  void loadTaskSessionsForSelection(params, false)
    .then((sessions) => {
      if (selectionGuard.wasSuperseded() || pendingOwnerHandled()) return;
      const currentState = store.getState();
      const ownedSessions = sessions.filter((session) => session.task_id === taskId);
      // The stored session must be listed, then follow its replacement.
      const entrySessionId = resolveEntrySessionId(ownedSessions, {
        taskId,
        rememberedSessionId: listedSessionId(
          ownedSessions,
          getLastFocusedSessionId(taskId, currentState.tasks.lastSessionByTaskId),
        ),
        primarySessionId: task.primarySessionId,
      });
      const existingSession =
        ownedSessions.find((session) => session.id === entrySessionId) ?? ownedSessions[0];
      if (!existingSession) {
        openWithoutSession();
        return;
      }
      switchToSession(taskId, existingSession.id, store.getState().tasks.activeSessionId);
      navigateToTask(taskId, existingSession.id);
    })
    .catch((error) => {
      if (isAbortError(error) || selectionGuard.wasSuperseded()) return;
      if (pendingOwnerHandled()) return;
      // An unreadable session list is not evidence that an archived task has no conversation.
      openWithoutSession();
    })
    .finally(selectionGuard.dispose);
}

function selectTaskWithPrimarySession(runtime: TaskSelectionRuntime): void {
  const {
    params,
    task,
    state,
    oldSessionId,
    navigateToTask,
    openWithoutSession,
    taskPendingAction,
    pendingOwnerHandled,
    selectionGuard,
  } = runtime;
  const { taskId, store, switchToSession, loadTaskSessionsForTask } = params;
  const targetSessionId = resolvePreferredSessionId({
    taskId,
    primarySessionId: task.primarySessionId!,
    lastSessionByTaskId: state.tasks.lastSessionByTaskId,
    environmentIdBySessionId: state.environmentIdBySessionId,
    taskSessionsById: state.taskSessions.items,
  });
  const unconfirmedSessionId = getUnconfirmedLastSessionId(
    taskId,
    state.tasks.lastSessionByTaskId,
    state.environmentIdBySessionId,
  );
  const remembered = rememberedTaskSessionId({
    taskId,
    lastSessionByTaskId: state.tasks.lastSessionByTaskId,
    environmentIdBySessionId: state.environmentIdBySessionId,
    taskSessionsById: state.taskSessions.items,
  });
  if (state.environmentIdBySessionId[targetSessionId] && !taskPendingAction && remembered) {
    selectionGuard.dispose();
    switchToSession(taskId, targetSessionId, oldSessionId);
    void loadTaskSessionsForTask(taskId).catch(() => undefined);
    navigateToTask(taskId, targetSessionId === task.primarySessionId ? undefined : targetSessionId);
    return;
  }
  // A deliberate session selection advances the navigation revision; replacing the old session does not.
  const navigationRevision = store.getState().taskRemoval.navigationRevision;
  const superseded = () => store.getState().taskRemoval.navigationRevision !== navigationRevision;
  void loadTaskSessionsForSelection(params, !!taskPendingAction || !remembered)
    .then((sessions) => {
      if (selectionGuard.wasSuperseded()) return;
      if (pendingOwnerHandled()) return;
      if (superseded()) return;
      const currentOldSessionId = store.getState().tasks.activeSessionId;
      const listedChoice = listedSessionId(sessions, unconfirmedSessionId);
      const entrySessionId =
        !remembered && !taskPendingAction
          ? resolveEntrySessionId(sessions, {
              taskId,
              rememberedSessionId: listedChoice,
              primarySessionId: task.primarySessionId,
            })
          : null;
      const resolvedSessionId =
        entrySessionId ??
        resolveTaskSessionId({
          sessions,
          preferredSessionId: listedChoice ?? targetSessionId,
          taskPendingAction,
        });
      if (!resolvedSessionId) return openWithoutSession();
      switchToSession(taskId, resolvedSessionId, currentOldSessionId);
      navigateToTask(
        taskId,
        resolvedSessionId === task.primarySessionId ? undefined : resolvedSessionId,
      );
    })
    .catch((error) => {
      if (isAbortError(error)) return;
      if (selectionGuard.wasSuperseded()) return;
      if (pendingOwnerHandled()) return;
      if (superseded()) return;
      if (taskPendingAction) return openWithoutSession();
      switchToSession(taskId, targetSessionId, store.getState().tasks.activeSessionId, {
        remember: false,
      });
      navigateToTask(
        taskId,
        targetSessionId === task.primarySessionId ? undefined : targetSessionId,
      );
    })
    .finally(selectionGuard.dispose);
}

function selectTaskWithoutPrimarySession(runtime: TaskSelectionRuntime): void {
  const {
    params,
    navigateToTask,
    openWithoutSession,
    taskPendingAction,
    pendingOwnerHandled,
    selectionGuard,
  } = runtime;
  const { taskId, store, switchToSession } = params;
  void loadTaskSessionsForSelection(params, !!taskPendingAction)
    .then(async (sessions) => {
      if (selectionGuard.wasSuperseded()) return;
      if (pendingOwnerHandled()) return;
      const currentOldSessionId = store.getState().tasks.activeSessionId;
      const sessionId = resolveTaskSessionId({
        sessions,
        preferredSessionId:
          listedSessionId(
            sessions,
            getLastFocusedSessionId(taskId, store.getState().tasks.lastSessionByTaskId),
          ) ?? "",
        taskPendingAction,
      });
      if (sessionId) {
        switchToSession(taskId, sessionId, currentOldSessionId);
        navigateToTask(taskId, sessionId);
        return;
      }
      if (taskPendingAction) return openWithoutSession();

      const switched = await prepareAndSwitchTask(
        taskId,
        store,
        switchToSession,
        params.setPreparingTaskId,
        () => !selectionGuard.wasSuperseded(),
      );
      if (switched) {
        navigateToTask(taskId, store.getState().tasks.activeSessionId ?? undefined);
        return;
      }
      if (selectionGuard.wasSuperseded()) return;

      // prepareAndSwitchTask already saved and released the outgoing layout.
      // Releasing again would overwrite it with the current default layout.
      params.setActiveTask(taskId);
      navigateToTask(taskId);
    })
    .catch((error) => {
      if (isAbortError(error)) return;
      if (selectionGuard.wasSuperseded()) return;
      if (pendingOwnerHandled()) return;
      openWithoutSession();
    })
    .finally(selectionGuard.dispose);
}

export function selectTaskWithLayout(params: SelectTaskWithLayoutParams): void {
  const { taskId, task, store } = params;
  const state = store.getState();
  const oldSessionId = state.tasks.activeSessionId;
  const navigateToTask = params.navigateToTask ?? replaceTaskUrl;
  const openWithoutSession = () => openTaskWithoutSession(params, navigateToTask);
  const taskPendingAction = effectiveTaskPendingAction(task);
  const pendingOwnerHandled = pendingOwnerGuard(store, taskId, task, openWithoutSession);
  const selectionGuard = createTaskSelectionGuard(
    store,
    taskId,
    nextTaskSelectionToken(),
    params.selectionSignal,
  );
  const runtime: TaskSelectionRuntime = {
    params,
    task: task ?? {},
    state,
    oldSessionId,
    navigateToTask,
    openWithoutSession,
    taskPendingAction,
    pendingOwnerHandled,
    selectionGuard,
  };
  logTaskSelection(taskId, task?.primarySessionId, oldSessionId, state.tasks.activeTaskId);
  if (task?.isArchived) {
    selectArchivedTaskWithLayout(runtime);
    return;
  }
  if (task?.primarySessionId) {
    selectTaskWithPrimarySession(runtime);
    return;
  }
  selectTaskWithoutPrimarySession(runtime);
}
