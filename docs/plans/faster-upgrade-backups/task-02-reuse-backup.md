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

- Receipt storage, eligibility, logging and provider integration.
- `docs/public/operations.md` backup and upgrade text.

## Out of scope

- Manual and pre-reset snapshots, configuration and rotation changes.

## Acceptance

- A second version change within 24 hours keeps the same single backup and its original age.
- Every ineligible state in the design creates a new verified backup.
- The guide states that rollback can lose up to 24 hours and recommends a manual backup before risky upgrades.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/persistence/backup_reuse.go","apps/backend/internal/persistence/backup_reuse_test.go","apps/backend/internal/persistence/provider.go","apps/backend/internal/persistence/sqlite_selection.go","apps/backend/internal/persistence/upgrade_test.go","docs/decisions/2026-10-12-separate-sqlite-backups-from-compaction.md","docs/decisions/2026-12-28-faster-upgrade-backups.md","docs/public/operations.md"],"scenarios":[{"id":"reuse-recent","ac":["AC-PLATFORM-SQLITE-SNAPSHOT-001.4","AC-PLATFORM-SQLITE-SNAPSHOT-001.6"],"owner":"02-reuse-backup","setup":"upgrade that published a backup, then new rows","action":"provide with another version","expected":"no new file; receipt unchanged; log names path and age","check":"persistence Go tests","surfaces":[],"risk":"standard","cadence":"focused"},{"id":"reuse-ineligible","ac":["AC-PLATFORM-SQLITE-SNAPSHOT-001.4","AC-PLATFORM-SQLITE-SNAPSHOT-001.6","AC-PLATFORM-STARTUP-LIFECYCLE-001.7"],"owner":"02-reuse-backup","setup":"table: no receipt, malformed or path-like name, missing file, changed size, unreadable file, exactly 24 hours old, future date","action":"provide with another version","expected":"new verified backup before migrations","check":"persistence Go tests","surfaces":[],"risk":"high","cadence":"early"},{"id":"reuse-retry","ac":["AC-PLATFORM-SQLITE-SNAPSHOT-001.6"],"owner":"02-reuse-backup","setup":"backup published, version never recorded, as after a failed migration","action":"provide again","expected":"original backup retained and reused","check":"persistence Go tests","surfaces":[],"risk":"standard","cadence":"focused"},{"id":"reuse-receipt-failure","ac":["AC-PLATFORM-SQLITE-SNAPSHOT-001.6"],"owner":"02-reuse-backup","setup":"receipt write rejected","action":"provide, then upgrade again","expected":"startup continues with a warning; next upgrade creates a backup","check":"persistence Go tests","surfaces":[],"risk":"standard","cadence":"focused"}]}
```

## Verification

Run the scenarios above with small temporary databases, never the user's database.

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/persistence -count=1)
(cd apps/backend && go test -trimpath -tags fts5 -race ./internal/persistence/storeconformance -count=1)
(cd apps/backend && go run ./cmd/sqlguard ./internal)
bash scripts/lint-go-changed apps/backend/internal/persistence/provider.go apps/backend/internal/persistence/backup_reuse.go apps/backend/internal/persistence/backup_reuse_test.go apps/backend/internal/persistence/sqlite_selection.go
node --test scripts/validate-public-docs.test.mjs
node scripts/validate-public-docs.mjs
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
```

## Files likely touched

- `apps/backend/internal/persistence/provider.go`
- `apps/backend/internal/persistence/backup_reuse.go`
- `apps/backend/internal/persistence/backup_reuse_test.go`
- `apps/backend/internal/persistence/sqlite_selection.go`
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
  }
]
```
