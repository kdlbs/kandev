import type { TFunction } from "i18next";
import type { SessionRecoveryActions } from "@/hooks/domains/session/use-session-recovery-actions";
import type { useRecoveryPresentation } from "./session-recovery-model";
import { isProcessExitCause } from "./session-process-exit-recovery";

export type RecoveryCopy = ReturnType<typeof useRecoveryPresentation>["copy"];

/** Summary text for the notice reason, and whether the reason is hidden. */
export function recoveryHeaderCopy(
  copy: RecoveryCopy,
  actions: SessionRecoveryActions,
  failure: string,
) {
  const hasDistinctGuidance = Boolean(
    actions.recoveryError || actions.branchDetails || actions.guardDetails,
  );
  const hasExplicitGuidance = hasExplicitRecoveryGuidance(actions);
  let summary = actions.recoveryNotice ?? copy.summary;
  if (hasDistinctGuidance) summary = failure;
  if (
    copy.hasTypedSelectionCause ||
    copy.hasTypedCleanupCause ||
    (!hasExplicitGuidance && copy.hasTypedProcessCause)
  )
    summary = copy.summary;
  return {
    summary,
    suppressSummary: !copy.showSummary && !hasDistinctGuidance,
  };
}

export function hasExplicitRecoveryGuidance(actions: SessionRecoveryActions) {
  if (actions.branchDetails || actions.guardDetails) return true;
  if (actions.recoveryNoticeKind === "inspection_busy") return true;
  const manual = actions.manualRecoveryFailure;
  return Boolean(manual && !manual.causes?.some(isProcessExitCause));
}

export function recoveryAuthenticationHeading({
  required,
  providerName,
  environmentLabel,
  commandCount,
  mainKind,
  t,
}: {
  required: boolean;
  providerName: string | undefined;
  environmentLabel: string;
  commandCount: number;
  mainKind: string | undefined;
  t: TFunction;
}): { title: string; reason: string } | null {
  if (!required) return null;
  const provider = providerName?.trim();
  const environment = environmentLabel.trim() || t("chat:recoverySignInExecutionHost");
  const key = authenticationReasonKey(commandCount, mainKind);
  return {
    title: provider
      ? t("chat:recoverySignInTitle", { provider })
      : t("task:startupRecoverySignInTitle"),
    reason: t(key, { environment }),
  };
}

function authenticationReasonKey(commandCount: number, mainKind: string | undefined) {
  if (commandCount === 0) {
    if (mainKind === "fresh_start") return "chat:recoverySignInNoCommandRestart";
    if (mainKind === "resume") return "chat:recoverySignInNoCommandResume";
    return "chat:recoverySignInNoCommand";
  }
  if (commandCount > 1) {
    if (mainKind === "fresh_start") return "chat:recoverySignInMethodsRestart";
    if (mainKind === "resume") return "chat:recoverySignInMethodsResume";
    return "chat:recoverySignInMethods";
  }
  if (mainKind === "fresh_start") return "chat:recoverySignInCommandRestart";
  if (mainKind === "resume") return "chat:recoverySignInCommandResume";
  return "chat:recoverySignInCommand";
}

/** The reason line: recovery outcomes win over the sign-in summary. */
export function recoveryHeaderStatus(
  actions: SessionRecoveryActions,
  recoverySummary: string,
  suppressRecoverySummary: boolean,
  authenticationSummary: string | undefined,
) {
  const recoveryOutcomeAvailable = Boolean(
    actions.recoveryError ||
    actions.recoveryNotice ||
    actions.branchDetails ||
    actions.guardDetails,
  );
  if (recoveryOutcomeAvailable) {
    return { summary: recoverySummary, suppressSummary: suppressRecoverySummary };
  }
  if (authenticationSummary) {
    return { summary: authenticationSummary, suppressSummary: false };
  }
  return { summary: recoverySummary, suppressSummary: suppressRecoverySummary };
}
