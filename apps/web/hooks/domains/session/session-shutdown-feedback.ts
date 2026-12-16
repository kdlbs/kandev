import {
  clearSessionShutdownEntry,
  getSessionShutdownEntryFromStore,
  isSessionShutdownEntryInProgress,
  sessionShutdownCopyKey,
  setSessionShutdownEntry,
  type SessionShutdownEntry,
} from "@/lib/session/session-shutdown-state";
import { releaseRemovalOwner } from "./session-shutdown-coordination";
import type {
  SessionActionFeedback,
  SessionShutdownDeps,
  ToastAction,
} from "./session-shutdown-types";

export type EntryFailure = {
  reason: NonNullable<SessionShutdownEntry["reason"]>;
  retryable: boolean;
  canRefresh?: boolean;
};

export type SessionShutdownCallbacks = {
  retry: (
    deps: SessionShutdownDeps,
    sessionId: string,
    taskId: string,
    feedback: SessionActionFeedback,
  ) => Promise<boolean>;
  refresh: (
    deps: SessionShutdownDeps,
    sessionId: string,
    taskId: string,
    feedback: SessionActionFeedback,
  ) => Promise<boolean>;
};

function toastActionFor(
  deps: SessionShutdownDeps,
  entry: SessionShutdownEntry,
  feedback: SessionActionFeedback,
  callbacks: SessionShutdownCallbacks,
): ToastAction | undefined {
  if (feedback !== "toast") return undefined;
  if (entry.phase === "failed" && entry.retryable) {
    return {
      label: deps.t("task:sessionShutdownRetry"),
      onClick: () => void callbacks.retry(deps, entry.sessionId, entry.taskId, feedback),
    };
  }
  if (entry.canRefresh) {
    return {
      label: deps.t("task:sessionShutdownRefresh"),
      onClick: () => void callbacks.refresh(deps, entry.sessionId, entry.taskId, feedback),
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
  if (current.phase === "failed" && !isSessionShutdownEntryInProgress(current)) {
    clearSessionShutdownEntry(deps.store, entry.taskId, entry.sessionId);
    releaseRemovalOwner(deps.store, entry.taskId, entry.sessionId);
    return;
  }
  // Pending/checking and inconclusive-check ownership stays in place; later updates present a new toast.
  setSessionShutdownEntry(deps.store, { ...current, toastId: undefined });
}

function presentToast(
  deps: SessionShutdownDeps,
  entry: SessionShutdownEntry,
  feedback: SessionActionFeedback,
  callbacks: SessionShutdownCallbacks,
  previousToastId?: string,
) {
  if (feedback !== "toast") return entry.toastId;
  const title = deps.t(sessionShutdownCopyKey(entry));
  const action = toastActionFor(deps, entry, feedback, callbacks);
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

export function dismissToastFeedback(
  deps: SessionShutdownDeps,
  entry: SessionShutdownEntry,
  feedback: SessionActionFeedback,
) {
  if (feedback !== "toast" || !entry.toastId) return;
  deps.dismissToast?.(entry.toastId);
}

export function setEntry(
  deps: SessionShutdownDeps,
  entry: SessionShutdownEntry,
  feedback: SessionActionFeedback,
  callbacks: SessionShutdownCallbacks,
  previousToastId?: string,
): SessionShutdownEntry {
  const next = { ...entry };
  if (feedback === "toast") {
    const preferred = previousToastId ?? next.toastId;
    const current = getSessionShutdownEntryFromStore(deps.store, next.taskId, next.sessionId);
    const reusable = preferred && current?.toastId === preferred ? preferred : undefined;
    next.toastId = presentToast(deps, next, feedback, callbacks, reusable);
  }
  setSessionShutdownEntry(deps.store, next);
  return next;
}

export function failEntry(
  deps: SessionShutdownDeps,
  entry: SessionShutdownEntry,
  failure: EntryFailure,
  feedback: SessionActionFeedback,
  callbacks: SessionShutdownCallbacks,
): SessionShutdownEntry {
  const { reason, retryable, canRefresh = false } = failure;
  return setEntry(
    deps,
    { ...entry, phase: "failed", reason, retryable, canRefresh },
    feedback,
    callbacks,
  );
}

export function checkEntry(
  deps: SessionShutdownDeps,
  entry: SessionShutdownEntry,
  reason: NonNullable<SessionShutdownEntry["reason"]>,
  feedback: SessionActionFeedback,
  callbacks: SessionShutdownCallbacks,
): SessionShutdownEntry {
  return setEntry(
    deps,
    { ...entry, phase: "checking", reason, retryable: false, canRefresh: true },
    feedback,
    callbacks,
  );
}
