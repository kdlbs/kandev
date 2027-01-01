"use client";

import { useEffect, useRef, type RefObject } from "react";
import { Button } from "@kandev/ui/button";
import { IconAlertTriangle } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import type { TFunction } from "i18next";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import type { StorageBusyState } from "@/hooks/domains/system/use-storage-maintenance";
import { ReviewFooterActions, ReviewOutcomeResult } from "./storage-cleanup-review-result";
import { ReviewDialog, ReviewDrawer } from "./storage-cleanup-review-surface";
import { formatGigabytes } from "./storage-units";
import {
  buildStorageReviewOptions,
  type StorageReviewOption as ReviewOption,
  type StorageReviewOutcome as ReviewOutcome,
} from "./storage-review-options";
export { buildStorageReviewOptions };

export type StorageReviewOutcome = ReviewOutcome;
export type StorageReviewOption = ReviewOption;

export interface StorageCleanupReviewProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  options: StorageReviewOption[];
  selected: string[];
  onSelectionChange: (next: string[]) => void;
  policyDirty: boolean;
  invalidated: boolean;
  pending: boolean;
  outcome: StorageReviewOutcome;
  outcomeResult?: Record<string, unknown> | null;
  outcomeMessage?: string;
  outcomeSettingsSnapshot?: unknown;
  outcomeBusyPolicyEnabled?: boolean;
  outcomeCanContinue?: boolean;
  busy: StorageBusyState | null;
  isAdmin: boolean;
  onCancel: () => void;
  onConfirm: () => void;
  onForceConfirm: () => void;
  onAnalyze?: () => void;
  onContinue?: () => void;
  onViewHistory: () => void;
  onClose: () => void;
}

function ReviewOptionRow({
  option,
  checked,
  disabled,
  onToggle,
}: {
  option: StorageReviewOption;
  checked: boolean;
  disabled: boolean;
  onToggle: () => void;
}) {
  const { t } = useTranslation();
  const unavailable = Boolean(option.unavailableReason);
  const estimate = reviewEstimateLabel(option.estimate, t);
  return (
    <label
      className={`flex min-h-11 cursor-pointer items-start gap-3 rounded-md border p-3 max-md:min-h-11 ${
        disabled ? "cursor-not-allowed opacity-60" : ""
      }`}
      data-testid={`storage-review-row-${option.id}`}
    >
      <input
        type="checkbox"
        className="mt-0.5 size-4 shrink-0 accent-primary"
        checked={checked}
        disabled={disabled}
        onChange={onToggle}
        data-testid={`storage-review-option-${option.id}`}
      />
      <span className="flex min-w-0 flex-1 flex-col gap-0.5">
        <span className="flex min-w-0 flex-wrap items-baseline justify-between gap-2">
          <span className="min-w-0 break-words text-sm font-medium">{option.label}</span>
          <span
            className="shrink-0 text-xs text-muted-foreground"
            data-testid={`storage-review-estimate-${option.id}`}
          >
            {estimate}
          </span>
        </span>
        {option.withinLimit && (
          <span className="break-words text-xs text-muted-foreground">
            {t("system:storageGoCacheEligibleTrigger", {
              eligible: formatGigabytes(option.withinLimit.eligibleBytes),
              trigger: formatGigabytes(option.withinLimit.triggerBytes),
            })}
          </span>
        )}
        {!unavailable && !option.withinLimit && (
          <span className="break-words text-xs text-muted-foreground">{option.description}</span>
        )}
        {unavailable && option.unavailableReason && !option.withinLimit && (
          <span className="break-words text-xs text-muted-foreground">
            {option.unavailableReason}
          </span>
        )}
        {option.note && (
          <span className="break-words text-xs text-amber-700 dark:text-amber-400">
            {option.note}
          </span>
        )}
      </span>
    </label>
  );
}

function reviewEstimateLabel(estimate: ReviewOption["estimate"], t: TFunction): string {
  if (estimate.status === "measured") {
    return t("system:storageReviewEstimated", { size: formatGigabytes(estimate.bytes) });
  }
  if (estimate.status === "not_measured") return t("system:storageReviewNotMeasured");
  return t("system:storageReviewNoEstimate");
}

