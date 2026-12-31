import { replaceTaskUrl } from "@/lib/links";
import { resolveEntrySessionId } from "@/lib/session/entry-session";
import { launchSession } from "@/lib/services/session-launch-service";
import { buildPrepareRequest } from "@/lib/services/session-launch-helpers";
import type { TaskPendingAction, TaskSession } from "@/lib/types/http";
import { isAbortError } from "@/lib/utils/abort-error";
import {
  getLastFocusedSessionId,
  getUnconfirmedLastSessionId,
} from "@/lib/session/last-focused-session";
import {
  effectiveTaskPendingAction,
  listedSessionId,
  resolvePreferredSessionId,
  resolveTaskSessionId,
  taskPendingSelectionMatches,
  taskPendingSelectionSnapshot,
  type TaskPendingSelectionSnapshot,
} from "../task-select-helpers";

type SelectionActions = {
  loadTaskSessionsForTask: (
    taskId: string,
    options?: { force?: boolean },
  ) => Promise<TaskSession[]>;
  setActiveSession: (taskId: string, sessionId: string, options?: { remember?: boolean }) => void;
  setActiveTask: (taskId: string) => void;
  navigate?: (taskId: string, sessionId?: string) => void;
  onOpenChange: (open: boolean) => void;
  isSelectionCurrent?: () => boolean;
  getTaskPendingSnapshot?: (taskId: string) => TaskPendingSelectionSnapshot | undefined;
};

type SelectableTask = {
  isArchived?: boolean;
  primarySessionId?: string | null;
  taskPendingAction?: TaskPendingAction | null;
  statusSummary?: {
    revision?: number;
    updated_at?: string;
    pending_action?: TaskPendingAction | null;
  } | null;
};

type SelectionState = {
  lastSessionByTaskId: Record<string, string>;
  environmentIdBySessionId: Record<string, string>;
  taskSessionsById: Record<string, TaskSession>;
};

export type TaskSheetSelectionController = {
  beginSelection: () => number;
  invalidate: () => void;
  isCurrent: (token: number) => boolean;
};

export function createTaskSheetSelectionController(): TaskSheetSelectionController {
  let sequence = 0;
  return {
    beginSelection: () => {
      sequence += 1;
      return sequence;
    },
    invalidate: () => {
      sequence += 1;
    },
    isCurrent: (token) => token === sequence,
  };
}

export function handleTaskSheetOpenChange(
  selectionController: TaskSheetSelectionController,
  open: boolean,
  onOpenChange: (open: boolean) => void,
): void {
  if (!open) selectionController.invalidate();
  onOpenChange(open);
}

function selectionIsCurrent(actions: SelectionActions): boolean {
  return actions.isSelectionCurrent?.() ?? true;
}

function pendingActionState(
  actions: SelectionActions,
  taskId: string,
  initial: TaskPendingSelectionSnapshot,
): "current" | "changed" | "missing" {
  if (!actions.getTaskPendingSnapshot) return "current";
  const current = actions.getTaskPendingSnapshot(taskId);
  if (!current) return "missing";
  return taskPendingSelectionMatches(initial, current) ? "current" : "changed";
}

export async function selectPendingTaskFromSheet(
  params: {
    taskId: string;
    preferredSessionId: string;
    taskPendingAction: TaskPendingAction;
    pendingSnapshot?: TaskPendingSelectionSnapshot;
  } & SelectionActions,
): Promise<void> {
  const navigate = params.navigate ?? replaceTaskUrl;
  let targetSessionId = "";
  try {
    const sessions = await params.loadTaskSessionsForTask(params.taskId, { force: true });
    targetSessionId = resolveTaskSessionId({
      sessions,
      preferredSessionId: params.preferredSessionId,
      taskPendingAction: params.taskPendingAction,
    });
  } catch (error) {
    if (isAbortError(error)) return;
    console.error("Failed to load pending task sessions:", error);
  }
  const initialSnapshot = params.pendingSnapshot ?? {
    revision: null,
    pendingAction: params.taskPendingAction,
  };
  if (!selectionIsCurrent(params)) return;
  const pendingState = pendingActionState(params, params.taskId, initialSnapshot);
  if (pendingState === "missing") {
    return;
  }
  if (pendingState === "changed") {
    params.setActiveTask(params.taskId);
    navigate(params.taskId);
    params.onOpenChange(false);
    return;
  }
  if (targetSessionId) {
    params.setActiveSession(params.taskId, targetSessionId);
  } else {
    params.setActiveTask(params.taskId);
  }
  navigate(params.taskId, targetSessionId || undefined);
  params.onOpenChange(false);
}

/** Open a session stored before a reload, or the fallback when the task no longer lists it. */
async function selectUnconfirmedSessionFromSheet(
  params: { taskId: string; storedSessionId: string; fallbackSessionId: string } & SelectionActions,
): Promise<void> {
  const { taskId, fallbackSessionId } = params;
  const navigate = params.navigate ?? replaceTaskUrl;
  let sessionId = fallbackSessionId;
  let confirmed = false;
  try {
    const sessions = await params.loadTaskSessionsForTask(taskId);
    sessionId = resolveTaskSessionId({
      sessions,
      preferredSessionId: listedSessionId(sessions, params.storedSessionId) ?? fallbackSessionId,
    });
    confirmed = true;
  } catch (error) {
    if (isAbortError(error)) return;
    console.error("Failed to confirm the last focused session:", error);
  }
  if (!selectionIsCurrent(params)) return;
  // An unreadable list cannot tell whether the saved session still exists, so keep it saved.
  if (confirmed) params.setActiveSession(taskId, sessionId);
  else params.setActiveSession(taskId, sessionId, { remember: false });
  navigate(taskId, sessionId === fallbackSessionId ? undefined : sessionId);
  params.onOpenChange(false);
}

