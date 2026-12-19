---
created: 2026-12-17
status: draft
requirements:
  - REQ-SYSTEM-PAGE-DATABASE-CLEANUP-001
  - REQ-SYSTEM-PAGE-DATABASE-CLEANUP-002
  - REQ-SYSTEM-PAGE-DATABASE-CLEANUP-003
  - REQ-SYSTEM-PAGE-DATABASE-CLEANUP-004
  - REQ-SYSTEM-PAGE-DATABASE-CLEANUP-005
  - REQ-SYSTEM-PAGE-DATABASE-CLEANUP-006
system_design:
  - ../../specs/system-page/system-design/database-cleanup.md
legacy_specs: []
---

# Implementation Plan: Database cleanup

## Overview

Help administrators reduce SQLite storage without losing any recorded session accounting. Establish preservation first, then build measurement, execution and scheduling before changing the settings entry point. Keep existing controls operational until review and execution are available together.

## Scope

### In scope

One preview, independent one-time and recurring choices, progressive storage details, optional physical shrink, measured receipts, upgrade continuity and protected all-time statistics. See [requirements](../../specs/system-page/requirements/database-cleanup.md).

### Out of scope

A statistics page, deletion of entire sessions, unattended vacuum, pricing changes, arbitrary file removal, dropping indexes without evidence and changes to explicit erasure policy. Use only disposable data for implementation checks.

## Technical approach

Follow the [design](../../specs/system-page/system-design/database-cleanup.md) and [authorization decision](../../decisions/2026-12-17-database-cleanup.md). Reuse owner operations behind one coordinator, avoiding a second accounting store. Introduce versioned system settings for operation history and schedule adoption. Register authenticated status and administrator mutations in system/system.go. Preserve existing behavior on unsupported engines. Stage the new web view with its tests before switching DataLogsSettings in the last order. Keep old route targets working. Reconcile the legacy controls and history design at cutover.

1. Constrain the existing reducers and candidate checks to allowlisted fields. Test native rows, retained projections, legacy backfill and per-event attribution with matching costs across different models. Exercise the real offline and scheduled owners on disposable SQLite fixtures.
2. Add bounded inventory and analysis under system/cleanup. Wire source-specific freshness, growth samples, threshold warning, shared candidate cursor, frozen preview identity, capability checks and paged advanced categories. Compare query plans and write amplification on a synthetic 20 GiB fixture before recommending index changes.
3. Implement persisted one-time approvals and stage receipts. Connect verified backup preparation, delegated bounded commits and a separate guarded vacuum. Recheck candidate identity and free space, handle restart, concurrent status changes, retries and cancellation.
4. Transfer legacy approvals atomically behind a single durable scheduler claim. Exercise cold boot, old-client writes, disabled settings, paused work, replacement, interrupted backup and mixed cadences. Verify current owner and next due time after reopening the database.
5. Build an isolated component fixture replacing both cards with the shared inventory, advanced category selection, accessible preset picker and one generation-aware analysis state. Preserve deep links, other maintenance controls and localized keyboard and touch flows. Show growth, optional threshold control and backup navigation in Details.
6. Activate scheduler adoption, production routes, discovery and the new Backups tab together. Run all browser scenarios here. Connect review, irreversible choices, progress, terminal receipts, schedule editing and safe recovery. Replace legacy card E2E selectors and retain their old versus recent message and backup readbacks. Update public Data & Logs guidance and every supported locale.

The live adapter in internal/backendapp/main.go supplies scoped history and advanced candidates. Scan and transaction predicates must agree. Execute only approved keys and versions. Join workers before reset or restore. Task 02 runs the 20 GiB benchmark explicitly outside standard tests. Task 04 tests adoption in isolation. Task 05 uses Vitest only. Task 06 owns browser evidence for both UI orders and switches legacy write routes to conflict responses.

## Screenshot previews

[Gallery](previews.md) shows the current browser captures and proposed designs. Storage baselines are from the investigation. Candidate counts, timing, available space, backup size after cleanup and outcomes are illustrative. No live cleanup was run.

## ASCII UI preview

UI-01: Settings > Data & Logs > Database, current desktop and phone
```text
History compaction    [Analyze savings]
Old estimate / running estimate
Automatic compaction OFF    [Compact history now: disabled]
History retention     [separate settings]
```

UI-02: Database, proposed desktop
```text
Database | Backups | Logs
Storage & cleanup                        Updated just now
Database   Reusable   Backups   Recovery copies   [Details]
Clean up old details                 [30 days / Custom v]
[Finished or archived tasks v]
[x] Tool results and terminal output              2.14 GiB
[x] Historical diffs                              0.49 GiB
[x] Completed cleanup job details                 0.12 GiB
> Advanced cleanup
Always kept: conversations, costs, models and token usage
2.75 GiB removable content                [Review cleanup]
Automatic cleanup: off                      [Set schedule]
```

