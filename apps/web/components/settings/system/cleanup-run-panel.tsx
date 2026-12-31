"use client";

import type { TFunction } from "i18next";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { Spinner } from "@kandev/ui/spinner";
import { IconAlertTriangle, IconCheck, IconChevronRight, IconX } from "@tabler/icons-react";
import type { CleanupRunView, DatabaseCleanupStatus } from "@/lib/types/database-cleanup";
import { formatBytes } from "@/lib/utils/format-bytes";
import { settingsActionClassName } from "@/components/settings/settings-control";
import { cleanupOutcomeLine, type CleanupOutcomeLine } from "./cleanup-outcome";

const ACTION_CLASS = settingsActionClassName("cursor-pointer");
const DISCLOSURE_CLASS =
  "flex min-h-7 cursor-pointer list-none items-center gap-1 text-sm text-muted-foreground marker:hidden hover:text-foreground max-md:min-h-11 [@media(pointer:coarse)]:min-h-11";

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
  // Stated here so it survives every overall outcome.
  const missing = run.backup?.state === "verified" ? (run.backup.unavailable_turns ?? 0) : 0;
  return (
    <div className="space-y-0.5" data-testid="cleanup-run-backup">
      <p className="text-sm">
        <span className="font-medium">{t("system:databaseCleanup.run.backup")}:</span>{" "}
        {BackupText(run, t)}
      </p>
      {missing > 0 && (
        <p className="break-words text-xs text-muted-foreground">
          {t("system:databaseCleanup.run.backupMissingHistory", { count: missing })}
        </p>
      )}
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

function RunReceipt({ run }: { run: CleanupRunView }) {
  return (
    <div className="space-y-2" data-testid="cleanup-run-receipt">
      <BackupOutcome run={run} />
      <CleanupOutcome run={run} />
      <ShrinkOutcome run={run} />
      {run.state !== "running" && <MeasuredChanges run={run} />}
    </div>
  );
}

function ToneIcon({ tone }: { tone: CleanupOutcomeLine["tone"] }) {
  if (tone === "running") return <Spinner className="mt-0.5 size-4 shrink-0" aria-hidden="true" />;
  if (tone === "success") {
    return <IconCheck className="mt-0.5 h-4 w-4 shrink-0 text-emerald-500" aria-hidden="true" />;
  }
  return (
    <IconAlertTriangle className="mt-0.5 h-4 w-4 shrink-0 text-amber-500" aria-hidden="true" />
  );
}

type ActionProps = {
  run: CleanupRunView;
  action: CleanupOutcomeLine["action"];
  pending: boolean;
  offline: boolean;
  retryDisabled: boolean;
  retryAnalysisDisabled: boolean;
  showRetryAction: boolean;
  onCancel: (operationId: string) => void;
  onRetryShrink: (operationId: string) => void;
  onAnalyzeAgain: () => void;
};

function CancelAction({ run, pending, offline, onCancel }: ActionProps) {
  const { t } = useTranslation();
  let label = t("system:databaseCleanup.run.cancel");
  if (run.phase === "removing") label = t("system:databaseCleanup.run.stop");
  if (run.cancel_requested) label = t("system:databaseCleanup.run.cancelRequested");
  return (
    <Button
      variant="outline"
      size="sm"
      className={ACTION_CLASS}
      disabled={!run.id || pending || offline || run.cancel_requested}
      onClick={() => run.id && onCancel(run.id)}
      data-testid="cleanup-run-cancel"
    >
      {label}
    </Button>
  );
}

function OutcomeAction(props: ActionProps) {
  const { t } = useTranslation();
  const { run, action, pending, retryDisabled, onRetryShrink, onAnalyzeAgain } = props;
  if (action === "cancel") return <CancelAction {...props} />;
  if (action === "retry_shrink" && run.id) {
    return (
      <Button
        variant="outline"
        size="sm"
        className={ACTION_CLASS}
        disabled={pending || retryDisabled}
        onClick={() => run.id && onRetryShrink(run.id)}
        data-testid="cleanup-run-retry-shrink"
      >
        {t("system:databaseCleanup.run.retryShrink")}
      </Button>
    );
  }
  if (action !== "retry" || !props.showRetryAction) return null;
  return (
    <Button
      variant="outline"
      size="sm"
      className={ACTION_CLASS}
      disabled={pending || retryDisabled || props.retryAnalysisDisabled}
      onClick={onAnalyzeAgain}
      data-testid="cleanup-run-retry-analysis"
    >
      {t("system:databaseCleanup.outcome.tryAgain")}
    </Button>
  );
}

function DismissRunButton({
  runId,
  onDismiss,
}: {
  runId: string;
  onDismiss: (runId: string) => void;
}) {
  const { t } = useTranslation();
  return (
    <Button
      variant="ghost"
      size="icon"
      className="-my-1 -mr-1.5 shrink-0 cursor-pointer text-muted-foreground hover:text-foreground max-md:-my-3 max-md:-mr-3 [@media(pointer:coarse)]:-my-3 [@media(pointer:coarse)]:-mr-3"
      aria-label={t("system:dismiss")}
      onClick={() => onDismiss(runId)}
      data-testid="cleanup-run-dismiss"
    >
      <IconX className="size-4" aria-hidden="true" />
    </Button>
  );
}

type RunOutcomeRowProps = Omit<ActionProps, "action"> & {
  outcome: CleanupOutcomeLine;
  dismissibleRunId: string | undefined;
  onDismiss: (runId: string) => void;
};

function RunOutcomeRow({
  outcome,
  dismissibleRunId,
  onDismiss,
  ...actionProps
}: RunOutcomeRowProps) {
  const { t } = useTranslation();
  return (
    <div className="flex items-start gap-2">
      <div className="flex min-w-0 flex-1 flex-col gap-2 sm:flex-row sm:items-start sm:justify-between">
        <div className="flex min-w-0 items-start gap-2 text-sm">
          <ToneIcon tone={outcome.tone} />
          <p className="min-w-0 break-words">
            <span data-testid="cleanup-run-phase">{t(outcome.key, outcome.values)}</span>
            {outcome.step && outcome.step.total > 1 && (
              <span className="ml-2 text-muted-foreground" data-testid="cleanup-run-step">
                {t("system:databaseCleanup.outcome.step", outcome.step)}
              </span>
            )}
          </p>
        </div>
        <div className="shrink-0 empty:hidden sm:-my-1">
          <OutcomeAction {...actionProps} action={outcome.action} />
        </div>
      </div>
      {dismissibleRunId && <DismissRunButton runId={dismissibleRunId} onDismiss={onDismiss} />}
    </div>
  );
}

function RunDetails({ run }: { run: CleanupRunView }) {
  const { t } = useTranslation();
  return (
    <details className="group" data-testid="cleanup-run-details">
      <summary className={DISCLOSURE_CLASS} data-testid="cleanup-run-details-summary">
        <IconChevronRight
          className="h-4 w-4 transition-transform group-open:rotate-90"
          aria-hidden="true"
        />
        {t("system:databaseCleanup.details")}
      </summary>
      <div className="space-y-2 pl-5">
        <ErrorLine code={runErrorCode(run)} />
        <RunReceipt run={run} />
      </div>
    </details>
  );
}

function PlaceholderRun({ status, awaiting }: Pick<CleanupRunPanelProps, "status" | "awaiting">) {
  const { t } = useTranslation();
  const expired = status?.run_lookup && !status.run_lookup.retained;
  if (!expired && !awaiting) return null;
  return (
    <section
      className="flex items-center gap-2 text-sm"
      data-testid="database-cleanup-run"
      data-state={expired ? "expired" : "awaiting"}
    >
      {expired ? (
        <p
          role="status"
          className="text-muted-foreground"
          data-testid="cleanup-run-receipt-unavailable"
        >
          {t("system:databaseCleanup.run.receiptUnavailable")}
        </p>
      ) : (
        <>
          <Spinner className="size-4" aria-hidden="true" />
          <span>{t("system:databaseCleanup.run.phasePreparing")}</span>
        </>
      )}
    </section>
  );
}

export type CleanupRunPanelProps = {
  status: DatabaseCleanupStatus | null;
  pending: boolean;
  offline: boolean;
  awaiting: boolean;
  busy?: boolean;
  showRetryAction?: boolean;
  retryAnalysisDisabled?: boolean;
  onCancel: (operationId: string) => void;
  onRetryShrink: (operationId: string) => void;
  onAnalyzeAgain: () => void;
  onDismiss: (runId: string) => void;
};

export function CleanupRunPanel({
  status,
  awaiting,
  busy = false,
  showRetryAction = true,
  retryAnalysisDisabled = false,
  onDismiss,
  ...props
}: CleanupRunPanelProps) {
  const { t } = useTranslation();
  const run = status?.run;
  if (!run) return <PlaceholderRun status={status} awaiting={awaiting} />;
  const outcome = cleanupOutcomeLine(run);
  const running = run.state === "running";
  const dismissibleRunId = !running && outcome.action !== "retry_shrink" ? run.id : undefined;
  return (
    <section
      className="space-y-1"
      data-testid="database-cleanup-run"
      data-state={run.state}
      data-phase={run.phase}
      aria-live="polite"
    >
      <RunOutcomeRow
        {...props}
        run={run}
        outcome={outcome}
        dismissibleRunId={dismissibleRunId}
        onDismiss={onDismiss}
        retryDisabled={props.offline || busy || status?.active?.state === "running"}
        retryAnalysisDisabled={retryAnalysisDisabled}
        showRetryAction={showRetryAction}
      />
      {running && run.phase === "shrinking" && (
        <p className="text-xs text-muted-foreground" data-testid="cleanup-run-cannot-cancel">
          {t("system:databaseCleanup.run.shrinkingNote")}
        </p>
      )}
      {!running && <RunDetails run={run} />}
    </section>
  );
}