async function selectTaskWithoutPrimarySession(
  taskId: string,
  lastSessionId: string | null,
  actions: SelectionActions,
) {
  const navigate = actions.navigate ?? replaceTaskUrl;
  try {
    const sessions = await actions.loadTaskSessionsForTask(taskId);
    if (!selectionIsCurrent(actions)) return;
    const sessionId = resolveEntrySessionId(sessions, {
      taskId,
      rememberedSessionId: listedSessionId(sessions, lastSessionId),
    });
    if (sessionId) {
      actions.setActiveSession(taskId, sessionId);
      navigate(taskId, sessionId);
      actions.onOpenChange(false);
      return;
    }
    const { request } = buildPrepareRequest(taskId);
    try {
      const response = await launchSession(request);
      if (!selectionIsCurrent(actions)) return;
      if (response.session_id) {
        actions.setActiveSession(taskId, response.session_id);
        navigate(taskId, response.session_id);
        actions.onOpenChange(false);
        return;
      }
    } catch {
      // Fall through to default navigation.
    }
  } catch (error) {
    if (isAbortError(error)) return;
    console.error("Failed to load sessions for task:", error);
  }
  if (!selectionIsCurrent(actions)) return;
  actions.setActiveTask(taskId);
  navigate(taskId);
  actions.onOpenChange(false);
}

function resolveArchivedSessionId(
  task: SelectableTask,
  taskId: string,
  sessions: TaskSession[],
  state: SelectionState,
): string | undefined {
  const ownedSessions = sessions.filter((session) => session.task_id === taskId);
  // After a reload the environment map is empty, so the stored session is validated against the list.
  const storedSessionId = listedSessionId(
    ownedSessions,
    getLastFocusedSessionId(taskId, state.lastSessionByTaskId),
  );
  let preferredSessionId: string | undefined;
  if (storedSessionId) {
    preferredSessionId =
      resolveEntrySessionId(ownedSessions, {
        taskId,
        rememberedSessionId: storedSessionId,
        primarySessionId: task.primarySessionId,
      }) ?? undefined;
  } else if (task.primarySessionId) {
    preferredSessionId = resolvePreferredSessionId({
      taskId,
      primarySessionId: task.primarySessionId,
      lastSessionByTaskId: state.lastSessionByTaskId,
      environmentIdBySessionId: state.environmentIdBySessionId,
      taskSessionsById: state.taskSessionsById,
    });
  }
  return (
    ownedSessions.find((session) => session.id === preferredSessionId)?.id ??
    ownedSessions.find((session) => session.id === task.primarySessionId)?.id ??
    ownedSessions.find((session) => session.is_primary)?.id ??
    ownedSessions[0]?.id
  );
}

export function selectTaskFromSheet(
  params: {
    taskId: string;
    task?: SelectableTask;
    state: SelectionState;
    selectionController: TaskSheetSelectionController;
  } & SelectionActions,
): void {
  const { taskId, task, state } = params;
  const selectionToken = params.selectionController.beginSelection();
  const guardedParams = {
    ...params,
    isSelectionCurrent: () => params.selectionController.isCurrent(selectionToken),
  };
  const navigate = params.navigate ?? replaceTaskUrl;
  if (task?.isArchived) {
    void (async () => {
      let sessionId: string | undefined;
      try {
        const sessions = await params.loadTaskSessionsForTask(taskId);
        if (!selectionIsCurrent(guardedParams)) return;
        sessionId = resolveArchivedSessionId(task, taskId, sessions, state);
      } catch (error) {
        if (isAbortError(error)) return;
      }
      if (!selectionIsCurrent(guardedParams)) return;
      if (sessionId) params.setActiveSession(taskId, sessionId);
      else params.setActiveTask(taskId);
      navigate(taskId, sessionId);
      params.onOpenChange(false);
    })();
    return;
  }
  const pendingAction = effectiveTaskPendingAction(task);
  const pendingSnapshot = taskPendingSelectionSnapshot(task);
  const preferredSessionId = task?.primarySessionId
    ? resolvePreferredSessionId({
        taskId,
        primarySessionId: task.primarySessionId,
        lastSessionByTaskId: state.lastSessionByTaskId,
        environmentIdBySessionId: state.environmentIdBySessionId,
        taskSessionsById: state.taskSessionsById,
      })
    : "";
  if (pendingAction) {
    void selectPendingTaskFromSheet({
      ...guardedParams,
      preferredSessionId,
      taskPendingAction: pendingAction,
      pendingSnapshot,
    });
    return;
  }
  const storedSessionId = getUnconfirmedLastSessionId(
    taskId,
    state.lastSessionByTaskId,
    state.environmentIdBySessionId,
  );
  if (preferredSessionId && storedSessionId && storedSessionId !== preferredSessionId) {
    void selectUnconfirmedSessionFromSheet({
      ...guardedParams,
      storedSessionId,
      fallbackSessionId: preferredSessionId,
    });
    return;
  }
  if (preferredSessionId) {
    params.setActiveSession(taskId, preferredSessionId);
    void params.loadTaskSessionsForTask(taskId).catch(() => undefined);
    navigate(
      taskId,
      preferredSessionId === task?.primarySessionId ? undefined : preferredSessionId,
    );
    params.onOpenChange(false);
    return;
  }
  void selectTaskWithoutPrimarySession(
    taskId,
    getLastFocusedSessionId(taskId, state.lastSessionByTaskId),
    guardedParams,
  );
}
