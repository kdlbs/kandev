import type { EnvironmentReloadOutcome } from "@/lib/types/task-environment";

export type EnvironmentReloadState = {
  /** Latest in-place environment reload per session, from the request or its events. */
  environmentReloadBySession: Record<string, EnvironmentReloadOutcome>;
};

export type EnvironmentReloadActions = {
  setEnvironmentReload: (sessionId: string, outcome: EnvironmentReloadOutcome) => void;
};

type ImmerSet = (recipe: (draft: EnvironmentReloadState) => void) => void;

export function buildEnvironmentReloadActions(set: ImmerSet): EnvironmentReloadActions {
  return {
    setEnvironmentReload: (sessionId, outcome) => {
      if (!sessionId) return;
      set((draft) => {
        draft.environmentReloadBySession[sessionId] = outcome;
      });
    },
  };
}

/** A reload outcome belongs to the session's current agent execution only. */
export function currentEnvironmentReload(
  outcome: EnvironmentReloadOutcome | undefined,
  executionId: string | null | undefined,
): EnvironmentReloadOutcome | undefined {
  if (!outcome || !executionId || outcome.executionId !== executionId) return undefined;
  return outcome;
}