UI-03: Database, proposed phone
```text
Database | Backups | Logs
Database       Reusable
Backups        Recovery copies
Clean up old details [Period v]
[Finished or archived tasks v]
[x] Tool results          2.14 GiB
[x] Diffs                 0.49 GiB
[x] Job details           0.12 GiB
> Advanced cleanup
Always kept: chat and all usage
[        Review cleanup          ]
Automatic cleanup [Set schedule]
```

UI-04: Database, replace the summary in place on both layouts
```text
Loading sizes... [skeletons]
Analyzing... 482 checked [Cancel analysis]
Offline. Reconnecting... [Review disabled]
Selection changed [Analyze again]
No matching details [Change period]
Analysis interrupted [Retry analysis]
```

Use a scrolling page below the settings header. Stack estimates and full-width actions on phones. Show a picker drawer for custom ages.

UI-05: Review cleanup, desktop dialog / phone bottom drawer
```text
Review one-time cleanup          | Review one-time cleanup
Scope, ages, categories, losses  | Scope, ages and losses
Always kept: chat and all usage  | Always kept: chat and usage
[x] Verified backup              | [x] Verified backup
[x] Shrink after cleanup         | [x] Shrink after cleanup
Space check and restore warning  | Space and restore warning
[Back]       [Run cleanup once]  | [Back] [Run cleanup once]
```

UI-06: Database, progress and terminal receipts on both layouts
```text
Verifying backup... [Cancel]
Removing details... [Stop cleanup]
Shrinking... [Cannot cancel]
Cleanup saved. Low space. [Retry shrink]
Database down 2.68 GiB / Disk use up 20.10 GiB [Manage backups]
Automatic cleanup: off [Set schedule]
```

Keep title and actions fixed around scrolling review content on phones. Stack results by stage. The checked shrink box illustrates an explicit choice.

The order, protected-data message, one active estimate, separated schedule and phase recovery are required. Visual spacing and example numbers are illustrative.


UI-07: Database, scope and maintenance (desktop / phone)
```text
[Finished or archived v] [Custom v] | [Task scope v]
Tool results [30 days]             | [Custom ages v]
Diffs [90 days]  Jobs [7 days]     | Bottom drawer: ages / apply
Details > Driver, Path, WAL, Schema, Logical totals [Retry]
[Set size warning]   Size warning [Edit] [Disable]
Database maintenance: [Run vacuum] [Run optimize]
Danger area: [Factory reset]
```

Stack actions on phones. Inactive scope warns about unfinished tasks. Review repeats scope and each age. The Details drawer keeps a scrollable body.

## Tests

- AC-SYSTEM-PAGE-DATABASE-CLEANUP-001.1 — `apps/backend/internal/system/cleanup/usage_test.go` / `TestAccountingParity`
- AC-SYSTEM-PAGE-DATABASE-CLEANUP-001.2 — `apps/backend/internal/system/cleanup/usage_test.go` / `TestProtectedCandidates`
- AC-SYSTEM-PAGE-DATABASE-CLEANUP-002.1 — `apps/backend/internal/system/cleanup/analysis_test.go` / `TestDistinctEstimate`
- AC-SYSTEM-PAGE-DATABASE-CLEANUP-002.2 — `apps/backend/internal/system/cleanup/analysis_test.go` / `TestIncompletePreview`
- AC-SYSTEM-PAGE-DATABASE-CLEANUP-003.1 — `apps/backend/internal/system/cleanup/runner_test.go` / `TestApprovalReplay`
- AC-SYSTEM-PAGE-DATABASE-CLEANUP-003.2 — `apps/backend/internal/system/cleanup/runner_test.go` / `TestShrinkRecovery`
- AC-SYSTEM-PAGE-DATABASE-CLEANUP-004.1 — `apps/backend/internal/system/cleanup/schedule_test.go` / `TestScheduleAdoption`
- AC-SYSTEM-PAGE-DATABASE-CLEANUP-005.1 — `apps/web/components/settings/system/database-cleanup.test.tsx` / `progressive storage`
- AC-SYSTEM-PAGE-DATABASE-CLEANUP-005.2 — `apps/web/components/settings/system/database-cleanup.test.tsx` / `single current estimate`
- AC-SYSTEM-PAGE-DATABASE-CLEANUP-006.1 — `apps/web/components/settings/system/cleanup-review.test.tsx` / `confirm one time`
- AC-SYSTEM-PAGE-DATABASE-CLEANUP-006.2 — `apps/web/components/settings/system/cleanup-review.test.tsx` / `recover each stage`

## E2E tests

Run `apps/web/e2e/tests/system/database-cleanup.spec.ts` on chromium and `apps/web/e2e/tests/system/mobile-database-cleanup.spec.ts` on mobile-chrome. Use isolated synthetic tasks. Check the original accounting cohort after the final run and compare estimates with independent storage measurements.

