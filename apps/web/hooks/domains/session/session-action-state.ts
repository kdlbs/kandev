import type { TaskSession, TaskSessionState } from "@/lib/types/http";

/** Identifies active states eligible for Stop. */
export function isSessionStoppable(s: TaskSessionState): boolean {
  return s === "RUNNING" || s === "STARTING" || s === "WAITING_FOR_INPUT";
}
/** Idle sessions can restart only when they still own an agent execution. */
export function isSessionRestartable(session: TaskSession | undefined): session is TaskSession {
  return (
    !!session &&
    (isSessionStoppable(session.state) ||
      (session.state === "IDLE" && !!session.agent_execution_id))
  );
}
/** Excludes starting and running sessions from the menu's deletion eligibility. */
export function isSessionDeletable(s: TaskSessionState): boolean {
  return s !== "RUNNING" && s !== "STARTING";
}
/** Identifies terminal states eligible for normal same-session Resume. */
export function isSessionResumable(s: TaskSessionState): boolean {
  return s === "COMPLETED" || s === "FAILED" || s === "CANCELLED";
}
