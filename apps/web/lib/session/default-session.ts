import type { TaskSession } from "@/lib/types/http";
import { parseStrictRfc3339Timestamp } from "@/lib/utils/strict-timestamp";
import { isTerminalSessionState } from "@/lib/ws/handlers/session-selection";

// i18n-exempt: Backend dynamic-route state token, never rendered.
const ROUTE_STATE_ACTION_REQUIRED = "action_required";

type DefaultSessionCandidate = Pick<
  TaskSession,
  "id" | "state" | "started_at" | "error_message" | "route_state" | "session_recovery_blocks"
>;

/**
 * A session that can no longer serve as the task's default conversation:
 * terminal, waiting behind a recorded error (including a launch refused while
 * recovery after a backend restart is still in progress), or awaiting a
 * recovery decision.
 */
export function isDeadDefaultSession(session: DefaultSessionCandidate): boolean {
  return (
    isTerminalSessionState(session.state) ||
    (session.state === "WAITING_FOR_INPUT" && !!session.error_message) ||
    session.route_state === ROUTE_STATE_ACTION_REQUIRED ||
    (session.session_recovery_blocks?.length ?? 0) > 0
  );
}

function isHealthyLiveSession(session: DefaultSessionCandidate): boolean {
  return (
    (session.state === "RUNNING" || session.state === "WAITING_FOR_INPUT") &&
    !isDeadDefaultSession(session)
  );
}

/**
 * Returns the session a task should open on, given the session it would
 * otherwise open (normally the primary). When that session is dead and a
 * session started after it is healthy and live, the newest such session wins;
 * otherwise the given session is kept.
 */
export function resolveDefaultSessionId(
  sessions: readonly DefaultSessionCandidate[],
  sessionId: string,
): string;
export function resolveDefaultSessionId(
  sessions: readonly DefaultSessionCandidate[],
  sessionId: string | null | undefined,
): string | null | undefined;
export function resolveDefaultSessionId(
  sessions: readonly DefaultSessionCandidate[],
  sessionId: string | null | undefined,
): string | null | undefined {
  if (!sessionId) return sessionId;
  const current = sessions.find((session) => session.id === sessionId);
  if (!current || !isDeadDefaultSession(current)) return sessionId;
  const currentStartedAt = parseStrictRfc3339Timestamp(current.started_at);
  if (currentStartedAt === null) return sessionId;
  let newest: { id: string; startedAt: bigint } | null = null;
  for (const session of sessions) {
    if (session.id === sessionId || !isHealthyLiveSession(session)) continue;
    const startedAt = parseStrictRfc3339Timestamp(session.started_at);
    if (startedAt === null || startedAt <= currentStartedAt) continue;
    if (!newest || startedAt > newest.startedAt) newest = { id: session.id, startedAt };
  }
  return newest?.id ?? sessionId;
}
