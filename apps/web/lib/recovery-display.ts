import type {
  OutputRecovery,
  RecoveryConnection,
  RecoveryHistoryIntegrity,
  RecoveryReason,
  RecoveryStage,
  RecoveryTurnDisposition,
  WorkspaceLifetime,
} from "@/lib/types/http";

type Translate = (key: string, options?: Record<string, unknown>) => string;

const WORKSPACE_KEYS: Record<WorkspaceLifetime, string> = {
  resource: "task:recoveryWorkspaceResource",
  persistent_volume: "task:recoveryWorkspacePersistentVolume",
  ephemeral: "task:recoveryWorkspaceEphemeral",
  unknown: "task:recoveryWorkspaceUnknown",
};

const OUTPUT_KEYS: Record<OutputRecovery, string> = {
  journaled: "task:recoveryOutputJournaled",
  limited: "task:recoveryOutputLimited",
  unavailable: "task:recoveryOutputUnavailable",
  unknown: "task:recoveryOutputUnknown",
};

const ESTIMATE_OUTPUT_KEYS: Record<OutputRecovery, string> = {
  journaled: "task:recoveryEstimateOutputJournaled",
  limited: "task:recoveryEstimateOutputLimited",
  unavailable: "task:recoveryEstimateOutputUnavailable",
  unknown: "task:recoveryOutputUnknown",
};

const CONNECTION_KEYS: Record<RecoveryConnection, string> = {
  connected: "task:recoveryConnectionConnected",
  disconnected: "task:recoveryConnectionDisconnected",
  preparing: "task:preparingEllipsis",
  reconnecting: "task:recoveryConnectionReconnecting",
  catching_up: "task:recoveryConnectionCatchingUp",
  stopped: "task:recoveryConnectionStopped",
  unknown: "task:recoveryConnectionUnknown",
};

const HISTORY_KEYS: Record<RecoveryHistoryIntegrity, string> = {
  verified: "task:recoveryHistoryVerified",
  incomplete: "task:recoveryHistoryIncomplete",
  unverified: "task:recoveryHistoryUnverified",
  unknown: "task:recoveryHistoryUnknown",
};

const TURN_KEYS: Record<RecoveryTurnDisposition, string> = {
  running: "task:recoveryTurnRunning",
  completed: "task:recoveryTurnCompleted",
  paused: "task:recoveryTurnPaused",
  failed: "task:recoveryTurnFailed",
  stopped: "task:recoveryTurnStopped",
  unknown: "task:recoveryTurnUnknown",
};

export function recoveryWorkspaceLifetimeText(
  value: WorkspaceLifetime | undefined,
  t: Translate,
): string {
  return t(WORKSPACE_KEYS[value ?? "unknown"] ?? WORKSPACE_KEYS.unknown);
}

export function recoveryOutputText(value: OutputRecovery | undefined, t: Translate): string {
  return t(OUTPUT_KEYS[value ?? "unknown"] ?? OUTPUT_KEYS.unknown);
}

export function recoveryEstimateOutputText(
  value: OutputRecovery | undefined,
  t: Translate,
): string {
  return t(ESTIMATE_OUTPUT_KEYS[value ?? "unknown"] ?? ESTIMATE_OUTPUT_KEYS.unknown);
}

export function recoveryConnectionText(
  value: RecoveryConnection | undefined,
  t: Translate,
): string {
  return t(CONNECTION_KEYS[value ?? "unknown"] ?? CONNECTION_KEYS.unknown);
}

export function recoveryHistoryText(
  value: RecoveryHistoryIntegrity | undefined,
  t: Translate,
): string {
  return t(HISTORY_KEYS[value ?? "unknown"] ?? HISTORY_KEYS.unknown);
}

export function recoveryTurnText(value: RecoveryTurnDisposition | undefined, t: Translate): string {
  return t(TURN_KEYS[value ?? "unknown"] ?? TURN_KEYS.unknown);
}

export function recoverySummaryDetailsLabel(t: Translate): string {
  return t("task:recoveryDetailsLabel");
}

const STAGE_KEYS: Record<RecoveryStage, string> = {
  checking: "task:recoveryStageChecking",
  waking: "task:recoveryStageWaking",
  attaching: "task:recoveryStageAttaching",
  verifying: "task:recoveryStageVerifying",
  replaying: "task:recoveryStageReplaying",
};

const SLOW_STAGE_KEYS: Record<RecoveryStage, string> = {
  checking: "task:recoverySlowChecking",
  waking: "task:recoverySlowWaking",
  attaching: "task:recoverySlowAttaching",
  verifying: "task:recoverySlowVerifying",
  replaying: "task:recoverySlowReplaying",
};

const STALLED_STAGE_KEYS: Record<RecoveryStage, string> = {
  checking: "task:recoveryStalledChecking",
  waking: "task:recoveryStalledWaking",
  attaching: "task:recoveryStalledAttaching",
  verifying: "task:recoveryStalledVerifying",
  replaying: "task:recoveryStalledReplaying",
};

const REASON_KEYS: Record<RecoveryReason, string> = {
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

export function recoveryStageText(value: RecoveryStage | undefined, t: Translate): string {
  return t(STAGE_KEYS[value ?? "checking"] ?? STAGE_KEYS.checking);
}

export function recoverySlowStageText(value: RecoveryStage | undefined, t: Translate): string {
  return t(SLOW_STAGE_KEYS[value ?? "checking"] ?? SLOW_STAGE_KEYS.checking);
}

export function recoveryStalledStageText(value: RecoveryStage | undefined, t: Translate): string {
  return t(STALLED_STAGE_KEYS[value ?? "checking"] ?? STALLED_STAGE_KEYS.checking);
}

export function recoveryReasonText(value: RecoveryReason | undefined, t: Translate): string {
  return value ? t(REASON_KEYS[value] ?? "task:recoveryReasonRecoveryBlocked") : "";
}

export function recoveryReasonNextStepKey(
  reason: RecoveryReason | undefined,
  recheckAllowed: boolean,
): string {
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
    default:
      return recheckAllowed ? "task:recoveryNextStepCheckAgain" : "task:recoveryNextStepWait";
  }
}
