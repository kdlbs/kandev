import type { TaskSession } from "@/lib/types/http";

type DefaultSessionCandidate = Pick<TaskSession, "id" | "default_session_id" | "task_id">;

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
  const target = current?.default_session_id;
  return target &&
    sessions.some((session) => session.id === target && session.task_id === current?.task_id)
    ? target
    : sessionId;
}
