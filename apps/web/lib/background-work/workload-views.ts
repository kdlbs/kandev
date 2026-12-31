import type { WorkloadRunObservation } from "@/lib/types/background-work";
import type { CommandWait, Message } from "@/lib/types/http";
import { parseStrictRfc3339Timestamp } from "@/lib/utils/strict-timestamp";

export type BackgroundWorkTab = "active" | "history";

/** True for the workloads the composer chip counts and summarizes. */
export function isRunningWorkload(workload: WorkloadRunObservation): boolean {
  return workload.state === "running";
}

/** True for the workloads the overview Active tab lists. */
export function isActiveWorkload(workload: WorkloadRunObservation): boolean {
  return workload.state === "running" || workload.state === "waiting";
}

/** True for the workloads the overview History tab lists. Unknown is history,
 *  not terminal: its actual status is preserved and it can return to Active. */
export function isHistoryWorkload(workload: WorkloadRunObservation): boolean {
  return !isActiveWorkload(workload);
}

/**
 * Keeps the accepted list intact while guaranteeing one row per work id. A
 * newer revision wins, and first-seen order is preserved for stable rendering.
 */
export function uniqueWorkloads(
  workloads: readonly WorkloadRunObservation[],
): WorkloadRunObservation[] {
  const accepted = new Map<string, WorkloadRunObservation>();
  for (const workload of workloads) {
    const previous = accepted.get(workload.work_id);
    if (!previous || workload.revision >= previous.revision) {
      accepted.set(workload.work_id, workload);
    }
  }
  return [...accepted.values()];
}

export function selectRunningWorkloads(
  workloads: readonly WorkloadRunObservation[],
): WorkloadRunObservation[] {
  return uniqueWorkloads(workloads).filter(isRunningWorkload);
}

export function selectActiveWorkloads(
  workloads: readonly WorkloadRunObservation[],
): WorkloadRunObservation[] {
  return uniqueWorkloads(workloads).filter(isActiveWorkload);
}

export function selectHistoryWorkloads(
  workloads: readonly WorkloadRunObservation[],
): WorkloadRunObservation[] {
  return uniqueWorkloads(workloads).filter(isHistoryWorkload);
}

export function selectWorkloadsForTab(
  workloads: readonly WorkloadRunObservation[],
  tab: BackgroundWorkTab,
): WorkloadRunObservation[] {
  return tab === "active" ? selectActiveWorkloads(workloads) : selectHistoryWorkloads(workloads);
}

/** Initial overview tab once the first fetch settles. */
export function resolveInitialBackgroundWorkTab(
  workloads: readonly WorkloadRunObservation[],
): BackgroundWorkTab {
  return selectActiveWorkloads(workloads).length > 0 ? "active" : "history";
}

/** Case-insensitive title/kind search. An empty query keeps every row. */
export function filterWorkloadsByQuery(
  workloads: readonly WorkloadRunObservation[],
  query: string,
): WorkloadRunObservation[] {
  const normalized = query.trim().toLowerCase();
  if (!normalized) return [...workloads];
  return workloads.filter(
    (workload) =>
      workload.title.toLowerCase().includes(normalized) ||
      workload.kind.toLowerCase().includes(normalized),
  );
}

const OPENCODE_ACP_AGENT_NAME = "opencode-acp";

type RecentMessage = Pick<Message, "author_type" | "created_at">;

export type RecentUnknownWorkloadsInput = {
  agentName: string | null | undefined;
  workloads: readonly WorkloadRunObservation[];
  messages: readonly RecentMessage[];
  commandWait?: CommandWait | null;
  processDetected?: boolean;
};

function recentMessageBoundary(messages: readonly RecentMessage[]): bigint | null {
  let latestUser: bigint | null = null;
  let oldest: bigint | null = null;
  for (const message of messages) {
    const timestamp = parseStrictRfc3339Timestamp(message.created_at);
    if (timestamp === null) continue;
    if (oldest === null || timestamp < oldest) oldest = timestamp;
    if (message.author_type === "user" && (latestUser === null || timestamp > latestUser)) {
      latestUser = timestamp;
    }
  }
  return latestUser ?? oldest;
}

/**
 * Counts unknown jobs started after the latest loaded user message for the
 * idle OpenCode composer label. Without a user message, the oldest loaded
 * message is the limit. Running jobs, command waits and process indicators
 * keep the label hidden.
 */
export function countRecentUnknownWorkloads({
  agentName,
  workloads,
  messages,
  commandWait,
  processDetected = false,
}: RecentUnknownWorkloadsInput): number {
  if (agentName !== OPENCODE_ACP_AGENT_NAME) return 0;
  if (commandWait || processDetected) return 0;

  const rows = uniqueWorkloads(workloads);
  if (rows.some(isRunningWorkload)) return 0;

  const boundary = recentMessageBoundary(messages);
  if (boundary === null) return 0;

  let count = 0;
  for (const workload of rows) {
    // History lists no subagent rows, so they are not counted here either.
    if (workload.state !== "unknown" || workload.kind === "subagent") continue;
    const startedAt = parseStrictRfc3339Timestamp(workload.started_at ?? undefined);
    if (startedAt !== null && startedAt > boundary) count += 1;
  }
  return count;
}
