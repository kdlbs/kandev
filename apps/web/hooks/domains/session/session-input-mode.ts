import type { TaskSession } from "@/lib/types/http";

export type SessionInputMode = "direct" | "queue" | "unavailable";

/**
 * Derives promptability for one selected session.
 *
 * Task-wide activity is deliberately not an input: another session working
 * must never force this session's prompt into the queue.
 */
export function deriveSessionInputMode(
  session:
    | Pick<TaskSession, "state" | "foreground_activity" | "supports_steering">
    | null
    | undefined,
  queuedCount = 0,
): SessionInputMode {
  if (!session) return "unavailable";
  if (
    session.state === "CREATED" ||
    session.state === "IDLE" ||
    session.state === "WAITING_FOR_INPUT"
  ) {
    return "direct";
  }
  if (session.state === "STARTING") return "queue";
  if (session.state !== "RUNNING") return "unavailable";
  // Every RUNNING turn queues ordinary input. Concurrent steering and
  // foreground-handoff experiments are withdrawn, so legacy capability or
  // activity fields never open a direct-send path.
  void queuedCount;
  return "queue";
}

/** Whether the selected session has an active foreground turn that can be replaced. */
export function hasReplaceableTurn(
  session:
    | Pick<TaskSession, "state" | "foreground_activity" | "cancellation_pending">
    | null
    | undefined,
): boolean {
  return (
    session?.state === "RUNNING" &&
    session.foreground_activity !== "background" &&
    session.cancellation_pending !== true
  );
}
