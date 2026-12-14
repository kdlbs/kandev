/** A saved environment change not yet applied to the session's running environment. */
export type EnvironmentApplyEntry = { taskEnvironmentId: string | null };

export type EnvironmentApplyState = {
  /** In-memory only: a reload or a new environment identity drops the notice. */
  environmentApplyPending: Record<string, EnvironmentApplyEntry>;
};

export type EnvironmentApplyActions = {
  markEnvironmentApplyPending: (sessionId: string, taskEnvironmentId: string | null) => void;
  dismissEnvironmentApplyPending: (sessionId: string) => void;
};

export type EnvironmentApplySlice = EnvironmentApplyState & EnvironmentApplyActions;

type ImmerSet = (recipe: (draft: EnvironmentApplyState) => void) => void;

export function buildEnvironmentApplyActions(set: ImmerSet): EnvironmentApplyActions {
  return {
    markEnvironmentApplyPending: (sessionId, taskEnvironmentId) => {
      if (!sessionId) return;
      set((draft) => {
        draft.environmentApplyPending[sessionId] = { taskEnvironmentId };
      });
    },
    dismissEnvironmentApplyPending: (sessionId) =>
      set((draft) => {
        delete draft.environmentApplyPending[sessionId];
      }),
  };
}

/** A reset gives the task a new environment identity, which retires the notice. */
export function isEnvironmentApplyPending(
  entry: EnvironmentApplyEntry | undefined,
  currentTaskEnvironmentId: string | null,
  sessionActive: boolean,
): boolean {
  return Boolean(entry) && sessionActive && entry?.taskEnvironmentId === currentTaskEnvironmentId;
}
