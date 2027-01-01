import type { StorageMaintenanceRun, StorageRunState, SystemJob } from "@/lib/types/system";
import { storageRunSummary } from "./storage-run-summary";
import type { StorageReviewOutcome } from "./storage-review-options";

type StorageRunSummary = ReturnType<typeof storageRunSummary>;

function runFromCleanupJob(cleanupJob: SystemJob): StorageMaintenanceRun {
  return {
    id: cleanupJob.id,
    trigger: "manual",
    state: cleanupJob.state as StorageRunState,
    settings_snapshot: {} as never,
    result: cleanupJob.result ?? {},
    message: cleanupJob.message ?? "",
    started_at: cleanupJob.started_at,
  };
}

function cleanupJobHasResultEvidence(cleanupJob: SystemJob): boolean {
  const result = cleanupJob.result;
  if (result && Object.keys(result).some((key) => key !== "run_id" && key !== "state")) {
    return true;
  }
  return Boolean(cleanupJob.message?.trim());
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

function outcomeFromStatus(
  status: ReturnType<typeof storageRunSummary>["status"],
): StorageReviewOutcome {
  switch (status) {
    case "succeeded":
      return "succeeded";
    case "incomplete":
      return "incomplete";
    case "partial":
      return "partial";
    case "cancelled":
      return "cancelled";
    case "skipped_busy":
      return "skipped_busy";
    default:
      return "failed";
  }
}

export function cleanupResultSummary(cleanupJob: SystemJob, runs: StorageMaintenanceRun[]) {
  const storedRun = runs.find((candidate) => candidate.id === cleanupJob.id);
  if (storedRun) return storageRunSummary(storedRun);
  if (!cleanupJobHasResultEvidence(cleanupJob)) return null;
  return storageRunSummary(runFromCleanupJob(cleanupJob));
}

function hasOnlyRetryableGoIssues(summary: StorageRunSummary) {
  if (summary.hasNonGoProviderError || summary.goCache?.hasUnknownIssue) return false;
  return (summary.goCache?.issueCategories ?? []).every(
    (category) => category === "entry_limit" || category === "deadline",
  );
}

function skippedSelectionOutcome(
  result: Record<string, unknown> | undefined,
  selected: string[],
  summary: StorageRunSummary | null,
): StorageReviewOutcome | null {
  if (!summary || !skippedSelectedProviders(result, selected)) return null;
  if (!hasOnlyRetryableGoIssues(summary)) return null;
  const outcome = outcomeFromStatus(summary.status);
  return outcome === "succeeded" || outcome === "failed" ? "incomplete" : null;
}

function reviewOutcomeForSelection(
  result: Record<string, unknown> | undefined,
  selected: string[],
  summary: StorageRunSummary | null,
): StorageReviewOutcome {
  const skippedOutcome = skippedSelectionOutcome(result, selected, summary);
  if (skippedOutcome) return skippedOutcome;
  return summary ? outcomeFromStatus(summary.status) : "unavailable";
}

function resultFromJobEvidence(
  storedRun: StorageMaintenanceRun | undefined,
  cleanupJob: SystemJob,
) {
  if (storedRun) return storedRun.result;
  return cleanupJobHasResultEvidence(cleanupJob) ? (cleanupJob.result ?? {}) : null;
}

function messageFromJobEvidence(
  storedRun: StorageMaintenanceRun | undefined,
  cleanupJob: SystemJob,
) {
  return storedRun?.message ?? cleanupJob.message ?? "";
}

export function terminalJobEvidence(
  cleanupJob: SystemJob,
  runs: StorageMaintenanceRun[],
  acceptedSelection: string[],
) {
  const storedRun = runs.find((candidate) => candidate.id === cleanupJob.id);
  const summary = cleanupResultSummary(cleanupJob, runs);
  const result = storedRun?.result ?? cleanupJob.result;
  const outcome = reviewOutcomeForSelection(result, acceptedSelection, summary);
  return {
    outcome,
    outcomeResult: resultFromJobEvidence(storedRun, cleanupJob),
    outcomeMessage: messageFromJobEvidence(storedRun, cleanupJob),
    outcomeSettingsSnapshot: storedRun?.settings_snapshot,
    outcomeBusyPolicyEnabled: summary?.busyPolicyEnabled ?? false,
    outcomeCanContinue: summary?.goCache?.canContinue ?? false,
  };
}
