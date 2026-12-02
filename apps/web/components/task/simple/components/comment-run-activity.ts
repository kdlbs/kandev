import type { RunEvent } from "@/lib/api/domains/office-runs-api";
import { parseStrictRfc3339Timestamp } from "@/lib/utils/strict-timestamp";

const MILESTONE_LABELS = new Map([
  ["init", "task:commentRunClaimed"],
  ["adapter.invoke", "task:commentRunLaunchRequested"],
  ["runtime.action", "task:commentRunActionRecorded"],
  ["step", "task:commentRunTurnRecorded"],
  ["checkout.contended", "task:commentRunWaitingForWorkspace"],
] as const);

type MilestoneType = Parameters<(typeof MILESTONE_LABELS)["get"]>[0];

export function summarizeCommentRunActivity(events: RunEvent[]) {
  const milestones = [];
  let lastActivityAt: string | undefined;
  for (let i = events.length - 1; i >= 0; i--) {
    const event = events[i];
    if (parseStrictRfc3339Timestamp(event.created_at) === null) continue;
    const label = MILESTONE_LABELS.get(event.event_type as MilestoneType);
    if (label && milestones.length < 3) {
      milestones.push({ seq: event.seq, at: event.created_at, label });
    }
    if (!lastActivityAt && (event.event_type === "runtime.action" || event.event_type === "step")) {
      lastActivityAt = event.created_at;
    }
    if (lastActivityAt && milestones.length === 3) break;
  }
  return { milestones, lastActivityAt };
}
