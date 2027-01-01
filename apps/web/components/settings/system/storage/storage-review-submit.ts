import { useRef, type Dispatch, type MutableRefObject, type SetStateAction } from "react";
import type { StorageCapabilities, StorageMaintenanceSettings } from "@/lib/types/system";
import type { StorageMaintenanceController } from "./storage-maintenance-controller";
import { cleanupResultSummary } from "./storage-review-evidence";
import type { StorageReviewOption } from "./storage-review-options";
import {
  isSelectableReviewSelection,
  normalizeResources,
  reviewInputsChanged,
  sameResourceSet,
  type ReviewState,
} from "./storage-review-state";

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
    outcomeResult: null,
    outcomeMessage: "",
    outcomeSettingsSnapshot: undefined,
    outcomeBusyPolicyEnabled: false,
    outcomeCanContinue: false,
    previousJobId: controller.cleanupJob?.id ?? null,
  }));
}

type ReviewSubmitContext = {
  controllerRef: MutableRefObject<StorageMaintenanceController>;
  reviewRef: MutableRefObject<ReviewState>;
  reviewOptionsRef: MutableRefObject<StorageReviewOption[]>;
  submittingRef: MutableRefObject<boolean>;
  setReview: Dispatch<SetStateAction<ReviewState>>;
  savedSettings: StorageMaintenanceSettings | null;
  capabilities: StorageCapabilities | null;
  policyDirty: boolean;
  validationIssues: unknown[];
  isAdmin: boolean;
};

type SelectionEligibility = "blocked" | "changed_inputs" | "invalid_selection" | "ready";

function submissionAlreadyHandled(review: ReviewState, submitting: boolean, allowOutcome: boolean) {
  if (submitting || !review.open || review.pending) return true;
  return allowOutcome ? review.outcome !== "incomplete" : Boolean(review.outcome);
}

function canContinueReview(review: ReviewState, controller: StorageMaintenanceController): boolean {
  if (!review.outcomeCanContinue || !controller.cleanupJob) return false;
  return Boolean(
    cleanupResultSummary(controller.cleanupJob, controller.runs)?.goCache?.canContinue,
  );
}

function canStartForcedReview(params: {
  submitting: boolean;
  review: ReviewState;
  isAdmin: boolean;
  busy: StorageMaintenanceController["busy"];
  savedSettings: StorageMaintenanceSettings | null;
  capabilities: StorageCapabilities | null;
  policyDirty: boolean;
  validationIssues: unknown[];
}): boolean {
  const {
    submitting,
    review,
    isAdmin,
    busy,
    savedSettings,
    capabilities,
    policyDirty,
    validationIssues,
  } = params;
  if (
    submitting ||
    !review.open ||
    review.pending ||
    review.outcome ||
    review.invalidated ||
    !isAdmin ||
    !busy?.forceAvailable ||
    policyDirty ||
    validationIssues.length > 0
  )
    return false;
  if (!savedSettings || !capabilities) return false;
  return !reviewInputsChanged(review, savedSettings, capabilities);
}

function forceSelectionMatches(
  selected: string[],
  busySelection: string[],
  options: StorageReviewOption[],
): boolean {
  return (
    selected.length > 0 &&
    isSelectableReviewSelection(selected, options) &&
    isSelectableReviewSelection(busySelection, options) &&
    sameResourceSet(selected, busySelection)
  );
}

function selectionEligibility(
  selected: string[],
  allowOutcome: boolean,
  context: ReviewSubmitContext,
): SelectionEligibility {
  const { reviewRef, submittingRef, savedSettings, capabilities } = context;
  const currentReview = reviewRef.current;
  if (submissionAlreadyHandled(currentReview, submittingRef.current, allowOutcome))
    return "blocked";
  if (!savedSettings || !capabilities) return "blocked";
  if (reviewInputsChanged(currentReview, savedSettings, capabilities)) return "changed_inputs";
  if (
    currentReview.invalidated ||
    !context.isAdmin ||
    context.policyDirty ||
    context.validationIssues.length > 0
  ) {
    return "blocked";
  }
  const controller = context.controllerRef.current;
  if (allowOutcome && !canContinueReview(currentReview, controller)) return "blocked";
  const selectable = isSelectableReviewSelection(selected, context.reviewOptionsRef.current);
  if (!selectable) return allowOutcome ? "invalid_selection" : "blocked";
  return "ready";
}

function resetReviewOutcome(review: ReviewState, changes: Partial<ReviewState>): ReviewState {
  return {
    ...review,
    ...changes,
    outcome: null,
    outcomeResult: null,
    outcomeMessage: "",
    outcomeSettingsSnapshot: undefined,
    outcomeBusyPolicyEnabled: false,
    outcomeCanContinue: false,
  };
}

function setSubmissionFailure(
  error: unknown,
  setReview: Dispatch<SetStateAction<ReviewState>>,
  submittingRef: MutableRefObject<boolean>,
) {
  submittingRef.current = false;
  setReview((current) => ({
    ...current,
    pending: false,
    acceptedSelection: [],
    outcome: "failed",
    outcomeResult: null,
    outcomeMessage: error instanceof Error ? error.message : String(error),
    outcomeSettingsSnapshot: undefined,
    outcomeBusyPolicyEnabled: false,
    outcomeCanContinue: false,
  }));
}

async function submitReviewSelection(
  selected: string[],
  allowOutcome: boolean,
  context: ReviewSubmitContext,
) {
  const eligibility = selectionEligibility(selected, allowOutcome, context);
  if (eligibility === "changed_inputs") {
    context.setReview((current) =>
      resetReviewOutcome(current, { invalidated: true, selected: [], acceptedSelection: [] }),
    );
    return;
  }
  if (eligibility === "invalid_selection") {
    context.setReview((current) =>
      resetReviewOutcome(current, { invalidated: true, selected: [] }),
    );
    return;
  }
  if (eligibility !== "ready") return;
  const controller = context.controllerRef.current;
  markReviewPending(selected, controller, context.setReview, context.submittingRef);
  try {
    await controller.runNow(selected);
  } catch (error) {
    setSubmissionFailure(error, context.setReview, context.submittingRef);
  }
}

export function useReviewSubmit({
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
  const context: ReviewSubmitContext = {
    controllerRef,
    reviewRef,
    reviewOptionsRef,
    submittingRef,
    setReview,
    savedSettings,
    capabilities,
    policyDirty,
    validationIssues,
    isAdmin,
  };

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
    await submitReviewSelection(normalizeResources(currentReview.selected), false, context);
  };

  const continueReview = async () => submitReviewSelection(["go_cache"], true, context);

  const submitForce = async () => {
    const currentReview = reviewRef.current;
    const currentController = controllerRef.current;
    const currentBusy = currentController.busy;
    if (!currentBusy) return;
    if (
      !canStartForcedReview({
        submitting: submittingRef.current,
        review: currentReview,
        isAdmin,
        busy: currentBusy,
        savedSettings,
        capabilities,
        policyDirty,
        validationIssues,
      })
    )
      return;
    const selected = normalizeResources(currentReview.selected);
    const busySelection = normalizeResources(currentBusy.resourceSelection ?? []);
    if (!forceSelectionMatches(selected, busySelection, reviewOptionsRef.current)) return;
    markReviewPending(selected, currentController, setReview, submittingRef);
    try {
      await currentController.runAnyway();
    } catch (error) {
      setSubmissionFailure(error, setReview, submittingRef);
    }
  };
  return { submitReview, continueReview, submitForce };
}
