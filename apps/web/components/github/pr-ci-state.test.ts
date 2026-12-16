import { describe, expect, it } from "vitest";
import type { TaskPR } from "@/lib/types/github";

const HEAD = "head-a";
const TIMESTAMP = "2026-11-10T12:00:00Z";
import {
  aggregatePRCIState,
  getDisplayChecksState,
  getPRCICornerActivity,
  getPRCIState,
  getTaskPRCornerProgress,
  hasDisplayChecksObservation,
  isAllSkippedCheckSummary,
  selectConflictPR,
  skippedCheckCount,
} from "./pr-ci-state";

function taskPR(overrides: Partial<TaskPR> = {}): TaskPR {
  return {
    id: "pr-1",
    workspace_id: "ws-1",
    task_id: "task-1",
    owner: "acme",
    repo: "widget",
    pr_number: 42,
    pr_url: "https://github.com/acme/widget/pull/42",
    pr_title: "CI bubble",
    head_branch: "feature/ci",
    base_branch: "main",
    author_login: "octocat",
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
    created_at: TIMESTAMP,
    merged_at: null,
    closed_at: null,
    last_synced_at: null,
    updated_at: TIMESTAMP,
    head_sha: HEAD,
    ...overrides,
  };
}

function withAttention(
  overrides: Partial<TaskPR>,
  attention: Partial<NonNullable<TaskPR["workflow_attention"]>>,
): TaskPR {
  return taskPR({
    head_sha: HEAD,
    ...overrides,
    workflow_attention: {
      state: "none",
      head_sha: HEAD,
      observed_at: TIMESTAMP,
      stale: false,
      runs: [],
      ...attention,
    },
  });
}

function currentDisplay(
  state: "success" | "failure" | "pending" | "unstable" | "",
  overrides: Record<string, unknown> = {},
  head = HEAD,
) {
  return {
    head_sha: head,
    observed: 2,
    skipped: 0,
    display: { state, observed_at: TIMESTAMP, ...overrides },
  };
}

describe("getPRCIState", () => {
  it("prioritizes failure over every other signal", () => {
    expect(getPRCIState(taskPR({ checks_state: "failure" }))).toBe("failed");
    expect(
      getPRCIState(withAttention({ checks_state: "failure" }, { state: "approval_required" })),
    ).toBe("failed");
  });

  it("shows approval even when no checks have started", () => {
    expect(getPRCIState(withAttention({}, { state: "approval_required" }))).toBe(
      "approval_required",
    );
  });

  it("keeps other workflow attention distinct from approval", () => {
    expect(getPRCIState(withAttention({}, { state: "action_required" }))).toBe("attention");
    expect(getPRCIState(taskPR({ checks_state: "unstable" }))).toBe("attention");
  });

  it("shows running work only from an explicit pending rollup", () => {
    expect(getPRCIState(taskPR({ checks_state: "pending" }))).toBe("in_progress");
    expect(getPRCIState(taskPR({ checks_state: "", checks_total: 4, checks_passing: 1 }))).toBe(
      "none",
    );
  });

  it("keeps successful, skipped-only, and unknown CI quiet", () => {
    expect(getPRCIState(taskPR({ checks_state: "success" }))).toBe("none");
    expect(getPRCIState(taskPR({ checks_state: "" }))).toBe("none");
    expect(
      getPRCIState(
        taskPR({
          check_summary: { head_sha: HEAD, observed: 2, skipped: 2 },
        }),
      ),
    ).toBe("none");
  });

  it("never infers CI from review, draft, queue, or mergeability", () => {
    expect(getPRCIState(taskPR({ review_state: "changes_requested" }))).toBe("none");
    expect(getPRCIState(taskPR({ mergeable_state: "draft" }))).toBe("none");
    expect(getPRCIState(taskPR({ mergeable_state: "dirty" }))).toBe("none");
    expect(getPRCIState(taskPR({ merge_queue_state: "queued" }))).toBe("none");
  });

  it("keeps draft CI independent from the muted main glyph", () => {
    expect(getPRCIState(taskPR({ mergeable_state: "draft", checks_state: "failure" }))).toBe(
      "failed",
    );
  });

  it("filters terminal pull requests", () => {
    expect(getPRCIState(taskPR({ state: "merged", checks_state: "failure" }))).toBe("none");
    expect(getPRCIState(taskPR({ state: "closed", checks_state: "pending" }))).toBe("none");
  });

  it("ignores workflow attention for a mismatched head", () => {
    expect(
      getPRCIState(
        withAttention({ head_sha: "head-b" }, { state: "approval_required", head_sha: HEAD }),
      ),
    ).toBe("none");
  });
});

