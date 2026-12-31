import type { BackgroundWorkState, SessionRuntimeSlice } from "./types";
import type { ImmerSet } from "./session-runtime-slice";
import { buildBackgroundOutputActions, reconcileOutputWindows } from "./background-output-window";
import {
  applyWorkloadActionAvailability,
  hasCapabilityDeclaration,
} from "@/lib/background-work/capabilities";
import type { WorkloadRunObservation } from "@/lib/types/background-work";

function isTerminalRunState(s?: string) {
  return s === "completed" || s === "failed" || s === "interrupted" || s === "ended";
}

/**
 * Merge a projection's capability declaration. Publications that project the
 * durable row (state changes, retained output) can omit adapter-owned
 * capabilities, so the existing declaration is kept. Dynamic availability is
 * always re-evaluated against the incoming state: a terminal or unknown
 * transition must not leave a previously available control enabled.
 */
function mergeWorkloadCapabilities(
  existing: WorkloadRunObservation,
  incoming: WorkloadRunObservation,
): WorkloadRunObservation["capabilities"] {
  const declaration = hasCapabilityDeclaration(incoming.capabilities)
    ? incoming.capabilities
    : existing.capabilities;
  return applyWorkloadActionAvailability(declaration, incoming.state);
}

function mergeWorkloadCommand(
  existing: WorkloadRunObservation,
  incoming: WorkloadRunObservation,
): WorkloadRunObservation["command"] {
  if (incoming.command !== undefined) {
    return incoming.command;
  }
  if (incoming.run_id && incoming.run_id !== existing.run_id) {
    return undefined;
  }
  return existing.command;
}

/**
 * Updates carry the committed row, so a missing finish means none is recorded.
 * A missing start is kept within a run and never carried to its replacement.
 */
function mergeWorkloadTimes(
  existing: WorkloadRunObservation,
  incoming: WorkloadRunObservation,
): Pick<WorkloadRunObservation, "started_at" | "finished_at"> {
  const replacesRun =
    Boolean(existing.run_id && incoming.run_id) && incoming.run_id !== existing.run_id;
  return {
    started_at: incoming.started_at ?? (replacesRun ? undefined : existing.started_at),
    finished_at: incoming.finished_at,
  };
}

function retireBackgroundWorkloads(
  backgroundWork: BackgroundWorkState,
  sessionId: string,
  replaced: Set<string>,
) {
  if (!replaced.size) return;
  const retired = (backgroundWork.retiredWorkIdsBySessionId[sessionId] ??= []);
  for (const workId of replaced) {
    if (!retired.includes(workId)) {
      retired.push(workId);
    }
  }
}

function applyWorkloadUpdateToRow(
  list: WorkloadRunObservation[],
  incoming: WorkloadRunObservation,
): boolean {
  const idx = list.findIndex((w) => w.work_id === incoming.work_id);
  if (idx < 0) {
    list.push({
      ...incoming,
      capabilities: applyWorkloadActionAvailability(incoming.capabilities, incoming.state),
    });
    return true;
  }
  const existing = list[idx]!;
  if (existing.revision > incoming.revision) {
    return false;
  }
  if (isTerminalRunState(existing.state) && !isTerminalRunState(incoming.state)) {
    return false;
  }
  list[idx] = {
    ...existing,
    ...incoming,
    ...mergeWorkloadTimes(existing, incoming),
    command: mergeWorkloadCommand(existing, incoming),
    capabilities: mergeWorkloadCapabilities(existing, incoming),
    output: incoming.output !== undefined ? incoming.output : existing.output,
  };
  return true;
}

function retargetActiveAfterReplacement(
  backgroundWork: BackgroundWorkState,
  sessionId: string,
  replaced: Set<string>,
  canonicalId: string,
): boolean {
  const activeWorkId = backgroundWork.activeWorkIdBySessionId[sessionId];
  if (activeWorkId === undefined || !replaced.has(activeWorkId)) {
    return false;
  }
  backgroundWork.activeWorkIdBySessionId[sessionId] = canonicalId;
  return true;
}

