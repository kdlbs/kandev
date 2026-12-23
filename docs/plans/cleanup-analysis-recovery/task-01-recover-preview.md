---
id: "01-recover-preview"
specification_version: 1
title: "Recover timed-out preview reads"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-SYSTEM-PAGE-DATABASE-CLEANUP-001
  - REQ-SYSTEM-PAGE-DATABASE-CLEANUP-002
acceptance_criteria:
  - AC-SYSTEM-PAGE-DATABASE-CLEANUP-001.1
  - AC-SYSTEM-PAGE-DATABASE-CLEANUP-002.2
  - AC-SYSTEM-PAGE-DATABASE-CLEANUP-002.3
system_design:
  - ../../specs/system-page/system-design/database-cleanup.md
---

# Task 01: Recover timed-out preview reads

## Summary

Recover an empty timed-out page without restarting the scan. Verify the approved cleanup still preserves Session Cost measurements and native history.

## In scope

Wrap repoPreviewAdapter in tests to return deterministic timed-out pages. Exercise first and later pages. Before the fix assert the current immediate failure. In Service.stepAnalysis extract a bounded read helper using the design's limits and guards. Include sanitized exhaustion diagnostics.

## Out of scope

Changes to the collection pipeline, deletion rules, rendered surfaces, schedules and the live database.

## Acceptance

- A recovered scan matches an uninterrupted scan, including skipped counts and manifest membership.
- Persistent stalls leave review blocked. Errors, cancellation and generation changes interrupt retries.
- A real fixture cleanup reduces eligible output with identical accounting before and after.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/system/cleanup/analysis.go","apps/backend/internal/system/cleanup/analysis_test.go","apps/backend/internal/system/cleanup/analysis_slow_test.go","apps/backend/internal/system/cleanup/constants.go","apps/backend/internal/system/cleanup/analysis_fixture_test.go","apps/backend/internal/system/cleanup/usage_test.go","apps/backend/internal/system/cleanup/usage_fixture_test.go","apps/backend/internal/system/cleanup/runner.go","apps/backend/internal/system/cleanup/service.go","apps/backend/internal/backendapp/cleanup_candidates.go","apps/backend/internal/task/repository/sqlite/cleanup_preview.go","apps/backend/internal/task/repository/sqlite/cleanup_preview_apply.go"],"scenarios":[
{"id":"recover","ac":["AC-SYSTEM-PAGE-DATABASE-CLEANUP-002.3"],"owner":"01-recover-preview","setup":"Disposable SQLite scan with first or middle page deadline expiry","action":"Run analysis through recovery and compare to control","expected":"Frozen bounds and equal manifest keys, bytes and counts with no duplicates","check":"Go cleanup service TestAnalysisSlowPage","surfaces":[]},
{"id":"stop","ac":["AC-SYSTEM-PAGE-DATABASE-CLEANUP-002.2","AC-SYSTEM-PAGE-DATABASE-CLEANUP-002.3"],"owner":"01-recover-preview","setup":"Stalled provider, cancellation, changed generation and non-timeout controls","action":"Attempt preview and review","expected":"At most three reads per stalled step, immediate interruption on cancellation or error and no usable approval","check":"Go cleanup service TestAnalysisSlowPage and TestIncompletePreview","surfaces":[]},
{"id":"preserve","ac":["AC-SYSTEM-PAGE-DATABASE-CLEANUP-001.1"],"owner":"01-recover-preview","setup":"Legacy session totals without events, native events and imported totals with daily observations on archived sessions","action":"Recover analysis and approve one disposable run","expected":"Output reduced while usage rows, attribution and totals stay identical","check":"Go SQLite TestAccountingParity","surfaces":[]}
]}
```

## Verification

Run the scenarios above in one focused batch. For recovery record requested limits, returned cursors and equality with the control, including a skip-only page. For stop verify unflagged unchanged cursors fail immediately and exhausted retries discard the manifest. Check that the selected cutoff and captured upper bound cannot move when a row arrives during retry. The highest risk is approving a different candidate set after a timeout. Compare exact identities before execution. For preservation use the real unified adapter and a plugin source with distinct all-time and daily values. Assert the shell output was reduced and compare sorted raw observations and accounting by session, model and day to catch silent loss or double counting. Also seed an older session with only task_sessions.tokens_in, tokens_out, tokens_cached_in and cost_subcents. Verify those columns survive unchanged without creating synthetic events. Keep fixture evidence in Results.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run '^(TestAnalysisSlowPage|TestIncompletePreview|TestAccountingParity|TestProtectedCandidates)$' ./internal/system/cleanup)
git diff --check
```

## Files likely touched

- `apps/backend/internal/system/cleanup/analysis.go`
- `apps/backend/internal/system/cleanup/analysis_test.go`
- `apps/backend/internal/system/cleanup/analysis_slow_test.go`
- `apps/backend/internal/system/cleanup/constants.go`
- `apps/backend/internal/system/cleanup/analysis_fixture_test.go`
- `apps/backend/internal/system/cleanup/usage_test.go`
- `apps/backend/internal/system/cleanup/usage_fixture_test.go`

## Dependencies

None.

## Risks

Repeated reads must stay outside the write transaction. Never retry a mutation or skip a row to force progress.

## Parallelism

sequential

## Inputs

[Requirements](../../specs/system-page/requirements/database-cleanup.md) and [design](../../specs/system-page/system-design/database-cleanup.md). Use the existing cleanup fixture and accounting comparison helpers.

## Results

