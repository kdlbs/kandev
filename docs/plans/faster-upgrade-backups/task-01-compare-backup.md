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
- Source handle lifetime through every pool close path and error path.
- Copy and verification durations in the completion log.

## Out of scope

- Backup reuse, and every backup consumer other than the upgrade backup.

## Acceptance

- A faithful copy publishes without integrity_check. An altered or truncated copy fails startup before migrations and leaves no published backup.
- A busy checkpoint uses integrity_check instead.
- The source handle stays open until both connections close, then releases from the pool hook on cleanup and direct `pool.Close()` paths.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/cmd/mock-agent/SCENARIOS.md","apps/backend/cmd/mock-agent/main.go","apps/backend/cmd/mock-agent/provider_workload_test.go","apps/backend/internal/agent/agents/mock.go","apps/backend/internal/agent/runtime/lifecycle/manager_mcp_reconfiguration.go","apps/backend/internal/agent/runtime/lifecycle/manager_mcp_reconfiguration_test.go","apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_capacity_continuation.go","apps/backend/internal/agentctl/server/adapter/transport/acp/opencode_child_test.go","apps/backend/internal/db/pool.go","apps/backend/internal/db/sqlguard/exemptions.json","apps/backend/internal/persistence/pool_close_linux_test.go","apps/backend/internal/persistence/provider.go","apps/backend/internal/persistence/snapshot_compare.go","apps/backend/internal/persistence/snapshot_compare_locks_unix_test.go","apps/backend/internal/persistence/snapshot_compare_test.go","apps/backend/internal/persistence/snapshot_copy_test.go","apps/web/components/task/chat/message-list-native-scroll.ts","apps/web/components/task/chat/message-list-native.test.tsx","apps/web/e2e/helpers/session-route-admission.ts","apps/web/e2e/tests/chat/copilot-interrupted-tool-notice-helpers.ts","apps/web/e2e/tests/chat/panel-return.ts","apps/web/e2e/tests/task/change-workflow.spec.ts","apps/web/e2e/tests/task/create-task-workflow-agent-overrides.spec.ts","apps/web/e2e/tests/task/mobile-create-task-workflow-agent-overrides.spec.ts","apps/web/e2e/tests/task/task-workflow-agent-overrides-helpers.ts","apps/web/e2e/tests/workflow/workflow-agent-switch-helpers.ts","apps/web/e2e/tests/workflow/workflow-load-only-completion.helpers.ts","docs/decisions/2026-10-12-separate-sqlite-backups-from-compaction.md","docs/decisions/2026-12-28-faster-upgrade-backups.md"],"scenarios":[{"id":"compare-match","ac":["AC-PLATFORM-SQLITE-SNAPSHOT-001.3","AC-PLATFORM-SQLITE-SNAPSHOT-001.5"],"owner":"01-compare-backup","setup":"WAL database with committed rows and free pages","action":"provide with a new version","expected":"published copy opens; log reports compare","check":"persistence Go tests","surfaces":[],"risk":"standard","cadence":"focused"},{"id":"compare-mismatch","ac":["AC-PLATFORM-SQLITE-SNAPSHOT-001.3","AC-PLATFORM-SQLITE-SNAPSHOT-001.5","AC-PLATFORM-STARTUP-LIFECYCLE-001.7"],"owner":"01-compare-backup","setup":"valid staged copy with one changed data byte, then a truncated copy","action":"verify before publication","expected":"startup error; no published backup; source unchanged","check":"persistence Go tests","surfaces":[],"risk":"high","cadence":"early"},{"id":"compare-exemptions","ac":["AC-PLATFORM-SQLITE-SNAPSHOT-001.5"],"owner":"01-compare-backup","setup":"sparse files over 1 GiB that differ only in header counters or the lock-byte page; then a difference in the adjacent page","action":"compare","expected":"exempt differences pass; adjacent difference fails","check":"persistence Go tests","surfaces":[],"risk":"standard","cadence":"focused"},{"id":"compare-fallback","ac":["AC-PLATFORM-SQLITE-SNAPSHOT-001.5"],"owner":"01-compare-backup","setup":"second connection holds a read snapshot during checkpoint","action":"provide with a new version","expected":"integrity_check verifies the copy","check":"persistence Go tests","surfaces":[],"risk":"standard","cadence":"focused"},{"id":"compare-cancel","ac":["AC-PLATFORM-SQLITE-SNAPSHOT-001.5"],"owner":"01-compare-backup","setup":"context canceled between comparison blocks and before backup preparation","action":"compare and cancel backup creation","expected":"prompt error; owned staging removed","check":"persistence Go tests","surfaces":[],"risk":"standard","cadence":"focused"},{"id":"compare-locks","ac":["AC-PLATFORM-SQLITE-SNAPSHOT-001.5"],"owner":"01-compare-backup","setup":"source file lock held on a POSIX host while comparison returns its descriptor; then direct pool close","action":"probe from a child process while the pool is open and verify descriptor release after pool.Close()","expected":"lock remains blocked while the pool is open; descriptor closes only after both connection pools close","check":"persistence Go tests","surfaces":[],"risk":"high","cadence":"early"}]}
```

## CI follow-up for PR #6363

The rebased branch and main both failed the session continuity journeys.
Keep this correction separate from the backup comparison logic. A live mock
conversation must accept an endpoint refresh without replaying history.
Exercise fresh transport explicitly for load-only providers. Finish the initial
Backlog turn before reusing its conversation for Review. Preserve live child
jobs and provider-restored settings when reattachment would reset them.
Use the load-only profile for Copilot interruption tests so the pending
question is replayed before the warning on desktop and phone.

After the workflow and Chat updates on main, verify the model in the move
preview details and expand More options to skip an entry prompt. Test Chat
placement before paint during a panel return, including a missed message
that arrives before the history refresh finishes. Keep the one-pixel limit
and verify the reading position with follow paused and disabled.

Verify with the lifecycle workflow binding tests, mock provider tests and
the failed desktop, phone and container cases with retries disabled. Check
the Backups journeys on desktop and phone after rebuilding.

## Verification

Run the scenarios above with small temporary databases, never the user's database.

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/persistence -count=1)
bash scripts/lint-go-changed apps/backend/internal/db/pool.go apps/backend/internal/persistence/provider.go apps/backend/internal/persistence/pool_close_linux_test.go apps/backend/internal/persistence/snapshot_compare.go apps/backend/internal/persistence/snapshot_compare_test.go apps/backend/internal/persistence/snapshot_compare_locks_unix_test.go apps/backend/internal/persistence/snapshot_copy_test.go
(cd apps/backend && go run ./cmd/sqlguard ./internal)
```

