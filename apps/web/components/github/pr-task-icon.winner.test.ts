import { describe, expect, it } from "vitest";
import {
  aggregatePRStatusColor,
  getPRMultiStatusColor,
  getPRStatusColor,
  pickDefaultPR,
  selectWinningTaskPR,
} from "./pr-task-icon";
import { makeTestPR } from "./pr-status-chip.test-fixtures";
import { CHANGE_REQUEST_STATUS_COLORS } from "@/components/integrations/change-request-task-status-color";

const HEAD_FAILURE = "head-failure";
const HEAD_RUNNING = "head-running";
const OBSERVED_AT = "2026-12-16T12:00:00Z";

const activeFailure = {
  head_sha: HEAD_FAILURE,
  check_summary: {
    head_sha: HEAD_FAILURE,
    observed: 2,
    skipped: 0,
    display: {
      state: "failure" as const,
      observed_at: OBSERVED_AT,
      source: "selected" as const,
      has_active_checks: true,
    },
  },
};

const running = {
  checks_state: "pending" as const,
  head_sha: HEAD_RUNNING,
  check_summary: {
    head_sha: HEAD_RUNNING,
    observed: 2,
    skipped: 0,
    display: { state: "pending" as const, observed_at: OBSERVED_AT },
  },
};

const workflowApproval = makeTestPR({
  id: "approval",
  pr_number: 150,
  head_sha: "head-approval",
  workflow_attention: {
    state: "approval_required",
    head_sha: "head-approval",
    observed_at: OBSERVED_AT,
    stale: false,
    runs: [],
  },
});

const workflowAttention = makeTestPR({
  id: "attention",
  pr_number: 140,
  head_sha: "head-action",
  workflow_attention: {
    state: "action_required",
    head_sha: "head-action",
    observed_at: OBSERVED_AT,
    stale: false,
    runs: [],
  },
});

const rankedPRs = [
  makeTestPR({
    id: "conflict-failed-active",
    pr_number: 200,
    has_merge_conflicts: true,
    ...activeFailure,
  }),
  makeTestPR({ id: "conflict-running", pr_number: 190, has_merge_conflicts: true, ...running }),
  makeTestPR({ id: "conflict-idle", pr_number: 180, has_merge_conflicts: true }),
  makeTestPR({ id: "failed-active", pr_number: 170, ...activeFailure }),
  makeTestPR({ id: "failed-idle", pr_number: 160, checks_state: "failure" }),
  workflowApproval,
  workflowAttention,
  makeTestPR({ id: "running", pr_number: 130, ...running }),
  makeTestPR({
    id: "awaiting-review",
    pr_number: 120,
    checks_state: "success",
    review_state: "pending",
    pending_review_count: 1,
  }),
  makeTestPR({
    id: "blocked",
    pr_number: 110,
    checks_state: "success",
    mergeable_state: "blocked",
  }),
  makeTestPR({ id: "queued", pr_number: 100, merge_queue_state: "queued" }),
  makeTestPR({
    id: "ready",
    pr_number: 90,
    checks_state: "success",
    review_state: "approved",
    mergeable_state: "clean",
  }),
  makeTestPR({ id: "passing", pr_number: 80, checks_state: "success", mergeable_state: "" }),
  makeTestPR({
    id: "neutral",
    pr_number: 70,
    checks_state: "",
    review_state: "",
    mergeable_state: "",
    checks_total: 0,
    checks_passing: 0,
  }),
];

const attentionPairs = rankedPRs.slice(0, -1).map((winner, index) => {
  return [winner.id, rankedPRs[index + 1].id, winner, rankedPRs[index + 1]] as const;
});

