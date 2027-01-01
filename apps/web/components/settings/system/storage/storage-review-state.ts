import type { StorageCapabilities, StorageMaintenanceSettings } from "@/lib/types/system";
import type { StorageReviewOption, StorageReviewOutcome } from "./storage-review-options";

export interface ReviewState {
  open: boolean;
  selected: string[];
  acceptedSelection: string[];
  snapshotSettings: string;
  snapshotCapabilities: string;
  invalidated: boolean;
  pending: boolean;
  outcome: StorageReviewOutcome;
  outcomeResult: Record<string, unknown> | null;
  outcomeMessage: string;
  outcomeSettingsSnapshot?: unknown;
  outcomeBusyPolicyEnabled: boolean;
  outcomeCanContinue: boolean;
  previousJobId: string | null;
}

export const CLOSED_REVIEW: ReviewState = {
  open: false,
  selected: [],
  acceptedSelection: [],
  snapshotSettings: "",
  snapshotCapabilities: "",
  invalidated: false,
  pending: false,
  outcome: null,
  outcomeResult: null,
  outcomeMessage: "",
  outcomeSettingsSnapshot: undefined,
  outcomeBusyPolicyEnabled: false,
  outcomeCanContinue: false,
  previousJobId: null,
};

export function normalizeResources(resources: string[]): string[] {
  return Array.from(new Set(resources.map((value) => value.trim()).filter(Boolean)));
}

export function sameResourceSet(left: string[], right: string[]): boolean {
  if (left.length !== right.length) return false;
  const rightSet = new Set(right);
  return left.every((value) => rightSet.has(value));
}

export function isSelectableReviewSelection(
  resources: string[],
  options: StorageReviewOption[],
): boolean {
  return (
    resources.length > 0 &&
    resources.every((id) => options.some((option) => option.id === id && !option.unavailableReason))
  );
}

export function initialReviewSelection(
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

export function activeElementOrNull(): HTMLElement | null {
  return typeof document !== "undefined" && document.activeElement instanceof HTMLElement
    ? document.activeElement
    : null;
}

export function reviewInputsChanged(
  review: ReviewState,
  settings: StorageMaintenanceSettings,
  capabilities: StorageCapabilities,
): boolean {
  return (
    JSON.stringify(settings) !== review.snapshotSettings ||
    JSON.stringify(capabilities) !== review.snapshotCapabilities
  );
}
