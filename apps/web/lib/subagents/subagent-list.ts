import type { SubagentRun } from "@/lib/types/subagent-run";
import { parseStrictRfc3339Timestamp } from "@/lib/utils/strict-timestamp";

const PRESERVED_WHEN_EMPTY = new Set<keyof SubagentRun>([
  "title",
  "source_message_id",
  "result_preview",
]);

export function compareSubagentTimestamps(
  left: string | undefined,
  right: string | undefined,
): number {
  if (left === right) return 0;
  const leftTime = parseStrictRfc3339Timestamp(left);
  const rightTime = parseStrictRfc3339Timestamp(right);
  if (leftTime === null && rightTime === null) return 0;
  if (leftTime === null) return -1;
  if (rightTime === null) return 1;
  if (leftTime < rightTime) return -1;
  return leftTime > rightTime ? 1 : 0;
}

export function mergeSubagentRun(existing: SubagentRun, incoming: SubagentRun): SubagentRun {
  const merged: SubagentRun = { ...existing };
  const target = merged as unknown as Record<string, unknown>;
  for (const [key, value] of Object.entries(incoming)) {
    if (value === undefined) continue;
    if (PRESERVED_WHEN_EMPTY.has(key as keyof SubagentRun) && (value === "" || value === null)) {
      continue;
    }
    if (key === "is_async") {
      target[key] = Boolean(existing.is_async || value);
      continue;
    }
    target[key] = value;
  }
  return merged;
}

export function mergeSubagentListSnapshot(
  snapshot: readonly SubagentRun[],
  baseline: readonly SubagentRun[],
  current: readonly SubagentRun[],
): SubagentRun[] {
  if (baseline.length > 0 && current.length === 0) {
    return [];
  }
  const baselineById = new Map(baseline.map((row) => [row.tool_call_id, row]));
  const currentById = new Map(current.map((row) => [row.tool_call_id, row]));
  const accepted: SubagentRun[] = [];
  const acceptedIds = new Set<string>();
  for (const row of snapshot) {
    const prior = baselineById.get(row.tool_call_id);
    const live = currentById.get(row.tool_call_id);
    if (prior && !live) continue;
    let chosen = row;
    if (live && live !== prior && compareSubagentTimestamps(live.updated_at, row.updated_at) >= 0) {
      chosen = live;
    }
    if (acceptedIds.has(chosen.tool_call_id)) continue;
    acceptedIds.add(chosen.tool_call_id);
    accepted.push(chosen);
  }
  for (const row of current) {
    if (acceptedIds.has(row.tool_call_id)) continue;
    const prior = baselineById.get(row.tool_call_id);
    if (prior === row) continue;
    accepted.push(row);
  }
  return accepted;
}
