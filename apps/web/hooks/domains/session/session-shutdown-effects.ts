import type { StoreApi } from "zustand";
import type { AppState } from "@/lib/state/store";
import type { TaskSession, TaskSessionState } from "@/lib/types/http";
import { getWebSocketClient } from "@/lib/ws/connection";
import { ApiError } from "@/lib/api/client";
import { isWebSocketRequestTimeoutError, WebSocketRequestError } from "@/lib/ws/request-error";
import type {
  SessionShutdownAction,
  SessionShutdownEntry,
} from "@/lib/session/session-shutdown-state";
import { invalidateTaskSessionMembership } from "@/lib/state/task-session-reads";
import { isSessionStoppable } from "./session-action-state";
import type { SessionShutdownDeps, SessionStatusResponse } from "./session-shutdown-types";

export function findSession(
  state: AppState,
  taskId: string,
  sessionId: string,
): TaskSession | undefined {
  const items = state.taskSessions?.items as Record<string, TaskSession> | undefined;
  const fromItems = items?.[sessionId];
  if (fromItems && (!fromItems.task_id || fromItems.task_id === taskId)) return fromItems;
  const rows = state.taskSessionsByTask?.itemsByTaskId?.[taskId];
  return rows?.find((row) => row.id === sessionId);
}

export function readConnectionStatus(store: StoreApi<AppState>): string | undefined {
  return (store.getState() as AppState & { connection?: { status?: string } }).connection?.status;
}

function connectionOffline(store: StoreApi<AppState>): boolean {
  const status = readConnectionStatus(store);
  return status === "disconnected" || status === "error" || status === "reconnecting";
}

function isOfflineNow(): boolean {
  return !getWebSocketClient();
}

export function isOffline(deps: SessionShutdownDeps, error?: unknown): boolean {
  return (
    isOfflineNow() ||
    connectionOffline(deps.store) ||
    (error !== undefined && isWebSocketRequestTimeoutError(error))
  );
}

export function isForbiddenError(error: unknown): boolean {
  if (error instanceof ApiError) {
    return error.status === 401 || error.status === 403;
  }
  return (
    error instanceof WebSocketRequestError &&
    (error.code === "FORBIDDEN" || error.code === "UNAUTHORIZED")
  );
}

export function pendingCopyKey(action: SessionShutdownAction): string {
  return action === "stop"
    ? "task:sessionShutdownPendingStop"
    : "task:sessionShutdownPendingDelete";
}

export function actionLabelKey(action: SessionShutdownAction): string {
  return action === "stop" ? "task:sessionActionStop" : "task:sessionActionDelete";
}

export function canRetryAction(action: SessionShutdownAction, state: string | undefined): boolean {
  if (!state) return false;
  if (action === "delete") return true;
  return isSessionStoppable(state as TaskSessionState) || state === "CANCELLED" || state === "IDLE";
}

export function completeLocalRemoval(
  deps: SessionShutdownDeps,
  taskId: string,
  sessionId: string,
  confirmRemoval?: () => void,
) {
  const state = deps.store.getState();
  if (confirmRemoval) {
    confirmRemoval();
  } else {
    invalidateTaskSessionMembership(deps.store, taskId);
    state.removeTaskSession(taskId, sessionId, { confirmed: true });
  }
  state.removeQuickChatSession?.(sessionId);
  deps.onDeleted?.();
}

export function applyMembership(
  store: StoreApi<AppState>,
  taskId: string,
  sessions: TaskSession[],
  epochs: object = {},
  fetchedSessionIds?: ReadonlySet<string>,
) {
  const setSessions = (
    store.getState() as AppState & {
      setTaskSessionsForTask?: (
        taskId: string,
        sessions: TaskSession[],
        epochs: object,
        fetchedSessionIds?: ReadonlySet<string>,
      ) => void;
    }
  ).setTaskSessionsForTask;
  if (typeof setSessions === "function") {
    setSessions(taskId, sessions, epochs, fetchedSessionIds);
  }
}

export function applySessionStatus(
  store: StoreApi<AppState>,
  taskId: string,
  sessionId: string,
  status: SessionStatusResponse,
) {
  if (!status.state) return;
  const current = findSession(store.getState(), taskId, sessionId);
  if (!current) return;
  const upsert = (
    store.getState() as AppState & {
      upsertTaskSessionFromEvent?: (taskId: string, session: TaskSession) => void;
    }
  ).upsertTaskSessionFromEvent;
  if (typeof upsert !== "function") return;
  upsert(taskId, {
    ...current,
    state: status.state as TaskSessionState,
    updated_at: status.updated_at ?? current.updated_at,
  });
}

/** Delete targets the session; Stop also targets one execution of it. */
export function relationChanged(entry: SessionShutdownEntry, session: TaskSession): boolean {
  const incarnationChanged =
    (session.queue_incarnation_id ?? "").trim() !== entry.incarnationId.trim();
  if (entry.action === "delete") return incarnationChanged;
  const capturedExecution = entry.executionId.trim();
  const currentExecution = (session.agent_execution_id ?? "").trim();
  // An empty captured/unchecked execution is distinct from a newly populated
  // successor; a captured execution may disappear after confirmed cleanup.
  const executionChanged = currentExecution !== "" && currentExecution !== capturedExecution;
  return incarnationChanged || executionChanged;
}

export function clientConnected(client: unknown): boolean {
  if (!client || typeof client !== "object") return false;
  const getStatus = (client as { getStatus?: () => string }).getStatus;
  if (typeof getStatus !== "function") return true;
  return getStatus.call(client) === "connected";
}
