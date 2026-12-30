---
created: 2026-12-30
status: done
requirements:
  - REQ-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001
  - REQ-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-002
system_design:
  - ../../specs/system-page/system-design/database-maintenance-progress.md
legacy_specs: []
---

# Implementation Plan: Database maintenance progress

## Overview

Show users that long database maintenance is expected, how far it is, and when it
ends. Delivery cleanup is the first operation. Later operations reuse the same
registry, endpoint, notice, and section. The backend reports progress first,
because the web reads it. The shrink suggestion comes last, because it extends
both.

## Scope

### In scope

- An in-memory progress registry, one read endpoint, and delivery cleanup as its
  first operation.
- A closable application notice with a link to the database section.
- A suggestion to shrink the file when cleanup leaves much unused space.
- A progress section in Data & Logs for admins and members.
- Localized copy, public documentation, and desktop and phone tests.

### Out of scope

- Progress from other operations, such as vacuum, backups, or database cleanup.
- Slowing, pausing, or stopping the cleanup.
- Shrinking the file automatically.
- Changes to removal rules, pass budgets, schema, or configuration.
- WebSocket events, boot payload fields, and saved progress across restarts.
- Publication is deferred to the assigned PR step.

## Technical approach

**Task 01.** `internal/system/maintenance` gets the registry with all state,
percentage, and time rules. `deliveryretention.Worker` reports to it and gets an
optional `Options.Backlog`. The sqlite repository implements the count with the
existing due rule on both engines. `system.go` adds the read route, and `main.go`
connects the worker.

**Task 02.** One query hook feeds one notice for each active operation in
`AppNoticeRegion` and a new section in `DatabaseCleanupView`. A map from operation
kind to copy is the only operation-specific web code. `AppNoticeBar` and
`Progress` are reused.

**Task 03.** The endpoint reports unused file space after a long run of any
operation. The notice and the section offer a shrink that uses the existing vacuum job and space check.

Polling in-memory values is simpler than an event, a store slice, and boot
hydration. A backlog count per pass costs about 6 ms on a 6.7 GB database, so no
saved total is necessary.

## ASCII UI preview

`UI-01: Progress notice`. Every page, above route content.

The user chose this variation, with a progress bar and neutral style. Desktop,
one row of at most 40px (drawn on two lines here):

```text
+--------------------------------------------------------------------------------+
| (db) Cleaning up the database  Kandev may use more CPU until this finishes.    |
|                  [=====>       ] 42%, about 4 min left   [View progress]  [x]  |
+--------------------------------------------------------------------------------+
```

Phone:

```text
+--------------------------------------+
| (db) Cleaning up the database    [x] |
|      Kandev may use more CPU until   |
|      this finishes.                  |
|      [====>     ] 42%, about 4 min   |
|      [View progress]                 |
+--------------------------------------+
```

States: with no measurement, the bar, percentage, and time are absent. When paused, the
body is "Cleanup is paused. Kandev will retry automatically." With a more
important notice or a second operation, the others are behind the existing
"+N more" control. An operation without its own copy has the title "Database
maintenance".

`UI-02: Database section`. Settings > System > Data & Logs > Database, after the
storage summary, with one block for each operation. Phone uses the same order, and
the counts wrap.

```text
| Old delivery records                                     |
| Kandev removes these automatically. No action is needed. |
|                                                          |
| Running since 12:46                 42%, about 4 min left|
| [===================>                                  ] |
| 561,612 processed                   775,000 remaining    |
```

Other states replace the last three rows with one line: "Up to date",
"Checking", "Paused. Kandev will retry automatically." or "Status unavailable".

`UI-03: Shrink suggestion`. Administrators only, after a long run. The notice uses
the UI-01 layout. The section replaces the progress rows of UI-02.

```text
| (db) Database cleanup finished  5.1 GB of the file is now unused.               |
|                                                        [Shrink database]  [x]   |

| Old delivery records                                     |
| Kandev removes these automatically. No action is needed. |
|                                                          |
| Cleanup finished                                         |
| 5.1 GB of the database file is unused.                   |
| Kandev reuses this space. Shrink the file to give it     |
| back to your disk.                      [Shrink database]|

  Shrink the database?
  Kandev cannot save changes until this finishes, and you
  cannot cancel it. Run it when no agents are working.
                                 [Cancel] [Shrink database]
```

Required: control order, close control last on desktop and in the title row on phone, actions inside the notice, and text
beside the bar. Icons, spacing, and the numbers are illustrative. The previews
cover AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001.1 to 001.5, 001.7,
001.8, and 002.1 to 002.4.

## Tests

| Criteria | Evidence |
| --- | --- |
| 001.1, 001.5, 001.8 | `maintenance/progress_test.go` / `TestProgressStates` |
| 001.2 | `maintenance/progress_test.go` / `TestProgressEstimate` |
| 001.1, 001.5, 001.6 | `worker_progress_test.go` / `TestDeliveryRetentionReportsProgress` |
| 001.2, 001.6 | `agent_delivery_retention_backlog_test.go` / `TestCountExpiredAgentDeliveryPositions` on both engines |
| 001.6 | `system_routes_test.go` / `TestMaintenanceProgressRoute` |
| 001.4, 001.8 | `use-maintenance-progress.test.ts` |
| 001.1, 001.2, 001.7, 001.8 | `app-notice-region.test.tsx` |
| 002.1 | `system_routes_test.go` / `TestMaintenanceShrinkSuggestion` |
| 002.1, 002.3, 002.4 | `database-shrink.test.tsx` |

## E2E tests

`e2e/tests/system/database-maintenance-progress.spec.ts` (`chromium`) and
`mobile-database-maintenance-progress.spec.ts` (`mobile-chrome`) cover 001.1 to 001.5
and 001.7, and in task 03 also 002.1 to 002.4. They replace the endpoint response, because a real 30-second run
needs hundreds of thousands of rows. Task 01 proves the real response.

## Work orders

- [x] [Task 01: Report maintenance progress](task-01-progress-status.md)
- [x] [Task 02: Show maintenance progress](task-02-progress-ui.md)
- [x] [Task 03: Suggest shrinking after maintenance](task-03-shrink-suggestion.md)

## Verification results

Focused Go tests with the race detector, web unit tests, typecheck, Oxlint,
translation checks, and desktop and phone E2E tests pass. A real cleanup, restart,
and shrink in a disposable instance also passed. PostgreSQL cases were skipped,
because no test database is configured. Publication is deferred to the PR step.

## Risks

- A registry shaped by one operation can miss a need of the next one. A second
  test operation checks that nothing in it depends on delivery cleanup.
- The time left is an estimate. Load from agents changes the cleanup speed.
- The percentage restarts after a Kandev restart, because the backlog is
  measured again.
- A shrink blocks writes. On a large database, running agents can see save errors,
  so the confirmation must say this before the action.
- The database card already has a user-started cleanup. The copy must keep the
  two apart.
