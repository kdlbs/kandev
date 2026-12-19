import type { SessionPrepareState } from "@/lib/state/slices/session-runtime/types";
import type { TaskSession } from "@/lib/types/http";

export function failedPreparationWithoutAttempt(
  sessionId: string,
  session: TaskSession | null | undefined,
) {
  const attemptId = session?.metadata?.agent_start_attempt_id;
  if (
    session?.state !== "FAILED" ||
    session.agent_execution_id ||
    (typeof attemptId === "string" && attemptId.length > 0)
  ) {
    return null;
  }
  return {
    status: "failed" as const,
    prepareState: {
      sessionId,
      status: "failed",
      steps: [],
      errorMessage: session.error_message,
    } satisfies SessionPrepareState,
  };
}
