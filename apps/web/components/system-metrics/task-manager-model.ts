import { hasReadableOutput, isWorkloadActionableState } from "@/lib/background-work/capabilities";
import type {
  SessionResourceEntry,
  SessionResourceProcess,
  ResourceSessionRow,
} from "@/lib/types/session-resources";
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

export function rowCpuShare(entry: SessionResourceEntry | undefined) {
  const cpu = rowCpu(entry);
  const capacity = entry?.frame.cpu_capacity_cores;
  return cpu != null && capacity != null && capacity > 0 ? cpu / capacity : null;
}

const IDLE_CPU_CORES = 0.05;
const IDLE_DISK_BYTES_PER_SECOND = 512 * 1024;

export function isIdleEntry(entry: SessionResourceEntry | undefined) {
  if (!entry?.frame.available) return false;
  const cpu = entry.frame.totals.cpu_cores ?? 0;
  const io =
    (entry.frame.totals.read_bytes_per_second ?? 0) +
    (entry.frame.totals.write_bytes_per_second ?? 0);
  return cpu < IDLE_CPU_CORES && io < IDLE_DISK_BYTES_PER_SECOND;
}

export function idleSummary(
  rows: ResourceSessionRow[],
  frames: Record<string, SessionResourceEntry>,
) {
  let count = 0;
  let memory = 0;
  for (const row of rows) {
    const entry = rowEntry(frames, row.session_id);
    if (!isIdleEntry(entry)) continue;
    count += 1;
    memory += rowMemory(entry) ?? 0;
  }
  return { count, memory };
}

export type MachineTotals = {
  key: string;
  host: boolean;
  label: string;
  cpuUsed: number;
  cpuTotal: number;
  memoryUsed: number;
  memoryTotal: number;
};

export function isHostExecutor(executorType: string | undefined) {
  return (
    !executorType ||
    executorType === "local" ||
    executorType === "local_pc" ||
    executorType === "worktree"
  );
}

/** Sums task readings per machine without combining capacities across machines. */
type MachineGroup = MachineTotals & { hasCpu: boolean; hasMemory: boolean };

function accumulateMachine(group: MachineGroup, frame: SessionResourceEntry["frame"]) {
  if (frame.totals.cpu_cores != null) {
    group.cpuUsed += frame.totals.cpu_cores;
    group.hasCpu = true;
  }
  if (frame.cpu_capacity_cores != null && frame.cpu_capacity_cores > 0) {
    group.cpuTotal = Math.max(group.cpuTotal, frame.cpu_capacity_cores);
  }
  if (frame.totals.memory_bytes != null) {
    group.memoryUsed += frame.totals.memory_bytes;
    group.hasMemory = true;
  }
  if (frame.memory_limit_bytes != null && frame.memory_limit_bytes > 0) {
    group.memoryTotal = Math.max(group.memoryTotal, frame.memory_limit_bytes);
  }
}

function newMachineGroup(key: string, host: boolean, label: string): MachineGroup {
  return {
    key,
    host,
    label,
    cpuUsed: 0,
    cpuTotal: 0,
    memoryUsed: 0,
    memoryTotal: 0,
    hasCpu: false,
    hasMemory: false,
  };
}

export function machineTotals(
  rows: ResourceSessionRow[],
  frames: Record<string, SessionResourceEntry>,
): MachineTotals[] {
  const groups = new Map<string, MachineGroup>();
  for (const row of rows) {
    const entry = rowEntry(frames, row.session_id);
    if (!entry?.frame.available) continue;
    const host = isHostExecutor(row.executor_type);
    const label = host ? "" : row.executor_label || row.executor_type || "";
    const key = host ? "host" : `remote:${label || row.session_id}`;
    const group = groups.get(key) ?? newMachineGroup(key, host, label);
    accumulateMachine(group, entry.frame);
    groups.set(key, group);
  }
  return [...groups.values()]
    .filter(
      (group) => group.hasCpu && group.hasMemory && group.cpuTotal > 0 && group.memoryTotal > 0,
    )
    .map(({ hasCpu: _hasCpu, hasMemory: _hasMemory, ...group }) => group);
}

export function topProcesses(processes: SessionResourceProcess[], limit = 5) {
  return [...processes]
    .sort(
      (a, b) =>
        (b.cpu_cores ?? 0) - (a.cpu_cores ?? 0) || (b.memory_bytes ?? 0) - (a.memory_bytes ?? 0),
    )
    .slice(0, limit);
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

export type ProcessTreeRow = {
  process: SessionResourceProcess;
  depth: number;
};

type SubtreeUsage = { cpu: number; memory: number };

/**
 * Totals each process with its descendants in one pass over the children map.
 * A parent cycle cannot recurse forever; a process reached again through the
 * cycle is counted at its partial total. Live process tables have no cycles.
 */
function subtreeUsage(
  byPid: Map<number, SessionResourceProcess>,
  children: Map<number, SessionResourceProcess[]>,
) {
  const usage = new Map<number, SubtreeUsage>();
  const total = (process: SessionResourceProcess): SubtreeUsage => {
    const known = usage.get(process.pid);
    if (known) return known;
    const sum = { cpu: process.cpu_cores ?? 0, memory: process.memory_bytes ?? 0 };
    usage.set(process.pid, sum);
    for (const child of children.get(process.pid) ?? []) {
      const childTotal = total(child);
      sum.cpu += childTotal.cpu;
      sum.memory += childTotal.memory;
    }
    return sum;
  };
  for (const process of byPid.values()) total(process);
  return usage;
}

function bySubtreeUsage(usage: Map<number, SubtreeUsage>) {
  return (left: SessionResourceProcess, right: SessionResourceProcess) => {
    const a = usage.get(left.pid);
    const b = usage.get(right.pid);
    return (
      (b?.cpu ?? 0) - (a?.cpu ?? 0) || (b?.memory ?? 0) - (a?.memory ?? 0) || left.pid - right.pid
    );
  };
}

/** Flattens process rows into a parent-first tree with cycle-safe roots. */
export function orderProcessTree(processes: SessionResourceProcess[]): ProcessTreeRow[] {
  const byPid = new Map<number, SessionResourceProcess>();
  for (const process of processes) {
    if (!byPid.has(process.pid)) byPid.set(process.pid, process);
  }
  const children = new Map<number, SessionResourceProcess[]>();
  const roots: SessionResourceProcess[] = [];
  for (const process of byPid.values()) {
    const parent = process.parent_pid;
    if (!parent || parent === process.pid || !byPid.has(parent)) {
      roots.push(process);
      continue;
    }
    const list = children.get(parent) ?? [];
    list.push(process);
    children.set(parent, list);
  }
  const compare = bySubtreeUsage(subtreeUsage(byPid, children));
  roots.sort(compare);
  for (const list of children.values()) list.sort(compare);
  const result: ProcessTreeRow[] = [];
  const visited = new Set<number>();
  const visit = (process: SessionResourceProcess, depth: number) => {
    if (visited.has(process.pid)) return;
    visited.add(process.pid);
    result.push({ process, depth });
    for (const child of children.get(process.pid) ?? []) visit(child, depth + 1);
  };
  for (const root of roots) visit(root, 0);
  for (const process of [...byPid.values()].sort(compare)) visit(process, 0);
  return result;
}
