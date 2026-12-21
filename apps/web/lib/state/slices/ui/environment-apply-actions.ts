import type { TaskEnvironmentPendingView } from "@/lib/types/task-environment";

/** A saved environment change awaiting a verified session comparison. */
export type EnvironmentApplyEntry = { taskEnvironmentId: string };

export type EnvironmentApplyState = {
  /** Local save signal used only until the session comparison answers. */
  environmentApplyPending: Record<string, EnvironmentApplyEntry>;
  /** Active session freshness results shared by chat and Environment. */
  environmentFreshnessBySession: Record<string, TaskEnvironmentPendingView>;
};

export type EnvironmentApplyActions = {
  markEnvironmentApplyPending: (sessionId: string, taskEnvironmentId: string | null) => void;
  clearEnvironmentApplyPending: (sessionId: string) => void;
  /** Drops the save signals of every session in a reset environment. */
  clearTaskEnvironmentApplyPending: (taskEnvironmentId: string) => void;
  setEnvironmentFreshness: (sessionId: string, state: TaskEnvironmentPendingView) => void;
};

export type EnvironmentApplySlice = EnvironmentApplyState & EnvironmentApplyActions;

type ImmerSet = (recipe: (draft: EnvironmentApplyState) => void) => void;

export function buildEnvironmentApplyActions(set: ImmerSet): EnvironmentApplyActions {
  return {
    markEnvironmentApplyPending: (sessionId, taskEnvironmentId) => {
      if (!sessionId || !taskEnvironmentId) return;
      set((draft) => {
        draft.environmentApplyPending[sessionId] = { taskEnvironmentId };
      });
    },
    clearEnvironmentApplyPending: (sessionId) =>
      set((draft) => {
        delete draft.environmentApplyPending[sessionId];
      }),
    clearTaskEnvironmentApplyPending: (taskEnvironmentId) =>
      set((draft) => {
        for (const [sessionId, entry] of Object.entries(draft.environmentApplyPending)) {
          if (entry.taskEnvironmentId === taskEnvironmentId) {
            delete draft.environmentApplyPending[sessionId];
          }
        }
      }),
    setEnvironmentFreshness: (sessionId, state) =>
      set((draft) => {
        draft.environmentFreshnessBySession[sessionId] = state;
      }),
  };
}

/** A local save signal applies only to its original task environment. */
export function isEnvironmentApplyPending(
  entry: EnvironmentApplyEntry | undefined,
  currentTaskEnvironmentId: string | null,
  sessionActive: boolean,
): boolean {
  return Boolean(entry) && sessionActive && entry?.taskEnvironmentId === currentTaskEnvironmentId;
}
