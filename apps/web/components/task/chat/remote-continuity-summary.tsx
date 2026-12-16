"use client";

import {
  IconAlertTriangle,
  IconCircleCheck,
  IconLoader2,
  IconPlugConnected,
} from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { controlSizingClassName } from "@kandev/ui/control-sizing";
import { useTranslation } from "react-i18next";
import type { RecoverySummary, TaskSession } from "@/lib/types/http";
import { normalizeRecoverySummary } from "@/lib/session-recovery-summary";
import {
  recoveryCancellationText,
  recoveryConnectionText,
  recoveryHistoryText,
  recoveryOfflineLimitText,
  recoveryOutputText,
  recoverySummaryDetailsLabel,
  recoveryTurnText,
  recoveryWorkspaceLifetimeText,
} from "@/lib/recovery-display";
import { formatDateTime } from "@/lib/i18n/formats";
import { useSessionRecoveryActions } from "@/hooks/domains/session/use-session-recovery-actions";
import { RecoveryDetailsControl } from "@/components/recovery-details-control";
import { cn } from "@/lib/utils";

const REMOTE_RUNTIMES = new Set(["sprites", "ssh", "remote_docker", "k8s", "plugin_remote"]);

function summaryForSession(session: TaskSession): RecoverySummary | null {
  const raw = session.recovery_summary;
  if (!raw) return null;
  const normalized = normalizeRecoverySummary(raw);
  if (!normalized) return null;
  if (normalized.session_id !== session.id || normalized.task_id !== session.task_id) return null;
  return normalized;
}

function isRemoteSession(session: TaskSession): boolean {
  return Boolean(session.execution_runtime && REMOTE_RUNTIMES.has(session.execution_runtime));
}

function adviceKeyForSummary(summary: RecoverySummary | null): string | null {
  if (!summary) return "task:recoveryChecking";
  if (summary.workspace_lost) return "task:recoveryWorkspaceLostAdvice";
  if (summary.send_blocked || summary.output_recovery === "unavailable") {
    return "task:recoveryOutputUnavailableAdvice";
  }
  if (summary.history_integrity === "incomplete") return "task:recoveryHistoryIncompleteAdvice";
  if (summary.connection === "reconnecting") return "task:recoveryReconnectingAdvice";
  if (summary.connection === "catching_up") return "task:recoveryCatchingUpAdvice";
  if (summary.connection === "disconnected") return "task:recoveryDisconnectedAdvice";
  if (summary.history_integrity === "unverified") return "task:recoveryHistoryUnverifiedAdvice";
  if (summary.output_recovery === "limited") return "task:recoveryOutputLimitedAdvice";
  if (summary.turn_disposition === "paused") return "task:recoveryTurnPausedAdvice";
  return null;
}

function isCompactConnected(summary: RecoverySummary | null): boolean {
  return Boolean(
    summary &&
    summary.connection === "connected" &&
    summary.history_integrity === "verified" &&
    summary.output_recovery === "journaled" &&
    !summary.send_blocked &&
    !summary.workspace_lost,
  );
}

function summaryLastSyncText(
  summary: RecoverySummary | null,
  t: ReturnType<typeof useTranslation>["t"],
) {
  if (!summary?.last_confirmed_sync_at) return t("task:recoveryLastSyncUnknown");
  const parsed = new Date(summary.last_confirmed_sync_at);
  if (Number.isNaN(parsed.getTime())) return t("task:recoveryLastSyncUnknown");
  return t("task:recoveryLastSync", { time: formatDateTime(parsed) });
}

function connectionIsActive(summary: RecoverySummary | null, connection: string): boolean {
  return connection === "reconnecting" || connection === "catching_up" || !summary;
}

function connectionHasWarning(
  summary: RecoverySummary | null,
  connection: string,
  compact: boolean,
): boolean {
  if (compact) return false;
  return Boolean(
    summary?.workspace_lost ||
    summary?.send_blocked ||
    summary?.output_recovery === "unavailable" ||
    summary?.history_integrity === "incomplete" ||
    connection === "disconnected",
  );
}

function connectionVisualState(summary: RecoverySummary | null, compact: boolean) {
  const connection = summary?.connection ?? "unknown";
  const active = connectionIsActive(summary, connection);
  const warning = connectionHasWarning(summary, connection, compact);
  if (active) return { active, warning, Icon: IconLoader2 };
  if (warning) return { active, warning, Icon: IconAlertTriangle };
  if (compact) return { active, warning, Icon: IconCircleCheck };
  return { active, warning, Icon: IconPlugConnected };
}

