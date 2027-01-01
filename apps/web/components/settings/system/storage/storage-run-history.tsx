import { useEffect, useMemo, useRef, useState } from "react";
import { Accordion, AccordionContent, AccordionItem, AccordionTrigger } from "@kandev/ui/accordion";
import { Badge } from "@kandev/ui/badge";
import { Button } from "@kandev/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@kandev/ui/card";
import { Spinner } from "@kandev/ui/spinner";
import { IconAlertTriangle, IconCheck, IconChevronRight } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import type { TFunction } from "i18next";
import { formatDateTime } from "@/lib/i18n/formats";
import type { StorageMaintenanceRun } from "@/lib/types/system";
import { formatGigabytes } from "./storage-units";
import { StorageGoCacheResult } from "./storage-go-cache-result";
import {
  StorageRunTechnicalDetails,
  TemporaryArtifactRunResult,
} from "./storage-run-result-details";
import {
  storageGoCacheResultSummary,
  storageRunSummary,
  type StorageRunDisplayStatus,
  type StorageRunSummary,
} from "./storage-run-summary";

const STATUS_LABEL_KEYS: Record<StorageRunDisplayStatus, string> = {
  queued: "system:storageRunStatusQueued",
  running: "system:storageRunStatusRunning",
  succeeded: "system:storageRunStatusSucceeded",
  failed: "system:storageRunStatusFailed",
  cancelled: "system:storageRunStatusCancelled",
  skipped_busy: "system:storageRunStatusSkippedBusy",
  incomplete: "system:storageRunStatusIncomplete",
  partial: "system:storageRunStatusPartial",
  unknown: "system:storageRunStatusUnknown",
};

const TRIGGER_LABEL_KEYS: Record<string, string> = {
  scheduled: "system:storageRunTriggerScheduled",
  manual: "system:storageRunTriggerManual",
  analysis: "system:storageRunTriggerAnalysis",
};

const OUTCOME_LABEL_KEYS: Record<StorageRunDisplayStatus, string> = {
  queued: "system:storageOutcomeRunning",
  running: "system:storageOutcomeRunning",
  succeeded: "system:storageOutcomeSucceeded",
  failed: "system:storageOutcomeFailed",
  cancelled: "system:storageOutcomeCancelled",
  skipped_busy: "system:storageOutcomeSkipped",
  incomplete: "system:storageOutcomeIncomplete",
  partial: "system:storageOutcomePartial",
  unknown: "system:storageOutcomeUnknown",
};

export interface StorageHistoryFocusRequest {
  runId: string | null;
  revision: number;
}

function dateLabel(value: string): string {
  const parsed = new Date(value);
  return Number.isNaN(parsed.getTime()) ? value : formatDateTime(parsed);
}

export function latestCleanupRun(runs: StorageMaintenanceRun[]): StorageMaintenanceRun | null {
  return runs.find((run) => run.trigger !== "analysis") ?? null;
}

export function latestGoCacheRun(runs: StorageMaintenanceRun[]): StorageMaintenanceRun | null {
  return (
    runs.find(
      (run) =>
        run.trigger !== "analysis" && storageGoCacheResultSummary(run.result, run.message) !== null,
    ) ?? null
  );
}

function outcomeRemovedText(summary: StorageRunSummary): string | null {
  if (!summary.goCache || summary.goCache.reclaimedBytes <= 0) return null;
  return formatGigabytes(summary.goCache.reclaimedBytes);
}

function isSuccessfulGoOnlyZero(summary: StorageRunSummary): boolean {
  return (
    summary.status === "succeeded" &&
    !summary.hasOtherProviders &&
    !summary.otherProvidersSkipped &&
    summary.goCache?.reclaimedBytes === 0 &&
    !summary.goCache.skipped &&
    !summary.goCache.partial
  );
}

function measuredTriggerText(t: TFunction, summary: StorageRunSummary): string | null {
  const comparison = summary.goCacheZeroComparison;
  if (!comparison) return null;
  return t("system:storageGoCacheMeasuredTrigger", {
    size: formatGigabytes(comparison.bytesBefore),
    trigger: formatGigabytes(comparison.triggerBytes),
  });
}

function OutcomeIcon({
  state,
  warn,
  showSuccessIcon = true,
}: {
  state: StorageRunDisplayStatus | "empty" | "loading" | "error";
  warn: boolean;
  showSuccessIcon?: boolean;
}) {
  if (state === "loading") {
    return <Spinner className="size-4 shrink-0" aria-hidden="true" />;
  }
  if (warn) {
    return (
      <IconAlertTriangle
        className="size-4 shrink-0 text-amber-600 dark:text-amber-400"
        aria-hidden="true"
      />
    );
  }
  if (state === "succeeded" && showSuccessIcon) {
    return (
      <IconCheck
        className="size-4 shrink-0 text-emerald-600 dark:text-emerald-400"
        aria-hidden="true"
      />
    );
  }
  return null;
}

