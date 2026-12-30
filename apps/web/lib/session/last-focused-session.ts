import { getStoredLastSession } from "@/lib/local-storage";

type LastSessionByTaskId = Record<string, string>;

/**
 * The session to reopen for a task: this page's record, else the one stored
 * before a reload. Callers must check that the task still lists it.
 */
export function getLastFocusedSessionId(
  taskId: string,
  lastSessionByTaskId: LastSessionByTaskId,
): string | null {
  return lastSessionByTaskId[taskId] ?? getStoredLastSession(taskId);
}

/** A stored session this page has not seen yet; only the session list can confirm it. */
export function getUnconfirmedLastSessionId(
  taskId: string,
  lastSessionByTaskId: LastSessionByTaskId,
  environmentIdBySessionId: Record<string, string>,
): string | null {
  if (lastSessionByTaskId[taskId]) return null;
  const stored = getStoredLastSession(taskId);
  return stored && !environmentIdBySessionId[stored] ? stored : null;
}
