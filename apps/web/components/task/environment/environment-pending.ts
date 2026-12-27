import type { TaskEnvironmentPendingView } from "@/lib/types/task-environment";

export type PendingState = TaskEnvironmentPendingView;

export const LOADING_PENDING: PendingState = {
  status: "loading",
  environment: true,
  recorded: false,
  keys: [],
  identity: "",
  lastKnownPending: false,
};

export const UNAVAILABLE_PENDING: PendingState = {
  ...LOADING_PENDING,
  status: "unavailable",
};

export type PendingPanelStatus = "checking" | "pending" | "current" | "no_environment" | "unknown";

export type ChatFreshnessNoticeMode = "none" | "pending" | "unverified";

/** Only a verified record can identify the keys the active environment lacks. */
export function hasRecord(state: PendingState): boolean {
  return state.status === "ready" && state.environment && state.recorded;
}

export function pendingPanelStatus(state: PendingState): PendingPanelStatus {
  if (state.status === "loading") return "checking";
  if (state.status === "unavailable") return "unknown";
  if (!state.environment) return "no_environment";
  if (!state.recorded) return "unknown";
  return state.keys.length > 0 ? "pending" : "current";
}

export function chatFreshnessNoticeMode(
  state: PendingState,
  fallbackPending: boolean,
): ChatFreshnessNoticeMode {
  if (state.status === "ready" && !state.environment) return "none";
  if (hasRecord(state)) return state.keys.length > 0 ? "pending" : "none";
  if (state.lastKnownPending || fallbackPending) return "unverified";
  return "none";
}

/** Added and changed keys have rows; removed keys are represented only in the notice. */
export function markedPendingKeys(state: PendingState): Set<string> {
  if (!hasRecord(state)) return new Set();
  return new Set(state.keys.filter((key) => key.change !== "removed").map((key) => key.key));
}

/** The session's environment was deleted, such as by a reset; the session cannot continue. */
export function isSessionEnvironmentRemoved(state: PendingState | undefined): boolean {
  return state?.environment_removed === true;
}

/** The user kept the old values for a pending change, including while it is rechecked. */
export function isEnvironmentKept(state: PendingState | undefined): boolean {
  if (state?.kept !== true || !state.environment) return false;
  return hasRecord(state) ? state.keys.length > 0 : state.lastKnownPending;
}
