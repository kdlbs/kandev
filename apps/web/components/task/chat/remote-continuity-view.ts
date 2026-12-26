import type { RecoveryReason, RecoveryStage, RecoverySummary, TaskSession } from "@/lib/types/http";
import {
  hasRecoveryWarning,
  isCompactConnectedSummary,
  summaryForSession,
} from "@/lib/session-recovery-summary";
import {
  canEditRecoveryDraft,
  canRecheckRecoverySummary,
  deriveRecoveryProgressFlow,
  isRecoverySubmissionBlocked,
  recoveryIndicatorForSession,
  type RecoveryFlowPhase,
  type RecoveryIndicator,
} from "@/lib/session-recovery-flow";
import { readLastAgentErrorIncludingDismissed } from "@/lib/session-last-agent-error";
import {
  readAgentDeliveryHistoryGaps,
  readAgentDeliveryRecovery,
} from "@/lib/session-agent-delivery-recovery";
import { isFreshSpriteControllerStartupFailure } from "@/lib/sprite-controller-recovery";
import { isEnvironmentSetupError } from "./messages/agent-error-label";

type SessionRecoveryContext = Pick<TaskSession, "state" | "metadata" | "error_message"> &
  Partial<
    Pick<
      TaskSession,
      "session_recovery_blocks" | "agent_execution_id" | "downstream_acp_session_id"
    >
  >;

export type RemoteContinuityView = {
  shouldRender: boolean;
  compact: boolean;
  adviceKey: string | null;
  warning: boolean;
  showDetails: boolean;
  showResume: boolean;
  showStartFresh: boolean;
  connectedFallback: boolean;
  phase: RecoveryFlowPhase;
  stage: RecoveryStage | null;
  reason: RecoveryReason | null;
  nextStepKey: string | null;
  showSpinner: boolean;
  showCheckAgain: boolean;
  sendBlocked: boolean;
  canEditDraft: boolean;
  indicator: RecoveryIndicator | null;
  stale: boolean;
};

function adviceKeyForSummary(summary: RecoverySummary | null): string | null {
  if (!summary) return "task:recoveryChecking";
  if (summary.workspace_lost) return "task:recoveryWorkspaceLostAdvice";
  if (summary.send_blocked || summary.output_recovery === "unavailable") {
    return "task:recoveryOutputUnavailableAdvice";
  }
  if (summary.history_integrity === "incomplete") return "task:recoveryHistoryIncompleteAdvice";
  if (summary.connection === "reconnecting") return "task:recoveryReconnectingAdvice";
  if (summary.connection === "catching_up") return "task:recoveryCatchingUpAdvice";
  if (summary.connection === "preparing") return null;
  if (summary.connection === "disconnected") return "task:recoveryDisconnectedAdvice";
  if (summary.history_integrity === "unverified") return "task:recoveryHistoryUnverifiedAdvice";
  if (summary.output_recovery === "limited") return "task:recoveryOutputLimitedAdvice";
  if (summary.connection === "stopped" && summary.safe_action === "resume") {
    return "task:recoveryStoppedAdvice";
  }
  return null;
}

function activeLaunchAttemptId(session: SessionRecoveryContext): string | null {
  if (session.state !== "STARTING") return null;
  const attemptID = session.metadata?.agent_start_attempt_id;
  return typeof attemptID === "string" && attemptID.trim() ? attemptID : null;
}

function latestLaunchAttemptId(session: SessionRecoveryContext): string | null {
  const attemptID = session.metadata?.agent_start_attempt_id;
  return typeof attemptID === "string" && attemptID.trim() ? attemptID : null;
}

function hasActiveRecoveryEvidence(session: SessionRecoveryContext): boolean {
  const recovery = session.metadata?.agent_delivery_recovery;
  if (recovery && typeof recovery === "object" && !Array.isArray(recovery)) {
    const phase = (recovery as Record<string, unknown>).phase;
    if (phase === "reconnecting" || phase === "uncertain") return true;
  }
  return Boolean(session.session_recovery_blocks?.length);
}

function hasConfirmedFreshSpriteControllerFailure(session: SessionRecoveryContext): boolean {
  const causes = readLastAgentErrorIncludingDismissed(session.metadata)?.causes ?? [];
  return isFreshSpriteControllerStartupFailure(session, causes);
}

