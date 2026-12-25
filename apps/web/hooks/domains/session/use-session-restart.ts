"use client";

import { useCallback } from "react";
import { useStore } from "zustand";
import { useTranslation } from "react-i18next";
import { useAppStoreApi } from "@/components/state-provider";
import { useToast } from "@/components/toast-provider";
import { getWebSocketClient } from "@/lib/ws/connection";
import {
  getSessionRestartStore,
  isSessionRestartPending,
} from "@/lib/session/session-restart-state";
import {
  beginSessionRecoveryGuidanceOperation,
  clearSessionRecoveryGuidance,
  publishSessionRecoveryGuidance,
  sessionRecoveryGuidanceIdentityFromSession,
} from "@/lib/session/session-recovery-guidance";
import { lastAgentErrorStamp, readLastAgentError } from "@/lib/session-last-agent-error";
import type { TaskSession } from "@/lib/types/http";
import {
  sessionCatalogResumeAckSchema,
  type SessionCatalogRecord,
} from "@/lib/types/session-catalog";
import { isSessionStoppable } from "./session-action-state";
import {
  clearSessionShutdownEntry,
  getSessionShutdownEntryFromStore,
  isSessionShutdownBlocked,
} from "@/lib/session/session-shutdown-state";
import { releaseRemovalOwner } from "./session-shutdown-coordination";

/** Subscribes to the target's pending entry in the current application store. */
export function useSessionRestarting(sessionId: string | null | undefined) {
  const owner = useAppStoreApi();
  return useStore(
    getSessionRestartStore(owner),
    (sessions) => !!sessionId && sessions.has(sessionId),
  );
}

/** Restores selection ownership only when no later user navigation supersedes it. */
function restoreRestartSelection(
  owner: ReturnType<typeof useAppStoreApi>,
  taskId: string,
  sessionId: string,
  navigationRevision: number,
  wasPinned: boolean,
) {
  const current = owner.getState();
  if (
    current.tasks.activeTaskId === taskId &&
    current.tasks.activeSessionId !== sessionId &&
    current.taskRemoval.navigationRevision === navigationRevision
  ) {
    if (wasPinned) current.setActiveSession(taskId, sessionId);
    else current.setActiveSessionAuto(taskId, sessionId);
  }
}

function sessionGuidanceIdentity(
  taskId: string,
  session: TaskSession,
  error: ReturnType<typeof readLastAgentError>,
) {
  return sessionRecoveryGuidanceIdentityFromSession(
    taskId,
    session,
    error ? lastAgentErrorStamp(error) : undefined,
  );
}

function isRestartableSession(session: TaskSession | undefined): session is TaskSession {
  return !!session && isSessionStoppable(session.state);
}

async function requestSessionRestart(taskId: string, sessionId: string, connectionMessage: string) {
  const client = getWebSocketClient();
  if (!client) throw new Error(connectionMessage);
  await client.request("session.stop", { session_id: sessionId }, 15000);
  return client.request(
    "session.launch",
    { task_id: taskId, intent: "resume", session_id: sessionId },
    30000,
  );
}

type CapturedShutdownFailure = {
  operationId?: number;
  toastId?: string;
};

function captureFailedShutdown(
  owner: ReturnType<typeof useAppStoreApi>,
  taskId: string,
  sessionId: string,
): CapturedShutdownFailure {
  const entry = getSessionShutdownEntryFromStore(owner, taskId, sessionId);
  if (entry?.phase !== "failed") return {};
  return { operationId: entry.operationId, toastId: entry.toastId };
}

function clearCapturedShutdownFailure(
  owner: ReturnType<typeof useAppStoreApi>,
  taskId: string,
  sessionId: string,
  captured: CapturedShutdownFailure,
  dismissToast: (id: string) => void,
): void {
  if (captured.operationId === undefined) return;
  const current = getSessionShutdownEntryFromStore(owner, taskId, sessionId);
  if (current?.operationId !== captured.operationId || current.phase !== "failed") return;
  clearSessionShutdownEntry(owner, taskId, sessionId);
  releaseRemovalOwner(owner, taskId, sessionId);
  if (captured.toastId) dismissToast?.(captured.toastId);
}

/**
 * Stops and resumes the captured target under one store-owned pending entry.
 * The entry survives consumer unmounts and is released after either request fails
 * or both requests settle. Request success does not imply agent readiness.
 */
