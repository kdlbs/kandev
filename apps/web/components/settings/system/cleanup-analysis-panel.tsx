"use client";

import { useRef, useState, type RefObject } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { Spinner } from "@kandev/ui/spinner";
import { IconLock } from "@tabler/icons-react";
import {
  CLEANUP_CATEGORY_ORDER,
  type CleanupAge,
  type CleanupCategoryId,
  type CleanupSelection,
  type DatabaseCleanupStatus,
} from "@/lib/types/database-cleanup";
import { formatDateTime } from "@/lib/i18n/formats";
import { formatBytes } from "@/lib/utils/format-bytes";
import { settingsActionClassName } from "@/components/settings/settings-control";
import {
  categoryLabel,
  canAnalyzeDraft,
  formatCleanupAge,
  scopeLabel,
  type CleanupAnalysisOutcome,
  type CleanupDraft,
} from "./cleanup-model";
import { CleanupCustomAgesDialog } from "./cleanup-custom-ages";
import { CategorySelection, PeriodAndScope } from "./cleanup-selection-controls";
import { RetentionSkippedItems, skippedTotal } from "./retention-shared";

const ANALYZING_KEY = "system:databaseCleanup.analyzing";
const TOOL_SKIP_LABEL = "system:toolPayload.skipReason";

export type CleanupAnalysisPanelProps = {
  status: DatabaseCleanupStatus | null;
  draft: CleanupSelection;
  onDraftChange: (next: CleanupDraft) => void;
  outcome: CleanupAnalysisOutcome;
  admin: boolean;
  offline: boolean;
  pending: boolean;
  hasRunResult: boolean;
  hasTerminalRun: boolean;
  analysisCancelId: string | null;
  onAnalyze: () => void;
  onCancelAnalysis: () => void;
  onOpenReview: () => void;
  reviewButtonRef: RefObject<HTMLButtonElement | null>;
};

function formatCutoff(cutoff: string | undefined, fallback: string): string {
  if (!cutoff) return fallback;
  const date = new Date(cutoff);
  if (Number.isNaN(date.getTime())) return cutoff;
  return formatDateTime(date, { dateStyle: "short", timeStyle: "short" });
}

function analysisMessageKey(kind: CleanupAnalysisOutcome["kind"]): string | null {
  switch (kind) {
    case "awaiting":
    case "running":
      return ANALYZING_KEY;
    case "selection_changed":
      return "system:databaseCleanup.selectionChanged";
    case "partial":
      return "system:databaseCleanup.partial";
    case "stale":
      return "system:databaseCleanup.stale";
    case "expired":
      return "system:databaseCleanup.expired";
    case "cancelled":
      return "system:databaseCleanup.interrupted";
    case "failed":
      return "system:databaseCleanup.failed";
    case "consumed":
      return "system:databaseCleanup.consumed";
    case "empty":
      return "system:databaseCleanup.empty";
    case "none":
      return "system:databaseCleanup.notAnalyzed";
    default:
      return null;
  }
}

function ChangePeriodButton() {
  const { t } = useTranslation();
  return (
    <Button
      variant="outline"
      size="sm"
      className={settingsActionClassName("cursor-pointer")}
      onClick={() => document.getElementById("database-cleanup-period")?.focus()}
      data-testid="database-cleanup-change-period"
    >
      {t("system:databaseCleanup.changePeriod")}
    </Button>
  );
}

function CustomAgesTrigger({ age, onOpenCustom }: { age: CleanupAge; onOpenCustom: () => void }) {
  const { t } = useTranslation();
  return (
    <button
      type="button"
      className="flex min-h-7 cursor-pointer items-center gap-1.5 text-sm text-muted-foreground hover:text-foreground max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
      onClick={onOpenCustom}
      data-testid="database-cleanup-custom-ages-trigger"
    >
      {t("system:databaseCleanup.customAgesTrigger", { age: formatCleanupAge(age, t) })}
    </button>
  );
}

function canStartAnalysis({
  admin,
  status,
  offline,
  pending,
  analyzing,
  draft,
}: {
  admin: boolean;
  status: DatabaseCleanupStatus | null;
  offline: boolean;
  pending: boolean;
  analyzing: boolean;
  draft: CleanupSelection;
}) {
  if (!admin || offline || pending || analyzing || !status?.supported) return false;
  if (status.active?.state === "running") return false;
  return canAnalyzeDraft(draft, status.capabilities);
}