function ReviewNotice({ selected }: { selected: string[] }) {
  const { t } = useTranslation();
  if (!selected.includes("go_cache")) return null;
  return (
    <p
      className="flex items-start gap-1.5 text-xs text-amber-700 dark:text-amber-400"
      data-testid="storage-review-permanent-notice"
    >
      <IconAlertTriangle className="mt-0.5 size-4 shrink-0" aria-hidden="true" />
      <span>{t("system:storageReviewPermanentNotice")}</span>
    </p>
  );
}

function ReviewBusyBox({ busy, canForce }: { busy: StorageBusyState; canForce: boolean }) {
  const { t } = useTranslation();
  return (
    <div
      className="rounded-md border border-destructive/40 bg-destructive/5 p-3 text-xs"
      data-testid="storage-review-busy"
    >
      <p className="font-medium text-destructive">{t("system:storageBusyTitle")}</p>
      <p className="mt-1 text-muted-foreground">{t("system:storageBusyIntro")}</p>
      <ul className="mt-1 list-disc space-y-0.5 pl-5">
        {busy.resources.map((resource) => (
          <li key={resource.kind}>{resource.label}</li>
        ))}
      </ul>
      {canForce && <p className="mt-2 text-muted-foreground">{t("system:storageBusyForceHint")}</p>}
    </div>
  );
}

function ReviewBlockedAlert({ reason }: { reason: string }) {
  return (
    <p
      className="text-xs text-muted-foreground"
      role="alert"
      data-testid="storage-review-blocked-reason"
    >
      {reason}
    </p>
  );
}

function ReviewFooter({
  busy,
  outcome,
  outcomeCanContinue,
  blockedReason,
  selected,
  pending,
  submitDisabled,
  canForce,
  onClose,
  onViewHistory,
  onCancel,
  onForceConfirm,
  onContinue,
  onConfirm,
}: {
  busy: StorageBusyState | null;
  outcome: StorageReviewOutcome;
  outcomeCanContinue: boolean;
  blockedReason: string | null;
  selected: string[];
  pending: boolean;
  submitDisabled: boolean;
  canForce: boolean;
  onClose: () => void;
  onViewHistory: () => void;
  onCancel: () => void;
  onForceConfirm: () => void;
  onContinue?: () => void;
  onConfirm: () => void;
}) {
  return (
    <div
      className="flex min-w-0 flex-col gap-2 border-t p-4 max-md:pb-[calc(1rem+env(safe-area-inset-bottom))]"
      data-testid="storage-review-footer"
    >
      {busy && <ReviewBusyBox busy={busy} canForce={canForce} />}
      {blockedReason && !outcome && <ReviewBlockedAlert reason={blockedReason} />}
      {!outcome && <ReviewNotice selected={selected} />}
      <ReviewFooterActions
        outcome={outcome}
        outcomeCanContinue={outcomeCanContinue}
        pending={pending}
        submitDisabled={submitDisabled}
        canForce={canForce}
        busy={busy}
        onClose={onClose}
        onViewHistory={onViewHistory}
        onCancel={onCancel}
        onForceConfirm={onForceConfirm}
        onContinue={onContinue}
        onConfirm={onConfirm}
      />
    </div>
  );
}

