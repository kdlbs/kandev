"use client";

import { useCallback, useState } from "react";
import { useTranslation } from "react-i18next";
import { useAppStore } from "@/components/state-provider";
import { useChangeRequestTaskTooltipState } from "@/components/integrations/use-change-request-task-tooltip-state";
import { getChangeRequestAggregateStatusColor } from "@/components/integrations/change-request-task-status-color";
import {
  getTaskPRsForCurrentWorkspace,
  useTaskPRTooltipHydration,
} from "@/hooks/domains/github/use-task-pr-tooltip-hydration";
import type { PRCIState, TaskPR } from "@/lib/types/github";
import type { TaskCIAutomationOptions } from "@/lib/types/github";
import { useTouchDrawer } from "@/hooks/use-compact-task-chrome";
import { derivePRTaskStatusSummary } from "./pr-task-status-summary";
import {
  createPRTaskIconDisclosureProps,
  PRTaskIconDrawer,
  PRTaskIconTooltip,
} from "./pr-task-icon-disclosure";
import { getTaskPRAutomationSummary, type TaskPRInfo } from "./pr-task-automation";
import { buildPRTaskIconAriaLabel } from "./pr-task-icon-aria";
import { getTaskPRWorkflowAttention, isWorkflowApprovalRequired } from "./pr-workflow-attention";
import {
  aggregatePRStatusColor,
  areAllOpenPRsReadyToMerge,
  getPRStatusColor,
  hasAnyPRMergeConflict,
  hasPRChecksInProgressForDisplay,
  hasPRMergeConflict,
  isPRDraft,
  isPRReadyToMerge,
  isPRWaitingOnBranchProtection,
  selectWinningTaskPR,
} from "./pr-task-status";
import {
  compactWorkflowApprovalIsNewerThanFullPRs,
  getCompactPRStatusAccessibleLabels,
  getCompactStaleWorkflowPRs,
  getProjectedPRRepository,
  getTaskPRIconCIState,
  getTaskPRIconCorner,
  getTaskPRIconDisclosureProjection,
  isCompactCIAuthoritative,
} from "./pr-task-workflow-projection";
import {
  getDisplayChecksState,
  getPRCIState,
  getPRCIStateAccessibleLabel,
  hasDisplayChecksObservation,
} from "./pr-ci-state";

export {
  aggregatePRStatusColor,
  areAllOpenPRsReadyToMerge,
  canAttemptPRMerge,
  getPRStatusColor,
  hasAnyPRMergeConflict,
  hasPRChecksInProgressForDisplay,
  hasPRChecksPassedForDisplay,
  hasPRChecksPassedWithoutReviewWaitForDisplay,
  hasPRMergeConflict,
  isPRAwaitingReview,
  isPRDraft,
  isPRQueued,
  isPRReadyToMerge,
  isPRWaitingOnBranchProtection,
  pickDefaultPR,
  prStatusRank,
  selectWinningTaskPR,
} from "./pr-task-status";

export type { TaskPRInfo } from "./pr-task-automation";
export { getTaskPRAutomationSummary } from "./pr-task-automation";
export { AutomationIndicatorDots } from "./pr-task-icon-disclosure";

const EMPTY_PRS: TaskPR[] = [];

/** Maps the task-level PR projection to the same visual language as live PRs. */
export function getPRAggregateStatusColor(state: string | null | undefined): string {
  return getChangeRequestAggregateStatusColor(state);
}

export function getPRLifecycleAccessibleLabel(
  pr: Partial<Pick<TaskPR, "state" | "is_draft" | "mergeable_state">>,
  t: ReturnType<typeof useTranslation>["t"],
): string | null {
  if (pr.state === "merged") return t("github:merged");
  if (pr.state === "closed") return t("github:closed");
  if (isPRDraft(pr)) return t("github:draft");
  if (pr.state === "open") return t("common:open");
  return null;
}

function getPRWorkflowAccessibleLabel(
  pr: TaskPR,
  t: ReturnType<typeof useTranslation>["t"],
): string | null {
  const workflowAttention = getTaskPRWorkflowAttention(pr);
  if (!workflowAttention) return null;
  if (isWorkflowApprovalRequired(workflowAttention)) {
    return t("github:workflowAwaitingApproval");
  }
  return t("github:workflowNeedsAttention");
}

