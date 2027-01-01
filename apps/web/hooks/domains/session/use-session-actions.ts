"use client";

import { useCallback, useEffect, useRef } from "react";
import { useTranslation } from "react-i18next";
import { useStore } from "zustand";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";
import { useToast } from "@/components/toast-provider";
import { deleteTaskAfterUserAction } from "@/lib/api/domains/kanban-api";
import { resolveSessionDeletionTarget } from "@/lib/session/session-deletion";
import { getWebSocketClient } from "@/lib/ws/connection";
import { useSessionRestart } from "./use-session-restart";
import {
  getSessionShutdownEntryFromStore,
  getSessionShutdownStore,
  isSessionShutdownEntryInProgress,
  sessionShutdownKey,
  type SessionShutdownEntry,
} from "@/lib/session/session-shutdown-state";
import {
  refreshSessionShutdown,
  retrySessionShutdown,
  runSessionShutdown,
  subscribeReconnectReconciliation,
  type SessionActionFeedback,
  type SessionShutdownDeps,
} from "./session-shutdown-controller";

export { isSessionStoppable, isSessionDeletable, isSessionResumable } from "./session-action-state";
export type { SessionActionFeedback } from "./session-shutdown-controller";

type SessionActionsArgs = {
  sessionId: string | null | undefined;
  taskId: string | null;
  /** Optional callback after a successful delete (e.g. close a tab/panel). */
  onDeleted?: () => void;
};

export type RemoveSessionOptions = {
  feedback?: SessionActionFeedback;
};

export type StopSessionOptions = {
  feedback?: SessionActionFeedback;
};

type WsActionOptions = {
  timeout?: number;
  feedback?: SessionActionFeedback;
  requestOverride?: () => Promise<unknown>;
};

type WsActionFn = (
  action: string,
  label: string,
  payload: Record<string, unknown>,
  options?: WsActionOptions,
) => Promise<boolean>;

/** Reports a request outcome and returns false when the operation cannot succeed. */
function useWsAction(): WsActionFn {
  const { toast, updateToast } = useToast();
  const { t } = useTranslation("task");
  return useCallback(
    async (
      action,
      labelKey,
      payload,
      { timeout = 15000, feedback = "toast", requestOverride }: WsActionOptions = {},
    ) => {
      const client = getWebSocketClient();
      if (!client && !requestOverride) return false;
      const toastId =
        feedback === "toast"
          ? toast({
              title: t("task:sessionActionProgress", { action: t(labelKey) }),
              variant: "loading",
            })
          : null;
      try {
        await (requestOverride ? requestOverride() : client!.request(action, payload, timeout));
        if (toastId) {
          updateToast(toastId, {
            title: t("task:sessionActionSuccessful", { action: t(labelKey) }),
            variant: "success",
          });
        }
        return true;
      } catch (error) {
        const msg = error instanceof Error ? error.message : t("common:unknownError");
        const title = t("task:sessionActionFailed", { action: t(labelKey) });
        if (toastId) {
          updateToast(toastId, { title, description: msg, variant: "error" });
        } else {
          toast({ title, description: msg, variant: "error" });
        }
        return false;
      }
    },
    [t, toast, updateToast],
  );
}

/** Subscribes to shared per-session shutdown feedback without retaining discarded stores. */
export function useSessionShutdownFeedback(
  taskId: string | null | undefined,
  sessionId: string | null | undefined,
): SessionShutdownEntry | undefined {
  const owner = useAppStoreApi();
  return useStore(getSessionShutdownStore(owner), (state) =>
    taskId && sessionId ? state[sessionShutdownKey(taskId, sessionId)] : undefined,
  );
}

function useSessionShutdownDeps(
  appStoreApi: ReturnType<typeof useAppStoreApi>,
  onDeletedRef: { current: (() => void) | undefined },
): () => SessionShutdownDeps {
  const { t } = useTranslation("task");
  const toastApi = useToast();
  return useCallback(
    (): SessionShutdownDeps => ({
      store: appStoreApi,
      t,
      toast: toastApi.toast,
      updateToast: toastApi.updateToast,
      dismissToast: toastApi.dismissToast,
      onDeleted: () => onDeletedRef.current?.(),
      log: (message, error) => console.error(message, error),
    }),
    [appStoreApi, t, toastApi],
  );
}

function useReconnectReconciliation(
  shutdownDeps: () => SessionShutdownDeps,
  sessionId: string | null | undefined,
  taskId: string | null,
) {
  useEffect(() => {
    if (!sessionId || !taskId) return;
    return subscribeReconnectReconciliation(shutdownDeps(), sessionId, taskId);
  }, [shutdownDeps, sessionId, taskId]);
}

type LifecycleActionsContext = {
  sessionId: string | null | undefined;
  taskId: string | null;
  appStoreApi: ReturnType<typeof useAppStoreApi>;
  isRestartPending: () => boolean;
  shutdownDeps: () => SessionShutdownDeps;
  wsAction: WsActionFn;
  removeQuickChatSession: (sessionId: string) => void;
};

function useStopSessionAction(context: LifecycleActionsContext) {
  const { sessionId, taskId, appStoreApi, isRestartPending, shutdownDeps } = context;
  return useCallback(
    async (options: StopSessionOptions = {}) => {
      if (!sessionId || !taskId || isRestartPending()) return false;
      const entry = getSessionShutdownEntryFromStore(appStoreApi, taskId, sessionId);
      if (isSessionShutdownEntryInProgress(entry)) return false;
      return runSessionShutdown(shutdownDeps(), {
        sessionId,
        taskId,
        action: "stop",
        feedback: options.feedback,
      });
    },
    [sessionId, taskId, isRestartPending, appStoreApi, shutdownDeps],
  );
}

