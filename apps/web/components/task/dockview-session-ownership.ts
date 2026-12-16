import type { DockviewApi } from "dockview-react";
import type { StoreApi } from "zustand";
import type { AppState } from "@/lib/state/store";
import { useDockviewStore } from "@/lib/state/dockview-store";

/**
 * Whether the mounted grid can accept reconciliation for the rendered task.
 *
 * A grid still carrying a previous task's Agent panel must not receive this
 * task's session tabs before its handoff runs: the outgoing task's saved
 * record would then contain the successor's session. Ownership is live when
 * the grid's environment matches the rendered session, when any session of the
 * rendered task maps to that environment (shared environment), or when no
 * session panel from another task is known to be live. An unowned default
 * workbench is always available; a task with a readable session but no
 * environment uses that workbench.
 */
function renderedSessionBelongsToTask(
  state: AppState,
  sessionId: string | null,
  taskId: string | null,
): boolean {
  if (!sessionId || !taskId) return true;
  const sessionTaskId = state.taskSessions?.items?.[sessionId]?.task_id;
  return !sessionTaskId || sessionTaskId === taskId;
}

function taskOwnsEnvironment(state: AppState, taskId: string, ownerEnvId: string): boolean {
  const taskSessions = state.taskSessionsByTask?.itemsByTaskId?.[taskId] ?? [];
  return taskSessions.some((session) => state.environmentIdBySessionId[session.id] === ownerEnvId);
}

function hasForeignSessionPanel(api: DockviewApi, state: AppState, taskId: string): boolean {
  return api.panels.some((panel) => {
    if (!panel.id.startsWith("session:")) return false;
    const sessionId = panel.id.slice("session:".length);
    const sessionTaskId = state.taskSessions?.items?.[sessionId]?.task_id;
    return Boolean(sessionTaskId && sessionTaskId !== taskId);
  });
}

export function gridOwnsRenderedTask(
  api: DockviewApi,
  appStore: StoreApi<AppState>,
  taskId: string | null,
  effectiveSessionId: string | null,
): boolean {
  const state = appStore.getState();
  // A retained route can still hand the previous task's session to the tab
  // hook after the next task's grid is mounted. Reject it before any owner or
  // panel shortcut so an outgoing render cannot mutate the successor grid.
  if (!renderedSessionBelongsToTask(state, effectiveSessionId, taskId)) return false;

  const ownerEnvId = useDockviewStore.getState().currentLayoutEnvId;
  if (!ownerEnvId) return true;
  if (!taskId) return true;
  const targetEnvId = effectiveSessionId
    ? (state.environmentIdBySessionId[effectiveSessionId] ?? null)
    : null;
  if (targetEnvId === ownerEnvId) return true;
  if (taskOwnsEnvironment(state, taskId, ownerEnvId)) return true;
  return !hasForeignSessionPanel(api, state, taskId);
}

/**
 * Whether a task-scoped effect may mutate the mounted grid. Unlike Agent-tab
 * reconciliation, this has no session to prove ownership with, so a known
 * grid environment must belong to one of the rendered task's sessions or
 * already carry one of its session panels.
 */
export function gridOwnsTaskEnvironment(
  api: DockviewApi,
  appStore: StoreApi<AppState>,
  taskId: string | null,
): boolean {
  const ownerEnvId = useDockviewStore.getState().currentLayoutEnvId;
  if (!ownerEnvId) return true;
  if (!taskId) return false;
  const state = appStore.getState();
  const taskSessions = state.taskSessionsByTask?.itemsByTaskId?.[taskId] ?? [];
  if (taskSessions.some((session) => state.environmentIdBySessionId[session.id] === ownerEnvId)) {
    return true;
  }
  return api.panels.some((panel) => {
    if (!panel.id.startsWith("session:")) return false;
    const sessionId = panel.id.slice("session:".length);
    return state.taskSessions?.items?.[sessionId]?.task_id === taskId;
  });
}
