import type { AppState } from "@/lib/state/store";
import type { TaskSession } from "@/lib/types/http";
import { getWebSocketClient } from "@/lib/ws/connection";
import { WebSocketRequestError } from "@/lib/ws/request-error";
import { isSessionRestartPending } from "@/lib/session/session-restart-state";
import {
  clearSessionShutdownEntry,
  getSessionShutdownEntryFromStore,
  setSessionShutdownEntry,
  type SessionShutdownAction,
  type SessionShutdownEntry,
  type SessionShutdownReason,
} from "@/lib/session/session-shutdown-state";
import { prepareSessionRemoval } from "@/lib/ws/handlers/task-primary-focus";
import { invalidateTaskSessionMembership } from "@/lib/state/task-session-reads";
import {
  allocateShutdownOperationId,
  getRemovalOwner,
  isShutdownOperationCurrent,
  reconcileOnce,
  releaseRemovalOwner,
  rememberRemovalOwner,
  takeRemovalOwner,
} from "./session-shutdown-coordination";
import {
  applySessionStatus,
  canRetryAction,
  clientConnected,
  completeLocalRemoval,
  findSession,
  isForbiddenError,
  isOffline,
  readConnectionStatus,
  relationChanged,
} from "./session-shutdown-effects";
import {
  checkEntry,
  dismissToastFeedback,
  failEntry,
  setEntry,
  type SessionShutdownCallbacks,
} from "./session-shutdown-feedback";
import { readReconcileMembership } from "./session-shutdown-membership";
import type {
  SessionActionFeedback,
  SessionShutdownDeps,
  SessionStatusResponse,
  ShutdownResult,
} from "./session-shutdown-types";

export type {
  SessionActionFeedback,
  SessionShutdownDeps,
  ToastAction,
  ToastInput,
} from "./session-shutdown-types";

type ShutdownArgs = {
  sessionId: string;
  taskId: string;
  action: SessionShutdownAction;
  feedback?: SessionActionFeedback;
  expectedIdentity?: ShutdownIdentity;
};
type FailureClassification =
  | {
      kind: "failed";
      reason: SessionShutdownReason;
      retryable: boolean;
      canRefresh?: boolean;
    }
  | { kind: "reconcile" };
type ShutdownIdentity = { incarnationId: string; executionId: string };
type MembershipOutcome =
  | {
      kind: "sessions";
      sessions: TaskSession[];
      isCurrent: () => boolean;
      release: () => void;
    }
  | { kind: "done"; result: ShutdownResult };
type RowOutcome = { kind: "row"; row: TaskSession } | { kind: "done"; result: ShutdownResult };
type StatusOutcome =
  | { kind: "status"; status: SessionStatusResponse }
  | { kind: "done"; result: ShutdownResult };

const shutdownCallbacks: SessionShutdownCallbacks = {
  retry: retrySessionShutdown,
  refresh: refreshSessionShutdown,
};

function conflictFailure(kind: unknown): FailureClassification {
  if (kind === "changed") {
    return { kind: "failed", reason: "changed", retryable: false, canRefresh: true };
  }
  if (kind === "ineligible") {
    return { kind: "failed", reason: "ineligible", retryable: false };
  }
  return { kind: "failed", reason: "busy", retryable: true };
}

function classifyRequestFailure(error: unknown): FailureClassification {
  if (!(error instanceof WebSocketRequestError)) return { kind: "reconcile" };
  switch (error.code) {
    case "SESSION_SHUTDOWN_UNCONFIRMED":
      return { kind: "failed", reason: "unconfirmed", retryable: true };
    case "FORBIDDEN":
    case "UNAUTHORIZED":
      return { kind: "failed", reason: "denied", retryable: false };
    case "NOT_FOUND":
      return { kind: "reconcile" };
    case "CONFLICT":
      return conflictFailure(error.details?.kind);
    case "INTERNAL_ERROR":
      return { kind: "failed", reason: "unconfirmed", retryable: true };
    default:
      return { kind: "reconcile" };
  }
}