function useResumeSessionAction(context: LifecycleActionsContext) {
  const { sessionId, taskId, appStoreApi, isRestartPending, wsAction } = context;
  return useCallback(async () => {
    if (!sessionId || !taskId || isRestartPending()) return false;
    const entry = getSessionShutdownEntryFromStore(appStoreApi, taskId, sessionId);
    if (isSessionShutdownEntryInProgress(entry)) return false;
    return wsAction(
      "session.launch",
      "task:sessionActionResume",
      { task_id: taskId, intent: "resume", session_id: sessionId },
      { timeout: 30000 },
    );
  }, [sessionId, taskId, isRestartPending, appStoreApi, wsAction]);
}

function useRemoveSessionAction(context: LifecycleActionsContext) {
  const {
    sessionId,
    taskId,
    appStoreApi,
    isRestartPending,
    shutdownDeps,
    wsAction,
    removeQuickChatSession,
  } = context;
  return useCallback(
    async (options: RemoveSessionOptions = {}) => {
      if (!sessionId || !taskId || isRestartPending()) return false;
      const deletionTarget = resolveSessionDeletionTarget(
        sessionId,
        taskId,
        appStoreApi.getState().quickChat.sessions,
      );
      if (deletionTarget.kind === "quick-chat-task") {
        const ok = await wsAction(
          "session.delete",
          "task:sessionActionDelete",
          { session_id: sessionId },
          {
            timeout: 15000,
            feedback: options.feedback,
            requestOverride: () => deleteTaskAfterUserAction(deletionTarget.taskId),
          },
        );
        if (!ok) return false;
        removeQuickChatSession(sessionId);
        return true;
      }
      const entry = getSessionShutdownEntryFromStore(appStoreApi, taskId, sessionId);
      if (isSessionShutdownEntryInProgress(entry)) return false;
      return runSessionShutdown(shutdownDeps(), {
        sessionId: deletionTarget.sessionId,
        taskId,
        action: "delete",
        feedback: options.feedback,
      });
    },
    [
      sessionId,
      taskId,
      isRestartPending,
      appStoreApi,
      wsAction,
      removeQuickChatSession,
      shutdownDeps,
    ],
  );
}

function useShutdownRecoveryActions(context: LifecycleActionsContext) {
  const { sessionId, taskId, appStoreApi, isRestartPending, shutdownDeps } = context;
  const retryShutdown = useCallback(
    async (options: RemoveSessionOptions = {}) => {
      if (!sessionId || !taskId || isRestartPending()) return false;
      const entry = getSessionShutdownEntryFromStore(appStoreApi, taskId, sessionId);
      if (!entry || entry.phase !== "failed") return false;
      return retrySessionShutdown(
        shutdownDeps(),
        sessionId,
        taskId,
        options.feedback ?? entry.feedback,
      );
    },
    [sessionId, taskId, isRestartPending, appStoreApi, shutdownDeps],
  );
  const refreshShutdown = useCallback(async () => {
    if (!sessionId || !taskId) return false;
    const entry = getSessionShutdownEntryFromStore(appStoreApi, taskId, sessionId);
    if (!entry) return false;
    return refreshSessionShutdown(shutdownDeps(), sessionId, taskId, entry.feedback);
  }, [sessionId, taskId, appStoreApi, shutdownDeps]);
  return { retryShutdown, refreshShutdown };
}

function useSessionLifecycleActions(context: LifecycleActionsContext) {
  const stop = useStopSessionAction(context);
  const resume = useResumeSessionAction(context);
  const remove = useRemoveSessionAction(context);
  const { retryShutdown, refreshShutdown } = useShutdownRecoveryActions(context);
  return { stop, resume, remove, retryShutdown, refreshShutdown };
}

/**
 * Binds lifecycle actions to the current task and session identities.
 * Stop, Resume, and Delete reject activation while Restart or another shutdown
 * action owns the target. Shared feedback stays reachable after menus close.
 */
export function useSessionActions({ sessionId, taskId, onDeleted }: SessionActionsArgs) {
  const wsAction = useWsAction();
  const removeQuickChatSession = useAppStore((state) => state.removeQuickChatSession);
  const appStoreApi = useAppStoreApi();
  const onDeletedRef = useRef(onDeleted);
  onDeletedRef.current = onDeleted;
  const { restart, isRestarting, isRestartPending } = useSessionRestart(sessionId, taskId);
  const shutdownFeedback = useSessionShutdownFeedback(taskId, sessionId);
  const shutdownDeps = useSessionShutdownDeps(appStoreApi, onDeletedRef);
  useReconnectReconciliation(shutdownDeps, sessionId, taskId);

  const setPrimary = useCallback(
    () =>
      sessionId &&
      wsAction(
        "session.set_primary",
        "task:sessionActionSetPrimary",
        { session_id: sessionId },
        { timeout: 15000, feedback: "inline" },
      ),
    [sessionId, wsAction],
  );

  const lifecycle = useSessionLifecycleActions({
    sessionId,
    taskId,
    appStoreApi,
    isRestartPending,
    shutdownDeps,
    wsAction,
    removeQuickChatSession,
  });
  const shutdownInProgress = isSessionShutdownEntryInProgress(shutdownFeedback);
  const isPending = isRestarting || shutdownInProgress;
  const isBlocked = isPending;

  return {
    setPrimary,
    ...lifecycle,
    restart,
    isRestarting,
    isPending,
    isBlocked,
    shutdownFeedback,
  };
}
