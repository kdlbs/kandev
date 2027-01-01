import type { RecoveryReason, RecoveryStage, RecoverySummary, TaskSession } from "@/lib/types/http";
import { parseStrictRfc3339Timestamp } from "@/lib/utils/strict-timestamp";
import { summaryForSession } from "@/lib/session-recovery-summary";

/** Presentation timing bounds; these never grant launch authority. */
export const RECOVERY_SLOW_AFTER_MS = 15_000;
export const RECOVERY_NEXT_STEP_AFTER_MS = 60_000;

export type RecoveryFlowPhase =
  | "healthy"
  | "preparing"
  | "progress"
  | "slow"
  | "blocked"
  | "stopped"
  | "unavailable";
export type RecoveryIndicator = "progress" | "attention";

export type RecoveryProgressFlow = {
  active: boolean;
  phase: RecoveryFlowPhase;
  stage: RecoveryStage | null;
  reason: RecoveryReason | null;
  messageKey: string | null;
  nextStepKey: string | null;
  showSpinner: boolean;
  warning: boolean;
  showCheckAgain: boolean;
  sendBlocked: boolean;
  canEditDraft: boolean;
  indicator: RecoveryIndicator | null;
  anchorMs: number | null;
  elapsedMs: number;
};

export type RecoveryFlowOptions = {
  now?: number;
  progressStartedAt?: number | null;
};

export type RecoverySessionLike = Pick<TaskSession, "state" | "metadata" | "error_message"> &
  Partial<Pick<TaskSession, "id" | "task_id" | "recovery_summary" | "session_recovery_blocks">>;

export function hasUnconfirmedQueueDelivery(
  session: Pick<TaskSession, "session_recovery_blocks"> | null | undefined,
): boolean {
  return (
    session?.session_recovery_blocks?.some(
      (block) =>
        block.consumer_reference === "queue_dispatch" &&
        block.reason === "unknown_queue_dispatch_outcome",
    ) ?? false
  );
}

type SessionFacts = Pick<
  TaskSession,
  "state" | "metadata" | "error_message" | "recovery_summary" | "session_recovery_blocks"
>;

const STAGE_MESSAGE_KEYS: Record<RecoveryStage, string> = {
  checking: "task:recoveryStageChecking",
  waking: "task:recoveryStageWaking",
  attaching: "task:recoveryStageAttaching",
  verifying: "task:recoveryStageVerifying",
  replaying: "task:recoveryStageReplaying",
};

const SLOW_MESSAGE_KEYS: Record<RecoveryStage, string> = {
  checking: "task:recoverySlowChecking",
  waking: "task:recoverySlowWaking",
  attaching: "task:recoverySlowAttaching",
  verifying: "task:recoverySlowVerifying",
  replaying: "task:recoverySlowReplaying",
};

const STALLED_MESSAGE_KEYS: Record<RecoveryStage, string> = {
  checking: "task:recoveryStalledChecking",
  waking: "task:recoveryStalledWaking",
  attaching: "task:recoveryStalledAttaching",
  verifying: "task:recoveryStalledVerifying",
  replaying: "task:recoveryStalledReplaying",
};

const REASON_MESSAGE_KEYS: Record<RecoveryReason, string> = {
  provider_asleep: "task:recoveryReasonProviderAsleep",
  provider_missing: "task:recoveryReasonProviderMissing",
  controller_unavailable: "task:recoveryReasonControllerUnavailable",
  provider_timeout: "task:recoveryReasonProviderTimeout",
  provider_auth: "task:recoveryReasonProviderAuth",
  owner_mismatch: "task:recoveryReasonOwnerMismatch",
  missing_submission: "task:recoveryReasonMissingSubmission",
  replay_gap: "task:recoveryReasonReplayGap",
  provider_unavailable: "task:recoveryReasonProviderUnavailable",
  recovery_blocked: "task:recoveryReasonRecoveryBlocked",
};