export function StorageCleanupOutcome({
  runs,
  loading = false,
  error,
  onOpenHistory,
}: {
  runs: StorageMaintenanceRun[];
  loading?: boolean;
  error?: string | null;
  onOpenHistory: () => void;
}) {
  const { t } = useTranslation();
  const latest = latestCleanupRun(runs);
  let state: StorageRunDisplayStatus | "empty" | "loading" | "error" = "empty";
  let label = t("system:storageOutcomeEmpty");
  let removed: string | null = null;
  let zeroComparisonText: string | null = null;
  let showSuccessIcon = true;
  if (error) {
    state = "error";
    label = t("system:storageOutcomeHistoryUnavailable");
  } else if (loading && runs.length === 0) {
    state = "loading";
    label = t("system:storageOutcomeChecking");
  } else if (!latest) {
    state = "empty";
    label = t("system:storageOutcomeEmpty");
  } else {
    const summary = storageRunSummary(latest);
    state = summary.status;
    label = t(OUTCOME_LABEL_KEYS[summary.status]);
    removed = outcomeRemovedText(summary);
    if (isSuccessfulGoOnlyZero(summary) && summary.goCache) {
      label = t("system:storageGoCacheZeroFreed", {
        size: formatGigabytes(summary.goCache.reclaimedBytes),
      });
      showSuccessIcon = false;
      zeroComparisonText = measuredTriggerText(t, summary);
    }
  }
  const warn =
    state === "failed" || state === "partial" || state === "incomplete" || state === "unknown";
  return (
    <div
      className="flex min-w-0 flex-wrap items-center justify-between gap-2 text-sm"
      data-testid="storage-cleanup-outcome"
      data-state={state}
    >
      <div className="flex min-w-0 flex-wrap items-center gap-2" role="status">
        <OutcomeIcon state={state} warn={warn} showSuccessIcon={showSuccessIcon} />
        <span className="min-w-0 break-words">{label}</span>
        {removed && (
          <span className="text-xs text-muted-foreground">
            {t("system:storageGoBuildCache")}:{" "}
            {t("system:storageOutcomeRemoved", { size: removed })}
          </span>
        )}
        {zeroComparisonText && (
          <span
            className="text-xs text-muted-foreground"
            data-testid="storage-go-cache-measured-trigger"
          >
            {zeroComparisonText}
          </span>
        )}
      </div>
      <Button
        type="button"
        variant="ghost"
        className="h-7 min-h-7 shrink-0 cursor-pointer px-2 text-xs max-md:h-11 max-md:min-h-11 [@media(pointer:coarse)]:h-11 [@media(pointer:coarse)]:min-h-11"
        onClick={onOpenHistory}
        data-testid="storage-cleanup-history-link"
      >
        {t("system:storageHistoryLink")}
        <IconChevronRight className="size-3.5" aria-hidden="true" />
      </Button>
    </div>
  );
}

function genericExplanationKey(summary: StorageRunSummary): string | null {
  if (summary.hasNonGoProviderError) {
    return "system:storageHistoryOtherCleanupFailed";
  }
  if (
    summary.status === "failed" &&
    (summary.goCache === null ||
      (summary.goCache.issueCategories.length === 0 && !summary.goCache.partial))
  ) {
    return "system:storageHistoryCouldNotComplete";
  }
  return null;
}

function StorageRunRow({
  run,
  triggerRef,
  onContinue,
}: {
  run: StorageMaintenanceRun;
  triggerRef: (node: HTMLElement | null) => void;
  onContinue?: (runId: string) => void;
}) {
  const { t } = useTranslation();
  const summary = storageRunSummary(run);
  const explanationKey = genericExplanationKey(summary);
  return (
    <AccordionItem value={run.id} data-testid={`storage-run-${run.id}`}>
      <AccordionTrigger ref={triggerRef} className="min-h-11 items-center px-3 no-underline">
        <span className="flex min-w-0 flex-1 flex-wrap items-center gap-2">
          <Badge
            variant={summary.status === "failed" ? "destructive" : "outline"}
            className={
              summary.status === "partial" || summary.status === "incomplete"
                ? "border-amber-600/40 text-amber-700 dark:text-amber-500"
                : undefined
            }
            data-testid="storage-run-status"
            data-status={summary.status}
          >
            {t(STATUS_LABEL_KEYS[summary.status])}
          </Badge>
          <span data-testid="storage-run-trigger">
            {t(TRIGGER_LABEL_KEYS[run.trigger] ?? "system:storageRunTriggerUnknown")}
          </span>
          <span className="text-muted-foreground">{dateLabel(run.started_at)}</span>
        </span>
      </AccordionTrigger>
      <AccordionContent className="h-auto px-3 text-sm">
        <div className="space-y-2" data-testid="storage-run-result">
          <StorageGoCacheResult
            result={run.result}
            message={run.message}
            busyPolicyEnabled={summary.busyPolicyEnabled}
            zeroComparison={summary.goCacheZeroComparison}
            testId="storage-go-cache-result"
          />
          <TemporaryArtifactRunResult result={run.result} />
          {explanationKey && (
            <div className="text-amber-600" data-testid="storage-run-generic-explanation">
              {t(explanationKey)}
            </div>
          )}
          <StorageRunTechnicalDetails
            message={run.message}
            result={run.result}
            settingsSnapshot={run.settings_snapshot}
          />
          {summary.goCache?.canContinue && onContinue && (
            <Button
              type="button"
              variant="outline"
              className="h-7 min-h-7 max-md:h-11 max-md:min-h-11 max-md:w-full [@media(pointer:coarse)]:h-11 [@media(pointer:coarse)]:min-h-11"
              onClick={() => onContinue?.(run.id)}
              data-testid={`storage-run-continue-${run.id}`}
            >
              {t("system:storageReviewContinue")}
            </Button>
          )}
        </div>
      </AccordionContent>
    </AccordionItem>
  );
}

