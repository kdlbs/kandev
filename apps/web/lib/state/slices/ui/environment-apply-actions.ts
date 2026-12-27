import type { TaskEnvironmentPendingView } from "@/lib/types/task-environment";

/** A saved environment change awaiting a verified session comparison. */
export type EnvironmentApplyEntry = {
  taskEnvironmentId: string | null;
  agentExecutionId: string | null;
};

export type EnvironmentApplyState = {
  /** Local save signal used only until the session comparison answers. */
  environmentApplyPending: Record<string, EnvironmentApplyEntry>;
  /** Active session freshness results shared by chat and Environment. */
  environmentFreshnessBySession: Record<string, TaskEnvironmentPendingView>;
};

export type EnvironmentApplyActions = {
  markEnvironmentApplyPending: (sessionId: string, entry: EnvironmentApplyEntry) => void;
  clearEnvironmentApplyPending: (sessionId: string) => void;
  setEnvironmentFreshness: (sessionId: string, state: TaskEnvironmentPendingView) => void;
};

export type EnvironmentApplySlice = EnvironmentApplyState & EnvironmentApplyActions;

type ImmerSet = (recipe: (draft: EnvironmentApplyState) => void) => void;

export function buildEnvironmentApplyActions(set: ImmerSet): EnvironmentApplyActions {
  return {
    markEnvironmentApplyPending: (sessionId, entry) => {
      if (!sessionId) return;
      set((draft) => {
        draft.environmentApplyPending[sessionId] = entry;
      });
    },
    clearEnvironmentApplyPending: (sessionId) =>
      set((draft) => {
        delete draft.environmentApplyPending[sessionId];
      }),
    setEnvironmentFreshness: (sessionId, state) =>
      set((draft) => {
        draft.environmentFreshnessBySession[sessionId] = state;
      }),
  };
}

/** A local save signal applies only to the task environment and agent execution it was saved under. */
export function isEnvironmentApplyPending(
  entry: EnvironmentApplyEntry | undefined,
  current: EnvironmentApplyEntry,
  sessionActive: boolean,
): boolean {
  return (
    Boolean(entry) &&
    sessionActive &&
    entry?.taskEnvironmentId === current.taskEnvironmentId &&
    entry?.agentExecutionId === current.agentExecutionId
  );
}
