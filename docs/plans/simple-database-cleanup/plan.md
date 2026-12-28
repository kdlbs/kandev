---
created: 2026-12-28
status: implemented
requirements:
  - REQ-SYSTEM-PAGE-DATABASE-CLEANUP-003
  - REQ-SYSTEM-PAGE-DATABASE-CLEANUP-005
  - REQ-SYSTEM-PAGE-DATABASE-CLEANUP-006
system_design:
  - ../../specs/system-page/system-design/database-cleanup.md
legacy_specs: []
---

# Implementation Plan: Working backups and a simpler database cleanup

## Overview

Make the cleanup backup succeed on large repositories, then reduce the page and dialogs to one decision at a time. The orders are independent. Do the backup first because cleanup is unusable without it.

This follows [the previous cleanup package](../cleanup-experience/plan.md), which fixed the missing history folder but left the per-turn pack limit in place.

## Root cause

A cleanup run on 2026-12-28 spent 18 minutes copying and checking a 34 GB database, then failed with `historical content is unavailable: backup pack exceeds its bound`. Nothing was removed.

- `publishBackupSource` writes one pack per turn holding the full tree of both endpoints. `archivePack` caps it at 32 MiB. The kandev repository needs 98 to 109 MiB per turn, so the first turn fails.
- Raising the cap does not fix it. The database retains 1,610 turns in 8 repositories. At about 100 MiB and 10 s each, packing would take hours and more than 100 GB. One pack for all 921 turns of the largest repository measured 204 MiB and 49 s.
- One retained turn points to two commits that no longer exist, so it would be the next failure.
- A failed run leaves `-shm` and `-wal` files in the backups folder, and the space estimate ignores content held in the original repositories.

## Scope

### In scope

- One shared pack per repository, manifest version 3, version 2 compatibility, missing-content reporting, early checks, complete rollback and an accurate capacity check.
- Default page, options, analysis states, outcome line, review dialog, Details and schedule editor on desktop and phone, in every locale.

### Out of scope

- Which data cleanup removes, retention defaults, and exact-identity cleanup of delivery records.
- Lower shrink space needs, automatic snapshot retention and deleting existing leftover side files.
- Publication is deferred to the assigned PR step.

## Technical approach