function draftWithCustomAges(draft: CleanupDraft, ages: Record<CleanupCategoryId, CleanupAge>) {
  return {
    ...draft,
    categories: CLEANUP_CATEGORY_ORDER.map((id) => ({
      id,
      enabled: draft.categories.find((category) => category.id === id)?.enabled ?? false,
      age: { ...ages[id] },
    })),
  };
}

function AnalysisMessage({ outcome }: { outcome: CleanupAnalysisOutcome }) {
  const { t } = useTranslation();
  const key = analysisMessageKey(outcome.kind);
  if (!key) return null;
  return (
    <div className="flex flex-wrap items-center gap-2">
      <p
        role="status"
        className="min-w-0 break-words text-sm text-muted-foreground"
        data-testid="database-cleanup-analysis-state"
        data-state={outcome.kind}
      >
        {t(key, { checked: outcome.checked })}
      </p>
      {outcome.kind === "empty" && <ChangePeriodButton />}
    </div>
  );
}

function EstimateDetailRow({
  id,
  outcome,
}: {
  id: (typeof CLEANUP_CATEGORY_ORDER)[number];
  outcome: CleanupAnalysisOutcome;
}) {
  const { t } = useTranslation();
  const estimate = outcome.estimates[id];
  if (!estimate) return null;
  const skipped = skippedTotal(estimate.skipped);
  return (
    <div className="space-y-0.5" data-testid={`database-cleanup-estimate-${id}`}>
      <p className="font-medium text-foreground">{categoryLabel(id, t)}</p>
      <p>
        {t("system:databaseCleanup.categoryEstimateDetails", {
          age: formatCleanupAge(estimate.age, t),
          cutoff: formatCutoff(estimate.cutoff, t("system:databaseCleanup.updatedUnknown")),
          rows: estimate.rows,
          logical: formatBytes(estimate.logical_removal_bytes),
          allocated: formatBytes(estimate.allocated_bytes),
          external: formatBytes(estimate.external_storage_bytes),
        })}
      </p>
      {!estimate.complete && <p>{t("system:databaseCleanup.categoryIncomplete")}</p>}
      {skipped > 0 && estimate.skipped && (
        <RetentionSkippedItems skipped={estimate.skipped} labelKey={TOOL_SKIP_LABEL} />
      )}
    </div>
  );
}

function CategoryEstimateDetails({
  outcome,
  draft,
}: {
  outcome: CleanupAnalysisOutcome;
  draft: CleanupSelection;
}) {
  const { t } = useTranslation();
  const operation = outcome.operation;
  if (!operation) return null;
  const entries = CLEANUP_CATEGORY_ORDER.filter((id) => outcome.estimates[id]?.enabled);
  const skipped = skippedTotal(operation.skipped);
  return (
    <details
      className="text-xs text-muted-foreground"
      data-testid="database-cleanup-analysis-details"
    >
      <summary className="cursor-pointer py-2 max-md:min-h-11 [@media(pointer:coarse)]:min-h-11">
        {t("system:databaseCleanup.analysisDetails")}
      </summary>
      <div className="space-y-2">
        <p>
          {t("system:databaseCleanup.analysisScopeLine", {
            scope: scopeLabel(operation.scope ?? draft.scope, t),
            checked: outcome.checked,
          })}
        </p>
        {entries.map((id) => (
          <EstimateDetailRow key={id} id={id} outcome={outcome} />
        ))}
        {skipped > 0 && operation.skipped && (
          <div>
            <p>{t("system:databaseCleanup.skipped", { count: skipped })}</p>
            <RetentionSkippedItems skipped={operation.skipped} labelKey={TOOL_SKIP_LABEL} />
          </div>
        )}
      </div>
    </details>
  );
}