function hasPersistedDeliveryEvidence(
  metadata: Record<string, unknown> | null | undefined,
): boolean {
  if (!metadata) return false;
  if (metadata.agent_delivery_recovery != null || readAgentDeliveryRecovery(metadata)) return true;
  if (readAgentDeliveryHistoryGaps(metadata).length > 0) return true;
  const gaps = metadata.agent_delivery_history_gaps;
  return Boolean(
    gaps &&
    typeof gaps === "object" &&
    !Array.isArray(gaps) &&
    Object.keys(gaps as Record<string, unknown>).length > 0,
  );
}

function hasNonFreshRecoveryOperation(
  causes: readonly { operation?: string }[] | null | undefined,
): boolean {
  return Boolean(
    causes?.some(
      (cause) => cause.operation === "resume" || cause.operation === "restore_workspace",
    ),
  );
}

function hasFreshSetupFailureEvidence(session: SessionRecoveryContext): boolean {
  const lastError = readLastAgentErrorIncludingDismissed(session.metadata);
  if (lastError) {
    if (hasNonFreshRecoveryOperation(lastError.causes)) return false;
    if (lastError.phase === "bootstrap") return true;
    if (lastError.causes?.some((cause) => cause.operation === "start")) return true;
  }
  const prepareResult = session.metadata?.prepare_result;
  if (prepareResult && typeof prepareResult === "object" && !Array.isArray(prepareResult)) {
    const record = prepareResult as Record<string, unknown>;
    if (record.success === false || record.status === "failed") return true;
  }
  return (
    typeof session.error_message === "string" && isEnvironmentSetupError(session.error_message)
  );
}

function hasNonEmptyString(value: unknown): boolean {
  return typeof value === "string" && value.trim().length > 0;
}

function hasProviderSessionToken(
  metadata: Record<string, unknown> | null | undefined,
  downstreamAcpSessionID?: string | null,
): boolean {
  if (hasNonEmptyString(downstreamAcpSessionID)) return true;
  if (!metadata) return false;
  if (
    hasNonEmptyString(metadata.acp_session_id) ||
    hasNonEmptyString(metadata.downstream_acp_session_id)
  ) {
    return true;
  }
  const acp = metadata.acp;
  if (!acp || typeof acp !== "object" || Array.isArray(acp)) return false;
  return hasNonEmptyString((acp as Record<string, unknown>).session_id);
}

function isFreshFailedWithoutAttachment(session: SessionRecoveryContext): boolean {
  if (session.state !== "FAILED") return false;
  if (hasPersistedDeliveryEvidence(session.metadata)) return false;
  if (hasProviderSessionToken(session.metadata, session.downstream_acp_session_id)) return false;
  return hasFreshSetupFailureEvidence(session);
}

function isSetupFailedBeforeAttachment(
  session: SessionRecoveryContext,
  summary: RecoverySummary | null,
): boolean {
  if (hasConfirmedFreshSpriteControllerFailure(session)) return true;
  return (
    isFreshFailedWithoutAttachment(session) &&
    !hasActiveRecoveryEvidence(session) &&
    !hasPriorityRecoverySummary(summary)
  );
}

function hasPriorityRecoverySummary(summary: RecoverySummary | null): boolean {
  return Boolean(
    summary &&
    (summary.workspace_lost ||
      summary.send_blocked ||
      summary.output_recovery === "unavailable" ||
      summary.history_integrity === "incomplete"),
  );
}

function summaryMatchesCurrentAttempt(
  session: SessionRecoveryContext,
  summary: RecoverySummary,
  attemptID: string | null,
): boolean {
  const previousLaunchOnUnstartedSession =
    session.state === "CREATED" && !attemptID && Boolean(summary.launch_attempt_id?.trim());
  if (previousLaunchOnUnstartedSession) return false;
  return !attemptID || summary.launch_attempt_id === attemptID;
}

function summaryRequestsRecovery(summary: RecoverySummary): boolean {
  return (
    summary.connection === "reconnecting" ||
    summary.connection === "catching_up" ||
    summary.connection === "disconnected" ||
    summary.safe_action === "resume"
  );
}

