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

Evidence provenance: attempt 1 entries with `verdict: "fail"` establish the baseline on the clean `HEAD^` checkout `4efb6ccd6a166360bf316dbe23032caff7367c14`, before the implementation changes. Attempt 2 entries with `verdict: "pass"` establish the candidate in the dirty working tree based on that same commit, bound by work-order input digest `e575cb811d6f39586f8e18c11f910d3865f2f51571bb3b91bd82d620b9638d81`; the implementation tree was committed as PR head `7339b3bd90f7b06b8369eb2d30cb77991326d631` before this review correction. The `revision` field in both histories records the shared base commit. The referenced `implementation.json` preserves separate `baseline` and passing `checks` records and remains unchanged.

Follow-up attempt 3 entries bind to current implementation inputs digest `02e49af5b04972cc54d3032c6c38a8d839089292dc10d1078d6019f09c9bb8f7` and were run on synthetic merge commit `da20a65688adc800c9ad3ad3f29af7181c9569e1` of base `4852921e10c86d637aa5f5b95e2ffef219358d24` with the correction candidate based on PR head `baa85bcfc243c25c670a435a3165eee51da5db16`. The report `/root/.cache/kdev-control/runs/cleanup-analysis-recovery-7f10e20e/fixup-baa85/synthetic/evidence.json` records the new runs (SHA-256 `0f68baa1456dce07794529356bd7d4fd280bb1f38a4ece950a71ffe6bfbed12f`). Attempts 1 and 2 and the original implementation report remain unchanged.

