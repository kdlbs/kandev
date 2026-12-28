---
id: "02-reuse-backup"
specification_version: 1
title: "Reuse a recent upgrade backup"
status: done
wave: 2
depends_on: ["01-compare-backup"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-SQLITE-SNAPSHOT-001
  - REQ-PLATFORM-STARTUP-LIFECYCLE-001
acceptance_criteria:
  - AC-PLATFORM-SQLITE-SNAPSHOT-001.4
  - AC-PLATFORM-SQLITE-SNAPSHOT-001.6
  - AC-PLATFORM-STARTUP-LIFECYCLE-001.7
system_design:
  - ../../specs/platform/system-design/sqlite-snapshot-copy.md
---

# Task 02: Reuse a recent upgrade backup

## Summary

Record each published upgrade backup and reuse it for upgrades in the next 24 hours.
Document how this changes the restore point.

## In scope

- Database-identified receipts, eligibility, logging and provider integration.
- Per-database backup filenames and rotation in a shared backup directory.
- Factory Reset receipt invalidation and maintenance-only retention.
- `docs/public/operations.md` and the PR changelog's rollback warning.

## Out of scope

- Manual and pre-reset snapshot creation and configurable reuse windows.

## Acceptance

- A second version change within 24 hours keeps the same single backup and its original age.
- A receipt or rotation operation for another database cannot reuse or delete this database's backup.
- Factory Reset clears the receipt before dropping user tables.
- Every ineligible state in the design creates a new verified backup.
- The guide states that rollback can lose up to 24 hours and recommends a manual backup before risky upgrades.

## Scenarios

```json
{"version":1,"inputs":[".changelog/pr-6363.json","apps/backend/internal/maintenance/backup.go","apps/backend/internal/persistence/backup_reuse.go","apps/backend/internal/persistence/backup_reuse_test.go","apps/backend/internal/persistence/provider.go","apps/backend/internal/persistence/snapshot.go","apps/backend/internal/persistence/snapshot_test.go","apps/backend/internal/persistence/snapshot_version_test.go","apps/backend/internal/persistence/sqlite_selection.go","apps/backend/internal/persistence/upgrade_test.go","apps/backend/internal/system/database/reset.go","apps/backend/internal/system/database/reset_test.go","docs/decisions/2026-10-12-separate-sqlite-backups-from-compaction.md","docs/decisions/2026-12-28-faster-upgrade-backups.md","docs/public/operations.md"],"scenarios":[{"id":"reuse-recent","ac":["AC-PLATFORM-SQLITE-SNAPSHOT-001.4","AC-PLATFORM-SQLITE-SNAPSHOT-001.6"],"owner":"02-reuse-backup","setup":"upgrade that published a backup, then new rows","action":"provide with another version","expected":"no new file; receipt unchanged; log names path and age","check":"persistence Go tests","surfaces":[],"risk":"standard","cadence":"focused"},{"id":"reuse-ineligible","ac":["AC-PLATFORM-SQLITE-SNAPSHOT-001.4","AC-PLATFORM-SQLITE-SNAPSHOT-001.6","AC-PLATFORM-STARTUP-LIFECYCLE-001.7"],"owner":"02-reuse-backup","setup":"table: no receipt, malformed or path-like name, missing file, changed size, unreadable file, wrong database identity, exactly 24 hours old, future date","action":"provide with another version","expected":"new verified backup before migrations","check":"persistence Go tests","surfaces":[],"risk":"high","cadence":"early"},{"id":"reuse-shared-directory","ac":["AC-PLATFORM-SQLITE-SNAPSHOT-001.6"],"owner":"02-reuse-backup","setup":"two configured SQLite databases use the same sibling backups directory","action":"create and rotate backups for one database while the other has an eligible receipt","expected":"each receipt reuses only its own backup; rotation retains the other database's selected backup","check":"persistence Go tests","surfaces":[],"risk":"high","cadence":"early"},{"id":"reuse-after-reset","ac":["AC-PLATFORM-SQLITE-SNAPSHOT-001.6"],"owner":"02-reuse-backup","setup":"receipt exists before Factory Reset","action":"reset user data then inspect kandev_meta","expected":"upgrade receipt is absent before user tables are dropped","check":"system/database Go tests","surfaces":[],"risk":"high","cadence":"early"},{"id":"reuse-retry","ac":["AC-PLATFORM-SQLITE-SNAPSHOT-001.6"],"owner":"02-reuse-backup","setup":"backup published, version never recorded, as after a failed migration","action":"provide again","expected":"original backup retained and reused","check":"persistence Go tests","surfaces":[],"risk":"standard","cadence":"focused"},{"id":"reuse-receipt-failure","ac":["AC-PLATFORM-SQLITE-SNAPSHOT-001.6"],"owner":"02-reuse-backup","setup":"receipt write rejected","action":"provide, then upgrade again","expected":"startup continues with a warning; next upgrade creates a backup","check":"persistence Go tests","surfaces":[],"risk":"standard","cadence":"focused"}]}
```

## Verification

Run the scenarios above with small temporary databases, never the user's database.

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/persistence -count=1)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/maintenance ./internal/system/database -count=1)
(cd apps/backend && go test -trimpath -tags fts5 -race ./internal/persistence/storeconformance -count=1)
(cd apps/backend && go run ./cmd/sqlguard ./internal)
bash scripts/lint-go-changed apps/backend/internal/maintenance/backup.go apps/backend/internal/persistence/provider.go apps/backend/internal/persistence/backup_reuse.go apps/backend/internal/persistence/backup_reuse_test.go apps/backend/internal/persistence/snapshot.go apps/backend/internal/persistence/snapshot_test.go apps/backend/internal/persistence/snapshot_version_test.go apps/backend/internal/system/database/reset.go apps/backend/internal/system/database/reset_test.go
node --test scripts/validate-public-docs.test.mjs
node scripts/validate-public-docs.mjs
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
```

## Files likely touched

- `apps/backend/internal/persistence/provider.go`
- `apps/backend/internal/persistence/snapshot.go`
- `apps/backend/internal/persistence/snapshot_test.go`
- `apps/backend/internal/persistence/snapshot_version_test.go`
- `apps/backend/internal/persistence/backup_reuse.go`
- `apps/backend/internal/persistence/backup_reuse_test.go`
- `apps/backend/internal/persistence/sqlite_selection.go`
- `apps/backend/internal/maintenance/backup.go`
- `apps/backend/internal/system/database/reset.go`
- `apps/backend/internal/system/database/reset_test.go`
- `.changelog/pr-6363.json`
- `docs/public/operations.md`
- `docs/decisions/2026-10-12-separate-sqlite-backups-from-compaction.md`
- `docs/decisions/2026-12-28-faster-upgrade-backups.md`

## Dependencies

Task 01.

## Risks

- Existing upgrade tests that expect one backup per version change need eligible or expired receipts set explicitly.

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
    "id": "reuse-recent",
    "attempt": 1,
    "revision": "local-dirty:2b72100f9c2492b0395a99815df0988a520fe5c5",
    "digest": "d2e8adf805436e04246c4855d5a9b61f35d6f0cf4cd4cd22d1789893babf5b55",
    "command": "(cd apps/backend && go test -trimpath -tags fts5 ./internal/persistence -count=1); (cd apps/backend && go test -trimpath -tags fts5 -race ./internal/persistence/storeconformance -count=1); changed-file Go lint; (cd apps/backend && go run ./cmd/sqlguard ./internal); public-doc and specification validators",
    "observed": "The second version change kept the same single snapshot and receipt; the reuse log retained the original path and age, and later rows were absent from the restore point.",
    "evidence": [
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-implement/task-02-final.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-implement/task-02-final.txt": "717a3dd42793cec0d90741be9edcfe8473e38ed6139bc5f278ccda136422114b"
    },
    "verdict": "pass"
  },
  {
    "id": "reuse-ineligible",
    "attempt": 1,
    "revision": "local-dirty:2b72100f9c2492b0395a99815df0988a520fe5c5",
    "digest": "d2e8adf805436e04246c4855d5a9b61f35d6f0cf4cd4cd22d1789893babf5b55",
    "command": "(cd apps/backend && go test -trimpath -tags fts5 ./internal/persistence -count=1); (cd apps/backend && go test -trimpath -tags fts5 -race ./internal/persistence/storeconformance -count=1); changed-file Go lint; (cd apps/backend && go run ./cmd/sqlguard ./internal); public-doc and specification validators",
    "observed": "Missing, malformed, path-like, missing-file, changed-size, unreadable, exact-boundary and future receipts each created a newly verified backup and refreshed receipt.",
    "evidence": [
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-implement/task-02-final.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-implement/task-02-final.txt": "717a3dd42793cec0d90741be9edcfe8473e38ed6139bc5f278ccda136422114b"
    },
    "verdict": "pass"
  },
  {
    "id": "reuse-retry",
    "attempt": 1,
    "revision": "local-dirty:2b72100f9c2492b0395a99815df0988a520fe5c5",
    "digest": "d2e8adf805436e04246c4855d5a9b61f35d6f0cf4cd4cd22d1789893babf5b55",
    "command": "(cd apps/backend && go test -trimpath -tags fts5 ./internal/persistence -count=1); (cd apps/backend && go test -trimpath -tags fts5 -race ./internal/persistence/storeconformance -count=1); changed-file Go lint; (cd apps/backend && go run ./cmd/sqlguard ./internal); public-doc and specification validators",
    "observed": "A startup retry before recording the version reused the original published backup.",
    "evidence": [
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-implement/task-02-final.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-implement/task-02-final.txt": "717a3dd42793cec0d90741be9edcfe8473e38ed6139bc5f278ccda136422114b"
    },
    "verdict": "pass"
  },
  {
    "id": "reuse-receipt-failure",
    "attempt": 1,
    "revision": "local-dirty:2b72100f9c2492b0395a99815df0988a520fe5c5",
    "digest": "d2e8adf805436e04246c4855d5a9b61f35d6f0cf4cd4cd22d1789893babf5b55",
    "command": "(cd apps/backend && go test -trimpath -tags fts5 ./internal/persistence -count=1); (cd apps/backend && go test -trimpath -tags fts5 -race ./internal/persistence/storeconformance -count=1); changed-file Go lint; (cd apps/backend && go run ./cmd/sqlguard ./internal); public-doc and specification validators",
    "observed": "A rejected receipt write logged a warning without failing startup; a later version change created another verified backup.",
    "evidence": [
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-implement/task-02-final.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-implement/task-02-final.txt": "717a3dd42793cec0d90741be9edcfe8473e38ed6139bc5f278ccda136422114b"
    },
    "verdict": "pass"
  },
  {
    "id": "reuse-recent",
    "attempt": 2,
    "revision": "local-dirty:174b4ff44c006e9fdaa4463c4b7b233492b0a1aa",
    "digest": "33528efc536b2e27c0dd5363987f4b3bfc5abe59a3d6ddcaeffc8090c6e91c9f",
    "command": "go test -trimpath -tags fts5 ./internal/persistence -count=1; go test -trimpath -tags fts5 ./internal/maintenance ./internal/system/database -count=1; go test -trimpath -tags fts5 -race ./internal/persistence/storeconformance -count=1; changed-file Go lint; go run ./cmd/sqlguard ./internal; public-doc and specification validators",
    "observed": "The same verified snapshot and receipt were reused after a later row was written; that row was absent from the restore point.",
    "evidence": [
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/persistence.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/persistence.txt": "7ff190a8019cd80f30e63319b3c668516067ee5ff77f82353438cb8c0b8dabd7"
    },
    "verdict": "pass",
    "resolution": "Refreshed for the review correction candidate; prior checks were rerun with the integrated fixes."
  },
  {
    "id": "reuse-ineligible",
    "attempt": 2,
    "revision": "local-dirty:174b4ff44c006e9fdaa4463c4b7b233492b0a1aa",
    "digest": "33528efc536b2e27c0dd5363987f4b3bfc5abe59a3d6ddcaeffc8090c6e91c9f",
    "command": "go test -trimpath -tags fts5 ./internal/persistence -count=1; go test -trimpath -tags fts5 ./internal/maintenance ./internal/system/database -count=1; go test -trimpath -tags fts5 -race ./internal/persistence/storeconformance -count=1; changed-file Go lint; go run ./cmd/sqlguard ./internal; public-doc and specification validators",
    "observed": "Missing, malformed, path-like, missing-file, changed-size, unreadable, wrong-database, expired and future receipts all caused a new verified snapshot.",
    "evidence": [
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/persistence.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/persistence.txt": "7ff190a8019cd80f30e63319b3c668516067ee5ff77f82353438cb8c0b8dabd7"
    },
    "verdict": "pass",
    "resolution": "Refreshed for the review correction candidate; prior checks were rerun with the integrated fixes."
  },
  {
    "id": "reuse-shared-directory",
    "attempt": 1,
    "revision": "local-dirty:174b4ff44c006e9fdaa4463c4b7b233492b0a1aa",
    "digest": "33528efc536b2e27c0dd5363987f4b3bfc5abe59a3d6ddcaeffc8090c6e91c9f",
    "command": "go test -trimpath -tags fts5 ./internal/persistence -count=1; go test -trimpath -tags fts5 ./internal/maintenance ./internal/system/database -count=1; go test -trimpath -tags fts5 -race ./internal/persistence/storeconformance -count=1; changed-file Go lint; go run ./cmd/sqlguard ./internal; public-doc and specification validators",
    "observed": "The shared-directory regression failed before scoped pruning because the second database deleted the first database's selected backup. After the fix, the first receipt still resolved to its backup after the second database rotated; maintenance pruning also left upgrade backups untouched.",
    "evidence": [
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/persistence.txt",
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/maintenance.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/persistence.txt": "7ff190a8019cd80f30e63319b3c668516067ee5ff77f82353438cb8c0b8dabd7",
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/maintenance.txt": "c972c6090a17710b3f54f289f0c5191ec01cc784d7f8ae3451abeef9525b3468"
    },
    "verdict": "pass"
  },
  {
    "id": "reuse-after-reset",
    "attempt": 1,
    "revision": "local-dirty:174b4ff44c006e9fdaa4463c4b7b233492b0a1aa",
    "digest": "33528efc536b2e27c0dd5363987f4b3bfc5abe59a3d6ddcaeffc8090c6e91c9f",
    "command": "go test -trimpath -tags fts5 ./internal/persistence -count=1; go test -trimpath -tags fts5 ./internal/maintenance ./internal/system/database -count=1; go test -trimpath -tags fts5 -race ./internal/persistence/storeconformance -count=1; changed-file Go lint; go run ./cmd/sqlguard ./internal; public-doc and specification validators",
    "observed": "Factory Reset removed the upgrade receipt along with reset activation keys and retained the metadata table; the reset test passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/system-database.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/system-database.txt": "2ee38dd35cd2d95042371efa0469f8a2b7600cf7d83f5d116547c3b4ffe7220b"
    },
    "verdict": "pass"
  },
  {
    "id": "reuse-retry",
    "attempt": 2,
    "revision": "local-dirty:174b4ff44c006e9fdaa4463c4b7b233492b0a1aa",
    "digest": "33528efc536b2e27c0dd5363987f4b3bfc5abe59a3d6ddcaeffc8090c6e91c9f",
    "command": "go test -trimpath -tags fts5 ./internal/persistence -count=1; go test -trimpath -tags fts5 ./internal/maintenance ./internal/system/database -count=1; go test -trimpath -tags fts5 -race ./internal/persistence/storeconformance -count=1; changed-file Go lint; go run ./cmd/sqlguard ./internal; public-doc and specification validators",
    "observed": "A retry before recording the new version reused the original published backup.",
    "evidence": [
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/persistence.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/persistence.txt": "7ff190a8019cd80f30e63319b3c668516067ee5ff77f82353438cb8c0b8dabd7"
    },
    "verdict": "pass",
    "resolution": "Refreshed for the review correction candidate; prior checks were rerun with the integrated fixes."
  },
  {
    "id": "reuse-receipt-failure",
    "attempt": 2,
    "revision": "local-dirty:174b4ff44c006e9fdaa4463c4b7b233492b0a1aa",
    "digest": "33528efc536b2e27c0dd5363987f4b3bfc5abe59a3d6ddcaeffc8090c6e91c9f",
    "command": "go test -trimpath -tags fts5 ./internal/persistence -count=1; go test -trimpath -tags fts5 ./internal/maintenance ./internal/system/database -count=1; go test -trimpath -tags fts5 -race ./internal/persistence/storeconformance -count=1; changed-file Go lint; go run ./cmd/sqlguard ./internal; public-doc and specification validators",
    "observed": "Receipt write failure remained non-fatal and cleared stale receipt state; the next upgrade took a new verified backup.",
    "evidence": [
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/persistence.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/persistence.txt": "7ff190a8019cd80f30e63319b3c668516067ee5ff77f82353438cb8c0b8dabd7"
    },
    "verdict": "pass",
    "resolution": "Refreshed for the review correction candidate; prior checks were rerun with the integrated fixes."
  },
  {
    "id": "reuse-recent",
    "attempt": 3,
    "revision": "local-dirty:174b4ff44c006e9fdaa4463c4b7b233492b0a1aa",
    "digest": "b79b7da90313db7b8c2e246158547e2aa4f0249d91ff42cec1acee8067c915e4",
    "command": "go test -trimpath -tags fts5 ./internal/persistence -count=1; go test -trimpath -tags fts5 ./internal/maintenance -count=1; go test -trimpath -tags fts5 ./internal/system/database -count=1; go test -trimpath -tags fts5 -race ./internal/persistence/storeconformance -count=1; changed-file Go lint; go run ./cmd/sqlguard ./internal; public-doc and specification validators",
    "observed": "The same verified snapshot and receipt were reused after a later row was written; that row was absent from the restore point.",
    "resolution": "Refreshed on the review correction candidate; affected tests and documentation validators pass.",
    "evidence": [
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/persistence.txt",
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/storeconformance-race.txt",
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/docs-validation.txt",
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/go-validation.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/persistence.txt": "7ff190a8019cd80f30e63319b3c668516067ee5ff77f82353438cb8c0b8dabd7",
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/storeconformance-race.txt": "34c03e59c42948b27133d86582cb2143a8769487e9d09e1d11ab5bb6c50a457d",
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/docs-validation.txt": "3a5dde5a26d441f13ec08886983f97d8e6a76d3d81c96dd7cd21475b02a3d215",
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/go-validation.txt": "798877f0c3381df59262541b03a961ad90c7ba5aa2e301245b124b549a70173e"
    },
    "verdict": "pass"
  },
  {
    "id": "reuse-ineligible",
    "attempt": 3,
    "revision": "local-dirty:174b4ff44c006e9fdaa4463c4b7b233492b0a1aa",
    "digest": "b79b7da90313db7b8c2e246158547e2aa4f0249d91ff42cec1acee8067c915e4",
    "command": "go test -trimpath -tags fts5 ./internal/persistence -count=1; go test -trimpath -tags fts5 ./internal/maintenance -count=1; go test -trimpath -tags fts5 ./internal/system/database -count=1; go test -trimpath -tags fts5 -race ./internal/persistence/storeconformance -count=1; changed-file Go lint; go run ./cmd/sqlguard ./internal; public-doc and specification validators",
    "observed": "Missing, malformed, path-like, missing-file, changed-size, unreadable, wrong-database, expired and future receipts all caused a new verified snapshot.",
    "resolution": "Refreshed on the review correction candidate; affected tests and documentation validators pass.",
    "evidence": [
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/persistence.txt",
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/docs-validation.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/persistence.txt": "7ff190a8019cd80f30e63319b3c668516067ee5ff77f82353438cb8c0b8dabd7",
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/docs-validation.txt": "3a5dde5a26d441f13ec08886983f97d8e6a76d3d81c96dd7cd21475b02a3d215"
    },
    "verdict": "pass"
  },
  {
    "id": "reuse-shared-directory",
    "attempt": 2,
    "revision": "local-dirty:174b4ff44c006e9fdaa4463c4b7b233492b0a1aa",
    "digest": "b79b7da90313db7b8c2e246158547e2aa4f0249d91ff42cec1acee8067c915e4",
    "command": "go test -trimpath -tags fts5 ./internal/persistence -count=1; go test -trimpath -tags fts5 ./internal/maintenance -count=1; go test -trimpath -tags fts5 ./internal/system/database -count=1; go test -trimpath -tags fts5 -race ./internal/persistence/storeconformance -count=1; changed-file Go lint; go run ./cmd/sqlguard ./internal; public-doc and specification validators",
    "observed": "The shared-directory regression failed before scoped pruning because the second database deleted the first database's selected backup. After the fix, the first receipt still resolved to its backup after the second database rotated; maintenance pruning also left upgrade backups untouched.",
    "resolution": "The regression failed before database-scoped rotation because the second database deleted the first backup; it passes after scoping filenames and pruning by database identity.",
    "evidence": [
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/persistence.txt",
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/maintenance.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/persistence.txt": "7ff190a8019cd80f30e63319b3c668516067ee5ff77f82353438cb8c0b8dabd7",
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/maintenance.txt": "c972c6090a17710b3f54f289f0c5191ec01cc784d7f8ae3451abeef9525b3468"
    },
    "verdict": "pass"
  },
  {
    "id": "reuse-after-reset",
    "attempt": 2,
    "revision": "local-dirty:174b4ff44c006e9fdaa4463c4b7b233492b0a1aa",
    "digest": "b79b7da90313db7b8c2e246158547e2aa4f0249d91ff42cec1acee8067c915e4",
    "command": "go test -trimpath -tags fts5 ./internal/persistence -count=1; go test -trimpath -tags fts5 ./internal/maintenance -count=1; go test -trimpath -tags fts5 ./internal/system/database -count=1; go test -trimpath -tags fts5 -race ./internal/persistence/storeconformance -count=1; changed-file Go lint; go run ./cmd/sqlguard ./internal; public-doc and specification validators",
    "observed": "Factory Reset removed the upgrade receipt along with reset activation keys and retained the metadata table; the reset test passed.",
    "resolution": "The regression failed before reset invalidated the receipt, then passed after the receipt was added to the pre-drop metadata deletion.",
    "evidence": [
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/system-database.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/system-database.txt": "2ee38dd35cd2d95042371efa0469f8a2b7600cf7d83f5d116547c3b4ffe7220b"
    },
    "verdict": "pass"
  },
  {
    "id": "reuse-retry",
    "attempt": 3,
    "revision": "local-dirty:174b4ff44c006e9fdaa4463c4b7b233492b0a1aa",
    "digest": "b79b7da90313db7b8c2e246158547e2aa4f0249d91ff42cec1acee8067c915e4",
    "command": "go test -trimpath -tags fts5 ./internal/persistence -count=1; go test -trimpath -tags fts5 ./internal/maintenance -count=1; go test -trimpath -tags fts5 ./internal/system/database -count=1; go test -trimpath -tags fts5 -race ./internal/persistence/storeconformance -count=1; changed-file Go lint; go run ./cmd/sqlguard ./internal; public-doc and specification validators",
    "observed": "A retry before recording the new version reused the original published backup.",
    "resolution": "Refreshed on the review correction candidate; affected tests and documentation validators pass.",
    "evidence": [
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/persistence.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/persistence.txt": "7ff190a8019cd80f30e63319b3c668516067ee5ff77f82353438cb8c0b8dabd7"
    },
    "verdict": "pass"
  },
  {
    "id": "reuse-receipt-failure",
    "attempt": 3,
    "revision": "local-dirty:174b4ff44c006e9fdaa4463c4b7b233492b0a1aa",
    "digest": "b79b7da90313db7b8c2e246158547e2aa4f0249d91ff42cec1acee8067c915e4",
    "command": "go test -trimpath -tags fts5 ./internal/persistence -count=1; go test -trimpath -tags fts5 ./internal/maintenance -count=1; go test -trimpath -tags fts5 ./internal/system/database -count=1; go test -trimpath -tags fts5 -race ./internal/persistence/storeconformance -count=1; changed-file Go lint; go run ./cmd/sqlguard ./internal; public-doc and specification validators",
    "observed": "Receipt write failure remained non-fatal and cleared stale receipt state; the next upgrade took a new verified backup.",
    "resolution": "Refreshed on the review correction candidate; affected tests and documentation validators pass.",
    "evidence": [
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/persistence.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/persistence.txt": "7ff190a8019cd80f30e63319b3c668516067ee5ff77f82353438cb8c0b8dabd7"
    },
    "verdict": "pass"
  }
]
```
