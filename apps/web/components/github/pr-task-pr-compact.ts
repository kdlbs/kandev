import type { useTranslation } from "react-i18next";
import type { TaskPRInfo } from "./pr-task-automation";
import type { TaskPR } from "@/lib/types/github";
import { getPRCIStateAccessibleLabel, getTaskPRCornerProgress } from "./pr-ci-state";

/**
 * Progress layer for the selected corner. A newer compact summary owns both
 * layers; otherwise the full records select their own conflict or CI PR.
 */
export function getTaskPRIconCornerHasProgress(
  prs: TaskPR[],
  prInfo: TaskPRInfo | undefined,
  compactSummaryAuthoritative: boolean,
): boolean {
  if (prs.length === 0) return prInfo?.cornerHasProgress === true;
  if (!prInfo) return getTaskPRCornerProgress(prs);
  if (compactSummaryAuthoritative) return prInfo.cornerHasProgress === true;
  return getTaskPRCornerProgress(prs);
}

export function compactProgressRowMissing(prInfo: TaskPRInfo): boolean {
  if (prInfo.cornerHasProgress !== true) return false;
  const identity = compactProgressIdentity(prInfo);
  const ciNumber = prInfo.ciPRNumber ?? prInfo.number;
  const sameCorner =
    identity.number === ciNumber &&
    normalizeCompactRepository(identity.repository) ===
      normalizeCompactRepository(prInfo.ciRepository);
  if (sameCorner && (prInfo.ciState === "in_progress" || prInfo.ciState === "failed_in_progress")) {
    return false;
  }
  return true;
}

function normalizeCompactRepository(repository: string | undefined): string | undefined {
  const normalized = repository?.trim().toLowerCase();
  return normalized || undefined;
}

export function compactProgressIdentity(prInfo: TaskPRInfo) {
  if (prInfo.hasMergeConflicts === true) {
    return {
      number: prInfo.mergeConflictPRNumber ?? prInfo.number,
      repository: prInfo.mergeConflictRepository,
    };
  }
  return {
    number: prInfo.ciPRNumber ?? prInfo.number,
    repository: prInfo.ciRepository,
  };
}

export function getCompactStaleWorkflowPRs(prInfo: TaskPRInfo) {
  if (prInfo.workflowApprovalRequired !== true || !prInfo.workflowApprovalStale) return [];
  return [
    {
      number: prInfo.workflowApprovalPRNumber ?? prInfo.number,
      repository: prInfo.workflowApprovalRepository,
    },
  ];
}

export function getProjectedPRRepository(prInfo: TaskPRInfo | undefined, number: number) {
  if (!prInfo) return undefined;
  if (
    prInfo.workflowApprovalRequired === true &&
    (prInfo.workflowApprovalPRNumber ?? prInfo.number) === number
  ) {
    return prInfo.workflowApprovalRepository;
  }
  if (
    prInfo.hasMergeConflicts === true &&
    (prInfo.mergeConflictPRNumber ?? prInfo.number) === number
  ) {
    return prInfo.mergeConflictRepository;
  }
  return undefined;
}

function compactPRLifecycleLabel(
  state: string,
  t: ReturnType<typeof useTranslation>["t"],
): string | null {
  switch (state.toLowerCase()) {
    case "merged":
      return t("github:merged");
    case "closed":
      return t("github:closed");
    case "draft":
      return t("github:draft");
    case "open":
      return t("common:open");
    default:
      return null;
  }
}

function compactPRAggregateLabel(
  state: string | undefined,
  t: ReturnType<typeof useTranslation>["t"],
): string | null {
  switch (state?.toLowerCase()) {
    case "failure":
      return t("github:needsAttention");
    case "pending":
      return t("common:pending");
    case "awaiting_review":
      return t("github:pendingReview");
    case "blocked":
      return t("github:blocked");
    case "ready":
      return null;
    case "queued":
      return t("github:mergeQueueStateQueued");
    case "passing":
      return t("github:checksPassed");
    case "draft":
      return t("github:draft");
    case "merged":
      return t("github:merged");
    case "closed":
      return t("github:closed");
    default:
      return null;
  }
}

export function getCompactPRStatusAccessibleLabels(
  prInfo: TaskPRInfo,
  t: ReturnType<typeof useTranslation>["t"],
): string[] {
  return [
    compactPRLifecycleLabel(prInfo.state, t),
    compactPRAggregateLabel(prInfo.aggregateState, t),
    prInfo.workflowApprovalRequired ? t("github:workflowAwaitingApproval") : null,
    getPRCIStateAccessibleLabel(prInfo.ciState, t),
    prInfo.cornerHasProgress === true &&
    prInfo.ciState !== "in_progress" &&
    prInfo.ciState !== "failed_in_progress"
      ? t("github:checksRunning")
      : null,
  ]
    .filter((label): label is string => label !== null)
    .filter((label, index, labels) => labels.indexOf(label) === index);
}
