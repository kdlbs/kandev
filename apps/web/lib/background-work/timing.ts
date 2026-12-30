import type { WorkloadRunObservation } from "@/lib/types/background-work";
import { parseStrictRfc3339Timestamp } from "@/lib/utils/strict-timestamp";
import { isActiveWorkload } from "./workload-views";

const NANOSECONDS_PER_MILLISECOND = BigInt(1_000_000);
const NANOSECONDS_PER_SECOND = BigInt(1_000_000_000);

/** Epoch milliseconds of the current run's start, or null without a valid one. */
export function workloadStartedAt(workload: WorkloadRunObservation): number | null {
  const start = parseStrictRfc3339Timestamp(workload.started_at ?? undefined);
  return start === null ? null : Number(start / NANOSECONDS_PER_MILLISECOND);
}

/** Time since the start of an active job. A future start has no elapsed time. */
export function workloadElapsedSeconds(
  workload: WorkloadRunObservation,
  now: number,
): number | null {
  if (!isActiveWorkload(workload)) return null;
  const start = workloadStartedAt(workload);
  return start === null || start > now ? null : Math.floor((now - start) / 1000);
}

/**
 * Run time of a job with a known outcome. Ended and unknown jobs have none,
 * because their finish can be the time Kandev noticed the end.
 */
export function workloadDurationSeconds(workload: WorkloadRunObservation): number | null {
  if (!["completed", "failed", "interrupted"].includes(workload.state)) return null;
  const start = parseStrictRfc3339Timestamp(workload.started_at ?? undefined);
  const finish = parseStrictRfc3339Timestamp(workload.finished_at ?? undefined);
  if (start === null || finish === null || finish < start) return null;
  return Number((finish - start) / NANOSECONDS_PER_SECOND);
}
