---
id: "01-shared-policy-and-cleanup-snapshots"
title: "Shared policy and cleanup-snapshot target"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-SYSTEM-PAGE-ARCHIVED-DATA-RETENTION-001
  - REQ-SYSTEM-PAGE-ARCHIVED-DATA-RETENTION-002
acceptance_criteria:
  - AC-SYSTEM-PAGE-ARCHIVED-DATA-RETENTION-001.1
  - AC-SYSTEM-PAGE-ARCHIVED-DATA-RETENTION-001.2
  - AC-SYSTEM-PAGE-ARCHIVED-DATA-RETENTION-001.3
  - AC-SYSTEM-PAGE-ARCHIVED-DATA-RETENTION-001.4
  - AC-SYSTEM-PAGE-ARCHIVED-DATA-RETENTION-001.5
  - AC-SYSTEM-PAGE-ARCHIVED-DATA-RETENTION-001.6
  - AC-SYSTEM-PAGE-ARCHIVED-DATA-RETENTION-001.7
  - AC-SYSTEM-PAGE-ARCHIVED-DATA-RETENTION-001.8
  - AC-SYSTEM-PAGE-ARCHIVED-DATA-RETENTION-001.9
  - AC-SYSTEM-PAGE-ARCHIVED-DATA-RETENTION-002.1
  - AC-SYSTEM-PAGE-ARCHIVED-DATA-RETENTION-002.2
  - AC-SYSTEM-PAGE-ARCHIVED-DATA-RETENTION-002.3
  - AC-SYSTEM-PAGE-ARCHIVED-DATA-RETENTION-002.4
  - AC-SYSTEM-PAGE-ARCHIVED-DATA-RETENTION-002.5
system_design:
  - ../../specs/system-page/system-design/archived-data-retention.md
---

# Task 01: Shared policy and cleanup-snapshot target

## Summary

Add the archived data retention service with per-target switches and windows,
the backup-or-skip preparation shared with tool payload retention, and the first
target: succeeded cleanup-job snapshots reduced to their archive source evidence.

## In scope

- `internal/system/dataretention`: shared policy, record store, preparation,
  scheduler, bounded batches, per-target results, and cleanup-snapshot target.
- `internal/task/models/cleanup_snapshot_retention.go`: the snapshot reducer.
- `internal/task/repository/sqlite/archived_data_retention_scan.go`: cursor,
  eligibility, measured-size body read, and compare-and-swap write.
- `internal/system/system.go`: service wiring; the backup closures move to
  `retentionBackupCreator` and `retentionBackupVerifier`, shared by both
  retention services; restore and reset quiesce stop both workers.

## Out of scope

The message metadata target, the web settings card, and public documentation.

## Verification

```sh
(cd apps/backend && go test -tags fts5 -trimpath -p 2 ./internal/system/dataretention/)
(cd apps/backend && go test -tags fts5 -trimpath -p 2 ./internal/task/models/ -run CleanupSnapshot)
(cd apps/backend && go test -tags fts5 -trimpath -p 2 ./internal/task/repository/sqlite/ -run 'CleanupJob|CleanupSnapshot|SucceededCleanup')
(cd apps/backend && go test -tags fts5 -trimpath -p 2 ./internal/system/)
(cd apps/backend && go test -tags fts5 -trimpath -p 2 ./internal/task/service/ -run '^TestManagedDeletionAdmissionOwnershipRecovery$')
(cd apps/backend && go run ./cmd/sqlguard ./internal)
(cd apps/backend && go test -trimpath -race ./internal/persistence/storeconformance -count=1)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Results

- `(cd apps/backend && go test -tags fts5 -trimpath -p 2 ./internal/system/dataretention/)` — passed.
- `(cd apps/backend && go test -tags fts5 -trimpath -p 2 ./internal/task/models/ -run CleanupSnapshot)` — passed.
- `(cd apps/backend && go test -tags fts5 -trimpath -p 2 ./internal/task/repository/sqlite/ -run 'CleanupJob|CleanupSnapshot|SucceededCleanup')` — passed.
- `(cd apps/backend && go test -tags fts5 -trimpath -p 2 ./internal/system/)` — passed.
- `(cd apps/backend && go test -tags fts5 -trimpath -p 2 ./internal/task/service/ -run '^TestManagedDeletionAdmissionOwnershipRecovery$')` — passed.
- `(cd apps/backend && go run ./cmd/sqlguard ./internal)` — passed.
- `(cd apps/backend && go test -trimpath -race ./internal/persistence/storeconformance -count=1)` — passed; PostgreSQL conformance was skipped because `KANDEV_TEST_POSTGRES_DSN` was not configured.
- `python3 scripts/list-docs.py validate` — passed.
- `python3 scripts/lint-spec-files.py --all` — passed.
- `git diff --check` — passed.
