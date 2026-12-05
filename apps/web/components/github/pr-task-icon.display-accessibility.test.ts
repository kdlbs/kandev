import { describe, expect, it } from "vitest";
import type { TaskPR } from "@/lib/types/github";
import { getPRStatusAccessibleLabels } from "./pr-task-icon";

function makePR(overrides: Partial<TaskPR> = {}): TaskPR {
  return {
    id: "id",
    workspace_id: "workspace-1",
    task_id: "task",
    owner: "o",
    repo: "r",
    pr_number: 1,
    pr_url: "",
    pr_title: "Test PR",
    head_branch: "feat",
    base_branch: "main",
    author_login: "alice",
    state: "open",
    review_state: "",
    checks_state: "",
    mergeable_state: "",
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
    last_synced_at: null,
    updated_at: "",
    ...overrides,
  };
}

const translate = ((key: string, values?: { count?: number }) =>
  values?.count == null ? key : `${key}:${values.count}`) as unknown as Parameters<
  typeof getPRStatusAccessibleLabels
>[1];

function displaySummary(state: "success" | "failure" | "pending" | "unstable" | "") {
  return {
    head_sha: "head-a",
    observed: 2,
    skipped: 0,
    display: { state, observed_at: "2026-11-10T12:00:00Z" },
  };
}

describe("display check accessible labels", () => {
  it("uses the unnumbered running label when only display evidence exists", () => {
    const labels = getPRStatusAccessibleLabels(
      makePR({
        head_sha: "head-a",
        checks_state: "failure",
        checks_total: 5,
        checks_passing: 2,
        check_summary: displaySummary("pending"),
      }),
      translate,
    );
    expect(labels).toContain("github:checksRunning");
    expect(labels).not.toContain("github:checksPendingCount:3");
  });

  it("keeps numbered pending counts for legacy provider-only evidence", () => {
    const labels = getPRStatusAccessibleLabels(
      makePR({
        checks_state: "pending",
        checks_total: 5,
        checks_passing: 2,
      }),
      translate,
    );
    expect(labels).toContain("github:checksPendingCount:3");
  });
});
