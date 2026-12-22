import type { SessionPrepareState } from "@/lib/state/slices/session-runtime/types";
import type { TaskSession } from "@/lib/types/http";
import { isFreshSpriteControllerStartupFailure } from "@/lib/sprite-controller-recovery";
import { readLastAgentError } from "@/lib/session-last-agent-error";

export function isSpriteSetupFailure(session: TaskSession | null | undefined) {
  if (!session) return false;
  return isFreshSpriteControllerStartupFailure(
    session,
    readLastAgentError(session.metadata)?.causes,
  );
}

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