export function useSessionRestart(sessionId: string | null | undefined, taskId: string | null) {
  const owner = useAppStoreApi();
  const pending = getSessionRestartStore(owner);
  const isRestarting = useSessionRestarting(sessionId);
  const isRestartPending = useCallback(
    () => isSessionRestartPending(owner, sessionId),
    [owner, sessionId],
  );
  const { t } = useTranslation();
  const { toast, updateToast, dismissToast } = useToast();

  const restart = useCallback(async () => {
    if (isRestartPending() || isSessionShutdownBlocked(owner, sessionId)) return false;
    const session = findRestartableSession(owner, taskId, sessionId);
    if (!sessionId || !taskId || !session) {
      toast({
        title: t("task:sessionRestartFailed"),
        description: t("task:sessionRestartUnavailable"),
        variant: "error",
      });
      return false;
    }

    const restartSessionId = sessionId;
    const restartTaskId = taskId;
    const initial = owner.getState();
    const catalogNotice = initial.sessionCatalogRefresh.bySessionId[restartSessionId]?.record;
    const capturedFailure = captureFailedShutdown(owner, restartTaskId, restartSessionId);
    const guidanceSession = initial.taskSessions.items[restartSessionId] ?? session;
    const guidanceOperation = beginSessionRecoveryGuidanceOperation(
      owner,
      sessionGuidanceIdentity(
        restartTaskId,
        guidanceSession,
        readLastAgentError(guidanceSession.metadata),
      ),
    );
    const wasSelected =
      initial.tasks.activeTaskId === restartTaskId &&
      initial.tasks.activeSessionId === restartSessionId;
    const navigationRevision = initial.taskRemoval.navigationRevision;
    const wasPinned = initial.tasks.pinnedSessionId === restartSessionId;
    pending.setState(new Set([...pending.getState(), restartSessionId]), true);
    const toastId = toast({ title: t("task:sessionActionRestart"), variant: "loading" });
    try {
      const response = await requestSessionRestart(
        restartTaskId,
        restartSessionId,
        t("task:sessionRestartConnectionUnavailable"),
      );
      observeRestartedCatalog(owner, restartTaskId, restartSessionId, catalogNotice, response);
      clearSessionRecoveryGuidance(
        owner,
        guidanceOperation,
        currentGuidanceIdentity(owner, restartTaskId, restartSessionId, guidanceSession),
      );
      clearCapturedShutdownFailure(
        owner,
        restartTaskId,
        restartSessionId,
        capturedFailure,
        dismissToast,
      );
      updateToast(toastId, { title: t("task:sessionRestartRequested"), variant: "success" });
      return true;
    } catch (error) {
      publishSessionRecoveryGuidance(
        owner,
        guidanceOperation,
        error,
        currentGuidanceIdentity(owner, restartTaskId, restartSessionId, guidanceSession),
      );
      updateToast(toastId, {
        title: t("task:sessionRestartFailed"),
        description: error instanceof Error ? error.message : t("common:unknownError"),
        variant: "error",
      });
      return false;
    } finally {
      if (wasSelected)
        restoreRestartSelection(
          owner,
          restartTaskId,
          restartSessionId,
          navigationRevision,
          wasPinned,
        );
      const next = new Set(pending.getState());
      next.delete(restartSessionId);
      pending.setState(next, true);
    }
  }, [isRestartPending, owner, pending, sessionId, taskId, t, toast, updateToast, dismissToast]);

  return { restart, isRestarting, isRestartPending };
}

function observeRestartedCatalog(
  owner: ReturnType<typeof useAppStoreApi>,
  taskId: string,
  sessionId: string,
  notice: SessionCatalogRecord | undefined,
  response: unknown,
) {
  if (!notice || notice.disposition === "cleared") return;
  const ack = sessionCatalogResumeAckSchema.safeParse(response);
  owner.getState().observeSessionCatalogRefresh({
    taskId,
    sessionId,
    noticeRevision: notice.revision,
    owner: ack.success ? ack.data.accepted_launch_owner : undefined,
  });
}

function findRestartableSession(
  owner: ReturnType<typeof useAppStoreApi>,
  taskId: string | null,
  sessionId: string | null | undefined,
): TaskSession | undefined {
  const session = taskId
    ? owner
        .getState()
        .taskSessionsByTask.itemsByTaskId[taskId]?.find((item) => item.id === sessionId)
    : undefined;
  return isRestartableSession(session) ? session : undefined;
}

function currentGuidanceIdentity(
  owner: ReturnType<typeof useAppStoreApi>,
  taskId: string,
  sessionId: string,
  fallback: TaskSession,
) {
  const session = owner.getState().taskSessions.items[sessionId] ?? fallback;
  return sessionGuidanceIdentity(taskId, session, readLastAgentError(session.metadata));
}
