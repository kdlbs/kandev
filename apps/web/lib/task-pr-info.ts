import type { PRCIState } from "@/lib/types/github";
import type { TaskStatusSummary } from "@/lib/types/task-status-summary";

export type TaskPRInfo = {
  number: number;
  state: string;
  count?: number;
  aggregateState?: string;
  autoFixEnabled?: boolean;
  autoMergeEnabled?: boolean;
  hasMergeConflicts?: boolean;
  hasAnyMergeConflicts?: boolean;
  ciState?: PRCIState;
  ciPRNumber?: number;
  ciRepository?: string;
  ciStale?: boolean;
  cornerHasProgress?: boolean;
  cornerHasFailure?: boolean;
  workflowApprovalRequired?: boolean;
  workflowApprovalStale?: boolean;
  workflowApprovalPRNumber?: number;
  workflowApprovalRepository?: string;
  mergeConflictPRNumber?: number;
  mergeConflictRepository?: string;
  statusSummaryUpdatedAt?: string;
};

type TaskPRSummary = NonNullable<TaskStatusSummary["pull_request"]>;

function capitalize(value: string): string {
  return value.length > 0 ? value[0].toUpperCase() + value.slice(1) : value;
}

/** Map the bounded task-level PR projection to the shared task icon shape. */
export function taskPRInfoFromSummary(
  summary: TaskStatusSummary | null | undefined,
): TaskPRInfo | undefined {
  const pullRequest = summary?.pull_request;
  if (!pullRequest?.number) return undefined;
  return {
    number: pullRequest.number,
    state: capitalize(pullRequest.state ?? pullRequest.aggregate_state ?? "open"),
    ...(typeof pullRequest.count === "number" ? { count: pullRequest.count } : {}),
    aggregateState: pullRequest.aggregate_state,
    ...taskPRAutomationInfo(pullRequest),
    ...taskPRConflictInfo(pullRequest),
    ...taskPRCISummaryInfo(pullRequest),
    ...taskPRWorkflowApprovalInfo(pullRequest, summary?.updated_at),
  };
}

const PR_CI_STATES: readonly Exclude<PRCIState, "failed_in_progress">[] = [
  "none",
  "failed",
  "approval_required",
  "attention",
  "in_progress",
];

function taskPRCISummaryInfo(pullRequest: TaskPRSummary): Partial<TaskPRInfo> {
  const state = PR_CI_STATES.find((state) => state === pullRequest.ci_state);
  if (!state) return {};
  return {
    ciState:
      state === "failed" && pullRequest.ci_has_active_checks === true
        ? "failed_in_progress"
        : state,
    ...(pullRequest.ci_pr_number ? { ciPRNumber: pullRequest.ci_pr_number } : {}),
    ...(pullRequest.ci_repository ? { ciRepository: pullRequest.ci_repository } : {}),
    ...(pullRequest.ci_stale ? { ciStale: true } : {}),
    ...(pullRequest.corner_has_failure ? { cornerHasFailure: true } : {}),
    ...(pullRequest.corner_has_progress ? { cornerHasProgress: true } : {}),
  };
}

function taskPRAutomationInfo(pullRequest: TaskPRSummary): Partial<TaskPRInfo> {
  return {
    ...(pullRequest.auto_fix_enabled ? { autoFixEnabled: true } : {}),
    ...(pullRequest.auto_merge_enabled ? { autoMergeEnabled: true } : {}),
  };
}

function taskPRConflictInfo(pullRequest: TaskPRSummary): Partial<TaskPRInfo> {
  return {
    ...(pullRequest.has_merge_conflicts ? { hasMergeConflicts: true } : {}),
    ...(pullRequest.has_any_merge_conflicts ? { hasAnyMergeConflicts: true } : {}),
    ...(pullRequest.merge_conflict_pr_number
      ? { mergeConflictPRNumber: pullRequest.merge_conflict_pr_number }
      : {}),
    ...(pullRequest.merge_conflict_repository
      ? { mergeConflictRepository: pullRequest.merge_conflict_repository }
      : {}),
  };
}

function taskPRWorkflowApprovalInfo(
  pullRequest: TaskPRSummary,
  updatedAt: string | undefined,
): Partial<TaskPRInfo> {
  return {
    ...(typeof pullRequest.workflow_approval_required === "boolean"
      ? { workflowApprovalRequired: pullRequest.workflow_approval_required }
      : {}),
    ...(pullRequest.workflow_approval_stale ? { workflowApprovalStale: true } : {}),
    ...(pullRequest.workflow_approval_pr_number
      ? { workflowApprovalPRNumber: pullRequest.workflow_approval_pr_number }
      : {}),
    ...(pullRequest.workflow_approval_repository
      ? { workflowApprovalRepository: pullRequest.workflow_approval_repository }
      : {}),
    ...(updatedAt ? { statusSummaryUpdatedAt: updatedAt } : {}),
  };
}
