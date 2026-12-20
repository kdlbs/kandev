import { describe, expect, it } from "vitest";
import { taskPRInfoFromSummary } from "./task-pr-info";
import type { TaskStatusSummary } from "./types/task-status-summary";

describe("taskPRInfoFromSummary workflow approval", () => {
  it("maps only an explicit approval flag from the bounded summary", () => {
    const approval = JSON.parse(
      '{"pull_request":{"number":42,"state":"open","workflow_approval_required":true}}',
    ) as TaskStatusSummary;
    const actionRequired = JSON.parse(
      '{"pull_request":{"number":43,"state":"open","attention":true,"aggregate_state":"failure"}}',
    ) as TaskStatusSummary;

    expect(taskPRInfoFromSummary(approval)?.workflowApprovalRequired).toBe(true);
    expect(taskPRInfoFromSummary(actionRequired)?.workflowApprovalRequired).not.toBe(true);
  });

  it("preserves explicit negative approval evidence and its freshness and disclosure identity", () => {
    const currentNegative = JSON.parse(
      '{"updated_at":"2026-09-30T12:00:00Z","pull_request":{"number":41,"state":"open","workflow_approval_required":false,"workflow_approval_pr_number":42,"workflow_approval_repository":"contributor/fork","workflow_approval_stale":true,"has_merge_conflicts":true,"merge_conflict_pr_number":43,"merge_conflict_repository":"org/repo"}}',
    ) as TaskStatusSummary;

    expect(taskPRInfoFromSummary(currentNegative)).toMatchObject({
      workflowApprovalRequired: false,
      workflowApprovalStale: true,
      workflowApprovalPRNumber: 42,
      workflowApprovalRepository: "contributor/fork",
      statusSummaryUpdatedAt: "2026-09-30T12:00:00Z",
      hasMergeConflicts: true,
      mergeConflictPRNumber: 43,
      mergeConflictRepository: "org/repo",
    });
  });
});

describe("taskPRInfoFromSummary CI state", () => {
  it("maps sibling conflict disclosure independently from the winner conflict", () => {
    const summary = JSON.parse(
      '{"pull_request":{"number":5953,"state":"open","has_merge_conflicts":false,"has_any_merge_conflicts":true}}',
    ) as TaskStatusSummary;

    const info = taskPRInfoFromSummary(summary);
    expect(info?.hasMergeConflicts).toBeUndefined();
    expect(info?.hasAnyMergeConflicts).toBe(true);
  });

  it("maps activity on the same compact failure and clears it on a replacement", () => {
    const mixed = JSON.parse(
      '{"pull_request":{"number":42,"ci_state":"failed","ci_has_active_checks":true,"corner_has_progress":true,"corner_has_failure":true}}',
    ) as TaskStatusSummary;
    expect(taskPRInfoFromSummary(mixed)?.cornerHasFailure).toBe(true);
    expect(taskPRInfoFromSummary(mixed)?.ciState).toBe("failed_in_progress");
    const cleared = JSON.parse(
      '{"pull_request":{"number":42,"ci_state":"failed"}}',
    ) as TaskStatusSummary;
    expect(taskPRInfoFromSummary(cleared)?.cornerHasFailure).toBeUndefined();
    expect(taskPRInfoFromSummary(cleared)?.ciState).toBe("failed");
  });

  it("maps explicit CI state with its representative identity", () => {
    const summary = JSON.parse(
      '{"updated_at":"2026-11-10T12:00:00Z","pull_request":{"number":42,"state":"open","ci_state":"failed","ci_pr_number":43,"ci_repository":"acme/widget","ci_stale":true}}',
    ) as TaskStatusSummary;

    expect(taskPRInfoFromSummary(summary)).toMatchObject({
      ciState: "failed",
      ciPRNumber: 43,
      ciRepository: "acme/widget",
      ciStale: true,
      statusSummaryUpdatedAt: "2026-11-10T12:00:00Z",
    });
  });

  it("maps an optional corner progress flag and clears it on omission", () => {
    const combined = JSON.parse(
      '{"pull_request":{"number":42,"state":"open","ci_state":"approval_required","corner_has_progress":true}}',
    ) as TaskStatusSummary;
    const cleared = JSON.parse(
      '{"pull_request":{"number":42,"state":"open","ci_state":"approval_required"}}',
    ) as TaskStatusSummary;

    expect(taskPRInfoFromSummary(combined)?.cornerHasProgress).toBe(true);
    expect(taskPRInfoFromSummary(cleared)?.cornerHasProgress).toBeUndefined();
  });

  it("keeps an explicit none distinct from legacy omission", () => {
    const explicitNone = JSON.parse(
      '{"pull_request":{"number":42,"state":"open","ci_state":"none"}}',
    ) as TaskStatusSummary;
    const legacy = JSON.parse('{"pull_request":{"number":42,"state":"open"}}') as TaskStatusSummary;

    expect(taskPRInfoFromSummary(explicitNone)?.ciState).toBe("none");
    expect(taskPRInfoFromSummary(legacy)?.ciState).toBeUndefined();
  });

  it("ignores unsupported CI values instead of inventing a bubble", () => {
    const summary = JSON.parse(
      '{"pull_request":{"number":42,"state":"open","ci_state":"exploded"}}',
    ) as TaskStatusSummary;

    expect(taskPRInfoFromSummary(summary)?.ciState).toBeUndefined();
  });
});
