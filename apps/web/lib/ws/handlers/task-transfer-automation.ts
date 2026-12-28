import type { StoreApi } from "zustand";
import type { AppState } from "@/lib/state/store";

/**
 * Cached pull and merge request automation names the repositories of the
 * workspace the task was in, whichever workspace is active now. Controls that
 * are open load it again when the generation changes.
 */
export function forgetTaskAutomation(store: StoreApi<AppState>, taskId: string): void {
  store.setState((state) => {
    const { taskCIAutomation: ci, taskMRAutomation: mr } = state;
    return {
      ...state,
      taskCIAutomation: {
        ...ci,
        byTaskId: omitTask(ci.byTaskId, taskId),
        errors: omitTask(ci.errors, taskId),
        generation: nextGeneration(ci.generation, taskId),
      },
      taskMRAutomation: {
        ...mr,
        byTaskId: omitTask(mr.byTaskId, taskId),
        errors: omitTask(mr.errors, taskId),
        externalGeneration: nextGeneration(mr.externalGeneration, taskId),
        generation: nextGeneration(mr.generation, taskId),
      },
    };
  });
}

function nextGeneration(generations: Record<string, number> | undefined, taskId: string) {
  return { ...generations, [taskId]: (generations?.[taskId] ?? 0) + 1 };
}

function omitTask<T>(entries: Record<string, T>, taskId: string): Record<string, T> {
  if (!(taskId in entries)) return entries;
  const remaining = { ...entries };
  delete remaining[taskId];
  return remaining;
}
