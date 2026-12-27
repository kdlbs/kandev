"use client";

import { useEffect, useRef, useState } from "react";
import type { TFunction } from "i18next";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { Spinner } from "@kandev/ui/spinner";
import { IconAlertTriangle, IconCheck, IconChevronDown } from "@tabler/icons-react";
import type { CleanupRunView, DatabaseCleanupStatus } from "@/lib/types/database-cleanup";
import { formatBytes } from "@/lib/utils/format-bytes";
import { settingsActionClassName } from "@/components/settings/settings-control";

const ACTION_CLASS = settingsActionClassName("cursor-pointer");

function phaseKey(phase: string): string {
  switch (phase) {
    case "backing_up":
      return "system:databaseCleanup.run.phaseBackingUp";
    case "verifying_backup":
      return "system:databaseCleanup.run.phaseVerifyingBackup";
    case "removing":
      return "system:databaseCleanup.run.phaseRemoving";
    case "finalizing":
      return "system:databaseCleanup.run.phaseFinalizing";
    case "shrinking":
      return "system:databaseCleanup.run.phaseShrinking";
    default:
      return "system:databaseCleanup.run.phasePreparing";
  }
}

function runErrorKey(code: string | undefined): string | null {
  if (!code) return null;
  if (code === "insufficient_space") return "system:databaseCleanup.run.errorInsufficientSpace";
  if (code === "capacity_unknown" || code === "measurement_unavailable") {
    return "system:databaseCleanup.run.errorCapacityUnknown";
  }
  if (code.includes("backup")) return "system:databaseCleanup.run.errorBackup";
  if (code.includes("shrink") || code === "vacuum_failed" || code === "vacuum_unavailable") {
    return "system:databaseCleanup.run.errorShrink";
  }
  if (code.includes("cleanup") || code === "manifest_invalid" || code === "database_changed") {
    return "system:databaseCleanup.run.errorCleanup";
  }
  return "system:databaseCleanup.run.errorGeneric";
}

function ErrorLine({ code }: { code: string | undefined }) {
  const { t } = useTranslation();
  const key = runErrorKey(code);
  if (!key || !code) return null;
  return (
    <p className="break-words text-xs text-destructive" data-error-code={code}>
      {t(key)}
    </p>
  );
}

function runErrorCode(run: CleanupRunView): string | undefined {
  return run.backup?.error ?? run.cleanup?.error ?? run.shrink?.error ?? run.error;
}

function BackupText(run: CleanupRunView, t: TFunction): string {
  const backup = run.backup;
  if (!backup) return t("system:databaseCleanup.run.backupPending");
  if (backup.choice === "skip" || backup.state === "skipped") {
    return t("system:databaseCleanup.run.backupSkipped");
  }
  if (backup.state === "verified") {
    return t("system:databaseCleanup.run.backupVerified", {
      size: formatBytes(backup.size_bytes ?? 0),
    });
  }
  if (backup.state === "failed") return t("system:databaseCleanup.run.backupFailed");
  if (backup.state === "verifying") return t("system:databaseCleanup.run.phaseVerifyingBackup");
  if (backup.state === "cancelled") return t("system:databaseCleanup.run.stateCancelled");
  return t("system:databaseCleanup.run.backupPending");
}

function BackupOutcome({ run }: { run: CleanupRunView }) {
  const { t } = useTranslation();
  return (
    <div className="space-y-0.5" data-testid="cleanup-run-backup">
      <p className="text-sm">
        <span className="font-medium">{t("system:databaseCleanup.run.backup")}:</span>{" "}
        {BackupText(run, t)}
      </p>
    </div>
  );
}

function cleanupText(run: CleanupRunView, t: TFunction): string {
  const rows = run.applied_rows ?? 0;
  const size = formatBytes(run.removed_bytes ?? 0);
  const state = run.cleanup?.state ?? "pending";
  switch (state) {
    case "succeeded":
      return t("system:databaseCleanup.run.cleanupSucceeded", { rows, size });
    case "failed":
      return t("system:databaseCleanup.run.cleanupFailed", { rows, size });
    case "cancelled":
      return t("system:databaseCleanup.run.cleanupPartial", { rows, size });
    case "running":
      return t("system:databaseCleanup.run.cleanupRunning", { rows, size });
    default:
      return t("system:databaseCleanup.run.cleanupNotStarted");
  }
}

function CleanupOutcome({ run }: { run: CleanupRunView }) {
  const { t } = useTranslation();
  return (
    <div className="space-y-0.5" data-testid="cleanup-run-cleanup">
      <p className="break-words text-sm">
        <span className="font-medium">{t("system:databaseCleanup.run.cleanup")}:</span>{" "}
        {cleanupText(run, t)}
      </p>
    </div>
  );
}

