import type { SubagentRun } from "@/lib/types/subagent-run";
import type { ImmerSet } from "./session-runtime-slice";
import { compareSubagentTimestamps, mergeSubagentRun } from "@/lib/subagents/subagent-list";

function mergeIncomingRows(
  existing: SubagentRun[],
  incoming: readonly SubagentRun[],
): SubagentRun[] {
  const existingById = new Map(existing.map((row) => [row.tool_call_id, row]));
  const merged: SubagentRun[] = [];
  const seen = new Set<string>();
  for (const row of incoming) {
    if (seen.has(row.tool_call_id)) continue;
    seen.add(row.tool_call_id);
    const previous = existingById.get(row.tool_call_id);
    if (!previous) {
      merged.push(row);
      continue;
    }
    if (compareSubagentTimestamps(previous.updated_at, row.updated_at) > 0) {
      merged.push(previous);
      continue;
    }
    merged.push(mergeSubagentRun(previous, row));
  }
  return merged;
}

export function buildSubagentActions(set: ImmerSet) {
  return {
    setSubagentRuns: (sessionId: string, runs: SubagentRun[]) =>
      set((draft) => {
        const existing = draft.subagents.runsBySessionId[sessionId] ?? [];
        draft.subagents.runsBySessionId[sessionId] = mergeIncomingRows(existing, runs);
      }),
    upsertSubagentRun: (sessionId: string, run: SubagentRun) =>
      set((draft) => {
        if (!sessionId || !run.tool_call_id) return;
        const list = draft.subagents.runsBySessionId[sessionId] ?? [];
        const index = list.findIndex((row) => row.tool_call_id === run.tool_call_id);
        if (index < 0) {
          list.push(run);
          draft.subagents.runsBySessionId[sessionId] = list;
          return;
        }
        const existing = list[index]!;
        if (compareSubagentTimestamps(existing.updated_at, run.updated_at) > 0) {
          return;
        }
        list[index] = mergeSubagentRun(existing, run);
        draft.subagents.runsBySessionId[sessionId] = list;
      }),
    clearSubagentRuns: (sessionId: string) =>
      set((draft) => {
        delete draft.subagents.runsBySessionId[sessionId];
      }),
  };
}