function getPRChecksAccessibleLabel(
  pr: TaskPR,
  t: ReturnType<typeof useTranslation>["t"],
): string | null {
  const checksState = getDisplayChecksState(pr);
  if (checksState === "failure") return t("github:checksFailed");
  if (checksState === "success") return t("github:checksPassed");
  if (!hasPRChecksInProgressForDisplay(pr)) return null;
  if (hasDisplayChecksObservation(pr) || pr.checks_total <= 0) {
    return t("github:checksRunning");
  }

  const pendingCount = Math.max(1, pr.checks_total - pr.checks_passing);
  return t("github:checksPendingCount", { count: pendingCount });
}

function getPRMergeabilityAccessibleLabel(
  pr: TaskPR,
  t: ReturnType<typeof useTranslation>["t"],
): string | null {
  if (pr.mergeable_state === "behind") return t("github:behindBase");
  if (isPRWaitingOnBranchProtection(pr)) return t("github:blockedByBranchProtection");
  return null;
}

function getPRReviewAccessibleLabel(
  pr: TaskPR,
  t: ReturnType<typeof useTranslation>["t"],
): string | null {
  switch (pr.review_state) {
    case "changes_requested":
      return t("github:changesRequested");
    case "approved":
      return t("github:approved");
    case "pending":
      return t("github:pendingReview");
    default:
      return null;
  }
}

export function getPRStatusAccessibleLabels(
  pr: TaskPR,
  t: ReturnType<typeof useTranslation>["t"],
): string[] {
  const lifecycleLabel = getPRLifecycleAccessibleLabel(pr, t);
  if (pr.state !== "open") return lifecycleLabel ? [lifecycleLabel] : [];
  const ciState = getPRCIState(pr);

  const labels = [
    lifecycleLabel,
    getPRWorkflowAccessibleLabel(pr, t),
    ciState === "failed_in_progress" ? null : getPRChecksAccessibleLabel(pr, t),
    getPRCIStateAccessibleLabel(ciState, t),
    getPRMergeabilityAccessibleLabel(pr, t),
    getPRReviewAccessibleLabel(pr, t),
  ].filter((label): label is string => label !== null);
  return [...new Set(labels)];
}

function getTaskPRStatusAccessibleLabels(
  prs: TaskPR[],
  prInfo: TaskPRInfo | undefined,
  t: ReturnType<typeof useTranslation>["t"],
): string[] {
  if (prs.length > 0) {
    return [...new Set(prs.flatMap((pr) => getPRStatusAccessibleLabels(pr, t)))];
  }
  if (prInfo) return getCompactPRStatusAccessibleLabels(prInfo, t);
  return [];
}

function getCompactWinnerPR(prs: TaskPR[], prInfo: TaskPRInfo): TaskPR | null {
  const repository = getProjectedPRRepository(prInfo, prInfo.number)?.trim().toLowerCase();
  const candidates = prs.filter((pr) => {
    if (pr.pr_number !== prInfo.number) return false;
    if (!repository) return true;
    return `${pr.owner.trim()}/${pr.repo.trim()}`.toLowerCase() === repository;
  });
  return candidates.length === 1 ? candidates[0] : null;
}

export function PRTaskIcon({ taskId, prInfo }: { taskId: string; prInfo?: TaskPRInfo }) {
  const prs = useAppStore((state) => getTaskPRsForCurrentWorkspace(state, taskId));
  const hydration = useTaskPRTooltipHydration(taskId, { includeAutomation: true });
  const fullPRs = normalizeTaskPRs(prs);

  // Defensive: an upstream payload may briefly seed byTaskId[taskId] with a
  // non-array value (e.g. an empty object from a partial hydration). Bail
  // instead of falling through into a full-data summary, where for-of throws.
  if (fullPRs.length === 0 && !prInfo) return null;

  return (
    <PRTaskIconView
      taskId={taskId}
      prInfo={prInfo}
      prs={fullPRs}
      hydration={hydration}
      automationOptions={hydration.automationOptions}
    />
  );
}

export function normalizeTaskPRs(prs: unknown): TaskPR[] {
  return Array.isArray(prs) && prs.length > 0 ? prs : EMPTY_PRS;
}

type TaskPRIconPresentation = {
  hasFullData: boolean;
  singlePR: TaskPR | null;
  readyToMerge: boolean;
  allReadyToMerge: boolean;
  summaries: ReturnType<typeof derivePRTaskStatusSummary>[];
  iconColor: string;
  displayState: string | undefined;
  displayCount: number;
  ciState: PRCIState;
  cornerHasProgress: boolean;
  cornerHasFailure: boolean;
  hasWorkflowApprovalRequired: boolean;
};
export { getPRMultiStatusColor } from "./pr-task-status";