describe("aggregatePRCIState", () => {
  it("returns none with no identity when every PR is quiet", () => {
    expect(aggregatePRCIState([taskPR({ checks_state: "success" })])).toEqual({
      state: "none",
      stale: false,
    });
  });

  it("selects the highest-priority state over open PRs", () => {
    const result = aggregatePRCIState([
      taskPR({ id: "a", pr_number: 42, checks_state: "pending" }),
      taskPR({ id: "b", pr_number: 43, checks_state: "failure" }),
      taskPR({ id: "c", pr_number: 44, state: "merged", checks_state: "failure" }),
    ]);
    expect(result.state).toBe("failed");
    expect(result.identity).toEqual({ number: 43, repository: "acme/widget" });
  });

  it("prefers fresh attention over stale evidence for the same state", () => {
    const result = aggregatePRCIState([
      withAttention({ id: "a", pr_number: 42 }, { state: "approval_required", stale: true }),
      withAttention({ id: "b", pr_number: 43 }, { state: "approval_required" }),
    ]);
    expect(result.state).toBe("approval_required");
    expect(result.stale).toBe(false);
    expect(result.identity?.number).toBe(43);
  });

  it("breaks ties with deterministic PR identity ordering", () => {
    const result = aggregatePRCIState([
      withAttention({ id: "a", pr_number: 48 }, { state: "action_required" }),
      withAttention({ id: "b", pr_number: 47 }, { state: "action_required" }),
    ]);
    expect(result.identity?.number).toBe(47);
  });

  it("keeps all-terminal associations quiet", () => {
    expect(
      aggregatePRCIState([
        taskPR({ id: "a", pr_number: 42, state: "merged", checks_state: "failure" }),
        taskPR({ id: "b", pr_number: 43, state: "closed", checks_state: "pending" }),
      ]).state,
    ).toBe("none");
  });
});

describe("display check reconciliation", () => {
  const display = (state: "success" | "failure" | "pending" | "unstable" | "", head = HEAD) => ({
    head_sha: head,
    observed: 2,
    skipped: 0,
    display: { state, observed_at: TIMESTAMP },
  });

  it("uses both signals only from one selected current-head observation", () => {
    const mixed = {
      ...display("failure"),
      display: {
        state: "failure" as const,
        observed_at: TIMESTAMP,
        source: "selected" as const,
        has_active_checks: true,
      },
    };
    const pr = taskPR({ checks_state: "failure", check_summary: mixed });
    expect(getPRCIState(pr)).toBe("failed_in_progress");
    expect(getPRCIState({ ...pr, head_sha: "head-b" })).toBe("failed");
    expect(
      getPRCIState({
        ...pr,
        check_summary: { ...mixed, display: { ...mixed.display, source: "rollup" } },
      }),
    ).toBe("failed");
    const running = taskPR({ pr_number: pr.pr_number + 1, check_summary: display("pending") });
    expect(aggregatePRCIState([running, pr]).identity?.number).toBe(pr.pr_number);
    expect(aggregatePRCIState([running, { ...pr, check_summary: display("failure") }]).state).toBe(
      "failed",
    );
  });

  it("uses the current-head display state over the provider aggregate", () => {
    expect(
      getPRCIState(taskPR({ checks_state: "failure", check_summary: display("pending") })),
    ).toBe("in_progress");
    expect(
      getPRCIState(taskPR({ checks_state: "failure", check_summary: display("success") })),
    ).toBe("none");
    expect(getPRCIState(taskPR({ checks_state: "failure", check_summary: display("") }))).toBe(
      "none",
    );
    expect(
      getPRCIState(taskPR({ checks_state: "pending", check_summary: display("failure") })),
    ).toBe("failed");
  });

  it("falls back to the aggregate for wrong-head or malformed display metadata", () => {
    expect(
      getPRCIState(
        taskPR({ checks_state: "failure", check_summary: display("success", "head-b") }),
      ),
    ).toBe("failed");
    expect(getPRCIState(taskPR({ checks_state: "failure", check_summary: null }))).toBe("failed");
    expect(
      getPRCIState(
        taskPR({
          checks_state: "failure",
          check_summary: {
            head_sha: HEAD,
            observed: 1,
            skipped: 0,
            display: { state: "surprise" as "success", observed_at: TIMESTAMP },
          },
        }),
      ),
    ).toBe("failed");
  });

  it("reports whether an explicit display observation exists", () => {
    expect(hasDisplayChecksObservation(taskPR({ check_summary: display("") }))).toBe(true);
    expect(
      hasDisplayChecksObservation(taskPR({ check_summary: display("pending", "head-b") })),
    ).toBe(false);
    expect(hasDisplayChecksObservation(taskPR({ check_summary: null }))).toBe(false);
    expect(
      getDisplayChecksState(taskPR({ checks_state: "failure", check_summary: display("") })),
    ).toBe("");
  });
});

