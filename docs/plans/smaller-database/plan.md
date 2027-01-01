---
created: 2026-12-30
status: draft
requirements:
  - REQ-SYSTEM-PAGE-DATABASE-CLEANUP-001
  - REQ-SYSTEM-PAGE-DATABASE-CLEANUP-004
  - REQ-SYSTEM-PAGE-DATABASE-CLEANUP-005
  - REQ-TASKS-RETAINED-DETAIL-STORAGE-001
  - REQ-TASKS-RETAINED-DETAIL-STORAGE-002
system_design:
  - ../../specs/system-page/system-design/database-cleanup.md
  - ../../specs/tasks/system-design/retained-detail-storage.md
legacy_specs: []
---

# Implementation Plan: Smaller database and simpler cleanup page

## Overview

One PR improves the cleanup page and reduces a cleaned database from 13.0 GiB to
about 10.5 GiB. The page and the removal rule are independent. Indexes come before
compression, because both change the message schema. The rehearsal comes last.

## Measurements

A read-only copy of a cleaned database and a backup of the same database gave
these figures on 2026-12-30. The file had about 1% free space.

| Change | Current size | Expected saving |
| --- | ---: | ---: |
| Message indexes | 3.0 GiB | 0.8 GiB |
| Command output above 4 KiB | 1.4 GiB | 1.0 GiB |
| Saved archive diffs | 0.8 GiB | 0.6 GiB |
| GitHub results in tasks archived for 30 days | 0.5 GiB | 0.5 GiB |

The total is about 2.9 GiB. The rehearsal measured 2.6 GiB. Some output becomes eligible only after its task has been quiet
for seven days. The file shrinks after one Vacuum.

## Scope

### In scope

- The page changes in UI-01 to UI-03.
- Removal of old read-only GitHub results in reviewed cleanups.
- Fewer and smaller message indexes.
- Background compression of diffs and command output in quiet tasks.

### Out of scope

- Compression of all tool metadata. SQL recovery and permission queries read it.
- Compression of cleanup-job records. It saves 0.2 GiB and touches deletion recovery.
- Automatic Vacuum, backup deletion and changes to the live database.
- Publication is deferred to the assigned PR step.

## Technical approach

**Page.** `cleanup-run-panel.tsx`, `cleanup-schedule.tsx` and the workspace hook
change over the existing status API. The dismissal reuses the storage key scheme of
`use-database-size-warning.ts`.

**Removal.** `ReduceToolPayload` gets a versioned rule set. Schedules and estimates
record it, so no earlier approval becomes wider.

**Indexes.** The task and analytics repositories create replacements with new names,
then drop the old indexes.

**Compression.** `internal/task/detailpacking` follows the `deliveryretention` worker.
Command output uses the existing payload store. Diffs use a new column on their row.
This is simpler than a new codec for message metadata, and live writes do not change.

## ASCII UI preview

```text
UI-01  Database tab, desktop, finished run and paused old rules
[ok] Removed 5.4 GB. ...                                      [x]
 > Details
-----------------------------------------------------------------
Database 13.1 GB   Backups 53.9 GB                      (i) Details
...
Automatic cleanup  (Off)                            [Edit schedule]
One-time cleanup does not change this schedule.
2 old schedules are paused.  Review

UI-02  Schedule row, desktop, one active old rule
Automatic cleanup  (Off)                            [Edit schedule]
History compaction                            Next check: 31 Dec, 09:00
  Tool results (3 months), Historical diffs (3 months)
1 old schedule is paused.  Review

UI-03  Phone
[ok] Removed 5.4 GB. ...    [x]
 > Details
-------------------------------
Automatic cleanup  (Off)
One-time cleanup does not
change this schedule.
[Edit schedule]
2 old schedules are paused.
Review
```

The badge, the single line for paused rules and the dismiss control are required.
Spacing and icons are illustrative. The phone keeps one column, and the page
owns scrolling. The dismiss and Review targets are at least 44 px on touch.
UI-01 and UI-03 map to AC-SYSTEM-PAGE-DATABASE-CLEANUP-005.5 and 004.2. UI-02 maps to 004.2.

## Tests

| Criteria | Evidence |
| --- | --- |
| AC-SYSTEM-PAGE-DATABASE-CLEANUP-001.3, 001.4 | Task 02 reducer, runner and schedule tests |
| AC-SYSTEM-PAGE-DATABASE-CLEANUP-004.2, 005.5, 005.6 | Task 01 component and Playwright tests |
| AC-TASKS-RETAINED-DETAIL-STORAGE-001.1 to 001.4 | Task 04 and 05 worker and reader tests |
| AC-TASKS-RETAINED-DETAIL-STORAGE-001.5 | Task 05 removal tests |
| AC-TASKS-RETAINED-DETAIL-STORAGE-001.6 | Task 06 previous-release test |
| AC-TASKS-RETAINED-DETAIL-STORAGE-002.1, 002.2 | Task 03 plan and replay tests |

## E2E tests

`database-cleanup.spec.ts` (chromium) and `mobile-database-cleanup.spec.ts`
(mobile-chrome) cover dismissal, reload, old schedules and the options message.

## Work orders

- [x] [Task 01: Simplify the cleanup page](task-01-page.md)
- [x] [Task 02: Remove old GitHub tool results](task-02-github-results.md)
- [x] [Task 03: Reduce message indexes](task-03-indexes.md)
- [x] [Task 04: Compress saved diffs of quiet tasks](task-04-diffs.md)
- [x] [Task 05: Compress command output of quiet tasks](task-05-command-output.md)
- [x] [Task 06: Rehearse on a database copy](task-06-rehearsal.md)

## Verification results

Pending.

## Risks

- GitHub result removal is permanent.
- The first start builds four indexes on the whole message table.
- A downgrade shows compressed diffs without hunks until the next upgrade.
- A diff or output reader that bypasses the decoder would show less content.
