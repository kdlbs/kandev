---
id: "02-sidebar-delivery"
specification_version: 1
title: "Verify inactive rows and recovery through task entry"
status: done
wave: 2
depends_on: ["01-review-evidence"]
finishes_after: []
plan: plan.md
requirements:
  - REQ-INTEGRATIONS-GITHUB-PR-REVIEW-CONSISTENCY-001
system_design:
  - ../../specs/integrations/system-design/github-pr-review-consistency.md
acceptance_criteria:
  - AC-INTEGRATIONS-GITHUB-PR-REVIEW-CONSISTENCY-001.2
  - AC-INTEGRATIONS-GITHUB-PR-REVIEW-CONSISTENCY-001.3
---

# Task 02: Verify inactive rows and recovery through task entry

## Summary

Prove the corrected data reaches the user before selection. Verify recovery through the existing background path.

## In scope

Extend the existing summary and Playwright fixtures for review-only updates.
Use real monitoring continuation in Go and the existing mock provider in E2E.
Hold target sync during entry and release it before checking detail. Verify
the target ID and no pre-selection sync frames. Compare the summary and full
PR color rules if they diverge.

## Out of scope

Provider policy changes and polling budget increases.

## Acceptance

- Deferred reads recover on admission and publish the correct aggregate without a click.
- Both viewports preserve blue through entry and reload and reflect a real removal.

## ASCII UI preview

Existing views for AC-INTEGRATIONS-GITHUB-PR-REVIEW-CONSISTENCY-001.3. No layout or copy changes.

```text
Desktop sidebar                 Phone Tasks picker
Other task (selected)           Other task (selected)
Target [PR blue]                Target [PR blue]

Desktop popover                 Phone PR drawer
Awaiting review · 2 requested   Awaiting review · 2 requested
```

With only comments and a branch protection block, the same icon is gray.
Check the requested count independently from unresolved threads.

