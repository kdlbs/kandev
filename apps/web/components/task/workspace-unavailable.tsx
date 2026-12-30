"use client";

import { useEffect, useState, type ReactNode } from "react";
import { useTaskLaunchErrorContext } from "./task-launch-error-context";
import { controlSizingClassName } from "@kandev/ui/control-sizing";
import { SessionErrorDetails } from "./session-error-details";

import { IconAlertCircle, IconRefresh } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { useTranslation } from "react-i18next";
import type { WorkspaceRestorationAttempt } from "@/lib/state/slices/session-runtime/workspace-restoration";
import { sanitizeWorkspaceRestorationDetails } from "@/lib/state/slices/session-runtime/workspace-restoration";

export type WorkspaceContentKind = "files" | "changes" | "terminal";

const PANEL_SENTENCE_KEYS: Record<WorkspaceContentKind, string> = {
  files: "chat:recoveryPanelFiles",
  changes: "chat:recoveryPanelChanges",
  terminal: "chat:recoveryPanelTerminal",
};

type WorkspaceUnavailableProps = {
  error?: string | null;
  failedSessionId?: string | null;
  restoration?: WorkspaceRestorationAttempt | null;
  onRetry?: () => void;
  retryDisabled?: boolean;
  compact?: boolean;
  contentKind?: WorkspaceContentKind;
};

function getWorkspaceRestoreMessage(
  isRestoring: boolean,
  hasRestoreError: boolean,
  t: ReturnType<typeof useTranslation>["t"],
) {
  if (isRestoring) return t("task:workspaceRestorePending");
  if (hasRestoreError) return t("task:workspaceRestoreFailed");
  return t("task:thisSessionDidNotFinishSetting");
}

function getWorkspaceRestoreDetail(
  restoration: WorkspaceRestorationAttempt | null | undefined,
  error: string | null | undefined,
) {
  if (restoration?.details) return restoration.details;
  if (error) return sanitizeWorkspaceRestorationDetails(error);
  return null;
}

function useWorkspaceRecoveryOwner(restoration: WorkspaceRestorationAttempt | null | undefined) {
  const context = useTaskLaunchErrorContext();
  const failure = context?.automaticRecovery?.recoveryFailure;
  const ownerId =
    restoration?.attemptId &&
    restoration.taskId === context?.taskId &&
    failure?.outcome === "recovery_failed" &&
    failure.workspaceAttemptId === restoration.attemptId
      ? `session-recovery-owner-${restoration.attemptId}`
      : null;
  const [visibleOwner, setVisibleOwner] = useState<string | null>(null);
  useEffect(() => {
    const owner = ownerId ? document.getElementById(ownerId) : null;
    setVisibleOwner(owner && (!owner.checkVisibility || owner.checkVisibility()) ? ownerId : null);
  }, [ownerId, context]);
  return ownerId && visibleOwner === ownerId ? ownerId : null;
}

export function WorkspaceUnavailable({
  error,
  failedSessionId,
  restoration,
  onRetry,
  retryDisabled = false,
  compact = false,
  contentKind = "files",
}: WorkspaceUnavailableProps) {
  const ownerId = useUnavailableOwner(failedSessionId, restoration);
  const hasOwner = Boolean(ownerId);
  const isRestoring = restoration?.status === "pending";
  if (hasOwner && !isRestoring) {
    return <OwnedPanelSentence compact={compact} contentKind={contentKind} />;
  }
  const detail = getWorkspaceRestoreDetail(restoration, error);
  return (
    <WorkspaceUnavailableAlert
      compact={compact}
      isRestoring={isRestoring}
      hasRestoreError={restoration?.status === "error"}
      hasOwner={hasOwner}
      restoration={restoration}
      onRetry={onRetry}
      retryDisabled={retryDisabled}
      detail={detail}
    />
  );
}

/** The panel sentence while a visible notice owns the failed session, else the children. */
export function OwnedPanelFallback({
  failedSessionId,
  contentKind,
  children,
}: {
  failedSessionId: string | null;
  contentKind: WorkspaceContentKind;
  children: ReactNode;
}) {
  const ownerId = useUnavailableOwner(failedSessionId, null);
  if (!ownerId) return children;
  return <OwnedPanelSentence compact={false} contentKind={contentKind} />;
}