```json
[
  {
    "id": "recover",
    "attempt": 1,
    "revision": "4efb6ccd6a166360bf316dbe23032caff7367c14",
    "digest": "e575cb811d6f39586f8e18c11f910d3865f2f51571bb3b91bd82d620b9638d81",
    "observed": "BASELINE (clean HEAD^ 4efb6ccd6a166360bf316dbe23032caff7367c14, before implementation): first and middle deadline-flagged pages failed immediately as analysis_stalled.",
    "evidence": ["/root/.cache/kdev-control/runs/cleanup-analysis-recovery-7f10e20e/implementation.json"],
    "sha256": {"/root/.cache/kdev-control/runs/cleanup-analysis-recovery-7f10e20e/implementation.json": "8144e56e136f2ae5d55bd9afb673b9efc4b3409b8006fd03ebabd4e8d7483f1b"},
    "verdict": "fail"
  },
  {
    "id": "recover",
    "attempt": 2,
    "revision": "4efb6ccd6a166360bf316dbe23032caff7367c14",
    "digest": "e575cb811d6f39586f8e18c11f910d3865f2f51571bb3b91bd82d620b9638d81",
    "observed": "PASSING CANDIDATE (dirty tree on base 4efb6ccd6a166360bf316dbe23032caff7367c14, digest e575cb811d6f39586f8e18c11f910d3865f2f51571bb3b91bd82d620b9638d81, committed as PR head 7339b3bd90f7b06b8369eb2d30cb77991326d631): first and middle pages matched control counts, bytes, skips and manifest membership; retries retained frozen inputs and advanced after skip-only progress.",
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
    "observed": "BASELINE (clean HEAD^ 4efb6ccd6a166360bf316dbe23032caff7367c14, before implementation): the scan stopped after one read, so bounded recovery assertions failed.",
    "evidence": ["/root/.cache/kdev-control/runs/cleanup-analysis-recovery-7f10e20e/implementation.json"],
    "sha256": {"/root/.cache/kdev-control/runs/cleanup-analysis-recovery-7f10e20e/implementation.json": "8144e56e136f2ae5d55bd9afb673b9efc4b3409b8006fd03ebabd4e8d7483f1b"},
    "verdict": "fail"
  },
  {
    "id": "stop",
    "attempt": 2,
    "revision": "4efb6ccd6a166360bf316dbe23032caff7367c14",
    "digest": "e575cb811d6f39586f8e18c11f910d3865f2f51571bb3b91bd82d620b9638d81",
    "observed": "PASSING CANDIDATE (dirty tree on base 4efb6ccd6a166360bf316dbe23032caff7367c14, digest e575cb811d6f39586f8e18c11f910d3865f2f51571bb3b91bd82d620b9638d81, committed as PR head 7339b3bd90f7b06b8369eb2d30cb77991326d631): persistent stalls failed closed after three reads; cancellation, generation changes, errors, inconsistent bounds and unflagged stalls interrupted retries.",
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
    "observed": "BASELINE (clean HEAD^ 4efb6ccd6a166360bf316dbe23032caff7367c14, before implementation): the real SQLite preview failed instead of reaching approval.",
    "evidence": ["/root/.cache/kdev-control/runs/cleanup-analysis-recovery-7f10e20e/implementation.json"],
    "sha256": {"/root/.cache/kdev-control/runs/cleanup-analysis-recovery-7f10e20e/implementation.json": "8144e56e136f2ae5d55bd9afb673b9efc4b3409b8006fd03ebabd4e8d7483f1b"},
    "verdict": "fail"
  },
  {
    "id": "preserve",
    "attempt": 2,
    "revision": "4efb6ccd6a166360bf316dbe23032caff7367c14",
    "digest": "e575cb811d6f39586f8e18c11f910d3865f2f51571bb3b91bd82d620b9638d81",
    "observed": "PASSING CANDIDATE (dirty tree on base 4efb6ccd6a166360bf316dbe23032caff7367c14, digest e575cb811d6f39586f8e18c11f910d3865f2f51571bb3b91bd82d620b9638d81, committed as PR head 7339b3bd90f7b06b8369eb2d30cb77991326d631): the real cleanup reduced eligible output while native, plugin:kandev-session-cost lifetime and daily values, and legacy session totals remained identical; late rows stayed excluded.",
    "resolution": "The accepted recovered preview was approved once through the real repository adapter; the frozen manifest restricted the cleanup run and all accounting snapshots matched.",
    "evidence": ["/root/.cache/kdev-control/runs/cleanup-analysis-recovery-7f10e20e/implementation.json"],
    "sha256": {"/root/.cache/kdev-control/runs/cleanup-analysis-recovery-7f10e20e/implementation.json": "8144e56e136f2ae5d55bd9afb673b9efc4b3409b8006fd03ebabd4e8d7483f1b"},
    "verdict": "pass"
  },
  {
    "id": "recover",
    "attempt": 3,
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24",
    "digest": "02e49af5b04972cc54d3032c6c38a8d839089292dc10d1078d6019f09c9bb8f7",
    "observed": "PASSING FOLLOW-UP (synthetic merge commit da20a65688adc800c9ad3ad3f29af7181c9569e1, base 4852921e10c86d637aa5f5b95e2ffef219358d24, correction candidate based on PR head baa85bcfc243c25c670a435a3165eee51da5db16): the focused normal and race cleanup suites passed; TestAnalysisSlowPage retained recovery behavior and row limits of 25, 1, then 50 after progress.",
    "resolution": "Extracted retry row-limit selection and upper-bound adoption without changing behavior; the focused recovery suite passed on the current-base synthetic merge.",
    "evidence": ["/root/.cache/kdev-control/runs/cleanup-analysis-recovery-7f10e20e/fixup-baa85/synthetic/evidence.json"],
    "sha256": {"/root/.cache/kdev-control/runs/cleanup-analysis-recovery-7f10e20e/fixup-baa85/synthetic/evidence.json": "0f68baa1456dce07794529356bd7d4fd280bb1f38a4ece950a71ffe6bfbed12f"},
    "verdict": "pass"
  },
  {
    "id": "stop",
    "attempt": 3,
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24",
    "digest": "02e49af5b04972cc54d3032c6c38a8d839089292dc10d1078d6019f09c9bb8f7",
    "observed": "PASSING FOLLOW-UP (synthetic merge commit da20a65688adc800c9ad3ad3f29af7181c9569e1, base 4852921e10c86d637aa5f5b95e2ffef219358d24, correction candidate based on PR head baa85bcfc243c25c670a435a3165eee51da5db16): TestAnalysisSlowPage and TestIncompletePreview passed in normal and race runs, retaining persistent-stall, cancellation, generation, error and inconsistent-bound checks.",
    "resolution": "The lint refactor preserved fail-closed retry and interruption behavior; both focused stop-condition suites passed on the current-base synthetic merge.",
    "evidence": ["/root/.cache/kdev-control/runs/cleanup-analysis-recovery-7f10e20e/fixup-baa85/synthetic/evidence.json"],
    "sha256": {"/root/.cache/kdev-control/runs/cleanup-analysis-recovery-7f10e20e/fixup-baa85/synthetic/evidence.json": "0f68baa1456dce07794529356bd7d4fd280bb1f38a4ece950a71ffe6bfbed12f"},
    "verdict": "pass"
  },
  {
    "id": "preserve",
    "attempt": 3,
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24",
    "digest": "02e49af5b04972cc54d3032c6c38a8d839089292dc10d1078d6019f09c9bb8f7",
    "observed": "PASSING FOLLOW-UP (synthetic merge commit da20a65688adc800c9ad3ad3f29af7181c9569e1, base 4852921e10c86d637aa5f5b95e2ffef219358d24, correction candidate based on PR head baa85bcfc243c25c670a435a3165eee51da5db16): TestAccountingParity passed in normal and race runs, preserving native, Session Cost and legacy accounting parity.",
    "resolution": "The focused accounting parity test passed after the lint refactor on the current-base synthetic merge.",
    "evidence": ["/root/.cache/kdev-control/runs/cleanup-analysis-recovery-7f10e20e/fixup-baa85/synthetic/evidence.json"],
    "sha256": {"/root/.cache/kdev-control/runs/cleanup-analysis-recovery-7f10e20e/fixup-baa85/synthetic/evidence.json": "0f68baa1456dce07794529356bd7d4fd280bb1f38a4ece950a71ffe6bfbed12f"},
    "verdict": "pass"
  }
]
```