See the [full preview](plan.md#ascii-ui-preview).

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
    "apps/backend/internal/github/service_pr_watch_review_order_test.go",
    "apps/backend/internal/github/service_pr_watch_thread_completeness_test.go",
    "apps/backend/internal/github/models.go",
    "apps/backend/internal/github/service_pr_feedback_sync.go",
    "apps/backend/internal/github/inbox_evidence.go",
    "apps/backend/internal/github/inbox_attention_test.go",
    "apps/backend/internal/github/inbox_review_regression_test.go",
    "apps/backend/internal/github/inbox_previous_evidence.go",
    "apps/backend/internal/github/inbox_attention.go",
    "apps/backend/internal/github/controller_inbox_attention_test.go",
    "apps/backend/internal/github/service_inbox_refresh_test.go",
    "apps/backend/internal/github/service_pr_conflict_observation_test.go",
    "apps/backend/internal/github/mock_client.go",
    "apps/backend/internal/github/mock_controller.go",
    "apps/backend/internal/github/mock_controller_test.go",
    "apps/backend/internal/github/gh_client.go",
    "apps/backend/internal/github/pat_client.go",
    "apps/backend/internal/github/pat_client_contents_test.go",
    "apps/backend/internal/github/pat_client_reads_test.go",
    "apps/backend/internal/github/poller_pr_continuation.go",
    "apps/backend/internal/github/poller_pr_continuation_test.go",
    "apps/backend/internal/github/poller_test.go",
    "apps/backend/internal/github/service_pr_watch_status_progress_test.go",
    "apps/backend/internal/orchestrator/event_handlers_github_ci_automation.go",
    "apps/backend/internal/orchestrator/event_handlers_github_ci_automation_test.go",
    "apps/backend/internal/github/pr_sidebar_status_delivery_test.go",
    "apps/backend/internal/backendapp/status_summary_adapter.go",
    "apps/backend/internal/task/statussummary/projector_pr.go",
    "apps/backend/internal/task/statussummary/projector_pr_precedence_test.go",
    "apps/web/components/github/pr-task-icon.tsx",
    "apps/web/components/github/pr-task-status.ts",
    "apps/web/e2e/helpers/api-client.ts",
    "apps/web/e2e/tests/pr/pr-sidebar-background-refresh-fixtures.ts",
    "apps/web/e2e/tests/pr/pr-sidebar-background-refresh.spec.ts",
    "apps/web/e2e/tests/pr/mobile-pr-sidebar-background-refresh.spec.ts",
    "apps/web/e2e/tests/pr/pr-review-event-approval.spec.ts",
    "apps/web/e2e/tests/docker/userns-sandbox.spec.ts",
    ".changelog/pr-6054.json"
  ],
  "scenarios": [
    {
      "id": "review-resume",
      "ac": [
        "AC-INTEGRATIONS-GITHUB-PR-REVIEW-CONSISTENCY-001.2",
        "AC-INTEGRATIONS-GITHUB-PR-REVIEW-CONSISTENCY-001.3"
      ],
      "owner": "02-sidebar-delivery",
      "setup": "Known PR with passing CI and a deferred read",
      "action": "Resume monitoring with two requests while a branch search remains deferred",
      "expected": "Read back the row and emitted awaiting_review summary without task entry",
      "check": "(cd apps/backend && go test -trimpath -tags fts5 ./internal/github ./internal/orchestrator -run 'TestPRReviewConsistency|TestCIAutomationReadyToMerge|TestTaskPRReviewRequestsZeroRejectsLatePending|TestTaskPRReviewHistoryAndRequestEvidenceMergeIndependently|TestDecodedLateHistoryDecisionUsesAcceptedRequestEvidence|TestTaskPRPendingIsDerivedFromRequestEvidence|TestBatchedGraphQLIncompleteReviewEvidencePreservesBlockers|TestSyncTaskPRReviewEvidence|TestSyncTaskPRRequestZero|TestPRStatusFromTaskPRSnapshot|TestReviewRequestReadersTreatNullAsUnknownAndEmptyAsZero|TestBatchedGraphQLPartialReviewHistoryPreservesChangesRequested|TestGraphQLReviewHistoryRequiresCompleteConnection|TestRunBatchedPRQuery_PaginatesReviewHistory|TestRunBatchedBranchQuery_PaginatesReviewHistory|TestRunBatchedPRQuery_RejectsIncompleteReviewHistoryPage|TestRunBatchedPRQuery_DoesNotCompleteMalformedInitialReviewHistory|TestSyncTaskPRReviewThreadsRequireCompleteConnection|TestPATClient_GetPRStatus_LaterCommentFromAnApprover|TestPATClient_GetPRStatus_RequestedReviewersDrivePendingCount|TestPATClient_GetPR_PartialReviewerFieldsPreserveKnownPositive|TestSyncTaskPRReviewEvidenceDoesNotCarryAcrossHead|TestPRMonitorContinuation_|TestPRSidebarDelivery_' -count=1 -timeout=5m)",
      "surfaces": [],
      "cadence": "integrated"
    },
    {
      "id": "inactive-review",
      "ac": [
        "AC-INTEGRATIONS-GITHUB-PR-REVIEW-CONSISTENCY-001.3"
      ],
      "owner": "02-sidebar-delivery",
      "setup": "Use the same open protected PR on both projects with another task selected",
      "action": "Publish two requests, open target, inspect detail, return, reload and clear requests with comments remaining",
      "expected": "Blue before entry and after sync, two requested in detail, gray after confirmed removal without a shortfall",
      "check": "(cd apps/backend && go test -trimpath -tags fts5 ./internal/task/statussummary -run 'TestPullRequestAggregateStatePrecedence|TestPullRequestAggregateStateAcrossPullRequests' -count=1 -timeout=5m) && scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --project chromium e2e/tests/pr/pr-review-event-approval.spec.ts e2e/tests/pr/pr-sidebar-background-refresh.spec.ts -- --retries=0 && scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --reuse-build --project mobile-chrome e2e/tests/pr/mobile-pr-sidebar-background-refresh.spec.ts -- --retries=0 && scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --project containers tests/docker/userns-sandbox.spec.ts -- --grep 'enables bwrap user namespaces only for opted-in profiles' --retries=0",
      "surfaces": [
        "desktop-sidebar",
        "desktop-popover",
        "phone-picker",
        "phone-drawer"
      ],
      "cadence": "integrated"
    }
  ]
}
```

## Verification

```sh
(cd apps/backend && go test -trimpath -tags fts5 ./internal/github ./internal/orchestrator -run 'TestPRReviewConsistency|TestCIAutomationReadyToMerge|TestTaskPRReviewRequestsZeroRejectsLatePending|TestTaskPRReviewHistoryAndRequestEvidenceMergeIndependently|TestDecodedLateHistoryDecisionUsesAcceptedRequestEvidence|TestTaskPRPendingIsDerivedFromRequestEvidence|TestBatchedGraphQLIncompleteReviewEvidencePreservesBlockers|TestSyncTaskPRReviewEvidence|TestSyncTaskPRRequestZero|TestPRStatusFromTaskPRSnapshot|TestReviewRequestReadersTreatNullAsUnknownAndEmptyAsZero|TestBatchedGraphQLPartialReviewHistoryPreservesChangesRequested|TestGraphQLReviewHistoryRequiresCompleteConnection|TestRunBatchedPRQuery_PaginatesReviewHistory|TestRunBatchedBranchQuery_PaginatesReviewHistory|TestRunBatchedPRQuery_RejectsIncompleteReviewHistoryPage|TestRunBatchedPRQuery_DoesNotCompleteMalformedInitialReviewHistory|TestSyncTaskPRReviewThreadsRequireCompleteConnection|TestPATClient_GetPRStatus_LaterCommentFromAnApprover|TestPATClient_GetPRStatus_RequestedReviewersDrivePendingCount|TestPATClient_GetPR_PartialReviewerFieldsPreserveKnownPositive|TestSyncTaskPRReviewEvidenceDoesNotCarryAcrossHead|TestPRMonitorContinuation_|TestPRSidebarDelivery_' -count=1 -timeout=5m)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/task/statussummary -run 'TestPullRequestAggregateStatePrecedence|TestPullRequestAggregateStateAcrossPullRequests' -count=1 -timeout=5m)
scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --project chromium e2e/tests/pr/pr-review-event-approval.spec.ts e2e/tests/pr/pr-sidebar-background-refresh.spec.ts -- --retries=0
scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --reuse-build --project mobile-chrome e2e/tests/pr/mobile-pr-sidebar-background-refresh.spec.ts -- --retries=0
scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --project containers tests/docker/userns-sandbox.spec.ts -- --grep 'enables bwrap user namespaces only for opted-in profiles' --retries=0
```

Retain row and summary assertions, frame trace and before/after captures for both projects. Inspect active selection, color, count and clipping per the UI review guide.
Record hashes and revision in Results. If dependencies are unavailable, record the gap in Resume.

## Files likely touched

Extend pr_sidebar_status_delivery_test.go and the mock fixtures/controller tests, plus the desktop and phone background-refresh specs. Keep the compact summary projector aligned with the hydrated PR icon when unresolved comments coexist with requests or branch protection.

## Dependencies

Task 01 provides the verified writer for this integrated journey. Requires installed web dependencies and Playwright browsers.

## Risks

A lifecycle transition can mask a missing review-only update. Keep state, head and checks fixed.

## Parallelism

Sequential within this package.

## Inputs

Use the Scenarios file list and linked design. Expand inputs before recording evidence if the diff grows.

## Resume

```json
{
  "progress": "Current-base desktop and phone Chromium journeys pass, and the changed user-namespace fixture test passes. The PR sidebar production UI is unchanged in this candidate; existing captures document the blue, detail and removal states.",
  "files": "Archived prior Task 02 receipts, current desktop/phone/user-namespace E2E proof, backend regressions and refreshed work-order evidence.",
  "evidence": "/root/.cache/kdev-control/runs/review-6054-delivery-8c218b/backend-focused.log; /root/.cache/kdev-control/runs/review-6054-delivery-8c218b/desktop-e2e.log; /root/.cache/kdev-control/runs/review-6054-delivery-8c218b/mobile-e2e.log; /root/.cache/kdev-control/runs/review-6054-delivery-8c218b/userns-e2e.log; /root/.cache/kdev-control/runs/review-6054-delivery-8c218b/task-02-results-history.json; /root/.cache/kdev-control/runs/review-6054-delivery-8c218b/status-summary.log",
  "remaining": "The integrated candidate remains local and has no hosted CI; direct reviewer approval is pending. Implementation handoff identity: 99bcc58ee0b5a1d0522eecfa9015e6a2bdc60c53c3f80938a07ed2337ca5b74c.",
  "next": "Send the exact candidate and implementation handoff identity for review, then use a bounded CI wait after the approved revision is pushed."
}
```

## Results

```json
[
  {
    "id": "review-resume",
    "revision": "8c218b2bd1bcdee593f4eefeb080e8f8dc7f91b4",
    "digest": "d5d0b909f3015c11bd47492461766aeec1c996334158cd8f5a2538c7025f413f",
    "observed": "On the integrated current base, the backend review/watch/automation regression set passed, including inactive-row delivery and the new partial-request/head-change controls.",
    "evidence": [
      "/root/.cache/kdev-control/runs/review-6054-delivery-8c218b/backend-focused.log",
      "/root/.cache/kdev-control/runs/review-6054-delivery-8c218b/task-02-results-history.json",
      "/root/.cache/kdev-control/runs/review-6054-delivery-8c218b/status-summary.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/review-6054-delivery-8c218b/backend-focused.log": "6fec31b19800a985c9286e98636e0c59fa5add40a5aec384b8fc6e56db95849c",
      "/root/.cache/kdev-control/runs/review-6054-delivery-8c218b/task-02-results-history.json": "a3b5fb3e0623ca32b21b349279ed42443edd898f7c352e7579337e10001cbf5c",
      "/root/.cache/kdev-control/runs/review-6054-delivery-8c218b/status-summary.log": "d7ad9a263c0919d66fc855df0e069cd9232e11861d34e46bece591bf00a31d3b"
    },
    "verdict": "pass",
    "resolution": "Refresh the backend delivery and automation proof on the current-base candidate; preserve current-head review request evidence as the auto-merge requirement.",
    "attempt": 1
  },
  {
    "id": "inactive-review",
    "revision": "8c218b2bd1bcdee593f4eefeb080e8f8dc7f91b4",
    "digest": "d5d0b909f3015c11bd47492461766aeec1c996334158cd8f5a2538c7025f413f",
    "observed": "On the integrated candidate, desktop Chromium passed 3 tests and phone Chromium passed 2; the corrected user-namespace wording test passed 1. The existing PR sidebar and detail captures remain representative because this candidate changed backend logic and E2E assertions only; captures show blue before entry and reload, two requested reviewers in detail, then gray after request removal while the comment remains.",
    "evidence": [
      "/root/.cache/kdev-control/runs/review-6054-delivery-8c218b/backend-focused.log",
      "/root/.cache/kdev-control/runs/review-6054-delivery-8c218b/userns-e2e.log",
      "/root/.cache/kdev-control/runs/review-6054-delivery-8c218b/desktop-e2e.log",
      "/root/.cache/kdev-control/runs/review-6054-delivery-8c218b/mobile-e2e.log",
      "/root/.cache/kdev-control/runs/review-6054-delivery-8c218b/status-summary.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/review-6054-delivery-8c218b/backend-focused.log": "6fec31b19800a985c9286e98636e0c59fa5add40a5aec384b8fc6e56db95849c",
      "/root/.cache/kdev-control/runs/review-6054-delivery-8c218b/userns-e2e.log": "ddfc0bdcc40aeaf305a22eb0b04898568a1354a7c1ab201a49b22e4f4e7ceb01",
      "/root/.cache/kdev-control/runs/review-6054-delivery-8c218b/desktop-e2e.log": "4618aabb50eab724bd3f1a0ef0bde32bd374d8ed95c8ae1b618335cfbb325340",
      "/root/.cache/kdev-control/runs/review-6054-delivery-8c218b/mobile-e2e.log": "f98b6070a1089861a911ec39d6cea5349431e549ebabd7f4a2216d7cf411dca7",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274-independent-19bc/screenshots-final/desktop-review-row-blue.png": "72f7b1de5e68235c4fd94838659cb86828df2db326d01ebe2d7eeae661c2216e",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274-independent-19bc/screenshots-final/desktop-review-detail-two-requested.png": "fee468d8663cb2c53d710b5958fe6e283a6372ce6c14155ce56c7d8fa6cb26d7",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274-independent-19bc/screenshots-final/mobile-review-picker-blue.png": "3813107ffb9a42bf40d2c41b702cdc7561abb9e4ac8edcf56362b284f83aa6a6",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274-independent-19bc/screenshots-final/mobile-review-drawer-two-requested.png": "eec9d0ee7808eafc684a2fcf202104c328ccc745e9ae2430baaa5c19105ec1fa",
      "/root/.cache/kdev-control/runs/review-6054-delivery-8c218b/status-summary.log": "d7ad9a263c0919d66fc855df0e069cd9232e11861d34e46bece591bf00a31d3b"
    },
    "review": {
      "desktop-sidebar": {
        "capture": "/root/.cache/kdev-control/runs/review-6054-1797819398274-independent-19bc/screenshots-final/desktop-review-row-blue.png",
        "simplicity_verdict": "pass",
        "simplicity": "The existing PR icon shows review state without new controls.",
        "visual_verdict": "pass",
        "visual": "Blue before entry and after reload; gray after removal; no clipping."
      },
      "desktop-popover": {
        "capture": "/root/.cache/kdev-control/runs/review-6054-1797819398274-independent-19bc/screenshots-final/desktop-review-detail-two-requested.png",
        "simplicity_verdict": "pass",
        "simplicity": "The popover separates checks, reviews, comments, and branch policy.",
        "visual_verdict": "pass",
        "visual": "Two requests and one thread fit without clipping."
      },
      "phone-picker": {
        "capture": "/root/.cache/kdev-control/runs/review-6054-1797819398274-independent-19bc/screenshots-final/mobile-review-picker-blue.png",
        "simplicity_verdict": "pass",
        "simplicity": "The existing PR icon shows review state in the phone picker.",
        "visual_verdict": "pass",
        "visual": "Blue through entry and reload, gray after removal, no overflow."
      },
      "phone-drawer": {
        "capture": "/root/.cache/kdev-control/runs/review-6054-1797819398274-independent-19bc/screenshots-final/mobile-review-drawer-two-requested.png",
        "simplicity_verdict": "pass",
        "simplicity": "The existing drawer shows review requests and comment state.",
        "visual_verdict": "pass",
        "visual": "Two requests and one thread fit without clipping."
      }
    },
    "verdict": "pass",
    "resolution": "Re-ran desktop and phone journeys plus the corrected E2E fixture on the integrated candidate; prior visual captures remain applicable because PR sidebar production UI was unchanged.",
    "attempt": 1
  }
]
```
