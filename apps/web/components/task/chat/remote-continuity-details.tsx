"use client";

import { useEffect, useRef, useState, type ReactNode } from "react";
import { Button } from "@kandev/ui/button";
import { controlSizingClassName } from "@kandev/ui/control-sizing";
import { useTranslation } from "react-i18next";
import type { RecoverySummary } from "@/lib/types/http";
import {
  recoveryConnectionText,
  recoveryHistoryText,
  recoveryOutputText,
  recoveryReasonNextStepKey,
  recoveryReasonText,
  recoveryStageText,
  recoveryTurnText,
  recoveryWorkspaceLifetimeText,
} from "@/lib/recovery-display";
import { formatDateTime } from "@/lib/i18n/formats";
import type { useSessionMemoryPressureNotice } from "@/hooks/domains/session/session-git-pressure";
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

export function summaryLastSyncText(
  summary: RecoverySummary | null,
  t: ReturnType<typeof useTranslation>["t"],
) {
  if (!summary?.last_confirmed_sync_at) return t("task:recoveryLastSyncUnknown");
  const parsed = new Date(summary.last_confirmed_sync_at);
  if (Number.isNaN(parsed.getTime())) return t("task:recoveryLastSyncUnknown");
  return t("task:recoveryLastSync", { time: formatDateTime(parsed) });
}

type DetailRow = { key: string; label: string; value: string };

function makeDetailRow(key: string, label: string, value: string): DetailRow {
  return { key, label, value };
}

function progressDetailRows(
  summary: RecoverySummary | null,
  t: ReturnType<typeof useTranslation>["t"],
): DetailRow[] {
  if (!summary?.stage && !summary?.reason) return [];
  const rows = [
    makeDetailRow(
      "stage",
      t("task:recoveryFieldStage"),
      summary.reason ? recoveryReasonText(summary.reason, t) : recoveryStageText(summary.stage, t),
    ),
  ];
  if (summary.reason) {
    rows.push(
      makeDetailRow(
        "next-step",
        t("task:recoveryFieldNextStep"),
        summary.reason === "missing_submission"
          ? t("task:recoveryReviewPrompt")
          : t(recoveryReasonNextStepKey(summary.reason, summary.recheck_allowed === true)),
      ),
    );
  }
  return rows;
}

function memoryPressureDetailText(
  pressure: ReturnType<typeof useSessionMemoryPressureNotice>,
  t: ReturnType<typeof useTranslation>["t"],
): string {
  if (!pressure) return t("task:sessionMemoryPressureUnavailable");
  const key =
    pressure.state === "active"
      ? "task:sessionMemoryPressureActiveDetails"
      : "task:sessionMemoryPressureStaleDetails";
  return t(key, { time: formatDateTime(pressure.observedAt) });
}

