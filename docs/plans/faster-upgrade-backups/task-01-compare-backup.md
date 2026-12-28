---
id: "01-compare-backup"
specification_version: 1
title: "Verify upgrade backups by comparison"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-SQLITE-SNAPSHOT-001
  - REQ-PLATFORM-STARTUP-LIFECYCLE-001
acceptance_criteria:
  - AC-PLATFORM-SQLITE-SNAPSHOT-001.3
  - AC-PLATFORM-SQLITE-SNAPSHOT-001.5
  - AC-PLATFORM-STARTUP-LIFECYCLE-001.7
system_design:
  - ../../specs/platform/system-design/sqlite-snapshot-copy.md
---

# Task 01: Verify upgrade backups by comparison

## Summary

Prove that an upgrade backup matches its source with one sequential read of each file.
Block migrations on any mismatch and keep the full check as the fallback.

## In scope

- Checkpoint, comparison, header and lock-byte exemptions, and the integrity_check fallback.
- Source handle lifetime through provider cleanup and error paths.
- Copy and verification durations in the completion log.

## Out of scope

- Backup reuse, and every backup consumer other than the upgrade backup.

## Acceptance

- A faithful copy publishes without integrity_check. An altered or truncated copy fails startup before migrations and leaves no published backup.
- A busy checkpoint uses integrity_check instead.
- The source handle stays open until the pool closes.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/db/sqlguard/exemptions.json","apps/backend/internal/persistence/provider.go","apps/backend/internal/persistence/snapshot_compare.go","apps/backend/internal/persistence/snapshot_compare_locks_unix_test.go","apps/backend/internal/persistence/snapshot_compare_test.go","apps/backend/internal/persistence/snapshot_copy_test.go","docs/decisions/2026-10-12-separate-sqlite-backups-from-compaction.md","docs/decisions/2026-12-28-faster-upgrade-backups.md"],"scenarios":[{"id":"compare-match","ac":["AC-PLATFORM-SQLITE-SNAPSHOT-001.3","AC-PLATFORM-SQLITE-SNAPSHOT-001.5"],"owner":"01-compare-backup","setup":"WAL database with committed rows and free pages","action":"provide with a new version","expected":"published copy opens; log reports compare","check":"persistence Go tests","surfaces":[],"risk":"standard","cadence":"focused"},{"id":"compare-mismatch","ac":["AC-PLATFORM-SQLITE-SNAPSHOT-001.3","AC-PLATFORM-SQLITE-SNAPSHOT-001.5","AC-PLATFORM-STARTUP-LIFECYCLE-001.7"],"owner":"01-compare-backup","setup":"valid staged copy with one changed data byte, then a truncated copy","action":"verify before publication","expected":"startup error; no published backup; source unchanged","check":"persistence Go tests","surfaces":[],"risk":"high","cadence":"early"},{"id":"compare-exemptions","ac":["AC-PLATFORM-SQLITE-SNAPSHOT-001.5"],"owner":"01-compare-backup","setup":"sparse files over 1 GiB that differ only in header counters or the lock-byte page; then a difference in the adjacent page","action":"compare","expected":"exempt differences pass; adjacent difference fails","check":"persistence Go tests","surfaces":[],"risk":"standard","cadence":"focused"},{"id":"compare-fallback","ac":["AC-PLATFORM-SQLITE-SNAPSHOT-001.5"],"owner":"01-compare-backup","setup":"second connection holds a read snapshot during checkpoint","action":"provide with a new version","expected":"integrity_check verifies the copy","check":"persistence Go tests","surfaces":[],"risk":"standard","cadence":"focused"},{"id":"compare-cancel","ac":["AC-PLATFORM-SQLITE-SNAPSHOT-001.5"],"owner":"01-compare-backup","setup":"context canceled between comparison blocks and before backup preparation","action":"compare and cancel backup creation","expected":"prompt error; owned staging removed","check":"persistence Go tests","surfaces":[],"risk":"standard","cadence":"focused"},{"id":"compare-locks","ac":["AC-PLATFORM-SQLITE-SNAPSHOT-001.5"],"owner":"01-compare-backup","setup":"source file lock held on a POSIX host while comparison returns its descriptor","action":"probe from a child process before and after closing the descriptor","expected":"lock remains blocked while descriptor is held and releases on close","check":"persistence Go tests","surfaces":[],"risk":"high","cadence":"early"}]}
```

## Verification

Run the scenarios above with small temporary databases, never the user's database.

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/persistence -count=1)
bash scripts/lint-go-changed apps/backend/internal/persistence/provider.go apps/backend/internal/persistence/snapshot_compare.go apps/backend/internal/persistence/snapshot_compare_test.go apps/backend/internal/persistence/snapshot_compare_locks_unix_test.go apps/backend/internal/persistence/snapshot_copy_test.go
(cd apps/backend && go run ./cmd/sqlguard ./internal)
```

