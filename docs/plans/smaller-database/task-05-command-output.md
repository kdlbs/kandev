---
id: "05-command-output"
specification_version: 1
title: "Compress command output of quiet tasks"
status: done
wave: 3
depends_on: 
  - "02-github-results"
  - "04-diffs"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-RETAINED-DETAIL-STORAGE-001
acceptance_criteria:
  - AC-TASKS-RETAINED-DETAIL-STORAGE-001.1
  - AC-TASKS-RETAINED-DETAIL-STORAGE-001.2
  - AC-TASKS-RETAINED-DETAIL-STORAGE-001.3
  - AC-TASKS-RETAINED-DETAIL-STORAGE-001.5
system_design:
  - ../../specs/tasks/system-design/retained-detail-storage.md
---

# Task 05: Compress command output of quiet tasks

## Summary

Move large inline and incremental command output of quiet tasks into the existing compressed store. Teach cleanup to remove it.

## In scope

- Conversion of both older shapes in one transaction per message.
- Removal and estimates for compressed output in all three cleanup paths.
- A check of every reader of `stdout` and `stderr`.

## Out of scope

- Output of 4 KiB or less, other tool results and live write paths.

## Acceptance

- The command-output view, conversation reads and agent reads return the same content.
- A later message update or replay cannot restore, lose or duplicate output.
- Cleanup removes compressed output and its last payload copy together.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/system/cleanup/compressed_output_test.go",
    "apps/backend/internal/system/cleanup/runner_test.go",
    "apps/backend/internal/system/dataretention/scan_messages.go",
    "apps/backend/internal/system/toolretention/scan.go",
    "apps/backend/internal/task/detailpacking/worker.go",
    "apps/backend/internal/task/detailpacking/worker_test.go",
    "apps/backend/internal/task/handlers/compressed_output_test.go",
    "apps/backend/internal/task/handlers/message_handlers.go",
    "apps/backend/internal/task/models/message_shell_output.go",
    "apps/backend/internal/task/models/tool_payload_retention.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_shell_projection.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_shell_projection_test.go",
    "apps/backend/internal/task/repository/sqlite/archived_message_retention_scan.go",
    "apps/backend/internal/task/repository/sqlite/cleanup_preview.go",
    "apps/backend/internal/task/repository/sqlite/cleanup_preview_apply.go",
    "apps/backend/internal/task/repository/sqlite/conversation_receipts.go",
    "apps/backend/internal/task/repository/sqlite/conversation_source.go",
    "apps/backend/internal/task/repository/sqlite/detail_pack_messages.go",
    "apps/backend/internal/task/repository/sqlite/detail_pack_shell_test.go",
    "apps/backend/internal/task/repository/sqlite/detail_pack_store.go",
    "apps/backend/internal/task/repository/sqlite/message_payload.go",
    "apps/backend/internal/task/repository/sqlite/message_payload_replay.go",
    "apps/backend/internal/task/repository/sqlite/message_payload_test.go",
    "apps/backend/internal/task/repository/sqlite/message_shell_chunks.go",
    "apps/backend/internal/task/repository/sqlite/message_shell_transition.go"
  ],
  "scenarios": [
    {
      "id": "output-content",
      "ac": [
        "AC-TASKS-RETAINED-DETAIL-STORAGE-001.1",
        "AC-TASKS-RETAINED-DETAIL-STORAGE-001.2"
      ],
      "owner": "05-command-output",
      "setup": "Store inline and incremental output around the size limit, with Unicode, truncation, exit codes and output shared by two messages.",
      "action": "Run the worker, open the output, list the conversation and replay a late update.",
      "expected": "Content, exit codes, flags and timestamps match. Shared output has one payload. The late update keeps one correct result.",
      "check": "TestDetailPackingShellContent and the message handler tests",
      "surfaces": []
    },
    {
      "id": "output-recovery",
      "ac": [
        "AC-TASKS-RETAINED-DETAIL-STORAGE-001.3"
      ],
      "owner": "05-command-output",
      "setup": "Stop a subprocess on both sides of the commit and change a message during conversion.",
      "action": "Restart and finish.",
      "expected": "No message lacks output, no chunk remains beside a payload, and the concurrent change wins.",
      "check": "TestDetailPackingShellCrash",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "output-removal",
      "ac": [
        "AC-TASKS-RETAINED-DETAIL-STORAGE-001.5"
      ],
      "owner": "05-command-output",
      "setup": "Compress output, share one payload with a protected message, and add usage evidence to another row.",
      "action": "Analyze and run cleanup through the unified and both legacy paths.",
      "expected": "The estimate equals the removed stored bytes. Unshared payloads go with their row. Shared and protected output stays.",
      "check": "TestCleanupRemovesCompressedOutput",
      "surfaces": []
    }
  ]
}
```

## Verification

The most likely failure is cleanup that skips compressed rows, so old output can never be removed. `output-removal` covers all three paths.

```bash
cd apps/backend
go test -trimpath -race ./internal/task/detailpacking ./internal/task/models ./internal/task/handlers -count=1
go test -trimpath -race ./internal/task/repository/sqlite -run 'Payload|Shell|DetailPack|Cleanup|ConversationSource' -count=1
go test -trimpath -race ./internal/system/cleanup ./internal/system/toolretention ./internal/system/dataretention -count=1
```

## Files likely touched

- `apps/backend/internal/system/cleanup/compressed_output_test.go`
- `apps/backend/internal/system/cleanup/runner_test.go`
- `apps/backend/internal/system/dataretention/scan_messages.go`
- `apps/backend/internal/system/toolretention/scan.go`
- `apps/backend/internal/task/detailpacking/worker.go`
- `apps/backend/internal/task/detailpacking/worker_test.go`
- `apps/backend/internal/task/handlers/compressed_output_test.go`
- `apps/backend/internal/task/handlers/message_handlers.go`
- `apps/backend/internal/task/models/message_shell_output.go`
- `apps/backend/internal/task/models/tool_payload_retention.go`
- `apps/backend/internal/task/repository/sqlite/agent_delivery_shell_projection.go`
- `apps/backend/internal/task/repository/sqlite/agent_delivery_shell_projection_test.go`
- `apps/backend/internal/task/repository/sqlite/archived_message_retention_scan.go`
- `apps/backend/internal/task/repository/sqlite/cleanup_preview.go`
- `apps/backend/internal/task/repository/sqlite/cleanup_preview_apply.go`
- `apps/backend/internal/task/repository/sqlite/conversation_receipts.go`
- `apps/backend/internal/task/repository/sqlite/conversation_source.go`
- `apps/backend/internal/task/repository/sqlite/detail_pack_messages.go`
- `apps/backend/internal/task/repository/sqlite/detail_pack_shell_test.go`
- `apps/backend/internal/task/repository/sqlite/detail_pack_store.go`
- `apps/backend/internal/task/repository/sqlite/message_payload.go`
- `apps/backend/internal/task/repository/sqlite/message_payload_replay.go`
- `apps/backend/internal/task/repository/sqlite/message_payload_test.go`
- `apps/backend/internal/task/repository/sqlite/message_shell_chunks.go`
- `apps/backend/internal/task/repository/sqlite/message_shell_transition.go`

## Dependencies

02-github-results, 04-diffs.

## Risks

- Packing advances the conversation revision, so plugins refetch each quiet session once.

## Parallelism

`sequential`

## Inputs

- The linked requirements and the matching design sections.
- The existing tests beside the listed files.

## Results

Implemented as designed. Live updates still replace a stored snapshot while a
command is running. A finished command with a stored payload ignores late updates.

All three cleanup paths remove compressed output with its last payload copy, and
keep shared and usage-protected output. The estimate equals the removed bytes.

```json
[
  {
    "id": "output-content",
    "attempt": 1,
    "revision": "6faccc9b2c50",
    "digest": "fe52bc8c322be7559fb919757d866261e204f9cd5917f511f1f17cf03b79fa55",
    "observed": "Inline and incremental output read the same, shared one payload and survived late updates.",
    "evidence": [
      "/root/.cache/kdev-control/runs/smaller-database/backend-scenarios.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/smaller-database/backend-scenarios.log": "641e1b1197d6da01d58871ff1b4c9927b4a091a176bb958e476419cb1d25043c"
    },
    "verdict": "pass"
  },
  {
    "id": "output-recovery",
    "attempt": 1,
    "revision": "6faccc9b2c50",
    "digest": "fe52bc8c322be7559fb919757d866261e204f9cd5917f511f1f17cf03b79fa55",
    "observed": "Kills on both sides of the commit lost nothing, and a concurrent change won.",
    "evidence": [
      "/root/.cache/kdev-control/runs/smaller-database/backend-scenarios.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/smaller-database/backend-scenarios.log": "641e1b1197d6da01d58871ff1b4c9927b4a091a176bb958e476419cb1d25043c"
    },
    "verdict": "pass"
  },
  {
    "id": "output-removal",
    "attempt": 1,
    "revision": "6faccc9b2c50",
    "digest": "fe52bc8c322be7559fb919757d866261e204f9cd5917f511f1f17cf03b79fa55",
    "observed": "All three cleanup paths removed the estimated bytes and kept shared and protected output.",
    "evidence": [
      "/root/.cache/kdev-control/runs/smaller-database/backend-scenarios.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/smaller-database/backend-scenarios.log": "641e1b1197d6da01d58871ff1b4c9927b4a091a176bb958e476419cb1d25043c"
    },
    "verdict": "pass"
  }
]
```