- AC-SYSTEM-PAGE-DATABASE-CLEANUP-005.1 — progressive storage in both projects. Open Data & Logs, retry one failed source and switch between database and backups.
- AC-SYSTEM-PAGE-DATABASE-CLEANUP-005.2 — single current estimate in both projects. Change the period, analyze, reconnect, cancel and retry with matching data.
- AC-SYSTEM-PAGE-DATABASE-CLEANUP-006.1 — confirm one time in both projects. Review selections, choose backup and optional shrink, confirm by keyboard or touch, navigate away and return.
- AC-SYSTEM-PAGE-DATABASE-CLEANUP-006.2 — recover each stage in both projects. Retry the failed phase, reload results and independently edit recurrence.

## Work orders

- [x] [Task 01: Permanent usage preservation](task-01-protect-usage.md)
- [x] [Task 02: Storage and cleanup estimates](task-02-inventory.md)
- [x] [Task 03: One-time cleanup and disk reclamation](task-03-one-time.md)
- [x] [Task 04: Schedule continuity](task-04-schedule.md)
- [x] [Task 05: Storage and analysis workspace](task-05-workspace.md)
- [x] [Task 06: Review, execution and recovery](task-06-review.md)

## Verification results

Completed on 2026-12-18. All six work orders and their scenario checks passed.

- Backend package and integration runs passed with `-trimpath -tags fts5`, including the full SQLite suite, system cleanup, retention compatibility, backendapp and CLI packages. Targeted scenario tests (`TestAccountingParity`, `TestProtectedCandidates`, `TestDistinctEstimate`, `TestIncompletePreview`, `TestApprovalReplay`, `TestShrinkRecovery`, `TestScheduleAdoption`, legacy 409 compatibility and scheduler adoption) passed, together with review-fix regressions for mixed-category page application, scheduled new/migrated rule execution, bounded 200,001-item continuation/application, review capacity status, persistent generation invalidation across restart, manifest integrity tamper rejection, generation persistence failure/corrupt-sidecar fail-closed recovery, incomplete scheduled scans, stale shrink-retry rejection, Stop plus database-invalidation admission fencing with persisted-operation stability and restart recovery, and large-task eligibility budgets; the desktop browser flow also forges a mismatched receipt generation to confirm hidden retry-shrink UI and a 409 conflict without a running run (`TestMixedCategoryPagesApplyBothCategories`, `TestScheduleRunsNewRuleCleanupOnce`, `TestScheduleBackupApprovalRunsCleanupWithoutRecreatingBackup`, `TestMigratedRulesExecuteTheirOwnCleanup`, `TestAnalysisContinuationBeyondLegacyBudgets`, `TestReviewCapacityStatus`, `TestPreviewGenerationAndManifestGuards`, `TestEligibilityBudgetSkipPreventsCompletePreview`, `TestScheduledIncompleteScanBlocksMutation`, `TestCleanupEligibilityBudgetSupportsLargeTasks`, `TestRetryShrinkRejectsStaleReceipt`, `TestStoppedServiceRejectsNewWork`).
- Frontend verification passed: Vitest 86 files / 776 tests, TypeScript typecheck, oxlint on all changed files, i18n checks and generated-copy guards. Review tests cover destination, known/unknown/insufficient space, backup-choice switching and recovery copy with and without backup; draft tests and browser assertions cover hiding stale per-category estimates after a period change and after a consumed run.
- Final browser verification passed in desktop Chromium (36 tests), mobile Chrome (23 tests) and the auth project (2 tests). Captures cover all 56 named surfaces in both light and dark themes at 1440x900 and at 390px and 320px phone widths, plus selected and skipped backup review captures; per-surface simplicity and visual verdicts are recorded in Task 06 Results.
- Doc/spec verification passed: `scripts/list-docs.py validate`, `scripts/lint-spec-files.py --all` and `scripts/validate-public-docs.mjs`.
- The explicit `BenchmarkCleanupInventory` 1 GiB smoke run completed with 17476 checked rows, 39.68s real analysis time (beyond the old 30s budget), 1099489280 database bytes and 13719632 WAL bytes. The required 20 GiB run on a disposable disk completed with complete coverage in 865.3s, 349525 checked rows, 21973434368 database bytes and 67108864 WAL bytes; both benchmark logs exited 0 and require complete coverage. Those benchmark runs were recorded on the prior candidate before the shrink-retry and admission-fencing corrections; the inventory and analysis scan path is unchanged by those corrections.
- Implementation handoff command `python3 scripts/plan.py handoff docs/plans/database-cleanup --phase implement --base origin/main --json` returned `action=complete`; the base and identity are recorded in the workflow handoff.

## Risks

- A task cascade removes billing events or a metadata rewrite destroys the only unimported evidence.
- A common message is credited twice or a partial sample looks complete.
- A retry after disk exhaustion deletes another batch or falsely reports space recovered.
- Two enabled schedules silently become one more aggressive rule.
- A late successful response re-enables review for a different cutoff.
- A backup increases disk usage while the receipt claims overall savings.