export function StorageRunHistory({
  runs,
  loading = false,
  error,
  focusRequest,
  onContinue,
}: {
  runs: StorageMaintenanceRun[];
  loading?: boolean;
  error?: string | null;
  focusRequest?: StorageHistoryFocusRequest;
  onContinue?: (runId: string) => void;
}) {
  const { t } = useTranslation();
  const cardRef = useRef<HTMLDivElement | null>(null);
  const triggerRefs = useRef(new Map<string, HTMLElement>());
  const [expandedRuns, setExpandedRuns] = useState<string[]>([]);
  const pendingFocus = useRef<{ runId: string | null } | null>(null);
  const cleanupRuns = useMemo(() => runs.filter((run) => run.trigger !== "analysis"), [runs]);
  const runIdsKey = cleanupRuns.map((run) => run.id).join("\u0000");
  useEffect(() => {
    if (!focusRequest) return;
    pendingFocus.current = { runId: focusRequest.runId };
    if (focusRequest.runId) {
      setExpandedRuns((current) =>
        current.includes(focusRequest.runId!) ? current : [...current, focusRequest.runId!],
      );
    }
    const card = cardRef.current;
    if (card && typeof card.scrollIntoView === "function") {
      card.scrollIntoView({ block: "nearest" });
    }
  }, [focusRequest]);
  useEffect(() => {
    const pending = pendingFocus.current;
    if (!pending) return;
    if (pending.runId) {
      const trigger = triggerRefs.current.get(pending.runId);
      if (trigger) {
        if (typeof trigger.scrollIntoView === "function") {
          trigger.scrollIntoView({ block: "nearest" });
        }
        trigger.focus();
        pendingFocus.current = null;
      }
    } else if (cardRef.current) {
      cardRef.current.focus();
      pendingFocus.current = null;
    }
  }, [expandedRuns, focusRequest, runIdsKey, loading]);
  return (
    <Card className="min-w-0" data-testid="storage-run-history" ref={cardRef} tabIndex={-1}>
      <CardHeader>
        <CardTitle className="text-base">{t("system:storageMaintenanceHistory")}</CardTitle>
      </CardHeader>
      <CardContent>
        <StorageRunHistoryContent
          runs={cleanupRuns}
          loading={loading}
          error={error}
          expandedRuns={expandedRuns}
          setExpandedRuns={setExpandedRuns}
          onContinue={onContinue}
          rememberTrigger={(runId, node) => {
            if (node) triggerRefs.current.set(runId, node);
            else triggerRefs.current.delete(runId);
          }}
        />
      </CardContent>
    </Card>
  );
}

function StorageRunHistoryContent({
  runs,
  loading,
  error,
  expandedRuns,
  setExpandedRuns,
  onContinue,
  rememberTrigger,
}: {
  runs: StorageMaintenanceRun[];
  loading: boolean;
  error?: string | null;
  expandedRuns: string[];
  setExpandedRuns: (value: string[]) => void;
  onContinue?: (runId: string) => void;
  rememberTrigger: (runId: string, node: HTMLElement | null) => void;
}) {
  const { t } = useTranslation();
  if (loading) {
    return (
      <div className="flex items-center gap-2 text-sm text-muted-foreground">
        <Spinner className="size-4" data-testid="storage-run-history-spinner" aria-hidden="true" />
        {t("system:storageHistoryLoading")}
      </div>
    );
  }
  if (error) {
    return (
      <div className="break-words text-sm text-destructive" data-testid="storage-run-history-error">
        {t("system:storageSectionUnavailable")}: {error}
      </div>
    );
  }
  if (runs.length === 0) {
    return <div className="text-sm text-muted-foreground">{t("system:storageHistoryEmpty")}</div>;
  }
  return (
    <Accordion type="multiple" value={expandedRuns} onValueChange={setExpandedRuns}>
      {runs.map((run) => (
        <StorageRunRow
          key={run.id}
          run={run}
          triggerRef={(node) => rememberTrigger(run.id, node)}
          onContinue={onContinue}
        />
      ))}
    </Accordion>
  );
}