function getTaskPRIconStatusColor(
  prs: TaskPR[],
  prInfo: TaskPRInfo | undefined,
  compactSummaryAuthoritative: boolean,
): string {
  if (compactSummaryAuthoritative) {
    return getPRAggregateStatusColor(prInfo?.aggregateState ?? prInfo?.state);
  }
  return getTaskPRIconColor(prs, prInfo);
}

function getTaskPRIconDisplayState(
  hasFullData: boolean,
  singlePR: TaskPR | null,
  prInfo: TaskPRInfo | undefined,
  compactWorkflowApprovalAuthoritative: boolean,
): string | undefined {
  const state = compactWorkflowApprovalAuthoritative
    ? prInfo?.state
    : (singlePR?.state ?? (hasFullData ? undefined : prInfo?.state));
  return state?.toLowerCase();
}

function getTaskPRIconDisplayCount(
  prs: TaskPR[],
  prInfo: TaskPRInfo | undefined,
  hasFullData: boolean,
  compactWorkflowApprovalAuthoritative: boolean,
): number {
  if (!hasFullData || compactWorkflowApprovalAuthoritative) return prInfo?.count ?? 1;
  return prs.length;
}

function hasTaskWorkflowApproval(
  prs: TaskPR[],
  prInfo: TaskPRInfo | undefined,
  compactWorkflowApprovalAuthoritative: boolean,
): boolean {
  if (compactWorkflowApprovalAuthoritative) return prInfo?.workflowApprovalRequired === true;
  if (prs.length === 0) return prInfo?.workflowApprovalRequired === true;
  return prs.some((pr) => {
    const attention = getTaskPRWorkflowAttention(pr);
    return attention !== null && isWorkflowApprovalRequired(attention);
  });
}

function getStaleWorkflowPRs(prs: TaskPR[]) {
  return prs.flatMap((pr) => {
    const attention = getTaskPRWorkflowAttention(pr);
    if (!attention?.stale) return [];
    return [
      {
        number: pr.pr_number,
        repository: pr.owner && pr.repo ? `${pr.owner}/${pr.repo}` : undefined,
      },
    ];
  });
}

function getTaskPRIconPresentation(
  prs: TaskPR[],
  prInfo?: TaskPRInfo,
  compactWorkflowApprovalAuthoritative = false,
  compactCIAuthoritative = false,
): TaskPRIconPresentation {
  const hasFullData = prs.length > 0;
  const singlePR = prs.length === 1 ? prs[0] : null;
  const winner = selectWinningTaskPR(prs);
  const compactSummaryAuthoritative =
    compactWorkflowApprovalAuthoritative || compactCIAuthoritative;
  const useCompactSummary = !hasFullData || compactSummaryAuthoritative;
  const winnerPRs = winner ? [winner] : EMPTY_PRS;
  const readyToMerge = singlePR ? isPRReadyToMerge(singlePR) : false;
  let ciState: PRCIState;
  if (useCompactSummary) {
    ciState = getTaskPRIconCIState(prs, prInfo, compactWorkflowApprovalAuthoritative);
  } else {
    ciState = winner ? getPRCIState(winner) : "none";
  }
  return {
    hasFullData,
    singlePR,
    readyToMerge,
    allReadyToMerge: areAllOpenPRsReadyToMerge(prs),
    summaries: prs.map((pr) => derivePRTaskStatusSummary(pr, isPRReadyToMerge(pr))),
    iconColor: getTaskPRIconStatusColor(prs, prInfo, compactSummaryAuthoritative),
    displayState: getTaskPRIconDisplayState(
      hasFullData,
      singlePR,
      prInfo,
      compactWorkflowApprovalAuthoritative,
    ),
    displayCount: getTaskPRIconDisplayCount(
      prs,
      prInfo,
      hasFullData,
      compactWorkflowApprovalAuthoritative,
    ),
    ciState,
    ...getTaskPRIconCorner(
      useCompactSummary ? prs : winnerPRs,
      useCompactSummary ? prInfo : undefined,
      useCompactSummary,
    ),
    hasWorkflowApprovalRequired: hasTaskWorkflowApproval(
      prs,
      prInfo,
      compactWorkflowApprovalAuthoritative,
    ),
  };
}

