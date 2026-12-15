import type { TaskEnvironmentKeyChange } from "@/lib/types/task-environment";

/** Result of the reset-needed check for the active session. */
export type PendingState = {
  status: "loading" | "ready" | "unavailable";
  recorded: boolean;
  keys: TaskEnvironmentKeyChange[];
};

export const LOADING_PENDING: PendingState = { status: "loading", recorded: false, keys: [] };
export const UNAVAILABLE_PENDING: PendingState = {
  status: "unavailable",
  recorded: false,
  keys: [],
};

export type ApplyNoticeMode =
  | { kind: "none" }
  | { kind: "keys"; keys: TaskEnvironmentKeyChange[] }
  | { kind: "fallback" };

/** The check succeeded and the session has a launch record to compare against. */
export function hasRecord(state: PendingState): boolean {
  return state.status === "ready" && state.recorded;
}

/** Keys whose rows carry the reset-needed mark; a removed key has no row. */
export function markedPendingKeys(state: PendingState): Set<string> {
  if (!hasRecord(state)) return new Set();
  return new Set(state.keys.filter((key) => key.change !== "removed").map((key) => key.key));
}

/** Stored secrets that a reset-needed binding references. */
export function pendingSecretIds(
  marked: Set<string>,
  references: { key: string; secretId?: string }[],
): Set<string> {
  const ids = new Set<string>();
  for (const reference of references) {
    if (reference.secretId && marked.has(reference.key)) ids.add(reference.secretId);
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
 * With a launch record the notice lists the reset-needed keys. Without one, or
 * when the check fails, it falls back to the flag a saved change sets.
 */
export function applyNoticeMode(
  state: PendingState,
  dismissedSignature: string | undefined,
  fallbackPending: boolean,
): ApplyNoticeMode {
  if (hasRecord(state)) {
    if (state.keys.length === 0) return { kind: "none" };
    if (pendingSignature(state.keys) === dismissedSignature) return { kind: "none" };
    return { kind: "keys", keys: state.keys };
  }
  return fallbackPending ? { kind: "fallback" } : { kind: "none" };
}
