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
import { buildStorageReviewOptions, type StorageReviewOption } from "./storage-review-options";
import type { StorageMaintenanceController } from "./storage-maintenance-controller";
import { terminalJobEvidence } from "./storage-review-evidence";
import { useReviewSubmit } from "./storage-review-submit";
import {
  activeElementOrNull,
  CLOSED_REVIEW,
  initialReviewSelection,
  normalizeResources,
  reviewInputsChanged,
  type ReviewState,
} from "./storage-review-state";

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
    if (!reviewInputsChanged(review, savedSettings, capabilities)) return;
    if (review.invalidated && !review.pending && !review.outcome) return;
    if (!review.pending && controller.busy) controller.clearBusy?.();
    setReview((current) =>
      current.open
        ? {
            ...current,
            invalidated: true,
            selected: current.pending ? current.selected : [],
            acceptedSelection: current.pending ? current.acceptedSelection : [],
            outcome: current.pending ? current.outcome : null,
            outcomeResult: current.pending ? current.outcomeResult : null,
            outcomeMessage: current.pending ? current.outcomeMessage : "",
            outcomeSettingsSnapshot: current.pending ? current.outcomeSettingsSnapshot : undefined,
            outcomeBusyPolicyEnabled: current.pending ? current.outcomeBusyPolicyEnabled : false,
            outcomeCanContinue: current.pending ? current.outcomeCanContinue : false,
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
      outcomeResult: null,
      outcomeMessage: "",
      outcomeSettingsSnapshot: undefined,
      outcomeBusyPolicyEnabled: false,
      outcomeCanContinue: false,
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

function reviewHasEvidence(
  review: ReviewState,
  evidence: ReturnType<typeof terminalJobEvidence>,
): boolean {
  return (
    review.outcome === evidence.outcome &&
    review.outcomeResult === evidence.outcomeResult &&
    review.outcomeMessage === evidence.outcomeMessage &&
    review.outcomeSettingsSnapshot === evidence.outcomeSettingsSnapshot &&
    review.outcomeBusyPolicyEnabled === evidence.outcomeBusyPolicyEnabled &&
    review.outcomeCanContinue === evidence.outcomeCanContinue
  );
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
      outcomeResult: null,
      outcomeMessage: controller.error ?? "",
      outcomeSettingsSnapshot: undefined,
      outcomeBusyPolicyEnabled: false,
      outcomeCanContinue: false,
    }));
    return true;
  }
  return false;
}

function useReviewOutcomeWatcher(
  controller: StorageMaintenanceController,
  review: ReviewState,
  setReview: Dispatch<SetStateAction<ReviewState>>,
  submittingRef: MutableRefObject<boolean>,
) {
  const cleanupJob = controller.cleanupJob;
  useEffect(() => {
    if (!review.open) return;
    if (handlePendingInterruption(controller, cleanupJob, review, setReview, submittingRef)) return;
    if (!cleanupJob || cleanupJob.id === review.previousJobId) return;
    if (cleanupJob.state === "queued" || cleanupJob.state === "running") return;
    if (review.invalidated) {
      submittingRef.current = false;
      setReview((current) =>
        current.open && current.previousJobId !== cleanupJob.id && current.pending
          ? {
              ...current,
              pending: false,
              acceptedSelection: [],
              outcome: null,
              outcomeResult: null,
              outcomeMessage: "",
              outcomeSettingsSnapshot: undefined,
              outcomeBusyPolicyEnabled: false,
              outcomeCanContinue: false,
            }
          : current,
      );
      return;
    }
    const evidence = terminalJobEvidence(
      cleanupJob,
      controller.runs,
      review.acceptedSelection.length > 0 ? review.acceptedSelection : review.selected,
    );
    submittingRef.current = false;
    setReview((current) => {
      if (!current.open || current.previousJobId === cleanupJob.id) return current;
      if (current.invalidated) {
        return current.pending
          ? {
              ...current,
              pending: false,
              acceptedSelection: [],
              outcome: null,
              outcomeResult: null,
              outcomeMessage: "",
              outcomeSettingsSnapshot: undefined,
              outcomeBusyPolicyEnabled: false,
              outcomeCanContinue: false,
            }
          : current;
      }
      return current.pending || !reviewHasEvidence(current, evidence)
        ? { ...current, pending: false, ...evidence }
        : current;
    });
  }, [cleanupJob, controller, review, setReview, submittingRef]);

  useEffect(() => {
    if (
      !review.open ||
      !review.outcome ||
      !cleanupJob ||
      cleanupJob.id === review.previousJobId ||
      !controller.runs.some((run) => run.id === cleanupJob.id)
    )
      return;
    const evidence = terminalJobEvidence(
      cleanupJob,
      controller.runs,
      review.acceptedSelection.length > 0 ? review.acceptedSelection : review.selected,
    );
    setReview((current) =>
      current.open && current.outcome && !reviewHasEvidence(current, evidence)
        ? { ...current, ...evidence }
        : current,
    );
  }, [cleanupJob, controller.runs, review.open, review.previousJobId, review.outcome, setReview]);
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
  useReviewOutcomeWatcher(controller, review, setReview, submittingRef);
  const { submitReview, continueReview, submitForce } = useReviewSubmit({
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
    continueReview,
    submitForce,
  };
}