function SummaryConnectionBadge({
  summary,
  compact,
}: {
  summary: RecoverySummary | null;
  compact: boolean;
}) {
  const { t } = useTranslation();
  const connection = summary?.connection ?? "unknown";
  const label = recoveryConnectionText(connection, t);
  const { active, warning, Icon } = connectionVisualState(summary, compact);
  return (
    <span
      className={cn(
        "inline-flex min-w-0 items-center gap-1.5 text-xs font-medium",
        warning && "text-amber-700 dark:text-amber-500",
        !warning && !compact && "text-muted-foreground",
      )}
    >
      <Icon
        aria-hidden="true"
        className={cn(
          "size-3.5 shrink-0",
          active && "animate-spin",
          compact && "text-emerald-600 dark:text-emerald-400",
        )}
      />
      <span className="min-w-0 break-words [overflow-wrap:anywhere]">{label}</span>
    </span>
  );
}

function RecoveryDetailRows({ summary }: { summary: RecoverySummary | null }) {
  const { t } = useTranslation();
  const rows: Array<{ key: string; label: string; value: string }> = [
    {
      key: "workspace",
      label: t("task:recoveryFieldWorkspace"),
      value: recoveryWorkspaceLifetimeText(summary?.workspace_lifetime, t),
    },
    {
      key: "output",
      label: t("task:recoveryFieldOutput"),
      value: recoveryOutputText(summary?.output_recovery, t),
    },
    {
      key: "history",
      label: t("task:recoveryFieldHistory"),
      value: recoveryHistoryText(summary?.history_integrity, t),
    },
    {
      key: "turn",
      label: t("task:recoveryFieldTurn"),
      value: recoveryTurnText(summary?.turn_disposition, t),
    },
    {
      key: "offline-limit",
      label: t("task:recoveryFieldOfflineLimit"),
      value: recoveryOfflineLimitText(summary?.offline_budget_minutes, t),
    },
    {
      key: "cancellation",
      label: t("task:recoveryFieldCancellation"),
      value: recoveryCancellationText(summary?.offline_cancellation, t),
    },
    {
      key: "connection",
      label: t("task:recoveryFieldConnection"),
      value: recoveryConnectionText(summary?.connection, t),
    },
    {
      key: "last-sync",
      label: t("task:recoveryFieldLastSync"),
      value: summaryLastSyncText(summary, t),
    },
  ];
  return (
    <dl className="grid min-w-0 gap-2 text-xs">
      {rows.map((row) => (
        <div key={row.key} className="grid min-w-0 grid-cols-[minmax(0,7rem)_minmax(0,1fr)] gap-2">
          <dt className="min-w-0 text-muted-foreground">{row.label}</dt>
          <dd
            className="min-w-0 break-words [overflow-wrap:anywhere]"
            data-testid={`remote-continuity-detail-${row.key}`}
          >
            {row.value}
          </dd>
        </div>
      ))}
    </dl>
  );
}

function RecoveryNotices({
  adviceKey,
  sendBlocked,
  showStartFresh,
}: {
  adviceKey: string | null;
  sendBlocked: boolean;
  showStartFresh: boolean;
}) {
  const { t } = useTranslation();
  return (
    <>
      {adviceKey && (
        <p
          role="status"
          className="mt-1 min-w-0 break-words text-muted-foreground [overflow-wrap:anywhere]"
        >
          {t(adviceKey)}
        </p>
      )}
      {sendBlocked && (
        <p
          role="status"
          data-testid="remote-continuity-send-blocked"
          className="mt-1 min-w-0 break-words text-amber-700 dark:text-amber-500 [overflow-wrap:anywhere]"
        >
          {t("task:recoverySendingBlocked")}
        </p>
      )}
      {showStartFresh && (
        <p
          role="status"
          data-testid="remote-continuity-workspace-lost-warning"
          className="mt-1 min-w-0 break-words text-amber-700 dark:text-amber-500 [overflow-wrap:anywhere]"
        >
          {t("task:recoveryUnpushedFilesWarning")}
        </p>
      )}
    </>
  );
}

