import { hasReadableOutput, isWorkloadActionableState } from "@/lib/background-work/capabilities";
import type { SessionResourceEntry, ResourceSessionRow } from "@/lib/types/session-resources";
import type { WorkloadRunObservation } from "@/lib/types/background-work";

export type TaskSortKey = "task" | "executor" | "cpu" | "ram" | "disk";
export type SortDirection = "asc" | "desc";

export function rowEntry(
  frames: Record<string, SessionResourceEntry>,
  sessionId: string,
): SessionResourceEntry | undefined {
  return frames[sessionId];
}

export function rowCpu(entry: SessionResourceEntry | undefined) {
  return entry?.frame.available ? (entry.frame.totals.cpu_cores ?? null) : null;
}

export function rowMemory(entry: SessionResourceEntry | undefined) {
  return entry?.frame.available ? (entry.frame.totals.memory_bytes ?? null) : null;
}

export function rowDisk(entry: SessionResourceEntry | undefined) {
  if (!entry?.frame.available) return null;
  const read = entry.frame.totals.read_bytes_per_second;
  const write = entry.frame.totals.write_bytes_per_second;
  if (read == null && write == null) return null;
  return (read ?? 0) + (write ?? 0);
}

export function isIdleEntry(entry: SessionResourceEntry | undefined) {
  if (!entry?.frame.available) return false;
  const cpu = entry.frame.totals.cpu_cores ?? 0;
  const io =
    (entry.frame.totals.read_bytes_per_second ?? 0) +
    (entry.frame.totals.write_bytes_per_second ?? 0);
  return cpu <= 0 && io <= 0;
}

function matchesQuery(
  row: ResourceSessionRow,
  query: string,
  entry: SessionResourceEntry | undefined,
) {
  if (!query) return true;
  const haystack = [
    row.task_title,
    row.session_name ?? "",
    row.executor_label ?? "",
    row.executor_type ?? "",
    ...(entry?.frame.processes ?? []).map((process) => process.command || process.name),
  ]
    .join("\n")
    .toLowerCase();
  return haystack.includes(query.toLowerCase());
}

export function filterTaskRows(
  rows: ResourceSessionRow[],
  query: string,
  hideIdle: boolean,
  frames: Record<string, SessionResourceEntry>,
) {
  return rows.filter((row) => {
    const entry = rowEntry(frames, row.session_id);
    if (hideIdle && isIdleEntry(entry)) return false;
    return matchesQuery(row, query.trim(), entry);
  });
}

function sortValue(
  row: ResourceSessionRow,
  key: TaskSortKey,
  frames: Record<string, SessionResourceEntry>,
) {
  const entry = rowEntry(frames, row.session_id);
  switch (key) {
    case "executor":
      return (row.executor_label ?? row.executor_type ?? "").toLowerCase();
    case "cpu":
      return rowCpu(entry) ?? -1;
    case "ram":
      return rowMemory(entry) ?? -1;
    case "disk":
      return rowDisk(entry) ?? -1;
    default:
      return row.task_title.toLowerCase();
  }
}

export function sortTaskRows(
  rows: ResourceSessionRow[],
  key: TaskSortKey | null,
  direction: SortDirection,
  frames: Record<string, SessionResourceEntry>,
) {
  if (key === null) return rows;
  const sign = direction === "asc" ? 1 : -1;
  return [...rows].sort((a, b) => {
    const left = sortValue(a, key, frames);
    const right = sortValue(b, key, frames);
    if (typeof left === "number" && typeof right === "number") {
      const delta = (left - right) * sign;
      if (delta !== 0) return delta;
    } else {
      const comparison = String(left).localeCompare(String(right));
      if (comparison !== 0) return comparison * sign;
    }
    return a.session_id.localeCompare(b.session_id);
  });
}

/** Only a unique current workload with readable output can open. */
export function resolveOutputWorkload(
  workloads: WorkloadRunObservation[],
  workId: string | undefined,
): WorkloadRunObservation | null {
  if (!workId) return null;
  const matches = workloads.filter(
    (workload) =>
      workload.work_id === workId &&
      isWorkloadActionableState(workload.state) &&
      hasReadableOutput(workload.capabilities),
  );
  return matches.length === 1 ? matches[0] : null;
}