```json
[
  {
    "id": "recover",
    "attempt": 1,
    "revision": "4efb6ccd6a166360bf316dbe23032caff7367c14",
    "digest": "e575cb811d6f39586f8e18c11f910d3865f2f51571bb3b91bd82d620b9638d81",
    "observed": "Before the fix, first and middle pages carrying both deadline flags failed immediately as analysis_stalled. The initial incomplete result matched the reproduced defect.",
    "evidence": ["/root/.cache/kdev-control/runs/cleanup-analysis-recovery-7f10e20e/implementation.json"],
    "sha256": {"/root/.cache/kdev-control/runs/cleanup-analysis-recovery-7f10e20e/implementation.json": "8144e56e136f2ae5d55bd9afb673b9efc4b3409b8006fd03ebabd4e8d7483f1b"},
    "verdict": "fail"
  },
  {
    "id": "recover",
    "attempt": 2,
    "revision": "4efb6ccd6a166360bf316dbe23032caff7367c14",
    "digest": "e575cb811d6f39586f8e18c11f910d3865f2f51571bb3b91bd82d620b9638d81",
    "observed": "Recovered first and middle pages matched uninterrupted counts, bytes, skip totals and exact manifest membership. Retries kept selection, cursor, upper bounds and byte limits fixed, reduced row limits to 25 then 1, and continued after an advancing skip-only page.",
    "resolution": "Retry only flagged empty deadline pages at the same frozen inputs, preserve first-page upper bounds, and accept only the progressing retry page.",
    "evidence": ["/root/.cache/kdev-control/runs/cleanup-analysis-recovery-7f10e20e/implementation.json"],
    "sha256": {"/root/.cache/kdev-control/runs/cleanup-analysis-recovery-7f10e20e/implementation.json": "8144e56e136f2ae5d55bd9afb673b9efc4b3409b8006fd03ebabd4e8d7483f1b"},
    "verdict": "pass"
  },
  {
    "id": "stop",
    "attempt": 1,
    "revision": "4efb6ccd6a166360bf316dbe23032caff7367c14",
    "digest": "e575cb811d6f39586f8e18c11f910d3865f2f51571bb3b91bd82d620b9638d81",
    "observed": "The baseline stopped after one read, so exhaustion, retry interruption and bounded recovery assertions failed.",
    "evidence": ["/root/.cache/kdev-control/runs/cleanup-analysis-recovery-7f10e20e/implementation.json"],
    "sha256": {"/root/.cache/kdev-control/runs/cleanup-analysis-recovery-7f10e20e/implementation.json": "8144e56e136f2ae5d55bd9afb673b9efc4b3409b8006fd03ebabd4e8d7483f1b"},
    "verdict": "fail"
  },
  {
    "id": "stop",
    "attempt": 2,
    "revision": "4efb6ccd6a166360bf316dbe23032caff7367c14",
    "digest": "e575cb811d6f39586f8e18c11f910d3865f2f51571bb3b91bd82d620b9638d81",
    "observed": "Persistent stalls ended after three reads, removed the manifest and blocked Run with sanitized category, attempt and elapsed diagnostics. Unflagged stalls failed on one read; adapter errors, cancellation, generation changes and inconsistent upper bounds interrupted retries.",
    "resolution": "Bounded retries and the fail-closed checks stop on exhaustion, input changes, cancellation and non-timeout failures.",
    "evidence": ["/root/.cache/kdev-control/runs/cleanup-analysis-recovery-7f10e20e/implementation.json"],
    "sha256": {"/root/.cache/kdev-control/runs/cleanup-analysis-recovery-7f10e20e/implementation.json": "8144e56e136f2ae5d55bd9afb673b9efc4b3409b8006fd03ebabd4e8d7483f1b"},
    "verdict": "pass"
  },
  {
    "id": "preserve",
    "attempt": 1,
    "revision": "4efb6ccd6a166360bf316dbe23032caff7367c14",
    "digest": "e575cb811d6f39586f8e18c11f910d3865f2f51571bb3b91bd82d620b9638d81",
    "observed": "Before the fix, the real SQLite preview for the one-time run ended failed instead of reaching approval.",
    "evidence": ["/root/.cache/kdev-control/runs/cleanup-analysis-recovery-7f10e20e/implementation.json"],
    "sha256": {"/root/.cache/kdev-control/runs/cleanup-analysis-recovery-7f10e20e/implementation.json": "8144e56e136f2ae5d55bd9afb673b9efc4b3409b8006fd03ebabd4e8d7483f1b"},
    "verdict": "fail"
  },
  {
    "id": "preserve",
    "attempt": 2,
    "revision": "4efb6ccd6a166360bf316dbe23032caff7367c14",
    "digest": "e575cb811d6f39586f8e18c11f910d3865f2f51571bb3b91bd82d620b9638d81",
    "observed": "The recovered unified SQLite cleanup reduced eligible message output. Native event rows and totals, plugin:kandev-session-cost lifetime measurements and distinct daily buckets, and legacy-only task-session token/cost columns remained identical. A candidate inserted after the frozen upper bound was not included.",
    "resolution": "The accepted recovered preview was approved once through the real repository adapter; the frozen manifest restricted the cleanup run and all accounting snapshots matched.",
    "evidence": ["/root/.cache/kdev-control/runs/cleanup-analysis-recovery-7f10e20e/implementation.json"],
    "sha256": {"/root/.cache/kdev-control/runs/cleanup-analysis-recovery-7f10e20e/implementation.json": "8144e56e136f2ae5d55bd9afb673b9efc4b3409b8006fd03ebabd4e8d7483f1b"},
    "verdict": "pass"
  }
]
```
