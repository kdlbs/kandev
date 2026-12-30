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
  workspaceRecoveryRelevant: boolean,
) {
  if ((actions.workspaceRecoveryStatusCheck ?? "idle") !== "idle") {
    return { summary: "", suppressSummary: true };
  }
  if (actions.workspaceRecovery && workspaceRecoveryRelevant) {
    return { summary: "", suppressSummary: true };
  }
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

export function recoveryAuthenticationSummary(
  required: boolean,
  providerName: string | undefined,
  environmentLabel: string,
  t: TFunction,
) {
  if (!required) return undefined;
  if (environmentLabel) {
    if (!providerName) {
      return t("task:authenticationRequiredOnEnvironment", { environment: environmentLabel });
    }
    return t("task:authenticationRequiredForProviderOnEnvironment", {
      provider: providerName,
      environment: environmentLabel,
    });
  }
  if (!providerName) return t("task:authenticationRequiredOnExecutionHost");
  return t("task:authenticationRequiredForProvider", { provider: providerName });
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