describe("selectWinningTaskPR", () => {
  // @covers AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-001.2
  it.each(attentionPairs)(
    "selects %s over %s by attention rank",
    (_winnerId, _loserId, winner, loser) => {
      expect(selectWinningTaskPR([loser, winner])?.id).toBe(winner.id);
    },
  );

  it("prefers any active non-draft PR to a more urgent draft and falls back to drafts", () => {
    const active = makeTestPR({ id: "active", pr_number: 99, checks_state: "" });
    const draftConflict = makeTestPR({
      id: "draft-conflict",
      pr_number: 1,
      mergeable_state: "draft",
      has_merge_conflicts: true,
    });
    const cleanDraft = makeTestPR({ id: "draft-neutral", pr_number: 2, mergeable_state: "draft" });

    expect(selectWinningTaskPR([draftConflict, active])?.id).toBe("active");
    expect(selectWinningTaskPR([cleanDraft, draftConflict])?.id).toBe("draft-conflict");
  });

  it("uses stored draft and review-decision facts for multi-PR ranking", () => {
    const active = makeTestPR({
      id: "active-approved",
      pr_number: 10,
      is_draft: false,
      checks_state: "success",
      review_state: "approved",
      review_count: 0,
      required_reviews: 2,
      review_decision_required: false,
      mergeable_state: "clean",
    });
    const draftConflict = makeTestPR({
      id: "draft-conflict",
      pr_number: 20,
      is_draft: true,
      checks_state: "failure",
      has_merge_conflicts: true,
      mergeable_state: "clean",
    });

    expect(selectWinningTaskPR([draftConflict, active])?.id).toBe("active-approved");
    expect(getPRMultiStatusColor(active)).toBe(CHANGE_REQUEST_STATUS_COLORS.ready);
    expect(aggregatePRStatusColor([active])).toBe(CHANGE_REQUEST_STATUS_COLORS.ready);
    expect(getPRStatusColor(active)).toBe(CHANGE_REQUEST_STATUS_COLORS.review);
  });

  it("selects closed before merged when all PRs are terminal", () => {
    const merged = makeTestPR({ id: "merged", state: "merged", pr_number: 2 });
    const closed = makeTestPR({ id: "closed", state: "closed", pr_number: 1 });
    expect(selectWinningTaskPR([merged, closed])?.id).toBe("closed");
  });

  it("treats a required approval shortfall as awaiting review", () => {
    const awaiting = makeTestPR({
      id: "approval-shortfall",
      pr_number: 200,
      checks_state: "success",
      review_state: "approved",
      review_count: 1,
      required_reviews: 2,
      mergeable_state: "clean",
    });
    const blocked = makeTestPR({
      id: "blocked",
      pr_number: 1,
      checks_state: "success",
      mergeable_state: "blocked",
    });
    expect(selectWinningTaskPR([blocked, awaiting])?.id).toBe("approval-shortfall");
  });

  it("breaks equal-rank ties by PR number and then URL", () => {
    const higherNumber = makeTestPR({
      id: "higher-number",
      pr_number: 43,
      checks_state: "failure",
    });
    const lowerNumber = makeTestPR({ id: "lower-number", pr_number: 42, checks_state: "failure" });
    const laterURL = makeTestPR({
      id: "later-url",
      pr_number: 42,
      pr_url: "https://github.com/z/repo/pull/42",
      checks_state: "failure",
    });
    const earlierURL = makeTestPR({
      id: "earlier-url",
      pr_number: 42,
      pr_url: "https://github.com/a/repo/pull/42",
      checks_state: "failure",
    });

    expect(selectWinningTaskPR([higherNumber, lowerNumber])?.id).toBe("lower-number");
    expect(selectWinningTaskPR([laterURL, earlierURL])?.id).toBe("earlier-url");
  });
});