function hasExplicitRecovery(
  session: SessionRecoveryContext,
  summary: RecoverySummary | null,
  attemptID: string | null,
): boolean {
  if (session.state === "FAILED" || Boolean(session.error_message?.trim())) return true;
  if (hasActiveRecoveryEvidence(session)) return true;
  if (!summary) return false;
  if (hasPriorityRecoverySummary(summary)) return true;
  return (
    summaryMatchesCurrentAttempt(session, summary, attemptID) && summaryRequestsRecovery(summary)
  );
}

function shouldDeferToStartup(
  attemptID: string | null,
  explicitRecovery: boolean,
  summary: RecoverySummary | null,
): boolean {
  const activeAttemptWithoutRecovery = Boolean(attemptID && !explicitRecovery);
  const preparingWithoutRecovery = summary?.connection === "preparing" && !explicitRecovery;
  return activeAttemptWithoutRecovery || preparingWithoutRecovery;
}

function recoveryAdviceKey(
  shouldRender: boolean,
  activeRecovery: boolean,
  compact: boolean,
  summary: RecoverySummary | null,
): string | null {
  if (!shouldRender) return null;
  if (activeRecovery) return "task:recoveryReconnectingAdvice";
  if (compact) return null;
  return adviceKeyForSummary(summary);
}

function shouldShowResume(
  attemptID: string | null,
  summary: RecoverySummary | null,
  state: string,
): boolean {
  return (
    !attemptID &&
    summary?.connection === "stopped" &&
    summary.safe_action === "resume" &&
    state !== "COMPLETED"
  );
}

function shouldShowStartFresh(attemptID: string | null, summary: RecoverySummary | null): boolean {
  return !attemptID && summary?.safe_action === "start_fresh" && summary.workspace_lost === true;
}

function isStaleLaunchSummary(
  session: SessionRecoveryContext,
  summary: RecoverySummary | null,
  latestAttemptID: string | null,
): boolean {
  if (!summary || hasPriorityRecoverySummary(summary) || hasActiveRecoveryEvidence(session)) {
    return false;
  }
  if (latestAttemptID) return summary.launch_attempt_id !== latestAttemptID;

  // A fresh or failed preparation without a launch attempt cannot own a launch-tagged summary.
  return (
    (session.state === "CREATED" || session.state === "FAILED") &&
    Boolean(summary.launch_attempt_id?.trim())
  );
}

function shouldRenderRecoverySummary(options: {
  setupFailedBeforeAttachment: boolean;
  summary: RecoverySummary | null;
  hasActiveRecoveryEvidence: boolean;
  deferToStartup: boolean;
  staleSummary: boolean;
  compact: boolean;
  taskCloudAvailable: boolean;
}): boolean {
  const {
    setupFailedBeforeAttachment,
    summary,
    hasActiveRecoveryEvidence,
    deferToStartup,
    staleSummary,
    compact,
    taskCloudAvailable,
  } = options;
  if (
    setupFailedBeforeAttachment &&
    !hasPriorityRecoverySummary(summary) &&
    !hasActiveRecoveryEvidence
  ) {
    return false;
  }
  return !deferToStartup && !staleSummary && !(compact && taskCloudAvailable);
}

function recoveryViewAdviceKey(input: {
  shouldRender: boolean;
  staleSummary: boolean;
  activeRecovery: boolean;
  compact: boolean;
  summary: RecoverySummary | null;
  progressKey: string | null;
  flowPhase: string;
}): string | null {
  const { shouldRender, staleSummary, activeRecovery, compact, summary, progressKey, flowPhase } =
    input;
  const baseKey = recoveryAdviceKey(shouldRender, activeRecovery, compact, summary);
  if (!progressKey || staleSummary || hasPriorityRecoverySummary(summary)) return baseKey;
  const stageOrReason = Boolean(summary?.stage || summary?.reason);
  return stageOrReason || flowPhase !== "progress" ? progressKey : baseKey;
}

