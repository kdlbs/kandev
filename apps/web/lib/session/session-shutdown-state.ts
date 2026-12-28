import { createStore } from "zustand/vanilla";

export type SessionShutdownAction = "stop" | "delete";
export type SessionShutdownPhase = "pending" | "checking" | "failed";
export type SessionShutdownReason =
  | "unconfirmed"
  | "offline"
  | "pending"
  | "checking_failed"
  | "changed"
  | "denied"
  | "ineligible"
  | "not_found"
  | "busy";

export type SessionShutdownEntry = {
  /** Monotonic owner for one request/read lifecycle; stale results must not overwrite a successor. */
  operationId: number;
  sessionId: string;
  taskId: string;
  action: SessionShutdownAction;
  feedback: "toast" | "inline" | "tab";
  phase: SessionShutdownPhase;
  reason?: SessionShutdownReason;
  retryable: boolean;
  canRefresh: boolean;
  /** Captured immutable queue ownership identity for the targeted session. */
  incarnationId: string;
  /** Captured runtime execution identity for the targeted session. */
  executionId: string;
  /** Captured action eligibility evidence; retry rechecks against current state. */
  previousState: string | null;
  toastId?: string;
};

type ShutdownState = Record<string, SessionShutdownEntry>;

type ShutdownStore = ReturnType<typeof createShutdownStore>;
const shutdownByOwner = new WeakMap<object, ShutdownStore>();

function createShutdownStore() {
  return createStore<ShutdownState>(() => ({}));
}

export function getSessionShutdownStore(owner: object) {
  let store = shutdownByOwner.get(owner);
  if (!store) {
    store = createShutdownStore();
    shutdownByOwner.set(owner, store);
  }
  return store;
}

export function sessionShutdownKey(taskId: string, sessionId: string): string {
  return `${taskId}:${sessionId}`;
}

export function getSessionShutdownEntryFromStore(
  owner: object,
  taskId: string | null | undefined,
  sessionId: string | null | undefined,
): SessionShutdownEntry | undefined {
  if (!taskId || !sessionId) return undefined;
  return getSessionShutdownStore(owner).getState()[sessionShutdownKey(taskId, sessionId)];
}

export function getSessionShutdownEntry(
  owner: object,
  sessionId: string | null | undefined,
): SessionShutdownEntry | undefined {
  if (!sessionId) return undefined;
  const entries = getSessionShutdownStore(owner).getState();
  for (const [key, entry] of Object.entries(entries)) {
    if (entry.sessionId === sessionId) {
      void key;
      return entry;
    }
  }
  return undefined;
}

export function setSessionShutdownEntry(owner: object, entry: SessionShutdownEntry): void {
  const store = getSessionShutdownStore(owner);
  const key = sessionShutdownKey(entry.taskId, entry.sessionId);
  store.setState((state) => ({ ...state, [key]: { ...entry } }));
}

export function clearSessionShutdownEntry(
  owner: object,
  taskId: string | null | undefined,
  sessionId: string | null | undefined,
): void {
  if (!taskId || !sessionId) return;
  const store = getSessionShutdownStore(owner);
  const key = sessionShutdownKey(taskId, sessionId);
  store.setState((state) => {
    if (!(key in state)) return state;
    const next = { ...state };
    delete next[key];
    return next;
  }, true);
}

export function isSessionShutdownEntryInProgress(entry: SessionShutdownEntry | undefined): boolean {
  return (
    entry?.phase === "pending" ||
    entry?.phase === "checking" ||
    (entry?.phase === "failed" && entry.reason === "checking_failed")
  );
}

/** Read-only Refresh is reachable while checking or after an inconclusive check. */
export function isSessionShutdownRefreshAvailable(
  entry: SessionShutdownEntry | undefined,
): boolean {
  return (
    entry?.canRefresh === true &&
    (entry.phase === "checking" || (entry.phase === "failed" && entry.reason === "checking_failed"))
  );
}

export function isSessionShutdownPending(
  owner: object,
  sessionId: string | null | undefined,
): boolean {
  return isSessionShutdownEntryInProgress(getSessionShutdownEntry(owner, sessionId));
}

/** Pending/checking ownership blocks competing actions; finished failures do not. */
export function isSessionShutdownBlocked(
  owner: object,
  sessionId: string | null | undefined,
): boolean {
  return isSessionShutdownPending(owner, sessionId);
}

export function sessionShutdownCopyKey(entry: SessionShutdownEntry): string {
  if (entry.phase === "pending") {
    return entry.action === "stop"
      ? "task:sessionShutdownPendingStop"
      : "task:sessionShutdownPendingDelete";
  }
  if (entry.phase === "checking") {
    return "task:sessionShutdownChecking";
  }
  switch (entry.reason) {
    case "denied":
      return "task:sessionShutdownDenied";
    case "ineligible":
      return "task:sessionShutdownIneligible";
    case "not_found":
      return "task:sessionShutdownNotFound";
    case "changed":
      return "task:sessionShutdownChanged";
    case "busy":
      return "task:sessionShutdownBusy";
    case "checking_failed":
      return "task:sessionShutdownCheckFailed";
    case "offline":
    case "pending":
      return "task:sessionShutdownChecking";
    default:
      return "task:sessionShutdownUnconfirmed";
  }
}