function OwnedPanelSentence({
  compact,
  contentKind,
}: {
  compact: boolean;
  contentKind: WorkspaceContentKind;
}) {
  const { t } = useTranslation();
  return (
    <div
      data-testid="workspace-unavailable"
      role="status"
      className={`${compact ? "w-full py-4" : "h-full w-full pt-12"} min-w-0 px-4 text-center`}
    >
      <p className="break-words text-xs text-muted-foreground">
        {t(PANEL_SENTENCE_KEYS[contentKind])}
      </p>
    </div>
  );
}

function WorkspaceUnavailableAlert({
  compact,
  isRestoring,
  hasRestoreError,
  hasOwner,
  restoration,
  onRetry,
  retryDisabled,
  detail,
}: {
  compact: boolean;
  isRestoring: boolean;
  hasRestoreError: boolean;
  hasOwner: boolean;
  restoration: WorkspaceRestorationAttempt | null | undefined;
  onRetry?: () => void;
  retryDisabled: boolean;
  detail: string | null;
}) {
  const { t } = useTranslation();
  return (
    <div
      data-testid="workspace-unavailable"
      role="status"
      aria-label={t("task:workspaceUnavailable")}
      aria-busy={isRestoring || undefined}
      className={`${compact ? "w-full" : "h-full w-full"} min-w-0 p-4`}
    >
      <div className="flex min-w-0 items-start gap-2">
        <IconAlertCircle
          className="mt-0.5 h-4 w-4 flex-shrink-0 text-muted-foreground"
          aria-hidden="true"
        />
        <div className="min-w-0 flex-1">
          <div className="text-sm font-medium text-foreground">
            {t("task:workspaceUnavailable")}
          </div>
          <p className="mt-1 text-xs leading-relaxed text-muted-foreground">
            {getWorkspaceRestoreMessage(isRestoring, hasRestoreError, t)}
          </p>
          {!hasOwner && restoration && onRetry && (
            <Button
              type="button"
              variant="outline"
              size="sm"
              className={controlSizingClassName("standard", "mt-3 cursor-pointer gap-1.5")}
              disabled={retryDisabled}
              onClick={onRetry}
              data-testid="workspace-retry"
            >
              <IconRefresh className={isRestoring ? "h-3.5 w-3.5 animate-spin" : "h-3.5 w-3.5"} />
              {t("task:retry")}
            </Button>
          )}
          {!hasOwner && detail && <SessionErrorDetails>{detail}</SessionErrorDetails>}
        </div>
      </div>
    </div>
  );
}

function useUnavailableOwner(
  failedSessionId: string | null | undefined,
  restoration: WorkspaceRestorationAttempt | null | undefined,
) {
  const context = useTaskLaunchErrorContext();
  const candidate = context?.statusSummary?.active_error;
  const dependentSession = !restoration ? failedSessionId : null;
  const correlatedRestore = correlatedRestorationSession(context, restoration);
  const candidateSession = dependentSession ?? correlatedRestore;
  const durableSessionOwner =
    candidateSession &&
    candidate?.scope === "session" &&
    candidate.session_id === candidateSession &&
    candidate.stamp
      ? candidateSession
      : null;
  const sessionOwner =
    candidateSession && context?.automaticRecoveryOwnerSessionId === candidateSession
      ? candidateSession
      : durableSessionOwner;
  const restoreOwnerId = useWorkspaceRecoveryOwner(restoration);
  return sessionOwner ? `session-recovery-${sessionOwner}` : restoreOwnerId;
}

function correlatedRestorationSession(
  context: ReturnType<typeof useTaskLaunchErrorContext>,
  restoration: WorkspaceRestorationAttempt | null | undefined,
) {
  const failure = context?.automaticRecovery?.recoveryFailure;
  const correlatedRestore =
    restoration?.attemptId &&
    restoration.taskId === context?.taskId &&
    failure?.outcome === "recovery_failed" &&
    failure.workspaceAttemptId === restoration.attemptId
      ? restoration.sessionId
      : null;
  return correlatedRestore;
}
