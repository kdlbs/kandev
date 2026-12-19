"use client";

import { useState, type ReactNode } from "react";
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
  recoveryConnectionText,
  recoveryHistoryText,
  recoveryOutputText,
  recoverySummaryDetailsLabel,
  recoveryTurnText,
  recoveryWorkspaceLifetimeText,
} from "@/lib/recovery-display";
import { formatDateTime } from "@/lib/i18n/formats";
import { useSessionRecoveryActions } from "@/hooks/domains/session/use-session-recovery-actions";
import { useAppStore } from "@/components/state-provider";
import { getSessionMemoryPressureNotice } from "@/hooks/domains/session/session-git-pressure";
import { RecoveryDetailsControl } from "@/components/recovery-details-control";
import { MobileActionConfirmation } from "@/components/confirmation/mobile-action-confirmation";
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@kandev/ui/alert-dialog";
import { cn } from "@/lib/utils";
import { isRemoteExecutionRuntime } from "@/lib/remote-runtime";

function summaryForSession(session: TaskSession): RecoverySummary | null {
  const raw = session.recovery_summary;
  if (!raw) return null;
  const normalized = normalizeRecoverySummary(raw);
  if (!normalized) return null;
  if (normalized.session_id !== session.id || normalized.task_id !== session.task_id) return null;
  return normalized;
}

