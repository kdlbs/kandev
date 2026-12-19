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
  snapshotSettings: string;
  snapshotCapabilities: string;
  invoker: HTMLElement | null;
  invalidated: boolean;
  pending: boolean;
  outcome: StorageReviewOutcome;
  previousJobId: string | null;
}

const CLOSED_REVIEW: ReviewState = {
  open: false,
  selected: [],
  snapshotSettings: "",
  snapshotCapabilities: "",
  invoker: null,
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
  const wasReviewOpen = useRef(false);
  const reviewInvoker = useRef<HTMLElement | null>(null);

  const openReview = (resources?: string[], invoker?: HTMLElement | null) => {
    if (!savedSettings || !capabilities || policyDirty || validationIssues.length > 0) return;
    if (!isAdmin || controller.pendingAction) return;
    submittingRef.current = false;
    setReview({
      open: true,
      selected: initialReviewSelection(resources, reviewOptions),
      snapshotSettings: JSON.stringify(savedSettings),
      snapshotCapabilities: JSON.stringify(capabilities),
      invoker: invoker ?? activeElementOrNull(),
      invalidated: false,
      pending: false,
      outcome: null,
      previousJobId: controller.cleanupJob?.id ?? null,
    });
  };

  const closeReview = () => {
    controller.clearBusy?.();
    submittingRef.current = false;
    setReview(CLOSED_REVIEW);
  };

  useEffect(() => {
    if (wasReviewOpen.current && !review.open) {
      const invoker = reviewInvoker.current;
      reviewInvoker.current = null;
      if (invoker?.isConnected) {
        requestAnimationFrame(() => invoker.focus());
      }
    }
    wasReviewOpen.current = review.open;
    if (review.open && review.invoker) reviewInvoker.current = review.invoker;
  }, [review.open, review.invoker]);

  useEffect(() => {
    if (!review.open || !savedSettings || !capabilities) return;
    if (review.invalidated || !reviewInputsChanged(review, savedSettings, capabilities)) return;
    submittingRef.current = false;
    setReview((current) =>
      current.open ? { ...current, invalidated: true, selected: [], pending: false } : current,
    );
  }, [review, savedSettings, capabilities]);

  return { review, setReview, submittingRef, openReview, closeReview };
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
    if (controller.busy && review.pending) {
      submittingRef.current = false;
      setReview((current) => ({ ...current, pending: false }));
      return;
    }
    if (controller.error && review.pending && !cleanupJob) {
      submittingRef.current = false;
      setReview((current) => ({ ...current, pending: false, outcome: "failed" }));
      return;
    }
    if (!cleanupJob || cleanupJob.id === review.previousJobId) return;
    if (cleanupJob.state === "queued" || cleanupJob.state === "running") return;
    if (cleanupJob.state === "succeeded") {
      submittingRef.current = false;
      setReview((current) =>
        current.pending ? { ...current, pending: false, open: false } : current,
      );
      return;
    }
    const run = controller.runs.find((candidate) => candidate.id === cleanupJob.id);
    const status = run ? storageRunSummary(run).status : null;
    const outcome: StorageReviewOutcome =
      status === "partial" || status === "incomplete" ? "partial" : "failed";
    submittingRef.current = false;
    setReview((current) => (current.pending ? { ...current, pending: false, outcome } : current));
  }, [
    cleanupJob,
    controller.busy,
    controller.error,
    controller.runs,
    review.open,
    review.pending,
    review.previousJobId,
    setReview,
    submittingRef,
  ]);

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
  const submitReview = async () => {
    if (
      !canSubmitReview({
        submittingRef,
        review,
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
    if (reviewInputsChanged(review, savedSettings, capabilities)) {
      setReview((current) => ({ ...current, invalidated: true, selected: [] }));
      return;
    }
    const selected = normalizeResources(review.selected).filter((id) =>
      reviewOptions.some((option) => option.id === id && !option.unavailableReason),
    );
    if (selected.length === 0) return;
    submittingRef.current = true;
    setReview((current) => ({
      ...current,
      selected,
      pending: true,
      outcome: null,
      previousJobId: controller.cleanupJob?.id ?? null,
    }));
    try {
      await controller.runNow(selected);
    } catch {
      submittingRef.current = false;
      setReview((current) => ({ ...current, pending: false, outcome: "failed" }));
    }
  };

  const submitForce = async () => {
    if (submittingRef.current || !review.open || review.pending || review.outcome) return;
    if (review.invalidated || !isAdmin || !controller.busy?.forceAvailable) return;
    const selected = normalizeResources(review.selected);
    const busySelection = normalizeResources(controller.busy.resourceSelection ?? []);
    if (selected.length === 0 || !sameResourceSet(selected, busySelection)) return;
    submittingRef.current = true;
    setReview((current) => ({
      ...current,
      pending: true,
      outcome: null,
      previousJobId: controller.cleanupJob?.id ?? null,
    }));
    try {
      await controller.runAnyway();
    } catch {
      submittingRef.current = false;
      setReview((current) => ({ ...current, pending: false, outcome: "failed" }));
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
  useReviewOutcomeWatcher(controller, review, setReview, submittingRef);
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
