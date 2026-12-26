"use client";

import {
  useEffect,
  useMemo,
  useRef,
  useState,
  type Dispatch,
  type MutableRefObject,
  type SetStateAction,
} from "react";
import { useTranslation } from "react-i18next";
import type { StorageCapabilities, StorageMaintenanceSettings } from "@/lib/types/system";
import { storageRunSummary } from "./storage-run-summary";
import {
  buildStorageReviewOptions,
  type StorageReviewOption,
  type StorageReviewOutcome,
} from "./storage-review-options";
import type { StorageMaintenanceController } from "./storage-maintenance-controller";

interface ReviewState {
  open: boolean;
  selected: string[];
  acceptedSelection: string[];
  snapshotSettings: string;
  snapshotCapabilities: string;
  invalidated: boolean;
  pending: boolean;
  outcome: StorageReviewOutcome;
  previousJobId: string | null;
}

const CLOSED_REVIEW: ReviewState = {
  open: false,
  selected: [],
  acceptedSelection: [],
  snapshotSettings: "",
  snapshotCapabilities: "",
  invalidated: false,
  pending: false,
  outcome: null,
  previousJobId: null,
};

function normalizeResources(resources: string[]): string[] {
  return Array.from(new Set(resources.map((value) => value.trim()).filter(Boolean)));
}

function sameResourceSet(left: string[], right: string[]): boolean {
  if (left.length !== right.length) return false;
  const rightSet = new Set(right);
  return left.every((value) => rightSet.has(value));
}

function isSelectableReviewSelection(resources: string[], options: StorageReviewOption[]): boolean {
  return (
    resources.length > 0 &&
    resources.every((id) => options.some((option) => option.id === id && !option.unavailableReason))
  );
}

function initialReviewSelection(
  resources: string[] | undefined,
  options: StorageReviewOption[],
): string[] {
  if (resources && resources.length > 0) {
    return normalizeResources(resources).filter((id) =>
      options.some((option) => option.id === id && !option.unavailableReason),
    );
  }
  const hasGoCache = options.some(
    (option) => option.id === "go_cache" && !option.unavailableReason,
  );
  return hasGoCache ? ["go_cache"] : [];
}

function activeElementOrNull(): HTMLElement | null {
  return typeof document !== "undefined" && document.activeElement instanceof HTMLElement
    ? document.activeElement
    : null;
}

function reviewInputsChanged(
  review: ReviewState,
  settings: StorageMaintenanceSettings,
  capabilities: StorageCapabilities,
): boolean {
  return (
    JSON.stringify(settings) !== review.snapshotSettings ||
    JSON.stringify(capabilities) !== review.snapshotCapabilities
  );
}

function useReviewLifecycle({
  controller,
  review,
  setReview,
  savedSettings,
  capabilities,
  reviewOptions,
}: {
  controller: StorageMaintenanceController;
  review: ReviewState;
  setReview: Dispatch<SetStateAction<ReviewState>>;
  savedSettings: StorageMaintenanceSettings | null;
  capabilities: StorageCapabilities | null;
  reviewOptions: StorageReviewOption[];
}) {
  useEffect(() => {
    if (!review.open || !savedSettings || !capabilities) return;
    if (review.invalidated || !reviewInputsChanged(review, savedSettings, capabilities)) return;
    if (!review.pending && controller.busy) controller.clearBusy?.();
    setReview((current) =>
      current.open
        ? {
            ...current,
            invalidated: true,
            selected: current.pending ? current.selected : [],
          }
        : current,
    );
  }, [controller.busy, controller.clearBusy, review, savedSettings, capabilities, setReview]);

  useEffect(() => {
    if (!review.open || review.pending) return;
    const selectable = new Set(
      reviewOptions.filter((option) => !option.unavailableReason).map((option) => option.id),
    );
    const selectionChanged = review.selected.some((id) => !selectable.has(id));
    const busySelection = normalizeResources(controller.busy?.resourceSelection ?? []);
    const staleBusyApproval =
      Boolean(controller.busy) &&
      (selectionChanged ||
        busySelection.length === 0 ||
        busySelection.some((id) => !selectable.has(id)));
    if (selectionChanged) {
      setReview((current) => {
        if (!current.open || current.pending) return current;
        const selected = current.selected.filter((id) => selectable.has(id));
        return selected.length === current.selected.length ? current : { ...current, selected };
      });
    }
    if (staleBusyApproval) controller.clearBusy?.();
  }, [
    controller.busy,
    controller.clearBusy,
    review.open,
    review.pending,
    review.selected,
    reviewOptions,
    setReview,
  ]);
}