function isRemoteSession(session: TaskSession): boolean {
  return isRemoteExecutionRuntime(session.execution_runtime);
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
    summary?.output_recovery === "limited" ||
    summary?.history_integrity === "incomplete" ||
    summary?.history_integrity === "unverified" ||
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

function RecoveryDetailRows({
  summary,
  pressure,
}: {
  summary: RecoverySummary | null;
  pressure: ReturnType<typeof getSessionMemoryPressureNotice>;
}) {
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
      key: "connection",
      label: t("task:recoveryFieldConnection"),
      value: recoveryConnectionText(summary?.connection, t),
    },
    {
      key: "memory-pressure",
      label: t("task:sessionMemoryPressureDetails"),
      value: pressure
        ? t(
            pressure.state === "active"
              ? "task:sessionMemoryPressureActiveDetails"
              : "task:sessionMemoryPressureStaleDetails",
            { time: formatDateTime(pressure.observedAt) },
          )
        : t("task:sessionMemoryPressureUnavailable"),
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

function RecoveryNotice({
  adviceKey,
  warning,
  summary,
  resuming,
}: {
  adviceKey: string | null;
  warning: boolean;
  summary: RecoverySummary | null;
  resuming: boolean;
}) {
  const { t } = useTranslation();
  const hasAdvice = adviceKey !== null;
  if (!hasAdvice && !resuming) return null;
  const connection = summary?.connection ?? "unknown";
  const active = connectionIsActive(summary, connection);
  const { Icon } = connectionVisualState(summary, false);
  return (
    <p
      role="status"
      data-testid={hasAdvice ? "remote-continuity-warning" : "remote-continuity-busy-status"}
      className={cn(
        hasAdvice && "flex min-w-0 flex-1 items-start gap-1.5 break-words [overflow-wrap:anywhere]",
        hasAdvice && warning ? "text-amber-700 dark:text-amber-500" : "text-muted-foreground",
        !hasAdvice && "sr-only",
      )}
    >
      {hasAdvice && (
        <Icon
          aria-hidden="true"
          className={cn("mt-0.5 size-3.5 shrink-0", active && "animate-spin")}
        />
      )}
      {hasAdvice && <span className="min-w-0">{t(adviceKey)}</span>}
      {resuming && <span className={hasAdvice ? "sr-only" : undefined}>{t("task:resuming")}</span>}
    </p>
  );
}

function RecoveryControls({
  summary,
  pressure,
  showResume,
  showStartFresh,
  busy,
  resuming,
  onRecovery,
}: {
  summary: RecoverySummary | null;
  pressure: ReturnType<typeof getSessionMemoryPressureNotice>;
  showResume: boolean;
  showStartFresh: boolean;
  busy: boolean;
  resuming: boolean;
  onRecovery: (action: "resume" | "fresh_start") => void;
}) {
  const { t } = useTranslation();
  const [confirmFreshOpen, setConfirmFreshOpen] = useState(false);
  const confirmDescription: ReactNode = <p>{t("task:recoveryConfirmStartFreshBody")}</p>;
  return (
    <div className="flex min-w-0 flex-wrap items-center gap-1.5">
      <RecoveryDetailsControl
        testId="remote-continuity-details"
        panelTestId="remote-continuity-details-panel"
        title={t("task:recoveryDetailsTitle")}
        label={recoverySummaryDetailsLabel(t)}
      >
        <RecoveryDetailRows summary={summary} pressure={pressure} />
      </RecoveryDetailsControl>
      {showResume && (
        <Button
          type="button"
          variant="outline"
          size="sm"
          data-testid="remote-continuity-resume"
          aria-label={t("task:resume")}
          aria-busy={resuming}
          disabled={busy}
          onClick={() => onRecovery("resume")}
          className={controlSizingClassName("standard", "cursor-pointer")}
        >
          {resuming ? t("task:resuming") : t("task:resume")}
        </Button>
      )}
      {showStartFresh && (
        <Button
          type="button"
          variant="outline"
          size="sm"
          data-testid="remote-continuity-start-fresh"
          disabled={busy}
          onClick={() => setConfirmFreshOpen(true)}
          className={controlSizingClassName("standard", "cursor-pointer")}
        >
          {t("task:recoveryStartFresh")}
        </Button>
      )}
      <MobileActionConfirmation
        open={confirmFreshOpen}
        targetKey="remote-workspace-lost"
        onOpenChange={setConfirmFreshOpen}
        onConfirm={() => onRecovery("fresh_start")}
        title={t("task:recoveryConfirmStartFreshTitle")}
        description={confirmDescription}
        cancelLabel={t("common:cancel")}
        confirmLabel={t("task:recoveryStartFresh")}
        confirmTestId="remote-continuity-confirm-start-fresh"
        testId="remote-continuity-start-fresh-confirmation"
        disabled={busy}
        completionPolicy="close-before-dispatch"
        fallback={
          <AlertDialog open={confirmFreshOpen} onOpenChange={setConfirmFreshOpen}>
            <AlertDialogContent data-testid="remote-continuity-start-fresh-confirmation">
              <AlertDialogHeader>
                <AlertDialogTitle>{t("task:recoveryConfirmStartFreshTitle")}</AlertDialogTitle>
                <AlertDialogDescription asChild>{confirmDescription}</AlertDialogDescription>
              </AlertDialogHeader>
              <AlertDialogFooter>
                <AlertDialogCancel disabled={busy} className="cursor-pointer">
                  {t("common:cancel")}
                </AlertDialogCancel>
                <AlertDialogAction
                  disabled={busy}
                  data-testid="remote-continuity-confirm-start-fresh"
                  className="cursor-pointer"
                  onClick={() => onRecovery("fresh_start")}
                >
                  {t("task:recoveryStartFresh")}
                </AlertDialogAction>
              </AlertDialogFooter>
            </AlertDialogContent>
          </AlertDialog>
        }
      />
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
  const connection = summary?.connection ?? "unknown";
  return {
    compact,
    adviceKey: compact ? null : adviceKeyForSummary(summary),
    warning: connectionHasWarning(summary, connection, compact),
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
  const metrics = useAppStore((state) => state.system.metrics);
  const connected = useAppStore((state) => state.connection.status === "connected");
  const pressure = getSessionMemoryPressureNotice(metrics, session.id, connected, Date.now());
  const view = summarizeRecoveryView(session, summary, t);
  const onRecovery = (action: "resume" | "fresh_start") => {
    invokeRecoveryAction(recoveryActions, action);
  };
  const hasNotice = view.adviceKey !== null;
  const resuming = recoveryActions.busyAction === "resume";
  let statusContent: ReactNode;
  if (hasNotice) {
    statusContent = (
      <RecoveryNotice
        adviceKey={view.adviceKey}
        warning={view.warning}
        summary={summary}
        resuming={resuming}
      />
    );
  } else if (resuming) {
    statusContent = (
      <RecoveryNotice adviceKey={null} warning={false} summary={summary} resuming={resuming} />
    );
  } else {
    statusContent = (
      <>
        <SummaryConnectionBadge summary={summary} compact={view.compact} />
        <span className="min-w-0 break-words tabular-nums [overflow-wrap:anywhere]">
          {view.lastSyncText}
        </span>
      </>
    );
  }

  return (
    <div
      data-testid="remote-continuity-summary"
      data-state={summary?.connection ?? "checking"}
      data-compact={view.compact ? "true" : "false"}
      data-history={summary?.history_integrity ?? "unknown"}
      className={cn(
        "my-1 min-w-0 text-xs",
        view.compact && "text-muted-foreground",
        !view.compact &&
          view.warning &&
          "rounded-md border border-amber-500/25 bg-amber-500/5 px-2 py-1.5",
        !view.compact && !view.warning && "py-0.5",
      )}
    >
      <div className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1">
        {statusContent}
        <RecoveryControls
          summary={summary}
          pressure={pressure}
          showResume={view.showResume}
          showStartFresh={view.showStartFresh}
          busy={recoveryActions.busyAction !== null}
          resuming={recoveryActions.busyAction === "resume"}
          onRecovery={onRecovery}
        />
      </div>
    </div>
  );
}

export function RemoteContinuitySummary({ session }: { session: TaskSession | null | undefined }) {
  const summary = session ? summaryForSession(session) : null;
  if (!session) return null;
  if (!summary && !isRemoteSession(session)) return null;
  return <RemoteContinuitySummaryContent session={session} summary={summary} />;
}