async function readMembershipForReconcile(
  deps: SessionShutdownDeps,
  entry: SessionShutdownEntry,
  feedback: SessionActionFeedback,
): Promise<MembershipOutcome> {
  const outcome = await readReconcileMembership(deps, entry, () =>
    isShutdownOperationCurrent(deps, entry),
  );
  if (outcome.kind === "stale" || !isShutdownOperationCurrent(deps, entry)) {
    return { kind: "done", result: { confirmed: false } };
  }
  if (outcome.kind === "sessions") {
    return {
      kind: "sessions",
      sessions: outcome.sessions,
      isCurrent: outcome.isCurrent,
      release: outcome.release,
    };
  }
  if (outcome.kind === "denied") {
    failEntry(deps, entry, { reason: "denied", retryable: false }, feedback, shutdownCallbacks);
  } else if (outcome.kind === "offline") {
    checkEntry(deps, entry, "offline", feedback, shutdownCallbacks);
  } else {
    failEntry(
      deps,
      entry,
      { reason: "checking_failed", retryable: false, canRefresh: true },
      feedback,
      shutdownCallbacks,
    );
  }
  return { kind: "done", result: { confirmed: false } };
}

function resolveSessionRow(
  deps: SessionShutdownDeps,
  entry: SessionShutdownEntry,
  feedback: SessionActionFeedback,
  sessions: TaskSession[],
): RowOutcome {
  const row = sessions.find((item) => item.id === entry.sessionId);
  if (row) return { kind: "row", row };
  if (entry.action === "delete") {
    const removalOwner = takeRemovalOwner(deps.store, entry);
    completeLocalRemoval(deps, entry.taskId, entry.sessionId, removalOwner);
    clearSessionShutdownEntry(deps.store, entry.taskId, entry.sessionId);
    dismissToastFeedback(deps, entry, feedback);
    return { kind: "done", result: { confirmed: true } };
  }
  clearSessionShutdownEntry(deps.store, entry.taskId, entry.sessionId);
  releaseRemovalOwner(deps.store, entry.taskId, entry.sessionId);
  dismissToastFeedback(deps, entry, feedback);
  return { kind: "done", result: { confirmed: false } };
}

async function readReconcileStatus(
  deps: SessionShutdownDeps,
  client: NonNullable<ReturnType<typeof getWebSocketClient>>,
  entry: SessionShutdownEntry,
  feedback: SessionActionFeedback,
): Promise<StatusOutcome> {
  let status: SessionStatusResponse;
  try {
    status = await client.request<SessionStatusResponse>(
      "task.session.status",
      { task_id: entry.taskId, session_id: entry.sessionId },
      15000,
    );
  } catch (error) {
    if (!isShutdownOperationCurrent(deps, entry)) {
      return { kind: "done", result: { confirmed: false } };
    }
    deps.log?.("[session-actions] reconciliation status read failed", error);
    if (isOffline(deps, error)) {
      checkEntry(deps, entry, "offline", feedback, shutdownCallbacks);
    } else if (isForbiddenError(error)) {
      failEntry(deps, entry, { reason: "denied", retryable: false }, feedback, shutdownCallbacks);
    } else {
      failEntry(
        deps,
        entry,
        { reason: "checking_failed", retryable: false, canRefresh: true },
        feedback,
        shutdownCallbacks,
      );
    }
    return { kind: "done", result: { confirmed: false } };
  }
  if (!isShutdownOperationCurrent(deps, entry)) {
    return { kind: "done", result: { confirmed: false } };
  }
  if (!status || typeof status !== "object") {
    failEntry(
      deps,
      entry,
      { reason: "checking_failed", retryable: false, canRefresh: true },
      feedback,
      shutdownCallbacks,
    );
    return { kind: "done", result: { confirmed: false } };
  }
  if (status.error) {
    failEntry(deps, entry, { reason: "not_found", retryable: false }, feedback, shutdownCallbacks);
    return { kind: "done", result: { confirmed: false } };
  }
  return { kind: "status", status };
}

function statusIsOlderThanLiveRow(status: SessionStatusResponse, row: TaskSession): boolean {
  if (!status.updated_at || !row.updated_at) return false;
  const statusTime = Date.parse(status.updated_at);
  const rowTime = Date.parse(row.updated_at);
  return Number.isFinite(statusTime) && Number.isFinite(rowTime) && statusTime < rowTime;
}

