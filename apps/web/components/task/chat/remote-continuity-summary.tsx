"use client";

import type { ReactNode } from "react";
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
import { isCompactConnectedSummary, summaryForSession } from "@/lib/session-recovery-summary";
import { recoveryConnectionText } from "@/lib/recovery-display";
import { useSessionRecoveryActions } from "@/hooks/domains/session/use-session-recovery-actions";
import { useSessionMemoryPressureNotice } from "@/hooks/domains/session/session-git-pressure";
import { useRecoveryProgressClock } from "@/hooks/domains/session/use-recovery-progress-clock";
import {
  RecoveryDetails,
  StartFreshConfirmation,
  summaryLastSyncText,
} from "./remote-continuity-details";
import { cn } from "@/lib/utils";
import { isRemoteExecutionRuntime } from "@/lib/remote-runtime";
import { summarizeRecoveryView as summarizeRemoteRecoveryView } from "./remote-continuity-view";
import { useTaskCloudAvailability } from "@/components/task/task-cloud-availability";

function isRemoteSession(session: TaskSession): boolean {
  return isRemoteExecutionRuntime(session.execution_runtime);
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

function recoveryNoticeIcon(
  summary: RecoverySummary | null,
  warning: boolean,
  showSpinner: boolean,
) {
  if (warning && !showSpinner) return IconAlertTriangle;
  return connectionVisualState(summary, false).Icon;
}

function recoveryNoticeClassName(hasAdvice: boolean, warning: boolean): string {
  if (!hasAdvice) return "sr-only";
  const tone = warning ? "text-amber-700 dark:text-amber-500" : "text-muted-foreground";
  return `flex min-w-0 flex-1 items-start gap-1.5 break-words [overflow-wrap:anywhere] ${tone}`;
}

function RecoveryNotice({
  adviceKey,
  nextStepKey,
  warning,
  summary,
  resuming,
  showSpinner,
}: {
  adviceKey: string | null;
  nextStepKey: string | null;
  warning: boolean;
  summary: RecoverySummary | null;
  resuming: boolean;
  showSpinner: boolean;
}) {
  const { t } = useTranslation();
  const hasAdvice = adviceKey !== null;
  if (!hasAdvice && !resuming) return null;
  const review = adviceKey === "task:recoveryReasonMissingSubmission";
  const Icon = recoveryNoticeIcon(summary, warning, showSpinner);
  return (
    <p
      role="status"
      aria-live="polite"
      aria-atomic="true"
      data-testid={hasAdvice ? "remote-continuity-warning" : "remote-continuity-busy-status"}
      className={cn(recoveryNoticeClassName(hasAdvice, warning && !review), review && "basis-60")}
    >
      {hasAdvice && (
        <Icon
          aria-hidden="true"
          className={cn(
            "mt-0.5 size-3.5 shrink-0",
            showSpinner && "animate-spin",
            review && "text-amber-600 dark:text-amber-500",
          )}
        />
      )}
      {hasAdvice && (
        <span className="min-w-0">
          {review ? (
            <>
              <strong className="block font-medium text-foreground">{t(adviceKey)}</strong>
              {t("task:recoveryReviewPrompt")}
            </>
          ) : (
            <>
              {t(adviceKey)}
              {nextStepKey && ` ${t(nextStepKey)}`}
            </>
          )}
        </span>
      )}
      {resuming && <span className={hasAdvice ? "sr-only" : undefined}>{t("task:resuming")}</span>}
    </p>
  );
}

function RecoveryControls({
  summary,
  taskId,
  sessionId,
  ownerKey,
  pressure,
  showResume,
  showStartFresh,
  showCheckAgain,
  busy,
  resuming,
  checkingAgain,
  onRecovery,
  sessionName,
  detailsTriggerText,
}: {
  summary: RecoverySummary | null;
  taskId: string;
  sessionId: string;
  ownerKey: string;
  pressure: ReturnType<typeof useSessionMemoryPressureNotice>;
  showResume: boolean;
  showStartFresh: boolean;
  showCheckAgain: boolean;
  busy: boolean;
  resuming: boolean;
  checkingAgain: boolean;
  onRecovery: (action: "resume" | "fresh_start" | "retry_connection") => void;
  sessionName?: string;
  detailsTriggerText?: ReactNode;
}) {
  const { t } = useTranslation();
  return (
    <div
      className={cn(
        "flex min-w-0 flex-wrap items-center gap-1.5",
        summary?.reason === "missing_submission" && "md:flex-row-reverse",
      )}
    >
      <RecoveryDetails
        summary={summary}
        pressure={pressure}
        sessionName={sessionName}
        detailsTriggerText={detailsTriggerText}
      />
      {showCheckAgain && (
        <Button
          type="button"
          variant="outline"
          size="sm"
          data-testid="remote-continuity-check-again"
          aria-busy={checkingAgain}
          disabled={busy}
          onClick={() => onRecovery("retry_connection")}
          className={controlSizingClassName("standard", "cursor-pointer")}
        >
          {checkingAgain ? t("task:recoveryCheckingAgain") : t("task:recoveryCheckAgain")}
        </Button>
      )}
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
      <StartFreshConfirmation
        summary={summary}
        taskId={taskId}
        sessionId={sessionId}
        ownerKey={ownerKey}
        showStartFresh={showStartFresh}
        busy={busy}
        onRecovery={onRecovery}
      />
    </div>
  );
}

function summarizeRecoveryView(
  session: TaskSession,
  summary: RecoverySummary | null,
  t: ReturnType<typeof useTranslation>["t"],
  taskCloudAvailable: boolean,
  timing: { now?: number; progressStartedAt?: number | null } = {},
) {
  const view = summarizeRemoteRecoveryView(session, summary, taskCloudAvailable, timing);
  return {
    ...view,
    lastSyncText: summaryLastSyncText(summary, t),
  };
}

function recoveryStateKeyForSummary(summary: RecoverySummary | null) {
  if (!summary) return null;
  return JSON.stringify({
    generation: summary.generation,
    recoveryComplete: isCompactConnectedSummary(summary),
  });
}

function dispatchCurrentRecoveryAction(
  recoveryActions: ReturnType<typeof useSessionRecoveryActions>,
  action: "resume" | "fresh_start" | "retry_connection",
  view: ReturnType<typeof summarizeRecoveryView>,
) {
  if (
    (action === "resume" && view.showResume) ||
    (action === "fresh_start" && view.showStartFresh) ||
    (action === "retry_connection" && view.showCheckAgain)
  ) {
    void recoveryActions.handleRecover(action);
  }
}

function RecoveryStatusContent({
  view,
  summary,
  resuming,
}: {
  view: ReturnType<typeof summarizeRecoveryView>;
  summary: RecoverySummary | null;
  resuming: boolean;
}) {
  if (view.connectedFallback) return null;
  if (resuming && view.adviceKey === "task:recoveryStoppedAdvice" && !view.warning) {
    return (
      <RecoveryNotice
        adviceKey={null}
        nextStepKey={null}
        warning={false}
        summary={summary}
        resuming
        showSpinner={false}
      />
    );
  }
  if (view.adviceKey) {
    return (
      <RecoveryNotice
        adviceKey={view.adviceKey}
        nextStepKey={view.nextStepKey}
        warning={view.warning}
        summary={summary}
        resuming={resuming}
        showSpinner={view.showSpinner}
      />
    );
  }
  if (resuming) {
    return (
      <RecoveryNotice
        adviceKey={null}
        nextStepKey={null}
        warning={false}
        summary={summary}
        resuming
        showSpinner={false}
      />
    );
  }
  return (
    <>
      <SummaryConnectionBadge summary={summary} compact={view.compact} />
      <span className="min-w-0 break-words tabular-nums [overflow-wrap:anywhere]">
        {view.lastSyncText}
      </span>
    </>
  );
}

function RecoveryErrorNotice({ error }: { error: Error | null }) {
  const { t } = useTranslation();
  if (!error) return null;
  return (
    <p
      role="alert"
      data-testid="remote-continuity-recovery-error"
      className="basis-full min-w-0 break-words text-destructive [overflow-wrap:anywhere]"
    >
      {t("task:sessionRecoveryFailedDetail")}
    </p>
  );
}

function recoverySummaryClassName(view: ReturnType<typeof summarizeRecoveryView>): string {
  if (view.compact) return "my-1 min-w-0 text-xs text-muted-foreground";
  if (view.adviceKey === "task:recoveryReasonMissingSubmission")
    return "my-1 min-w-0 rounded-md border bg-muted/40 px-3 py-2 text-xs";
  if (view.warning) {
    return "my-1 min-w-0 text-xs rounded-md border border-amber-500/25 bg-amber-500/5 px-2 py-1.5";
  }
  return "my-1 min-w-0 text-xs py-0.5";
}

function recoverySummaryData(
  summary: RecoverySummary | null,
  view: ReturnType<typeof summarizeRecoveryView>,
) {
  return {
    "data-state": summary?.connection ?? "checking",
    "data-compact": view.compact ? "true" : "false",
    "data-history": summary?.history_integrity ?? "unknown",
    "data-progress": view.phase,
    "data-stage": view.stage ?? "",
    "data-reason": view.reason ?? "",
    "data-send-blocked": view.sendBlocked ? "true" : "false",
  };
}

function recoveryBusyFlags(actions: ReturnType<typeof useSessionRecoveryActions>) {
  return {
    busy: actions.busyAction !== null,
    resuming: actions.busyAction === "resume",
    checkingAgain: actions.busyAction === "retry_connection",
  };
}

function RemoteContinuitySummaryContent({
  session,
  summary,
}: {
  session: TaskSession;
  summary: RecoverySummary | null;
}) {
  const { t } = useTranslation();
  const taskCloudAvailable = useTaskCloudAvailability();
  const recoveryStateKey = recoveryStateKeyForSummary(summary);
  const recoveryActions = useSessionRecoveryActions({
    taskId: session.task_id,
    sessionId: session.id,
    recoveryStateKey,
  });
  const pressure = useSessionMemoryPressureNotice(session.id);
  const { now, anchorMs } = useRecoveryProgressClock(session, summary);
  const view = summarizeRecoveryView(session, summary, t, taskCloudAvailable, {
    now,
    progressStartedAt: anchorMs,
  });
  const busyFlags = recoveryBusyFlags(recoveryActions);
  const sessionName = session.name?.trim() || t("task:sessionFallbackLabel");
  if (!view.shouldRender) return null;
  if (
    taskCloudAvailable &&
    !view.warning &&
    !recoveryActions.recoveryError &&
    (view.phase === "progress" || view.phase === "slow")
  ) {
    return (
      <span role="status" className="sr-only">
        {view.adviceKey && t(view.adviceKey)}
      </span>
    );
  }
  const onRecovery = (action: "resume" | "fresh_start" | "retry_connection") =>
    dispatchCurrentRecoveryAction(recoveryActions, action, view);
  const detailsTriggerText = view.connectedFallback ? (
    <SummaryConnectionBadge summary={summary} compact />
  ) : undefined;
  return (
    <div
      data-testid="remote-continuity-summary"
      {...recoverySummaryData(summary, view)}
      className={recoverySummaryClassName(view)}
    >
      <div className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1">
        <RecoveryStatusContent view={view} summary={summary} resuming={busyFlags.resuming} />
        <RecoveryErrorNotice error={recoveryActions.recoveryError} />
        <RecoveryControls
          summary={summary}
          taskId={session.task_id}
          sessionId={session.id}
          ownerKey={JSON.stringify([session.task_id, session.id, summary?.generation ?? null])}
          pressure={pressure}
          showResume={view.showResume}
          showStartFresh={view.showStartFresh}
          showCheckAgain={view.showCheckAgain}
          busy={busyFlags.busy}
          resuming={busyFlags.resuming}
          checkingAgain={busyFlags.checkingAgain}
          onRecovery={onRecovery}
          sessionName={sessionName}
          detailsTriggerText={detailsTriggerText}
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
