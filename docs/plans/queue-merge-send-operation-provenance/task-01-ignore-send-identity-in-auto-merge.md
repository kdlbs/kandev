---
id: "01-ignore-send-identity-in-auto-merge"
title: "Ignore send identity in Auto-merge compatibility"
status: completed
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-UI-MESSAGE-QUEUE-AUTO-SORT-MERGE-001
acceptance_criteria:
  - AC-UI-MESSAGE-QUEUE-AUTO-SORT-MERGE-001.6
  - AC-UI-MESSAGE-QUEUE-AUTO-SORT-MERGE-001.11
system_design:
  - ../../specs/ui/system-design/message-queue-auto-sort-merge.md
---

# Task 01: Ignore send identity in Auto-merge compatibility

## Summary

Exclude `send_operation_id` from Auto-merge metadata comparison so identified
same-sender agent messages fold again. Folds keep the target's value.

## In scope

- In `comparableAutoMetadata` (`auto_merge.go`), skip
  `models.MetaKeySendOperationID`. `messagequeue` already imports
  `internal/task/models`. Do not add a duplicate string constant.
- Leave `mergeAutoMetadata` and the compaction accumulator unchanged. Both
  already start from a copy of the target's metadata, so the target value is
  kept.

## Exclusions

- Manual merge, frontend eligibility, the `operation_id` tool description, and
  capacity-queued entries with `durable_transcript_message_id`.

## Regression tests (write first, confirm they fail)

New file
`apps/backend/internal/orchestrator/messagequeue/auto_merge_send_operation_test.go`:

1. `buildAutoMergedEntry` on two same-sender agent entries whose only metadata
   difference is `send_operation_id` returns compatible values. The merged
   metadata keeps the target's `send_operation_id`. Today it returns
   incompatible.
2. Through the SQLite repository with Auto-merge ON, admit A1 (`op-1`), B1, A2
   (`op-2`) from senders A, B, A. The queue holds `A1+A2, B1`, and admission of
   A2 returns A1's entry ID. Reuse the helpers in
   `repository_auto_sort_merge_test.go`.
3. Session compaction over A1 (`op-1`), A2 (`op-2`) produces one entry. Check
   `TestCompactionFoldMatchesSingleAutoMerge` first. Extend it with a
   `send_operation_id` case instead of adding a new test if it fits.

## Acceptance conditions

- Identified same-sender agent messages fold at admission and in compaction.
- Entries from different senders, or with otherwise different metadata, still
  do not fold.

## Commands

```bash
(cd apps/backend && go test -trimpath -race ./internal/orchestrator/messagequeue/... -count=1)
(cd apps/backend && go test -trimpath ./internal/mcp/handlers/... ./internal/backendapp/... -count=1)
bash scripts/lint-go-changed apps/backend/internal/orchestrator/messagequeue/auto_merge.go apps/backend/internal/orchestrator/messagequeue/auto_merge_send_operation_test.go
```

## Likely files

- `apps/backend/internal/orchestrator/messagequeue/auto_merge.go`
- `apps/backend/internal/orchestrator/messagequeue/auto_merge_send_operation_test.go` (new)

## Results

Completed. `comparableAutoMetadata` now skips
`models.MetaKeySendOperationID`; the fold still starts from the target's
metadata, so it keeps the target's `send_operation_id`.

New `auto_merge_send_operation_test.go`:

- `TestBuildAutoMergedEntryIgnoresSendOperationID` proves distinct send IDs
  fold and keep the target's value, while another metadata difference still
  blocks the fold.
- `TestAutoSortMergeAdmissionIgnoresSendOperationID` proves admission of A2
  (`op-2`) folds into A1 (`op-1`) on memory and SQLite and returns A1's entry
  ID.

`TestCompactionFoldMatchesSingleAutoMerge` gained a `send operation` case that
folds A1 (`op-1`) and A2 (`op-2`) and asserts the survivor keeps `op-1`.

Verification: `go test -trimpath -race ./internal/orchestrator/messagequeue/... -count=1`,
`go test -trimpath ./internal/mcp/handlers/... ./internal/backendapp/... -count=1`,
and `bash scripts/lint-go-changed ...` all pass.

Review remediation clarified that later compaction does not retarget historical
operation receipts, and each verification command now roots itself.
