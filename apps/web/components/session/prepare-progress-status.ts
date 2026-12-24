import type {
  PrepareStepInfo,
  SessionPrepareState,
} from "@/lib/state/slices/session-runtime/types";
import type { TaskSession } from "@/lib/types/http";
import { isFreshSpriteControllerStartupFailure } from "@/lib/sprite-controller-recovery";
import { readLastAgentError } from "@/lib/session-last-agent-error";
import { stripAnsi } from "@/lib/utils/ansi";

export function failedStepErrorDuplicatesSummary(
  summary: string | undefined,
  visibleSteps: PrepareStepInfo[],
): boolean {
  const normalizedSummary = stripAnsi(summary ?? "").trim();
  if (!normalizedSummary) return false;
  return visibleSteps.some(
    (step) =>
      step.status === "failed" &&
      Boolean(step.error) &&
      step.kind?.startsWith("agent_mcp_") !== true &&
      stripAnsi(step.error ?? "").trim() === normalizedSummary,
  );
}

export function formatStepDuration(startedAt?: string, endedAt?: string): string | null {
  if (!startedAt || !endedAt) return null;
  const ms = new Date(endedAt).getTime() - new Date(startedAt).getTime();
  if (ms < 0 || Number.isNaN(ms)) return null;
  if (ms < 1000) return `${ms}ms`;
  const secs = Math.round(ms / 1000);
  if (secs < 60) return `${secs}s`;
  const mins = Math.floor(secs / 60);
  const remSecs = secs % 60;
  return remSecs > 0 ? `${mins}m ${remSecs}s` : `${mins}m`;
}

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
