---
id: "06-rehearsal"
specification_version: 1
title: "Rehearse on a database copy"
status: done
wave: 4
depends_on: 
  - "02-github-results"
  - "03-indexes"
  - "04-diffs"
  - "05-command-output"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-RETAINED-DETAIL-STORAGE-001
  - REQ-TASKS-RETAINED-DETAIL-STORAGE-002
  - REQ-SYSTEM-PAGE-DATABASE-CLEANUP-001
acceptance_criteria:
  - AC-TASKS-RETAINED-DETAIL-STORAGE-001.2
  - AC-TASKS-RETAINED-DETAIL-STORAGE-001.4
  - AC-TASKS-RETAINED-DETAIL-STORAGE-001.6
  - AC-TASKS-RETAINED-DETAIL-STORAGE-002.2
system_design:
  - ../../specs/tasks/system-design/retained-detail-storage.md
  - ../../specs/system-page/system-design/database-cleanup.md
---

# Task 06: Rehearse on a database copy

## Summary

Upgrade a copy of a real backup, let the worker finish, remove GitHub results and rebuild the file once. Record sizes, timings and content checks before the PR opens.

## In scope

- Startup index time, worker time, concurrent write latency and final sizes.
- Comparison of messages, output, diffs, usage and statistics by digest.
- A start of the previous release on the finished copy.

## Out of scope

- The live database, the source backup and any server that can start agents.

## Acceptance