function ReviewBody({
  options,
  selectedSet,
  locked,
  outcome,
  outcomeResult,
  outcomeMessage,
  outcomeSettingsSnapshot,
  outcomeBusyPolicyEnabled,
  outcomeCanContinue,
  onToggle,
  onAnalyze,
  footer,
  contentRef,
}: {
  options: StorageReviewOption[];
  selectedSet: Set<string>;
  locked: boolean;
  outcome: StorageReviewOutcome;
  outcomeResult?: Record<string, unknown> | null;
  outcomeMessage: string;
  outcomeSettingsSnapshot?: unknown;
  outcomeBusyPolicyEnabled: boolean;
  outcomeCanContinue: boolean;
  onToggle: (id: string) => void;
  onAnalyze?: () => void;
  footer: React.ReactNode;
  contentRef: RefObject<HTMLDivElement | null>;
}) {
  const { t } = useTranslation();
  return (
    <>
      {outcome ? (
        <ReviewOutcomeResult
          outcome={outcome}
          result={outcomeResult ?? null}
          message={outcomeMessage}
          settingsSnapshot={outcomeSettingsSnapshot}
          busyPolicyEnabled={outcomeBusyPolicyEnabled}
          canContinue={outcomeCanContinue}
        />
      ) : (
        <div
          className="min-h-0 flex-1 space-y-2 overflow-y-auto p-4"
          data-testid="storage-review-list"
          ref={contentRef}
        >
          {options.some((option) => option.estimate.status === "not_measured") && (
            <p className="text-xs text-muted-foreground" data-testid="storage-review-analyze-hint">
              {t("system:storageReviewAnalyzeHint")}{" "}
              <Button
                type="button"
                variant="link"
                className="h-auto min-h-0 p-0 text-xs"
                disabled={locked}
                onClick={onAnalyze}
                data-testid="storage-review-analyze"
              >
                {t("system:storageReviewAnalyze")}
              </Button>
            </p>
          )}
          {options.length === 0 ? (
            <p className="text-sm text-muted-foreground">{t("system:storageReviewNoOptions")}</p>
          ) : (
            options.map((option) => (
              <ReviewOptionRow
                key={option.id}
                option={option}
                checked={selectedSet.has(option.id)}
                disabled={locked || Boolean(option.unavailableReason)}
                onToggle={() => onToggle(option.id)}
              />
            ))
          )}
        </div>
      )}
      {footer}
    </>
  );
}

function reviewBlockedReason(
  t: TFunction,
  params: { isAdmin: boolean; invalidated: boolean; policyDirty: boolean; selectedCount: number },
): string | null {
  if (!params.isAdmin) return t("system:storageAdminOnly");
  if (params.invalidated) return t("system:storageReviewInvalidated");
  if (params.policyDirty) return t("system:storageReviewUnsavedPolicy");
  if (params.selectedCount === 0) return t("system:storageReviewNoSelection");
  return null;
}

function isReviewLocked(params: {
  pending: boolean;
  outcome: StorageReviewOutcome;
  busy: StorageBusyState | null;
  isAdmin: boolean;
  invalidated: boolean;
}): boolean {
  return (
    params.pending ||
    Boolean(params.outcome) ||
    Boolean(params.busy) ||
    !params.isAdmin ||
    params.invalidated
  );
}

function selectableSelectionCount(selected: string[], options: StorageReviewOption[]): number {
  return selected.filter((resource) =>
    options.some((option) => option.id === resource && !option.unavailableReason),
  ).length;
}

function canForceReviewSelection({
  selected,
  options,
  busy,
  isAdmin,
  pending,
  outcome,
  invalidated,
}: {
  selected: string[];
  options: StorageReviewOption[];
  busy: StorageBusyState | null;
  isAdmin: boolean;
  pending: boolean;
  outcome: StorageReviewOutcome;
  invalidated: boolean;
}): boolean {
  if (!busy?.forceAvailable || !isAdmin || pending || outcome || invalidated) return false;
  if (selected.length === 0 || selectableSelectionCount(selected, options) !== selected.length) {
    return false;
  }
  const busySelection = busy.resourceSelection ?? [];
  return (
    selected.length === busySelection.length &&
    selected.every((resource) => busySelection.includes(resource))
  );
}

function useReviewFocus(
  open: boolean,
  outcome: StorageReviewOutcome,
  contentRef: RefObject<HTMLDivElement | null>,
  resultHeadingRef: React.RefObject<HTMLHeadingElement | null>,
) {
  const priorOutcome = useRef<StorageReviewOutcome>(null);
  useEffect(() => {
    if (!open) return;
    if (outcome) {
      if (priorOutcome.current !== outcome) resultHeadingRef.current?.focus();
      priorOutcome.current = outcome;
      return;
    }
    priorOutcome.current = null;
    contentRef.current
      ?.querySelector<HTMLElement>('input[type="checkbox"]:not(:disabled)')
      ?.focus();
  }, [open, outcome]);
}

