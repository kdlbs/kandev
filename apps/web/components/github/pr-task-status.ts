import type { TaskPR } from "@/lib/types/github";
import {
  CHANGE_REQUEST_STATUS_COLORS,
  CHANGE_REQUEST_STATUS_RANK,
} from "@/components/integrations/change-request-task-status-color";
import {
  getDisplayChecksState,
  getPRCICornerActivity,
  getPRCIState,
  hasDisplayChecksObservation,
} from "./pr-ci-state";
import { getTaskPRWorkflowAttention } from "./pr-workflow-attention";

const MUTED_FOREGROUND = CHANGE_REQUEST_STATUS_COLORS.muted;
const PURPLE_500 = CHANGE_REQUEST_STATUS_COLORS.merged;
const RED_500 = CHANGE_REQUEST_STATUS_COLORS.danger;
const YELLOW_500 = CHANGE_REQUEST_STATUS_COLORS.warning;
const SKY_400 = CHANGE_REQUEST_STATUS_COLORS.review;
const EMERALD_400 = CHANGE_REQUEST_STATUS_COLORS.ready;
const QUEUED = CHANGE_REQUEST_STATUS_COLORS.queued;
const GREEN_500 = CHANGE_REQUEST_STATUS_COLORS.passing;
const STATUS_RANK = CHANGE_REQUEST_STATUS_RANK;

function hasExplicitPRChecksPassed(pr: TaskPR): boolean {
  return pr.checks_state === "success";
}

export function hasPRChecksPassedForDisplay(pr: TaskPR): boolean {
  const checksState = getDisplayChecksState(pr);
  if (checksState === "success") return true;
  if (hasDisplayChecksObservation(pr)) return false;
  if (checksState !== "" || pr.checks_total <= 0) return false;
  return pr.checks_passing >= pr.checks_total;
}

export function hasPRChecksInProgressForDisplay(pr: TaskPR): boolean {
  const checksState = getDisplayChecksState(pr);
  if (checksState === "pending") return true;
  if (hasDisplayChecksObservation(pr)) return false;
  return checksState === "" && pr.checks_total > 0 && pr.checks_passing < pr.checks_total;
}

export function hasPRChecksPassedWithoutReviewWaitForDisplay(pr: TaskPR): boolean {
  if (!hasPRChecksPassedForDisplay(pr)) return false;
  if (pr.required_reviews != null && pr.review_count < pr.required_reviews) return false;
  if (pr.pending_review_count > 0) return false;
  return pr.review_state === "approved" || pr.review_state === "";
}

// Requires a positive CI signal so repos with no CI configured won't trigger
// ready-to-merge on mergeable_state=clean alone. Display surfaces may fall
// back to aggregate counts, but merge actions require GitHub's explicit
// success rollup because stored counts can be preserved across lightweight
// syncs that do not populate check details.
export function isPRReadyToMerge(pr: TaskPR): boolean {
  if (pr.state !== "open") return false;
  if (getTaskPRWorkflowAttention(pr)) return false;
  if (!hasExplicitPRChecksPassed(pr)) return false;
  if (pr.mergeable_state !== "clean") return false;
  if (pr.required_reviews != null && pr.review_count < pr.required_reviews) return false;
  if (pr.pending_review_count > 0) return false;
  if (pr.review_state === "approved") return true;
  return pr.review_state === "" && pr.pending_review_count === 0;
}

export function canAttemptPRMerge(pr: TaskPR): boolean {
  if (pr.mergeable_state !== "clean" && pr.mergeable_state !== "blocked") return false;
  return isPRReadyToMerge({ ...pr, mergeable_state: "clean" });
}

export function isPRDraft(
  pr: Partial<Pick<TaskPR, "state" | "is_draft" | "mergeable_state">>,
): boolean {
  if (pr.state !== "open") return false;
  return typeof pr.is_draft === "boolean" ? pr.is_draft : pr.mergeable_state === "draft";
}

export function hasPRMergeConflict(pr: TaskPR): boolean {
  if (pr.state !== "open") return false;
  return pr.has_merge_conflicts ?? pr.mergeable_state === "dirty";
}

export function hasAnyPRMergeConflict(prs: TaskPR[]): boolean {
  return prs.some(hasPRMergeConflict);
}

export function isPRQueued(pr: TaskPR): boolean {
  return (
    pr.state === "open" &&
    typeof pr.merge_queue_state === "string" &&
    pr.merge_queue_state.trim() !== ""
  );
}