function shrinkText(run: CleanupRunView, t: TFunction): string {
  const shrink = run.shrink;
  if (!shrink || shrink.state === "not_requested") {
    return t("system:databaseCleanup.run.shrinkNotRequested");
  }
  switch (shrink.state) {
    case "succeeded":
      return t("system:databaseCleanup.run.shrinkSucceeded", {
        before: formatBytes(shrink.size_before ?? 0),
        after: formatBytes(shrink.size_after ?? 0),
        reclaimed: formatBytes(shrink.reclaimed_bytes ?? 0),
      });
    case "failed":
      return t("system:databaseCleanup.run.shrinkFailed");
    case "running":
      return t("system:databaseCleanup.run.phaseShrinking");
    case "cancelled":
      return t("system:databaseCleanup.run.stateCancelled");
    default:
      return t("system:databaseCleanup.run.shrinkPending");
  }
}

function ShrinkOutcome({ run }: { run: CleanupRunView }) {
  const { t } = useTranslation();
  return (
    <div className="space-y-0.5" data-testid="cleanup-run-shrink">
      <p className="break-words text-sm">
        <span className="font-medium">{t("system:databaseCleanup.run.shrink")}:</span>{" "}
        {shrinkText(run, t)}
      </p>
    </div>
  );
}

function databaseDeltaText(delta: number | undefined, t: TFunction): string {
  if (delta === undefined) return t("system:databaseCleanup.run.measureUnavailable");
  if (delta < 0) {
    return t("system:databaseCleanup.run.databaseDown", { size: formatBytes(-delta) });
  }
  if (delta > 0) {
    return t("system:databaseCleanup.run.databaseUp", { size: formatBytes(delta) });
  }
  return t("system:databaseCleanup.run.databaseUnchanged");
}

function netDeltaText(delta: number | undefined, t: TFunction): string {
  if (delta === undefined) return t("system:databaseCleanup.run.measureUnavailable");
  if (delta > 0) return t("system:databaseCleanup.run.diskUseUp", { size: formatBytes(delta) });
  if (delta < 0) return t("system:databaseCleanup.run.diskUseDown", { size: formatBytes(-delta) });
  return t("system:databaseCleanup.run.diskUseUnchanged");
}

function MeasuredChanges({ run }: { run: CleanupRunView }) {
  const { t } = useTranslation();
  const measurements = run.measurements;
  if (!measurements?.available) {
    return (
      <p className="text-xs text-muted-foreground" data-testid="cleanup-run-measure-unavailable">
        {t("system:databaseCleanup.run.measureUnavailable")}
      </p>
    );
  }
  const netDelta = measurements.net_disk_delta;
  return (
    <div className="space-y-1 rounded-md border px-3 py-2 text-sm">
      <p data-testid="cleanup-run-database-delta">
        {databaseDeltaText(measurements.database_delta, t)}
      </p>
      <p data-testid="cleanup-run-net-delta">{netDeltaText(netDelta, t)}</p>
      {netDelta !== undefined && netDelta > 0 && (
        <p className="text-xs text-muted-foreground">
          {t(
            run.backup?.state === "verified"
              ? "system:databaseCleanup.run.backupAddsDisk"
              : "system:databaseCleanup.run.diskIncreaseNotBackupProof",
          )}
        </p>
      )}
    </div>
  );
}

function runStatusLabel(run: CleanupRunView, t: TFunction): string {
  switch (run.state) {
    case "running":
      return t("system:databaseCleanup.run.stateRunning");
    case "succeeded":
      return t("system:databaseCleanup.run.stateSucceeded");
    case "partial":
      return t("system:databaseCleanup.run.statePartial");
    case "failed":
      return t("system:databaseCleanup.run.stateFailed");
    case "cancelled":
      return t("system:databaseCleanup.run.stateCancelled");
    default:
      return run.state;
  }
}

function runHeaderModel(
  run: CleanupRunView,
  pending: boolean,
  offline: boolean,
  t: TFunction,
  secondary: boolean,
) {
  const running = run.state === "running";
  const shrinking = running && run.phase === "shrinking";
  const cancellable = running && !shrinking && run.cancel_allowed !== false;
  let title = runStatusLabel(run, t);
  if (running) {
    title = t(phaseKey(run.phase));
  } else if (!secondary) {
    title = `${t("system:databaseCleanup.run.receipt")} · ${title}`;
  }
  const cancelLabel =
    run.phase === "removing"
      ? t("system:databaseCleanup.run.stop")
      : t("system:databaseCleanup.run.cancel");
  return {
    running,
    shrinking,
    canCancel: cancellable && Boolean(run.id) && !pending && !offline,
    title,
    cancelLabel,
  };
}

