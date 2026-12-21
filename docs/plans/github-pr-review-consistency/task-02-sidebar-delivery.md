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
    "apps/backend/internal/github/service_pr_watch.go",
    "apps/backend/internal/github/service_pr_watch_review_evidence_test.go",
    "apps/backend/internal/github/models.go",
    "apps/backend/internal/github/service_pr_feedback_sync.go",
    "apps/backend/internal/github/inbox_evidence.go",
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
    "apps/backend/internal/github/poller_pr_continuation.go",
    "apps/backend/internal/github/poller_pr_continuation_test.go",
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
      "check": "(cd apps/backend && go test -trimpath -tags fts5 ./internal/github ./internal/orchestrator -run 'TestPRReviewConsistency|TestCIAutomationReadyToMerge|TestSyncTaskPRReviewEvidence|TestSyncTaskPRRequestZero|TestPRStatusFromTaskPRSnapshot|TestReviewRequestReadersTreatNullAsUnknownAndEmptyAsZero|TestBatchedGraphQLPartialReviewHistoryPreservesChangesRequested|TestGraphQLReviewHistoryRequiresCompleteConnection|TestPATClient_GetPRStatus_LaterCommentFromAnApprover|TestPATClient_GetPRStatus_RequestedReviewersDrivePendingCount|TestPRMonitorContinuation_|TestPRSidebarDelivery_' -count=1 -timeout=5m)",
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
      "check": "(cd apps/backend && go test -trimpath -tags fts5 ./internal/task/statussummary -run 'TestPullRequestAggregateStatePrecedence|TestPullRequestAggregateStateAcrossPullRequests' -count=1 -timeout=5m) && scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --project chromium e2e/tests/pr/pr-sidebar-background-refresh.spec.ts -- --retries=0 && scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --reuse-build --project mobile-chrome e2e/tests/pr/mobile-pr-sidebar-background-refresh.spec.ts -- --retries=0",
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
(cd apps/backend && go test -trimpath -tags fts5 ./internal/github ./internal/orchestrator -run 'TestPRReviewConsistency|TestCIAutomationReadyToMerge|TestSyncTaskPRReviewEvidence|TestSyncTaskPRRequestZero|TestPRStatusFromTaskPRSnapshot|TestReviewRequestReadersTreatNullAsUnknownAndEmptyAsZero|TestBatchedGraphQLPartialReviewHistoryPreservesChangesRequested|TestGraphQLReviewHistoryRequiresCompleteConnection|TestPATClient_GetPRStatus_LaterCommentFromAnApprover|TestPATClient_GetPRStatus_RequestedReviewersDrivePendingCount|TestPRMonitorContinuation_|TestPRSidebarDelivery_' -count=1 -timeout=5m)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/task/statussummary -run 'TestPullRequestAggregateStatePrecedence|TestPullRequestAggregateStateAcrossPullRequests' -count=1 -timeout=5m)
scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --project chromium e2e/tests/pr/pr-sidebar-background-refresh.spec.ts -- --retries=0
scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --reuse-build --project mobile-chrome e2e/tests/pr/mobile-pr-sidebar-background-refresh.spec.ts -- --retries=0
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
  "progress": "Fresh desktop and phone E2E runs passed on the rebased candidate. The task-title phone taps open the target task, review state persists through entry and reload, and explicit removal clears only the requested-review state.",
  "files": "GitHub review evidence and fallback code/tests, compact status-summary projector regressions, and the desktop/phone background-refresh specs.",
  "evidence": "/root/.cache/kdev-control/runs/review-6054-1797819398274/backend-focused-final.log; /root/.cache/kdev-control/runs/review-6054-1797819398274/status-summary-final.log; /root/.cache/kdev-control/runs/review-6054-1797819398274/desktop-e2e-final.log; /root/.cache/kdev-control/runs/review-6054-1797819398274/mobile-e2e-final.log; screenshots: /root/.cache/kdev-control/runs/review-6054-1797819398274/screenshots",
  "remaining": "Draft PR re-review and hosted CI on the revised head remain pending.",
  "next": "Review the pushed draft candidate and pending CI."
}
```

## Results

```json
[
  {
    "id": "review-resume",
    "attempt": 1,
    "revision": "e5aa93436967b893ee22ffe796e07b68a0f115b7+working-tree",
    "digest": "d61a2d31c5da79cf85e004e4f5afcfc6f79211e9e63791ba7cb8405845e815a6",
    "observed": "The reader-order, missing-versus-zero, deferred continuation and review-only inactive-task cases passed. Review requests stayed independent from comments and required approvals, and the automation safeguard still rejected unresolved threads.",
    "evidence": [
      "/root/.cache/kdev-control/runs/github-pr-review-consistency/backend-focused-implementation-final.log",
      "/root/.cache/kdev-control/runs/github-pr-review-consistency/status-summary-projector-final.log",
      "/root/.cache/kdev-control/runs/github-pr-review-consistency/go-lint-final.log",
      "/root/.cache/kdev-control/runs/github-pr-review-consistency/web-lint-final.log",
      "/root/.cache/kdev-control/runs/github-pr-review-consistency/web-typecheck-final.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/github-pr-review-consistency/backend-focused-implementation-final.log": "d18fef3722a81fef65b2427bbfbae6ebdf1c731883ee2ecb8ab3ba592c5d7278",
      "/root/.cache/kdev-control/runs/github-pr-review-consistency/status-summary-projector-final.log": "35522b7b370dc03fb1d85bf7a6168a8048a3e3a0030bc625a7d5f24c1af9c7ec",
      "/root/.cache/kdev-control/runs/github-pr-review-consistency/go-lint-final.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/github-pr-review-consistency/web-lint-final.log": "d245c83fb3a7f80d01ca56868009ec6da92bcef4a79f087e47f3b4c151e19aa5",
      "/root/.cache/kdev-control/runs/github-pr-review-consistency/web-typecheck-final.log": "7527662d34e9bb5ed6299bf5f853f39e2e83921dc54e39a02ce6af0c648697ed"
    },
    "verdict": "pass"
  },
  {
    "id": "inactive-review",
    "attempt": 1,
    "revision": "e5aa93436967b893ee22ffe796e07b68a0f115b7+working-tree",
    "digest": "d61a2d31c5da79cf85e004e4f5afcfc6f79211e9e63791ba7cb8405845e815a6",
    "observed": "Desktop and phone tests passed. Each inactive row was blue before entry and after reload; the held entry sync carried the target task ID; the detail surfaces showed two requests and an unresolved comment; explicit zero turned the rows gray while the comment and branch-protection state remained visible. The compact summary no longer promoted unresolved comments to failure.",
    "evidence": [
      "/root/.cache/kdev-control/runs/github-pr-review-consistency/desktop-e2e-final.log",
      "/root/.cache/kdev-control/runs/github-pr-review-consistency/mobile-e2e-final.log",
      "/root/.cache/kdev-control/runs/github-pr-review-consistency/desktop-capture.log",
      "/root/.cache/kdev-control/runs/github-pr-review-consistency/mobile-capture.log",
      "/root/.cache/kdev-control/runs/github-pr-review-consistency/screenshots/desktop-review-row-blue.png",
      "/root/.cache/kdev-control/runs/github-pr-review-consistency/screenshots/desktop-review-detail-two-requested.png",
      "/root/.cache/kdev-control/runs/github-pr-review-consistency/screenshots/desktop-review-row-after-reload.png",
      "/root/.cache/kdev-control/runs/github-pr-review-consistency/screenshots/desktop-review-comment-remains-gray.png",
      "/root/.cache/kdev-control/runs/github-pr-review-consistency/screenshots/mobile-review-picker-blue.png",
      "/root/.cache/kdev-control/runs/github-pr-review-consistency/screenshots/mobile-review-drawer-two-requested.png",
      "/root/.cache/kdev-control/runs/github-pr-review-consistency/screenshots/mobile-review-picker-after-reload.png",
      "/root/.cache/kdev-control/runs/github-pr-review-consistency/screenshots/mobile-review-comment-remains-gray.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/github-pr-review-consistency/desktop-e2e-final.log": "a065b06f2c9d644fed7e53b9971a8cb0bda1f021e0b8076a56a3b9183395f85e",
      "/root/.cache/kdev-control/runs/github-pr-review-consistency/mobile-e2e-final.log": "812d04f3aadc07a335c6d6be0fba8d12a8370f1fcba190f77284824f65a06e6e",
      "/root/.cache/kdev-control/runs/github-pr-review-consistency/desktop-capture.log": "1d5893e17e3db64713c367b341e45b7ef4c463b2ee0726a69c8c925db60f053b",
      "/root/.cache/kdev-control/runs/github-pr-review-consistency/mobile-capture.log": "02f7630f63992f78f8d10a3bde6c81404661c8a51a51f5aa89712a7a54817a77",
      "/root/.cache/kdev-control/runs/github-pr-review-consistency/screenshots/desktop-review-row-blue.png": "3e814cc29e45de9b2b149e9bac32d436f7c3613a2bd750b64469c597799e2751",
      "/root/.cache/kdev-control/runs/github-pr-review-consistency/screenshots/desktop-review-detail-two-requested.png": "180453af5689a8943b57d7d2980a9e168c81944a19dc22c33297e198597227aa",
      "/root/.cache/kdev-control/runs/github-pr-review-consistency/screenshots/desktop-review-row-after-reload.png": "b8f46c132101f7ed3b093e16767177d32ac16e89f8f5e598418793cbd0d2c339",
      "/root/.cache/kdev-control/runs/github-pr-review-consistency/screenshots/desktop-review-comment-remains-gray.png": "3efe93835157dbf764b34e921b6c5ac1993a7b5139ec03799776d2266170e3b2",
      "/root/.cache/kdev-control/runs/github-pr-review-consistency/screenshots/mobile-review-picker-blue.png": "9c6f2055948c77764b6b5d55846ab64edca95764a6799bb7fb3353a3b1343699",
      "/root/.cache/kdev-control/runs/github-pr-review-consistency/screenshots/mobile-review-drawer-two-requested.png": "6a21eb34b7a1ad46f9134eaa0a69ea6bff89cdda03c8e9bd86a513f3311c3f88",
      "/root/.cache/kdev-control/runs/github-pr-review-consistency/screenshots/mobile-review-picker-after-reload.png": "19d40b5a91bdb93ca5effe1df2eb338566f9f47a9a3dc7c69fcd8fd0d32bfaf9",
      "/root/.cache/kdev-control/runs/github-pr-review-consistency/screenshots/mobile-review-comment-remains-gray.png": "cdcc84e93863056fb3f89c0276db9599ebc14f16a1986f762baa897085f11d59"
    },
    "review": {
      "desktop-sidebar": {
        "capture": "/root/.cache/kdev-control/runs/github-pr-review-consistency/screenshots/desktop-review-row-blue.png",
        "additional_captures": [
          "/root/.cache/kdev-control/runs/github-pr-review-consistency/screenshots/desktop-review-row-after-reload.png",
          "/root/.cache/kdev-control/runs/github-pr-review-consistency/screenshots/desktop-review-comment-remains-gray.png"
        ],
        "simplicity_verdict": "pass",
        "simplicity": "The existing row icon communicates pending review without added copy or controls.",
        "visual_verdict": "pass",
        "visual": "The icon is blue before entry and after reload, then muted after the request is removed; all row content stays within the desktop viewport."
      },
      "desktop-popover": {
        "capture": "/root/.cache/kdev-control/runs/github-pr-review-consistency/screenshots/desktop-review-detail-two-requested.png",
        "simplicity_verdict": "pass",
        "simplicity": "The existing popover separates passing checks, requested reviews and unresolved comments.",
        "visual_verdict": "pass",
        "visual": "Two requests and one unresolved comment are readable without clipping; the popover stays within the desktop viewport."
      },
      "phone-picker": {
        "capture": "/root/.cache/kdev-control/runs/github-pr-review-consistency/screenshots/mobile-review-picker-blue.png",
        "additional_captures": [
          "/root/.cache/kdev-control/runs/github-pr-review-consistency/screenshots/mobile-review-picker-after-reload.png",
          "/root/.cache/kdev-control/runs/github-pr-review-consistency/screenshots/mobile-review-comment-remains-gray.png"
        ],
        "simplicity_verdict": "pass",
        "simplicity": "The existing picker row shows review state with its PR icon and no added copy.",
        "visual_verdict": "pass",
        "visual": "The blue icon remains visible before selection and after reload; it becomes muted after request removal, with no horizontal overflow."
      },
      "phone-drawer": {
        "capture": "/root/.cache/kdev-control/runs/github-pr-review-consistency/screenshots/mobile-review-drawer-two-requested.png",
        "simplicity_verdict": "pass",
        "simplicity": "The existing drawer presents requested reviews and comments in separate rows.",
        "visual_verdict": "pass",
        "visual": "Two requests and one unresolved comment fit in the drawer; viewport and horizontal-overflow assertions passed."
      }
    },
    "verdict": "pass"
  },
  {
    "id": "review-resume",
    "attempt": 2,
    "revision": "3ad025d53832d7bf79023c058d6131b69acccb63+working-tree",
    "digest": "4ac3dcdfb8f925dd50d28536ec6d2c754f96978a5f435ca92672be8bbc2d3afe",
    "observed": "Focused backend continuation, reader and automation checks passed, and the compact summary projector retained the expected pending-review precedence across pull requests. The unresolved-thread guard remained closed for an otherwise passing PR.",
    "evidence": [
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/backend-focused-final.log",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/status-summary-final.log",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/go-lint-final.log",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/web-lint-final.log",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/web-typecheck-final.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/backend-focused-final.log": "3dace0cc63d9afd02e231f8796df3db920d7cefc13b62f877404d16dbc6e8ad6",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/status-summary-final.log": "8cbe16c2ae27d5b57514956ad47ee94e341e09d5e62845883955cf2ad768d5ef",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/go-lint-final.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/web-lint-final.log": "d245c83fb3a7f80d01ca56868009ec6da92bcef4a79f087e47f3b4c151e19aa5",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/web-typecheck-final.log": "7527662d34e9bb5ed6299bf5f853f39e2e83921dc54e39a02ce6af0c648697ed"
    },
    "verdict": "pass",
    "resolution": "Re-ran backend, projector, web lint, and web typecheck checks after rebasing the candidate onto current main."
  },
  {
    "id": "inactive-review",
    "attempt": 2,
    "revision": "3ad025d53832d7bf79023c058d6131b69acccb63+working-tree",
    "digest": "4ac3dcdfb8f925dd50d28536ec6d2c754f96978a5f435ca92672be8bbc2d3afe",
    "observed": "Fresh desktop and phone host Playwright runs each passed two tests. Both views showed the blue review icon before task entry and after reload; the detail surfaces showed two requests and one unresolved comment. Explicit request removal turned the icon gray while the unresolved comment remained, with no clipping or phone horizontal overflow. Phone navigation taps target task-title text, avoiding the PR disclosure.",
    "evidence": [
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/desktop-e2e-final.log",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/desktop-e2e-full.log",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/mobile-e2e-final.log",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/mobile-e2e-full.log",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/screenshots/desktop-review-row-blue.png",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/screenshots/desktop-review-detail-two-requested.png",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/screenshots/desktop-review-row-after-reload.png",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/screenshots/desktop-review-comment-remains-gray.png",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/screenshots/mobile-review-picker-blue.png",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/screenshots/mobile-review-drawer-two-requested.png",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/screenshots/mobile-review-picker-after-reload.png",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/screenshots/mobile-review-comment-remains-gray.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/desktop-e2e-final.log": "7839c2c4ce0b659e4a182a3457c3d166410f91043ac43d3be4e62855192c8b3d",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/desktop-e2e-full.log": "c9bd210a50b4ea160e1ffafc228809891b01069b90ca8d230a2795e4faeb798c",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/mobile-e2e-final.log": "35c09f30b725ab2d8252ac37be34bf4017be38677ca3441937cd79b907ba437d",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/mobile-e2e-full.log": "4665be3dbd84bd27f28d0b8a04e345cf75a6b1cbe0717d8a04fd7e067a9c0f25",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/screenshots/desktop-review-row-blue.png": "692231658d519a5d6a2c41b2600301f151636fca68d0f1d797d48eb07692eda7",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/screenshots/desktop-review-detail-two-requested.png": "0ac2a1a3b2504897871519d7696650332c7b23f44a587b37593ec4185bdd46b3",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/screenshots/desktop-review-row-after-reload.png": "474f8712c6412a404d72a263e69cc325b0e6b0748cebefbf0455677587e41103",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/screenshots/desktop-review-comment-remains-gray.png": "42e88053b203868a8715aa512305eef3a337756615789392a0f50ea9af32efc1",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/screenshots/mobile-review-picker-blue.png": "c7c4f0ba9d49a770af14be0edb079b47648fe3c87c01484fcd482014f961f666",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/screenshots/mobile-review-drawer-two-requested.png": "601a86c95112d4ff3744f46bd0f78e66a181ad7ed52d505ba633e81672cf6737",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/screenshots/mobile-review-picker-after-reload.png": "f00dd9492846d03288820dcea3f4fd29f37a1f0f91ea2f54de17e29afdd922ae",
      "/root/.cache/kdev-control/runs/review-6054-1797819398274/screenshots/mobile-review-comment-remains-gray.png": "e195d5b1423c6cc7539315dae1f158018e252695677aa642b9254895238b3c48"
    },
    "review": {
      "desktop-sidebar": {
        "capture": "/root/.cache/kdev-control/runs/review-6054-1797819398274/screenshots/desktop-review-row-blue.png",
        "additional_captures": [
          "/root/.cache/kdev-control/runs/review-6054-1797819398274/screenshots/desktop-review-row-after-reload.png",
          "/root/.cache/kdev-control/runs/review-6054-1797819398274/screenshots/desktop-review-comment-remains-gray.png"
        ],
        "simplicity_verdict": "pass",
        "simplicity": "The existing desktop row icon communicates pending review without added copy or controls.",
        "visual_verdict": "pass",
        "visual": "Blue is visible before entry and after reload, then gray after request removal; row content remains within the viewport."
      },
      "desktop-popover": {
        "capture": "/root/.cache/kdev-control/runs/review-6054-1797819398274/screenshots/desktop-review-detail-two-requested.png",
        "simplicity_verdict": "pass",
        "simplicity": "The existing detail popover distinguishes passing checks, requested reviews and unresolved comments.",
        "visual_verdict": "pass",
        "visual": "Two requests and one unresolved comment are readable without clipping."
      },
      "phone-picker": {
        "capture": "/root/.cache/kdev-control/runs/review-6054-1797819398274/screenshots/mobile-review-picker-blue.png",
        "additional_captures": [
          "/root/.cache/kdev-control/runs/review-6054-1797819398274/screenshots/mobile-review-picker-after-reload.png",
          "/root/.cache/kdev-control/runs/review-6054-1797819398274/screenshots/mobile-review-comment-remains-gray.png"
        ],
        "simplicity_verdict": "pass",
        "simplicity": "The existing phone task row uses the PR icon to show review status without added copy.",
        "visual_verdict": "pass",
        "visual": "The blue icon stays visible before entry and after reload, then turns gray after removal with no horizontal overflow."
      },
      "phone-drawer": {
        "capture": "/root/.cache/kdev-control/runs/review-6054-1797819398274/screenshots/mobile-review-drawer-two-requested.png",
        "simplicity_verdict": "pass",
        "simplicity": "The existing PR drawer separates passing checks, requested reviews and unresolved comments.",
        "visual_verdict": "pass",
        "visual": "Two requests and one unresolved comment are readable within the phone viewport."
      }
    },
    "verdict": "pass",
    "resolution": "Changed both phone navigation taps to target the task title, then reran desktop and mobile host E2E against the fresh rebased candidate and inspected the captures."
  }
]
```
