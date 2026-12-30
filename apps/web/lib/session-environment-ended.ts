import type { TaskSessionState } from "@/lib/types/http";

const SESSION_TERMINAL_STATES = new Set<TaskSessionState>(["COMPLETED", "FAILED", "CANCELLED"]);

export function isSessionEnded(state: TaskSessionState | null | undefined): boolean {
  return state != null && SESSION_TERMINAL_STATES.has(state);
}

/**
 * Whether every session sharing this environment has ended.
 *
 * Shell terminals and files are environment-scoped. The selected conversation
 * is not a proxy for the whole environment: an ended session can share it with
 * a live sibling. Refuse only on positive knowledge: sessions for this
 * environment are known, and every one of them is terminal.
 */
export function isEnvironmentEnded(
  environmentId: string | null | undefined,
  sessionStateById: Record<string, TaskSessionState | undefined>,
  environmentIdBySessionId: Record<string, string>,
): boolean {
  if (!environmentId) return false;
  const sessionIds = Object.keys(environmentIdBySessionId).filter(
    (id) => environmentIdBySessionId[id] === environmentId,
  );
  if (sessionIds.length === 0) return false;
  return sessionIds.every((id) => isSessionEnded(sessionStateById[id]));
}