function RecoveryControls({
  summary,
  sendBlocked,
  showResume,
  showStartFresh,
  busy,
  onRecovery,
}: {
  summary: RecoverySummary | null;
  sendBlocked: boolean;
  showResume: boolean;
  showStartFresh: boolean;
  busy: boolean;
  onRecovery: (action: "resume" | "fresh_start") => void;
}) {
  const { t } = useTranslation();
  return (
    <div className="mt-1.5 flex min-w-0 flex-wrap items-center gap-1.5">
      <RecoveryDetailsControl
        testId="remote-continuity-details"
        panelTestId="remote-continuity-details-panel"
        title={t("task:recoveryDetailsTitle")}
        label={recoverySummaryDetailsLabel(t)}
        secondaryAction={
          sendBlocked
            ? {
                testId: "remote-continuity-storage-details",
                label: t("task:recoveryStorageDetails"),
              }
            : undefined
        }
      >
        <RecoveryDetailRows summary={summary} />
      </RecoveryDetailsControl>
      {showResume && (
        <Button
          type="button"
          variant="outline"
          size="sm"
          data-testid="remote-continuity-resume"
          disabled={busy}
          onClick={() => onRecovery("resume")}
          className={controlSizingClassName("standard", "cursor-pointer")}
        >
          {t("task:resume")}
        </Button>
      )}
      {showStartFresh && (
        <Button
          type="button"
          variant="outline"
          size="sm"
          data-testid="remote-continuity-start-fresh"
          disabled={busy}
          onClick={() => onRecovery("fresh_start")}
          className={controlSizingClassName("standard", "cursor-pointer")}
        >
          {t("task:recoveryStartFresh")}
        </Button>
      )}
    </div>
  );
}

function summarizeRecoveryView(
  session: TaskSession,
  summary: RecoverySummary | null,
  t: ReturnType<typeof useTranslation>["t"],
) {
  const compact = isCompactConnected(summary);
  const safeAction = summary?.safe_action ?? "none";
  return {
    compact,
    adviceKey: compact ? null : adviceKeyForSummary(summary),
    sendBlocked: summary?.send_blocked === true,
    showResume: safeAction === "resume" && session.state !== "COMPLETED",
    showStartFresh: safeAction === "start_fresh" && summary?.workspace_lost === true,
    lastSyncText: summaryLastSyncText(summary, t),
  };
}

function invokeRecoveryAction(
  recoveryActions: ReturnType<typeof useSessionRecoveryActions>,
  action: "resume" | "fresh_start",
) {
  if (recoveryActions.recoveryError) {
    void recoveryActions.handleRetry();
    return;
  }
  void recoveryActions.handleRecover(action);
}

function RemoteContinuitySummaryContent({
  session,
  summary,
}: {
  session: TaskSession;
  summary: RecoverySummary | null;
}) {
  const { t } = useTranslation();
  const recoveryActions = useSessionRecoveryActions({
    taskId: session.task_id,
    sessionId: session.id,
  });
  const view = summarizeRecoveryView(session, summary, t);
  const onRecovery = (action: "resume" | "fresh_start") => {
    invokeRecoveryAction(recoveryActions, action);
  };

  return (
    <div
      data-testid="remote-continuity-summary"
      data-state={summary?.connection ?? "checking"}
      data-compact={view.compact ? "true" : "false"}
      data-history={summary?.history_integrity ?? "unknown"}
      className={cn(
        "my-1 min-w-0 rounded-md border px-2 py-2 text-xs",
        view.compact ? "border-border/60 bg-muted/20" : "border-amber-500/25 bg-amber-500/5",
      )}
    >
      <div className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-0.5">
        <SummaryConnectionBadge summary={summary} compact={view.compact} />
        <span className="min-w-0 break-words text-muted-foreground tabular-nums [overflow-wrap:anywhere]">
          {view.lastSyncText}
        </span>
      </div>
      <RecoveryNotices
        adviceKey={view.adviceKey}
        sendBlocked={view.sendBlocked}
        showStartFresh={view.showStartFresh}
      />
      <RecoveryControls
        summary={summary}
        sendBlocked={view.sendBlocked}
        showResume={view.showResume}
        showStartFresh={view.showStartFresh}
        busy={recoveryActions.busyAction !== null}
        onRecovery={onRecovery}
      />
    </div>
  );
}

export function RemoteContinuitySummary({ session }: { session: TaskSession | null | undefined }) {
  const summary = session ? summaryForSession(session) : null;
  if (!session) return null;
  if (!summary && !isRemoteSession(session)) return null;
  return <RemoteContinuitySummaryContent session={session} summary={summary} />;
}
