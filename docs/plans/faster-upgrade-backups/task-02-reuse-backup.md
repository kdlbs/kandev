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
- Short legacy-format upgrade filenames and shared two-file rotation for upgrade
  and pre-reset snapshots.
- Backups page actions remain reachable at desktop and phone widths.
- Factory Reset receipt invalidation and maintenance-only retention.
- `docs/public/operations.md`, the Backups page's localized copy and the PR
  changelog's rollback warning.

## Out of scope

- Manual and pre-reset snapshot creation and configurable reuse windows.

## Acceptance

- A second version change within 24 hours keeps the same single backup and its original age.
- Existing old-name upgrade backups and pre-reset snapshots remain in the shared rotation pool; repeated upgrades leave two upgrade/pre-reset files.
- If shared rotation deletes a database's selected backup, that database's next upgrade creates a new verified backup.
- Maintenance backups retain their separate prefix-specific policy.
- Factory Reset clears the receipt before dropping user tables.
- Every ineligible state in the design creates a new verified backup.
- The guide states that rollback can lose up to 24 hours and recommends a manual backup before risky upgrades.
- The short upgrade filename keeps the Backups page action column in view on desktop and bounds the existing horizontal scroll on phones.

## Scenarios

```json
{"version":1,"inputs":[".changelog/pr-6363.json","apps/backend/internal/maintenance/backup.go","apps/backend/internal/persistence/backup_reuse.go","apps/backend/internal/persistence/backup_reuse_test.go","apps/backend/internal/persistence/provider.go","apps/backend/internal/persistence/snapshot.go","apps/backend/internal/persistence/snapshot_compare_test.go","apps/backend/internal/persistence/snapshot_copy_test.go","apps/backend/internal/persistence/snapshot_test.go","apps/backend/internal/persistence/snapshot_version_test.go","apps/backend/internal/persistence/sqlite_selection.go","apps/backend/internal/persistence/upgrade_test.go","apps/backend/internal/system/backups/retention.go","apps/backend/internal/system/database/reset.go","apps/backend/internal/system/database/reset_test.go","apps/packages/ui/src/table.tsx","apps/web/components/settings/system/backups-table.tsx","apps/web/components/settings/system/restore-dialog.tsx","apps/web/e2e/tests/auth/mobile-system-data-storage-member-gating.spec.ts","apps/web/e2e/tests/system/backups-page.spec.ts","apps/web/src/locales/en/system.json","apps/web/src/locales/fr/system.json","apps/web/src/locales/ja/system.json","apps/web/src/locales/ko/system.json","apps/web/src/locales/pseudo/system.json","apps/web/src/locales/pt-pt/system.json","apps/web/src/locales/zh-cn/system.json","apps/web/src/locales/zh-hk/system.json","apps/web/src/locales/zh-tw/system.json","docs/decisions/2026-10-12-separate-sqlite-backups-from-compaction.md","docs/decisions/2026-12-28-faster-upgrade-backups.md","docs/public/operations.md","docs/specs/platform/requirements/sqlite-snapshot-copy.md","docs/specs/platform/system-design/sqlite-snapshot-copy.md"],"scenarios":[{"id":"reuse-recent","ac":["AC-PLATFORM-SQLITE-SNAPSHOT-001.4","AC-PLATFORM-SQLITE-SNAPSHOT-001.6"],"owner":"02-reuse-backup","setup":"upgrade that published a backup, then new rows","action":"provide with another version","expected":"no new file; receipt unchanged; log names path and age","check":"persistence Go tests","surfaces":[],"risk":"standard","cadence":"focused"},{"id":"reuse-ineligible","ac":["AC-PLATFORM-SQLITE-SNAPSHOT-001.4","AC-PLATFORM-SQLITE-SNAPSHOT-001.6","AC-PLATFORM-STARTUP-LIFECYCLE-001.7"],"owner":"02-reuse-backup","setup":"table: no receipt, malformed or path-like name, missing file, changed size, unreadable file, wrong database identity, exactly 24 hours old, future date","action":"provide with another version","expected":"new verified backup before migrations","check":"persistence Go tests","surfaces":[],"risk":"high","cadence":"early"},{"id":"reuse-shared-directory","ac":["AC-PLATFORM-SQLITE-SNAPSHOT-001.6"],"owner":"02-reuse-backup","setup":"shared backups directory contains old-name upgrade and pre-reset snapshots; the database receipt is expired","action":"run sequential version upgrades that each require a new verified snapshot","expected":"shared rotation removes older upgrade and pre-reset files and keeps two; maintenance snapshots use their own retention; a missing receipt file causes a new backup on the next upgrade","check":"persistence Go tests","surfaces":[],"risk":"high","cadence":"early"},{"id":"reuse-short-name-actions","ac":["AC-PLATFORM-SQLITE-SNAPSHOT-001.6"],"owner":"02-reuse-backup","setup":"short backup filename in Backups page at 1280px desktop and 393px phone widths","action":"measure the table viewport and hit each row action target","expected":"desktop actions stay inside the table viewport; phone table width stays below twice its viewport and the restore target opens its dialog by touch","check":"managed desktop and phone Playwright for Backups actions and geometry","surfaces":["desktop","phone"],"risk":"high","cadence":"early"},{"id":"reuse-after-reset","ac":["AC-PLATFORM-SQLITE-SNAPSHOT-001.6"],"owner":"02-reuse-backup","setup":"receipt exists before Factory Reset","action":"reset user data then inspect kandev_meta","expected":"upgrade receipt is absent before user tables are dropped","check":"system/database Go tests","surfaces":[],"risk":"high","cadence":"early"},{"id":"reuse-retry","ac":["AC-PLATFORM-SQLITE-SNAPSHOT-001.6"],"owner":"02-reuse-backup","setup":"backup published, version never recorded, as after a failed migration","action":"provide again","expected":"original backup retained and reused","check":"persistence Go tests","surfaces":[],"risk":"standard","cadence":"focused"},{"id":"reuse-receipt-failure","ac":["AC-PLATFORM-SQLITE-SNAPSHOT-001.6"],"owner":"02-reuse-backup","setup":"receipt write rejected","action":"provide, then upgrade again","expected":"startup continues with a warning; next upgrade creates a backup","check":"persistence Go tests","surfaces":[],"risk":"standard","cadence":"focused"}]}
```