describe("pickDefaultPR", () => {
  it("returns null for an empty list and selects the winning open PR", () => {
    expect(pickDefaultPR([])).toBeNull();
    expect(pickDefaultPR([rankedPRs[13], rankedPRs[4]])?.id).toBe("failed-idle");
  });

  it("prefers approval over running CI regardless of creation order", () => {
    const runningPR = makeTestPR({ id: "running-default", ...running });
    expect(pickDefaultPR([runningPR, workflowApproval])?.id).toBe("approval");
  });

  it("uses terminal status rank when every PR is terminal", () => {
    const merged = makeTestPR({ id: "merged", state: "merged", pr_number: 2 });
    const closed = makeTestPR({ id: "closed", state: "closed", pr_number: 1 });
    expect(pickDefaultPR([merged, closed])?.id).toBe("closed");
  });
});

describe("multi-PR status precedence", () => {
  it("uses an explicit review requirement even when required review count is zero", () => {
    const awaiting = makeTestPR({
      id: "ruleset-review-required",
      pr_number: 200,
      checks_state: "success",
      review_state: "",
      pending_review_count: 0,
      required_reviews: 0,
      review_decision_required: true,
      mergeable_state: "clean",
    });
    const ready = makeTestPR({
      id: "ready",
      pr_number: 1,
      checks_state: "success",
      review_state: "approved",
      required_reviews: 0,
      mergeable_state: "clean",
    });

    expect(getPRMultiStatusColor(awaiting)).toBe(CHANGE_REQUEST_STATUS_COLORS.review);
    expect(selectWinningTaskPR([ready, awaiting])?.id).toBe("ruleset-review-required");
  });

  it("honors a clear review decision with a blank review state", () => {
    const ready = makeTestPR({
      id: "review-decision-satisfied",
      checks_state: "success",
      review_state: "",
      review_count: 1,
      required_reviews: 2,
      review_decision_required: false,
      mergeable_state: "clean",
    });

    expect(getPRMultiStatusColor(ready)).toBe(CHANGE_REQUEST_STATUS_COLORS.ready);
  });

  it("treats pending review with passed checks as awaiting review without review counts", () => {
    const awaiting = makeTestPR({
      id: "awaiting",
      pr_number: 200,
      checks_state: "success",
      review_state: "pending",
      pending_review_count: 0,
      required_reviews: 0,
      mergeable_state: "",
    });
    const ready = makeTestPR({
      id: "ready",
      pr_number: 1,
      checks_state: "success",
      review_state: "approved",
      required_reviews: 0,
      mergeable_state: "clean",
    });

    expect(getPRStatusColor(awaiting)).toBe(CHANGE_REQUEST_STATUS_COLORS.review);
    expect(selectWinningTaskPR([ready, awaiting])?.id).toBe("awaiting");
    expect(aggregatePRStatusColor([ready, awaiting])).toBe(CHANGE_REQUEST_STATUS_COLORS.review);
  });

  it("keeps pending review ahead of branch protection when checks have not passed", () => {
    const pr = makeTestPR({
      checks_state: "",
      checks_total: 0,
      checks_passing: 0,
      review_state: "pending",
      pending_review_count: 0,
      required_reviews: 0,
      mergeable_state: "blocked",
    });

    expect(getPRStatusColor(pr)).toBe(CHANGE_REQUEST_STATUS_COLORS.warning);
  });

  it("does not treat an explicitly clear dirty mergeability state as a conflict", () => {
    const pr = makeTestPR({
      checks_state: "success",
      review_state: "approved",
      required_reviews: 0,
      mergeable_state: "dirty",
      has_merge_conflicts: false,
    });

    expect(getPRStatusColor(pr)).toBe(CHANGE_REQUEST_STATUS_COLORS.passing);
  });

  it("keeps a ready PR emerald when selected display checks are pending", () => {
    const pr = makeTestPR({
      checks_state: "success",
      review_state: "approved",
      required_reviews: 0,
      mergeable_state: "clean",
      head_sha: "head-ready",
      check_summary: {
        head_sha: "head-ready",
        observed: 1,
        skipped: 0,
        display: { state: "pending", observed_at: OBSERVED_AT },
      },
    });

    expect(getPRStatusColor(pr)).toBe(CHANGE_REQUEST_STATUS_COLORS.ready);
  });
});