function applyBackgroundWorkloadUpdate(
  backgroundWork: BackgroundWorkState,
  sessionId: string,
  workload: WorkloadRunObservation,
) {
  const list = backgroundWork.workloadsBySessionId[sessionId] ?? [];
  const previous = [...list];
  const { replaced_work_ids: replacedWorkIds, ...incoming } = workload;
  if (backgroundWork.retiredWorkIdsBySessionId[sessionId]?.includes(incoming.work_id)) {
    return;
  }
  const replaced = new Set((replacedWorkIds ?? []).filter((workId) => workId !== incoming.work_id));
  retireBackgroundWorkloads(backgroundWork, sessionId, replaced);
  const next = replaced.size ? list.filter((work) => !replaced.has(work.work_id)) : [...list];
  const removed = next.length !== list.length;
  const applied = applyWorkloadUpdateToRow(next, incoming);
  const retargeted = retargetActiveAfterReplacement(
    backgroundWork,
    sessionId,
    replaced,
    incoming.work_id,
  );
  if (!removed && !applied && !retargeted) {
    return;
  }
  reconcileOutputWindows(backgroundWork, sessionId, previous, next);
  backgroundWork.workloadsBySessionId[sessionId] = next;
}

function buildBackgroundWorkLoadActions(set: ImmerSet) {
  return {
    beginBackgroundWorkRead: (sessionId: string) => {
      let generation = 0;
      set((draft) => {
        generation = draft.backgroundWork.nextReadGeneration++;
        draft.backgroundWork.readGenerationBySessionId[sessionId] = generation;
        draft.backgroundWork.loadingBySessionId[sessionId] = true;
      });
      return generation;
    },
    setBackgroundWorkloads: (
      sessionId: string,
      workloads: Parameters<SessionRuntimeSlice["setBackgroundWorkloads"]>[1],
    ) =>
      set((draft) => {
        const retired = draft.backgroundWork.retiredWorkIdsBySessionId[sessionId] ?? [];
        const existingList = (draft.backgroundWork.workloadsBySessionId[sessionId] ?? []).filter(
          (work) => !retired.includes(work.work_id),
        );
        const existingMap = new Map(existingList.map((w) => [w.work_id, w]));
        const merged = workloads
          .filter((work) => !retired.includes(work.work_id))
          .map((incoming) => {
            const existing = existingMap.get(incoming.work_id);
            if (!existing) {
              return {
                ...incoming,
                capabilities: applyWorkloadActionAvailability(
                  incoming.capabilities,
                  incoming.state,
                ),
              };
            }
            if (existing.revision > incoming.revision) {
              return existing;
            }
            if (isTerminalRunState(existing.state) && !isTerminalRunState(incoming.state)) {
              return {
                ...incoming,
                command: mergeWorkloadCommand(existing, incoming),
                state: existing.state,
                exit_code: existing.exit_code,
                finished_at: existing.finished_at,
                revision: Math.max(incoming.revision, existing.revision),
                capabilities: mergeWorkloadCapabilities(existing, incoming),
              };
            }
            return {
              ...incoming,
              command: mergeWorkloadCommand(existing, incoming),
              capabilities: mergeWorkloadCapabilities(existing, incoming),
            };
          });
        reconcileOutputWindows(draft.backgroundWork, sessionId, existingList, merged);
        draft.backgroundWork.workloadsBySessionId[sessionId] = merged;
        draft.backgroundWork.loadingBySessionId[sessionId] = false;
      }),
    setTurnProcessGroups: (
      sessionId: string,
      snapshot: Parameters<SessionRuntimeSlice["setTurnProcessGroups"]>[1],
    ) =>
      set((draft) => {
        draft.backgroundWork.turnProcessGroupsBySessionId[sessionId] = snapshot;
      }),
    updateBackgroundWorkload: (
      sessionId: string,
      workload: Parameters<SessionRuntimeSlice["updateBackgroundWorkload"]>[1],
    ) =>
      set((draft) => {
        applyBackgroundWorkloadUpdate(draft.backgroundWork, sessionId, workload);
      }),
    setActiveBackgroundWorkload: (sessionId: string, workId: string) =>
      set((draft) => {
        draft.backgroundWork.activeWorkIdBySessionId[sessionId] = workId;
      }),
    setBackgroundWorkLoading: (sessionId: string, loading: boolean) =>
      set((draft) => {
        draft.backgroundWork.loadingBySessionId[sessionId] = loading;
      }),
  };
}

/** Background-work store actions. */
export function buildBackgroundWorkActions(set: ImmerSet) {
  return {
    ...buildBackgroundOutputActions(set),
    ...buildBackgroundWorkLoadActions(set),
  };
}
