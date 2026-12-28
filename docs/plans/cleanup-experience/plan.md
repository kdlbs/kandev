---
created: 2026-12-27
status: implemented
requirements:
  - REQ-SYSTEM-PAGE-DATABASE-CLEANUP-003
  - REQ-SYSTEM-PAGE-DATABASE-CLEANUP-005
  - REQ-SYSTEM-PAGE-DATABASE-CLEANUP-006
system_design:
  - ../../specs/system-page/system-design/database-cleanup.md
legacy_specs: []
---

# Implementation Plan: Database cleanup experience

## Overview

Repair backup preparation first, then simplify the administrator journey. Both can start independently because the status contract stays stable.

## Scope

Ensure the private history root exists on export. Exercise common Git backup, verification and restoration with a missing root and an unusable root. Recompose storage, selection, estimates, custom ages, review, progress, result, schedule and details. Preserve consent, permissions and recovery, localize every state and refresh affected public cleanup instructions.

Exclude policy changes, automatic retries, live data operations and broader settings navigation changes. Publication is deferred to the assigned PR step.

## Technical approach

In git_history.go prepare the root inside archivePack before opening the temporary file. Extend the existing common-source restore fixture. In database-cleanup.tsx put active work and the latest terminal result ahead of storage and analysis; when no run is active or terminal, storage starts the page. Move the view to the run region after acceptance, on run-state changes, and when restoring a saved run. Collapse the latest result only while new work runs. A newer estimate must retain its Review action without exposing retries for an older run. Reuse CleanupDialogShell, the existing draft and operation IDs, and one error renderer per visible failure in cleanup-run-panel.tsx. Keep backup enabled and shrink optional. See the [design](../../specs/system-page/system-design/database-cleanup.md) and [requirements](../../specs/system-page/requirements/database-cleanup.md).

## ASCII UI preview

UI-01: Data & Logs / Database, desktop. Today the nested failure and repeated error precede a second full form. Replace that stack with one current section. AC-SYSTEM-PAGE-DATABASE-CLEANUP-005.3 and AC-SYSTEM-PAGE-DATABASE-CLEANUP-006.3.

```text
Last result (open after a terminal run; collapsed only during new work)
Backup failed. Nothing was removed.                         [Analyze again]
------------------------------------------------------------------------
Storage and cleanup               Updated recently    Details   Manage backups
Database        Reusable     Backups      Recovery      Size warning
------------------------------------------------------------------------
Clean up old details
[30 days v]       [Finished or archived tasks v]
[x] Tool results and terminal output              42 items      180 MB
[x] Historical diffs                               8 items       34 MB
[x] Completed cleanup job details                  0 items        0 MB
214 MB eligible    Disk savings depend on shrink.       [Review cleanup]
------------------------------------------------------------------------
Automatic cleanup   Off                                         Edit >

Same action area, other states
Choose categories                                             [Analyze]
Checking tool results...  24 checked                           [Cancel]
Nothing eligible                                       [Change period]
Analysis incomplete. Review unavailable.                 [Analyze again]
```

UI-02: Desktop review and subsequent inline states. AC-SYSTEM-PAGE-DATABASE-CLEANUP-006.3.

```text
Review one-time cleanup                                     [x]
214 MB removable content                              50 items
Scope    Finished or archived tasks
Permanent losses
Tool results ... 180 MB       Historical diffs ... 34 MB
Always kept: conversations, attachments and usage history
[x] Create and verify a backup first
    Destination, backup space and full-restore consequences
[ ] Shrink database after cleanup
    Shrink space and temporary write impact
--------------------------------------------------------------
                              [Cancel] [Run cleanup once]

Backing up...  >  Verify  >  Clean up              [Cancel]
Backup failed. Nothing was removed.          [Analyze again]
  > Details    Database unchanged / Disk use up 32 KB
Cleanup complete. 50 items removed.               [Details]
Shrink failed after cleanup. 50 removed.     [Retry shrink]
```

UI-03: Phone page and review drawer. Same criteria and transitions as UI-01 and UI-02.

