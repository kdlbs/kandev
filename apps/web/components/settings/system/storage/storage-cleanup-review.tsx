"use client";

import { useEffect, useRef, type RefObject } from "react";
import { Button } from "@kandev/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@kandev/ui/dialog";
import {
  Drawer,
  DrawerContent,
  DrawerDescription,
  DrawerHeader,
  DrawerTitle,
} from "@kandev/ui/drawer";
import { IconAlertTriangle, IconX } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import type { TFunction } from "i18next";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import type { StorageBusyState } from "@/hooks/domains/system/use-storage-maintenance";
import { ReviewFooterActions, ReviewOutcomeResult } from "./storage-cleanup-review-result";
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
  onToggle,
  onAnalyze,
  footer,
  contentRef,
  resultHeadingRef,
}: {
  options: StorageReviewOption[];
  selectedSet: Set<string>;
  locked: boolean;
  outcome: StorageReviewOutcome;
  outcomeResult?: Record<string, unknown> | null;
  outcomeMessage: string;
  outcomeSettingsSnapshot?: unknown;
  outcomeBusyPolicyEnabled: boolean;
  onToggle: (id: string) => void;
  onAnalyze?: () => void;
  footer: React.ReactNode;
  contentRef: RefObject<HTMLDivElement | null>;
  resultHeadingRef: React.RefObject<HTMLHeadingElement | null>;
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
          headingRef={resultHeadingRef}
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

function ReviewCloseButton({ onCancel }: { onCancel: () => void }) {
  const { t } = useTranslation();
  return (
    <Button
      type="button"
      variant="ghost"
      size="icon-sm"
      className="h-7 w-7 shrink-0 max-md:h-11 max-md:w-11 [@media(pointer:coarse)]:h-11 [@media(pointer:coarse)]:w-11"
      onClick={onCancel}
      aria-label={t("common:close")}
      data-testid="storage-review-close-icon"
    >
      <IconX className="size-4" aria-hidden="true" />
    </Button>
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

function ReviewDrawer({
  open,
  onOpenChange,
  onCancel,
  children,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onCancel: () => void;
  children: React.ReactNode;
}) {
  const { t } = useTranslation();
  return (
    <Drawer open={open} onOpenChange={(next) => (!next ? onOpenChange(false) : undefined)}>
      <DrawerContent
        data-testid="storage-review-drawer"
        className="flex max-h-[88dvh] flex-col gap-0 overflow-hidden p-0"
      >
        <DrawerHeader className="flex shrink-0 flex-row items-center justify-between border-b p-4 text-left">
          <DrawerTitle data-testid="storage-review-title">
            {t("system:storageReviewTitle")}
          </DrawerTitle>
          <DrawerDescription className="sr-only">
            {t("system:storageReviewDescription")}
          </DrawerDescription>
          <ReviewCloseButton onCancel={onCancel} />
        </DrawerHeader>
        {children}
      </DrawerContent>
    </Drawer>
  );
}

function ReviewDialog({
  open,
  onOpenChange,
  onCancel,
  children,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onCancel: () => void;
  children: React.ReactNode;
}) {
  const { t } = useTranslation();
  return (
    <Dialog open={open} onOpenChange={(next) => (!next ? onOpenChange(false) : undefined)}>
      <DialogContent
        showCloseButton={false}
        data-testid="storage-review-dialog"
        className="flex max-h-[min(82vh,40rem)] w-full max-w-[calc(100vw-2rem)] flex-col gap-0 overflow-hidden p-0 sm:max-w-xl"
      >
        <DialogHeader className="flex shrink-0 flex-row items-center justify-between border-b p-4 text-left">
          <div className="min-w-0">
            <DialogTitle data-testid="storage-review-title">
              {t("system:storageReviewTitle")}
            </DialogTitle>
            <DialogDescription>{t("system:storageReviewDescription")}</DialogDescription>
          </div>
          <ReviewCloseButton onCancel={onCancel} />
        </DialogHeader>
        {children}
      </DialogContent>
    </Dialog>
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
      onToggle={toggle}
      onAnalyze={onAnalyze}
      footer={footer}
      contentRef={contentRef}
      resultHeadingRef={resultHeadingRef}
    />
  );
  if (isMobile) {
    return (
      <ReviewDrawer open={open} onOpenChange={onOpenChange} onCancel={onCancel}>
        {body}
      </ReviewDrawer>
    );
  }
  return (
    <ReviewDialog open={open} onOpenChange={onOpenChange} onCancel={onCancel}>
      {body}
    </ReviewDialog>
  );
}