function reviewFormState(
  t: TFunction,
  props: Pick<
    StorageCleanupReviewProps,
    | "selected"
    | "options"
    | "pending"
    | "outcome"
    | "busy"
    | "isAdmin"
    | "invalidated"
    | "policyDirty"
  >,
) {
  const { selected, options, pending, outcome, busy, isAdmin, invalidated, policyDirty } = props;
  const selectedSet = new Set(selected);
  const locked = isReviewLocked({ pending, outcome, busy, isAdmin, invalidated });
  const selectableSelectedCount = selectableSelectionCount(selected, options);
  const submitDisabled = locked || policyDirty || selectableSelectedCount === 0;
  const canForce = canForceReviewSelection({
    selected,
    options,
    busy,
    isAdmin,
    pending,
    outcome,
    invalidated,
  });
  const blockedReason = reviewBlockedReason(t, {
    isAdmin,
    invalidated,
    policyDirty,
    selectedCount: selected.length,
  });
  return { selectedSet, locked, submitDisabled, canForce, blockedReason };
}

export function StorageCleanupReview({
  open,
  onOpenChange,
  options,
  selected,
  onSelectionChange,
  policyDirty,
  invalidated,
  pending,
  outcome,
  busy,
  isAdmin,
  onCancel,
  onConfirm,
  onForceConfirm,
  onAnalyze,
  onContinue,
  onViewHistory,
  onClose,
  outcomeResult,
  outcomeMessage = "",
  outcomeSettingsSnapshot,
  outcomeBusyPolicyEnabled = false,
  outcomeCanContinue = false,
}: StorageCleanupReviewProps) {
  const { t } = useTranslation();
  const { isMobile } = useResponsiveBreakpoint();
  const contentRef = useRef<HTMLDivElement | null>(null);
  const resultHeadingRef = useRef<HTMLHeadingElement | null>(null);
  useReviewFocus(open, outcome, contentRef, resultHeadingRef);
  const { selectedSet, locked, submitDisabled, canForce, blockedReason } = reviewFormState(t, {
    selected,
    options,
    pending,
    outcome,
    busy,
    isAdmin,
    invalidated,
    policyDirty,
  });
  const toggle = (id: string) => {
    if (locked) return;
    onSelectionChange(
      selectedSet.has(id) ? selected.filter((item) => item !== id) : [...selected, id],
    );
  };
  const footer = (
    <ReviewFooter
      busy={busy}
      outcome={outcome}
      outcomeCanContinue={outcomeCanContinue}
      blockedReason={blockedReason}
      selected={selected}
      pending={pending}
      submitDisabled={submitDisabled}
      canForce={canForce}
      onClose={onClose}
      onViewHistory={onViewHistory}
      onContinue={onContinue}
      onCancel={onCancel}
      onForceConfirm={onForceConfirm}
      onConfirm={onConfirm}
    />
  );
  const body = (
    <ReviewBody
      options={options}
      selectedSet={selectedSet}
      locked={locked}
      outcome={outcome}
      outcomeResult={outcomeResult}
      outcomeMessage={outcomeMessage}
      outcomeSettingsSnapshot={outcomeSettingsSnapshot}
      outcomeBusyPolicyEnabled={outcomeBusyPolicyEnabled}
      outcomeCanContinue={outcomeCanContinue}
      onToggle={toggle}
      onAnalyze={onAnalyze}
      footer={footer}
      contentRef={contentRef}
    />
  );
  const surfaceProps = {
    open,
    hasOutcome: outcome !== null,
    titleRef: resultHeadingRef,
    onOpenChange,
    onCancel,
  };
  if (isMobile) {
    return <ReviewDrawer {...surfaceProps}>{body}</ReviewDrawer>;
  }
  return <ReviewDialog {...surfaceProps}>{body}</ReviewDialog>;
}
