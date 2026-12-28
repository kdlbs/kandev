---
created: 2026-12-28
status: implemented
requirements:
  - REQ-PLATFORM-SQLITE-SNAPSHOT-001
  - REQ-PLATFORM-STARTUP-LIFECYCLE-001
system_design:
  - ../../specs/platform/system-design/sqlite-snapshot-copy.md
legacy_specs: []
---

# Implementation Plan: Faster upgrade backups

## Overview

Cut upgrade restarts on large SQLite databases without adding work after readiness.
First make a new backup cheaper to verify. Then reuse a backup less than 24 hours old.
Verification comes first because reuse relies on its published result.

## Scope

### In scope

- Compare an upgrade backup with its source instead of running integrity_check.
- Reuse the last verified upgrade backup for 24 hours.
- Update the operations guide with the new rollback tradeoff.

### Out of scope

- Manual, pre-reset, maintenance, repair and legacy-adoption backups.
- A setting for the window, database size reduction and PostgreSQL.
- Any verification after readiness.

Publication is deferred to the assigned PR step.

## Decisions

- **2026-12-28, Review correction (authority: task owner's Review instruction
  and direct review message):** For AC .001.6 and `reuse-recent`, preserve the
  user-approved 24-hour time-only reuse behavior. The previous PR wording
  implied reuse required an unchanged live database; the corrected wording says
  that a snapshot can be nearly 24 hours old at upgrade and restoring it later
  discards all writes since creation, including post-upgrade work. Repeat reuse
  tests and public changelog/docs validation.
- **2026-12-28, Review correction (authority: task owner's Review instruction
  and CodeRabbit comment 5074581631):** For AC .001.6 and
  `reuse-ineligible`, `reuse-shared-directory`, and `reuse-after-reset`, bind
  receipts, automatic filenames and rotation to the configured SQLite database
  path, and clear the receipt before Factory Reset drops user tables. The prior
  design did not account for a shared backup directory or reset retaining a
  stale receipt. Repeat persistence, maintenance and system/database tests.

## Technical approach

Task 01 adds `persistence/snapshot_compare.go` with the checkpoint, the block
comparison and its two exemptions. `createPreMigrationBackup` in `provider.go` calls
it. `db.Pool` owns the raw source handle and closes it after both connection pools,
including the direct close path used by Restore.

Task 02 adds `persistence/backup_reuse.go` with a database-identified receipt and
eligibility check. `provideSQLite` consults it after `shouldBackup`. It reuses
`writeKey` and `readKey`, then checks published backups with
`inspectSQLiteBackupCandidateLightweight`, which uses an immutable read-only
connection and leaves the backups directory unchanged. Automatic backup names and
rotation are scoped to one database, Factory Reset clears the receipt before table
drops, and maintenance retention matches its own prefix. No table, setting or
dependency is added.

## Tests

| Criterion | Evidence in `apps/backend/internal/persistence` |
| --- | --- |
| .001.5 | `snapshot_compare_test.go`: `TestCompareSQLiteCopy`, `TestPreMigrationBackupComparison` |
| .001.6 | `backup_reuse_test.go`: recent reuse, retry, ineligible receipts and shared-directory rotation; `reset_test.go`: reset removes the receipt before dropping user tables |
| .001.3, .001.4, STARTUP-LIFECYCLE-001.7 | Existing `upgrade_test.go`, `snapshot_copy_test.go` and `snapshot_version_test.go` |

Provider tests with real temporary databases are the end-to-end evidence. There is no
rendered UI change.

## Work orders

- [x] [Task 01: Verify upgrade backups by comparison](task-01-compare-backup.md)
- [x] [Task 02: Reuse a recent upgrade backup](task-02-reuse-backup.md)

## Verification results

Implementation checks passed on the integrated candidate:

- `go test -trimpath -tags fts5 ./internal/persistence -count=1`
- `go test -trimpath -tags fts5 -race ./internal/persistence/storeconformance -count=1`
- `go run ./cmd/sqlguard ./internal`
- Changed-file Go lint and format checks.
- Public documentation tests and validation, specification catalog validation,
  and specification lint.

Scenario receipts and private evidence are in the two work orders.

## Risks

- Closing the raw source handle before both pool connections close drops SQLite's POSIX locks; every pool close path must run its hook.
- A missed lock-byte exemption would fail upgrades only for databases over 1 GiB.
- The estimate of about six minutes for a 36 GB database is unmeasured. Record the
  actual durations from the first real upgrade.
- The first upgrade to this version still makes a backup because no receipt exists.
