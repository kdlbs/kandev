---
created: 2026-12-24
status: complete
requirements:
  - REQ-PLATFORM-REMOTE-CONTINUITY-005
system_design:
  - ../../specs/platform/system-design/remote-executor-continuity.md
legacy_specs: []
---

# Implementation Plan: PostgreSQL Remote Recovery Generation

## Overview

Make the remote recovery generation reservation work on PostgreSQL, so remote
sessions show their recovery summary there as they do on SQLite. One work order
delivers the correction and its regression test.

Source: [issue 6154](https://github.com/kdlbs/kandev/issues/6154).

## Root cause

`ReserveRemoteRecoveryGeneration` binds a `uint64` to `CAST(? AS TEXT)`.
PostgreSQL infers `text` for that parameter, and pgx has no plan for encoding an
integer as text. The query fails before it runs. SQLite converts the value, so
the existing SQLite test passes.

`Service.initializeRecoverySummaryState` then logs a warning and returns false.
`Service.RecoverySummary` returns nil, which hides the recovery summary for
every remote session on PostgreSQL.

This violates the active criterion AC-PLATFORM-REMOTE-CONTINUITY-005.2. The
system design already requires a database-reserved generation. Neither document
needs a change.

## Reproduction evidence

A temporary repository test ran against a disposable PostgreSQL 16 container.
Before the correction, floor 2000 failed with
`unable to encode 0x7d0 into text format for text (OID 25)`. With the proposed
correction, floors 2000, 1000 and 3000 returned 2000, 2001 and 3000. The
existing SQLite generation test also passed. The trial changes were removed.

## Scope

### In scope

- Bind the floor as decimal text in `ReserveRemoteRecoveryGeneration`.
- Add a PostgreSQL regression test for the reservation.

### Out of scope

- Changes to the generation algorithm, the `kandev_meta` schema or stored data.
- Other `CAST(? AS TEXT)` queries. The three other uses in the backend bind
  strings or null values and are not affected.
- Publication is deferred to the assigned PR step.

## Technical approach

In `apps/backend/internal/task/repository/sqlite/remote_recovery_epoch.go`,
pass `strconv.FormatUint(floor, 10)` instead of `floor`. The SQL stays the same
for both databases, and the stored value stays the same decimal text on SQLite.
This needs no dialect branch or migration.

## Tests

| Criterion | Evidence |
| --- | --- |
| AC-PLATFORM-REMOTE-CONTINUITY-005.2 | New `TestPostgresReserveRemoteRecoveryGeneration` in `apps/backend/internal/task/repository/sqlite/remote_recovery_epoch_postgres_test.go` |
| AC-PLATFORM-REMOTE-CONTINUITY-005.2 | Existing `TestRemoteContinuityGenerationSurvivesClockRollback` in `apps/backend/internal/orchestrator/remote_recovery_notification_test.go` (SQLite) |

No browser test is needed. The UI and summary projection do not change, and
existing remote continuity E2E tests cover them.

## Work orders

- [x] [Task 01: Bind the recovery generation as text](task-01-bind-generation-as-text.md)

## Verification results

All work-order checks passed on PostgreSQL 16 and SQLite. See the
[Task 01 results](task-01-bind-generation-as-text.md#results).

## Risks

- PostgreSQL tests skip without `KANDEV_TEST_POSTGRES_DSN`. A skipped test is
  not proof. The CI Backend Postgres cohorts also run this package.