export function recoveryProgressTimestampMs(value: string | undefined): number | null {
  if (!value) return null;
  const nanos = parseStrictRfc3339Timestamp(value);
  if (nanos === null) return null;
  return Number(nanos / BigInt(1_000_000));
}

export function effectiveRecoveryStage(summary: RecoverySummary | null | undefined): RecoveryStage {
  if (summary?.stage) return summary.stage;
  if (summary?.connection === "catching_up") return "replaying";
  return "checking";
}

function isActiveRecoveryConnection(summary: RecoverySummary | null | undefined): boolean {
  return summary?.connection === "reconnecting" || summary?.connection === "catching_up";
}

export function canRecheckRecoverySummary(summary: RecoverySummary | null | undefined): boolean {
  return Boolean(
    summary &&
    summary.connection === "reconnecting" &&
    summary.recheck_allowed === true &&
    !summary.workspace_lost &&
    !summary.send_blocked,
  );
}

export function canEditRecoveryDraft(summary: RecoverySummary | null | undefined): boolean {
  return isActiveRecoveryConnection(summary);
}

export function isRecoveryActivelyChecking(summary: RecoverySummary | null | undefined): boolean {
  return isActiveRecoveryConnection(summary);
}

export function isRecoverySubmissionBlocked(summary: RecoverySummary | null | undefined): boolean {
  if (!summary) return false;
  if (summary.send_blocked || summary.workspace_lost) return true;
  return (
    isRecoveryActivelyChecking(summary) ||
    summary.connection === "disconnected" ||
    summary.connection === "stopped"
  );
}

function emptyFlow(
  phase: RecoveryFlowPhase,
  extra: Partial<RecoveryProgressFlow> = {},
): RecoveryProgressFlow {
  return {
    active: false,
    phase,
    stage: null,
    reason: null,
    messageKey: null,
    nextStepKey: null,
    showSpinner: false,
    warning: false,
    showCheckAgain: false,
    sendBlocked: false,
    canEditDraft: false,
    indicator: null,
    anchorMs: null,
    elapsedMs: 0,
    ...extra,
  };
}

function finiteAnchor(value: number | null | undefined): number | null {
  return typeof value === "number" && Number.isFinite(value) ? value : null;
}

function priorityWarningMessageKey(summary: RecoverySummary): string | null {
  if (summary.workspace_lost) return "task:recoveryWorkspaceLostAdvice";
  if (summary.send_blocked || summary.output_recovery === "unavailable") {
    return "task:recoveryOutputUnavailableAdvice";
  }
  if (summary.history_integrity === "incomplete") return "task:recoveryHistoryIncompleteAdvice";
  return null;
}

function recoveryNextStepKey(reason: RecoveryReason, recheckAllowed: boolean): string {
  switch (reason) {
    case "owner_mismatch":
      return "task:recoveryNextStepOwner";
    case "provider_auth":
      return "task:recoveryNextStepCredentials";
    case "provider_missing":
      return "task:recoveryNextStepMissingWorkspace";
    case "missing_submission":
    case "replay_gap":
    case "recovery_blocked":
      return "task:recoveryNextStepInspect";
    case "provider_timeout":
    case "provider_unavailable":
    case "controller_unavailable":
      return recheckAllowed ? "task:recoveryNextStepCheckAgain" : "task:recoveryNextStepProvider";
    case "provider_asleep":
      return recheckAllowed ? "task:recoveryNextStepCheckAgain" : "task:recoveryNextStepWait";
  }
}