function RunHeader({
  run,
  pending,
  offline,
  secondary,
  onCancel,
}: {
  run: CleanupRunView;
  pending: boolean;
  offline: boolean;
  secondary: boolean;
  onCancel: (operationId: string) => void;
}) {
  const { t } = useTranslation();
  const model = runHeaderModel(run, pending, offline, t, secondary);
  return (
    <div className="flex flex-wrap items-center justify-between gap-2">
      <div className="flex min-w-0 items-start gap-2">
        {model.running && <Spinner className="mt-0.5 size-4 shrink-0" aria-hidden="true" />}
        {!model.running && run.state === "succeeded" && (
          <IconCheck className="mt-0.5 h-4 w-4 shrink-0 text-emerald-500" />
        )}
        {!model.running && run.state !== "succeeded" && (
          <IconAlertTriangle className="mt-0.5 h-4 w-4 shrink-0 text-amber-500" />
        )}
        <div className="min-w-0">
          <p className="text-sm font-medium" data-testid="cleanup-run-phase">
            {model.title}
          </p>
          {model.shrinking && (
            <p className="text-xs text-muted-foreground">
              {t("system:databaseCleanup.run.shrinkingNote")}
            </p>
          )}
        </div>
      </div>
      {model.running && model.shrinking && (
        <span className="text-xs text-muted-foreground" data-testid="cleanup-run-cannot-cancel">
          {t("system:databaseCleanup.run.cannotCancel")}
        </span>
      )}
      {model.running && !model.shrinking && (
        <Button
          variant="outline"
          size="sm"
          className={ACTION_CLASS}
          disabled={!model.canCancel || run.cancel_requested}
          onClick={() => run.id && onCancel(run.id)}
          data-testid="cleanup-run-cancel"
        >
          {run.cancel_requested
            ? t("system:databaseCleanup.run.cancelRequested")
            : model.cancelLabel}
        </Button>
      )}
    </div>
  );
}

function RunSaved({ run }: { run: CleanupRunView }) {
  const { t } = useTranslation();
  if (run.state === "running" || run.cleanup?.state !== "succeeded") return null;
  const lowSpace =
    !run.stale && run.shrink?.state === "failed" && run.shrink?.error === "insufficient_space";
  return (
    <div className="space-y-1">
      <p className="text-sm font-medium" data-testid="cleanup-run-saved">
        {t("system:databaseCleanup.run.saved")}
      </p>
      {lowSpace && (
        <p className="text-sm text-amber-600" data-testid="cleanup-run-low-space">
          {t("system:databaseCleanup.run.lowSpace")}
        </p>
      )}
    </div>
  );
}

function RunReceipt({ run, secondary }: { run: CleanupRunView; secondary: boolean }) {
  return (
    <div
      className={secondary ? "space-y-2" : "space-y-2 border-t pt-3"}
      data-testid="cleanup-run-receipt"
    >
      <BackupOutcome run={run} />
      <CleanupOutcome run={run} />
      <ShrinkOutcome run={run} />
      {run.state !== "running" && <MeasuredChanges run={run} />}
    </div>
  );
}

function RunRetries({
  run,
  pending,
  disabled,
  retryAnalysisDisabled,
  onRetryShrink,
  onAnalyzeAgain,
  showRetryAction,
}: {
  run: CleanupRunView;
  pending: boolean;
  disabled: boolean;
  retryAnalysisDisabled: boolean;
  onRetryShrink: (operationId: string) => void;
  onAnalyzeAgain: () => void;
  showRetryAction: boolean;
}) {
  const { t } = useTranslation();
  if (run.state === "running") return null;
  const cleanupSucceeded = run.cleanup?.state === "succeeded";
  const shrinkFailed = !run.stale && run.shrink?.requested && run.shrink.state === "failed";
  const canRetryShrink = shrinkFailed && cleanupSucceeded && Boolean(run.id);
  if (!canRetryShrink && !showRetryAction) return null;
  return (
    <div className="flex flex-wrap gap-2">
      {canRetryShrink ? (
        <Button
          variant="outline"
          size="sm"
          className={ACTION_CLASS}
          disabled={pending || disabled}
          onClick={() => run.id && onRetryShrink(run.id)}
          data-testid="cleanup-run-retry-shrink"
        >
          {t("system:databaseCleanup.run.retryShrink")}
        </Button>
      ) : null}
      {showRetryAction && (
        <Button
          variant="outline"
          size="sm"
          className={ACTION_CLASS}
          disabled={pending || disabled || retryAnalysisDisabled}
          onClick={onAnalyzeAgain}
          data-testid="cleanup-run-retry-analysis"
        >
          {t("system:databaseCleanup.run.retryAnalysis")}
        </Button>
      )}
    </div>
  );
}

