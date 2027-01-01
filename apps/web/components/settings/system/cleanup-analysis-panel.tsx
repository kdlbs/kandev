"use client";

import { useRef, useState, type RefObject } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { Spinner } from "@kandev/ui/spinner";
import { IconChevronDown, IconChevronRight } from "@tabler/icons-react";
import {
  CLEANUP_CATEGORY_ORDER,
  type CleanupAge,
  type CleanupCategoryId,
  type CleanupSelection,
  type DatabaseCleanupStatus,
} from "@/lib/types/database-cleanup";
import { formatBytes } from "@/lib/utils/format-bytes";
import { settingsActionClassName } from "@/components/settings/settings-control";
import {
  canAnalyzeDraft,
  formatCleanupAge,
  optionsSummary,
  type CleanupAnalysisOutcome,
  type CleanupDraft,
} from "./cleanup-model";
import { CleanupCustomAgesDialog } from "./cleanup-custom-ages";
import { CategorySelection, PeriodSelect, ScopeSelect } from "./cleanup-selection-controls";

const PRIMARY_CLASS = settingsActionClassName("w-full cursor-pointer sm:w-auto");
const TEXT_BUTTON_CLASS =
  "flex min-h-7 cursor-pointer items-center gap-1 text-sm text-muted-foreground hover:text-foreground max-md:min-h-11 [@media(pointer:coarse)]:min-h-11";

export type CleanupAnalysisPanelProps = {
  status: DatabaseCleanupStatus | null;
  draft: CleanupSelection;
  onDraftChange: (next: CleanupDraft) => void;
  outcome: CleanupAnalysisOutcome;
  admin: boolean;
  offline: boolean;
  pending: boolean;
  /** A run was accepted and the estimate shown is no longer actionable. */
  runAccepted: boolean;
  analysisCancelId: string | null;
  onAnalyze: () => void;
  onCancelAnalysis: () => void;
  onOpenReview: () => void;
  reviewButtonRef: RefObject<HTMLButtonElement | null>;
};

function analysisMessageKey(kind: CleanupAnalysisOutcome["kind"]): string | null {
  switch (kind) {
    case "selection_changed":
      return "system:databaseCleanup.selectionChanged";
    case "partial":
      return "system:databaseCleanup.partial";
    case "stale":
    case "expired":
      return "system:databaseCleanup.stale";
    case "cancelled":
      return "system:databaseCleanup.interrupted";
    case "failed":
      return "system:databaseCleanup.failed";
    case "empty":
      return "system:databaseCleanup.empty";
    default:
      return null;
  }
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

type ActionSlotProps = Pick<
  CleanupAnalysisPanelProps,
  | "outcome"
  | "offline"
  | "pending"
  | "runAccepted"
  | "analysisCancelId"
  | "onAnalyze"
  | "onCancelAnalysis"
  | "onOpenReview"
  | "reviewButtonRef"
> & { canAnalyze: boolean };

function CheckingSlot({ outcome, analysisCancelId, pending, onCancelAnalysis }: ActionSlotProps) {
  const { t } = useTranslation();
  return (
    <>
      <Spinner className="size-4" aria-hidden="true" />
      <span data-testid="database-cleanup-analysis-state" data-state={outcome.kind}>
        {t("system:databaseCleanup.analyzing")}
      </span>
      <span
        className="tabular-nums text-muted-foreground"
        data-testid="database-cleanup-analysis-checked"
      >
        {t("system:databaseCleanup.checkedCount", { checked: outcome.checked })}
      </span>
      {analysisCancelId && !pending && (
        <Button
          variant="outline"
          className={PRIMARY_CLASS}
          onClick={onCancelAnalysis}
          data-testid="database-cleanup-cancel-analysis"
        >
          {t("system:databaseCleanup.cancelAnalysis")}
        </Button>
      )}
    </>
  );
}

function ReadySlot({ outcome, offline, pending, onOpenReview, reviewButtonRef }: ActionSlotProps) {
  const { t } = useTranslation();
  return (
    <>
      <span className="tabular-nums" data-testid="database-cleanup-selected-estimate">
        {t("system:databaseCleanup.selectedEstimate", {
          size: formatBytes(outcome.selectedBytes),
        })}
      </span>
      <Button
        ref={reviewButtonRef}
        className={PRIMARY_CLASS}
        disabled={offline || pending}
        onClick={onOpenReview}
        data-testid="database-cleanup-review"
      >
        {t("system:databaseCleanup.reviewCleanup")}
      </Button>
    </>
  );
}

function CheckSlot({ outcome, canAnalyze, onAnalyze }: ActionSlotProps) {
  const { t } = useTranslation();
  const messageKey = analysisMessageKey(outcome.kind);
  return (
    <>
      {messageKey && (
        <p
          role="status"
          className="min-w-0 break-words text-muted-foreground"
          data-testid="database-cleanup-analysis-state"
          data-state={outcome.kind}
        >
          {t(messageKey, { checked: outcome.checked })}
        </p>
      )}
      <Button
        className={PRIMARY_CLASS}
        disabled={!canAnalyze}
        onClick={onAnalyze}
        data-testid="database-cleanup-analyze"
      >
        {t(messageKey ? "system:databaseCleanup.analyzeAgain" : "system:databaseCleanup.analyze")}
      </Button>
    </>
  );
}

function ActionSlot(props: ActionSlotProps) {
  const { kind } = props.outcome;
  let Slot = CheckSlot;
  if (kind === "running" || kind === "awaiting") Slot = CheckingSlot;
  else if (kind === "ready" && !props.runAccepted) Slot = ReadySlot;
  return (
    <div
      className="flex min-w-0 flex-col gap-2 text-sm sm:flex-row sm:flex-wrap sm:items-center sm:justify-end"
      data-testid="database-cleanup-analysis"
      aria-live="polite"
    >
      <Slot {...props} />
    </div>
  );
}

type OptionsProps = Pick<
  CleanupAnalysisPanelProps,
  "status" | "draft" | "outcome" | "onDraftChange"
> & { onOpenCustom: () => void };

function CleanupOptions({ status, draft, outcome, onDraftChange, onOpenCustom }: OptionsProps) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  const supported = status?.supported === true;
  const summary = optionsSummary(draft, t);
  const Chevron = open ? IconChevronDown : IconChevronRight;
  return (
    <div className="space-y-2">
      <button
        type="button"
        className={TEXT_BUTTON_CLASS}
        aria-expanded={open}
        onClick={() => setOpen((value) => !value)}
        data-testid="database-cleanup-options-toggle"
      >
        <Chevron className="h-4 w-4 shrink-0" aria-hidden="true" />
        <span className="min-w-0 break-words text-left">
          {summary
            ? t("system:databaseCleanup.optionsChanged", { summary })
            : t("system:databaseCleanup.options")}
        </span>
      </button>
      {open && (
        <div className="space-y-3 pl-5" data-testid="database-cleanup-options">
          <div className="flex flex-col gap-2 sm:flex-row sm:flex-wrap sm:items-end sm:gap-4">
            <ScopeSelect draft={draft} onDraftChange={onDraftChange} disabled={!supported} />
            <CustomAgesTrigger age={draft.age} onOpenCustom={onOpenCustom} />
          </div>
          <CategorySelection
            status={status}
            draft={draft}
            outcome={outcome}
            disabled={!supported}
            onDraftChange={onDraftChange}
          />
        </div>
      )}
    </div>
  );
}