export function isPRAwaitingReview(pr: TaskPR): boolean {
  if (pr.state !== "open") return false;
  if (!hasPRChecksPassedForDisplay(pr)) return false;
  if (pr.required_reviews != null && pr.review_count < pr.required_reviews) return true;
  if (pr.review_state === "approved") return pr.pending_review_count > 0;
  return pr.review_state === "pending" || pr.pending_review_count > 0;
}

function multiPRRequiredReviewShortfall(pr: TaskPR): boolean {
  if (typeof pr.review_decision_required === "boolean") return pr.review_decision_required;
  return pr.required_reviews != null && pr.review_count < pr.required_reviews;
}

function isPRMultiReadyToMerge(pr: TaskPR): boolean {
  if (pr.state !== "open" || getTaskPRWorkflowAttention(pr)) return false;
  if (!hasExplicitPRChecksPassed(pr) || pr.mergeable_state !== "clean") return false;
  if (multiPRRequiredReviewShortfall(pr) || pr.pending_review_count > 0) return false;
  if (pr.review_state === "approved") return true;
  return pr.review_state === "" && pr.pending_review_count === 0;
}

function isPRMultiAwaitingReview(pr: TaskPR): boolean {
  if (pr.state !== "open" || !hasPRChecksPassedForDisplay(pr)) return false;
  if (multiPRRequiredReviewShortfall(pr)) return true;
  if (pr.review_state === "approved") return pr.pending_review_count > 0;
  return pr.review_state === "pending" || pr.pending_review_count > 0;
}

function isPRMultiWaitingOnBranchProtection(pr: TaskPR): boolean {
  if (pr.state !== "open" || pr.mergeable_state !== "blocked") return false;
  if (isPRMultiReadyToMerge(pr) || !hasPRChecksPassedForDisplay(pr)) return false;
  if (pr.review_state === "changes_requested") return false;
  return !isPRMultiAwaitingReview(pr);
}

function hasPRChecksPassedWithoutMultiReviewWait(pr: TaskPR): boolean {
  if (!hasPRChecksPassedForDisplay(pr) || multiPRRequiredReviewShortfall(pr)) return false;
  if (pr.pending_review_count > 0) return false;
  return pr.review_state === "approved" || pr.review_state === "";
}

export function isPRWaitingOnBranchProtection(pr: TaskPR): boolean {
  if (pr.state !== "open") return false;
  if (pr.mergeable_state !== "blocked") return false;
  if (isPRReadyToMerge(pr)) return false;
  if (!hasPRChecksPassedForDisplay(pr)) return false;
  if (pr.review_state === "changes_requested") return false;
  return !isPRAwaitingReview(pr);
}

function openMergeBlockerColor(pr: TaskPR): string | null {
  if (pr.state !== "open") return null;
  if (hasPRMergeConflict(pr)) return RED_500;
  if (pr.mergeable_state === "behind") return YELLOW_500;
  return null;
}

export function getPRStatusColor(pr: TaskPR): string {
  if (pr.state === "merged") return PURPLE_500;
  if (pr.state === "closed") return RED_500;
  if (isPRQueued(pr)) return QUEUED;
  if (isPRDraft(pr)) return MUTED_FOREGROUND;
  if (pr.review_state === "changes_requested" || getDisplayChecksState(pr) === "failure") {
    return RED_500;
  }
  const blockerColor = openMergeBlockerColor(pr);
  if (blockerColor) return blockerColor;
  if (getTaskPRWorkflowAttention(pr)) return YELLOW_500;
  if (isPRReadyToMerge(pr)) return EMERALD_400;
  if (isPRAwaitingReview(pr)) return SKY_400;
  if (isPRWaitingOnBranchProtection(pr)) return MUTED_FOREGROUND;
  if (hasPRChecksPassedWithoutReviewWaitForDisplay(pr)) return GREEN_500;
  if (hasPRChecksInProgressForDisplay(pr) || pr.review_state === "pending") return YELLOW_500;
  return MUTED_FOREGROUND;
}