function useReviewPanel({
  controller,
  savedSettings,
  capabilities,
  policyDirty,
  validationIssues,
  isAdmin,
  reviewOptions,
}: {
  controller: StorageMaintenanceController;
  savedSettings: StorageMaintenanceSettings | null;
  capabilities: StorageCapabilities | null;
  policyDirty: boolean;
  validationIssues: unknown[];
  isAdmin: boolean;
  reviewOptions: StorageReviewOption[];
}) {
  const [review, setReview] = useState<ReviewState>(CLOSED_REVIEW);
  const submittingRef = useRef(false);
  const reviewInvoker = useRef<HTMLElement | null>(null);
  const reviewInvokerFocusId = useRef<string | null>(null);

  const openReview = (resources?: string[], invoker?: HTMLElement | null) => {
    if (!savedSettings || !capabilities || policyDirty || validationIssues.length > 0) return;
    if (!isAdmin || controller.pendingAction) return;
    submittingRef.current = false;
    const reviewElement = invoker ?? activeElementOrNull();
    reviewInvoker.current = reviewElement;
    reviewInvokerFocusId.current = reviewElement?.getAttribute("data-storage-focus-id") ?? null;
    setReview({
      open: true,
      selected: initialReviewSelection(resources, reviewOptions),
      acceptedSelection: [],
      snapshotSettings: JSON.stringify(savedSettings),
      snapshotCapabilities: JSON.stringify(capabilities),
      invalidated: false,
      pending: false,
      outcome: null,
      previousJobId: controller.cleanupJob?.id ?? null,
    });
  };

  const closeReview = (options?: { restoreFocus?: boolean }) => {
    const invoker = reviewInvoker.current;
    const invokerFocusId = reviewInvokerFocusId.current;
    reviewInvoker.current = null;
    reviewInvokerFocusId.current = null;
    let focusTarget = invoker?.isConnected ? invoker : null;
    if (!focusTarget && invokerFocusId) {
      focusTarget = document.querySelector<HTMLElement>(
        `[data-storage-focus-id="${invokerFocusId}"]`,
      );
    }
    if (options?.restoreFocus !== false && focusTarget?.isConnected) {
      requestAnimationFrame(() => {
        requestAnimationFrame(() => {
          if (focusTarget.isConnected) focusTarget.focus({ preventScroll: true });
        });
      });
    }
    controller.clearBusy?.();
    submittingRef.current = false;
    setReview(CLOSED_REVIEW);
  };

  useReviewLifecycle({
    controller,
    review,
    setReview,
    savedSettings,
    capabilities,
    reviewOptions,
  });

  return { review, setReview, submittingRef, openReview, closeReview };
}

function skippedSelectedProviders(
  result: Record<string, unknown> | undefined,
  selected: string[],
): boolean {
  const skipped = result?.skipped_providers;
  if (!skipped || typeof skipped !== "object" || Array.isArray(skipped)) return false;
  const skippedNames = Object.keys(skipped as Record<string, unknown>);
  return selected.some((resource) => skippedNames.includes(resource));
}

function completedRunResult(cleanupJob: StorageMaintenanceController["cleanupJob"]) {
  if (!cleanupJob?.result) return null;
  return storageRunSummary({
    id: cleanupJob.id,
    trigger: "manual",
    state: "succeeded",
    settings_snapshot: {} as never,
    result: cleanupJob.result,
    message: cleanupJob.message ?? "",
    started_at: cleanupJob.started_at,
  });
}

function handlePendingInterruption(
  controller: StorageMaintenanceController,
  cleanupJob: StorageMaintenanceController["cleanupJob"],
  review: ReviewState,
  setReview: Dispatch<SetStateAction<ReviewState>>,
  submittingRef: MutableRefObject<boolean>,
): boolean {
  if (controller.busy && review.pending) {
    submittingRef.current = false;
    setReview((current) => ({ ...current, pending: false, acceptedSelection: [] }));
    return true;
  }
  if (controller.error && review.pending && !cleanupJob) {
    submittingRef.current = false;
    setReview((current) => ({
      ...current,
      pending: false,
      acceptedSelection: [],
      outcome: "failed",
    }));
    return true;
  }
  return false;
}

