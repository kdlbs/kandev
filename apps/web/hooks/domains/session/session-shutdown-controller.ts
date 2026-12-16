import type { AppState } from "@/lib/state/store";
import type { TaskSession } from "@/lib/types/http";
import { listTaskSessions } from "@/lib/api/domains/session-api";
import { getWebSocketClient } from "@/lib/ws/connection";
import { WebSocketRequestError } from "@/lib/ws/request-error";
import { isSessionRestartPending } from "@/lib/session/session-restart-state";
import {
  clearSessionShutdownEntry,
  getSessionShutdownEntryFromStore,
  sessionShutdownCopyKey,
  setSessionShutdownEntry,
  type SessionShutdownAction,
  type SessionShutdownEntry,
  type SessionShutdownReason,
} from "@/lib/session/session-shutdown-state";
import { prepareSessionRemoval } from "@/lib/ws/handlers/task-primary-focus";
import { invalidateTaskSessionMembership } from "@/lib/state/task-session-reads";
import {
  applyMembership,
  applySessionStatus,
  canRetryAction,
  clientConnected,
  completeLocalRemoval,
  findSession,
  isForbiddenError,
  isOffline,
  pendingCopyKey,
  readConnectionStatus,
  relationChanged,
} from "./session-shutdown-effects";
import type {
  SessionActionFeedback,
  SessionShutdownDeps,
  SessionStatusResponse,
  ShutdownResult,
  ToastAction,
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
type EntryFailure = {
  reason: SessionShutdownReason;
  retryable: boolean;
  canRefresh?: boolean;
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
  | { kind: "sessions"; sessions: TaskSession[] }
  | { kind: "done"; result: ShutdownResult };
type RowOutcome = { kind: "row"; row: TaskSession } | { kind: "done"; result: ShutdownResult };
type StatusOutcome =
  | { kind: "status"; status: SessionStatusResponse }
  | { kind: "done"; result: ShutdownResult };

function toastActionFor(
  deps: SessionShutdownDeps,
  entry: SessionShutdownEntry,
  feedback: SessionActionFeedback,
): ToastAction | undefined {
  if (feedback !== "toast") return undefined;
  if (entry.phase === "failed" && entry.retryable) {
    return {
      label: deps.t("task:sessionShutdownRetry"),
      onClick: () => void retrySessionShutdown(deps, entry.sessionId, entry.taskId, feedback),
    };
  }
  if (entry.canRefresh) {
    return {
      label: deps.t("task:sessionShutdownRefresh"),
      onClick: () => void refreshSessionShutdown(deps, entry.sessionId, entry.taskId, feedback),
    };
  }
  return undefined;
}

function toastVariant(entry: SessionShutdownEntry): "error" | "loading" {
  return entry.phase === "failed" ? "error" : "loading";
}

function handleToastDismissed(
  deps: SessionShutdownDeps,
  entry: SessionShutdownEntry,
  toastId: string,
): void {
  const current = getSessionShutdownEntryFromStore(deps.store, entry.taskId, entry.sessionId);
  if (!current || current.toastId !== toastId) return;
  if (current.phase === "failed") {
    // A dismissed or expired failure no longer offers Retry. Release the failed
    // entry so a fresh eligible action can start with current identity evidence.
    clearSessionShutdownEntry(deps.store, entry.taskId, entry.sessionId);
    return;
  }
  // Pending/checking ownership stays in place; later updates present a new toast.
  setSessionShutdownEntry(deps.store, { ...current, toastId: undefined });
}

function presentToast(
  deps: SessionShutdownDeps,
  entry: SessionShutdownEntry,
  feedback: SessionActionFeedback,
  previousToastId?: string,
) {
  if (feedback !== "toast") return entry.toastId;
  const title = deps.t(sessionShutdownCopyKey(entry));
  const action = toastActionFor(deps, entry, feedback);
  const variant = toastVariant(entry);
  if (previousToastId) {
    deps.updateToast(previousToastId, {
      title,
      variant,
      action,
      duration: 15000,
      onDismiss: () => handleToastDismissed(deps, entry, previousToastId),
    });
    return previousToastId;
  }
  let createdToastId = "";
  createdToastId = deps.toast({
    title,
    variant,
    ...(action ? { action } : {}),
    duration: 15000,
    onDismiss: () => handleToastDismissed(deps, entry, createdToastId),
  });
  return createdToastId;
}

function dismissToastFeedback(
  deps: SessionShutdownDeps,
  entry: SessionShutdownEntry,
  feedback: SessionActionFeedback,
) {
  if (feedback !== "toast" || !entry.toastId) return;
  deps.dismissToast?.(entry.toastId);
}

function setEntry(
  deps: SessionShutdownDeps,
  entry: SessionShutdownEntry,
  feedback: SessionActionFeedback,
  previousToastId?: string,
): SessionShutdownEntry {
  const next = { ...entry };
  if (feedback === "toast") {
    const preferred = previousToastId ?? next.toastId;
    const current = getSessionShutdownEntryFromStore(deps.store, next.taskId, next.sessionId);
    const reusable = preferred && current?.toastId === preferred ? preferred : undefined;
    next.toastId = presentToast(deps, next, feedback, reusable);
  }
  setSessionShutdownEntry(deps.store, next);
  return next;
}

function failEntry(
  deps: SessionShutdownDeps,
  entry: SessionShutdownEntry,
  failure: EntryFailure,
  feedback: SessionActionFeedback,
): SessionShutdownEntry {
  const { reason, retryable, canRefresh = false } = failure;
  return setEntry(deps, { ...entry, phase: "failed", reason, retryable, canRefresh }, feedback);
}

function checkEntry(
  deps: SessionShutdownDeps,
  entry: SessionShutdownEntry,
  reason: SessionShutdownReason,
  canRefresh: boolean,
  feedback: SessionActionFeedback,
): SessionShutdownEntry {
  return setEntry(
    deps,
    { ...entry, phase: "checking", reason, retryable: false, canRefresh },
    feedback,
  );
}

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
  let membership: Awaited<ReturnType<typeof listTaskSessions>>;
  try {
    membership = await listTaskSessions(entry.taskId, { cache: "no-store" });
  } catch (error) {
    deps.log?.("[session-actions] reconciliation membership refresh failed", error);
    if (isOffline(deps, error)) {
      checkEntry(deps, entry, "offline", true, feedback);
    } else if (isForbiddenError(error)) {
      failEntry(deps, entry, { reason: "denied", retryable: false }, feedback);
    } else {
      failEntry(deps, entry, { reason: "unconfirmed", retryable: true }, feedback);
    }
    return { kind: "done", result: { confirmed: false } };
  }
  const sessions = Array.isArray(membership?.sessions) ? membership.sessions : null;
  if (!sessions) {
    failEntry(deps, entry, { reason: "unconfirmed", retryable: true }, feedback);
    return { kind: "done", result: { confirmed: false } };
  }
  applyMembership(deps.store, entry.taskId, sessions);
  return { kind: "sessions", sessions };
}

function resolveSessionRow(
  deps: SessionShutdownDeps,
  entry: SessionShutdownEntry,
  feedback: SessionActionFeedback,
  confirmRemoval: (() => void) | undefined,
  sessions: TaskSession[],
): RowOutcome {
  const row = sessions.find((item) => item.id === entry.sessionId);
  if (row) return { kind: "row", row };
  if (entry.action === "delete") {
    completeLocalRemoval(deps, entry.taskId, entry.sessionId, confirmRemoval);
    clearSessionShutdownEntry(deps.store, entry.taskId, entry.sessionId);
    dismissToastFeedback(deps, entry, feedback);
    return { kind: "done", result: { confirmed: true } };
  }
  if (entry.action === "stop") {
    clearSessionShutdownEntry(deps.store, entry.taskId, entry.sessionId);
    dismissToastFeedback(deps, entry, feedback);
    return { kind: "done", result: { confirmed: false } };
  }
  failEntry(deps, entry, { reason: "not_found", retryable: false }, feedback);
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
    deps.log?.("[session-actions] reconciliation status read failed", error);
    if (isOffline(deps, error)) {
      checkEntry(deps, entry, "offline", true, feedback);
    } else if (isForbiddenError(error)) {
      failEntry(deps, entry, { reason: "denied", retryable: false }, feedback);
    } else {
      failEntry(
        deps,
        entry,
        { reason: "checking_failed", retryable: false, canRefresh: true },
        feedback,
      );
    }
    return { kind: "done", result: { confirmed: false } };
  }
  if (!status || typeof status !== "object") {
    failEntry(
      deps,
      entry,
      { reason: "checking_failed", retryable: false, canRefresh: true },
      feedback,
    );
    return { kind: "done", result: { confirmed: false } };
  }
  if (status.error) {
    failEntry(deps, entry, { reason: "not_found", retryable: false }, feedback);
    return { kind: "done", result: { confirmed: false } };
  }
  return { kind: "status", status };
}

