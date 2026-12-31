import type { TaskSession } from "@/lib/types/http";
import { resolveDefaultSessionId } from "./default-session";

export type EntrySessionCandidate = Pick<
  TaskSession,
  "id" | "task_id" | "default_session_id" | "state" | "is_primary"
> & { last_activity_at?: string | null };

export type EntrySessionPreferences = {
  taskId?: string;
  explicitSessionId?: string | null;
  rememberedSessionId?: string | null;
  primarySessionId?: string | null;
};

export function resolveEntrySessionId(
  sessions: readonly EntrySessionCandidate[],
  preferences: EntrySessionPreferences = {},
): string | null {
  const owned = preferences.taskId
    ? sessions.filter((session) => session.task_id === preferences.taskId)
    : [...sessions];
  const resolveMember = (sessionId: string | null | undefined) => {
    const member = sessionId && owned.find((session) => session.id === sessionId);
    if (!member) return null;
    return resolveDefaultSessionId(owned, member.id) ?? member.id;
  };

  // An explicitly requested session is never swapped for its replacement.
  const explicit = owned.find((session) => session.id === preferences.explicitSessionId);
  if (explicit) return explicit.id;
  const remembered = resolveMember(preferences.rememberedSessionId);
  if (remembered) return remembered;

  const running = [...owned]
    .filter((session) => session.state === "RUNNING")
    .sort(compareActivity)[0];
  if (running) return resolveDefaultSessionId(owned, running.id) ?? running.id;

  const latestActivity = [...owned]
    .filter(
      (session) =>
        session.last_activity_at && Number.isFinite(Date.parse(session.last_activity_at)),
    )
    .sort(compareActivity)[0];
  if (latestActivity) return resolveDefaultSessionId(owned, latestActivity.id) ?? latestActivity.id;

  const primary = resolveMember(preferences.primarySessionId);
  if (primary) return primary;
  const membershipPrimary = resolveMember(owned.find((session) => session.is_primary)?.id);
  if (membershipPrimary) return membershipPrimary;

  const first = owned[0];
  return first ? (resolveDefaultSessionId(owned, first.id) ?? first.id) : null;
}

function compareActivity(left: EntrySessionCandidate, right: EntrySessionCandidate): number {
  const leftTime = Date.parse(left.last_activity_at ?? "");
  const rightTime = Date.parse(right.last_activity_at ?? "");
  const leftValue = Number.isFinite(leftTime) ? leftTime : Number.NEGATIVE_INFINITY;
  const rightValue = Number.isFinite(rightTime) ? rightTime : Number.NEGATIVE_INFINITY;
  return rightValue - leftValue || left.id.localeCompare(right.id);
}
