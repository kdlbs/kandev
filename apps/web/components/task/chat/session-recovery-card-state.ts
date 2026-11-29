import { useAppStore } from "@/components/state-provider";
import type { SessionRecoveryActions } from "@/hooks/domains/session/use-session-recovery-actions";
import { matchingAutomaticRecovery } from "@/lib/session-recovery-presentation";
import { normalizeRecoverySummary } from "@/lib/session-recovery-summary";
import { formatEnvironmentLabel } from "@/lib/environment-label";
import { useTaskLaunchErrorContext } from "../task-launch-error-context";
import { useSessionProfileExists } from "./session-stopped-banner";

export function useRecoveryCardEnvironment(sessionId: string) {
  const profileExists = useSessionProfileExists(sessionId);
  const executorName = useAppStore((state) =>
    safeExecutionHostName(state.taskSessions.items[sessionId]?.executor_name),
  );
  const executorProfileName = useAppStore(
    (state) => state.taskSessions.items[sessionId]?.executor_profile_name,
  );
  return {
    profileExists,
    environmentLabel: formatEnvironmentLabel(executorName, executorProfileName),
  };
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

function safeExecutionHostName(value: string | null | undefined) {
  const name = value?.trim() ?? "";
  if (!name || name.length > 128 || /[\u0000-\u001f\u007f]/u.test(name)) return undefined;
  return name;
}