function settleReconcileStatus(
  deps: SessionShutdownDeps,
  entry: SessionShutdownEntry,
  feedback: SessionActionFeedback,
  row: TaskSession,
  status: SessionStatusResponse,
): ShutdownResult {
  applySessionStatus(deps.store, entry.taskId, entry.sessionId, status);
  if (status.shutdown_pending) {
    checkEntry(deps, entry, "pending", true, feedback);
    return { confirmed: false };
  }
  if (entry.action === "stop" && status.shutdown_confirmed) {
    clearSessionShutdownEntry(deps.store, entry.taskId, entry.sessionId);
    dismissToastFeedback(deps, entry, feedback);
    return { confirmed: true };
  }
  const retryable = canRetryAction(entry.action, status.state ?? row.state);
  failEntry(deps, entry, { reason: retryable ? "unconfirmed" : "ineligible", retryable }, feedback);
  return { confirmed: false, retryable };
}

async function reconcileAfterRequest(
  deps: SessionShutdownDeps,
  entry: SessionShutdownEntry,
  feedback: SessionActionFeedback,
  confirmRemoval?: () => void,
): Promise<ShutdownResult> {
  const checked = checkEntry(deps, entry, isOffline(deps) ? "offline" : "pending", true, feedback);
  const membership = await readMembershipForReconcile(deps, checked, feedback);
  if (membership.kind === "done") return membership.result;
  const resolved = resolveSessionRow(deps, checked, feedback, confirmRemoval, membership.sessions);
  if (resolved.kind === "done") return resolved.result;
  if (relationChanged(checked, resolved.row)) {
    failEntry(deps, checked, { reason: "changed", retryable: false, canRefresh: true }, feedback);
    return { confirmed: false, changed: true };
  }
  const client = getWebSocketClient();
  if (!client || !clientConnected(client)) {
    checkEntry(deps, checked, "offline", true, feedback);
    return { confirmed: false };
  }
  const outcome = await readReconcileStatus(deps, client, checked, feedback);
  if (outcome.kind === "done") return outcome.result;
  return settleReconcileStatus(deps, checked, feedback, resolved.row, outcome.status);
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

function shutdownIdentity(
  args: ShutdownArgs & { feedback: SessionActionFeedback },
  session: TaskSession | undefined,
): ShutdownIdentity {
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
  const entry = setEntry(
    deps,
    {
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
  );
  if (feedback === "toast" && entry.toastId) {
    deps.updateToast(entry.toastId, {
      title: deps.t(pendingCopyKey(action)),
      variant: "loading",
    });
  }
  return entry;
}

function finishShutdownSuccess(
  deps: SessionShutdownDeps,
  entry: SessionShutdownEntry,
  feedback: SessionActionFeedback,
  confirmRemoval?: () => void,
) {
  clearSessionShutdownEntry(deps.store, entry.taskId, entry.sessionId);
  dismissToastFeedback(deps, entry, feedback);
  if (entry.action === "delete") {
    completeLocalRemoval(deps, entry.taskId, entry.sessionId, confirmRemoval);
  }
}

async function handleShutdownFailure(
  deps: SessionShutdownDeps,
  entry: SessionShutdownEntry,
  feedback: SessionActionFeedback,
  error: unknown,
  confirmRemoval?: () => void,
): Promise<boolean> {
  deps.log?.("[session-actions] session shutdown request failed", error);
  const classification = classifyRequestFailure(error);
  if (classification.kind === "reconcile") {
    const result = await reconcileAfterRequest(deps, entry, feedback, confirmRemoval);
    return result.confirmed;
  }
  failEntry(deps, entry, classification, feedback);
  return false;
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
  const confirmRemoval =
    action === "delete" ? prepareSessionRemoval(store, sessionId, taskId) : undefined;
  const entry = beginShutdown(deps, { sessionId, taskId, action, feedback }, existing, session);
  const client = getWebSocketClient();
  if (!client || !clientConnected(client)) {
    const result = await reconcileAfterRequest(deps, entry, feedback, confirmRemoval);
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
    return handleShutdownFailure(deps, entry, feedback, error, confirmRemoval);
  }
  finishShutdownSuccess(deps, entry, feedback, confirmRemoval);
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
    invalidateTaskSessionMembership(store, taskId);
    return false;
  }
  if (!canRetryAction(entry.action, current.state)) {
    failEntry(deps, entry, { reason: "ineligible", retryable: false }, feedback);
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
  // reachable toast instead of updating the dismissed id.
  const refreshedEntry =
    feedback === "toast" && entry.toastId ? { ...entry, toastId: undefined } : entry;
  if (refreshedEntry !== entry) {
    setSessionShutdownEntry(deps.store, refreshedEntry);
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
