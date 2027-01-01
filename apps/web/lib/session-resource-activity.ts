import type { SessionResourceEntry, SessionResourceFrame } from "@/lib/types/session-resources";

const CPU_CORES = 0.1;
const DISK_BYTES_PER_SECOND = 1024 * 1024;
const MEMORY_SHARE = 0.05;
const UNKNOWN_LIMIT_MEMORY_BYTES = 1024 * 1024 * 1024;
const COOLDOWN_MS = 10_000;
/** Allowance for transport delay on top of two advertised intervals. */
const FRESHNESS_GRACE_MS = 2_000;

export type ResourceActivity = {
  /** Receipt time of the last frame applied. */
  seen: number;
  active: boolean;
  quietSince: number | null;
};

export const IDLE_ACTIVITY: ResourceActivity = { seen: 0, active: false, quietSince: null };

export function freshnessMs(frame: SessionResourceFrame) {
  return frame.interval_seconds * 2000 + FRESHNESS_GRACE_MS;
}

/**
 * CPU and disk use the whole tree, so a busy MCP server or agent counts. Memory
 * uses the workload only, so an idle agent never counts by its size alone.
 */
function exceeds(frame: SessionResourceFrame, scale: number) {
  const { totals, workload, memory_limit_bytes: limit } = frame;
  const disk = (totals.read_bytes_per_second ?? 0) + (totals.write_bytes_per_second ?? 0);
  const memory = limit ? limit * MEMORY_SHARE : UNKNOWN_LIMIT_MEMORY_BYTES;
  return (
    (totals.cpu_cores ?? 0) >= CPU_CORES * scale ||
    disk >= DISK_BYTES_PER_SECOND * scale ||
    (workload.memory_bytes ?? 0) >= memory * scale
  );
}

export function stepResourceActivity(
  previous: ResourceActivity,
  entry: SessionResourceEntry | undefined,
): ResourceActivity {
  if (!entry || !entry.frame.available) return { ...IDLE_ACTIVITY, seen: entry?.receivedAt ?? 0 };
  const { frame, receivedAt: seen } = entry;
  if (exceeds(frame, 1)) return { seen, active: true, quietSince: null };
  if (!previous.active) return { ...IDLE_ACTIVITY, seen };
  // A missing CPU reading is not evidence of quiet.
  if (frame.totals.cpu_cores == null || exceeds(frame, 0.5)) {
    return { seen, active: true, quietSince: null };
  }
  const quietSince = previous.quietSince ?? seen;
  if (seen - quietSince >= COOLDOWN_MS) return { ...IDLE_ACTIVITY, seen };
  return { seen, active: true, quietSince };
}
