import type {
  OfflineCancellationSupport,
  OutputRecovery,
  RecoveryConnection,
  RecoveryHistoryIntegrity,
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

export function recoveryOfflineLimitText(minutes: number | null | undefined, t: Translate): string {
  return typeof minutes === "number" && Number.isSafeInteger(minutes) && minutes > 0
    ? t("task:recoveryOfflineLimitValue", { minutes })
    : t("task:recoveryOfflineLimitUnknown");
}

export function recoveryCancellationText(
  support: OfflineCancellationSupport | undefined,
  t: Translate,
): string {
  if (support === "supported") return t("task:recoveryCancellationSupported");
  if (support === "unsupported") return t("task:recoveryCancellationUnsupported");
  return t("task:recoveryCancellationUnknown");
}

export function recoveryEstimateButtonLabel(profileName: string, t: Translate): string {
  return t("task:recoveryEstimateDetailsLabel", { profile: profileName });
}

export function recoverySummaryDetailsLabel(t: Translate): string {
  return t("task:recoveryDetailsLabel");
}
