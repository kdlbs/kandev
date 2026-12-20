"use client";

import type { ReactNode } from "react";
import { Button } from "@kandev/ui/button";
import { controlSizingClassName } from "@kandev/ui/control-sizing";
import { useTranslation } from "react-i18next";
import type { RecoverySummary, TaskSession } from "@/lib/types/http";
import { normalizeRecoverySummary } from "@/lib/session-recovery-summary";
import { recoverySummaryDetailsLabel } from "@/lib/recovery-display";
import { useSessionRecoveryActions } from "@/hooks/domains/session/use-session-recovery-actions";
import { RecoveryDetailsControl } from "@/components/recovery-details-control";
import { cn } from "@/lib/utils";
import { summarizeRecoveryView } from "./remote-continuity-view";
import { useTaskCloudAvailability } from "@/components/task/task-cloud-availability";
import {
  RecoveryDetailRows,
  recoveryConnectionVisualState,
  recoverySummaryLastSyncText,
  SummaryConnectionBadge,
} from "@/components/task/remote-continuity-facts";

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

function RecoveryNotice({
  adviceKey,
  warning,
  summary,
}: {
  adviceKey: string | null;
  warning: boolean;
  summary: RecoverySummary | null;
}) {
  const { t } = useTranslation();
  if (!adviceKey) return null;
  const { active, Icon } = recoveryConnectionVisualState(summary, false, warning);
  return (
    <p
      role="status"
      data-testid="remote-continuity-warning"
      className={cn(
        "flex min-w-0 basis-full grow-0 shrink-0 items-start gap-1.5 break-words [overflow-wrap:anywhere] md:flex-1 md:basis-auto",
        warning ? "text-amber-700 dark:text-amber-500" : "text-muted-foreground",
      )}
    >
      <Icon
        aria-hidden="true"
        className={cn("mt-0.5 size-3.5 shrink-0", active && "animate-spin")}
      />
      <span className="min-w-0">{t(adviceKey)}</span>
    </p>
  );
}

function RecoveryControls({
  summary,
  showResume,
  showStartFresh,
  busy,
  onRecovery,
  detailsTriggerText,
}: {
  summary: RecoverySummary | null;
  showResume: boolean;
  showStartFresh: boolean;
  busy: boolean;
  onRecovery: (action: "resume" | "fresh_start") => void;
  detailsTriggerText?: ReactNode;
}) {
  const { t } = useTranslation();
  return (
    <div className="flex min-w-0 flex-wrap items-center gap-1.5">
      <RecoveryDetailsControl
        testId="remote-continuity-details"
        panelTestId="remote-continuity-details-panel"
        title={t("task:recoveryDetailsTitle")}
        label={recoverySummaryDetailsLabel(t)}
        triggerText={detailsTriggerText}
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

function RecoverySummaryRows({
  summary,
  view,
  busy,
  onRecovery,
}: {
  summary: RecoverySummary | null;
  view: ReturnType<typeof summarizeRecoveryView>;
  busy: boolean;
  onRecovery: (action: "resume" | "fresh_start") => void;
}) {
  const { t } = useTranslation();
  if (view.connectedFallback) {
    return (
      <RecoveryControls
        summary={summary}
        showResume={false}
        showStartFresh={false}
        busy={busy}
        onRecovery={onRecovery}
        detailsTriggerText={<SummaryConnectionBadge summary={summary} compact />}
      />
    );
  }
  if (view.adviceKey) {
    return (
      <>
        <RecoveryNotice adviceKey={view.adviceKey} warning={view.warning} summary={summary} />
        <RecoveryControls
          summary={summary}
          showResume={view.showResume}
          showStartFresh={view.showStartFresh}
          busy={busy}
          onRecovery={onRecovery}
        />
      </>
    );
  }
  return (
    <>
      <SummaryConnectionBadge summary={summary} compact={view.compact} />
      <span className="min-w-0 break-words tabular-nums [overflow-wrap:anywhere]">
        {recoverySummaryLastSyncText(summary, t)}
      </span>
      <RecoveryControls
        summary={summary}
        showResume={view.showResume}
        showStartFresh={view.showStartFresh}
        busy={busy}
        onRecovery={onRecovery}
      />
    </>
  );
}

function RemoteContinuitySummaryContent({
  session,
  summary,
}: {
  session: TaskSession;
  summary: RecoverySummary | null;
}) {
  const taskCloudAvailable = useTaskCloudAvailability();
  const recoveryActions = useSessionRecoveryActions({
    taskId: session.task_id,
    sessionId: session.id,
  });
  const view = summarizeRecoveryView(session, summary, taskCloudAvailable);
  const onRecovery = (action: "resume" | "fresh_start") => {
    invokeRecoveryAction(recoveryActions, action);
  };
  if (!view.shouldRender) return null;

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
        <RecoverySummaryRows
          summary={summary}
          view={view}
          busy={recoveryActions.busyAction !== null}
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