function recoveryViewWarning(input: {
  shouldRender: boolean;
  staleSummary: boolean;
  activeFlowWarning: boolean;
  isActiveConnection: boolean;
  summary: RecoverySummary | null;
  compact: boolean;
}): boolean {
  const { shouldRender, staleSummary, activeFlowWarning, isActiveConnection, summary, compact } =
    input;
  if (!shouldRender) return false;
  if (!staleSummary && activeFlowWarning) return true;
  if (isActiveConnection) {
    // Unverified history is expected while verification is still pending.
    // Active progress stays neutral until a real limitation or blocker exists.
    return summary?.output_recovery === "limited";
  }
  return !compact && hasRecoveryWarning(summary);
}

function recoveryViewIndicator(input: {
  flow: RecoveryProgressFlowLike;
  stale: boolean;
  activeRecovery: boolean;
  session: SessionRecoveryContext;
  summary: RecoverySummary | null;
  shouldRender: boolean;
  staleSummary: boolean;
}): RecoveryIndicator | null {
  const { stale, activeRecovery, session, summary, shouldRender, staleSummary } = input;
  if (stale) return null;
  if (summary) {
    const indicator = recoveryIndicatorForSession(session, summary, {
      flow: input.flow,
      shouldRender,
      stale: staleSummary,
    });
    if (indicator) return indicator;
  }
  if (activeRecovery && shouldRender && !hasPriorityRecoverySummary(summary)) return "progress";
  return null;
}

function shouldOfferCheckAgain(input: {
  showRecoveryActions: boolean;
  summary: RecoverySummary | null;
  flow: RecoveryProgressFlowLike;
  showResume: boolean;
}): boolean {
  const { showRecoveryActions, summary, flow, showResume } = input;
  return (
    showRecoveryActions &&
    !showResume &&
    summary?.connection === "reconnecting" &&
    canRecheckRecoverySummary(summary) &&
    flow.showCheckAgain
  );
}

type RecoveryProgressFlowLike = ReturnType<typeof deriveRecoveryProgressFlow>;

type RecoveryViewContext = {
  session: SessionRecoveryContext;
  summary: RecoverySummary | null;
  compact: boolean;
  setupFailedBeforeAttachment: boolean;
  attemptID: string | null;
  latestAttemptID: string | null;
  staleSummary: boolean;
  deferToStartup: boolean;
  activeRecovery: boolean;
  shouldRender: boolean;
  showRecoveryActions: boolean;
  flow: RecoveryProgressFlowLike;
  isActiveConnection: boolean;
};

function resolveRecoveryViewContext(input: {
  session: SessionRecoveryContext;
  summary: RecoverySummary | null;
  taskCloudAvailable: boolean;
  timing: { now?: number; progressStartedAt?: number | null };
}): RecoveryViewContext {
  const { session, summary, taskCloudAvailable, timing } = input;
  const compact = isCompactConnectedSummary(summary);
  const setupFailedBeforeAttachment = isSetupFailedBeforeAttachment(session, summary);
  const attemptID = activeLaunchAttemptId(session);
  const latestAttemptID = latestLaunchAttemptId(session);
  const explicitRecovery = hasExplicitRecovery(session, summary, latestAttemptID);
  const staleSummary = isStaleLaunchSummary(session, summary, latestAttemptID);
  const deferToStartup = shouldDeferToStartup(attemptID, explicitRecovery, summary);
  const activeEvidence = hasActiveRecoveryEvidence(session);
  const shouldRender = shouldRenderRecoverySummary({
    setupFailedBeforeAttachment,
    summary,
    hasActiveRecoveryEvidence: activeEvidence,
    deferToStartup,
    staleSummary,
    compact,
    taskCloudAvailable,
  });
  return {
    session,
    summary,
    compact,
    setupFailedBeforeAttachment,
    attemptID,
    latestAttemptID,
    staleSummary,
    deferToStartup,
    activeRecovery: activeEvidence && !hasPriorityRecoverySummary(summary),
    shouldRender,
    showRecoveryActions: !setupFailedBeforeAttachment && !staleSummary,
    flow: deriveRecoveryProgressFlow(summary, timing),
    isActiveConnection:
      summary?.connection === "reconnecting" || summary?.connection === "catching_up",
  };
}

function progressMessageOwned(ctx: RecoveryViewContext, progressKey: string | null): boolean {
  if (!progressKey || hasPriorityRecoverySummary(ctx.summary)) return false;
  return Boolean(ctx.summary?.stage || ctx.summary?.reason || ctx.flow.phase !== "progress");
}