function settleSucceededReview(
  cleanupJob: NonNullable<StorageMaintenanceController["cleanupJob"]>,
  review: ReviewState,
  setReview: Dispatch<SetStateAction<ReviewState>>,
  submittingRef: MutableRefObject<boolean>,
  closeReview: () => void,
) {
  if (!review.pending) return;
  const accepted = review.acceptedSelection.length > 0 ? review.acceptedSelection : review.selected;
  const summary = completedRunResult(cleanupJob);
  const incomplete =
    summary?.status === "partial" ||
    summary?.status === "incomplete" ||
    skippedSelectedProviders(cleanupJob.result, accepted);
  submittingRef.current = false;
  if (incomplete) {
    setReview((current) =>
      current.pending ? { ...current, pending: false, outcome: "partial" } : current,
    );
    return;
  }
  closeReview();
}

function settleFailedReview(
  controller: StorageMaintenanceController,
  cleanupJob: NonNullable<StorageMaintenanceController["cleanupJob"]>,
  setReview: Dispatch<SetStateAction<ReviewState>>,
  submittingRef: MutableRefObject<boolean>,
) {
  const run = controller.runs.find((candidate) => candidate.id === cleanupJob.id);
  const status = run ? storageRunSummary(run).status : null;
  const outcome: StorageReviewOutcome =
    status === "partial" || status === "incomplete" ? "partial" : "failed";
  submittingRef.current = false;
  setReview((current) => (current.pending ? { ...current, pending: false, outcome } : current));
}

function useReviewOutcomeWatcher(
  controller: StorageMaintenanceController,
  review: ReviewState,
  setReview: Dispatch<SetStateAction<ReviewState>>,
  submittingRef: MutableRefObject<boolean>,
  closeReview: () => void,
) {
  const cleanupJob = controller.cleanupJob;
  useEffect(() => {
    if (!review.open) return;
    if (handlePendingInterruption(controller, cleanupJob, review, setReview, submittingRef)) return;
    if (!cleanupJob || cleanupJob.id === review.previousJobId) return;
    if (cleanupJob.state === "queued" || cleanupJob.state === "running") return;
    if (cleanupJob.state === "succeeded") {
      settleSucceededReview(cleanupJob, review, setReview, submittingRef, closeReview);
      return;
    }
    settleFailedReview(controller, cleanupJob, setReview, submittingRef);
  }, [cleanupJob, closeReview, controller, review, setReview, submittingRef]);

  useEffect(() => {
    if (!review.open || !cleanupJob || cleanupJob.id === review.previousJobId) return;
    if (review.outcome === "partial") return;
    const run = controller.runs.find((candidate) => candidate.id === cleanupJob.id);
    if (!run || storageRunSummary(run).status !== "partial") return;
    if (cleanupJob.state !== "failed" && cleanupJob.state !== "cancelled") return;
    setReview((current) => (current.outcome ? { ...current, outcome: "partial" } : current));
  }, [cleanupJob, controller.runs, review.open, review.previousJobId, review.outcome, setReview]);
}

function canSubmitReview(params: {
  submittingRef: MutableRefObject<boolean>;
  review: ReviewState;
  isAdmin: boolean;
  policyDirty: boolean;
  validationIssues: unknown[];
  savedSettings: StorageMaintenanceSettings | null;
  capabilities: StorageCapabilities | null;
}): boolean {
  if (params.submittingRef.current || !params.review.open) return false;
  if (params.review.pending || params.review.outcome) return false;
  if (params.review.invalidated || !params.isAdmin || params.policyDirty) return false;
  if (params.validationIssues.length > 0) return false;
  return Boolean(params.savedSettings && params.capabilities);
}

function markReviewPending(
  selected: string[],
  controller: StorageMaintenanceController,
  setReview: Dispatch<SetStateAction<ReviewState>>,
  submittingRef: MutableRefObject<boolean>,
) {
  submittingRef.current = true;
  setReview((current) => ({
    ...current,
    selected,
    acceptedSelection: selected,
    pending: true,
    outcome: null,
    previousJobId: controller.cleanupJob?.id ?? null,
  }));
}