function RecoveryDetailRows({
  summary,
  pressure,
  sessionName,
}: {
  summary: RecoverySummary | null;
  pressure: ReturnType<typeof useSessionMemoryPressureNotice>;
  sessionName?: string;
}) {
  const { t } = useTranslation();
  const rows: DetailRow[] = [
    makeDetailRow(
      "session",
      t("task:recoveryFieldSession"),
      sessionName || t("task:sessionFallbackLabel"),
    ),
    ...progressDetailRows(summary, t),
    makeDetailRow(
      "workspace",
      t("task:recoveryFieldWorkspace"),
      recoveryWorkspaceLifetimeText(summary?.workspace_lifetime, t),
    ),
    makeDetailRow(
      "output",
      t("task:recoveryFieldOutput"),
      recoveryOutputText(summary?.output_recovery, t),
    ),
    makeDetailRow(
      "history",
      t("task:recoveryFieldHistory"),
      recoveryHistoryText(summary?.history_integrity, t),
    ),
    makeDetailRow(
      "turn",
      t("task:recoveryFieldTurn"),
      recoveryTurnText(summary?.turn_disposition, t),
    ),
    makeDetailRow(
      "connection",
      t("task:recoveryFieldConnection"),
      recoveryConnectionText(summary?.connection, t),
    ),
    makeDetailRow(
      "memory-pressure",
      t("task:sessionMemoryPressureDetails"),
      memoryPressureDetailText(pressure, t),
    ),
    makeDetailRow("last-sync", t("task:recoveryFieldLastSync"), summaryLastSyncText(summary, t)),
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

export function RecoveryDetails({
  summary,
  pressure,
  sessionName,
  detailsTriggerText,
}: {
  summary: RecoverySummary | null;
  pressure: ReturnType<typeof useSessionMemoryPressureNotice>;
  sessionName?: string;
  detailsTriggerText?: ReactNode;
}) {
  const { t } = useTranslation();
  const review = summary?.reason === "missing_submission";
  return (
    <RecoveryDetailsControl
      testId="remote-continuity-details"
      panelTestId="remote-continuity-details-panel"
      title={
        sessionName
          ? t("task:recoveryDetailsTitleForSession", { session: sessionName })
          : t("task:recoveryDetailsTitle")
      }
      label={review ? t("task:recoveryReviewSession") : t("task:recoveryDetailsLabel")}
      triggerClassName={
        review
          ? "bg-primary !text-primary-foreground hover:!bg-primary/90 hover:!no-underline"
          : undefined
      }
      triggerText={review ? t("task:recoveryReviewSession") : detailsTriggerText}
    >
      <RecoveryDetailRows summary={summary} pressure={pressure} sessionName={sessionName} />
    </RecoveryDetailsControl>
  );
}

function StartFreshFallback({
  open,
  onOpenChange,
  onConfirm,
  description,
  busy,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onConfirm: () => void;
  description: ReactNode;
  busy: boolean;
}) {
  const { t } = useTranslation();
  return (
    <AlertDialog open={open} onOpenChange={onOpenChange}>
      <AlertDialogContent data-testid="remote-continuity-start-fresh-confirmation">
        <AlertDialogHeader>
          <AlertDialogTitle>{t("task:recoveryConfirmStartFreshTitle")}</AlertDialogTitle>
          <AlertDialogDescription asChild>{description}</AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel disabled={busy} className="cursor-pointer">
            {t("common:cancel")}
          </AlertDialogCancel>
          <AlertDialogAction
            disabled={busy}
            data-testid="remote-continuity-confirm-start-fresh"
            className="cursor-pointer"
            onClick={onConfirm}
          >
            {t("task:recoveryStartFresh")}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  );
}

function freshConfirmationCurrent(input: {
  confirmedScope: string | null;
  confirmationScope: string;
  currentScope: string;
  showStartFresh: boolean;
  summary: RecoverySummary | null;
  taskId: string;
  sessionId: string;
}): boolean {
  return (
    input.confirmedScope !== null &&
    input.confirmedScope === input.confirmationScope &&
    input.confirmedScope === input.currentScope &&
    input.showStartFresh &&
    input.summary?.safe_action === "start_fresh" &&
    input.summary.workspace_lost === true &&
    input.summary.task_id === input.taskId &&
    input.summary.session_id === input.sessionId
  );
}

export function StartFreshConfirmation({
  summary,
  taskId,
  sessionId,
  ownerKey,
  showStartFresh,
  busy,
  onRecovery,
}: {
  summary: RecoverySummary | null;
  taskId: string;
  sessionId: string;
  ownerKey: string;
  showStartFresh: boolean;
  busy: boolean;
  onRecovery: (action: "resume" | "fresh_start") => void;
}) {
  const { t } = useTranslation();
  const [confirmedScope, setConfirmedScope] = useState<string | null>(null);
  const confirmationScope = JSON.stringify([
    ownerKey,
    summary?.revision ?? null,
    summary?.safe_action ?? null,
    summary?.workspace_lost === true,
    showStartFresh,
  ]);
  const currentConfirmationScope = useRef(confirmationScope);
  currentConfirmationScope.current = confirmationScope;
  useEffect(() => {
    if (confirmedScope !== null && confirmedScope !== confirmationScope) {
      setConfirmedScope(null);
    }
  }, [confirmedScope, confirmationScope]);
  const confirmFreshOpen = confirmedScope === confirmationScope && showStartFresh;
  const setConfirmFreshOpen = (open: boolean) => setConfirmedScope(open ? confirmationScope : null);
  const confirmFresh = () => {
    const current = currentConfirmationScope.current;
    setConfirmFreshOpen(false);
    if (
      !freshConfirmationCurrent({
        confirmedScope,
        confirmationScope,
        currentScope: current,
        showStartFresh,
        summary,
        taskId,
        sessionId,
      })
    ) {
      return;
    }
    onRecovery("fresh_start");
  };
  const confirmDescription: ReactNode = <p>{t("task:recoveryConfirmStartFreshBody")}</p>;
  return (
    <>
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
        targetKey={ownerKey}
        onOpenChange={setConfirmFreshOpen}
        onConfirm={confirmFresh}
        title={t("task:recoveryConfirmStartFreshTitle")}
        description={confirmDescription}
        cancelLabel={t("common:cancel")}
        confirmLabel={t("task:recoveryStartFresh")}
        confirmTestId="remote-continuity-confirm-start-fresh"
        testId="remote-continuity-start-fresh-confirmation"
        disabled={busy}
        completionPolicy="close-before-dispatch"
        fallback={
          <StartFreshFallback
            open={confirmFreshOpen}
            onOpenChange={setConfirmFreshOpen}
            onConfirm={confirmFresh}
            description={confirmDescription}
            busy={busy}
          />
        }
      />
    </>
  );
}