function activeRecoveryFlow(
  summary: RecoverySummary,
  stage: RecoveryStage,
  reason: RecoveryReason | null,
  anchorMs: number,
  elapsedMs: number,
): RecoveryProgressFlow {
  const recheckAllowed = canRecheckRecoverySummary(summary);
  const base = {
    ...emptyFlow("progress"),
    active: true,
    stage,
    reason,
    sendBlocked: true,
    canEditDraft: true,
    anchorMs,
    elapsedMs,
  };
  if (reason) {
    return {
      ...base,
      phase: "blocked",
      messageKey: REASON_MESSAGE_KEYS[reason],
      nextStepKey: recoveryNextStepKey(reason, recheckAllowed),
      warning: true,
      showCheckAgain: recheckAllowed,
      indicator: "attention",
    };
  }
  const priorityKey = priorityWarningMessageKey(summary);
  if (priorityKey) {
    return {
      ...base,
      phase: "blocked",
      messageKey: priorityKey,
      showCheckAgain: recheckAllowed,
      warning: true,
      indicator: "attention",
    };
  }
  if (elapsedMs >= RECOVERY_NEXT_STEP_AFTER_MS) {
    return {
      ...base,
      phase: "blocked",
      messageKey: STALLED_MESSAGE_KEYS[stage],
      nextStepKey: recheckAllowed ? "task:recoveryNextStepCheckAgain" : "task:recoveryNextStepWait",
      warning: true,
      showCheckAgain: recheckAllowed,
      indicator: "attention",
    };
  }
  if (elapsedMs >= RECOVERY_SLOW_AFTER_MS) {
    return {
      ...base,
      phase: "slow",
      messageKey: SLOW_MESSAGE_KEYS[stage],
      showSpinner: true,
      indicator: "progress",
    };
  }
  return {
    ...base,
    messageKey: STAGE_MESSAGE_KEYS[stage],
    showSpinner: true,
    indicator: "progress",
  };
}

function passiveRecoveryFlow(
  summary: RecoverySummary,
  reason: RecoveryReason | null,
  anchorMs: number,
  elapsedMs: number,
): RecoveryProgressFlow {
  if (summary.connection === "preparing") {
    return emptyFlow("preparing", { anchorMs });
  }
  if (summary.connection === "disconnected") {
    return {
      ...emptyFlow("unavailable"),
      reason,
      messageKey: "task:recoveryDisconnectedAdvice",
      warning: true,
      sendBlocked: true,
      canEditDraft: true,
      indicator: "attention",
      anchorMs,
      elapsedMs,
    };
  }
  if (summary.connection === "stopped") {
    return {
      ...emptyFlow("stopped"),
      reason,
      warning: Boolean(
        summary.workspace_lost ||
        summary.send_blocked ||
        summary.output_recovery === "unavailable" ||
        summary.output_recovery === "limited" ||
        summary.history_integrity === "incomplete" ||
        summary.history_integrity === "unverified",
      ),
      sendBlocked: isRecoverySubmissionBlocked(summary),
      indicator: summary.safe_action === "resume" || summary.send_blocked ? "attention" : null,
      anchorMs,
      elapsedMs,
    };
  }
  const warningKey = priorityWarningMessageKey(summary);
  const historyUnverified = summary.history_integrity === "unverified";
  const outputLimited = summary.output_recovery === "limited";
  if (warningKey || historyUnverified || outputLimited) {
    return {
      ...emptyFlow("unavailable"),
      warning: true,
      sendBlocked: isRecoverySubmissionBlocked(summary),
      indicator: "attention",
      anchorMs,
      elapsedMs,
    };
  }
  return emptyFlow("healthy", { anchorMs });
}

export function deriveRecoveryProgressFlow(
  summary: RecoverySummary | null | undefined,
  options: RecoveryFlowOptions = {},
): RecoveryProgressFlow {
  const now = options.now ?? Date.now();
  if (!summary) return emptyFlow("healthy");
  const stage = effectiveRecoveryStage(summary);
  const reason = summary.reason ?? null;
  const serverAnchor = recoveryProgressTimestampMs(summary.last_progress_at);
  const anchorMs = serverAnchor ?? finiteAnchor(options.progressStartedAt) ?? now;
  const elapsedMs = Math.max(0, now - anchorMs);
  if (isActiveRecoveryConnection(summary)) {
    return activeRecoveryFlow(summary, stage, reason, anchorMs, elapsedMs);
  }
  return passiveRecoveryFlow(summary, reason, anchorMs, elapsedMs);
}