- Retained content and accounting digests match.
- The rebuilt file size is recorded beside the estimate of about 10 GiB.
- The previous release reads the copy as designed.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/analytics/repository/sqlite/repository.go",
    "apps/backend/internal/analytics/repository/sqlite/stats.go",
    "apps/backend/internal/backendapp/cleanup_candidates.go",
    "apps/backend/internal/backendapp/main.go",
    "apps/backend/internal/db/dialect/pendingindex.go",
    "apps/backend/internal/db/dialect/promptindex.go",
    "apps/backend/internal/maintenance/report.go",
    "apps/backend/internal/persistence/requiredstores/catalog.go",
    "apps/backend/internal/persistence/storeconformance/testdata/upgrades/v0.93.0/manifest.json",
    "apps/backend/internal/system/cleanup/analysis.go",
    "apps/backend/internal/system/cleanup/analysis_fixture_test.go",
    "apps/backend/internal/system/cleanup/analysis_test.go",
    "apps/backend/internal/system/cleanup/compressed_output_test.go",
    "apps/backend/internal/system/cleanup/github_results_test.go",
    "apps/backend/internal/system/cleanup/runner.go",
    "apps/backend/internal/system/cleanup/runner_remove.go",
    "apps/backend/internal/system/cleanup/runner_test.go",
    "apps/backend/internal/system/cleanup/schedule.go",
    "apps/backend/internal/system/cleanup/schedule_test.go",
    "apps/backend/internal/system/cleanup/scheduled_run.go",
    "apps/backend/internal/system/cleanup/service_status.go",
    "apps/backend/internal/system/cleanup/types.go",
    "apps/backend/internal/system/cleanup/usage_fixture_test.go",
    "apps/backend/internal/system/database/stats_scanner.go",
    "apps/backend/internal/system/database/stats_scanner_test.go",
    "apps/backend/internal/system/database/stats_test.go",
    "apps/backend/internal/system/dataretention/scan_messages.go",
    "apps/backend/internal/system/system.go",
    "apps/backend/internal/system/toolretention/analysis_test.go",
    "apps/backend/internal/system/toolretention/scan.go",
    "apps/backend/internal/task/detailpacking/worker.go",
    "apps/backend/internal/task/detailpacking/worker_lifecycle_test.go",
    "apps/backend/internal/task/detailpacking/worker_test.go",
    "apps/backend/internal/task/handlers/compressed_output_test.go",
    "apps/backend/internal/task/handlers/message_handlers.go",
    "apps/backend/internal/task/models/accounting_guard.go",
    "apps/backend/internal/task/models/accounting_guard_test.go",
    "apps/backend/internal/task/models/detail_packing.go",
    "apps/backend/internal/task/models/incremental_shell_retention_test.go",
    "apps/backend/internal/task/models/message_shell_output.go",
    "apps/backend/internal/task/models/tool_payload_retention.go",
    "apps/backend/internal/task/models/tool_payload_retention_test.go",
    "apps/backend/internal/task/repository/repository_indexes_test.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_shell_projection.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_shell_projection_test.go",
    "apps/backend/internal/task/repository/sqlite/archived_message_retention_scan.go",
    "apps/backend/internal/task/repository/sqlite/archived_message_retention_scan_test.go",
    "apps/backend/internal/task/repository/sqlite/base.go",
    "apps/backend/internal/task/repository/sqlite/base_migrations.go",
    "apps/backend/internal/task/repository/sqlite/base_schema.go",
    "apps/backend/internal/task/repository/sqlite/cleanup_preview.go",
    "apps/backend/internal/task/repository/sqlite/cleanup_preview_apply.go",
    "apps/backend/internal/task/repository/sqlite/cleanup_preview_eligibility_test.go",
    "apps/backend/internal/task/repository/sqlite/cleanup_preview_scanners.go",
    "apps/backend/internal/task/repository/sqlite/conversation_receipts.go",
    "apps/backend/internal/task/repository/sqlite/conversation_source.go",
    "apps/backend/internal/task/repository/sqlite/detail_pack_messages.go",
    "apps/backend/internal/task/repository/sqlite/detail_pack_shell_test.go",
    "apps/backend/internal/task/repository/sqlite/detail_pack_store.go",
    "apps/backend/internal/task/repository/sqlite/detail_pack_store_test.go",
    "apps/backend/internal/task/repository/sqlite/git_snapshot_digest.go",
    "apps/backend/internal/task/repository/sqlite/git_snapshot_environment_migration.go",
    "apps/backend/internal/task/repository/sqlite/git_snapshot_pack.go",
    "apps/backend/internal/task/repository/sqlite/git_snapshot_pack_cleanup_test.go",
    "apps/backend/internal/task/repository/sqlite/git_snapshot_pack_postgres_test.go",
    "apps/backend/internal/task/repository/sqlite/git_snapshot_pack_test.go",
    "apps/backend/internal/task/repository/sqlite/git_snapshots.go",
    "apps/backend/internal/task/repository/sqlite/message.go",
    "apps/backend/internal/task/repository/sqlite/message_clarification_claim_index_test.go",
    "apps/backend/internal/task/repository/sqlite/message_file_tools_test.go",
    "apps/backend/internal/task/repository/sqlite/message_index_footprint_postgres_test.go",
    "apps/backend/internal/task/repository/sqlite/message_index_footprint_test.go",
    "apps/backend/internal/task/repository/sqlite/message_payload.go",
    "apps/backend/internal/task/repository/sqlite/message_payload_replay.go",
    "apps/backend/internal/task/repository/sqlite/message_payload_replay_postgres_test.go",
    "apps/backend/internal/task/repository/sqlite/message_payload_test.go",
    "apps/backend/internal/task/repository/sqlite/message_pending_index_postgres_test.go",
    "apps/backend/internal/task/repository/sqlite/message_pending_index_test.go",
    "apps/backend/internal/task/repository/sqlite/message_postgres_test.go",
    "apps/backend/internal/task/repository/sqlite/message_prompt_index.go",
    "apps/backend/internal/task/repository/sqlite/message_shell_chunks.go",
    "apps/backend/internal/task/repository/sqlite/message_shell_transition.go",
    "apps/backend/internal/task/repository/sqlite/message_test.go",
    "apps/backend/internal/task/repository/sqlite/startup_cost_test.go",
    "apps/backend/internal/task/repository/sqlite/subagent_context_migration_test.go",
    "apps/backend/internal/task/repository/sqlite/subagent_context_postgres_test.go",
    "apps/backend/internal/task/repository/sqlite/subagent_messages.go",
    "apps/backend/internal/task/repository/sqlite/subagent_messages_index_test.go",
    "apps/backend/internal/task/repository/sqlite/task_status_summary.go",
    "apps/backend/internal/task/repository/sqlite/tool_payload_retention_scan_test.go",
    "docs/public/operations.md",
    "docs/specs/tasks/system-design/clarification-response-reliability.md",
    "docs/decisions/2026-12-30-compress-quiet-task-detail.md"
  ],
  "scenarios": [
    {
      "id": "real-copy",
      "ac": [
        "AC-TASKS-RETAINED-DETAIL-STORAGE-001.2",
        "AC-TASKS-RETAINED-DETAIL-STORAGE-001.4",
        "AC-TASKS-RETAINED-DETAIL-STORAGE-002.2"
      ],
      "owner": "06-rehearsal",
      "setup": "Copy a verified backup to a private folder and record its checksum. Run the 30-day cleanup on the copy first.",
      "action": "Run the upgrade, the worker with concurrent writes and one kill, the GitHub removal and one VACUUM INTO.",
      "expected": "Digests of retained content match, writes have no errors, integrity passes, the source checksum is unchanged and sizes are recorded.",
      "check": "The private rehearsal harness, with aggregate results in this file",
      "surfaces": [],
      "cadence": "integrated"
    },
    {
      "id": "downgrade",
      "ac": [
        "AC-TASKS-RETAINED-DETAIL-STORAGE-001.6"
      ],
      "owner": "06-rehearsal",
      "setup": "Use the finished copy without agents or credentials.",
      "action": "Open it with the previous release reader, then upgrade again.",
      "expected": "Command output matches. Diffs show paths and line counts. Hunks return after the upgrade, and old indexes are dropped again.",
      "check": "The private rehearsal harness built from the previous main revision, with aggregate results in this file",
      "surfaces": []
    }
  ]
}
```

## Verification

The most likely surprise is a long first start on a large message table. Record that time and stop for a decision if it exceeds five minutes.

```bash
cd apps/backend
python3 ../../scripts/plan.py validate ../../docs/plans/smaller-database
```

## Files likely touched

- `apps/backend/internal/analytics/repository/sqlite/repository.go`
- `apps/backend/internal/analytics/repository/sqlite/stats.go`
- `apps/backend/internal/backendapp/cleanup_candidates.go`
- `apps/backend/internal/backendapp/main.go`
- `apps/backend/internal/db/dialect/pendingindex.go`
- `apps/backend/internal/db/dialect/promptindex.go`
- `apps/backend/internal/maintenance/report.go`
- `apps/backend/internal/persistence/requiredstores/catalog.go`
- `apps/backend/internal/persistence/storeconformance/testdata/upgrades/v0.93.0/manifest.json`
- `apps/backend/internal/system/cleanup/analysis.go`
- `apps/backend/internal/system/cleanup/analysis_fixture_test.go`
- `apps/backend/internal/system/cleanup/analysis_test.go`
- `apps/backend/internal/system/cleanup/compressed_output_test.go`
- `apps/backend/internal/system/cleanup/github_results_test.go`
- `apps/backend/internal/system/cleanup/runner.go`
- `apps/backend/internal/system/cleanup/runner_remove.go`
- `apps/backend/internal/system/cleanup/runner_test.go`
- `apps/backend/internal/system/cleanup/schedule.go`
- `apps/backend/internal/system/cleanup/schedule_test.go`
- `apps/backend/internal/system/cleanup/scheduled_run.go`
- `apps/backend/internal/system/cleanup/service_status.go`
- `apps/backend/internal/system/cleanup/types.go`
- `apps/backend/internal/system/cleanup/usage_fixture_test.go`
- `apps/backend/internal/system/database/stats_scanner.go`
- `apps/backend/internal/system/database/stats_scanner_test.go`
- `apps/backend/internal/system/database/stats_test.go`
- `apps/backend/internal/system/dataretention/scan_messages.go`
- `apps/backend/internal/system/system.go`
- `apps/backend/internal/system/toolretention/analysis_test.go`
- `apps/backend/internal/system/toolretention/scan.go`
- `apps/backend/internal/task/detailpacking/worker.go`
- `apps/backend/internal/task/detailpacking/worker_lifecycle_test.go`
- `apps/backend/internal/task/detailpacking/worker_test.go`
- `apps/backend/internal/task/handlers/compressed_output_test.go`
- `apps/backend/internal/task/handlers/message_handlers.go`
- `apps/backend/internal/task/models/accounting_guard.go`
- `apps/backend/internal/task/models/accounting_guard_test.go`
- `apps/backend/internal/task/models/detail_packing.go`
- `apps/backend/internal/task/models/incremental_shell_retention_test.go`
- `apps/backend/internal/task/models/message_shell_output.go`
- `apps/backend/internal/task/models/tool_payload_retention.go`
- `apps/backend/internal/task/models/tool_payload_retention_test.go`
- `apps/backend/internal/task/repository/repository_indexes_test.go`
- `apps/backend/internal/task/repository/sqlite/agent_delivery_shell_projection.go`
- `apps/backend/internal/task/repository/sqlite/agent_delivery_shell_projection_test.go`
- `apps/backend/internal/task/repository/sqlite/archived_message_retention_scan.go`
- `apps/backend/internal/task/repository/sqlite/archived_message_retention_scan_test.go`
- `apps/backend/internal/task/repository/sqlite/base.go`
- `apps/backend/internal/task/repository/sqlite/base_migrations.go`
- `apps/backend/internal/task/repository/sqlite/base_schema.go`
- `apps/backend/internal/task/repository/sqlite/cleanup_preview.go`
- `apps/backend/internal/task/repository/sqlite/cleanup_preview_apply.go`
- `apps/backend/internal/task/repository/sqlite/cleanup_preview_eligibility_test.go`
- `apps/backend/internal/task/repository/sqlite/cleanup_preview_scanners.go`
- `apps/backend/internal/task/repository/sqlite/conversation_receipts.go`
- `apps/backend/internal/task/repository/sqlite/conversation_source.go`
- `apps/backend/internal/task/repository/sqlite/detail_pack_messages.go`
- `apps/backend/internal/task/repository/sqlite/detail_pack_shell_test.go`
- `apps/backend/internal/task/repository/sqlite/detail_pack_store.go`
- `apps/backend/internal/task/repository/sqlite/detail_pack_store_test.go`
- `apps/backend/internal/task/repository/sqlite/git_snapshot_digest.go`
- `apps/backend/internal/task/repository/sqlite/git_snapshot_environment_migration.go`
- `apps/backend/internal/task/repository/sqlite/git_snapshot_pack.go`
- `apps/backend/internal/task/repository/sqlite/git_snapshot_pack_cleanup_test.go`
- `apps/backend/internal/task/repository/sqlite/git_snapshot_pack_postgres_test.go`
- `apps/backend/internal/task/repository/sqlite/git_snapshot_pack_test.go`
- `apps/backend/internal/task/repository/sqlite/git_snapshots.go`
- `apps/backend/internal/task/repository/sqlite/message.go`
- `apps/backend/internal/task/repository/sqlite/message_clarification_claim_index_test.go`
- `apps/backend/internal/task/repository/sqlite/message_file_tools_test.go`
- `apps/backend/internal/task/repository/sqlite/message_index_footprint_postgres_test.go`
- `apps/backend/internal/task/repository/sqlite/message_index_footprint_test.go`
- `apps/backend/internal/task/repository/sqlite/message_payload.go`
- `apps/backend/internal/task/repository/sqlite/message_payload_replay.go`
- `apps/backend/internal/task/repository/sqlite/message_payload_replay_postgres_test.go`
- `apps/backend/internal/task/repository/sqlite/message_payload_test.go`
- `apps/backend/internal/task/repository/sqlite/message_pending_index_postgres_test.go`
- `apps/backend/internal/task/repository/sqlite/message_pending_index_test.go`
- `apps/backend/internal/task/repository/sqlite/message_postgres_test.go`
- `apps/backend/internal/task/repository/sqlite/message_prompt_index.go`
- `apps/backend/internal/task/repository/sqlite/message_shell_chunks.go`
- `apps/backend/internal/task/repository/sqlite/message_shell_transition.go`
- `apps/backend/internal/task/repository/sqlite/message_test.go`
- `apps/backend/internal/task/repository/sqlite/startup_cost_test.go`
- `apps/backend/internal/task/repository/sqlite/subagent_context_migration_test.go`
- `apps/backend/internal/task/repository/sqlite/subagent_context_postgres_test.go`
- `apps/backend/internal/task/repository/sqlite/subagent_messages.go`
- `apps/backend/internal/task/repository/sqlite/subagent_messages_index_test.go`
- `apps/backend/internal/task/repository/sqlite/task_status_summary.go`
- `apps/backend/internal/task/repository/sqlite/tool_payload_retention_scan_test.go`
- `docs/public/operations.md`
- `docs/specs/tasks/system-design/clarification-response-reliability.md`
- `docs/decisions/2026-12-30-compress-quiet-task-detail.md`

## Dependencies

02-github-results, 03-indexes, 04-diffs, 05-command-output.

## Risks

- The copy and its rebuild need about 40 GiB of free disk.
- Aggregate results only. No private content or paths enter the repository.

## Parallelism

`sequential`

## Inputs

- The linked requirements and the matching design sections.
- The existing tests beside the listed files.

## Results

The harness opened a private copy of an 18.9 GiB backup through the repository
packages. It started no server and no agent. The source file did not change.

| Measure | Result |
| --- | ---: |
| First start, index build included | 61 s |
| Later starts | 1 to 3 s |
| Build of the fourth partial index, with the old index drops | 19 s |
| 30-day cleanup | 6.2 GB removed, 0.5 GiB of it from GitHub results |
| Compression | 1.85 GB of rows became 0.51 GB |
| File after one rebuild | 10.5 GiB |

The cleaned live file was 13.1 GiB, so the measured saving is about 2.6 GiB. The
estimate was 2.9 GiB.

- A digest of all 3,450,691 messages and snapshots matched before compression, after compression and after a downgrade and second upgrade. It covers content, type, update time, metadata, command output and diffs.
- All 65 usage tables matched the source backup.
- A `SIGKILL` during compression left no message without its output and no chunk beside a payload.
- 75,642 concurrent writes had no error. The integrity check passed.
- The previous `main` revision read every command output. Its 1,347 compressed diffs showed paths and line counts without changed lines.

The first pass exposed a defect. The full eligibility check ran again in every
write transaction. On large tasks it exceeded its limit, so 102 eligible tasks
stayed unfinished. The check now runs once per session outside the transaction,
and each write compares the task state. The next pass finished every eligible
task about three times faster. The 95th percentile of concurrent writes fell
from 19 ms to 4 ms.

The receipts below follow a correction to the input list. The two added documents
did not change between the rehearsal and this record.

```json
[
  {
    "id": "real-copy",
    "attempt": 1,
    "revision": "a5b074fcfdd6",
    "digest": "56c9e3a59653487bff4e2a89dd5bad9e8756e5326edc3c787ff354cea83393d6",
    "observed": "All 3,450,691 digests matched, no concurrent write failed and the rebuilt file was 10.5 GiB.",
    "evidence": [
      "/root/.cache/kdev-control/runs/smaller-database/rehearsal.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/smaller-database/rehearsal.json": "d8a323046f09911216908fa0102633fba7471978df1fdfe33d7e455a7913042c"
    },
    "verdict": "pass"
  },
  {
    "id": "downgrade",
    "attempt": 1,
    "revision": "a5b074fcfdd6",
    "digest": "56c9e3a59653487bff4e2a89dd5bad9e8756e5326edc3c787ff354cea83393d6",
    "observed": "The previous revision read all command output, and diffs returned in full after the second upgrade.",
    "evidence": [
      "/root/.cache/kdev-control/runs/smaller-database/rehearsal.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/smaller-database/rehearsal.json": "d8a323046f09911216908fa0102633fba7471978df1fdfe33d7e455a7913042c"
    },
    "verdict": "pass"
  },
  {
    "id": "real-copy",
    "attempt": 2,
    "revision": "bf9ccc73a45a",
    "digest": "2c91e592326289b97d6b0297b0ed41bfc04a4dcaf20f0907437717f171ae4a39",
    "observed": "All 3,450,691 digests matched, no concurrent write failed and the rebuilt file was 10.5 GiB. Reused: only the badge wording in the design changed since attempt 1, and the backend source is identical.",
    "evidence": [
      "/root/.cache/kdev-control/runs/smaller-database/rehearsal.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/smaller-database/rehearsal.json": "d8a323046f09911216908fa0102633fba7471978df1fdfe33d7e455a7913042c"
    },
    "verdict": "pass",
    "resolution": "Renewed because the shared design file changed. The code and behavior under test did not change."
  },
  {
    "id": "downgrade",
    "attempt": 2,
    "revision": "bf9ccc73a45a",
    "digest": "2c91e592326289b97d6b0297b0ed41bfc04a4dcaf20f0907437717f171ae4a39",
    "observed": "The previous revision read all command output, and diffs returned in full after the second upgrade. Reused: only the badge wording in the design changed since attempt 1, and the backend source is identical.",
    "evidence": [
      "/root/.cache/kdev-control/runs/smaller-database/rehearsal.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/smaller-database/rehearsal.json": "d8a323046f09911216908fa0102633fba7471978df1fdfe33d7e455a7913042c"
    },
    "verdict": "pass",
    "resolution": "Renewed because the shared design file changed. The code and behavior under test did not change."
  }
]
```