function showSpinnerFlag(ctx: RecoveryViewContext): boolean {
  if (!ctx.shouldRender || ctx.staleSummary) return false;
  if (ctx.flow.showSpinner) return true;
  if (ctx.isActiveConnection) return false;
  return (
    ctx.activeRecovery &&
    !hasPriorityRecoverySummary(ctx.summary) &&
    ctx.flow.phase !== "blocked" &&
    ctx.flow.phase !== "unavailable"
  );
}

function sendBlockedFlag(ctx: RecoveryViewContext): boolean {
  if (!ctx.shouldRender || ctx.compact) return false;
  return isRecoverySubmissionBlocked(ctx.summary) || ctx.flow.sendBlocked || ctx.activeRecovery;
}

function canEditDraftFlag(ctx: RecoveryViewContext): boolean {
  if (ctx.staleSummary) return false;
  return ctx.flow.active || canEditRecoveryDraft(ctx.summary) || ctx.activeRecovery;
}

export function summarizeRecoveryView(
  session: SessionRecoveryContext,
  summary: RecoverySummary | null,
  taskCloudAvailable: boolean,
  timing: { now?: number; progressStartedAt?: number | null } = {},
): RemoteContinuityView {
  const ctx = resolveRecoveryViewContext({ session, summary, taskCloudAvailable, timing });
  const progressKey =
    ctx.shouldRender && !ctx.staleSummary && ctx.isActiveConnection ? ctx.flow.messageKey : null;
  const adviceKey = recoveryViewAdviceKey({
    shouldRender: ctx.shouldRender,
    staleSummary: ctx.staleSummary,
    activeRecovery: ctx.activeRecovery,
    compact: ctx.compact,
    summary,
    progressKey,
    flowPhase: ctx.flow.phase,
  });
  const warning = recoveryViewWarning({
    shouldRender: ctx.shouldRender,
    staleSummary: ctx.staleSummary,
    activeFlowWarning: ctx.isActiveConnection && ctx.flow.warning,
    isActiveConnection: ctx.isActiveConnection,
    summary,
    compact: ctx.compact,
  });
  const showResume =
    ctx.showRecoveryActions && shouldShowResume(ctx.attemptID, summary, session.state);
  const showCheckAgain = shouldOfferCheckAgain({
    showRecoveryActions: ctx.showRecoveryActions,
    summary,
    flow: ctx.flow,
    showResume,
  });
  const stale = ctx.staleSummary || ctx.setupFailedBeforeAttachment || ctx.deferToStartup;
  const indicator = recoveryViewIndicator({
    flow: ctx.flow,
    stale,
    activeRecovery: ctx.activeRecovery,
    session,
    summary,
    shouldRender: ctx.shouldRender,
    staleSummary: ctx.staleSummary,
  });
  return {
    shouldRender: ctx.shouldRender,
    compact: ctx.compact,
    adviceKey,
    warning,
    showDetails: ctx.shouldRender,
    showResume,
    showStartFresh: ctx.showRecoveryActions && shouldShowStartFresh(ctx.attemptID, summary),
    connectedFallback: ctx.shouldRender && ctx.compact && !taskCloudAvailable && !ctx.staleSummary,
    phase: ctx.flow.phase,
    stage: ctx.flow.stage,
    reason: ctx.flow.reason,
    nextStepKey: progressMessageOwned(ctx, progressKey) ? ctx.flow.nextStepKey : null,
    showSpinner: showSpinnerFlag(ctx),
    showCheckAgain,
    sendBlocked: sendBlockedFlag(ctx),
    canEditDraft: canEditDraftFlag(ctx),
    indicator,
    stale: ctx.staleSummary,
  };
}

/** Pure session-level marker shared by desktop tabs and the phone switcher. */
export function sessionRecoveryIndicator(
  session: TaskSession | null | undefined,
  timing: { now?: number; progressStartedAt?: number | null } = {},
): RecoveryIndicator | null {
  if (!session) return null;
  const summary = summaryForSession(session);
  const view = summarizeRecoveryView(session as SessionRecoveryContext, summary, true, timing);
  return view.indicator;
}