```text
------------------------------------------------------------------------
Last result (open after terminal run; collapsed only during new work)
Backup failed. Nothing was removed.                [Analyze again]
------------------------------------------------------------------------
Storage         Updated recently                  Details
Database        Reusable        Backups        Recovery
Manage backups   Size warning
------------------------------------------------------------------------
Clean up old details
[Period                   v]
[Task scope               v]
[x] Tool results and terminal output
    42 items          180 MB
[x] Historical diffs
     8 items           34 MB
214 MB eligible
[      Review cleanup      ]
Automatic cleanup    Off   >

Review one-time cleanup      [x]
25.8 KB removable content · 1 item
Scope and effective cutoffs
Permanent losses and what stays
[x] Create and verify backup first
    Destination, needed and available space
    Restore impact
[ ] Shrink database after cleanup
    Needed and available space
------------------------------
[Cancel]    [Run cleanup once]
```

Grouping, action priority and state transitions are required. Figures and copy are examples. Use existing spacing and typography tokens, dividers instead of nested outlines and tabular digits. Use compact timestamps, align category counts and amounts, and wrap category amounts below labels on phones. Lead review with impact, then scope, losses and protected data; show capacity with each backup or shrink choice. Pin dialog headings and safe-area action footers around a scrolling body. Custom ages, details and schedule use the same frame with their own actions. Show one current action and one error in the currently open surface. Test UI-01 through UI-03 in the two system browser specs below.

## Tests

- AC-SYSTEM-PAGE-DATABASE-CLEANUP-003.3 uses history_compaction_test.go common-source restore and blocked-root cases plus review_fixes_test.go TestCleanupBackupPreparationFailure.
- AC-SYSTEM-PAGE-DATABASE-CLEANUP-005.3 uses database-cleanup.test.tsx for estimate freshness and database-cleanup-results.test.tsx for a fresh Review action after an older run.
- AC-SYSTEM-PAGE-DATABASE-CLEANUP-006.3 uses cleanup-review.test.tsx “keeps consent explicit”, cleanup-review-capacity.test.tsx capacity checks and database-cleanup-results.test.tsx for visible terminal outcomes and one error.

## E2E tests

Run database-cleanup.spec.ts on chromium and mobile-database-cleanup.spec.ts on mobile-chrome for 005.3 analysis and incomplete coverage, 006.3 confirmation, failure, partial recovery and dialogs. Use isolated data only. First-use Git packing is independently proven in Go.

## Work orders

- [x] [Prepare history storage before backup](task-01-history-backup.md)
- [x] [Redesign the cleanup journey](task-02-cleanup-flow.md)

## Verification results

Implementation and Review fix verification passed. The history-backup regression passed, all 29 focused web tests passed in 4 files, and the web typecheck and localization checks passed. The final Delivery E2E recheck passed desktop cleanup and payload retention 10/10 and combined phone cleanup and payload retention 8/8, including the analysis-only reload and reanalysis case. The E2E runner built the backend and pseudo-locale production web bundle before the test-only delivery correction. Targeted oxlint, source formatting, and `git diff --check` passed. UI review passed for desktop and phone simplicity and visual quality. Fresh offset-29 captures include the open review, current result without disclosure clicks, secondary dialogs, and backup-failure light, dark, pseudo-locale and 125% zoom states. Detailed scenario proofs and artifact hashes are in [Task 02 results](task-02-cleanup-flow.md#results).

The final Delivery recheck passed desktop cleanup and payload retention 10/10 and phone cleanup and payload retention 8/8 at `E2E_PORT_OFFSET=22`. Native usage-history first followed by analysis-only reanalysis passed 2/2 at offset 21, and the focused phone regression passed 1/1 at offset 22. The phone test resets cleanup fixture state and preview manifests in its worker-owned database, restarts that backend, and verifies there is no run before the first analysis. It reloads the analysis-only draft, changes a category, exposes normal Analyze, and completes another analysis with zero cleanup-run POSTs. Production UI did not change, so the existing desktop and phone captures and visual reviews remain valid. Logs and hashes are recorded in the latest Task 02 scenario results.

## Risks

A fixture using an existing temporary directory masks first use. A failed export must never authorize deletion. A late receipt could obscure fresh analysis or imply zero deletions after partial success. Test out-of-order responses and committed counts.