/**
 * Names why a send is refused once recovery is blocked, in the recovery
 * notice's precedence. Null while recovery is healthy or still in progress.
 */
export function recoveryRefusalMessageKey(
  session: Partial<SessionFacts> | null | undefined,
  options: RecoveryFlowOptions = {},
): string | null {
  const summary = session ? summaryForSession(session as TaskSession) : null;
  if (!summary) return null;
  const priorityKey = priorityWarningMessageKey(summary);
  if (priorityKey && isRecoverySubmissionBlocked(summary)) return priorityKey;
  const flow = deriveRecoveryProgressFlow(summary, options);
  return flow.phase === "blocked" ? flow.messageKey : null;
}

export function recoveryIndicatorLabelKey(indicator: RecoveryIndicator): string {
  return indicator === "progress"
    ? "task:recoverySessionProgress"
    : "task:recoverySessionAttention";
}

/**
 * Derives the tab/picker recovery marker from the same session facts as the
 * composer while preserving healthy siblings and stale launch summaries.
 */
export function recoveryIndicatorForSession(
  session: RecoverySessionLike | null | undefined,
  summary: RecoverySummary | null | undefined,
  view?: { shouldRender?: boolean; stale?: boolean; flow?: RecoveryProgressFlow },
): RecoveryIndicator | null {
  if (!session || !summary || view?.stale) return null;
  const flow = view?.flow ?? deriveRecoveryProgressFlow(summary);
  if (summary.connection === "preparing") return null;
  if (flow.phase === "blocked" || flow.warning) return "attention";
  if (flow.phase === "progress" || flow.phase === "slow") return "progress";
  if (flow.phase === "stopped" && summary.safe_action === "resume") return "attention";
  return null;
}

/** Returns the timing anchor signature stored for a session's current stage. */
export function recoveryProgressSignature(
  summary: RecoverySummary | null | undefined,
  session?: RecoverySessionLike | null,
): string | null {
  if (summary) {
    if (!isActiveRecoveryConnection(summary) || summary.connection === "preparing") return null;
    return [
      summary.generation,
      summary.stage ?? "",
      summary.reason ?? "",
      summary.last_progress_at ?? "",
    ].join("|");
  }
  const recovery = session?.metadata?.agent_delivery_recovery;
  if (recovery && typeof recovery === "object" && !Array.isArray(recovery)) {
    const phase = (recovery as Record<string, unknown>).phase;
    if (phase === "reconnecting" || phase === "uncertain") return `active:${String(phase)}`;
  }
  return null;
}

/** Admission-level check for any user-visible or implicit dispatch path. */
export function isSessionSubmissionBlocked(
  session: Partial<SessionFacts> | null | undefined,
): boolean {
  if (!session) return false;
  const summary = summaryForSession(session as TaskSession);
  if (isRecoverySubmissionBlocked(summary)) return true;
  if (session.session_recovery_blocks?.length) return true;
  const recovery = session.metadata?.agent_delivery_recovery;
  if (recovery && typeof recovery === "object" && !Array.isArray(recovery)) {
    const phase = (recovery as Record<string, unknown>).phase;
    if (phase === "reconnecting" || phase === "uncertain") return true;
  }
  return false;
}

export function sessionRecoveryActivelyChecking(
  session: Partial<SessionFacts> | null | undefined,
): boolean {
  if (!session) return false;
  return isRecoveryActivelyChecking(summaryForSession(session as TaskSession));
}

/** Automatic Git reads require a verified live connection for this session. */
export function isSessionGitReadPaused(session: Partial<SessionFacts> | null | undefined): boolean {
  if (!session) return false;
  const summary = summaryForSession(session as TaskSession);
  if (summary) {
    return summary.connection !== "connected" && summary.connection !== "preparing";
  }
  const recovery = session.metadata?.agent_delivery_recovery;
  if (recovery && typeof recovery === "object" && !Array.isArray(recovery)) {
    const phase = (recovery as Record<string, unknown>).phase;
    if (phase === "reconnecting" || phase === "uncertain") return true;
  }
  return false;
}