## Files likely touched

- `apps/backend/internal/persistence/provider.go`
- `apps/backend/internal/db/pool.go`
- `apps/backend/internal/persistence/pool_close_linux_test.go`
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
  },
  {
    "id": "compare-match",
    "attempt": 3,
    "revision": "local-dirty:174b4ff44c006e9fdaa4463c4b7b233492b0a1aa",
    "digest": "370d427ec1f39b0d020f52918d45c8030d37e6e812d6954820ede9f4c4f28f61",
    "command": "go test -trimpath -tags fts5 ./internal/persistence -count=1; changed-file Go lint; go run ./cmd/sqlguard ./internal",
    "observed": "The current persistence suite passed; the matching source and published copy verified successfully.",
    "resolution": "Refreshed for the review correction candidate; the direct-close regression was red before the pool-owned hook and is green now.",
    "evidence": [
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/persistence.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/persistence.txt": "7ff190a8019cd80f30e63319b3c668516067ee5ff77f82353438cb8c0b8dabd7"
    },
    "verdict": "pass"
  },
  {
    "id": "compare-mismatch",
    "attempt": 3,
    "revision": "local-dirty:174b4ff44c006e9fdaa4463c4b7b233492b0a1aa",
    "digest": "370d427ec1f39b0d020f52918d45c8030d37e6e812d6954820ede9f4c4f28f61",
    "command": "go test -trimpath -tags fts5 ./internal/persistence -count=1; changed-file Go lint; go run ./cmd/sqlguard ./internal",
    "observed": "Changed data and a truncated staged copy were rejected before publication; source content remained unchanged.",
    "resolution": "Refreshed for the review correction candidate; the direct-close regression was red before the pool-owned hook and is green now.",
    "evidence": [
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/persistence.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/persistence.txt": "7ff190a8019cd80f30e63319b3c668516067ee5ff77f82353438cb8c0b8dabd7"
    },
    "verdict": "pass"
  },
  {
    "id": "compare-exemptions",
    "attempt": 3,
    "revision": "local-dirty:174b4ff44c006e9fdaa4463c4b7b233492b0a1aa",
    "digest": "370d427ec1f39b0d020f52918d45c8030d37e6e812d6954820ede9f4c4f28f61",
    "command": "go test -trimpath -tags fts5 ./internal/persistence -count=1; changed-file Go lint; go run ./cmd/sqlguard ./internal",
    "observed": "Sparse files over 1 GiB passed only for header counters and the lock-byte page; an adjacent-page difference failed.",
    "resolution": "Refreshed for the review correction candidate; the direct-close regression was red before the pool-owned hook and is green now.",
    "evidence": [
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/persistence.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/persistence.txt": "7ff190a8019cd80f30e63319b3c668516067ee5ff77f82353438cb8c0b8dabd7"
    },
    "verdict": "pass"
  },
  {
    "id": "compare-fallback",
    "attempt": 3,
    "revision": "local-dirty:174b4ff44c006e9fdaa4463c4b7b233492b0a1aa",
    "digest": "370d427ec1f39b0d020f52918d45c8030d37e6e812d6954820ede9f4c4f28f61",
    "command": "go test -trimpath -tags fts5 ./internal/persistence -count=1; changed-file Go lint; go run ./cmd/sqlguard ./internal",
    "observed": "A busy WAL checkpoint used full integrity_check verification for the backup.",
    "resolution": "Refreshed for the review correction candidate; the direct-close regression was red before the pool-owned hook and is green now.",
    "evidence": [
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/persistence.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/persistence.txt": "7ff190a8019cd80f30e63319b3c668516067ee5ff77f82353438cb8c0b8dabd7"
    },
    "verdict": "pass"
  },
  {
    "id": "compare-cancel",
    "attempt": 3,
    "revision": "local-dirty:174b4ff44c006e9fdaa4463c4b7b233492b0a1aa",
    "digest": "370d427ec1f39b0d020f52918d45c8030d37e6e812d6954820ede9f4c4f28f61",
    "command": "go test -trimpath -tags fts5 ./internal/persistence -count=1; changed-file Go lint; go run ./cmd/sqlguard ./internal",
    "observed": "Cancellation during comparison and before preparation returned promptly and removed owned staging.",
    "resolution": "Refreshed for the review correction candidate; the direct-close regression was red before the pool-owned hook and is green now.",
    "evidence": [
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/persistence.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/persistence.txt": "7ff190a8019cd80f30e63319b3c668516067ee5ff77f82353438cb8c0b8dabd7"
    },
    "verdict": "pass"
  },
  {
    "id": "compare-locks",
    "attempt": 3,
    "revision": "local-dirty:174b4ff44c006e9fdaa4463c4b7b233492b0a1aa",
    "digest": "370d427ec1f39b0d020f52918d45c8030d37e6e812d6954820ede9f4c4f28f61",
    "command": "go test -trimpath -tags fts5 ./internal/persistence -count=1; changed-file Go lint; go run ./cmd/sqlguard ./internal",
    "observed": "The Linux direct-pool-close regression passed: the comparison source descriptor was released by pool.Close(), after both SQLite connection pools closed. The separate lock test kept POSIX locks held while the descriptor remained open.",
    "resolution": "Refreshed for the review correction candidate; the direct-close regression was red before the pool-owned hook and is green now.",
    "evidence": [
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/persistence.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/persistence.txt": "7ff190a8019cd80f30e63319b3c668516067ee5ff77f82353438cb8c0b8dabd7"
    },
    "verdict": "pass"
  },
  {
    "id": "compare-match",
    "attempt": 4,
    "revision": "local-dirty:174b4ff44c006e9fdaa4463c4b7b233492b0a1aa",
    "digest": "e7fb33a317f2868fd563df54c28fd86490433ffedde28c919b7e5f4dc01be727",
    "command": "go test -trimpath -tags fts5 ./internal/persistence -count=1; go test -trimpath -tags fts5 ./internal/db -count=1; changed-file Go lint; go run ./cmd/sqlguard ./internal",
    "observed": "The current persistence suite passed; the matching WAL fixture published and opened a readable backup with comparison verification.",
    "resolution": "Refreshed on the review correction candidate after source-handle ownership and comparison changes; the affected packages and Go checks pass.",
    "evidence": [
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/persistence.txt",
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/db.txt",
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/go-validation.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/persistence.txt": "7ff190a8019cd80f30e63319b3c668516067ee5ff77f82353438cb8c0b8dabd7",
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/db.txt": "1ef3832f2e90677857520497edea1faae02d02920fac1bbaab75fba5ad9d5dd9",
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/go-validation.txt": "798877f0c3381df59262541b03a961ad90c7ba5aa2e301245b124b549a70173e"
    },
    "verdict": "pass"
  },
  {
    "id": "compare-mismatch",
    "attempt": 4,
    "revision": "local-dirty:174b4ff44c006e9fdaa4463c4b7b233492b0a1aa",
    "digest": "e7fb33a317f2868fd563df54c28fd86490433ffedde28c919b7e5f4dc01be727",
    "command": "go test -trimpath -tags fts5 ./internal/persistence -count=1; go test -trimpath -tags fts5 ./internal/db -count=1; changed-file Go lint; go run ./cmd/sqlguard ./internal",
    "observed": "Changed data and a truncated staged copy were rejected before publication; source content remained unchanged.",
    "resolution": "Refreshed on the review correction candidate after source-handle ownership and comparison changes; the affected packages and Go checks pass.",
    "evidence": [
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/persistence.txt",
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/db.txt",
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/go-validation.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/persistence.txt": "7ff190a8019cd80f30e63319b3c668516067ee5ff77f82353438cb8c0b8dabd7",
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/db.txt": "1ef3832f2e90677857520497edea1faae02d02920fac1bbaab75fba5ad9d5dd9",
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/go-validation.txt": "798877f0c3381df59262541b03a961ad90c7ba5aa2e301245b124b549a70173e"
    },
    "verdict": "pass"
  },
  {
    "id": "compare-exemptions",
    "attempt": 4,
    "revision": "local-dirty:174b4ff44c006e9fdaa4463c4b7b233492b0a1aa",
    "digest": "e7fb33a317f2868fd563df54c28fd86490433ffedde28c919b7e5f4dc01be727",
    "command": "go test -trimpath -tags fts5 ./internal/persistence -count=1; go test -trimpath -tags fts5 ./internal/db -count=1; changed-file Go lint; go run ./cmd/sqlguard ./internal",
    "observed": "Sparse files over 1 GiB passed only for header counters and the lock-byte page; an adjacent-page difference failed.",
    "resolution": "Refreshed on the review correction candidate after source-handle ownership and comparison changes; the affected packages and Go checks pass.",
    "evidence": [
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/persistence.txt",
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/db.txt",
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/go-validation.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/persistence.txt": "7ff190a8019cd80f30e63319b3c668516067ee5ff77f82353438cb8c0b8dabd7",
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/db.txt": "1ef3832f2e90677857520497edea1faae02d02920fac1bbaab75fba5ad9d5dd9",
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/go-validation.txt": "798877f0c3381df59262541b03a961ad90c7ba5aa2e301245b124b549a70173e"
    },
    "verdict": "pass"
  },
  {
    "id": "compare-fallback",
    "attempt": 4,
    "revision": "local-dirty:174b4ff44c006e9fdaa4463c4b7b233492b0a1aa",
    "digest": "e7fb33a317f2868fd563df54c28fd86490433ffedde28c919b7e5f4dc01be727",
    "command": "go test -trimpath -tags fts5 ./internal/persistence -count=1; go test -trimpath -tags fts5 ./internal/db -count=1; changed-file Go lint; go run ./cmd/sqlguard ./internal",
    "observed": "A busy WAL checkpoint used full integrity_check verification for the backup.",
    "resolution": "Refreshed on the review correction candidate after source-handle ownership and comparison changes; the affected packages and Go checks pass.",
    "evidence": [
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/persistence.txt",
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/db.txt",
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/go-validation.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/persistence.txt": "7ff190a8019cd80f30e63319b3c668516067ee5ff77f82353438cb8c0b8dabd7",
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/db.txt": "1ef3832f2e90677857520497edea1faae02d02920fac1bbaab75fba5ad9d5dd9",
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/go-validation.txt": "798877f0c3381df59262541b03a961ad90c7ba5aa2e301245b124b549a70173e"
    },
    "verdict": "pass"
  },
  {
    "id": "compare-cancel",
    "attempt": 4,
    "revision": "local-dirty:174b4ff44c006e9fdaa4463c4b7b233492b0a1aa",
    "digest": "e7fb33a317f2868fd563df54c28fd86490433ffedde28c919b7e5f4dc01be727",
    "command": "go test -trimpath -tags fts5 ./internal/persistence -count=1; go test -trimpath -tags fts5 ./internal/db -count=1; changed-file Go lint; go run ./cmd/sqlguard ./internal",
    "observed": "Cancellation during comparison and before preparation returned promptly and removed owned staging.",
    "resolution": "Refreshed on the review correction candidate after source-handle ownership and comparison changes; the affected packages and Go checks pass.",
    "evidence": [
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/persistence.txt",
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/db.txt",
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/go-validation.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/persistence.txt": "7ff190a8019cd80f30e63319b3c668516067ee5ff77f82353438cb8c0b8dabd7",
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/db.txt": "1ef3832f2e90677857520497edea1faae02d02920fac1bbaab75fba5ad9d5dd9",
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/go-validation.txt": "798877f0c3381df59262541b03a961ad90c7ba5aa2e301245b124b549a70173e"
    },
    "verdict": "pass"
  },
  {
    "id": "compare-locks",
    "attempt": 4,
    "revision": "local-dirty:174b4ff44c006e9fdaa4463c4b7b233492b0a1aa",
    "digest": "e7fb33a317f2868fd563df54c28fd86490433ffedde28c919b7e5f4dc01be727",
    "command": "go test -trimpath -tags fts5 ./internal/persistence -count=1; go test -trimpath -tags fts5 ./internal/db -count=1; changed-file Go lint; go run ./cmd/sqlguard ./internal",
    "observed": "The Linux direct-pool-close regression passed: pool.Close() released the retained comparison source descriptor after both SQLite connection pools closed; the lock test kept POSIX locks held while the descriptor remained open.",
    "resolution": "The direct-close regression failed before the pool-owned hook with one database descriptor still open; it passes after the fix and the existing POSIX lock test remains green.",
    "evidence": [
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/persistence.txt",
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/db.txt",
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/go-validation.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/persistence.txt": "7ff190a8019cd80f30e63319b3c668516067ee5ff77f82353438cb8c0b8dabd7",
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/db.txt": "1ef3832f2e90677857520497edea1faae02d02920fac1bbaab75fba5ad9d5dd9",
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix/go-validation.txt": "798877f0c3381df59262541b03a961ad90c7ba5aa2e301245b124b549a70173e"
    },
    "verdict": "pass"
  },
  {
    "id": "compare-match",
    "revision": "local-dirty:0ca32a7a44a1e8c1a73512911a3a9a284527463b",
    "digest": "98c4f88ed5b5b87f166c474255209183394cda64f1589c9a4f4ed34646c3f905",
    "command": "go test -trimpath -tags fts5 ./internal/persistence ./internal/maintenance ./internal/system/database ./internal/system/backups -count=1; go test -trimpath -tags fts5 -race ./internal/persistence/storeconformance -count=1; go test -trimpath -tags fts5 -v ./internal/persistence -run comparison and direct-close regressions -count=1; changed-file Go lint; go run ./cmd/sqlguard ./internal",
    "observed": "The current persistence suite and the targeted comparison tests passed; the matching WAL fixture published and opened a readable backup with comparison verification.",
    "evidence": [
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/verification-report.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/verification-report.txt": "82acf0f082c8eba0d151ceab439369e9a2d25eb8896eb885e6de036a3a56e31e"
    },
    "verdict": "pass",
    "resolution": "Refreshed on the corrected shared-retention candidate; current persistence, direct-close and lock regressions pass.",
    "attempt": 5
  },
  {
    "id": "compare-mismatch",
    "revision": "local-dirty:0ca32a7a44a1e8c1a73512911a3a9a284527463b",
    "digest": "98c4f88ed5b5b87f166c474255209183394cda64f1589c9a4f4ed34646c3f905",
    "command": "go test -trimpath -tags fts5 ./internal/persistence ./internal/maintenance ./internal/system/database ./internal/system/backups -count=1; go test -trimpath -tags fts5 -race ./internal/persistence/storeconformance -count=1; go test -trimpath -tags fts5 -v ./internal/persistence -run comparison and direct-close regressions -count=1; changed-file Go lint; go run ./cmd/sqlguard ./internal",
    "observed": "Changed data and a truncated staged copy were rejected before publication; source content remained unchanged.",
    "evidence": [
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/verification-report.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/verification-report.txt": "82acf0f082c8eba0d151ceab439369e9a2d25eb8896eb885e6de036a3a56e31e"
    },
    "verdict": "pass",
    "resolution": "Refreshed on the corrected shared-retention candidate; current persistence, direct-close and lock regressions pass.",
    "attempt": 5
  },
  {
    "id": "compare-exemptions",
    "revision": "local-dirty:0ca32a7a44a1e8c1a73512911a3a9a284527463b",
    "digest": "98c4f88ed5b5b87f166c474255209183394cda64f1589c9a4f4ed34646c3f905",
    "command": "go test -trimpath -tags fts5 ./internal/persistence ./internal/maintenance ./internal/system/database ./internal/system/backups -count=1; go test -trimpath -tags fts5 -race ./internal/persistence/storeconformance -count=1; go test -trimpath -tags fts5 -v ./internal/persistence -run comparison and direct-close regressions -count=1; changed-file Go lint; go run ./cmd/sqlguard ./internal",
    "observed": "Sparse files over 1 GiB passed only for header counters and the lock-byte page; an adjacent-page difference failed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/verification-report.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/verification-report.txt": "82acf0f082c8eba0d151ceab439369e9a2d25eb8896eb885e6de036a3a56e31e"
    },
    "verdict": "pass",
    "resolution": "Refreshed on the corrected shared-retention candidate; current persistence, direct-close and lock regressions pass.",
    "attempt": 5
  },
  {
    "id": "compare-fallback",
    "revision": "local-dirty:0ca32a7a44a1e8c1a73512911a3a9a284527463b",
    "digest": "98c4f88ed5b5b87f166c474255209183394cda64f1589c9a4f4ed34646c3f905",
    "command": "go test -trimpath -tags fts5 ./internal/persistence ./internal/maintenance ./internal/system/database ./internal/system/backups -count=1; go test -trimpath -tags fts5 -race ./internal/persistence/storeconformance -count=1; go test -trimpath -tags fts5 -v ./internal/persistence -run comparison and direct-close regressions -count=1; changed-file Go lint; go run ./cmd/sqlguard ./internal",
    "observed": "A busy WAL checkpoint used full integrity_check verification for the backup.",
    "evidence": [
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/verification-report.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/verification-report.txt": "82acf0f082c8eba0d151ceab439369e9a2d25eb8896eb885e6de036a3a56e31e"
    },
    "verdict": "pass",
    "resolution": "Refreshed on the corrected shared-retention candidate; current persistence, direct-close and lock regressions pass.",
    "attempt": 5
  },
  {
    "id": "compare-cancel",
    "revision": "local-dirty:0ca32a7a44a1e8c1a73512911a3a9a284527463b",
    "digest": "98c4f88ed5b5b87f166c474255209183394cda64f1589c9a4f4ed34646c3f905",
    "command": "go test -trimpath -tags fts5 ./internal/persistence ./internal/maintenance ./internal/system/database ./internal/system/backups -count=1; go test -trimpath -tags fts5 -race ./internal/persistence/storeconformance -count=1; go test -trimpath -tags fts5 -v ./internal/persistence -run comparison and direct-close regressions -count=1; changed-file Go lint; go run ./cmd/sqlguard ./internal",
    "observed": "Cancellation during comparison and before preparation returned promptly and removed owned staging.",
    "evidence": [
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/verification-report.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/verification-report.txt": "82acf0f082c8eba0d151ceab439369e9a2d25eb8896eb885e6de036a3a56e31e"
    },
    "verdict": "pass",
    "resolution": "Refreshed on the corrected shared-retention candidate; current persistence, direct-close and lock regressions pass.",
    "attempt": 5
  },
  {
    "id": "compare-locks",
    "revision": "local-dirty:0ca32a7a44a1e8c1a73512911a3a9a284527463b",
    "digest": "98c4f88ed5b5b87f166c474255209183394cda64f1589c9a4f4ed34646c3f905",
    "command": "go test -trimpath -tags fts5 ./internal/persistence ./internal/maintenance ./internal/system/database ./internal/system/backups -count=1; go test -trimpath -tags fts5 -race ./internal/persistence/storeconformance -count=1; go test -trimpath -tags fts5 -v ./internal/persistence -run comparison and direct-close regressions -count=1; changed-file Go lint; go run ./cmd/sqlguard ./internal",
    "observed": "The direct-pool-close regression passed: pool.Close() released the retained comparison source handle after both SQLite connection pools closed; the POSIX lock test remained green while the pool was open.",
    "evidence": [
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/verification-report.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/faster-upgrade-backups-8950c56b-review-fix-3/verification-report.txt": "82acf0f082c8eba0d151ceab439369e9a2d25eb8896eb885e6de036a3a56e31e"
    },
    "verdict": "pass",
    "resolution": "Refreshed on the corrected shared-retention candidate; current persistence, direct-close and lock regressions pass.",
    "attempt": 5
  },
  {
    "id": "compare-match",
    "revision": "local-dirty:d71d66bb50f124803ec16c13f6c035bbda96b54a",
    "digest": "aaca1bbae61f93d79fafa67c04750f7c8dcaaccdaf25dbd0176897c67952cc2e",
    "command": "go test -trimpath -tags fts5 -v ./internal/persistence ./internal/maintenance ./internal/system/database ./cmd/mock-agent -count=1",
    "observed": "The current persistence suite and the targeted comparison tests passed; the matching WAL fixture published and opened a readable backup with comparison verification.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6363-ci-recovery/proof.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6363-ci-recovery/proof.log": "9a0295e271716f3a9a97769feeb533fb634afb62874e949a4fca5ef53ac26c2b"
    },
    "verdict": "pass",
    "resolution": "Rechecked the comparison suite after rebasing and correcting session continuity in CI.",
    "attempt": 6
  },
  {
    "id": "compare-mismatch",
    "revision": "local-dirty:d71d66bb50f124803ec16c13f6c035bbda96b54a",
    "digest": "aaca1bbae61f93d79fafa67c04750f7c8dcaaccdaf25dbd0176897c67952cc2e",
    "command": "go test -trimpath -tags fts5 -v ./internal/persistence ./internal/maintenance ./internal/system/database ./cmd/mock-agent -count=1",
    "observed": "Changed data and a truncated staged copy were rejected before publication; source content remained unchanged.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6363-ci-recovery/proof.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6363-ci-recovery/proof.log": "9a0295e271716f3a9a97769feeb533fb634afb62874e949a4fca5ef53ac26c2b"
    },
    "verdict": "pass",
    "resolution": "Rechecked the comparison suite after rebasing and correcting session continuity in CI.",
    "attempt": 6
  },
  {
    "id": "compare-exemptions",
    "revision": "local-dirty:d71d66bb50f124803ec16c13f6c035bbda96b54a",
    "digest": "aaca1bbae61f93d79fafa67c04750f7c8dcaaccdaf25dbd0176897c67952cc2e",
    "command": "go test -trimpath -tags fts5 -v ./internal/persistence ./internal/maintenance ./internal/system/database ./cmd/mock-agent -count=1",
    "observed": "Sparse files over 1 GiB passed only for header counters and the lock-byte page; an adjacent-page difference failed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6363-ci-recovery/proof.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6363-ci-recovery/proof.log": "9a0295e271716f3a9a97769feeb533fb634afb62874e949a4fca5ef53ac26c2b"
    },
    "verdict": "pass",
    "resolution": "Rechecked the comparison suite after rebasing and correcting session continuity in CI.",
    "attempt": 6
  },
  {
    "id": "compare-fallback",
    "revision": "local-dirty:d71d66bb50f124803ec16c13f6c035bbda96b54a",
    "digest": "aaca1bbae61f93d79fafa67c04750f7c8dcaaccdaf25dbd0176897c67952cc2e",
    "command": "go test -trimpath -tags fts5 -v ./internal/persistence ./internal/maintenance ./internal/system/database ./cmd/mock-agent -count=1",
    "observed": "A busy WAL checkpoint used full integrity_check verification for the backup.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6363-ci-recovery/proof.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6363-ci-recovery/proof.log": "9a0295e271716f3a9a97769feeb533fb634afb62874e949a4fca5ef53ac26c2b"
    },
    "verdict": "pass",
    "resolution": "Rechecked the comparison suite after rebasing and correcting session continuity in CI.",
    "attempt": 6
  },
  {
    "id": "compare-cancel",
    "revision": "local-dirty:d71d66bb50f124803ec16c13f6c035bbda96b54a",
    "digest": "aaca1bbae61f93d79fafa67c04750f7c8dcaaccdaf25dbd0176897c67952cc2e",
    "command": "go test -trimpath -tags fts5 -v ./internal/persistence ./internal/maintenance ./internal/system/database ./cmd/mock-agent -count=1",
    "observed": "Cancellation during comparison and before preparation returned promptly and removed owned staging.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6363-ci-recovery/proof.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6363-ci-recovery/proof.log": "9a0295e271716f3a9a97769feeb533fb634afb62874e949a4fca5ef53ac26c2b"
    },
    "verdict": "pass",
    "resolution": "Rechecked the comparison suite after rebasing and correcting session continuity in CI.",
    "attempt": 6
  },
  {
    "id": "compare-locks",
    "revision": "local-dirty:d71d66bb50f124803ec16c13f6c035bbda96b54a",
    "digest": "aaca1bbae61f93d79fafa67c04750f7c8dcaaccdaf25dbd0176897c67952cc2e",
    "command": "go test -trimpath -tags fts5 -v ./internal/persistence ./internal/maintenance ./internal/system/database ./cmd/mock-agent -count=1",
    "observed": "The direct-pool-close regression passed: pool.Close() released the retained comparison source handle after both SQLite connection pools closed; the POSIX lock test remained green while the pool was open.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6363-ci-recovery/proof.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6363-ci-recovery/proof.log": "9a0295e271716f3a9a97769feeb533fb634afb62874e949a4fca5ef53ac26c2b"
    },
    "verdict": "pass",
    "resolution": "Rechecked the comparison suite after rebasing and correcting session continuity in CI.",
    "attempt": 6
  },
  {
    "id": "compare-match",
    "revision": "local-dirty:1b77b50f2abfec5daae24ba740bd6b85073afdbb",
    "digest": "16bb0893255919d6113c25b827701f45a9d480b1c73e6bfbdf0c54200fb7b876",
    "command": "go test -trimpath -tags fts5 -v ./internal/persistence -count=1",
    "observed": "The current persistence suite and the targeted comparison tests passed; the matching WAL fixture published and opened a readable backup with comparison verification.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6363-ci-recovery/wakeproof.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6363-ci-recovery/wakeproof.log": "8ff4c5f78e38b2ac80504183f59fb90510fcd260a1e3f4a57eaa07376e5a7d49"
    },
    "verdict": "pass",
    "resolution": "Rechecked the comparison suite after selecting load-only replay for the Copilot fixture.",
    "attempt": 7
  },
  {
    "id": "compare-mismatch",
    "revision": "local-dirty:1b77b50f2abfec5daae24ba740bd6b85073afdbb",
    "digest": "16bb0893255919d6113c25b827701f45a9d480b1c73e6bfbdf0c54200fb7b876",
    "command": "go test -trimpath -tags fts5 -v ./internal/persistence -count=1",
    "observed": "Changed data and a truncated staged copy were rejected before publication; source content remained unchanged.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6363-ci-recovery/wakeproof.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6363-ci-recovery/wakeproof.log": "8ff4c5f78e38b2ac80504183f59fb90510fcd260a1e3f4a57eaa07376e5a7d49"
    },
    "verdict": "pass",
    "resolution": "Rechecked the comparison suite after selecting load-only replay for the Copilot fixture.",
    "attempt": 7
  },
  {
    "id": "compare-exemptions",
    "revision": "local-dirty:1b77b50f2abfec5daae24ba740bd6b85073afdbb",
    "digest": "16bb0893255919d6113c25b827701f45a9d480b1c73e6bfbdf0c54200fb7b876",
    "command": "go test -trimpath -tags fts5 -v ./internal/persistence -count=1",
    "observed": "Sparse files over 1 GiB passed only for header counters and the lock-byte page; an adjacent-page difference failed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6363-ci-recovery/wakeproof.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6363-ci-recovery/wakeproof.log": "8ff4c5f78e38b2ac80504183f59fb90510fcd260a1e3f4a57eaa07376e5a7d49"
    },
    "verdict": "pass",
    "resolution": "Rechecked the comparison suite after selecting load-only replay for the Copilot fixture.",
    "attempt": 7
  },
  {
    "id": "compare-fallback",
    "revision": "local-dirty:1b77b50f2abfec5daae24ba740bd6b85073afdbb",
    "digest": "16bb0893255919d6113c25b827701f45a9d480b1c73e6bfbdf0c54200fb7b876",
    "command": "go test -trimpath -tags fts5 -v ./internal/persistence -count=1",
    "observed": "A busy WAL checkpoint used full integrity_check verification for the backup.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6363-ci-recovery/wakeproof.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6363-ci-recovery/wakeproof.log": "8ff4c5f78e38b2ac80504183f59fb90510fcd260a1e3f4a57eaa07376e5a7d49"
    },
    "verdict": "pass",
    "resolution": "Rechecked the comparison suite after selecting load-only replay for the Copilot fixture.",
    "attempt": 7
  },
  {
    "id": "compare-cancel",
    "revision": "local-dirty:1b77b50f2abfec5daae24ba740bd6b85073afdbb",
    "digest": "16bb0893255919d6113c25b827701f45a9d480b1c73e6bfbdf0c54200fb7b876",
    "command": "go test -trimpath -tags fts5 -v ./internal/persistence -count=1",
    "observed": "Cancellation during comparison and before preparation returned promptly and removed owned staging.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6363-ci-recovery/wakeproof.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6363-ci-recovery/wakeproof.log": "8ff4c5f78e38b2ac80504183f59fb90510fcd260a1e3f4a57eaa07376e5a7d49"
    },
    "verdict": "pass",
    "resolution": "Rechecked the comparison suite after selecting load-only replay for the Copilot fixture.",
    "attempt": 7
  },
  {
    "id": "compare-locks",
    "revision": "local-dirty:1b77b50f2abfec5daae24ba740bd6b85073afdbb",
    "digest": "16bb0893255919d6113c25b827701f45a9d480b1c73e6bfbdf0c54200fb7b876",
    "command": "go test -trimpath -tags fts5 -v ./internal/persistence -count=1",
    "observed": "The direct-pool-close regression passed: pool.Close() released the retained comparison source handle after both SQLite connection pools closed; the POSIX lock test remained green while the pool was open.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6363-ci-recovery/wakeproof.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6363-ci-recovery/wakeproof.log": "8ff4c5f78e38b2ac80504183f59fb90510fcd260a1e3f4a57eaa07376e5a7d49"
    },
    "verdict": "pass",
    "resolution": "Rechecked the comparison suite after selecting load-only replay for the Copilot fixture.",
    "attempt": 7
  },
  {
    "id": "compare-match",
    "revision": "local-dirty:dd21276139c130a1a555e6e4fcce02d82e2ec06f",
    "digest": "faa36108325b22f5947ff3d3b0c051047b91e1cf04ecd23ea04be4057e963b7d",
    "command": "go test -trimpath -tags fts5 -v ./internal/persistence -count=1",
    "observed": "The current persistence suite and the targeted comparison tests passed; the matching WAL fixture published and opened a readable backup with comparison verification.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6363-ci-recovery/w2proof.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6363-ci-recovery/w2proof.log": "f7ad8b36c52db7631967a878759293282a0874733271c0c7bfd78a70d9d53468"
    },
    "verdict": "pass",
    "resolution": "Rechecked comparison after the workflow and chat panel corrections.",
    "attempt": 8
  },
  {
    "id": "compare-mismatch",
    "revision": "local-dirty:dd21276139c130a1a555e6e4fcce02d82e2ec06f",
    "digest": "faa36108325b22f5947ff3d3b0c051047b91e1cf04ecd23ea04be4057e963b7d",
    "command": "go test -trimpath -tags fts5 -v ./internal/persistence -count=1",
    "observed": "Changed data and a truncated staged copy were rejected before publication; source content remained unchanged.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6363-ci-recovery/w2proof.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6363-ci-recovery/w2proof.log": "f7ad8b36c52db7631967a878759293282a0874733271c0c7bfd78a70d9d53468"
    },
    "verdict": "pass",
    "resolution": "Rechecked comparison after the workflow and chat panel corrections.",
    "attempt": 8
  },
  {
    "id": "compare-exemptions",
    "revision": "local-dirty:dd21276139c130a1a555e6e4fcce02d82e2ec06f",
    "digest": "faa36108325b22f5947ff3d3b0c051047b91e1cf04ecd23ea04be4057e963b7d",
    "command": "go test -trimpath -tags fts5 -v ./internal/persistence -count=1",
    "observed": "Sparse files over 1 GiB passed only for header counters and the lock-byte page; an adjacent-page difference failed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6363-ci-recovery/w2proof.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6363-ci-recovery/w2proof.log": "f7ad8b36c52db7631967a878759293282a0874733271c0c7bfd78a70d9d53468"
    },
    "verdict": "pass",
    "resolution": "Rechecked comparison after the workflow and chat panel corrections.",
    "attempt": 8
  },
  {
    "id": "compare-fallback",
    "revision": "local-dirty:dd21276139c130a1a555e6e4fcce02d82e2ec06f",
    "digest": "faa36108325b22f5947ff3d3b0c051047b91e1cf04ecd23ea04be4057e963b7d",
    "command": "go test -trimpath -tags fts5 -v ./internal/persistence -count=1",
    "observed": "A busy WAL checkpoint used full integrity_check verification for the backup.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6363-ci-recovery/w2proof.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6363-ci-recovery/w2proof.log": "f7ad8b36c52db7631967a878759293282a0874733271c0c7bfd78a70d9d53468"
    },
    "verdict": "pass",
    "resolution": "Rechecked comparison after the workflow and chat panel corrections.",
    "attempt": 8
  },
  {
    "id": "compare-cancel",
    "revision": "local-dirty:dd21276139c130a1a555e6e4fcce02d82e2ec06f",
    "digest": "faa36108325b22f5947ff3d3b0c051047b91e1cf04ecd23ea04be4057e963b7d",
    "command": "go test -trimpath -tags fts5 -v ./internal/persistence -count=1",
    "observed": "Cancellation during comparison and before preparation returned promptly and removed owned staging.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6363-ci-recovery/w2proof.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6363-ci-recovery/w2proof.log": "f7ad8b36c52db7631967a878759293282a0874733271c0c7bfd78a70d9d53468"
    },
    "verdict": "pass",
    "resolution": "Rechecked comparison after the workflow and chat panel corrections.",
    "attempt": 8
  },
  {
    "id": "compare-locks",
    "revision": "local-dirty:dd21276139c130a1a555e6e4fcce02d82e2ec06f",
    "digest": "faa36108325b22f5947ff3d3b0c051047b91e1cf04ecd23ea04be4057e963b7d",
    "command": "go test -trimpath -tags fts5 -v ./internal/persistence -count=1",
    "observed": "The direct-pool-close regression passed: pool.Close() released the retained comparison source handle after both SQLite connection pools closed; the POSIX lock test remained green while the pool was open.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6363-ci-recovery/w2proof.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6363-ci-recovery/w2proof.log": "f7ad8b36c52db7631967a878759293282a0874733271c0c7bfd78a70d9d53468"
    },
    "verdict": "pass",
    "resolution": "Rechecked comparison after the workflow and chat panel corrections.",
    "attempt": 8
  },
  {
    "id": "compare-match",
    "revision": "local-dirty:dd21276139c130a1a555e6e4fcce02d82e2ec06f",
    "digest": "a9e25ca92531365bbc140c89bab92e0257925099cb56df472814ea2b9ed6b5fa",
    "command": "go test -trimpath -tags fts5 -v ./internal/persistence -count=1",
    "observed": "The current persistence suite and the targeted comparison tests passed; the matching WAL fixture published and opened a readable backup with comparison verification.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6363-ci-recovery/w2proofb.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6363-ci-recovery/w2proofb.log": "a662616e140c1ad0dc3e583dfef26aec46a60b2093c39ec3371e3d8b6ddc1c46"
    },
    "verdict": "pass",
    "resolution": "Rechecked comparison after extracting the scroll expectation helper.",
    "attempt": 9
  },
  {
    "id": "compare-mismatch",
    "revision": "local-dirty:dd21276139c130a1a555e6e4fcce02d82e2ec06f",
    "digest": "a9e25ca92531365bbc140c89bab92e0257925099cb56df472814ea2b9ed6b5fa",
    "command": "go test -trimpath -tags fts5 -v ./internal/persistence -count=1",
    "observed": "Changed data and a truncated staged copy were rejected before publication; source content remained unchanged.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6363-ci-recovery/w2proofb.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6363-ci-recovery/w2proofb.log": "a662616e140c1ad0dc3e583dfef26aec46a60b2093c39ec3371e3d8b6ddc1c46"
    },
    "verdict": "pass",
    "resolution": "Rechecked comparison after extracting the scroll expectation helper.",
    "attempt": 9
  },
  {
    "id": "compare-exemptions",
    "revision": "local-dirty:dd21276139c130a1a555e6e4fcce02d82e2ec06f",
    "digest": "a9e25ca92531365bbc140c89bab92e0257925099cb56df472814ea2b9ed6b5fa",
    "command": "go test -trimpath -tags fts5 -v ./internal/persistence -count=1",
    "observed": "Sparse files over 1 GiB passed only for header counters and the lock-byte page; an adjacent-page difference failed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6363-ci-recovery/w2proofb.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6363-ci-recovery/w2proofb.log": "a662616e140c1ad0dc3e583dfef26aec46a60b2093c39ec3371e3d8b6ddc1c46"
    },
    "verdict": "pass",
    "resolution": "Rechecked comparison after extracting the scroll expectation helper.",
    "attempt": 9
  },
  {
    "id": "compare-fallback",
    "revision": "local-dirty:dd21276139c130a1a555e6e4fcce02d82e2ec06f",
    "digest": "a9e25ca92531365bbc140c89bab92e0257925099cb56df472814ea2b9ed6b5fa",
    "command": "go test -trimpath -tags fts5 -v ./internal/persistence -count=1",
    "observed": "A busy WAL checkpoint used full integrity_check verification for the backup.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6363-ci-recovery/w2proofb.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6363-ci-recovery/w2proofb.log": "a662616e140c1ad0dc3e583dfef26aec46a60b2093c39ec3371e3d8b6ddc1c46"
    },
    "verdict": "pass",
    "resolution": "Rechecked comparison after extracting the scroll expectation helper.",
    "attempt": 9
  },
  {
    "id": "compare-cancel",
    "revision": "local-dirty:dd21276139c130a1a555e6e4fcce02d82e2ec06f",
    "digest": "a9e25ca92531365bbc140c89bab92e0257925099cb56df472814ea2b9ed6b5fa",
    "command": "go test -trimpath -tags fts5 -v ./internal/persistence -count=1",
    "observed": "Cancellation during comparison and before preparation returned promptly and removed owned staging.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6363-ci-recovery/w2proofb.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6363-ci-recovery/w2proofb.log": "a662616e140c1ad0dc3e583dfef26aec46a60b2093c39ec3371e3d8b6ddc1c46"
    },
    "verdict": "pass",
    "resolution": "Rechecked comparison after extracting the scroll expectation helper.",
    "attempt": 9
  },
  {
    "id": "compare-locks",
    "revision": "local-dirty:dd21276139c130a1a555e6e4fcce02d82e2ec06f",
    "digest": "a9e25ca92531365bbc140c89bab92e0257925099cb56df472814ea2b9ed6b5fa",
    "command": "go test -trimpath -tags fts5 -v ./internal/persistence -count=1",
    "observed": "The direct-pool-close regression passed: pool.Close() released the retained comparison source handle after both SQLite connection pools closed; the POSIX lock test remained green while the pool was open.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6363-ci-recovery/w2proofb.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6363-ci-recovery/w2proofb.log": "a662616e140c1ad0dc3e583dfef26aec46a60b2093c39ec3371e3d8b6ddc1c46"
    },
    "verdict": "pass",
    "resolution": "Rechecked comparison after extracting the scroll expectation helper.",
    "attempt": 9
  }
]
```