function settleReconcileStatus(
  deps: SessionShutdownDeps,
  entry: SessionShutdownEntry,
  feedback: SessionActionFeedback,
  row: TaskSession,
  status: SessionStatusResponse,
): ShutdownResult {
  if (!isShutdownOperationCurrent(deps, entry)) return { confirmed: false };
  const liveRow = findSession(deps.store.getState(), entry.taskId, entry.sessionId);
  if (!liveRow) {
    failEntry(deps, entry, { reason: "not_found", retryable: false }, feedback, shutdownCallbacks);
    return { confirmed: false };
  }
  if (relationChanged(entry, liveRow)) {
    failEntry(
      deps,
      entry,
      { reason: "changed", retryable: false, canRefresh: true },
      feedback,
      shutdownCallbacks,
    );
    return { confirmed: false, changed: true };
  }
  if (statusIsOlderThanLiveRow(status, liveRow)) {
    failEntry(
      deps,
      entry,
      { reason: "checking_failed", retryable: false, canRefresh: true },
      feedback,
      shutdownCallbacks,
    );
    return { confirmed: false };
  }
  applySessionStatus(deps.store, entry.taskId, entry.sessionId, status);
  if (status.shutdown_pending) {
    checkEntry(deps, entry, "pending", feedback, shutdownCallbacks);
    return { confirmed: false };
  }
  if (entry.action === "stop" && status.shutdown_confirmed) {
    clearSessionShutdownEntry(deps.store, entry.taskId, entry.sessionId);
    releaseRemovalOwner(deps.store, entry.taskId, entry.sessionId);
    dismissToastFeedback(deps, entry, feedback);
    return { confirmed: true };
  }
  const retryable = canRetryAction(entry.action, status.state ?? row.state);
  failEntry(
    deps,
    entry,
    { reason: retryable ? "unconfirmed" : "ineligible", retryable },
    feedback,
    shutdownCallbacks,
  );
  return { confirmed: false, retryable };
}

async function reconcileAfterRequestOwned(
  deps: SessionShutdownDeps,
  entry: SessionShutdownEntry,
  feedback: SessionActionFeedback,
): Promise<ShutdownResult> {
  if (!isShutdownOperationCurrent(deps, entry)) return { confirmed: false };
  const checked = checkEntry(
    deps,
    entry,
    isOffline(deps) ? "offline" : "pending",
    feedback,
    shutdownCallbacks,
  );
  const membership = await readMembershipForReconcile(deps, checked, feedback);
  if (membership.kind === "done") return membership.result;
  let resolved: RowOutcome;
  try {
    if (!isShutdownOperationCurrent(deps, checked)) return { confirmed: false };
    if (!membership.isCurrent()) {
      failEntry(
        deps,
        checked,
        { reason: "checking_failed", retryable: false, canRefresh: true },
        feedback,
        shutdownCallbacks,
      );
      return { confirmed: false };
    }
    resolved = resolveSessionRow(deps, checked, feedback, membership.sessions);
  } finally {
    membership.release();
  }
  if (resolved.kind === "done") return resolved.result;
  if (relationChanged(checked, resolved.row)) {
    failEntry(
      deps,
      checked,
      { reason: "changed", retryable: false, canRefresh: true },
      feedback,
      shutdownCallbacks,
    );
    return { confirmed: false, changed: true };
  }
  const client = getWebSocketClient();
  if (!client || !clientConnected(client)) {
    checkEntry(deps, checked, "offline", feedback, shutdownCallbacks);
    return { confirmed: false };
  }
  const outcome = await readReconcileStatus(deps, client, checked, feedback);
  if (outcome.kind === "done") return outcome.result;
  return settleReconcileStatus(deps, checked, feedback, resolved.row, outcome.status);
}

async function reconcileAfterRequest(
  deps: SessionShutdownDeps,
  entry: SessionShutdownEntry,
  feedback: SessionActionFeedback,
): Promise<ShutdownResult> {
  return reconcileOnce(deps.store, entry, () => reconcileAfterRequestOwned(deps, entry, feedback));
}

function toastDepsForRetry(
  deps: SessionShutdownDeps,
  entry: SessionShutdownEntry,
  feedback: SessionActionFeedback,
) {
  if (entry.toastId && feedback === "toast" && deps.dismissToast) {
    deps.dismissToast(entry.toastId);
  }
  return deps;
}