export function getPRMultiStatusColor(pr: TaskPR): string {
  if (pr.state === "merged") return PURPLE_500;
  if (pr.state === "closed") return RED_500;
  if (isPRQueued(pr)) return QUEUED;
  if (isPRDraft(pr)) return MUTED_FOREGROUND;
  if (pr.review_state === "changes_requested" || getDisplayChecksState(pr) === "failure") {
    return RED_500;
  }
  const blockerColor = openMergeBlockerColor(pr);
  if (blockerColor) return blockerColor;
  if (getTaskPRWorkflowAttention(pr)) return YELLOW_500;
  if (isPRMultiReadyToMerge(pr)) return EMERALD_400;
  if (isPRMultiAwaitingReview(pr)) return SKY_400;
  if (isPRMultiWaitingOnBranchProtection(pr)) return MUTED_FOREGROUND;
  if (hasPRChecksPassedWithoutMultiReviewWait(pr)) return GREEN_500;
  if (hasPRChecksInProgressForDisplay(pr) || pr.review_state === "pending") return YELLOW_500;
  return MUTED_FOREGROUND;
}

export function aggregatePRStatusColor(prs: TaskPR[]): string {
  const winner = selectWinningTaskPR(prs);
  return winner ? getPRMultiStatusColor(winner) : MUTED_FOREGROUND;
}

function prAttentionRank(pr: TaskPR): number {
  if (pr.state !== "open") return pr.state === "closed" ? 5 : 1;

  const conflictRank = conflictAttentionRank(pr);
  if (conflictRank !== null) return conflictRank;

  const ciState = getPRCIState(pr);
  const signalRank = ciAttentionRank(pr, ciState);
  if (signalRank !== null) return signalRank;

  return readinessAttentionRank(pr);
}

function conflictAttentionRank(pr: TaskPR): number | null {
  if (!hasPRMergeConflict(pr)) return null;
  const ciState = getPRCIState(pr);
  if (ciState === "failed_in_progress") return 100;
  return getPRCICornerActivity(pr) ? 95 : 90;
}

function ciAttentionRank(pr: TaskPR, ciState: ReturnType<typeof getPRCIState>): number | null {
  if (ciState === "failed_in_progress") return 85;
  if (pr.review_state === "changes_requested" || ciState === "failed") return 80;
  if (ciState === "approval_required") return 70;
  if (ciState === "attention") return 60;
  if (
    pr.mergeable_state === "behind" ||
    ciState === "in_progress" ||
    hasPRChecksInProgressForDisplay(pr) ||
    (pr.review_state === "pending" && !isPRMultiAwaitingReview(pr))
  ) {
    return 50;
  }
  return null;
}

function readinessAttentionRank(pr: TaskPR): number {
  if (isPRMultiAwaitingReview(pr)) return 40;
  if (isPRMultiWaitingOnBranchProtection(pr) || pr.mergeable_state === "blocked") return 30;
  if (isPRQueued(pr)) return 25;
  if (isPRMultiReadyToMerge(pr)) return 20;
  if (hasPRChecksPassedWithoutMultiReviewWait(pr)) return 15;
  return 10;
}

function shouldReplacePRWinner(candidate: TaskPR, winner: TaskPR): boolean {
  const candidateRank = prAttentionRank(candidate);
  const winnerRank = prAttentionRank(winner);
  if (candidateRank !== winnerRank) return candidateRank > winnerRank;
  if (candidate.pr_number !== winner.pr_number) return candidate.pr_number < winner.pr_number;
  return candidate.pr_url < winner.pr_url;
}

export function selectWinningTaskPR(prs: TaskPR[]): TaskPR | null {
  if (prs.length === 0) return null;
  const active = prs.filter((pr) => pr.state === "open" && !isPRDraft(pr));
  const drafts = prs.filter((pr) => pr.state === "open" && isPRDraft(pr));
  let candidates = prs;
  if (active.length > 0) candidates = active;
  else if (drafts.length > 0) candidates = drafts;

  let winner = candidates[0];
  for (const candidate of candidates.slice(1)) {
    if (shouldReplacePRWinner(candidate, winner)) winner = candidate;
  }
  return winner;
}

export function areAllOpenPRsReadyToMerge(prs: TaskPR[]): boolean {
  const openPRs = prs.filter((pr) => pr.state === "open");
  return openPRs.length > 0 && openPRs.every(isPRReadyToMerge);
}

export function prStatusRank(pr: TaskPR): number {
  if (pr.state !== "open") return -1;
  return STATUS_RANK[getPRStatusColor(pr)] ?? 0;
}

export function pickDefaultPR(prs: TaskPR[]): TaskPR | null {
  return selectWinningTaskPR(prs);
}
