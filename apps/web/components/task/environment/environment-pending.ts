import type { TaskEnvironmentKeyChange } from "@/lib/types/task-environment";

/** Result of the reset-needed check for the active session. */
export type PendingState = {
  status: "loading" | "ready" | "unavailable";
  /** False when the task has no environment; assumed true until the check answers. */
  environment: boolean;
  recorded: boolean;
  keys: TaskEnvironmentKeyChange[];
};

export const LOADING_PENDING: PendingState = {
  status: "loading",
  environment: true,
  recorded: false,
  keys: [],
};
export const UNAVAILABLE_PENDING: PendingState = {
  status: "unavailable",
  environment: true,
  recorded: false,
  keys: [],
};

export type ApplyNoticeMode =
  | { kind: "none" }
  | { kind: "keys"; keys: TaskEnvironmentKeyChange[] }
  | { kind: "fallback" }
  /** The task has no environment: the next launch receives every current value. */
  | { kind: "fresh" };

/** The check succeeded and the session has a launch record to compare against. */
export function hasRecord(state: PendingState): boolean {
  return state.status === "ready" && state.recorded;
}

/** Keys whose rows carry the reset-needed mark; a removed key has no row. */
export function markedPendingKeys(state: PendingState): Set<string> {
  if (!hasRecord(state)) return new Set();
  return new Set(state.keys.filter((key) => key.change !== "removed").map((key) => key.key));
}

/** Stored secrets whose value changed behind a reset-needed key. */
export function pendingSecretIds(
  state: PendingState,
  references: { key: string; secretId?: string }[],
): Set<string> {
  if (!hasRecord(state)) return new Set();
  const valueChanged = new Set(
    state.keys.filter((key) => key.cause === "secret_value").map((key) => key.key),
  );
  const ids = new Set<string>();
  for (const reference of references) {
    if (reference.secretId && valueChanged.has(reference.key)) ids.add(reference.secretId);
  }
  return ids;
}

/** Order-independent identity of a reset-needed key list, used for dismissal. */
export function pendingSignature(keys: TaskEnvironmentKeyChange[]): string {
  return keys
    .map((key) => `${key.key}:${key.change}`)
    .sort()
    .join("\n");
}

/**
 * A dismissal hides one exact key list. Once a check answers with a different
 * list, including an empty one, the dismissal no longer applies.
 */
export function isDismissalStale(state: PendingState, dismissedSignature: string | undefined) {
  if (dismissedSignature === undefined || !hasRecord(state)) return false;
  return pendingSignature(state.keys) !== dismissedSignature;
}

/**
 * With a launch record the notice lists the reset-needed keys. Without one, or
 * when the check fails, it falls back to the flag a saved change sets. Without
 * a task environment nothing needs a reset.
 */
export function applyNoticeMode(
  state: PendingState,
  dismissedSignature: string | undefined,
  fallbackPending: boolean,
): ApplyNoticeMode {
  if (state.status === "ready" && !state.environment) return { kind: "fresh" };
  if (hasRecord(state)) {
    if (state.keys.length === 0) return { kind: "none" };
    if (pendingSignature(state.keys) === dismissedSignature) return { kind: "none" };
    return { kind: "keys", keys: state.keys };
  }
  return fallbackPending ? { kind: "fallback" } : { kind: "none" };
}