describe("skipped metadata", () => {
  it("recognizes a nonempty all-skipped snapshot", () => {
    const pr = taskPR({ check_summary: { head_sha: HEAD, observed: 3, skipped: 3 } });
    expect(isAllSkippedCheckSummary(pr)).toBe(true);
    expect(skippedCheckCount(pr)).toBe(3);
  });

  it("does not treat mixed or empty snapshots as all skipped", () => {
    expect(
      isAllSkippedCheckSummary(
        taskPR({ check_summary: { head_sha: HEAD, observed: 3, skipped: 2 } }),
      ),
    ).toBe(false);
    expect(
      isAllSkippedCheckSummary(
        taskPR({ check_summary: { head_sha: HEAD, observed: 0, skipped: 0 } }),
      ),
    ).toBe(false);
  });

  it("ignores malformed or wrong-head metadata", () => {
    expect(
      isAllSkippedCheckSummary(
        taskPR({ check_summary: { head_sha: "head-b", observed: 2, skipped: 2 } }),
      ),
    ).toBe(false);
    expect(
      isAllSkippedCheckSummary(
        taskPR({ check_summary: { head_sha: HEAD, observed: 1, skipped: 2 } }),
      ),
    ).toBe(false);
    expect(skippedCheckCount(taskPR({ check_summary: null }))).toBe(0);
  });
});

describe("corner progress selection", () => {
  it("requires current-head display evidence for activity", () => {
    expect(getPRCICornerActivity(taskPR({ check_summary: currentDisplay("pending") }))).toBe(true);
    expect(getPRCICornerActivity(taskPR({ check_summary: currentDisplay("success") }))).toBe(false);
    expect(getPRCICornerActivity(taskPR({ checks_state: "pending" }))).toBe(false);
    expect(
      getPRCICornerActivity(taskPR({ check_summary: currentDisplay("pending", {}, "head-b") })),
    ).toBe(false);
    expect(
      getPRCICornerActivity(
        taskPR({
          check_summary: currentDisplay("failure", {
            source: "selected",
            has_active_checks: true,
          }),
        }),
      ),
    ).toBe(true);
    expect(
      getPRCICornerActivity(
        taskPR({
          check_summary: currentDisplay("failure", { source: "rollup", has_active_checks: true }),
        }),
      ),
    ).toBe(false);
  });

  it("combines approval with the same PR's running work", () => {
    const pr = withAttention(
      { check_summary: currentDisplay("pending") },
      { state: "approval_required" },
    );
    expect(getPRCIState(pr)).toBe("approval_required");
    expect(getTaskPRCornerProgress([pr])).toBe(true);
    expect(aggregatePRCIState([pr])).toMatchObject({
      state: "approval_required",
      hasProgress: true,
    });
  });

  it("never combines an approval hold with another PR's activity", () => {
    const held = withAttention({ pr_number: 42 }, { state: "approval_required" });
    const running = taskPR({ id: "b", pr_number: 43, check_summary: currentDisplay("pending") });
    expect(getTaskPRCornerProgress([held, running])).toBe(false);
    expect(aggregatePRCIState([held, running]).hasProgress).not.toBe(true);
  });

  it("uses the conflict representative's own activity", () => {
    const conflicted = taskPR({
      id: "conflict",
      pr_number: 42,
      has_merge_conflicts: true,
      mergeable_state: "dirty",
      check_summary: currentDisplay("pending"),
    });
    const runningSibling = taskPR({
      id: "sibling",
      pr_number: 43,
      check_summary: currentDisplay("pending"),
    });
    expect(selectConflictPR([conflicted, runningSibling])?.id).toBe("conflict");
    expect(getTaskPRCornerProgress([conflicted, runningSibling])).toBe(true);

    const idleConflict = { ...conflicted, check_summary: currentDisplay("success") };
    expect(getTaskPRCornerProgress([idleConflict, runningSibling])).toBe(false);
  });
});

describe("corner progress clearing", () => {
  it("keeps progress-only and failure-with-activity behavior independent", () => {
    const progressOnly = taskPR({ check_summary: currentDisplay("pending") });
    expect(getPRCIState(progressOnly)).toBe("in_progress");
    expect(getTaskPRCornerProgress([progressOnly])).toBe(false);

    const failureWithActivity = taskPR({
      check_summary: currentDisplay("failure", {
        source: "selected",
        has_active_checks: true,
      }),
    });
    expect(getPRCIState(failureWithActivity)).toBe("failed_in_progress");
    expect(getTaskPRCornerProgress([failureWithActivity])).toBe(true);
  });

  it("clears one layer without hiding the other", () => {
    const held = withAttention(
      { check_summary: currentDisplay("pending") },
      { state: "approval_required" },
    );
    const finished = {
      ...held,
      check_summary: currentDisplay("success"),
    };
    expect(getPRCIState(finished)).toBe("approval_required");
    expect(getTaskPRCornerProgress([finished])).toBe(false);

    const runningWithoutHold = taskPR({ check_summary: currentDisplay("pending") });
    expect(getPRCIState(runningWithoutHold)).toBe("in_progress");
    expect(getTaskPRCornerProgress([runningWithoutHold])).toBe(false);
  });

  it("breaks conflict ties deterministically and ignores terminal PRs", () => {
    const first = taskPR({ id: "a", pr_number: 48, has_merge_conflicts: true });
    const second = taskPR({ id: "b", pr_number: 47, has_merge_conflicts: true });
    const merged = taskPR({
      id: "c",
      pr_number: 1,
      state: "merged",
      has_merge_conflicts: true,
    });
    expect(selectConflictPR([first, second, merged])?.id).toBe("b");
  });
});