function useReviewSubmit({
  controller,
  review,
  setReview,
  submittingRef,
  savedSettings,
  capabilities,
  policyDirty,
  validationIssues,
  isAdmin,
  reviewOptions,
}: {
  controller: StorageMaintenanceController;
  review: ReviewState;
  setReview: Dispatch<SetStateAction<ReviewState>>;
  submittingRef: MutableRefObject<boolean>;
  savedSettings: StorageMaintenanceSettings | null;
  capabilities: StorageCapabilities | null;
  policyDirty: boolean;
  validationIssues: unknown[];
  isAdmin: boolean;
  reviewOptions: StorageReviewOption[];
}) {
  const controllerRef = useRef(controller);
  controllerRef.current = controller;
  const reviewRef = useRef(review);
  reviewRef.current = review;
  const reviewOptionsRef = useRef(reviewOptions);
  reviewOptionsRef.current = reviewOptions;

  const submitReview = async () => {
    const currentReview = reviewRef.current;
    if (
      !canSubmitReview({
        submittingRef,
        review: currentReview,
        isAdmin,
        policyDirty,
        validationIssues,
        savedSettings,
        capabilities,
      })
    ) {
      return;
    }
    if (!savedSettings || !capabilities) return;
    if (reviewInputsChanged(currentReview, savedSettings, capabilities)) {
      setReview((current) => ({ ...current, invalidated: true, selected: [] }));
      return;
    }
    const selected = normalizeResources(currentReview.selected);
    if (!isSelectableReviewSelection(selected, reviewOptionsRef.current)) return;
    const currentController = controllerRef.current;
    markReviewPending(selected, currentController, setReview, submittingRef);
    try {
      await currentController.runNow(selected);
    } catch {
      submittingRef.current = false;
      setReview((current) => ({
        ...current,
        pending: false,
        acceptedSelection: [],
        outcome: "failed",
      }));
    }
  };

  const submitForce = async () => {
    const currentReview = reviewRef.current;
    const currentController = controllerRef.current;
    const currentBusy = currentController.busy;
    if (
      submittingRef.current ||
      !currentReview.open ||
      currentReview.pending ||
      currentReview.outcome
    )
      return;
    if (currentReview.invalidated || !isAdmin || !currentBusy?.forceAvailable) return;
    const selected = normalizeResources(currentReview.selected);
    const busySelection = normalizeResources(currentBusy.resourceSelection ?? []);
    if (!isSelectableReviewSelection(selected, reviewOptionsRef.current)) return;
    if (!isSelectableReviewSelection(busySelection, reviewOptionsRef.current)) return;
    if (selected.length === 0 || !sameResourceSet(selected, busySelection)) return;
    markReviewPending(selected, currentController, setReview, submittingRef);
    try {
      await currentController.runAnyway();
    } catch {
      submittingRef.current = false;
      setReview((current) => ({
        ...current,
        pending: false,
        acceptedSelection: [],
        outcome: "failed",
      }));
    }
  };
  return { submitReview, submitForce };
}

export function useStorageReview({
  controller,
  savedSettings,
  capabilities,
  policyDirty,
  validationIssues,
  isAdmin,
}: {
  controller: StorageMaintenanceController;
  savedSettings: StorageMaintenanceSettings | null;
  capabilities: StorageCapabilities | null;
  policyDirty: boolean;
  validationIssues: unknown[];
  isAdmin: boolean;
}) {
  const { t } = useTranslation();
  const reviewOptions = useMemo(
    () =>
      savedSettings && capabilities
        ? buildStorageReviewOptions({
            overview: controller.overview ?? null,
            settings: savedSettings,
            capabilities,
            t,
          })
        : [],
    [controller.overview, savedSettings, capabilities, t],
  );
  const { review, setReview, submittingRef, openReview, closeReview } = useReviewPanel({
    controller,
    savedSettings,
    capabilities,
    policyDirty,
    validationIssues,
    isAdmin,
    reviewOptions,
  });
  useReviewOutcomeWatcher(controller, review, setReview, submittingRef, closeReview);
  const { submitReview, submitForce } = useReviewSubmit({
    controller,
    review,
    setReview,
    submittingRef,
    savedSettings,
    capabilities,
    policyDirty,
    validationIssues,
    isAdmin,
    reviewOptions,
  });
  const reviewDisabledReason =
    policyDirty || validationIssues.length > 0 ? t("system:storageReviewUnsavedPolicy") : undefined;
  return {
    review,
    reviewOptions,
    reviewDisabledReason,
    openReview,
    closeReview,
    onSelectionChange: (selected: string[]) => setReview((current) => ({ ...current, selected })),
    submitReview,
    submitForce,
  };
}
