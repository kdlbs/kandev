import type { ActiveSessionRecovery } from "@/lib/active-session-recovery";
import { useAppStore } from "@/components/state-provider";
import type { SessionRecoveryActions } from "@/hooks/domains/session/use-session-recovery-actions";
import { matchingAutomaticRecovery } from "@/lib/session-recovery-presentation";
import { normalizeRecoverySummary } from "@/lib/session-recovery-summary";
import { formatEnvironmentLabel } from "@/lib/environment-label";
import { useTaskLaunchErrorContext } from "../task-launch-error-context";
import { useSessionProfileExists } from "./session-stopped-banner";

export function useRecoveryCardEnvironment(sessionId: string) {
  const profileExists = useSessionProfileExists(sessionId);
  const executorName = useSessionExecutionHostName(sessionId);
  const executorProfileName = useAppStore(
    (state) => state.taskSessions.items[sessionId]?.executor_profile_name,
  );
  return {
    profileExists,
    environmentLabel: formatEnvironmentLabel(executorName, executorProfileName),
  };
}

export function useSessionExecutionHostName(sessionId: string) {
  return useAppStore((state) =>
    safeExecutionHostNameForSession(state.taskSessions.items[sessionId], state.executors.items),
  );
}

export function useRecoveryCardEffectiveActions(
  sessionId: string,
  actions: SessionRecoveryActions,
) {
  const remoteRecoveryActive = useAppStore((state) => {
    const summary = normalizeRecoverySummary(state.taskSessions.items[sessionId]?.recovery_summary);
    return summary?.connection === "reconnecting" || summary?.connection === "catching_up";
  });
  const correlatedGuard =
    remoteRecoveryActive &&
    actions.guardDetails?.kind === "session_recovery_in_progress" &&
    actions.guardDetails.retryable;
  if (!correlatedGuard && !remoteRecoveryActive) {
    return { remoteRecoveryActive, correlatedGuard, effectiveActions: actions };
  }
  return {
    remoteRecoveryActive,
    correlatedGuard,
    effectiveActions: {
      ...actions,
      ...(correlatedGuard ? { guardDetails: null, recoveryError: null } : {}),
      resumeAvailable: false,
    },
  };
}

export function useAutomaticRecoveryForSession(sessionId: string) {
  const context = useTaskLaunchErrorContext();
  const automaticRecovery = matchingAutomaticRecovery(
    context?.automaticRecovery,
    context?.taskId,
    sessionId,
  );
  return { context, automaticRecovery };
}

export function retryAutomaticRecovery(
  recovery: ReturnType<typeof matchingAutomaticRecovery>,
  clearNotice?: () => void,
) {
  const resume = recovery?.resumeSession();
  if (!resume) return undefined;
  return resume.then((success) => {
    if (success) clearNotice?.();
    return success;
  });
}

export function automaticInspectionRetry(
  recovery: ReturnType<typeof matchingAutomaticRecovery>,
  actions: SessionRecoveryActions,
) {
  if (actions.recoveryNoticeKind != null || recovery?.noticeKind !== "inspection_busy") {
    return undefined;
  }
  return () => retryAutomaticRecovery(recovery, actions.clearInspectionContentionNotice);
}

function safeExecutionHostName(value: unknown) {
  if (typeof value !== "string") return undefined;
  const name = value.trim();
  if (!name || name.length > 128) return undefined;
  for (const character of name) {
    const code = character.charCodeAt(0);
    if (code <= 0x1f || code === 0x7f) return undefined;
  }
  return name;
}

function safeExecutionHostNameForSession(
  session:
    | {
        executor_id?: string;
        executor_name?: string;
        executor_snapshot?: Record<string, unknown> | null;
      }
    | undefined,
  executors: Array<{ id: string; name: string }>,
) {
  const directName = safeExecutionHostName(session?.executor_name);
  if (directName) return directName;
  const snapshotName = safeExecutionHostName(session?.executor_snapshot?.executor_name);
  if (snapshotName) return snapshotName;
  const executorName = executors.find((executor) => executor.id === session?.executor_id)?.name;
  return safeExecutionHostName(executorName);
}

export function workspaceRecoveryMatchesModel(
  model: ActiveSessionRecovery,
  projection: SessionRecoveryActions["workspaceRecovery"],
) {
  return Boolean(
    model.stamp &&
    projection?.session_id === model.sessionId &&
    projection.error_stamp === model.stamp,
  );
}

function actionsForRecoveryModel(
  actions: SessionRecoveryActions,
  projectionMatchesModel: boolean,
): SessionRecoveryActions {
  return projectionMatchesModel ? actions : { ...actions, workspaceRecovery: null };
}

/** Actions for the card, plus the automatic notice that only the quota bar shows. */
export function recoveryCardActions(
  actions: SessionRecoveryActions,
  projectionMatchesModel: boolean,
  automaticRecovery: ReturnType<typeof useAutomaticRecoveryForSession>["automaticRecovery"],
) {
  const recoveryActions = {
    ...actionsForRecoveryModel(actions, projectionMatchesModel),
    recoveryNoticeKind: actions.recoveryNoticeKind ?? automaticRecovery?.noticeKind ?? null,
  };
  return {
    recoveryActions,
    quotaActions: {
      ...recoveryActions,
      recoveryNotice: actions.recoveryNotice ?? automaticRecovery?.notice ?? null,
    },
  };
}
