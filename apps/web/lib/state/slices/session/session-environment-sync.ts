import type { TaskSession } from "@/lib/types/http";
import { migrateEnvKeyedData } from "@/lib/state/slices/session-runtime/session-runtime-slice";
import type { SessionPrepareState } from "@/lib/state/slices/session-runtime/types";
import { prepareResultToSessionState } from "@/lib/state/slices/session-runtime/prepare-result";
import { comparePreparationStartedAt } from "@/lib/prepare/preparation-attempt";
import { createDebugLogger, isDebug } from "@/lib/debug/log";

const debugEnv = createDebugLogger("session:env-mapping");

/** Eagerly populate session→environment mapping and migrate any data stored under the fallback key.
 *  `draft` must be the combined store state (SessionSlice + SessionRuntimeSlice). */
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export function syncEnvironmentMapping(
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  draft: any,
  sessionId: string,
  environmentId: string | undefined,
) {
  if (!environmentId) return;
  const previous = draft.environmentIdBySessionId[sessionId];
  if (isDebug()) {
    debugEnv("syncEnvironmentMapping", {
      sessionId,
      environmentId,
      previous: previous ?? null,
      changed: previous !== environmentId,
      fallbackGitStatusFileCount: Object.keys(
        draft.gitStatus?.byEnvironmentId?.[sessionId]?.files ?? {},
      ).length,
      targetGitStatusFileCount: Object.keys(
        draft.gitStatus?.byEnvironmentId?.[environmentId]?.files ?? {},
      ).length,
    });
  }
  draft.environmentIdBySessionId[sessionId] = environmentId;
  migrateEnvKeyedData(draft, sessionId, environmentId);
}

/**
 * Backfill the prepare-progress slice from a session's `metadata.prepare_result`
 * when sessions are loaded from the API (e.g. switching tasks client-side).
 *
 * Without this, prepare progress only ever arrives via SSR hydration or live WS
 * events, so switching to a task whose prepare already completed (common for
 * remote executors) showed an empty "Environment prepared" row until a full
 * page reload re-ran SSR. Only populates when no entry exists yet so we never
 * clobber live WS progress for an in-flight prepare.
 *
 * `draft` must be the combined store state (SessionSlice + SessionRuntimeSlice).
 */
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export function syncPrepareProgress(draft: any, session: TaskSession) {
  const current = draft.prepareProgress.bySessionId[session.id];
  const prepareState = prepareResultToSessionState(session.id, session.metadata);
  if (!prepareState) return;
  if (current) {
    const newer =
      prepareState.preparationStartedAt &&
      (!current.preparationStartedAt ||
        comparePreparationStartedAt(
          prepareState.preparationStartedAt,
          current.preparationStartedAt,
        ) === 1);
    const settled =
      current.status === "preparing" &&
      prepareState.status !== "preparing" &&
      prepareState.preparationId &&
      prepareState.preparationId === current.preparationId;
    if (newer || settled) {
      draft.prepareProgress.bySessionId[session.id] = prepareState;
      return;
    }
    if (samePreparationAttempt(current, prepareState)) {
      draft.prepareProgress.bySessionId[session.id] = reconcilePreparationStage(
        current,
        prepareState,
      );
    }
    return;
  }
  draft.prepareProgress.bySessionId[session.id] = prepareState;
}

function samePreparationAttempt(
  current: SessionPrepareState,
  snapshot: SessionPrepareState,
): boolean {
  return Boolean(
    current.preparationId &&
    current.preparationId === snapshot.preparationId &&
    current.preparationStartedAt &&
    snapshot.preparationStartedAt &&
    comparePreparationStartedAt(snapshot.preparationStartedAt, current.preparationStartedAt) === 0,
  );
}

function highestStepSequence(prepareState: SessionPrepareState): number | undefined {
  const sequences = prepareState.steps
    .map((step) => step.sequence)
    .filter((sequence): sequence is number => Number.isSafeInteger(sequence));
  return sequences.length ? Math.max(...sequences) : undefined;
}

function reconcilePreparationStage(
  current: SessionPrepareState,
  snapshot: SessionPrepareState,
): SessionPrepareState {
  const currentSequence = highestStepSequence(current);
  const snapshotSequence = highestStepSequence(snapshot);
  if (
    snapshotSequence === undefined ||
    (currentSequence !== undefined && snapshotSequence < currentSequence)
  ) {
    return current;
  }

  const steps = [...current.steps];
  snapshot.steps.forEach((incoming, index) => {
    if (incoming.sequence === undefined) return;
    while (steps.length <= index) steps.push({ name: "", status: "pending" });
    const existing = steps[index];
    if (existing.sequence !== undefined && incoming.sequence < existing.sequence) return;
    const preserveTransfer =
      incoming.transfer === undefined &&
      incoming.kind === existing.kind &&
      incoming.name === existing.name &&
      existing.transfer !== undefined;
    steps[index] = {
      ...existing,
      ...incoming,
      ...(preserveTransfer ? { transfer: existing.transfer } : {}),
    };
  });
  return { ...current, steps };
}