function entryInProgress(entry: SessionShutdownEntry | undefined): boolean {
  return entry?.phase === "pending" || entry?.phase === "checking";
}

function shutdownIdentity(args: ShutdownArgs, session: TaskSession | undefined): ShutdownIdentity {
  return {
    incarnationId: args.expectedIdentity?.incarnationId ?? session?.queue_incarnation_id ?? "",
    executionId: args.expectedIdentity?.executionId ?? session?.agent_execution_id ?? "",
  };
}

function beginShutdown(
  deps: SessionShutdownDeps,
  args: ShutdownArgs & { feedback: SessionActionFeedback },
  existing: SessionShutdownEntry | undefined,
  session: TaskSession | undefined,
): SessionShutdownEntry {
  const { sessionId, taskId, action, feedback } = args;
  if (existing?.toastId && deps.dismissToast) {
    deps.dismissToast(existing.toastId);
  }
  const retainedToastId =
    feedback === "toast" && existing?.toastId && !deps.dismissToast ? existing.toastId : undefined;
  const identity = shutdownIdentity(args, session);
  return setEntry(
    deps,
    {
      operationId: allocateShutdownOperationId(),
      sessionId,
      taskId,
      action,
      feedback,
      phase: "pending",
      retryable: true,
      canRefresh: false,
      incarnationId: identity.incarnationId,
      executionId: identity.executionId,
      previousState: session?.state ?? null,
      toastId: retainedToastId,
    },
    feedback,
    shutdownCallbacks,
  );
}

function finishShutdownSuccess(
  deps: SessionShutdownDeps,
  entry: SessionShutdownEntry,
  feedback: SessionActionFeedback,
) {
  const removalOwner = entry.action === "delete" ? takeRemovalOwner(deps.store, entry) : undefined;
  clearSessionShutdownEntry(deps.store, entry.taskId, entry.sessionId);
  dismissToastFeedback(deps, entry, feedback);
  if (entry.action === "delete") {
    completeLocalRemoval(deps, entry.taskId, entry.sessionId, removalOwner);
  } else {
    releaseRemovalOwner(deps.store, entry.taskId, entry.sessionId);
  }
}

async function handleShutdownFailure(
  deps: SessionShutdownDeps,
  entry: SessionShutdownEntry,
  feedback: SessionActionFeedback,
  error: unknown,
): Promise<boolean> {
  if (!isShutdownOperationCurrent(deps, entry)) return false;
  deps.log?.("[session-actions] session shutdown request failed", error);
  const classification = classifyRequestFailure(error);
  if (classification.kind === "reconcile") {
    const result = await reconcileAfterRequest(deps, entry, feedback);
    return result.confirmed;
  }
  failEntry(deps, entry, classification, feedback, shutdownCallbacks);
  return false;
}

function prepareRemovalForRun(
  store: SessionShutdownDeps["store"],
  args: ShutdownArgs,
): (() => void) | undefined {
  if (args.action !== "delete") {
    releaseRemovalOwner(store, args.taskId, args.sessionId);
    return undefined;
  }
  return (
    (args.expectedIdentity ? getRemovalOwner(store, args.taskId, args.sessionId) : undefined) ??
    prepareSessionRemoval(store, args.sessionId, args.taskId)
  );
}

function rememberRemovalForRun(
  store: SessionShutdownDeps["store"],
  entry: SessionShutdownEntry,
  confirmRemoval: (() => void) | undefined,
): void {
  if (entry.action === "delete" && confirmRemoval) {
    rememberRemovalOwner(store, entry, confirmRemoval);
  }
}

