import type { TFunction } from "i18next";
import type { SessionRecoveryActions } from "@/hooks/domains/session/use-session-recovery-actions";
import { sanitizeSessionErrorDetails } from "@/lib/session-error-details";
import { causeLabel } from "./session-bootstrap-cause-labels";
import { sessionRecoveryFailureLabel } from "./session-recovery-failure-label";

export type ProviderQuotaOutcome = {
  /** Null while recovery is still pending, which is not a failure. */
  title: string | null;
  /** Null when the title says everything. */
  reason: string | null;
  /** The failed attempt was a resume that can be repeated. */
  retryResume: boolean;
  /** Recovery of this session cannot be repeated from the browser. */
  blocked: boolean;
};

/** Describe the latest recovery attempt of a stopped session, for any cause. */
export function recoveryAttemptOutcome(
  actions: SessionRecoveryActions,
  t: TFunction,
): ProviderQuotaOutcome | null {
  if (actions.recoveryError) return failedAttempt(actions, actions.recoveryError, t);
  if (!actions.recoveryNotice) return null;
  if (actions.recoveryNoticeKind === "workspace_read_only") {
    return { title: actions.recoveryNotice, reason: null, retryResume: false, blocked: false };
  }
  const pending = actions.recoveryNoticeKind === "sprite_pending";
  return {
    title: pending ? null : t("task:startupRecoveryFailed"),
    reason: actions.recoveryNotice,
    retryResume: !pending,
    blocked: false,
  };
}

function failedAttempt(
  actions: SessionRecoveryActions,
  error: Error,
  t: TFunction,
): ProviderQuotaOutcome {
  const operation = actions.manualRecoveryFailure?.operation ?? "resume";
  const blocked = Boolean(actions.guardDetails && !actions.guardDetails.retryable);
  return {
    title:
      operation === "resume"
        ? t("task:startupRecoveryFailed")
        : sessionRecoveryFailureLabel(operation, t),
    reason: failureReason(actions, error, t),
    retryResume: operation === "resume" && !blocked,
    blocked,
  };
}

function failureReason(actions: SessionRecoveryActions, error: Error, t: TFunction) {
  const guard = actions.guardDetails;
  if (guard?.reason === "executor_plugin_unavailable") {
    return t("chat:quotaResumePluginUnavailable");
  }
  if (guard?.reason === "remote_recovery_failed") return t("chat:quotaResumeAttemptFailed");
  // A guard refusal carries translated text. Other errors can carry raw backend text.
  const guardText = guard && sanitizeSessionErrorDetails(error.message, 240);
  if (guardText) return guardText;
  if (actions.branchDetails) return t("task:branchIsNoLongerAvailable");
  const code = actions.manualRecoveryFailure?.causes?.[0]?.code;
  return code && code !== "unknown" ? causeLabel(code, t) : t("chat:quotaFailureSeeDetails");
}
