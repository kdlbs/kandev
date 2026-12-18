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

function applyBackgroundWorkloadUpdate(
  backgroundWork: BackgroundWorkState,
  sessionId: string,
  workload: WorkloadRunObservation,
) {
  const list = backgroundWork.workloadsBySessionId[sessionId] ?? [];
  const previous = [...list];
  const { replaced_work_ids: replacedWorkIds, ...incoming } = workload;
  const replaced = new Set((replacedWorkIds ?? []).filter((workId) => workId !== incoming.work_id));
  const next = replaced.size ? list.filter((work) => !replaced.has(work.work_id)) : [...list];
  const removed = next.length !== list.length;
  let applied = false;
  const idx = next.findIndex((w) => w.work_id === incoming.work_id);
  if (idx >= 0) {
    const existing = next[idx]!;
    if (
      existing.revision <= incoming.revision &&
      !(isTerminalRunState(existing.state) && !isTerminalRunState(incoming.state))
    ) {
      next[idx] = {
        ...existing,
        ...incoming,
        command: mergeWorkloadCommand(existing, incoming),
        capabilities: mergeWorkloadCapabilities(existing, incoming),
        output: incoming.output !== undefined ? incoming.output : existing.output,
      };
      applied = true;
    }
  } else {
    next.push({
      ...incoming,
      capabilities: applyWorkloadActionAvailability(incoming.capabilities, incoming.state),
    });
    applied = true;
  }
  const activeWorkId = backgroundWork.activeWorkIdBySessionId[sessionId];
  const retargetActive = activeWorkId !== undefined && replaced.has(activeWorkId);
  if (retargetActive) {
    backgroundWork.activeWorkIdBySessionId[sessionId] = incoming.work_id;
  }
  if (!removed && !applied && !retargetActive) {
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
        const existingList = draft.backgroundWork.workloadsBySessionId[sessionId] ?? [];
        const existingMap = new Map(existingList.map((w) => [w.work_id, w]));
        const merged = workloads.map((incoming) => {
          const existing = existingMap.get(incoming.work_id);
          if (!existing) {
            return {
              ...incoming,
              capabilities: applyWorkloadActionAvailability(incoming.capabilities, incoming.state),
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
