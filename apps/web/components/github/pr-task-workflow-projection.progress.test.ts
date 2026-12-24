import { describe, expect, it } from "vitest";
import type { TaskPR } from "@/lib/types/github";
import type { TFunction } from "i18next";
import type { TaskPRInfo } from "./pr-task-automation";
import {
  applyCompactCIDisclosure,
  getCompactPRStatusAccessibleLabels,
  getCompactWorkflowStatusSummaries,
  getTaskPRIconCorner,
} from "./pr-task-workflow-projection";
import { derivePRTaskStatusSummary } from "./pr-task-status-summary";

const HEAD = "head-a";
const OLD_SYNC = "2026-09-30T11:00:00Z";
const NEW_SUMMARY = "2026-09-30T12:00:00Z";
const OBSERVED_AT = "2026-09-30T11:30:00Z";

function makePR(overrides: Partial<TaskPR> = {}): TaskPR {
  return {
    id: "pr-1",
    workspace_id: "workspace-1",
    task_id: "task-1",
    owner: "org",
    repo: "repo",
    pr_number: 42,
    pr_url: "",
    pr_title: "Test PR",
    head_branch: "feature",
    base_branch: "main",
    author_login: "alice",
    state: "open",
    review_state: "",
    checks_state: "",
    mergeable_state: "clean",
    review_count: 0,
    pending_review_count: 0,
    comment_count: 0,
    unresolved_review_threads: 0,
    checks_total: 0,
    checks_passing: 0,
    additions: 0,
    deletions: 0,
    created_at: "",
    merged_at: null,
    closed_at: null,
    last_synced_at: OLD_SYNC,
    updated_at: OLD_SYNC,
    head_sha: HEAD,
    ...overrides,
  };
}

function pendingDisplay() {
  return {
    head_sha: HEAD,
    observed: 2,
    skipped: 0,
    display: { state: "pending" as const, observed_at: OBSERVED_AT },
  };
}

function makePRInfo(overrides: Partial<TaskPRInfo> = {}): TaskPRInfo {
  return {
    number: 42,
    state: "open",
    statusSummaryUpdatedAt: NEW_SUMMARY,
    ciState: "approval_required",
    workflowApprovalRequired: true,
    ...overrides,
  };
}

const t = ((key: string) => key) as unknown as TFunction;

function approvedPR(overrides: Partial<TaskPR> = {}): TaskPR {
  return makePR({
    check_summary: pendingDisplay(),
    workflow_attention: {
      state: "approval_required",
      head_sha: HEAD,
      observed_at: OBSERVED_AT,
      stale: false,
      runs: [],
    },
    ...overrides,
  });
}

describe("compact corner progress", () => {
  it("uses full-record activity when the compact summary is not newer", () => {
    expect(getTaskPRIconCorner([approvedPR()], makePRInfo(), false)).toHaveProperty(
      "cornerHasProgress",
      true,
    );
    expect(
      getTaskPRIconCorner(
        [
          approvedPR({
            head_sha: "head-b",
            check_summary: { ...pendingDisplay(), head_sha: HEAD },
            workflow_attention: {
              state: "approval_required",
              head_sha: "head-b",
              observed_at: OBSERVED_AT,
              stale: false,
              runs: [],
            },
          }),
        ],
        makePRInfo(),
        false,
      ),
    ).toHaveProperty("cornerHasProgress", false);
  });

  it("keeps a newer compact omission as an explicit clear", () => {
    expect(
      getTaskPRIconCorner([approvedPR()], makePRInfo({ cornerHasProgress: true }), true),
    ).toHaveProperty("cornerHasProgress", true);
    expect(getTaskPRIconCorner([approvedPR()], makePRInfo(), true)).toHaveProperty(
      "cornerHasProgress",
      false,
    );
  });

  it("uses the compact flag when no full records are available", () => {
    expect(getTaskPRIconCorner([], makePRInfo({ cornerHasProgress: true }), false)).toHaveProperty(
      "cornerHasProgress",
      true,
    );
    expect(getTaskPRIconCorner([], makePRInfo(), false)).toHaveProperty("cornerHasProgress", false);
  });

  it("names running checks alongside the compact approval reason", () => {
    const labels = getCompactPRStatusAccessibleLabels(makePRInfo({ cornerHasProgress: true }), t);
    expect(labels).toContain("github:checksRunning");
    expect(labels).toContain("github:workflowAwaitingApproval");
  });

  it("adds one running row for compact approval with activity", () => {
    const summaries = getCompactWorkflowStatusSummaries(
      makePRInfo({ cornerHasProgress: true }),
      true,
    );
    const rows = summaries.flatMap((summary) => summary.rows);
    expect(rows.filter((row) => row.status === "awaiting_approval")).toHaveLength(1);
    expect(rows.filter((row) => row.status === "in_progress")).toHaveLength(1);
  });

  it("does not duplicate a progress-only compact row", () => {
    const summaries = getCompactWorkflowStatusSummaries(
      makePRInfo({
        ciState: "in_progress",
        workflowApprovalRequired: false,
        cornerHasProgress: true,
      }),
      true,
    );
    const rows = summaries.flatMap((summary) => summary.rows);
    expect(rows.filter((row) => row.status === "in_progress")).toHaveLength(1);
    expect(rows.filter((row) => row.status === "awaiting_approval")).toHaveLength(0);
  });
});