Backend: replace the per-row loop in `history_compaction.go` with repository groups. Add a streaming pack writer and batch checks to `git_history.go`. Keep Import limits for executor uploads. Stage the sidecar with the snapshot in `retention_preparation.go`. See [Shared repository packs](../../specs/system-page/system-design/database-cleanup.md#shared-repository-packs).

Web: recompose the existing components over the current controller, types and polling. One pure outcome function replaces the backup, cleanup, shrink and measurement paragraphs. No new endpoint. The only added status field is the unavailable-turn count. See [Simple by default](../../specs/system-page/system-design/database-cleanup.md#simple-by-default).

## ASCII UI preview

Today the page opens with a nine-line failure receipt, four storage tiles that repeat one timestamp, a backup-policy paragraph and every category.

```text
UI-01  Data & Logs > Database, desktop, default state
Database 33.9 GB    Backups 67.8 GB                              [Details]
------------------------------------------------------------------------
Free up space
Remove old tool output and diffs from finished tasks. Conversations,
attachments and costs are always kept.
Older than [30 days v]                                 [Check what to remove]
> Options
------------------------------------------------------------------------
Automatic cleanup   Off                                              [Edit]

Same action slot, other states
Checking...  24,000 items                                          [Cancel]
5.3 GB can be removed                              [Change]  [Clean up...]
Nothing to remove. Try a shorter period.

Options open (label when changed: "Options: any inactive task, 5 types")
Tasks  [Finished or archived v]          Custom ages
[x] Tool output   [x] Old diffs   [x] Finished cleanup jobs
[ ] Old plan versions   [ ] Duplicate snapshots   [ ] Orphaned data

Outcome line, above storage
(!) Backup failed, so nothing was removed.             [Try again]  Details
(ok) Removed 5.3 GB. Database is now 28.6 GB.                       Details
(!) Removed 5.3 GB, but the file could not shrink.  [Retry shrink]  Details
( ) Backing up...  Step 1 of 3                                     [Cancel]
```

```text
UI-02  Clean up dialog, desktop
Remove 5.3 GB of old data?                                             [x]
Tool output                                                       5.3 GB
Old diffs                                                          42 MB
Conversations, attachments and costs are kept.

[x] Back up first                         Needs 34 GB, 64 GB free
[ ] Shrink the database file after        Needs 68 GB, 30 GB left
    (!) Not enough space after the backup. You can shrink later.
> Show details   (dates, item counts, backup folder, how restore works)
------------------------------------------------------------------------
                                          [Cancel]  [Remove 5.3 GB]

UI-03  Phone, page and bottom drawer
Database 33.9 GB                    Remove 5.3 GB of old data?     [x]
Backups  67.8 GB      [Details]     Tool output             5.3 GB
----------------------------        Old diffs                42 MB
Free up space                       Conversations, attachments and
Remove old tool output and...       costs are kept.
Older than [30 days       v]        [x] Back up first
[  Check what to remove    ]            Needs 34 GB, 64 GB free
> Options                           [ ] Shrink the file after
----------------------------            Needs 68 GB, 30 GB left
Automatic cleanup  Off  Edit        > Show details
                                    ----------------------------
                                    [ Cancel ]  [ Remove 5.3 GB ]
```

Order, grouping, one primary action per state and what is hidden by default are required. Figures and exact wording are examples. Use existing tokens, dividers instead of nested boxes and tabular digits. Phones use the existing bottom drawer with one scrolling body, a pinned safe-area footer and 44px targets. Covers AC-SYSTEM-PAGE-DATABASE-CLEANUP-005.3, AC-SYSTEM-PAGE-DATABASE-CLEANUP-005.4, AC-SYSTEM-PAGE-DATABASE-CLEANUP-006.1 and AC-SYSTEM-PAGE-DATABASE-CLEANUP-006.3.

## Tests

- AC-SYSTEM-PAGE-DATABASE-CLEANUP-003.3 and AC-SYSTEM-PAGE-DATABASE-CLEANUP-003.4: `history_backup_pack_test.go` and `history_compaction_test.go` in `internal/task/changes`, `retention_sources_test.go` in `internal/system/backups`, and `runner_test.go` in `internal/system/cleanup`.
- AC-SYSTEM-PAGE-DATABASE-CLEANUP-005.3, AC-SYSTEM-PAGE-DATABASE-CLEANUP-005.4, AC-SYSTEM-PAGE-DATABASE-CLEANUP-006.1 and AC-SYSTEM-PAGE-DATABASE-CLEANUP-006.3: `cleanup-outcome.test.ts`, `database-cleanup.test.tsx`, `database-cleanup-results.test.tsx`, `cleanup-review.test.tsx` and `cleanup-review-capacity.test.tsx`.

## E2E tests

`database-cleanup.spec.ts` and `tool-payload-retention.spec.ts` on chromium, and their `mobile-` counterparts on mobile-chrome, cover the default page, options, analysis, review, failure, partial result and shrink retry.

## Work orders

- [x] [Task 01: Back up each repository once](task-01-shared-packs.md)
- [x] [Task 02: Simplify the cleanup page and dialogs](task-02-simple-ui.md)

## Verification results

Both work orders are done. See the Results section of each for commands and timing. Publication has not started.

## Risks

- Restoring version 3 on an older build fails with the unsupported-version error. Release notes should say so.
- A wrong missing-object check could hide a real failure. Only an explicit `missing` answer from a readable repository counts.
- Shrink needs about twice the database size. On a nearly full disk, cleanup can succeed while shrink stays unavailable. The dialog says so before the run.
