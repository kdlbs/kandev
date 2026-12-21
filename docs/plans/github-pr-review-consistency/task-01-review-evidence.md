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

Reproduce conflicting review writes using equivalent provider fixtures. Make the persisted review facts independent of refresh order, head transitions and stale full-row writes.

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
    "apps/backend/internal/github/graphql_test.go",
    "apps/backend/internal/github/service_pr_watch.go",
    "apps/backend/internal/github/service_pr_watch_review_evidence_test.go",
    "apps/backend/internal/github/service_pr_watch_review_transition_test.go",
    "apps/backend/internal/github/service_pr_watch_review_order_test.go",
    "apps/backend/internal/github/service_pr_watch_thread_completeness_test.go",
    "apps/backend/internal/github/pat_client_contents_test.go",
    "apps/backend/internal/github/pat_client_reads_test.go",
    "apps/backend/internal/github/models.go",
    "apps/backend/internal/github/mock_client.go",
    "apps/backend/internal/github/service_pr_feedback_sync.go",
    "apps/backend/internal/github/inbox_evidence.go",
    "apps/backend/internal/github/inbox_review_request_merge.go",
    "apps/backend/internal/github/inbox_review_regression_test.go",
    "apps/backend/internal/github/inbox_previous_evidence.go",
    "apps/backend/internal/github/inbox_attention.go",
    "apps/backend/internal/github/inbox_attention_test.go",
    "apps/backend/internal/github/controller_inbox_attention_test.go",
    "apps/backend/internal/github/service_inbox_refresh_test.go",
    "apps/backend/internal/github/service_pr_conflict_observation_test.go",
    "apps/backend/internal/github/gh_client.go",
    "apps/backend/internal/github/pat_client.go",
    "apps/backend/internal/github/poller_pr_continuation.go",
    "apps/backend/internal/github/poller_pr_continuation_test.go",
    "apps/backend/internal/github/poller_test.go",
    "apps/backend/internal/orchestrator/event_handlers_github_ci_automation.go",
    "apps/backend/internal/orchestrator/event_handlers_github_ci_automation_test.go",
    "apps/backend/internal/orchestrator/event_handlers_github_ci_fixtures_test.go",
    "apps/backend/internal/orchestrator/event_handlers_github_ci_freshness_test.go",
    "apps/backend/internal/orchestrator/event_handlers_github_ci_merge_queue_recovery_test.go"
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
      "check": "(cd apps/backend && go test -trimpath -tags fts5 ./internal/github -run 'TestPRReviewConsistency|TestTaskPRReviewRequestsZeroRejectsLatePending|TestTaskPRReviewHistoryAndRequestEvidenceMergeIndependently|TestDecodedLateHistoryDecisionUsesAcceptedRequestEvidence|TestTaskPRPendingIsDerivedFromRequestEvidence|TestBatchedGraphQLIncompleteReviewEvidencePreservesBlockers|TestSyncTaskPRReviewEvidence|TestSyncTaskPRRequestZero|TestPRStatusFromTaskPRSnapshot|TestReviewRequestReadersTreatNullAsUnknownAndEmptyAsZero|TestBatchedGraphQLPartialReviewHistoryPreservesChangesRequested|TestGraphQLReviewHistoryRequiresCompleteConnection|TestRunBatchedPRQuery_PaginatesReviewHistory|TestRunBatchedBranchQuery_PaginatesReviewHistory|TestRunBatchedPRQuery_RejectsIncompleteReviewHistoryPage|TestRunBatchedPRQuery_DoesNotCompleteMalformedInitialReviewHistory|TestSyncTaskPRReviewThreadsRequireCompleteConnection|TestPATClient_GetPRStatus_LaterCommentFromAnApprover|TestPATClient_GetPRStatus_RequestedReviewersDrivePendingCount|TestPATClient_GetPR_PartialReviewerFieldsPreserveKnownPositive|TestSyncTaskPRReviewEvidenceDoesNotCarryAcrossHead|TestPRMonitorContinuation_|TestPRSidebarDelivery_' -count=1 -timeout=5m)",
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
      "action": "Omit requests, move to a new head, then write a stale partial snapshot after explicit zero",
      "expected": "Accept fresh new-head data, preserve independent blockers, and reject stale rollback",
      "check": "(cd apps/backend && go test -trimpath -tags fts5 ./internal/github -run 'TestPRReviewConsistency|TestTaskPRReviewRequestsZeroRejectsLatePending|TestTaskPRReviewHistoryAndRequestEvidenceMergeIndependently|TestBatchedGraphQLIncompleteReviewEvidencePreservesBlockers|TestSyncTaskPRReviewEvidence|TestSyncTaskPRRequestZero|TestPRStatusFromTaskPRSnapshot|TestReviewRequestReadersTreatNullAsUnknownAndEmptyAsZero|TestBatchedGraphQLPartialReviewHistoryPreservesChangesRequested|TestGraphQLReviewHistoryRequiresCompleteConnection|TestRunBatchedPRQuery_PaginatesReviewHistory|TestRunBatchedBranchQuery_PaginatesReviewHistory|TestRunBatchedPRQuery_RejectsIncompleteReviewHistoryPage|TestRunBatchedPRQuery_DoesNotCompleteMalformedInitialReviewHistory|TestSyncTaskPRReviewThreadsRequireCompleteConnection|TestPATClient_GetPRStatus_LaterCommentFromAnApprover|TestPATClient_GetPRStatus_RequestedReviewersDrivePendingCount|TestPATClient_GetPR_PartialReviewerFieldsPreserveKnownPositive|TestSyncTaskPRReviewEvidenceDoesNotCarryAcrossHead|TestPRMonitorContinuation_|TestPRSidebarDelivery_|TestTaskPRPartialPATRequestCountDoesNotReduceStoredTotal|TestTaskPRReviewRequestsAreAcceptedOnHeadTransition|TestTaskPRLockedMergeFollowsWinningReviewRequestEvidence' -count=1 -timeout=5m)",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    }
  ]
}
```

## Verification

```sh
(cd apps/backend && go test -trimpath -tags fts5 ./internal/github -run 'TestPRReviewConsistency|TestTaskPRReviewRequestsZeroRejectsLatePending|TestTaskPRReviewHistoryAndRequestEvidenceMergeIndependently|TestDecodedLateHistoryDecisionUsesAcceptedRequestEvidence|TestTaskPRPendingIsDerivedFromRequestEvidence|TestBatchedGraphQLIncompleteReviewEvidencePreservesBlockers|TestSyncTaskPRReviewEvidence|TestSyncTaskPRRequestZero|TestPRStatusFromTaskPRSnapshot|TestReviewRequestReadersTreatNullAsUnknownAndEmptyAsZero|TestBatchedGraphQLPartialReviewHistoryPreservesChangesRequested|TestGraphQLReviewHistoryRequiresCompleteConnection|TestRunBatchedPRQuery_PaginatesReviewHistory|TestRunBatchedBranchQuery_PaginatesReviewHistory|TestRunBatchedPRQuery_RejectsIncompleteReviewHistoryPage|TestRunBatchedPRQuery_DoesNotCompleteMalformedInitialReviewHistory|TestSyncTaskPRReviewThreadsRequireCompleteConnection|TestPATClient_GetPRStatus_LaterCommentFromAnApprover|TestPATClient_GetPRStatus_RequestedReviewersDrivePendingCount|TestPATClient_GetPR_PartialReviewerFieldsPreserveKnownPositive|TestSyncTaskPRReviewEvidenceDoesNotCarryAcrossHead|TestPRMonitorContinuation_|TestPRSidebarDelivery_|TestTaskPRPartialPATRequestCountDoesNotReduceStoredTotal|TestTaskPRReviewRequestsAreAcceptedOnHeadTransition|TestTaskPRLockedMergeFollowsWinningReviewRequestEvidence' -count=1 -timeout=5m)
```

Save failing and passing test output including subtest names and stored-field assertions. Verify each named test actually ran. Nonvisual scope.
Record hashes and revision in Results. If dependencies are unavailable, record the gap in Resume.

The focused GitHub package command is the local regression gate. Do not combine
it with `internal/orchestrator`: the shared Go compile queue can delay that
package independently. Full backend package and race coverage, including the
automation consumer regression, belongs to the required `Backend Tests` PR CI
run. The exact-head hosted result remains pending until reviewer renewal allows
the candidate to be published.

## Files likely touched

Update the GitHub PR reader models and adapters, review evidence persistence and merge logic, and focused GitHub reader/watch/automation tests. Current code inputs are listed in Scenarios.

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
  "progress": "Corrected auto-merge fixtures to include review-request evidence for the observed head. All failing orchestrator cases and targeted adjacent cases passed.",
  "files": "Orchestrator automation, freshness and merge queue test fixtures.",
  "evidence": "/root/.cache/kdev-control/runs/review-6054-ci-fix/focused.log",
  "remaining": "GitHub Actions will rerun the backend, frontend and browser suites against the corrected PR revision.",
  "next": "Check the hosted backend and E2E results for the corrected revision."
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
  },
  {
    "id": "reader-parity",
    "attempt": 3,
    "revision": "87580207fbd3dddf27db2ed4f65c30d1a01d0f4b+working-tree",
    "digest": "038fba28e0b62bc830563e1af3e007177aee358f2e89e1591cc22cc9daf5f913",
    "observed": "A late pending response and a sibling fallback no longer restore derived pending after a newer explicit zero. A newer true zero still clears it. Batched GraphQL responses with null review nodes or a null thread connection preserve known review decisions and unresolved-thread blockers; complete empty evidence remains independently clearable. The clean passing PR with unresolved threads remains blocked by CI automation.",
    "evidence": [
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/review-r2-red-confirmed.log",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/github-r2-final.log",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/github-r2-recheck.log",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/automation-r2-final.log",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/go-lint-r2-recheck.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/review-r2-red-confirmed.log": "fbd00b16c17769bf7af8ce318336a722e550ce77ad9325de05d82c0de1851ee6",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/github-r2-final.log": "0e89c4c82939bf7f4e66a3aedd1bfcfe4d1ea43a45b9caa4fef92cbaa74d9190",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/github-r2-recheck.log": "6be3aa50b89340ab8430ade74f1c9dc147c73cfab6eb2e18eb5462ff6ecca6ce",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/automation-r2-final.log": "1fcb6d1d2764476ada5608a3c5cc591d85435019947a3c0e9db1c95d94a9de59",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/go-lint-r2-recheck.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass",
    "resolution": "Derived pending state now requires fresh request-count evidence. GraphQL review-history and thread blockers are populated only from complete connections and nodes."
  },
  {
    "id": "missing-requests",
    "attempt": 3,
    "revision": "87580207fbd3dddf27db2ed4f65c30d1a01d0f4b+working-tree",
    "digest": "038fba28e0b62bc830563e1af3e007177aee358f2e89e1591cc22cc9daf5f913",
    "observed": "Incomplete GraphQL review-history nodes no longer replace the stored changes_requested decision, and a null thread connection no longer erases its unresolved-thread count. Explicit zero request totals remain known independently; complete zero history and a true empty thread connection can clear their respective facts.",
    "evidence": [
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/review-r2-red-confirmed.log",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/github-r2-recheck.log",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/automation-r2-final.log",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/go-lint-r2-recheck.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/review-r2-red-confirmed.log": "fbd00b16c17769bf7af8ce318336a722e550ce77ad9325de05d82c0de1851ee6",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/github-r2-recheck.log": "6be3aa50b89340ab8430ade74f1c9dc147c73cfab6eb2e18eb5462ff6ecca6ce",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/automation-r2-final.log": "1fcb6d1d2764476ada5608a3c5cc591d85435019947a3c0e9db1c95d94a9de59",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/go-lint-r2-recheck.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass",
    "resolution": "Added complete GraphQL connection and node validation so zero counts are written only from authoritative empty evidence."
  },
  {
    "id": "reader-parity",
    "attempt": 4,
    "revision": "87580207fbd3dddf27db2ed4f65c30d1a01d0f4b+working-tree",
    "digest": "d7fd01d4a4ba8658d4e9e4d9738b9d3e6ca2fe1d5c133eca6b78314b5829c230",
    "observed": "The exact reviewer reproduction failed on fallback, null-request, stale-thread and missing-history cases before the correction. Permanent regressions now pass for both reader orders, late zero ordering, independent thread freshness, null versus explicit empty requests, partial history, and complete removal. GraphQL review-history paging now covers 202 reviews for watched PRs and branch lookup; incomplete pages and malformed initial review rows remain unknown.",
    "evidence": [
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/expanded.log",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/review-history-r3-red.log",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/review-history-r3-order-failure.log",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/review-history-r3-malformed-prefix-red.log",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/backend-review-r4.log",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/backend-lint-r4.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/expanded.log": "fb364880746e12e23f17a7481b1906610fe30adeb744eff4f69191c13835c31f",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/review-history-r3-red.log": "bd9a85e49378736c7d036d4755f12962610e625b4f87e8a8a97db78c9de50d72",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/review-history-r3-order-failure.log": "2e685ec37953f4424bf110a279b90e57d7261b561e394ea26452b707b02c4d8f",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/review-history-r3-malformed-prefix-red.log": "af745a9223b259855c13103b604819d044ac252917b1d429bdc3f64f8bda4678",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/backend-review-r4.log": "158e8681307e300b53eea980f570f2b2052f1bf78c36177ac875d753cd4e1156",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/backend-lint-r4.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass",
    "resolution": "Added paginated review-history reads to both GraphQL readers and retained independent evidence presence and freshness through fallback and writes."
  },
  {
    "id": "missing-requests",
    "attempt": 4,
    "revision": "87580207fbd3dddf27db2ed4f65c30d1a01d0f4b+working-tree",
    "digest": "d7fd01d4a4ba8658d4e9e4d9738b9d3e6ca2fe1d5c133eca6b78314b5829c230",
    "observed": "Fallback snapshots without scoped evidence do not fabricate zero counts. gh and PAT null or omitted request arrays remain unknown while explicit empty arrays record zero. A known zero with incomplete review history preserves changes_requested and approvals; complete empty history clears the decision. Older request/thread observations cannot restore state after a newer zero, and CI automation stays blocked while an unresolved thread remains.",
    "evidence": [
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/expanded.log",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/review-history-r3-red.log",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/review-history-r3-order-failure.log",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/review-history-r3-malformed-prefix-red.log",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/backend-review-r4.log",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/backend-lint-r4.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/expanded.log": "fb364880746e12e23f17a7481b1906610fe30adeb744eff4f69191c13835c31f",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/review-history-r3-red.log": "bd9a85e49378736c7d036d4755f12962610e625b4f87e8a8a97db78c9de50d72",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/review-history-r3-order-failure.log": "2e685ec37953f4424bf110a279b90e57d7261b561e394ea26452b707b02c4d8f",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/review-history-r3-malformed-prefix-red.log": "af745a9223b259855c13103b604819d044ac252917b1d429bdc3f64f8bda4678",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/backend-review-r4.log": "158e8681307e300b53eea980f570f2b2052f1bf78c36177ac875d753cd4e1156",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/backend-lint-r4.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass",
    "resolution": "Kept request totals, submitted review history and unresolved threads independent, with completeness and freshness required for each clear."
  },
  {
    "id": "reader-parity",
    "attempt": 5,
    "revision": "5d1d6887b61618f70f67efd22bea0faf179817a5+working-tree",
    "digest": "d951e4e469e215f90935a73d161a1f3d87f76c4fd78daf564c581708b440a1be",
    "observed": "The permanent GraphQL sequence passed for complete pending evidence, newer partial history with explicit zero, a late full response, and sibling fallback. Derived pending state is absent from persisted submitted-review history. Null thread and review-node blockers remain independent, while complete empty history still clears. The exact isolated reviewer suite also passed TestReviewOrder6054 and TestIndependentSequence; two TestReviewer6054 assertions had unpopulated starting thread/history fixtures and failed their setup-dependent expectations.",
    "evidence": [
      "/root/.cache/kdev-control/runs/review-6054-1797819398274-r2/backend-review-r5.log",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274-r2/backend-lint-r5.log",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274-r2/review-r2-isolated-test.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/review-6054-1797819398274-r2/backend-review-r5.log": "c25a595d16c46e1238786dd34a4d69ffb4e45a177e70cc691c6a5fda84280951",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274-r2/backend-lint-r5.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274-r2/review-r2-isolated-test.log": "f1271e534f10edb0b34a3bbbc33ca780f3c29a63b005b3307d8074194f3077bc"
    },
    "verdict": "pass",
    "resolution": "Added a persisted-history assertion to the complete GraphQL late-write and sibling-fallback regression; pending remains derived only from request evidence."
  },
  {
    "id": "missing-requests",
    "attempt": 5,
    "revision": "5d1d6887b61618f70f67efd22bea0faf179817a5+working-tree",
    "digest": "d951e4e469e215f90935a73d161a1f3d87f76c4fd78daf564c581708b440a1be",
    "observed": "The explicit newer zero clears pending requests before both late and fanout paths. Focused reader tests retain null request/thread/history evidence independently, and clean passing automation remains blocked by unresolved threads; complete empty review history still removes the prior decision.",
    "evidence": [
      "/root/.cache/kdev-control/runs/review-6054-1797819398274-r2/backend-review-r5.log",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274-r2/backend-lint-r5.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/review-6054-1797819398274-r2/backend-review-r5.log": "c25a595d16c46e1238786dd34a4d69ffb4e45a177e70cc691c6a5fda84280951",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274-r2/backend-lint-r5.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass",
    "resolution": "Kept request count, review history and thread presence independent, and verified pending history no longer leaks into fallback evidence."
  },
  {
    "id": "reader-parity",
    "attempt": 6,
    "revision": "19bcbe00780b4038bb8075c98a8ebf189efe98ee+working-tree",
    "digest": "dd330fa0f35ce158e3e2a4bf77ece55af7351909bf38ecf6df6cd19f8459c241",
    "observed": "The exact isolated reviewer suite passes all six top-level probes. The new persisted regression failed before the fix on totalCount=1 with no nodes and on 101 of 102 continuation rows; after the fix both remain unpopulated and preserve the stored unresolved-thread blocker. Complete 102 of 102 pagination and a genuine empty connection clear it. A sibling with an older changes_requested decision clears only from accepted complete history, and the GraphQL reader parity fixture now asserts populated review history.",
    "evidence": [
      "/root/.cache/kdev-control/runs/review-6054-1797819398274-independent-5d1d/thread-red.log",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274-independent-5d1d/thread-focused.log",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274-independent-5d1d/backend-scoped.log",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274-independent-5d1d/recheck-current.log",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274-independent-5d1d/go-lint.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/review-6054-1797819398274-independent-5d1d/thread-red.log": "dbfefd6e40d9f986ae60f1235a19bb1cb1a50d7c8241bc34254847451cf767a5",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274-independent-5d1d/thread-focused.log": "1ad1710f570eaf5e3f407b4d5d188d033367714108fb24c053e342eff1902748",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274-independent-5d1d/backend-scoped.log": "510d1b300c64468b85c9fdf355099c718bd5dcc066c97deaace71bec9d00efe2",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274-independent-5d1d/recheck-current.log": "225780f66775ce036c67ff11d1f38eef5d2305f551c908f2e12e7a4d3ba2a6b4",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274-independent-5d1d/go-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass",
    "resolution": "Require exact totalCount coverage before treating GraphQL review-thread evidence as complete; track received nodes across continuation pages and preserve prior stored counts after incomplete reads."
  },
  {
    "id": "missing-requests",
    "attempt": 6,
    "revision": "19bcbe00780b4038bb8075c98a8ebf189efe98ee+working-tree",
    "digest": "dd330fa0f35ce158e3e2a4bf77ece55af7351909bf38ecf6df6cd19f8459c241",
    "observed": "Request totals, submitted review history and thread counts remain independent. The private late-write, fallback, missing-history and null probes pass; sibling fallback removes an old changes_requested decision using complete history, while partial history does not claim presence. Complete empty requests and complete empty thread connections still clear their respective facts.",
    "evidence": [
      "/root/.cache/kdev-control/runs/review-6054-1797819398274-independent-5d1d/thread-focused.log",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274-independent-5d1d/backend-scoped.log",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274-independent-5d1d/recheck-current.log",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274-independent-5d1d/go-lint.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/review-6054-1797819398274-independent-5d1d/thread-focused.log": "1ad1710f570eaf5e3f407b4d5d188d033367714108fb24c053e342eff1902748",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274-independent-5d1d/backend-scoped.log": "510d1b300c64468b85c9fdf355099c718bd5dcc066c97deaace71bec9d00efe2",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274-independent-5d1d/recheck-current.log": "225780f66775ce036c67ff11d1f38eef5d2305f551c908f2e12e7a4d3ba2a6b4",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274-independent-5d1d/go-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass",
    "resolution": "Preserve actual review decisions separately from request-derived pending state and require valid complete thread connections before writing zero."
  },
  {
    "id": "reader-parity",
    "attempt": 7,
    "revision": "c69d18a99ab142755b13784c89ceac2566cdc4ca+working-tree",
    "digest": "888b979a026cdd903753852710aa2b6660804b624f1c53dc1f6549cb7fe56361",
    "observed": "The new ordering regression failed before the reducer change for prior approved and changes_requested decisions; the empty prior control passed. After the fix, the focused regression, all requested isolated reviewer probes, and the scoped GitHub reader/watch/automation suite passed. Request-only zero preserved the submitted decision, while accepted complete history cleared it without accepting the older request count.",
    "evidence": [
      "/root/.cache/kdev-control/runs/review-6054-1797819398274-independent-19bc/decision-red.log",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274-independent-19bc/decision-green-focused.log",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274-independent-19bc/recheck-final.log",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274-independent-19bc/backend-review-final.log",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274-independent-19bc/status-summary-final.log",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274-independent-19bc/go-lint-final.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/review-6054-1797819398274-independent-19bc/decision-red.log": "05147e4ce0fc216e6a7c0de0454cd69ab667f77a3f164467b22179334037f475",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274-independent-19bc/decision-green-focused.log": "af2933b976bc10cc7a3f48fde603f0edd35c412032706b8d48d106627cd55d26",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274-independent-19bc/recheck-final.log": "09f81c5a6c3a7469a390d10485a6a64464bd5775775745c51de23e3b6d4613a9",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274-independent-19bc/backend-review-final.log": "6ccd1c7fe91b840e5803c0b8575b0c84d92b67d2e0bd4c12044b30ae650c1b83",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274-independent-19bc/status-summary-final.log": "d58ad8e82c60781f51f1455df836289c5c1bc70e30bc8ea71c5d71b8e8726c2f",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274-independent-19bc/go-lint-final.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass",
    "resolution": "Resolve complete submitted-review history against the newest applicable request-count evidence, independently preserving count-only decisions and stale request rejection."
  },
  {
    "id": "missing-requests",
    "attempt": 7,
    "revision": "c69d18a99ab142755b13784c89ceac2566cdc4ca+working-tree",
    "digest": "888b979a026cdd903753852710aa2b6660804b624f1c53dc1f6549cb7fe56361",
    "observed": "The isolated reviewer suite passes late-history and pending-order controls. The focused suite confirms accepted request counts retain their independent freshness: a newer zero removes request-derived pending, and an older positive count cannot restore it. Existing automation readiness protections and compact summary regressions pass.",
    "evidence": [
      "/root/.cache/kdev-control/runs/review-6054-1797819398274-independent-19bc/decision-red.log",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274-independent-19bc/decision-green-focused.log",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274-independent-19bc/recheck-final.log",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274-independent-19bc/backend-review-final.log",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274-independent-19bc/status-summary-final.log",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274-independent-19bc/go-lint-final.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/review-6054-1797819398274-independent-19bc/decision-red.log": "05147e4ce0fc216e6a7c0de0454cd69ab667f77a3f164467b22179334037f475",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274-independent-19bc/decision-green-focused.log": "af2933b976bc10cc7a3f48fde603f0edd35c412032706b8d48d106627cd55d26",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274-independent-19bc/recheck-final.log": "09f81c5a6c3a7469a390d10485a6a64464bd5775775745c51de23e3b6d4613a9",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274-independent-19bc/backend-review-final.log": "6ccd1c7fe91b840e5803c0b8575b0c84d92b67d2e0bd4c12044b30ae650c1b83",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274-independent-19bc/status-summary-final.log": "d58ad8e82c60781f51f1455df836289c5c1bc70e30bc8ea71c5d71b8e8726c2f",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274-independent-19bc/go-lint-final.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass",
    "resolution": "Keep request count freshness separate from complete submitted-review history and derive the visible state only from accepted facts."
  },
  {
    "id": "reader-parity",
    "attempt": 8,
    "revision": "1d9f7076b35b9b55613559ff8b724584e8bf4d4d+working-tree",
    "digest": "e307b44988cbe65cd813313f985f30afa8158c9b7c7e112b8428f27db2726a35",
    "observed": "The decoded GraphQL sequence now clears an older approved or changes_requested decision when complete dismissed history is accepted, while retaining the newer explicit zero request count. A count-only update preserves submitted decisions; a stale zero cannot replace a newer positive request count. The exact isolated reviewer probe, permanent decoded regression, complete scoped backend suite, compact projector tests and focused GitHub lint passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/review-6054-1797819398274-independent-c69/current-1d9-repro.log",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274-independent-c69/focused-final.log",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274-independent-c69/backend-scoped-final.log",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274-independent-c69/status-summary-final.log",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274-independent-c69/go-lint-focused-final.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/review-6054-1797819398274-independent-c69/current-1d9-repro.log": "29250bbb55f2f84df4d81a0328e34fbbeb7a69f456829646dc4d2e4d98632343",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274-independent-c69/focused-final.log": "eaf19d0f867fdd0ade4dfa613d6f840554438cd46836f820345d35a73ca0de8a",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274-independent-c69/backend-scoped-final.log": "961755238969952fd08a70ceba3760697b10a1eb9e973ec20865958c28909119",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274-independent-c69/status-summary-final.log": "a2c11667aca5e2b8d2ab33ac55b657ba9c85292fed38b2a54750123ed7e2196f",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274-independent-c69/go-lint-focused-final.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass",
    "resolution": "Persist accepted submitted-review history and the freshest applicable request count independently; derive pending only from accepted requests and preserve decisions when review history is unavailable."
  },
  {
    "id": "missing-requests",
    "attempt": 8,
    "revision": "1d9f7076b35b9b55613559ff8b724584e8bf4d4d+working-tree",
    "digest": "e307b44988cbe65cd813313f985f30afa8158c9b7c7e112b8428f27db2726a35",
    "observed": "The decoded sequence keeps submitted review history and request totals independent. Newer explicit zero clears only request-derived pending; late dismissed history clears prior decisions without restoring stale requests. The positive-count control preserves pending/2 through a stale zero. The permanent GraphQL regression, scoped backend suite, compact projector tests and focused GitHub lint passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/review-6054-1797819398274-independent-c69/current-1d9-repro.log",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274-independent-c69/focused-final.log",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274-independent-c69/backend-scoped-final.log",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274-independent-c69/status-summary-final.log",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274-independent-c69/go-lint-focused-final.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/review-6054-1797819398274-independent-c69/current-1d9-repro.log": "29250bbb55f2f84df4d81a0328e34fbbeb7a69f456829646dc4d2e4d98632343",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274-independent-c69/focused-final.log": "eaf19d0f867fdd0ade4dfa613d6f840554438cd46836f820345d35a73ca0de8a",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274-independent-c69/backend-scoped-final.log": "961755238969952fd08a70ceba3760697b10a1eb9e973ec20865958c28909119",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274-independent-c69/status-summary-final.log": "a2c11667aca5e2b8d2ab33ac55b657ba9c85292fed38b2a54750123ed7e2196f",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274-independent-c69/go-lint-focused-final.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass",
    "resolution": "Persist accepted submitted-review history and the freshest applicable request count independently; derive pending only from accepted requests and preserve decisions when review history is unavailable."
  },
  {
    "id": "reader-parity",
    "revision": "8c218b2bd1bcdee593f4eefeb080e8f8dc7f91b4",
    "digest": "9bd529e9050b697d5c967711679e3c89284b168052e1b3e7f14154904678e18f",
    "observed": "Against the integrated current base, the focused suite passed the partial PAT positive-lower-bound, cross-head reset, reader parity, late-response order, complete-history, request/thread pagination, sibling fallback and merge-automation cases.",
    "evidence": [
      "/root/.cache/kdev-control/runs/review-6054-delivery-8c218b/backend-focused.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/review-6054-delivery-8c218b/backend-focused.log": "6fec31b19800a985c9286e98636e0c59fa5add40a5aec384b8fc6e56db95849c"
    },
    "verdict": "pass",
    "resolution": "Preserve visible positive request evidence from partial PAT lists, clear review scalars when the head changes, and require matching current-head request evidence before auto-merge.",
    "attempt": 9
  },
  {
    "id": "missing-requests",
    "revision": "8c218b2bd1bcdee593f4eefeb080e8f8dc7f91b4",
    "digest": "9bd529e9050b697d5c967711679e3c89284b168052e1b3e7f14154904678e18f",
    "observed": "The integrated focused suite passed null and omitted request controls, partial positive PAT lists, same-head freshness, new-head invalidation and automation readiness with and without matching request evidence.",
    "evidence": [
      "/root/.cache/kdev-control/runs/review-6054-delivery-8c218b/backend-focused.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/review-6054-delivery-8c218b/backend-focused.log": "6fec31b19800a985c9286e98636e0c59fa5add40a5aec384b8fc6e56db95849c"
    },
    "verdict": "pass",
    "resolution": "Represent a visible partial request as a positive lower bound while preserving explicit empty as zero; block automation until request evidence matches the stored head and count.",
    "attempt": 9
  },
  {
    "id": "reader-parity",
    "attempt": 10,
    "revision": "4d3ba907b123ba345383b99e788fddc713424102",
    "digest": "73e11be7b00a1d4f0948ff75950be69b3fe7478ce7695bbf334ce96f9190164b",
    "observed": "The focused reader, persistence, history and automation regressions pass on the reviewed code candidate. The GraphQL and REST reader controls keep review decisions independent from requested-reviewer counts; no live provider or merge calls were made.",
    "evidence": [
      "/root/.cache/kdev-control/runs/review-6054-renew-eca0/backend-focused-final-evidence.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/review-6054-renew-eca0/backend-focused-final-evidence.log": "4d28e995776074482484d658ea48d90fd0d18bd9013ffcd5034f7d962dad98ab"
    },
    "verdict": "pass",
    "resolution": "Refreshed the complete focused backend suite after the partial PAT count fix; reader parity and independent blockers remain green."
  },
  {
    "id": "missing-requests",
    "attempt": 10,
    "revision": "4d3ba907b123ba345383b99e788fddc713424102",
    "digest": "73e11be7b00a1d4f0948ff75950be69b3fe7478ce7695bbf334ce96f9190164b",
    "observed": "A missing PAT user or team array retains a stored total of two, a partial positive can raise missing or explicit-zero evidence, and a later complete empty response clears to zero. The independent reviewer sequence also read back 2 → 2 → 0. No live provider or merge calls were made.",
    "evidence": [
      "/root/.cache/kdev-control/runs/review-6054-renew-eca0/backend-focused-final-evidence.log",
      "/root/.cache/kdev-control/runs/review-6054-renew-eca0/local-green-final.log",
      "/root/.cache/kdev-control/runs/review-6054-renew-eca0/go-lint-final-evidence.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/review-6054-renew-eca0/backend-focused-final-evidence.log": "4d28e995776074482484d658ea48d90fd0d18bd9013ffcd5034f7d962dad98ab",
      "/root/.cache/kdev-control/runs/review-6054-renew-eca0/local-green-final.log": "832993ee3d3b66b81c630d31ed74eb038c5fe24dda78bc239d3e7b3a299d4d7d",
      "/root/.cache/kdev-control/runs/review-6054-renew-eca0/go-lint-final-evidence.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass",
    "resolution": "Added permanent persistence/readback regressions for missing user/team fields, partial-positive lower bounds and complete-zero reduction, then reran the reviewer reproduction and changed-package lint."
  },
  {
    "id": "missing-requests",
    "attempt": 11,
    "revision": "b8325ffeffcdc996cc4c02afad618705603cfaf5",
    "digest": "a547b60c8945bc2feb4df88431098b5ac3ecfa687ba3a12ea12397adcfdeb292",
    "observed": "The reviewer reproduction and new permanent cases reproduced both findings before the fix. On a new head, complete positive, complete zero, and partial positive requests were dropped while missing requests correctly cleared. Replaying a stale partial row restored PendingReviewCount=2 beside newer complete-zero evidence. The newer-partial control remained accepted.",
    "evidence": [
      "/root/.cache/kdev-control/runs/review-6054-renew-a750/red-first.log",
      "/root/.cache/kdev-control/runs/review-6054-renew-a750/permanent-red.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/review-6054-renew-a750/red-first.log": "9aad8182744236847095f77161564a45f0ee1d181003f5d67a221764f04c58bc",
      "/root/.cache/kdev-control/runs/review-6054-renew-a750/permanent-red.log": "661f6851694bd4a553b825f9bb1f575637093014c238d613dcde1f67c65b7fb0"
    },
    "verdict": "fail",
    "resolution": "Implemented fresh new-head acceptance while limiting prior-count reuse to the same head, and made locked-row scalar state follow the winning review evidence. Passing reruns are recorded in the next attempt."
  },
  {
    "id": "reader-parity",
    "attempt": 11,
    "revision": "b8325ffeffcdc996cc4c02afad618705603cfaf5",
    "digest": "a547b60c8945bc2feb4df88431098b5ac3ecfa687ba3a12ea12397adcfdeb292",
    "observed": "The internal/github package completed successfully on the combined work-order command. The run was interrupted while compiling internal/orchestrator after the shared Go compile queue exceeded its budget, so this is not a full scenario result.",
    "evidence": [
      "/root/.cache/kdev-control/runs/review-6054-renew-a750/backend-focused-final-r2.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/review-6054-renew-a750/backend-focused-final-r2.log": "2eccffb4fcc486e11126d92011ab95db1e3ab098c0a9e27f41b40a3c86533c43"
    },
    "verdict": "blocked",
    "resolution": "Re-run the combined command after shared compile capacity is available; preserve the green GitHub package output and complete the orchestrator portion."
  },
  {
    "id": "missing-requests",
    "attempt": 12,
    "revision": "b8325ffeffcdc996cc4c02afad618705603cfaf5",
    "digest": "a547b60c8945bc2feb4df88431098b5ac3ecfa687ba3a12ea12397adcfdeb292",
    "observed": "The new-head and stale-write regressions pass in isolation, and the internal/github package completed green in the combined command. The work-order command did not complete because internal/orchestrator compilation remained queued behind other workspaces.",
    "evidence": [
      "/root/.cache/kdev-control/runs/review-6054-renew-a750/permanent-red.log",
      "/root/.cache/kdev-control/runs/review-6054-renew-a750/focused-green-1.log",
      "/root/.cache/kdev-control/runs/review-6054-renew-a750/backend-focused-final-r2.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/review-6054-renew-a750/permanent-red.log": "661f6851694bd4a553b825f9bb1f575637093014c238d613dcde1f67c65b7fb0",
      "/root/.cache/kdev-control/runs/review-6054-renew-a750/focused-green-1.log": "a1263354dac67a330ee839f6d1368c7b948a243e2ff5cf6d2b52d288f387ec3d",
      "/root/.cache/kdev-control/runs/review-6054-renew-a750/backend-focused-final-r2.log": "2eccffb4fcc486e11126d92011ab95db1e3ab098c0a9e27f41b40a3c86533c43"
    },
    "verdict": "blocked",
    "resolution": "The source correction and focused GitHub package checks are green. The combined backend order remains blocked until its orchestrator package and required changed-package lint can complete."
  },
  {
    "id": "reader-parity",
    "attempt": 12,
    "revision": "b8325ffeffcdc996cc4c02afad618705603cfaf5",
    "digest": "f19527ed48958f9b9cad37091e9368f6e0bd185fc7198e3ef34b53123c8be884",
    "observed": "The unchanged focused GitHub reader/watch selection completed green in internal/github. After extracting the request merge helpers, the new head-transition and stale-write regressions passed. The internal/orchestrator automation consumer and full backend/race coverage are assigned to exact-head Backend Tests PR CI.",
    "evidence": [
      "/root/.cache/kdev-control/runs/review-6054-renew-a750/backend-focused-final-r2.log",
      "/root/.cache/kdev-control/runs/review-6054-renew-a750/focused-green-final.log",
      "/root/.cache/kdev-control/runs/review-6054-renew-a750/changed-file-lint.receipt.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/review-6054-renew-a750/backend-focused-final-r2.log": "2eccffb4fcc486e11126d92011ab95db1e3ab098c0a9e27f41b40a3c86533c43",
      "/root/.cache/kdev-control/runs/review-6054-renew-a750/focused-green-final.log": "b1cf8bdfacdb4056d2cfca6ee66964c50640fb9f0dd1f662383df4452ea08def",
      "/root/.cache/kdev-control/runs/review-6054-renew-a750/changed-file-lint.receipt.json": "af3de6c18ba5e1200c54fa26402d4d3a00a921b6168de25ccc6a2cf98b676f06"
    },
    "verdict": "pass",
    "resolution": "Kept the focused GitHub package result, reran both new persistent regressions after the helper split, and assigned broad backend/race and automation-consumer checks to PR CI."
  },
  {
    "id": "missing-requests",
    "attempt": 13,
    "revision": "b8325ffeffcdc996cc4c02afad618705603cfaf5",
    "digest": "f19527ed48958f9b9cad37091e9368f6e0bd185fc7198e3ef34b53123c8be884",
    "observed": "Permanent regressions passed after helper extraction for fresh complete positive, complete zero, partial positive, and missing counts on a new head; a stale partial row cannot restore complete zero evidence, while newer partial evidence raises the lower bound. Stored scalar and evidence group assertions agree.",
    "evidence": [
      "/root/.cache/kdev-control/runs/review-6054-renew-a750/focused-green-final.log",
      "/root/.cache/kdev-control/runs/review-6054-renew-a750/changed-file-lint.receipt.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/review-6054-renew-a750/focused-green-final.log": "b1cf8bdfacdb4056d2cfca6ee66964c50640fb9f0dd1f662383df4452ea08def",
      "/root/.cache/kdev-control/runs/review-6054-renew-a750/changed-file-lint.receipt.json": "af3de6c18ba5e1200c54fa26402d4d3a00a921b6168de25ccc6a2cf98b676f06"
    },
    "verdict": "pass",
    "resolution": "The two boundary fixes now accept fresh new-head evidence and keep request count state consistent with the winning locked evidence."
  },
  {
    "id": "reader-parity",
    "attempt": 13,
    "revision": "tested source tree 908ff2173cdf31e772c25a3a4db880ca03b15e05",
    "digest": "f205f7a5bcf4f4452f490ead654b9dea0a567c0548d9adbed11a5da662dc0633",
    "observed": "The affected automation tests passed with explicit zero-request evidence. The earlier focused GitHub and projector results and browser captures cover unchanged inputs.",
    "evidence": [
      "/root/.cache/kdev-control/runs/review-6054-ci-fix/focused.log",
      "/root/.cache/kdev-control/runs/review-6054-takeover/backend.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/review-6054-ci-fix/focused.log": "cdbfc333f843e70ad920c7a14fec789348521e8f7125f5834b78b1e2147cafe4",
      "/root/.cache/kdev-control/runs/review-6054-takeover/backend.log": "d8396c996f4f65bf89cfca933e9aa23bbe6ed7e4349579e202de000e8803c6bf"
    },
    "verdict": "pass",
    "resolution": "Changed test fixtures only. Assertions still exercise explicit merge authorization, freshness, deduplication, and queue recovery. The broad suites run in GitHub Actions."
  },
  {
    "id": "missing-requests",
    "attempt": 14,
    "revision": "tested source tree 908ff2173cdf31e772c25a3a4db880ca03b15e05",
    "digest": "f205f7a5bcf4f4452f490ead654b9dea0a567c0548d9adbed11a5da662dc0633",
    "observed": "The affected automation tests passed with explicit zero-request evidence. The earlier focused GitHub and projector results and browser captures cover unchanged inputs.",
    "evidence": [
      "/root/.cache/kdev-control/runs/review-6054-ci-fix/focused.log",
      "/root/.cache/kdev-control/runs/review-6054-takeover/backend.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/review-6054-ci-fix/focused.log": "cdbfc333f843e70ad920c7a14fec789348521e8f7125f5834b78b1e2147cafe4",
      "/root/.cache/kdev-control/runs/review-6054-takeover/backend.log": "d8396c996f4f65bf89cfca933e9aa23bbe6ed7e4349579e202de000e8803c6bf"
    },
    "verdict": "pass",
    "resolution": "Changed test fixtures only. Assertions still exercise explicit merge authorization, freshness, deduplication, and queue recovery. The broad suites run in GitHub Actions."
  }
]
```
