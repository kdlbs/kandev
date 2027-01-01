import type { TaskSession } from "@/lib/types/http";
import { resolveDefaultSessionId } from "./default-session";
import { parseTurnTimestamp } from "@/lib/state/slices/session/turn-actions";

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
    .filter((session) => activityTime(session) !== null)
    .sort(compareActivity)[0];
  if (latestActivity) return resolveDefaultSessionId(owned, latestActivity.id) ?? latestActivity.id;

  const primary = resolveMember(preferences.primarySessionId);
  if (primary) return primary;
  const membershipPrimary = resolveMember(owned.find((session) => session.is_primary)?.id);
  if (membershipPrimary) return membershipPrimary;

  const first = owned[0];
  return first ? (resolveDefaultSessionId(owned, first.id) ?? first.id) : null;
}

function activityTime(session: EntrySessionCandidate): bigint | null {
  return parseTurnTimestamp(session.last_activity_at ?? undefined);
}

/** Latest activity first; sessions without a timestamp last, then by id. */
function compareActivity(left: EntrySessionCandidate, right: EntrySessionCandidate): number {
  const leftTime = activityTime(left);
  const rightTime = activityTime(right);
  if (leftTime !== rightTime) {
    if (leftTime === null) return 1;
    if (rightTime === null) return -1;
    return leftTime > rightTime ? -1 : 1;
  }
  return left.id.localeCompare(right.id);
}