function getTaskPRIconViewModel(
  prs: TaskPR[],
  prInfo: TaskPRInfo | undefined,
  automation: ReturnType<typeof getTaskPRAutomationSummary>,
  t: ReturnType<typeof useTranslation>["t"],
) {
  const compactWorkflowApprovalAuthoritative = compactWorkflowApprovalIsNewerThanFullPRs(
    prs,
    prInfo,
  );
  const compactCIAuthoritative = isCompactCIAuthoritative(prs, prInfo);
  const presentation = getTaskPRIconPresentation(
    prs,
    prInfo,
    compactWorkflowApprovalAuthoritative,
    compactCIAuthoritative,
  );
  const staleWorkflowPRs =
    compactWorkflowApprovalAuthoritative && prInfo
      ? getCompactStaleWorkflowPRs(prInfo)
      : getStaleWorkflowPRs(prs);
  const disclosure = getTaskPRIconDisclosureProjection(
    prs,
    presentation.summaries,
    prInfo,
    compactWorkflowApprovalAuthoritative,
    compactCIAuthoritative,
  );
  const statusLabels = getTaskPRIconStatusLabels(
    prs,
    prInfo,
    t,
    compactWorkflowApprovalAuthoritative || compactCIAuthoritative,
    compactWorkflowApprovalAuthoritative,
  );
  const statusNumber = getTaskPRIconStatusNumber(
    presentation.singlePR,
    prInfo,
    compactWorkflowApprovalAuthoritative || compactCIAuthoritative,
  );
  const compactSummaryAuthoritative =
    compactWorkflowApprovalAuthoritative || compactCIAuthoritative;
  const useCompactSummary = prs.length === 0 || compactSummaryAuthoritative;
  const winner = selectWinningTaskPR(prs);
  const conflictState = getTaskPRIconConflictState(prs, prInfo, winner, useCompactSummary);
  const ariaLabel = buildPRTaskIconAriaLabel({
    t,
    number: statusNumber,
    statusCount: presentation.displayCount > 1 ? presentation.displayCount : undefined,
    statusLabels,
    hasConflicts: conflictState.hasAnyMergeConflicts,
    autoFixEnabled: automation.autoFixEnabled,
    autoMergeEnabled: automation.autoMergeEnabled,
  });
  return {
    ...presentation,
    compactWorkflowApprovalAuthoritative,
    compactCIAuthoritative,
    staleWorkflowPRs,
    disclosureSummaries: disclosure.summaries,
    disclosurePRNumber: disclosure.identity?.number,
    disclosurePRRepository: disclosure.identity?.repository,
    disclosurePRCount: presentation.displayCount > 1 ? presentation.displayCount : disclosure.count,
    ...conflictState,
    ariaLabel,
  };
}

function getTaskPRIconStatusLabels(
  prs: TaskPR[],
  prInfo: TaskPRInfo | undefined,
  t: ReturnType<typeof useTranslation>["t"],
  compactSummaryAuthoritative: boolean,
  compactWorkflowApprovalAuthoritative: boolean,
) {
  if (compactSummaryAuthoritative && prInfo) {
    const compactWinner = getCompactWinnerPR(prs, prInfo);
    const siblingLabels = getCompactSiblingStatusAccessibleLabels(
      prs,
      compactWinner,
      t,
      compactWorkflowApprovalAuthoritative && prInfo.workflowApprovalRequired === false,
    );
    return [...new Set([...getCompactPRStatusAccessibleLabels(prInfo, t), ...siblingLabels])];
  }
  return getTaskPRStatusAccessibleLabels(prs, prInfo, t);
}

function getCompactSiblingStatusAccessibleLabels(
  prs: TaskPR[],
  compactWinner: TaskPR | null,
  t: ReturnType<typeof useTranslation>["t"],
  compactApprovalCleared: boolean,
): string[] {
  return prs
    .filter((pr) => pr !== compactWinner)
    .flatMap((pr) => {
      const labels = getPRStatusAccessibleLabels(pr, t);
      const attention = getTaskPRWorkflowAttention(pr);
      if (!compactApprovalCleared || !attention?.stale || !isWorkflowApprovalRequired(attention)) {
        return labels;
      }
      return labels.filter((label) => label !== t("github:workflowAwaitingApproval"));
    });
}

