import { describe, expect, it } from "vitest";
import type { TaskPR } from "@/lib/types/github";
import {
  hasPRChecksInProgressForDisplay,
  hasPRChecksPassedForDisplay,
  isPRReadyToMerge,
} from "./pr-task-icon";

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

function displaySummary(state: "success" | "failure" | "pending" | "unstable" | "") {
  return {
    head_sha: "head-sha",
    observed: 2,
    skipped: 0,
    display: { state, observed_at: "2026-11-10T12:00:00Z" },
  };
}

describe("display check reconciliation", () => {
  it("does not authorize merge from a display success while the provider reports failure", () => {
    expect(
      isPRReadyToMerge(
        makePR({
          state: "open",
          review_state: "approved",
          checks_state: "failure",
          check_summary: displaySummary("success"),
          head_sha: "head-sha",
          mergeable_state: "clean",
        }),
      ),
    ).toBe(false);
  });

  it("uses display progress as the display classification", () => {
    const pr = makePR({
      checks_state: "failure",
      check_summary: displaySummary("pending"),
      head_sha: "head-sha",
    });
    expect(hasPRChecksInProgressForDisplay(pr)).toBe(true);
    expect(hasPRChecksPassedForDisplay(pr)).toBe(false);
  });

  it("lets an explicit empty display state outrank older aggregate counts", () => {
    const pr = makePR({
      checks_state: "",
      checks_total: 4,
      checks_passing: 1,
      check_summary: displaySummary(""),
      head_sha: "head-sha",
    });
    expect(hasPRChecksInProgressForDisplay(pr)).toBe(false);
    expect(hasPRChecksPassedForDisplay(pr)).toBe(false);
  });
});