function RunningRow({
  outcome,
  analysisCancelId,
  pending,
  onCancelAnalysis,
}: {
  outcome: CleanupAnalysisOutcome;
  analysisCancelId: string | null;
  pending: boolean;
  onCancelAnalysis: () => void;
}) {
  const { t } = useTranslation();
  return (
    <div className="flex flex-wrap items-center gap-2 text-sm">
      <Spinner className="size-4" aria-hidden="true" />
      <span data-testid="database-cleanup-analysis-state" data-state={outcome.kind}>
        {t(ANALYZING_KEY)}
      </span>
      <span className="text-muted-foreground" data-testid="database-cleanup-analysis-checked">
        {t("system:databaseCleanup.checkedCount", { checked: outcome.checked })}
      </span>
      {analysisCancelId && !pending && (
        <Button
          variant="outline"
          size="sm"
          className={settingsActionClassName("cursor-pointer")}
          onClick={onCancelAnalysis}
          data-testid="database-cleanup-cancel-analysis"
        >
          {t("system:databaseCleanup.cancelAnalysis")}
        </Button>
      )}
    </div>
  );
}

function AnalyzeAction({
  analyzing,
  hasTerminalRun,
  outcome,
  canAnalyze,
  label,
  onAnalyze,
}: {
  analyzing: boolean;
  hasTerminalRun: boolean;
  outcome: CleanupAnalysisOutcome;
  canAnalyze: boolean;
  label: string;
  onAnalyze: () => void;
}) {
  if (analyzing || hasTerminalRun || outcome.kind === "ready") return null;
  return (
    <Button
      variant="outline"
      className={settingsActionClassName("w-full cursor-pointer sm:w-auto")}
      disabled={!canAnalyze}
      onClick={onAnalyze}
      data-testid="database-cleanup-analyze"
    >
      {label}
    </Button>
  );
}

function ReviewActions({
  outcome,
  offline,
  disabled,
  pending,
  onOpenReview,
  reviewButtonRef,
}: {
  outcome: CleanupAnalysisOutcome;
  offline: boolean;
  disabled: boolean;
  pending: boolean;
  onOpenReview: () => void;
  reviewButtonRef: RefObject<HTMLButtonElement | null>;
}) {
  const { t } = useTranslation();
  const ready = outcome.kind === "ready";
  const canReview = ready && !offline && !disabled && !pending;
  if (!ready) {
    return (
      <div className="flex flex-wrap items-center gap-2">
        <Button
          ref={reviewButtonRef}
          className={settingsActionClassName("cursor-pointer")}
          disabled
          data-testid="database-cleanup-review"
        >
          {t("system:databaseCleanup.reviewCleanup")}
        </Button>
        <span className="text-xs text-muted-foreground">
          {t("system:databaseCleanup.reviewNeedsFresh")}
        </span>
      </div>
    );
  }
  return (
    <div className="flex flex-col gap-3 rounded-md border px-3 py-3 sm:flex-row sm:items-center sm:justify-between">
      <div className="min-w-0">
        <p className="text-base font-semibold" data-testid="database-cleanup-selected-estimate">
          {t("system:databaseCleanup.selectedEstimate", {
            size: formatBytes(outcome.selectedBytes),
          })}
        </p>
        <p className="text-xs text-muted-foreground">
          {t("system:databaseCleanup.selectedItems", { count: outcome.totalRows })}
        </p>
      </div>
      <Button
        ref={reviewButtonRef}
        className={settingsActionClassName("w-full cursor-pointer sm:w-auto")}
        disabled={!canReview}
        onClick={onOpenReview}
        data-testid="database-cleanup-review"
      >
        {t("system:databaseCleanup.reviewCleanup")}
      </Button>
    </div>
  );
}

function AnalysisOutcomeRow({
  outcome,
  draft,
  offline,
  disabled,
  analysisCancelId,
  pending,
  hasRunResult,
  onCancelAnalysis,
  onOpenReview,
  reviewButtonRef,
}: {
  outcome: CleanupAnalysisOutcome;
  draft: CleanupSelection;
  offline: boolean;
  disabled: boolean;
  analysisCancelId: string | null;
  pending: boolean;
  hasRunResult: boolean;
  onCancelAnalysis: () => void;
  onOpenReview: () => void;
  reviewButtonRef: RefObject<HTMLButtonElement | null>;
}) {
  const running = outcome.kind === "running" || outcome.kind === "awaiting";
  return (
    <div className="space-y-2" data-testid="database-cleanup-analysis" aria-live="polite">
      {running && (
        <RunningRow
          outcome={outcome}
          analysisCancelId={analysisCancelId}
          pending={pending}
          onCancelAnalysis={onCancelAnalysis}
        />
      )}
      {!running && outcome.kind !== "ready" && <AnalysisMessage outcome={outcome} />}
      {!hasRunResult && (
        <ReviewActions
          outcome={outcome}
          offline={offline}
          disabled={disabled}
          pending={pending}
          onOpenReview={onOpenReview}
          reviewButtonRef={reviewButtonRef}
        />
      )}
      <CategoryEstimateDetails outcome={outcome} draft={draft} />
    </div>
  );
}