function getTaskPRIconStatusNumber(
  singlePR: TaskPR | null,
  prInfo: TaskPRInfo | undefined,
  compactSummaryAuthoritative: boolean,
): number | undefined {
  if (compactSummaryAuthoritative && prInfo) {
    return prInfo.workflowApprovalPRNumber ?? prInfo.ciPRNumber ?? prInfo.number;
  }
  return singlePR?.pr_number ?? prInfo?.number;
}

function getTaskPRIconConflictState(
  prs: TaskPR[],
  prInfo: TaskPRInfo | undefined,
  winner: TaskPR | null,
  useCompactSummary: boolean,
) {
  if (useCompactSummary) {
    const hasMergeConflicts = prInfo?.hasMergeConflicts === true;
    const compactWinner = prInfo ? getCompactWinnerPR(prs, prInfo) : null;
    const siblingConflicts = prs
      .filter((pr) => pr !== compactWinner)
      .some((pr) => hasPRMergeConflict(pr));
    return {
      hasMergeConflicts,
      hasAnyMergeConflicts:
        hasMergeConflicts || prInfo?.hasAnyMergeConflicts === true || siblingConflicts,
    };
  }
  return {
    hasMergeConflicts: winner !== null && hasPRMergeConflict(winner),
    hasAnyMergeConflicts: hasAnyPRMergeConflict(prs),
  };
}

function taskPRIconNeedsHydration(
  hasFullData: boolean,
  automationOptions: TaskCIAutomationOptions | null,
): boolean {
  if (!hasFullData) return true;
  return !automationOptions;
}

function PRTaskIconView({
  taskId,
  prInfo,
  prs,
  hydration,
  automationOptions,
}: {
  taskId: string;
  prInfo?: TaskPRInfo;
  prs: TaskPR[];
  hydration: ReturnType<typeof useTaskPRTooltipHydration>;
  automationOptions: TaskCIAutomationOptions | null;
}) {
  const { t } = useTranslation();
  const { hydrate } = hydration;
  const hasFullData = prs.length > 0;
  const usesTouchDrawer = useTouchDrawer();
  const [drawerOpen, setDrawerOpen] = useState(false);
  const automation = getTaskPRAutomationSummary(prs, prInfo, automationOptions);
  const viewModel = getTaskPRIconViewModel(prs, prInfo, automation, t);
  const needsHydration = taskPRIconNeedsHydration(hasFullData, automationOptions);
  const hydrateOnDisclosure = useCallback(() => {
    if (needsHydration) void hydrate();
  }, [hydrate, needsHydration]);
  const tooltip = useChangeRequestTaskTooltipState(hydrateOnDisclosure, {
    hoverable: true,
    openDelayMs: 500,
  });
  const {
    singlePR,
    readyToMerge,
    allReadyToMerge,
    iconColor,
    displayState,
    displayCount,
    hasWorkflowApprovalRequired,
    staleWorkflowPRs,
    disclosureSummaries,
    disclosurePRNumber,
    disclosurePRRepository,
    disclosurePRCount,
    hasMergeConflicts,
    ciState,
    cornerHasProgress,
    cornerHasFailure,
    ariaLabel,
  } = viewModel;
  const disclosureProps = createPRTaskIconDisclosureProps({
    taskId,
    prInfo,
    disclosurePRNumber,
    disclosurePRRepository,
    disclosurePRCount,
    prs,
    hasFullData,
    singlePR,
    readyToMerge,
    allReadyToMerge,
    displayState,
    displayCount,
    iconColor,
    ariaLabel,
    automation,
    hasMergeConflicts,
    ciState,
    cornerHasProgress,
    cornerHasFailure,
    hasWorkflowApprovalRequired,
    summaries: disclosureSummaries,
    staleWorkflowPRs,
    hydrationStatus: hydration.status,
  });

  return usesTouchDrawer ? (
    <PRTaskIconDrawer
      {...disclosureProps}
      open={drawerOpen}
      onOpenChange={(nextOpen) => {
        setDrawerOpen(nextOpen);
        if (nextOpen) hydrateOnDisclosure();
      }}
      t={t}
    />
  ) : (
    <PRTaskIconTooltip {...disclosureProps} tooltip={tooltip} />
  );
}

function getTaskPRIconColor(prs: TaskPR[], prInfo?: TaskPRInfo): string {
  if (prs.length === 1) return getPRStatusColor(prs[0]);
  if (prs.length > 1) return aggregatePRStatusColor(prs);
  return getPRAggregateStatusColor(prInfo?.aggregateState ?? prInfo?.state);
}