export async function runSessionShutdown(
  deps: SessionShutdownDeps,
  args: ShutdownArgs,
): Promise<boolean> {
  const feedback = args.feedback ?? "toast";
  const { sessionId, taskId, action } = args;
  const store = deps.store;
  if (!sessionId || !taskId) return false;
  const existing = getSessionShutdownEntryFromStore(store, taskId, sessionId);
  if (entryInProgress(existing) || isSessionRestartPending(store, sessionId)) return false;
  const session = findSession(store.getState(), taskId, sessionId);
  const confirmRemoval = prepareRemovalForRun(store, args);
  const entry = beginShutdown(deps, { ...args, feedback }, existing, session);
  rememberRemovalForRun(store, entry, confirmRemoval);
  const client = getWebSocketClient();
  if (!client || !clientConnected(client)) {
    const result = await reconcileAfterRequest(deps, entry, feedback);
    return result.confirmed;
  }
  try {
    await client.request(
      action === "stop" ? "session.stop" : "session.delete",
      {
        session_id: sessionId,
        expected_queue_incarnation_id: entry.incarnationId,
        expected_agent_execution_id: entry.executionId,
      },
      15000,
    );
  } catch (error) {
    return handleShutdownFailure(deps, entry, feedback, error);
  }
  if (!isShutdownOperationCurrent(deps, entry)) return false;
  finishShutdownSuccess(deps, entry, feedback);
  return true;
}

export async function retrySessionShutdown(
  deps: SessionShutdownDeps,
  sessionId: string,
  taskId: string,
  feedback: SessionActionFeedback = "toast",
): Promise<boolean> {
  const store = deps.store;
  const entry = getSessionShutdownEntryFromStore(store, taskId, sessionId);
  if (!entry || !entry.retryable || entryInProgress(entry)) return false;
  if (isSessionRestartPending(store, sessionId)) return false;
  const current = findSession(store.getState(), taskId, sessionId);
  if (!current || relationChanged(entry, current)) {
    clearSessionShutdownEntry(store, taskId, sessionId);
    releaseRemovalOwner(store, taskId, sessionId);
    invalidateTaskSessionMembership(store, taskId);
    return false;
  }
  if (!canRetryAction(entry.action, current.state)) {
    failEntry(deps, entry, { reason: "ineligible", retryable: false }, feedback, shutdownCallbacks);
    releaseRemovalOwner(store, taskId, sessionId);
    return false;
  }
  const retryEntry = { ...entry };
  clearSessionShutdownEntry(store, taskId, sessionId);
  const dismissRetryId =
    feedback === "toast" && retryEntry.toastId ? retryEntry.toastId : undefined;
  if (dismissRetryId && deps.dismissToast) deps.dismissToast(dismissRetryId);
  const retryDeps: SessionShutdownDeps = {
    ...toastDepsForRetry(deps, retryEntry, feedback),
    onDeleted: deps.onDeleted,
  };
  return runSessionShutdown(retryDeps, {
    sessionId,
    taskId,
    action: entry.action,
    feedback,
    expectedIdentity: {
      incarnationId: entry.incarnationId,
      executionId: entry.executionId,
    },
  });
}

export async function refreshSessionShutdown(
  deps: SessionShutdownDeps,
  sessionId: string,
  taskId: string,
  feedback: SessionActionFeedback = "toast",
): Promise<boolean> {
  const entry = getSessionShutdownEntryFromStore(deps.store, taskId, sessionId);
  if (!entry) return false;
  // A toast action dismisses its own toast on click. Drop the stale toast id
  // before reconciling so unresolved checking/failure feedback presents a new
  // reachable toast instead of updating the dismissed id. This also lets an
  // in-flight reconciliation create fresh feedback through the cleared entry.
  const refreshedEntry =
    feedback === "toast" && entry.toastId ? { ...entry, toastId: undefined } : entry;
  if (refreshedEntry !== entry) {
    setSessionShutdownEntry(deps.store, refreshedEntry);
    if (entry.toastId) deps.dismissToast?.(entry.toastId);
  }
  const result = await reconcileAfterRequest(deps, refreshedEntry, feedback);
  return result.confirmed;
}

export function subscribeReconnectReconciliation(
  deps: SessionShutdownDeps,
  sessionId: string | undefined,
  taskId: string | null,
): () => void {
  if (!sessionId || !taskId || typeof deps.store.subscribe !== "function") return () => undefined;
  let previous = readConnectionStatus(deps.store);
  return deps.store.subscribe((state) => {
    const next = (state as AppState & { connection?: { status?: string } }).connection?.status;
    if (next === "connected" && previous !== "connected") {
      const entry = getSessionShutdownEntryFromStore(deps.store, taskId, sessionId);
      if (
        entry?.phase === "checking" &&
        (entry.reason === "offline" || entry.reason === "pending")
      ) {
        void reconcileAfterRequest(deps, entry, entry.feedback);
      }
    }
    previous = next;
  });
}
