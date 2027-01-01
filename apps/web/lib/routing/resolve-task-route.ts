import { fetchTask, listTaskSessions } from "@/lib/api";
import { getStoredLastSession } from "@/lib/local-storage";
import { resolveEntrySessionId } from "@/lib/session/entry-session";

export async function resolveTaskRoute(taskId: string, requestedSessionId?: string) {
  const [task, allSessionsResponse] = await Promise.all([
    fetchTask(taskId, { cache: "no-store" }),
    listTaskSessions(taskId, { cache: "no-store" }),
  ]);
  const sessions = allSessionsResponse.sessions ?? [];

  const ownedSessions = sessions.filter((session) => session.task_id === taskId);
  const sessionId = resolveEntrySessionId(ownedSessions, {
    taskId,
    explicitSessionId: requestedSessionId,
    rememberedSessionId: getStoredLastSession(taskId),
    primarySessionId: task.primary_session_id,
  });
  return {
    task,
    sessionId,
    allSessionsResponse: { sessions: ownedSessions, total: ownedSessions.length },
  };
}
