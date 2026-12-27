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

In git_history.go prepare the root inside archivePack before opening the temporary file. Extend the existing common-source restore fixture. In database-cleanup.tsx use AdminSections to prioritize active work and keep older receipts secondary. Reuse CleanupDialogShell, the existing draft and operation IDs, and one error renderer per visible failure in cleanup-run-panel.tsx. Keep backup enabled and shrink optional. See the [design](../../specs/system-page/system-design/database-cleanup.md) and [requirements](../../specs/system-page/requirements/database-cleanup.md).

## ASCII UI preview

UI-01: Data & Logs / Database, desktop. Today the nested failure and repeated error precede a second full form. Replace that stack with one current section. AC-SYSTEM-PAGE-DATABASE-CLEANUP-005.3 and AC-SYSTEM-PAGE-DATABASE-CLEANUP-006.3.

```text
Storage                   Updated recently    Details   Manage backups
Database       Reusable       Backups       Recovery     Size warning
----------------------------------------------------------------------
Clean up old details                                Last result >
[30 days v]   [Finished or archived tasks v]
[x] Tool results and terminal output              42 items      180 MB
[x] Historical diffs                               8 items       34 MB
[x] Completed cleanup job details                  0 items        0 MB
214 MB eligible    Disk savings depend on shrink.     [Review cleanup]
----------------------------------------------------------------------
Automatic cleanup   Off                                         Edit >

Same action area, other states
Choose categories                                             [Analyze]
Checking tool results...  24 checked                           [Cancel]
Nothing eligible                                       [Change period]
Analysis incomplete. Review unavailable.                 [Analyze again]
```

UI-02: Desktop review and subsequent inline states. AC-SYSTEM-PAGE-DATABASE-CLEANUP-006.3.

```text
Review cleanup                                            [x]
Finished or archived tasks / older than 30 days
Permanently remove 214 MB of details             50 items
Tool results ... 180 MB       Historical diffs ... 34 MB
Conversations and usage history stay.
[x] Create backup first      Required / available space
    Restoring replaces the whole database.
[ ] Shrink database          Temporary space / write impact
-------------------------------------------------------------
                                [Cancel] [Clean up once]

Backing up...  >  Verify  >  Clean up              [Cancel]
Backup failed. Nothing was removed.          [Analyze again]
  > Details    Database unchanged / Disk use up 32 KB
Cleanup complete. 50 items removed.               [Details]
Shrink failed after cleanup. 50 removed.     [Retry shrink]
```

UI-03: Phone page and review drawer. Same criteria and transitions as UI-01 and UI-02.

```text
Storage              Details
Database        Reusable
Backups         Recovery
Manage backups   Size warning
Clean up old details
[Period                   v]
[Task scope               v]
[x] Tool results
    42 items          180 MB
[x] Historical diffs
     8 items           34 MB
214 MB eligible
[      Review cleanup      ]
Automatic cleanup    Off   >

Review cleanup           [x]
----------------------------
Scope / cutoff
Losses and what stays
[x] Create backup first
    Space and restore impact
[ ] Shrink database
    Space and write impact
----------------------------
[Cancel]    [Clean up once]
```

Grouping, action priority and state transitions are required. Figures and copy are examples. Use existing spacing and typography tokens, dividers instead of nested outlines and tabular digits. On phones wrap category amounts below labels. Pin dialog heading and safe-area footer around a scrolling body. Custom ages, details and schedule use the same frame with their own actions. Test UI-01 through UI-03 in the two system browser specs below.

## Tests

- AC-SYSTEM-PAGE-DATABASE-CLEANUP-003.3 uses history_compaction_test.go common-source restore and blocked-root cases plus review_fixes_test.go TestCleanupBackupPreparationFailure.
- AC-SYSTEM-PAGE-DATABASE-CLEANUP-005.3 uses database-cleanup.test.tsx “shows only the current estimate”.
- AC-SYSTEM-PAGE-DATABASE-CLEANUP-006.3 uses cleanup-review.test.tsx “keeps consent explicit”, cleanup-review-capacity.test.tsx capacity checks and database-cleanup.test.tsx “reports failed backup once”.

## E2E tests

Run database-cleanup.spec.ts on chromium and mobile-database-cleanup.spec.ts on mobile-chrome for 005.3 analysis and incomplete coverage, 006.3 confirmation, failure, partial recovery and dialogs. Use isolated data only. First-use Git packing is independently proven in Go.

## Work orders

- [x] [Prepare history storage before backup](task-01-history-backup.md)
- [x] [Redesign the cleanup journey](task-02-cleanup-flow.md)

## Verification results

Implementation verification passed. The history-backup regression passed, all 26 focused web tests passed, the web typecheck and localization checks passed, and the final Chromium and mobile cleanup E2E suites passed 6 and 4 tests. The E2E runner built the backend and pseudo-locale production web bundle. Targeted oxlint, source formatting, and `git diff --check` passed. UI review passed for desktop and phone simplicity and visual quality; backup-failure captures include light, dark, pseudo-locale and 125% zoom states. Detailed scenario proofs and artifact hashes are in [Task 02 results](task-02-cleanup-flow.md#results).

## Risks

A fixture using an existing temporary directory masks first use. A failed export must never authorize deletion. A late receipt could obscure fresh analysis or imply zero deletions after partial success. Test out-of-order responses and committed counts.