function CustomAgesTrigger({ age, onOpenCustom }: { age: CleanupAge; onOpenCustom: () => void }) {
  const { t } = useTranslation();
  return (
    <button
      type="button"
      className={`${TEXT_BUTTON_CLASS} underline underline-offset-4`}
      onClick={onOpenCustom}
      data-testid="database-cleanup-custom-ages-trigger"
    >
      {t("system:databaseCleanup.customAgesTrigger", { age: formatCleanupAge(age, t) })}
    </button>
  );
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

export function CleanupAnalysisPanel({
  status,
  draft,
  onDraftChange,
  outcome,
  admin,
  offline,
  pending,
  runAccepted,
  analysisCancelId,
  onAnalyze,
  onCancelAnalysis,
  onOpenReview,
  reviewButtonRef,
}: CleanupAnalysisPanelProps) {
  const { t } = useTranslation();
  const [customOpen, setCustomOpen] = useState(false);
  const customAgesTriggerRef = useRef<HTMLButtonElement>(null);
  const analyzing = outcome.kind === "running" || outcome.kind === "awaiting";
  const canAnalyze = canStartAnalysis({ admin, status, offline, pending, analyzing, draft });
  return (
    <section className="space-y-3" aria-labelledby="database-cleanup-cleanup-heading">
      <div>
        <h4 id="database-cleanup-cleanup-heading" className="text-sm font-semibold">
          {t("system:databaseCleanup.cleanupOldDetails")}
        </h4>
        <p className="break-words text-sm text-muted-foreground">
          {t("system:databaseCleanup.alwaysKept")}
        </p>
      </div>
      <div className="flex flex-col gap-3 sm:flex-row sm:flex-wrap sm:items-end sm:justify-between">
        <PeriodSelect
          draft={draft}
          onDraftChange={onDraftChange}
          onOpenCustom={() => setCustomOpen(true)}
          disabled={status?.supported !== true}
        />
        <ActionSlot
          outcome={outcome}
          offline={offline}
          pending={pending || !admin}
          runAccepted={runAccepted}
          analysisCancelId={analysisCancelId}
          canAnalyze={canAnalyze}
          onAnalyze={onAnalyze}
          onCancelAnalysis={onCancelAnalysis}
          onOpenReview={onOpenReview}
          reviewButtonRef={reviewButtonRef}
        />
      </div>
      <CleanupOptions
        status={status}
        draft={draft}
        outcome={outcome}
        onDraftChange={onDraftChange}
        onOpenCustom={() => setCustomOpen(true)}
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