function SelectionIntro({
  draft,
  status,
  outcome,
  onDraftChange,
  onOpenCustom,
}: {
  draft: CleanupSelection;
  status: DatabaseCleanupStatus | null;
  outcome: CleanupAnalysisOutcome;
  onDraftChange: (next: CleanupDraft) => void;
  onOpenCustom: () => void;
}) {
  const { t } = useTranslation();
  const supported = status?.supported === true;
  return (
    <>
      <PeriodAndScope
        draft={draft}
        onDraftChange={onDraftChange}
        onOpenCustom={onOpenCustom}
        disabled={!supported}
      />
      {draft.scope === "inactive" && (
        <p
          role="note"
          className="rounded-md border border-amber-500/40 bg-amber-500/10 px-3 py-2 text-xs"
          data-testid="database-cleanup-inactive-warning"
        >
          {t("system:databaseCleanup.inactiveWarning")}
        </p>
      )}
      <CategorySelection
        status={status}
        draft={draft}
        outcome={outcome}
        disabled={!supported}
        onDraftChange={onDraftChange}
      />
    </>
  );
}

export function CleanupAnalysisPanel({
  status,
  draft,
  onDraftChange,
  outcome,
  admin,
  offline,
  pending,
  hasRunResult,
  hasTerminalRun,
  analysisCancelId,
  onAnalyze,
  onCancelAnalysis,
  onOpenReview,
  reviewButtonRef,
}: CleanupAnalysisPanelProps) {
  const { t } = useTranslation();
  const [customOpen, setCustomOpen] = useState(false);
  const customAgesTriggerRef = useRef<HTMLButtonElement>(null);
  const supported = status?.supported === true;
  const analyzing = outcome.kind === "running" || outcome.kind === "awaiting";
  const canAnalyze = canStartAnalysis({ admin, status, offline, pending, analyzing, draft });
  const analyzeLabel =
    outcome.kind === "none" || outcome.kind === "awaiting"
      ? t("system:databaseCleanup.analyze")
      : t("system:databaseCleanup.analyzeAgain");
  const openCustom = () => setCustomOpen(true);
  return (
    <section className="space-y-3 border-t pt-4" aria-labelledby="database-cleanup-cleanup-heading">
      <h4 id="database-cleanup-cleanup-heading" className="text-sm font-semibold">
        {t("system:databaseCleanup.cleanupOldDetails")}
      </h4>
      <SelectionIntro
        draft={draft}
        status={status}
        outcome={outcome}
        onDraftChange={onDraftChange}
        onOpenCustom={openCustom}
      />
      <CustomAgesTrigger age={draft.age} onOpenCustom={openCustom} />
      <AnalyzeAction
        analyzing={analyzing}
        hasTerminalRun={hasTerminalRun}
        outcome={outcome}
        canAnalyze={canAnalyze}
        label={analyzeLabel}
        onAnalyze={onAnalyze}
      />
      <div className="flex items-start gap-1.5 text-xs text-muted-foreground">
        <IconLock className="mt-0.5 h-3.5 w-3.5 shrink-0" />
        <p>{t("system:databaseCleanup.alwaysKept")}</p>
      </div>
      <AnalysisOutcomeRow
        outcome={outcome}
        draft={draft}
        offline={offline}
        disabled={pending || !admin || !supported || offline}
        analysisCancelId={analysisCancelId}
        pending={pending}
        hasRunResult={hasRunResult}
        onCancelAnalysis={onCancelAnalysis}
        onOpenReview={onOpenReview}
        reviewButtonRef={reviewButtonRef}
      />
      <CleanupCustomAgesDialog
        open={customOpen}
        onOpenChange={setCustomOpen}
        draft={draft}
        returnFocusRef={customAgesTriggerRef}
        onApply={(ages) => onDraftChange(draftWithCustomAges(draft, ages))}
      />
    </section>
  );
}
