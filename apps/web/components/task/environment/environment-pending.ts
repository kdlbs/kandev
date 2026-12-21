import type { TaskEnvironmentPendingView } from "@/lib/types/task-environment";

export type PendingState = TaskEnvironmentPendingView;

export const LOADING_PENDING: PendingState = {
  status: "loading",
  environment: true,
  recorded: false,
  untracked: false,
  keys: [],
  identity: "",
  lastKnownPending: false,
};

export const UNAVAILABLE_PENDING: PendingState = {
  ...LOADING_PENDING,
  status: "unavailable",
};

export type PendingPanelStatus =
  | "checking"
  | "pending"
  | "current"
  | "no_environment"
  | "untracked"
  | "unknown";

/** saved: a local save awaits a comparison; unverified: a verified warning awaits a recheck. */
export type ChatFreshnessNoticeMode = "none" | "pending" | "unverified" | "saved";

/** Only a verified record can identify the keys the active environment lacks. */
export function hasRecord(state: PendingState): boolean {
  return state.status === "ready" && state.environment && state.recorded;
}

export function pendingPanelStatus(state: PendingState): PendingPanelStatus {
  if (state.status === "loading") return "checking";
  if (state.status === "unavailable") return "unknown";
  if (!state.environment) return "no_environment";
  if (!state.recorded) return state.untracked ? "untracked" : "unknown";
  return state.keys.length > 0 ? "pending" : "current";
}

export function chatFreshnessNoticeMode(
  state: PendingState,
  fallbackPending: boolean,
): ChatFreshnessNoticeMode {
  if (state.status === "ready" && !state.environment) return "none";
  if (hasRecord(state)) return state.keys.length > 0 ? "pending" : "none";
  if (state.lastKnownPending) return "unverified";
  if (fallbackPending) return "saved";
  return "none";
}

/** Added and changed keys have rows; removed keys are represented only in the notice. */
export function markedPendingKeys(state: PendingState): Set<string> {
  if (!hasRecord(state)) return new Set();
  return new Set(state.keys.filter((key) => key.change !== "removed").map((key) => key.key));
}
