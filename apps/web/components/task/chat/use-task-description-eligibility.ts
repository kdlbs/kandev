"use client";

import { useAppStore } from "@/components/state-provider";
import type { TaskSession } from "@/lib/types/http";

/**
 * The raw task description fallback needs a resolved, fully hydrated session
 * snapshot and must not appear for workflow replacement sessions.
 */
export function useTaskDescriptionEligibility(
  session: TaskSession | null | undefined,
  taskId: string | null,
): boolean {
  const sessionSnapshotResolved = useAppStore((state) => {
    if (!taskId || !session?.id) return false;
    const authoritative = state.taskSessions?.authoritativeBySessionId;
    if (authoritative) return authoritative[session.id] === true;
    return state.taskSessionsByTask?.loadedByTaskId?.[taskId] === true;
  });
  return (
    Boolean(session) &&
    session?.task_id === taskId &&
    sessionSnapshotResolved &&
    session?.metadata?.workflow_replacement !== true
  );
}
