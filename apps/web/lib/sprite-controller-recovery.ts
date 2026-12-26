import type { AgentErrorCause } from "./types/task-status-summary";

const spriteControllerStartupReasons = new Set([
  "sprite_controller_size_mismatch",
  "sprite_controller_digest_mismatch",
  "sprite_controller_probe_failed",
  "sprite_controller_cleanup_failed",
  "sprite_controller_transport_failed",
  "sprite_controller_unknown",
]);

export function hasSpriteControllerStartupFailure(causes?: readonly AgentErrorCause[] | null) {
  return Boolean(
    causes?.some(
      (cause) =>
        cause.operation === "start" && spriteControllerStartupReasons.has(cause.reason ?? ""),
    ),
  );
}

export function isSpriteControllerStartupErrorForSession(
  error: import("./types/task-status-summary").TaskStatusSummaryActiveError | null | undefined,
  sessionId: string | null | undefined,
) {
  return Boolean(
    error &&
    sessionId &&
    error.scope === "session" &&
    error.session_id === sessionId &&
    error.phase === "bootstrap" &&
    !error.execution_id &&
    hasSpriteControllerStartupFailure(error.causes),
  );
}

export function isFreshSpriteControllerStartupFailure(
  session: { state: string; agent_execution_id?: string | null },
  causes?: readonly AgentErrorCause[] | null,
) {
  return (
    session.state === "FAILED" &&
    !session.agent_execution_id &&
    hasSpriteControllerStartupFailure(causes)
  );
}