## Files likely touched

- `apps/backend/internal/persistence/provider.go`
- `apps/backend/internal/persistence/snapshot_compare.go`
- `apps/backend/internal/persistence/snapshot_compare_test.go`
- `apps/backend/internal/persistence/snapshot_compare_locks_unix_test.go`
- `apps/backend/internal/persistence/snapshot_copy_test.go`
- `apps/backend/internal/db/sqlguard/exemptions.json`
- `docs/decisions/2026-10-12-separate-sqlite-backups-from-compaction.md`
- `docs/decisions/2026-12-28-faster-upgrade-backups.md`

## Dependencies

None.

## Risks

- Page-level exemptions that are too broad could hide a real difference. Exempt exact byte ranges only.

## Parallelism

`sequential`

## Inputs

- [Snapshot copy design](../../specs/platform/system-design/sqlite-snapshot-copy.md)
- [Decision](../../decisions/2026-12-28-faster-upgrade-backups.md)
- Existing provider tests in `apps/backend/internal/persistence/upgrade_test.go`

## Results

```json
[
  {
    "id": "compare-match",
    "attempt": 1,
    "revision": "local-dirty:2b72100f9c2492b0395a99815df0988a520fe5c5",
    "digest": "2a9ccafd809327ecb27c34c31e71f715bf47c65d712fee4777a4d25b152886f6",
    "observed": "Provide published a readable backup and logged verification=compare with separate copy_duration and verify_duration fields.",
    "evidence": [
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-implement/task-01-comparison.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-implement/task-01-comparison.txt": "6d1d867eb96c25fe284c09a13b8b3768ecc9aee23a8c59394cdf608b32faae50"
    },
    "verdict": "pass"
  },
  {
    "id": "compare-mismatch",
    "attempt": 1,
    "revision": "local-dirty:2b72100f9c2492b0395a99815df0988a520fe5c5",
    "digest": "2a9ccafd809327ecb27c34c31e71f715bf47c65d712fee4777a4d25b152886f6",
    "observed": "An altered valid staged copy and a truncated copy were rejected; no published destination was installed and the source row remained unchanged.",
    "evidence": [
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-implement/task-01-comparison.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-implement/task-01-comparison.txt": "6d1d867eb96c25fe284c09a13b8b3768ecc9aee23a8c59394cdf608b32faae50"
    },
    "verdict": "pass"
  },
  {
    "id": "compare-exemptions",
    "attempt": 1,
    "revision": "local-dirty:2b72100f9c2492b0395a99815df0988a520fe5c5",
    "digest": "2a9ccafd809327ecb27c34c31e71f715bf47c65d712fee4777a4d25b152886f6",
    "observed": "Sparse source and copy files larger than 1 GiB matched when only header counters and the lock-byte page differed; a difference on the adjacent page failed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-implement/task-01-comparison.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-implement/task-01-comparison.txt": "6d1d867eb96c25fe284c09a13b8b3768ecc9aee23a8c59394cdf608b32faae50"
    },
    "verdict": "pass"
  },
  {
    "id": "compare-fallback",
    "attempt": 1,
    "revision": "local-dirty:2b72100f9c2492b0395a99815df0988a520fe5c5",
    "digest": "2a9ccafd809327ecb27c34c31e71f715bf47c65d712fee4777a4d25b152886f6",
    "observed": "A held WAL read snapshot made the truncate checkpoint busy, and the published backup log reported integrity_check.",
    "evidence": [
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-implement/task-01-comparison.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-implement/task-01-comparison.txt": "6d1d867eb96c25fe284c09a13b8b3768ecc9aee23a8c59394cdf608b32faae50"
    },
    "verdict": "pass"
  },
  {
    "id": "compare-cancel",
    "attempt": 1,
    "revision": "local-dirty:2b72100f9c2492b0395a99815df0988a520fe5c5",
    "digest": "2a9ccafd809327ecb27c34c31e71f715bf47c65d712fee4777a4d25b152886f6",
    "observed": "Cancellation between comparison blocks returned context.Canceled; canceled backup preparation removed its owned staging directory.",
    "evidence": [
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-implement/task-01-comparison.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-implement/task-01-comparison.txt": "6d1d867eb96c25fe284c09a13b8b3768ecc9aee23a8c59394cdf608b32faae50"
    },
    "verdict": "pass"
  },
  {
    "id": "compare-locks",
    "attempt": 1,
    "revision": "local-dirty:2b72100f9c2492b0395a99815df0988a520fe5c5",
    "digest": "2a9ccafd809327ecb27c34c31e71f715bf47c65d712fee4777a4d25b152886f6",
    "observed": "A child process could not acquire the POSIX source-file lock while the comparator descriptor stayed open and could acquire it after close.",
    "evidence": [
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-implement/task-01-comparison.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-implement/task-01-comparison.txt": "6d1d867eb96c25fe284c09a13b8b3768ecc9aee23a8c59394cdf608b32faae50"
    },
    "verdict": "pass"
  },
  {
    "id": "compare-match",
    "attempt": 2,
    "revision": "local-dirty:2b72100f9c2492b0395a99815df0988a520fe5c5",
    "digest": "76db4b4511ceea2b7f1f71d9c5410300e5177458ea47ba681d0fa6574311f4d5",
    "command": "(cd apps/backend && go test -trimpath -tags fts5 ./internal/persistence -count=1); changed-file Go lint; (cd apps/backend && go run ./cmd/sqlguard ./internal)",
    "observed": "The current persistence package run published a readable backup and logged verification=compare with separate copy_duration and verify_duration fields.",
    "resolution": "Refreshed after Task 02 changed the shared provider path and the SQL guard input; current checks pass.",
    "evidence": [
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-implement/task-01-final.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-implement/task-01-final.txt": "b5aa04ba89170d2f3e7a0702b3b13b76524422a930b50acb7923a9c7bcc58992"
    },
    "verdict": "pass"
  },
  {
    "id": "compare-mismatch",
    "attempt": 2,
    "revision": "local-dirty:2b72100f9c2492b0395a99815df0988a520fe5c5",
    "digest": "76db4b4511ceea2b7f1f71d9c5410300e5177458ea47ba681d0fa6574311f4d5",
    "command": "(cd apps/backend && go test -trimpath -tags fts5 ./internal/persistence -count=1); changed-file Go lint; (cd apps/backend && go run ./cmd/sqlguard ./internal)",
    "observed": "Altered staged data and a truncated copy were rejected before publication; original source content remained unchanged.",
    "resolution": "Refreshed after Task 02 changed the shared provider path and the SQL guard input; current checks pass.",
    "evidence": [
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-implement/task-01-final.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-implement/task-01-final.txt": "b5aa04ba89170d2f3e7a0702b3b13b76524422a930b50acb7923a9c7bcc58992"
    },
    "verdict": "pass"
  },
  {
    "id": "compare-exemptions",
    "attempt": 2,
    "revision": "local-dirty:2b72100f9c2492b0395a99815df0988a520fe5c5",
    "digest": "76db4b4511ceea2b7f1f71d9c5410300e5177458ea47ba681d0fa6574311f4d5",
    "command": "(cd apps/backend && go test -trimpath -tags fts5 ./internal/persistence -count=1); changed-file Go lint; (cd apps/backend && go run ./cmd/sqlguard ./internal)",
    "observed": "Sparse files over 1 GiB passed only for specified page-one counters and the lock-byte page; an adjacent-page difference failed.",
    "resolution": "Refreshed after Task 02 changed the shared provider path and the SQL guard input; current checks pass.",
    "evidence": [
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-implement/task-01-final.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-implement/task-01-final.txt": "b5aa04ba89170d2f3e7a0702b3b13b76524422a930b50acb7923a9c7bcc58992"
    },
    "verdict": "pass"
  },
  {
    "id": "compare-fallback",
    "attempt": 2,
    "revision": "local-dirty:2b72100f9c2492b0395a99815df0988a520fe5c5",
    "digest": "76db4b4511ceea2b7f1f71d9c5410300e5177458ea47ba681d0fa6574311f4d5",
    "command": "(cd apps/backend && go test -trimpath -tags fts5 ./internal/persistence -count=1); changed-file Go lint; (cd apps/backend && go run ./cmd/sqlguard ./internal)",
    "observed": "A held WAL read snapshot made the checkpoint busy, and the backup log reported integrity_check.",
    "resolution": "Refreshed after Task 02 changed the shared provider path and the SQL guard input; current checks pass.",
    "evidence": [
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-implement/task-01-final.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-implement/task-01-final.txt": "b5aa04ba89170d2f3e7a0702b3b13b76524422a930b50acb7923a9c7bcc58992"
    },
    "verdict": "pass"
  },
  {
    "id": "compare-cancel",
    "attempt": 2,
    "revision": "local-dirty:2b72100f9c2492b0395a99815df0988a520fe5c5",
    "digest": "76db4b4511ceea2b7f1f71d9c5410300e5177458ea47ba681d0fa6574311f4d5",
    "command": "(cd apps/backend && go test -trimpath -tags fts5 ./internal/persistence -count=1); changed-file Go lint; (cd apps/backend && go run ./cmd/sqlguard ./internal)",
    "observed": "Cancellation between comparison blocks returned context.Canceled; canceled backup preparation removed its owned staging directory.",
    "resolution": "Refreshed after Task 02 changed the shared provider path and the SQL guard input; current checks pass.",
    "evidence": [
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-implement/task-01-final.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-implement/task-01-final.txt": "b5aa04ba89170d2f3e7a0702b3b13b76524422a930b50acb7923a9c7bcc58992"
    },
    "verdict": "pass"
  },
  {
    "id": "compare-locks",
    "attempt": 2,
    "revision": "local-dirty:2b72100f9c2492b0395a99815df0988a520fe5c5",
    "digest": "76db4b4511ceea2b7f1f71d9c5410300e5177458ea47ba681d0fa6574311f4d5",
    "command": "(cd apps/backend && go test -trimpath -tags fts5 ./internal/persistence -count=1); changed-file Go lint; (cd apps/backend && go run ./cmd/sqlguard ./internal)",
    "observed": "A child process could not acquire the POSIX source lock while the comparator descriptor stayed open and could acquire it after close.",
    "resolution": "Refreshed after Task 02 changed the shared provider path and the SQL guard input; current checks pass.",
    "evidence": [
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-implement/task-01-final.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-implement/task-01-final.txt": "b5aa04ba89170d2f3e7a0702b3b13b76524422a930b50acb7923a9c7bcc58992"
    },
    "verdict": "pass"
  }
]
```
