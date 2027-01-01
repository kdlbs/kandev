import type { RunEvent } from "@/lib/api/domains/office-runs-api";
import { parseTurnTimestamp } from "@/lib/state/slices/session/turn-actions";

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
  let latestClaimIndex = 0;
  for (let i = events.length - 1; i >= 0; i--) {
    if (events[i].event_type === "init") {
      latestClaimIndex = i;
      break;
    }
  }
  for (let i = events.length - 1; i >= latestClaimIndex; i--) {
    const event = events[i];
    if (parseTurnTimestamp(event.created_at) === null) continue;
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