describe("compact progress reconciliation across PRs", () => {
  it("adds conflict progress even when another PR supplies failed progress", () => {
    const summaries = getCompactWorkflowStatusSummaries(
      makePRInfo({
        number: 42,
        workflowApprovalRequired: false,
        hasMergeConflicts: true,
        mergeConflictPRNumber: 42,
        ciState: "failed_in_progress",
        ciPRNumber: 43,
        ciRepository: "org/repo",
        cornerHasProgress: true,
      }),
      true,
    );
    const conflictSummary = summaries.find((summary) => summary.number === 42);
    const failedSummary = summaries.find((summary) => summary.number === 43);
    expect(conflictSummary?.rows.filter((row) => row.status === "in_progress")).toHaveLength(1);
    expect(conflictSummary?.rows.filter((row) => row.status === "conflicts")).toHaveLength(1);
    expect(failedSummary?.rows.filter((row) => row.status === "failed_in_progress")).toHaveLength(
      1,
    );
  });

  it("replaces stale check outcomes on the conflict PR with current activity", () => {
    const conflictPR = makePR({ pr_number: 42, checks_state: "success" });
    const failedPR = makePR({ id: "pr-2", pr_number: 43, checks_state: "failure" });
    const stale = derivePRTaskStatusSummary(conflictPR, false);
    const failed = derivePRTaskStatusSummary(failedPR, false);
    const summaries = applyCompactCIDisclosure(
      [stale, failed],
      [conflictPR, failedPR],
      makePRInfo({
        number: 42,
        workflowApprovalRequired: false,
        hasMergeConflicts: true,
        mergeConflictPRNumber: 42,
        ciState: "failed",
        ciPRNumber: 43,
        ciRepository: "org/repo",
        cornerHasProgress: true,
      }),
      true,
    );
    const conflictSummary = summaries.find((summary) => summary.number === 42);
    expect(conflictSummary?.rows.some((row) => row.status === "passed")).toBe(false);
    expect(conflictSummary?.rows.filter((row) => row.status === "in_progress")).toHaveLength(1);
  });
});

describe("compact progress preserves independent failure evidence", () => {
  const failedActivity = {
    head_sha: HEAD,
    observed: 2,
    skipped: 0,
    display: {
      state: "failure" as const,
      observed_at: OBSERVED_AT,
      source: "selected" as const,
      has_active_checks: true,
    },
  };

  it("keeps a combined failed-in-progress row when progress belongs to the conflict PR", () => {
    const conflictPR = makePR({ pr_number: 42, check_summary: failedActivity });
    const siblingPR = makePR({ id: "pr-2", pr_number: 43, checks_state: "failure" });
    const summaries = applyCompactCIDisclosure(
      [derivePRTaskStatusSummary(conflictPR, false), derivePRTaskStatusSummary(siblingPR, false)],
      [conflictPR, siblingPR],
      makePRInfo({
        number: 42,
        workflowApprovalRequired: false,
        hasMergeConflicts: true,
        mergeConflictPRNumber: 42,
        ciState: "failed_in_progress",
        ciPRNumber: 43,
        ciRepository: "org/repo",
        cornerHasProgress: true,
      }),
      true,
    );
    const conflictSummary = summaries.find((summary) => summary.number === 42);
    expect(conflictSummary?.rows.filter((row) => row.status === "failed_in_progress")).toHaveLength(
      1,
    );
    expect(conflictSummary?.rows.filter((row) => row.status === "in_progress")).toHaveLength(0);
  });

  it("keeps an independent failure and adds current activity when they are separate", () => {
    const conflictPR = makePR({ pr_number: 42, checks_state: "failure" });
    const siblingPR = makePR({ id: "pr-2", pr_number: 43, checks_state: "failure" });
    const summaries = applyCompactCIDisclosure(
      [derivePRTaskStatusSummary(conflictPR, false), derivePRTaskStatusSummary(siblingPR, false)],
      [conflictPR, siblingPR],
      makePRInfo({
        number: 42,
        workflowApprovalRequired: false,
        hasMergeConflicts: true,
        mergeConflictPRNumber: 42,
        ciState: "failed_in_progress",
        ciPRNumber: 43,
        ciRepository: "org/repo",
        cornerHasProgress: true,
      }),
      true,
    );
    const conflictSummary = summaries.find((summary) => summary.number === 42);
    expect(conflictSummary?.rows.filter((row) => row.status === "failed")).toHaveLength(1);
    expect(conflictSummary?.rows.filter((row) => row.status === "in_progress")).toHaveLength(1);
  });
});