## Verification

Run the scenarios above with small temporary databases, never the user's database.

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/persistence -count=1)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/maintenance ./internal/system/database -count=1)
(cd apps/backend && go test -trimpath -tags fts5 -race ./internal/persistence/storeconformance -count=1)
(cd apps/backend && go run ./cmd/sqlguard ./internal)
bash scripts/lint-go-changed apps/backend/internal/maintenance/backup.go apps/backend/internal/persistence/provider.go apps/backend/internal/persistence/backup_reuse.go apps/backend/internal/persistence/backup_reuse_test.go apps/backend/internal/persistence/snapshot.go apps/backend/internal/persistence/snapshot_test.go apps/backend/internal/persistence/snapshot_version_test.go apps/backend/internal/persistence/snapshot_copy_test.go apps/backend/internal/persistence/snapshot_compare_test.go apps/backend/internal/system/backups/retention.go apps/backend/internal/system/database/reset.go apps/backend/internal/system/database/reset_test.go
pnpm --dir apps/web run i18n:check
(cd apps/web && pnpm e2e:run tests/system/backups-page.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/auth/mobile-system-data-storage-member-gating.spec.ts)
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
- `apps/web/e2e/tests/system/backups-page.spec.ts`
- `apps/web/e2e/tests/auth/mobile-system-data-storage-member-gating.spec.ts`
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
  },
  {
    "id": "reuse-recent",
    "revision": "local-dirty:0ca32a7a44a1e8c1a73512911a3a9a284527463b",
    "digest": "eeff492d2df5460b4cb08bc54bd239a2847b466e0df0c4848668dbbfdba14e99",
    "command": "go test -trimpath -tags fts5 ./internal/persistence ./internal/maintenance ./internal/system/database ./internal/system/backups -count=1",
    "observed": "The current persistence suite passed the recent-receipt case; it kept the same verified snapshot and receipt after later rows were written.",
    "evidence": [
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/verification-report.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/verification-report.txt": "82acf0f082c8eba0d151ceab439369e9a2d25eb8896eb885e6de036a3a56e31e"
    },
    "verdict": "pass",
    "resolution": "Refreshed on the corrected shared-retention candidate; the 24-hour time-only behavior and wording remain explicit.",
    "attempt": 4
  },
  {
    "id": "reuse-ineligible",
    "revision": "local-dirty:0ca32a7a44a1e8c1a73512911a3a9a284527463b",
    "digest": "eeff492d2df5460b4cb08bc54bd239a2847b466e0df0c4848668dbbfdba14e99",
    "command": "go test -trimpath -tags fts5 ./internal/persistence -count=1",
    "observed": "Missing, malformed, path-like, maintenance/pre-reset, changed-size, unreadable, wrong-database, expired and future receipts all caused a new verified snapshot in the current persistence suite.",
    "evidence": [
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/verification-report.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/verification-report.txt": "82acf0f082c8eba0d151ceab439369e9a2d25eb8896eb885e6de036a3a56e31e"
    },
    "verdict": "pass",
    "resolution": "Refreshed after restoring shared short-name rotation; eligibility still requires a valid database-local receipt and existing verified file.",
    "attempt": 4
  },
  {
    "id": "reuse-shared-directory",
    "revision": "local-dirty:0ca32a7a44a1e8c1a73512911a3a9a284527463b",
    "digest": "eeff492d2df5460b4cb08bc54bd239a2847b466e0df0c4848668dbbfdba14e99",
    "command": "go test -trimpath -tags fts5 ./internal/persistence ./internal/maintenance ./internal/system/database ./internal/system/backups -count=1; go test -trimpath -tags fts5 -v ./internal/persistence -run TestProvideUpgradeRotationPrunesLegacyAndPreResetBackups -count=1",
    "observed": "The exact regression passed: a directory seeded with two old-name upgrade snapshots and one pre-reset snapshot ended with exactly two upgrade/pre-reset files after three upgrades with expired receipts. Maintenance files kept their separate retention.",
    "evidence": [
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/verification-report.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/verification-report.txt": "82acf0f082c8eba0d151ceab439369e9a2d25eb8896eb885e6de036a3a56e31e"
    },
    "verdict": "pass",
    "resolution": "Replaced database-qualified names and scoped pruning with short legacy-format names and shared newest-two rotation; the reviewer’s pre-fix real-binary run had counts 2, 3, 4, 4.",
    "attempt": 3
  },
  {
    "id": "reuse-short-name-actions",
    "revision": "local-dirty:0ca32a7a44a1e8c1a73512911a3a9a284527463b",
    "digest": "73f1f07caed55027d4bb244eae0dff37bc6a7906df18500e11931e67cbf10ee5",
    "command": "pnpm e2e:run tests/system/backups-page.spec.ts",
    "observed": "The new desktop E2E stopped at its response assertion because ApiClient.rawRequest returns a Response whose ok field is boolean; no geometry assertion ran.",
    "evidence": [
      "/tmp/kandev-run.e2e.Wt910jdT.log"
    ],
    "sha256": {
      "/tmp/kandev-run.e2e.Wt910jdT.log": "3f11683a788cade4056eb25e7efdafbbdac41ef61209b2512193b74e3557ce28"
    },
    "verdict": "fail",
    "attempt": 1
  },
  {
    "id": "reuse-short-name-actions",
    "revision": "local-dirty:0ca32a7a44a1e8c1a73512911a3a9a284527463b",
    "digest": "eeff492d2df5460b4cb08bc54bd239a2847b466e0df0c4848668dbbfdba14e99",
    "command": "pnpm e2e:run tests/system/backups-page.spec.ts; pnpm e2e:run --project mobile-chrome tests/auth/mobile-system-data-storage-member-gating.spec.ts",
    "observed": "Desktop passed 4 tests with action boxes inside the 1280px viewport. Phone passed 2 tests; table width stayed within the 2x viewport bound, each 44px action target passed viewport hit testing, and touch restore opened then closed its dialog at 393px. Both captures were inspected.",
    "evidence": [
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/verification-report.txt",
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/backups-desktop.png",
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/backups-phone.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/verification-report.txt": "82acf0f082c8eba0d151ceab439369e9a2d25eb8896eb885e6de036a3a56e31e",
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/backups-desktop.png": "e68717f996a8f068fc209ca90469bb51ef2f698a443cb3152aa460b5918aa346",
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/backups-phone.png": "28592c48c30c0fc55ee8adbb90b846cd8f3c41db796f92ef17486b25a864a007"
    },
    "verdict": "pass",
    "resolution": "Changed the response assertion to check the boolean ok property, then reran desktop and phone E2E successfully with the short automatic-name fixture.",
    "review": {
      "desktop": {
        "capture": "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/backups-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "The short automatic backup name fits while all row actions remain inside the table viewport.",
        "visual_verdict": "pass",
        "visual": "At 1280px the backup name, kind, size, created time and all three actions are visible without sideways scrolling."
      },
      "phone": {
        "capture": "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/backups-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "The existing horizontal table scroll stays bounded and the action controls retain 44px touch targets.",
        "visual_verdict": "pass",
        "visual": "At Pixel 5 width the actions are visible at the table scroll end; touch restore opened and closed the confirmation dialog."
      }
    },
    "attempt": 2
  },
  {
    "id": "reuse-after-reset",
    "revision": "local-dirty:0ca32a7a44a1e8c1a73512911a3a9a284527463b",
    "digest": "eeff492d2df5460b4cb08bc54bd239a2847b466e0df0c4848668dbbfdba14e99",
    "command": "go test -trimpath -tags fts5 ./internal/system/database -count=1",
    "observed": "Factory Reset removed the upgrade receipt before user tables were dropped in the current system/database package run.",
    "evidence": [
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/verification-report.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/verification-report.txt": "82acf0f082c8eba0d151ceab439369e9a2d25eb8896eb885e6de036a3a56e31e"
    },
    "verdict": "pass",
    "resolution": "Refreshed on the corrected shared-retention candidate; reset receipt invalidation remains green.",
    "attempt": 3
  },
  {
    "id": "reuse-retry",
    "revision": "local-dirty:0ca32a7a44a1e8c1a73512911a3a9a284527463b",
    "digest": "eeff492d2df5460b4cb08bc54bd239a2847b466e0df0c4848668dbbfdba14e99",
    "command": "go test -trimpath -tags fts5 ./internal/persistence -count=1",
    "observed": "The current persistence package run passed the startup retry case and reused the original published backup before recording the version.",
    "evidence": [
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/verification-report.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/verification-report.txt": "82acf0f082c8eba0d151ceab439369e9a2d25eb8896eb885e6de036a3a56e31e"
    },
    "verdict": "pass",
    "resolution": "Refreshed on the corrected shared-retention candidate; receipt retry behavior remains green.",
    "attempt": 4
  },
  {
    "id": "reuse-receipt-failure",
    "revision": "local-dirty:0ca32a7a44a1e8c1a73512911a3a9a284527463b",
    "digest": "eeff492d2df5460b4cb08bc54bd239a2847b466e0df0c4848668dbbfdba14e99",
    "command": "go test -trimpath -tags fts5 ./internal/persistence -count=1",
    "observed": "The current persistence package run passed the receipt-write failure case; startup logged the failure without aborting and a later upgrade created a new verified backup.",
    "evidence": [
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/verification-report.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/verification-report.txt": "82acf0f082c8eba0d151ceab439369e9a2d25eb8896eb885e6de036a3a56e31e"
    },
    "verdict": "pass",
    "resolution": "Refreshed on the corrected shared-retention candidate; receipt failures remain non-fatal and recover on the next upgrade.",
    "attempt": 4
  },
  {
    "id": "reuse-recent",
    "revision": "local-dirty:4da763b0d8a5c32ab337ee2f3a3f0f8457c0e0e9",
    "digest": "de76b0404c261117e336a22597921b0598f38f1d42aea1815893b64190872f14",
    "command": "go test -trimpath -tags fts5 ./internal/persistence ./internal/maintenance ./internal/system/database ./internal/system/backups -count=1",
    "observed": "The current persistence suite passed the recent-receipt case; it kept the same verified snapshot and receipt after later rows were written.",
    "evidence": [
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/verification-report.txt",
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/operations-merge-validation.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/verification-report.txt": "82acf0f082c8eba0d151ceab439369e9a2d25eb8896eb885e6de036a3a56e31e",
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/operations-merge-validation.txt": "1d3a51d6603b736a0dffc575e0a1b9244ebc21db1244b90a0eff3baffa3b8bb4"
    },
    "verdict": "pass",
    "resolution": "Refreshed after merging the latest operations-guide updates from main; the 24-hour time-only behavior and wording remain explicit.",
    "attempt": 5
  },
  {
    "id": "reuse-ineligible",
    "revision": "local-dirty:4da763b0d8a5c32ab337ee2f3a3f0f8457c0e0e9",
    "digest": "de76b0404c261117e336a22597921b0598f38f1d42aea1815893b64190872f14",
    "command": "go test -trimpath -tags fts5 ./internal/persistence -count=1",
    "observed": "Missing, malformed, path-like, maintenance/pre-reset, changed-size, unreadable, wrong-database, expired and future receipts all caused a new verified snapshot in the current persistence suite.",
    "evidence": [
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/verification-report.txt",
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/operations-merge-validation.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/verification-report.txt": "82acf0f082c8eba0d151ceab439369e9a2d25eb8896eb885e6de036a3a56e31e",
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/operations-merge-validation.txt": "1d3a51d6603b736a0dffc575e0a1b9244ebc21db1244b90a0eff3baffa3b8bb4"
    },
    "verdict": "pass",
    "resolution": "Refreshed after merging the latest operations-guide updates from main; eligibility still requires a valid database-local receipt and existing verified file.",
    "attempt": 5
  },
  {
    "id": "reuse-shared-directory",
    "revision": "local-dirty:4da763b0d8a5c32ab337ee2f3a3f0f8457c0e0e9",
    "digest": "de76b0404c261117e336a22597921b0598f38f1d42aea1815893b64190872f14",
    "command": "go test -trimpath -tags fts5 ./internal/persistence ./internal/maintenance ./internal/system/database ./internal/system/backups -count=1; go test -trimpath -tags fts5 -v ./internal/persistence -run TestProvideUpgradeRotationPrunesLegacyAndPreResetBackups -count=1",
    "observed": "The exact regression passed: a directory seeded with two old-name upgrade snapshots and one pre-reset snapshot ended with exactly two upgrade/pre-reset files after three upgrades with expired receipts. Maintenance files kept their separate retention.",
    "evidence": [
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/verification-report.txt",
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/operations-merge-validation.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/verification-report.txt": "82acf0f082c8eba0d151ceab439369e9a2d25eb8896eb885e6de036a3a56e31e",
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/operations-merge-validation.txt": "1d3a51d6603b736a0dffc575e0a1b9244ebc21db1244b90a0eff3baffa3b8bb4"
    },
    "verdict": "pass",
    "resolution": "Short legacy-format names and shared newest-two rotation are retained. The reviewer’s pre-fix real-binary run had counts 2, 3, 4, 4; current test finishes at two.",
    "attempt": 4
  },
  {
    "id": "reuse-short-name-actions",
    "revision": "local-dirty:4da763b0d8a5c32ab337ee2f3a3f0f8457c0e0e9",
    "digest": "de76b0404c261117e336a22597921b0598f38f1d42aea1815893b64190872f14",
    "command": "pnpm e2e:run tests/system/backups-page.spec.ts; pnpm e2e:run --project mobile-chrome tests/auth/mobile-system-data-storage-member-gating.spec.ts",
    "observed": "Desktop passed 4 tests with action boxes inside the 1280px viewport. Phone passed 2 tests; table width stayed within the 2x viewport bound, each 44px action target passed viewport hit testing, and touch restore opened then closed its dialog at 393px. Both captures were inspected.",
    "evidence": [
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/verification-report.txt",
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/operations-merge-validation.txt",
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/backups-desktop.png",
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/backups-phone.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/verification-report.txt": "82acf0f082c8eba0d151ceab439369e9a2d25eb8896eb885e6de036a3a56e31e",
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/operations-merge-validation.txt": "1d3a51d6603b736a0dffc575e0a1b9244ebc21db1244b90a0eff3baffa3b8bb4",
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/backups-desktop.png": "e68717f996a8f068fc209ca90469bb51ef2f698a443cb3152aa460b5918aa346",
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/backups-phone.png": "28592c48c30c0fc55ee8adbb90b846cd8f3c41db796f92ef17486b25a864a007"
    },
    "verdict": "pass",
    "resolution": "Refreshed after the operations-guide merge; the E2E code and captures are unchanged, and the short automatic-name fixture still passes on both surfaces.",
    "review": {
      "desktop": {
        "capture": "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/backups-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "The short automatic backup name fits while all row actions remain inside the table viewport.",
        "visual_verdict": "pass",
        "visual": "At 1280px the backup name, kind, size, created time and all three actions are visible without sideways scrolling."
      },
      "phone": {
        "capture": "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/backups-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "The existing horizontal table scroll stays bounded and the action controls retain 44px touch targets.",
        "visual_verdict": "pass",
        "visual": "At Pixel 5 width the actions are visible at the table scroll end; touch restore opened and closed the confirmation dialog."
      }
    },
    "attempt": 3
  },
  {
    "id": "reuse-after-reset",
    "revision": "local-dirty:4da763b0d8a5c32ab337ee2f3a3f0f8457c0e0e9",
    "digest": "de76b0404c261117e336a22597921b0598f38f1d42aea1815893b64190872f14",
    "command": "go test -trimpath -tags fts5 ./internal/system/database -count=1",
    "observed": "Factory Reset removed the upgrade receipt before user tables were dropped in the current system/database package run.",
    "evidence": [
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/verification-report.txt",
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/operations-merge-validation.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/verification-report.txt": "82acf0f082c8eba0d151ceab439369e9a2d25eb8896eb885e6de036a3a56e31e",
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/operations-merge-validation.txt": "1d3a51d6603b736a0dffc575e0a1b9244ebc21db1244b90a0eff3baffa3b8bb4"
    },
    "verdict": "pass",
    "resolution": "Refreshed after merging the latest operations-guide updates from main; reset receipt invalidation remains green.",
    "attempt": 4
  },
  {
    "id": "reuse-retry",
    "revision": "local-dirty:4da763b0d8a5c32ab337ee2f3a3f0f8457c0e0e9",
    "digest": "de76b0404c261117e336a22597921b0598f38f1d42aea1815893b64190872f14",
    "command": "go test -trimpath -tags fts5 ./internal/persistence -count=1",
    "observed": "The current persistence package run passed the startup retry case and reused the original published backup before recording the version.",
    "evidence": [
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/verification-report.txt",
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/operations-merge-validation.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/verification-report.txt": "82acf0f082c8eba0d151ceab439369e9a2d25eb8896eb885e6de036a3a56e31e",
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/operations-merge-validation.txt": "1d3a51d6603b736a0dffc575e0a1b9244ebc21db1244b90a0eff3baffa3b8bb4"
    },
    "verdict": "pass",
    "resolution": "Refreshed after merging the latest operations-guide updates from main; receipt retry behavior remains green.",
    "attempt": 5
  },
  {
    "id": "reuse-receipt-failure",
    "revision": "local-dirty:4da763b0d8a5c32ab337ee2f3a3f0f8457c0e0e9",
    "digest": "de76b0404c261117e336a22597921b0598f38f1d42aea1815893b64190872f14",
    "command": "go test -trimpath -tags fts5 ./internal/persistence -count=1",
    "observed": "The current persistence package run passed the receipt-write failure case; startup logged the failure without aborting and a later upgrade created a new verified backup.",
    "evidence": [
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/verification-report.txt",
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/operations-merge-validation.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/verification-report.txt": "82acf0f082c8eba0d151ceab439369e9a2d25eb8896eb885e6de036a3a56e31e",
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/operations-merge-validation.txt": "1d3a51d6603b736a0dffc575e0a1b9244ebc21db1244b90a0eff3baffa3b8bb4"
    },
    "verdict": "pass",
    "resolution": "Refreshed after merging the latest operations-guide updates from main; receipt failures remain non-fatal and recover on the next upgrade.",
    "attempt": 5
  },
  {
    "id": "reuse-recent",
    "revision": "local-dirty:c6b3633d05a6",
    "digest": "303ae0c0d1b8a16bbaba3f061205dd37c0bd197799d0251dae743d66512a031c",
    "command": "go test -trimpath -tags fts5 ./internal/persistence ./internal/maintenance ./internal/system/database ./internal/system/backups -count=1; public-doc and specification validators",
    "observed": "The recent-receipt persistence test passed on the unchanged backend; public documentation and specification validators passed after the operations guide conflict was isolated.",
    "evidence": [
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/verification-report.txt",
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/operations-doc-final.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/verification-report.txt": "82acf0f082c8eba0d151ceab439369e9a2d25eb8896eb885e6de036a3a56e31e",
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/operations-doc-final.txt": "e239cb6bb2052bcf28f5e75809d28e100bb3ebbde6381ac23760ce5df82687c1"
    },
    "verdict": "pass",
    "resolution": "Refreshed for the final operations-guide source; the branch leaves main’s updated cleanup summary untouched and keeps the approved 24-hour explanation in the upgrade sections.",
    "attempt": 6
  },
  {
    "id": "reuse-ineligible",
    "revision": "local-dirty:c6b3633d05a6",
    "digest": "303ae0c0d1b8a16bbaba3f061205dd37c0bd197799d0251dae743d66512a031c",
    "command": "go test -trimpath -tags fts5 ./internal/persistence -count=1; public-doc and specification validators",
    "observed": "The persistence eligibility suite passed; the guide validation also passed with shared upgrade/pre-reset retention and a distinct maintenance policy.",
    "evidence": [
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/verification-report.txt",
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/operations-doc-final.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/verification-report.txt": "82acf0f082c8eba0d151ceab439369e9a2d25eb8896eb885e6de036a3a56e31e",
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/operations-doc-final.txt": "e239cb6bb2052bcf28f5e75809d28e100bb3ebbde6381ac23760ce5df82687c1"
    },
    "verdict": "pass",
    "resolution": "Refreshed for the final operations-guide source; ineligible receipts still create a verified snapshot.",
    "attempt": 6
  },
  {
    "id": "reuse-shared-directory",
    "revision": "local-dirty:c6b3633d05a6",
    "digest": "303ae0c0d1b8a16bbaba3f061205dd37c0bd197799d0251dae743d66512a031c",
    "command": "go test -trimpath -tags fts5 -v ./internal/persistence -run TestProvideUpgradeRotationPrunesLegacyAndPreResetBackups -count=1; public-doc and specification validators",
    "observed": "The exact rotation regression passed with old-name and pre-reset files present, leaving exactly two; the guide validators passed with that shared policy documented.",
    "evidence": [
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/verification-report.txt",
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/operations-doc-final.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/verification-report.txt": "82acf0f082c8eba0d151ceab439369e9a2d25eb8896eb885e6de036a3a56e31e",
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/operations-doc-final.txt": "e239cb6bb2052bcf28f5e75809d28e100bb3ebbde6381ac23760ce5df82687c1"
    },
    "verdict": "pass",
    "resolution": "Refreshed for the final operations-guide source. The CodeRabbit shared-directory concern remains an accepted, rarer behavior: a removed selected file invalidates its database-local receipt and its next upgrade creates a new verified snapshot.",
    "attempt": 5
  },
  {
    "id": "reuse-short-name-actions",
    "revision": "local-dirty:c6b3633d05a6",
    "digest": "303ae0c0d1b8a16bbaba3f061205dd37c0bd197799d0251dae743d66512a031c",
    "command": "pnpm e2e:run tests/system/backups-page.spec.ts; pnpm e2e:run --project mobile-chrome tests/auth/mobile-system-data-storage-member-gating.spec.ts; public-doc and specification validators",
    "observed": "The desktop and phone E2E proof remains valid because this update only adjusts documentation merge scope; docs validators passed on the final source.",
    "evidence": [
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/verification-report.txt",
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/operations-doc-final.txt",
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/backups-desktop.png",
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/backups-phone.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/verification-report.txt": "82acf0f082c8eba0d151ceab439369e9a2d25eb8896eb885e6de036a3a56e31e",
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/operations-doc-final.txt": "e239cb6bb2052bcf28f5e75809d28e100bb3ebbde6381ac23760ce5df82687c1",
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/backups-desktop.png": "e68717f996a8f068fc209ca90469bb51ef2f698a443cb3152aa460b5918aa346",
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/backups-phone.png": "28592c48c30c0fc55ee8adbb90b846cd8f3c41db796f92ef17486b25a864a007"
    },
    "verdict": "pass",
    "resolution": "The source change only restores the latest-main cleanup paragraph to an untouched base region; the short-name UI tests and captures are unchanged.",
    "review": {
      "desktop": {
        "capture": "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/backups-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "The short automatic backup name fits while all row actions remain inside the table viewport.",
        "visual_verdict": "pass",
        "visual": "At 1280px the backup name, kind, size, created time and all three actions are visible without sideways scrolling."
      },
      "phone": {
        "capture": "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/backups-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "The existing horizontal table scroll stays bounded and the action controls retain 44px touch targets.",
        "visual_verdict": "pass",
        "visual": "At Pixel 5 width the actions are visible at the table scroll end; touch restore opened and closed the confirmation dialog."
      }
    },
    "attempt": 4
  },
  {
    "id": "reuse-after-reset",
    "revision": "local-dirty:c6b3633d05a6",
    "digest": "303ae0c0d1b8a16bbaba3f061205dd37c0bd197799d0251dae743d66512a031c",
    "command": "go test -trimpath -tags fts5 ./internal/system/database -count=1; public-doc and specification validators",
    "observed": "Factory Reset receipt invalidation passed in the unchanged system/database test run; documentation and specification checks pass.",
    "evidence": [
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/verification-report.txt",
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/operations-doc-final.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/verification-report.txt": "82acf0f082c8eba0d151ceab439369e9a2d25eb8896eb885e6de036a3a56e31e",
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/operations-doc-final.txt": "e239cb6bb2052bcf28f5e75809d28e100bb3ebbde6381ac23760ce5df82687c1"
    },
    "verdict": "pass",
    "resolution": "Refreshed for the final operations-guide source; reset receipt invalidation is unaffected.",
    "attempt": 5
  },
  {
    "id": "reuse-retry",
    "revision": "local-dirty:c6b3633d05a6",
    "digest": "303ae0c0d1b8a16bbaba3f061205dd37c0bd197799d0251dae743d66512a031c",
    "command": "go test -trimpath -tags fts5 ./internal/persistence -count=1; public-doc and specification validators",
    "observed": "The retry behavior passed in the current persistence suite; the final guide validation also passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/verification-report.txt",
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/operations-doc-final.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/verification-report.txt": "82acf0f082c8eba0d151ceab439369e9a2d25eb8896eb885e6de036a3a56e31e",
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/operations-doc-final.txt": "e239cb6bb2052bcf28f5e75809d28e100bb3ebbde6381ac23760ce5df82687c1"
    },
    "verdict": "pass",
    "resolution": "Refreshed for the final operations-guide source; retry behavior is unchanged.",
    "attempt": 6
  },
  {
    "id": "reuse-receipt-failure",
    "revision": "local-dirty:c6b3633d05a6",
    "digest": "303ae0c0d1b8a16bbaba3f061205dd37c0bd197799d0251dae743d66512a031c",
    "command": "go test -trimpath -tags fts5 ./internal/persistence -count=1; public-doc and specification validators",
    "observed": "The receipt-write failure test passed in the current persistence suite; startup continues and the next upgrade can create a new verified backup.",
    "evidence": [
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/verification-report.txt",
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/operations-doc-final.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/verification-report.txt": "82acf0f082c8eba0d151ceab439369e9a2d25eb8896eb885e6de036a3a56e31e",
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/operations-doc-final.txt": "e239cb6bb2052bcf28f5e75809d28e100bb3ebbde6381ac23760ce5df82687c1"
    },
    "verdict": "pass",
    "resolution": "Refreshed for the final operations-guide source; receipt failure behavior is unchanged.",
    "attempt": 6
  },
  {
    "id": "reuse-recent",
    "attempt": 7,
    "revision": "local-dirty:37fbd7f1725e",
    "digest": "7a0eb092ca7ed5c4faf8d17f91b5e666daba5972ae4537b7c81ab6d84e8293c1",
    "command": "Verification block: backend persistence/reset, race, lint, SQL, i18n, documentation, and specification checks.",
    "observed": "Persistence tests passed the recent-backup reuse case; the original verified backup and receipt were retained across the next version change.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6363-rebase-20261228/verification-report.md"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6363-rebase-20261228/verification-report.md": "ddba0edc98acd91d75e715058ae6744259d819f7fcb17aae985a68b3b09833d9"
    },
    "verdict": "pass",
    "resolution": "Refreshed stale evidence after the rebase onto origin/main; all declared Implement checks passed."
  },
  {
    "id": "reuse-ineligible",
    "attempt": 7,
    "revision": "local-dirty:37fbd7f1725e",
    "digest": "7a0eb092ca7ed5c4faf8d17f91b5e666daba5972ae4537b7c81ab6d84e8293c1",
    "command": "Verification block: backend persistence/reset, race, lint, SQL, i18n, documentation, and specification checks.",
    "observed": "Persistence tests passed the ineligible-receipt cases; unusable receipt states trigger a new verified backup. A separate symlink-receipt probe also rejected the linked file as backup_not_regular.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6363-rebase-20261228/verification-report.md"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6363-rebase-20261228/verification-report.md": "ddba0edc98acd91d75e715058ae6744259d819f7fcb17aae985a68b3b09833d9"
    },
    "verdict": "pass",
    "resolution": "Refreshed stale evidence after the rebase onto origin/main; all declared Implement checks passed."
  },
  {
    "id": "reuse-shared-directory",
    "attempt": 6,
    "revision": "local-dirty:37fbd7f1725e",
    "digest": "7a0eb092ca7ed5c4faf8d17f91b5e666daba5972ae4537b7c81ab6d84e8293c1",
    "command": "Verification block: backend persistence/reset, race, lint, SQL, i18n, documentation, and specification checks.",
    "observed": "Persistence, maintenance, and reset tests passed shared-directory rotation and retention cases.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6363-rebase-20261228/verification-report.md"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6363-rebase-20261228/verification-report.md": "ddba0edc98acd91d75e715058ae6744259d819f7fcb17aae985a68b3b09833d9"
    },
    "verdict": "pass",
    "resolution": "Refreshed stale evidence after the rebase onto origin/main; all declared Implement checks passed."
  },
  {
    "id": "reuse-short-name-actions",
    "attempt": 5,
    "revision": "local-dirty:37fbd7f1725e",
    "digest": "7a0eb092ca7ed5c4faf8d17f91b5e666daba5972ae4537b7c81ab6d84e8293c1",
    "command": "Verification block: desktop Backups E2E and mobile member-gating E2E.",
    "observed": "Desktop Backups E2E passed 4/4; phone E2E passed 2/2, including short-name bounds, 44px actions, and touch restore.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6363-rebase-20261228/verification-report.md"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6363-rebase-20261228/verification-report.md": "ddba0edc98acd91d75e715058ae6744259d819f7fcb17aae985a68b3b09833d9",
      "/root/.cache/kdev-control/runs/pr6363-rebase-20261228/backups-desktop.png": "f093e9199de74045f003b685d01adb49ca949531ab0e10f65f9d4fd4818abbb1",
      "/root/.cache/kdev-control/runs/pr6363-rebase-20261228/backups-phone.png": "67b170ecb2d4075a5233e1367041e7db9ce0b354243d0fa6682d8e89dafb457c"
    },
    "verdict": "pass",
    "resolution": "Refreshed stale evidence after the rebase onto origin/main; all declared Implement checks passed.",
    "proof_environment": "local_simulated",
    "simulated_provider": true,
    "review": {
      "desktop": {
        "capture": "/root/.cache/kdev-control/runs/pr6363-rebase-20261228/backups-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "At 1280×720 on Settings → Data & Logs → Backups, the automatic row exposes its short name and download, restore, and delete actions without extra navigation. The explanation and create action are easy to find.",
        "visual_verdict": "pass",
        "visual": "The short filename stays on one row; action icons fit inside the table edge and align under Actions. The card and table remain unclipped with clear heading hierarchy."
      },
      "phone": {
        "capture": "/root/.cache/kdev-control/runs/pr6363-rebase-20261228/backups-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "At 393×851, the create action and backup row are reachable. The table keeps its existing bounded horizontal scroll, and tapping Restore opens a dialog that can be cancelled.",
        "visual_verdict": "pass",
        "visual": "The explanation wraps within the card, and the 44px action targets remain visible without overlap or clipping. The name column can be reached with horizontal scroll while actions stay available."
      }
    }
  },
  {
    "id": "reuse-after-reset",
    "attempt": 6,
    "revision": "local-dirty:37fbd7f1725e",
    "digest": "7a0eb092ca7ed5c4faf8d17f91b5e666daba5972ae4537b7c81ab6d84e8293c1",
    "command": "Verification block: backend persistence/reset, race, lint, SQL, i18n, documentation, and specification checks.",
    "observed": "Maintenance and system/database tests passed receipt invalidation during Factory Reset.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6363-rebase-20261228/verification-report.md"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6363-rebase-20261228/verification-report.md": "ddba0edc98acd91d75e715058ae6744259d819f7fcb17aae985a68b3b09833d9"
    },
    "verdict": "pass",
    "resolution": "Refreshed stale evidence after the rebase onto origin/main; all declared Implement checks passed."
  },
  {
    "id": "reuse-retry",
    "attempt": 7,
    "revision": "local-dirty:37fbd7f1725e",
    "digest": "7a0eb092ca7ed5c4faf8d17f91b5e666daba5972ae4537b7c81ab6d84e8293c1",
    "command": "Verification block: backend persistence/reset, race, lint, SQL, i18n, documentation, and specification checks.",
    "observed": "Persistence tests passed retry reuse before version recording.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6363-rebase-20261228/verification-report.md"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6363-rebase-20261228/verification-report.md": "ddba0edc98acd91d75e715058ae6744259d819f7fcb17aae985a68b3b09833d9"
    },
    "verdict": "pass",
    "resolution": "Refreshed stale evidence after the rebase onto origin/main; all declared Implement checks passed."
  },
  {
    "id": "reuse-receipt-failure",
    "attempt": 7,
    "revision": "local-dirty:37fbd7f1725e",
    "digest": "7a0eb092ca7ed5c4faf8d17f91b5e666daba5972ae4537b7c81ab6d84e8293c1",
    "command": "Verification block: backend persistence/reset, race, lint, SQL, i18n, documentation, and specification checks.",
    "observed": "Persistence tests passed non-fatal receipt-write failure and new-backup recovery.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6363-rebase-20261228/verification-report.md"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6363-rebase-20261228/verification-report.md": "ddba0edc98acd91d75e715058ae6744259d819f7fcb17aae985a68b3b09833d9"
    },
    "verdict": "pass",
    "resolution": "Refreshed stale evidence after the rebase onto origin/main; all declared Implement checks passed."
  },
  {
    "id": "reuse-recent",
    "attempt": 8,
    "revision": "local-dirty:98992c23028b",
    "digest": "5a369c1bc3549a67ce1ebff0c563730ea0f86400df15cb4ab062d107185b5b1a",
    "command": "Verification block: backend checks.",
    "observed": "Persistence tests passed recent backup reuse; the original verified backup and receipt stayed unchanged.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6363-rebase-c2df-20261228/verification-report.md"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6363-rebase-c2df-20261228/verification-report.md": "8dd396757b88855020173d9ac899240e356f9f35352bab3521c353a30d41d0cf"
    },
    "verdict": "pass",
    "resolution": "Rechecked after rebase."
  },
  {
    "id": "reuse-ineligible",
    "attempt": 8,
    "revision": "local-dirty:98992c23028b",
    "digest": "5a369c1bc3549a67ce1ebff0c563730ea0f86400df15cb4ab062d107185b5b1a",
    "command": "Verification block: backend checks.",
    "observed": "Persistence tests passed ineligible receipts; a matching-size symlink receipt was rejected as backup_not_regular.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6363-rebase-c2df-20261228/verification-report.md"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6363-rebase-c2df-20261228/verification-report.md": "8dd396757b88855020173d9ac899240e356f9f35352bab3521c353a30d41d0cf"
    },
    "verdict": "pass",
    "resolution": "Rechecked after rebase."
  },
  {
    "id": "reuse-shared-directory",
    "attempt": 7,
    "revision": "local-dirty:98992c23028b",
    "digest": "5a369c1bc3549a67ce1ebff0c563730ea0f86400df15cb4ab062d107185b5b1a",
    "command": "Verification block: backend checks.",
    "observed": "Persistence, maintenance, and reset tests passed shared-directory rotation and retention.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6363-rebase-c2df-20261228/verification-report.md"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6363-rebase-c2df-20261228/verification-report.md": "8dd396757b88855020173d9ac899240e356f9f35352bab3521c353a30d41d0cf"
    },
    "verdict": "pass",
    "resolution": "Rechecked after rebase."
  },
  {
    "id": "reuse-short-name-actions",
    "attempt": 6,
    "revision": "local-dirty:98992c23028b",
    "digest": "5a369c1bc3549a67ce1ebff0c563730ea0f86400df15cb4ab062d107185b5b1a",
    "command": "Verification block: desktop and phone E2E.",
    "observed": "Desktop E2E passed 4/4 and phone E2E passed 2/2; short-name bounds, 44px actions, and touch restore passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6363-rebase-c2df-20261228/verification-report.md"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6363-rebase-c2df-20261228/verification-report.md": "8dd396757b88855020173d9ac899240e356f9f35352bab3521c353a30d41d0cf",
      "/root/.cache/kdev-control/runs/pr6363-rebase-c2df-20261228/backups-desktop.png": "bdce343e57ec89a6aa95090430cf057e1483a456f117adcf1ef0e3c015cf9812",
      "/root/.cache/kdev-control/runs/pr6363-rebase-c2df-20261228/backups-phone.png": "60cd73a9df9caa16ec974a6253df404427393cb9f0f0aeb0a8b0a98855c37735"
    },
    "verdict": "pass",
    "resolution": "Rechecked after rebase.",
    "proof_environment": "local_simulated",
    "simulated_provider": true,
    "review": {
      "desktop": {
        "capture": "/root/.cache/kdev-control/runs/pr6363-rebase-c2df-20261228/backups-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "At 1280×720 on Settings → Data & Logs → Backups, the automatic row exposes its short name and three actions without extra navigation.",
        "visual_verdict": "pass",
        "visual": "The filename fits one row; actions stay inside the table edge under Actions. The card and row are unclipped."
      },
      "phone": {
        "capture": "/root/.cache/kdev-control/runs/pr6363-rebase-c2df-20261228/backups-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "At 393×851, the create action and row are reachable. Bounded horizontal scroll preserves action access; touch Restore opens a cancellable dialog.",
        "visual_verdict": "pass",
        "visual": "The explanation wraps inside the card; 44px actions remain visible without overlap or clipping. The name column is reachable by horizontal scroll."
      }
    }
  },
  {
    "id": "reuse-after-reset",
    "attempt": 7,
    "revision": "local-dirty:98992c23028b",
    "digest": "5a369c1bc3549a67ce1ebff0c563730ea0f86400df15cb4ab062d107185b5b1a",
    "command": "Verification block: backend checks.",
    "observed": "Maintenance and system/database tests passed receipt invalidation during Factory Reset.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6363-rebase-c2df-20261228/verification-report.md"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6363-rebase-c2df-20261228/verification-report.md": "8dd396757b88855020173d9ac899240e356f9f35352bab3521c353a30d41d0cf"
    },
    "verdict": "pass",
    "resolution": "Rechecked after rebase."
  },
  {
    "id": "reuse-retry",
    "attempt": 8,
    "revision": "local-dirty:98992c23028b",
    "digest": "5a369c1bc3549a67ce1ebff0c563730ea0f86400df15cb4ab062d107185b5b1a",
    "command": "Verification block: backend checks.",
    "observed": "Persistence tests passed retry reuse before version recording.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6363-rebase-c2df-20261228/verification-report.md"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6363-rebase-c2df-20261228/verification-report.md": "8dd396757b88855020173d9ac899240e356f9f35352bab3521c353a30d41d0cf"
    },
    "verdict": "pass",
    "resolution": "Rechecked after rebase."
  },
  {
    "id": "reuse-receipt-failure",
    "attempt": 8,
    "revision": "local-dirty:98992c23028b",
    "digest": "5a369c1bc3549a67ce1ebff0c563730ea0f86400df15cb4ab062d107185b5b1a",
    "command": "Verification block: backend checks.",
    "observed": "Persistence tests passed non-fatal receipt-write failure and new-backup recovery.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6363-rebase-c2df-20261228/verification-report.md"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6363-rebase-c2df-20261228/verification-report.md": "8dd396757b88855020173d9ac899240e356f9f35352bab3521c353a30d41d0cf"
    },
    "verdict": "pass",
    "resolution": "Rechecked after rebase."
  }
]
```