function MissingRunContent({
  status,
  awaiting,
  secondary,
}: Pick<CleanupRunPanelProps, "status" | "awaiting" | "secondary">) {
  const { t } = useTranslation();
  if (status?.run_lookup && !status.run_lookup.retained) {
    return (
      <section
        className={secondary ? "space-y-2" : "space-y-2 rounded-md border px-3 py-3"}
        data-testid="database-cleanup-run"
        data-state="expired"
      >
        <p
          role="status"
          className="text-sm text-muted-foreground"
          data-testid="cleanup-run-receipt-unavailable"
        >
          {t("system:databaseCleanup.run.receiptUnavailable")}
        </p>
      </section>
    );
  }
  if (!awaiting) return null;
  return (
    <section
      className={secondary ? "space-y-2" : "space-y-2 rounded-md border px-3 py-3"}
      data-testid="database-cleanup-run"
    >
      <div className="flex items-center gap-2 text-sm">
        <Spinner className="size-4" aria-hidden="true" />
        <span>{t("system:databaseCleanup.run.phasePreparing")}</span>
      </div>
    </section>
  );
}

export type CleanupRunPanelProps = {
  status: DatabaseCleanupStatus | null;
  pending: boolean;
  offline: boolean;
  awaiting: boolean;
  busy?: boolean;
  secondary?: boolean;
  collapseResult?: boolean;
  showRetryAction?: boolean;
  retryAnalysisDisabled?: boolean;
  onCancel: (operationId: string) => void;
  onRetryShrink: (operationId: string) => void;
  onAnalyzeAgain: () => void;
};

function CleanupRunContent({
  status,
  pending,
  offline,
  awaiting,
  busy = false,
  secondary = false,
  showRetryAction = true,
  retryAnalysisDisabled = false,
  onCancel,
  onRetryShrink,
  onAnalyzeAgain,
}: CleanupRunPanelProps) {
  const { t } = useTranslation();
  const run = status?.run;
  if (!run) {
    return <MissingRunContent status={status} awaiting={awaiting} secondary={secondary} />;
  }
  return (
    <section
      className={secondary ? "space-y-3" : "space-y-3 rounded-md border px-3 py-3"}
      data-testid="database-cleanup-run"
      data-state={run.state}
      data-phase={run.phase}
      aria-live="polite"
    >
      <RunHeader
        run={run}
        pending={pending}
        offline={offline}
        secondary={secondary}
        onCancel={onCancel}
      />
      {run.state === "running" && run.cancel_requested && (
        <p className="text-xs text-muted-foreground" data-testid="cleanup-run-cancel-requested">
          {t("system:databaseCleanup.run.cancelRequested")}
        </p>
      )}
      {run.state !== "running" && <ErrorLine code={runErrorCode(run)} />}
      <RunSaved run={run} />
      <RunReceipt run={run} secondary={secondary} />
      <RunRetries
        run={run}
        pending={pending}
        disabled={offline || busy || status?.active?.state === "running"}
        retryAnalysisDisabled={retryAnalysisDisabled}
        showRetryAction={showRetryAction}
        onRetryShrink={onRetryShrink}
        onAnalyzeAgain={onAnalyzeAgain}
      />
    </section>
  );
}

export function CleanupRunPanel({
  secondary = false,
  collapseResult = false,
  busy = false,
  showRetryAction = true,
  retryAnalysisDisabled = false,
  ...props
}: CleanupRunPanelProps) {
  const { t } = useTranslation();
  const runId = props.status?.run?.id;
  const previousRunId = useRef(runId);
  const previousCollapseResult = useRef(collapseResult);
  const [open, setOpen] = useState(!collapseResult);
  useEffect(() => {
    if (collapseResult) setOpen(false);
    else if (previousCollapseResult.current || previousRunId.current !== runId) setOpen(true);
    previousCollapseResult.current = collapseResult;
    previousRunId.current = runId;
  }, [collapseResult, runId]);
  if (!secondary)
    return (
      <CleanupRunContent
        busy={busy}
        retryAnalysisDisabled={retryAnalysisDisabled}
        showRetryAction={showRetryAction}
        {...props}
      />
    );
  return (
    <details
      open={open}
      onToggle={(event) => setOpen(event.currentTarget.open)}
      className="group border-t pt-2"
      data-testid="database-cleanup-last-result"
      aria-label={t("system:databaseCleanup.run.receipt")}
    >
      <summary
        className="flex min-h-7 cursor-pointer list-none items-center text-sm font-medium marker:hidden max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
        data-testid="database-cleanup-last-result-summary"
      >
        <span>{t("system:databaseCleanup.run.receipt")}</span>
        <IconChevronDown
          className="ml-auto size-4 shrink-0 text-muted-foreground transition-transform group-open:rotate-180"
          aria-hidden="true"
        />
      </summary>
      <div className="pt-2">
        <CleanupRunContent
          {...props}
          busy={busy}
          retryAnalysisDisabled={retryAnalysisDisabled}
          secondary
          showRetryAction={showRetryAction}
        />
      </div>
    </details>
  );
}
