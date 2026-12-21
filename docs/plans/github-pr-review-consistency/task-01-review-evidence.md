---
id: "01-review-evidence"
specification_version: 1
title: "Unify review evidence across GitHub readers"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-INTEGRATIONS-GITHUB-PR-REVIEW-CONSISTENCY-001
system_design:
  - ../../specs/integrations/system-design/github-pr-review-consistency.md
acceptance_criteria:
  - AC-INTEGRATIONS-GITHUB-PR-REVIEW-CONSISTENCY-001.1
  - AC-INTEGRATIONS-GITHUB-PR-REVIEW-CONSISTENCY-001.2
---

# Task 01: Unify review evidence across GitHub readers

## Summary

Reproduce conflicting review writes using equivalent provider fixtures. Make the persisted review facts independent of refresh order.

## In scope

Start with failing adapter and persisted readback tests. Compare review values
after each write, ignoring unrelated check timestamps. Share latest-author
reduction, honor observed zero, keep missing counts distinct and exercise
partial responses, requested teams and comments. Audit readiness and review
automation consumers before changing the writer. Keep existing safety gates.

## Out of scope

Browser presentation, polling changes and new provider requests.

## Acceptance

- Complete equivalent observations agree, including comment-only and mixed decisions.
- Missing evidence preserves known requests and never enables a new merge.
- Explicit removal clears stale pending state without losing unrelated facts.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/github/client_helpers.go",
    "apps/backend/internal/github/service_pr_status.go",
    "apps/backend/internal/github/service_pr_status_test.go",
    "apps/backend/internal/github/service_test.go",
    "apps/backend/internal/github/graphql.go",
    "apps/backend/internal/github/service_pr_watch.go",
    "apps/backend/internal/github/service_pr_watch_review_evidence_test.go",
    "apps/backend/internal/github/pat_client_contents_test.go",
    "apps/backend/internal/github/models.go",
    "apps/backend/internal/github/mock_client.go",
    "apps/backend/internal/github/service_pr_feedback_sync.go",
    "apps/backend/internal/github/inbox_evidence.go",
    "apps/backend/internal/github/inbox_review_regression_test.go",
    "apps/backend/internal/github/inbox_previous_evidence.go",
    "apps/backend/internal/github/inbox_attention.go",
    "apps/backend/internal/github/controller_inbox_attention_test.go",
    "apps/backend/internal/github/service_inbox_refresh_test.go",
    "apps/backend/internal/github/service_pr_conflict_observation_test.go",
    "apps/backend/internal/github/gh_client.go",
    "apps/backend/internal/github/pat_client.go",
    "apps/backend/internal/github/poller_pr_continuation.go",
    "apps/backend/internal/github/poller_pr_continuation_test.go",
    "apps/backend/internal/orchestrator/event_handlers_github_ci_automation.go",
    "apps/backend/internal/orchestrator/event_handlers_github_ci_automation_test.go"
  ],
  "scenarios": [
    {
      "id": "reader-parity",
      "ac": [
        "AC-INTEGRATIONS-GITHUB-PR-REVIEW-CONSISTENCY-001.1"
      ],
      "owner": "01-review-evidence",
      "setup": "Same head with two requests or only two commenters, plus approval and change-request controls",
      "action": "Alternate decoded GraphQL, PAT, gh and feedback writes in both orders",
      "expected": "Identical persisted review fields per fixture and no new automation eligibility",
      "check": "(cd apps/backend && go test -trimpath -tags fts5 ./internal/github ./internal/orchestrator -run 'TestPRReviewConsistency|TestCIAutomationReadyToMerge|TestSyncTaskPRReviewEvidence|TestSyncTaskPRRequestZero|TestPRStatusFromTaskPRSnapshot|TestReviewRequestReadersTreatNullAsUnknownAndEmptyAsZero|TestBatchedGraphQLPartialReviewHistoryPreservesChangesRequested|TestGraphQLReviewHistoryRequiresCompleteConnection|TestPATClient_GetPRStatus_LaterCommentFromAnApprover|TestPATClient_GetPRStatus_RequestedReviewersDrivePendingCount|TestPRMonitorContinuation_|TestPRSidebarDelivery_' -count=1 -timeout=5m)",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "missing-requests",
      "ac": [
        "AC-INTEGRATIONS-GITHUB-PR-REVIEW-CONSISTENCY-001.2"
      ],
      "owner": "01-review-evidence",
      "setup": "Persist two requests on one head",
      "action": "Omit requests, fail a refresh, then supply explicit zero",
      "expected": "Preserve two until zero, retain independent blockers and reject stale rollback",
      "check": "(cd apps/backend && go test -trimpath -tags fts5 ./internal/github ./internal/orchestrator -run 'TestPRReviewConsistency|TestCIAutomationReadyToMerge|TestSyncTaskPRReviewEvidence|TestSyncTaskPRRequestZero|TestPRStatusFromTaskPRSnapshot|TestReviewRequestReadersTreatNullAsUnknownAndEmptyAsZero|TestBatchedGraphQLPartialReviewHistoryPreservesChangesRequested|TestGraphQLReviewHistoryRequiresCompleteConnection|TestPATClient_GetPRStatus_LaterCommentFromAnApprover|TestPATClient_GetPRStatus_RequestedReviewersDrivePendingCount|TestPRMonitorContinuation_|TestPRSidebarDelivery_' -count=1 -timeout=5m)",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    }
  ]
}
```

## Verification

```sh
(cd apps/backend && go test -trimpath -tags fts5 ./internal/github ./internal/orchestrator -run 'TestPRReviewConsistency|TestCIAutomationReadyToMerge|TestSyncTaskPRReviewEvidence|TestSyncTaskPRRequestZero|TestPRStatusFromTaskPRSnapshot|TestReviewRequestReadersTreatNullAsUnknownAndEmptyAsZero|TestBatchedGraphQLPartialReviewHistoryPreservesChangesRequested|TestGraphQLReviewHistoryRequiresCompleteConnection|TestPATClient_GetPRStatus_LaterCommentFromAnApprover|TestPATClient_GetPRStatus_RequestedReviewersDrivePendingCount|TestPRMonitorContinuation_|TestPRSidebarDelivery_' -count=1 -timeout=5m)
```

Save failing and passing test output including subtest names and stored-field assertions. Verify each named test actually ran. Nonvisual scope.
Record hashes and revision in Results. If dependencies are unavailable, record the gap in Resume.

## Files likely touched

Update service_pr_status.go, client_helpers.go, graphql.go, service_pr_watch.go and service_pr_status_test.go. Extend the listed automation tests. Inspect the remaining inputs for compatibility.

## Dependencies

No predecessor. Use local Go fixtures without live credentials.

## Risks

A partial response decoded as zero can remove a blocker. Exercise omitted fields at the decoder boundary.

## Parallelism

Sequential within this package.

## Inputs

Use the Scenarios file list and linked design. Expand inputs before recording evidence if the diff grows.

## Resume

```json
{
  "progress": "The review correction passes focused reader, persistence, stale-response, partial-history, fallback and merge-safeguard regressions on the rebased candidate.",
  "files": "GitHub GraphQL/PAT decoding, independent inbox evidence groups and freshness, PR watch fallback/sync state, and permanent GitHub/orchestrator regression tests.",
  "evidence": "/root/.cache/kdev-control/runs/review-6054-1797819398274/backend-focused-final.log; /root/.cache/kdev-control/runs/review-6054-1797819398274/go-lint-final.log",
  "remaining": "Local Task 01 checks are complete. Draft PR re-review and hosted CI remain pending.",
  "next": "Review the updated draft head and its CI."
}
```

## Results

```json
[
  {
    "id": "reader-parity",
    "attempt": 1,
    "revision": "e5aa93436967b893ee22ffe796e07b68a0f115b7+working-tree",
    "digest": "0f65a4a06c5f7828755c86f168a2c0278554bc12b3ba9251361ecad7a295017a",
    "observed": "The pre-fix run showed comments producing pending counts, GraphQL omitting pending state for two requests, and stored writes disagreeing. The corrected readers agree for comment-only, requested-with-comment and mixed-decision fixtures in both write orders; required_reviews=3 stayed intact after each write.",
    "evidence": [
      "/root/.cache/kdev-control/runs/github-pr-review-consistency/pre-fix-red.log",
      "/root/.cache/kdev-control/runs/github-pr-review-consistency/backend-focused-final.log",
      "/root/.cache/kdev-control/runs/github-pr-review-consistency/backend-focused-verbose.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/github-pr-review-consistency/pre-fix-red.log": "3248ed6a5b2ce31dcc9d41f4f8135a6407275ddc49fdf954eb2ce0fb1cfd523a",
      "/root/.cache/kdev-control/runs/github-pr-review-consistency/backend-focused-final.log": "225153a4b292182f1795ec59cbc8a5c249678598dd74135df0ca9754b93c5284",
      "/root/.cache/kdev-control/runs/github-pr-review-consistency/backend-focused-verbose.log": "aecfce0813020ccfd045389199789be09e2d3de1ecf2458344c7fc436e8f0f2a"
    },
    "verdict": "pass"
  },
  {
    "id": "missing-requests",
    "attempt": 1,
    "revision": "e5aa93436967b893ee22ffe796e07b68a0f115b7+working-tree",
    "digest": "0f65a4a06c5f7828755c86f168a2c0278554bc12b3ba9251361ecad7a295017a",
    "observed": "The pre-fix run cleared stored pending/2 when requests were omitted. The corrected path keeps omitted gh requests unknown, preserves pending/2 on missing count, clears pending state only on explicit zero, rejects a stale older count of 2, and retains approvals=2 plus unresolved_threads=3.",
    "evidence": [
      "/root/.cache/kdev-control/runs/github-pr-review-consistency/pre-fix-red.log",
      "/root/.cache/kdev-control/runs/github-pr-review-consistency/backend-focused-final.log",
      "/root/.cache/kdev-control/runs/github-pr-review-consistency/backend-focused-verbose.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/github-pr-review-consistency/pre-fix-red.log": "3248ed6a5b2ce31dcc9d41f4f8135a6407275ddc49fdf954eb2ce0fb1cfd523a",
      "/root/.cache/kdev-control/runs/github-pr-review-consistency/backend-focused-final.log": "225153a4b292182f1795ec59cbc8a5c249678598dd74135df0ca9754b93c5284",
      "/root/.cache/kdev-control/runs/github-pr-review-consistency/backend-focused-verbose.log": "aecfce0813020ccfd045389199789be09e2d3de1ecf2458344c7fc436e8f0f2a"
    },
    "verdict": "pass"
  },
  {
    "id": "reader-parity",
    "attempt": 2,
    "revision": "3ad025d53832d7bf79023c058d6131b69acccb63+working-tree",
    "digest": "ba2794221a8ad02dd340235e671714c0b0cb6706ce1fa762f282ceb59d45f85c",
    "observed": "Both GitHub reader orders agree on requested reviewers, comments, and mixed review decisions. The same-head older zero thread/request/history response was rejected; a newer explicit zero cleared known review evidence. The otherwise clean passing PR remained blocked by an unresolved thread. gh and PAT null or omitted request arrays stayed unknown, explicit empty arrays recorded zero, partial GraphQL review history preserved changes_requested, and complete empty history removed the blocker.",
    "evidence": [
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/backend-focused-final.log",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/go-lint-final.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/backend-focused-final.log": "3dace0cc63d9afd02e231f8796df3db920d7cefc13b62f877404d16dbc6e8ad6",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/go-lint-final.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass",
    "resolution": "Added independent freshness for threads and submitted review history, evidence-aware fallback conversion, null-versus-empty reader handling, and complete-connection checks for GraphQL review history."
  },
  {
    "id": "missing-requests",
    "attempt": 2,
    "revision": "3ad025d53832d7bf79023c058d6131b69acccb63+working-tree",
    "digest": "ba2794221a8ad02dd340235e671714c0b0cb6706ce1fa762f282ceb59d45f85c",
    "observed": "Fallback snapshots without scoped evidence no longer fabricate zero counts or overwrite sibling facts. Older fallback evidence preserved two requests, changes_requested, one approval, and one unresolved thread; newer explicit zero cleared the known review facts. The reader, partial-history, complete-removal, PAT, and CI-automation assertions all passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/backend-focused-final.log",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/go-lint-final.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/backend-focused-final.log": "3dace0cc63d9afd02e231f8796df3db920d7cefc13b62f877404d16dbc6e8ad6",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/go-lint-final.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass",
    "resolution": "Separated request totals, submitted review history, and unresolved thread evidence; retained the prior decision until complete review history or an explicit request removal established the new state."
  }
]
```
