import { describe, expect, it } from "vitest";
import type { TaskPR } from "@/lib/types/github";
import { CHANGE_REQUEST_STATUS_COLORS } from "@/components/integrations/change-request-task-status-color";
import { getPRStatusColor } from "./pr-task-icon";

function makePR(overrides: Partial<TaskPR> = {}): TaskPR {
  return {
    id: "pr-1",
    workspace_id: "workspace-1",
    task_id: "task-1",
    owner: "acme",
    repo: "widget",
    pr_number: 42,
    pr_url: "https://github.com/acme/widget/pull/42",
    pr_title: "PR",
    head_branch: "feat",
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
    last_synced_at: null,
    updated_at: "",
    ...overrides,
  };
}

describe("getPRStatusColor conflict and explicit-empty evidence", () => {
  it("returns danger for an independent conflict flag even when mergeability is clean", () => {
    const pr = makePR({
      checks_state: "pending",
      mergeable_state: "clean",
      has_merge_conflicts: true,
    });
    expect(getPRStatusColor(pr)).toBe(CHANGE_REQUEST_STATUS_COLORS.danger);
  });

  it("does not treat an explicit empty selected-check snapshot as readiness", () => {
    const pr = makePR({
      checks_state: "failure",
      checks_total: 4,
      checks_passing: 1,
      mergeable_state: "clean",
      head_sha: "head-a",
      check_summary: {
        head_sha: "head-a",
        observed: 4,
        skipped: 0,
        display: { state: "", observed_at: "2026-12-04T12:00:00Z" },
      },
    });
    expect(getPRStatusColor(pr)).toBe(CHANGE_REQUEST_STATUS_COLORS.muted);
  });
});
