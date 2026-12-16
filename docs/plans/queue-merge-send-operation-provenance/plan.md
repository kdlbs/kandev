---
created: 2026-12-08
status: complete
requirements:
  - REQ-UI-MESSAGE-QUEUE-AUTO-SORT-MERGE-001
system_design:
  - ../../specs/ui/system-design/message-queue-auto-sort-merge.md
  - ../../specs/platform/system-design/task-message-operation-identity.md
legacy_specs: []
---

# Implementation Plan: Merge identified child-task queue messages

## Overview

Fix [#5782](https://github.com/kdlbs/kandev/issues/5782): with Auto-merge ON,
repeated status messages from one child task to a busy parent stay as separate
queue entries. They should fold into the child's latest queued entry.

## Root cause

`message_task_kandev` accepts an optional `operation_id`. Its description
changed in #5609 from "Optional kanban task identity for one send" to
"Kanban send ID", so agents now usually send a fresh ID with every call. The
handler stores it on the queued entry as `send_operation_id`
(`apps/backend/internal/mcp/handlers/handlers.go`, `MetaKeySendOperationID`).

Auto-merge compatibility (`autoMetadataEquivalent` →
`comparableAutoMetadata` in
`apps/backend/internal/orchestrator/messagequeue/auto_merge.go`) requires all
metadata to match except a few per-admission keys. `send_operation_id` is not
excluded, so two sends with different IDs are never compatible. This blocks the
admission fold (SQLite and memory), sorted same-sender folding, and the
session-enable compaction pass, because they all compare through this
predicate.

Reproduction: a temporary unit test calling `buildAutoMergedEntry` on two
agent entries from the same sender returned `compatible=true` with equal
`send_operation_id` values and `compatible=false` with distinct values.

Manual merge (`mergeAllowed` in `merge.go`, `canMergeWithAbove` in the web
client) does not compare metadata. It is unaffected and does not change.

## Classification

The implementation violates existing acceptance criteria. Compatible
same-sender messages must fold (AC-UI-MESSAGE-QUEUE-AUTO-SORT-MERGE-001.6 and
.11). The requirement does not change. The system design now records
`send_operation_id` as per-admission provenance that compatibility ignores
(section "Per-admission provenance").

## Work orders

| Order | Work order | Status |
| --- | --- | --- |
| 1 | [Task 01: Ignore send identity in Auto-merge compatibility](task-01-ignore-send-identity-in-auto-merge.md) | completed |

## Risks and exclusions

- A merged entry keeps only the target's `send_operation_id`. Admission returns
  the target, so an admission fold's operation record still names the surviving
  entry. Later compaction can remove an entry without retargeting historical
  operation records, and nothing reads the metadata key back.
- Out of scope: entries queued at the turn-capacity limit carry
  `durable_transcript_message_id` and stay non-mergeable by design, because
  their transcript message already exists.
- Out of scope: the `operation_id` tool description wording.

## Verification

Run the commands in the work order. No UI changes.

## Results

Implemented `models.MetaKeySendOperationID` exclusion in
`comparableAutoMetadata`. Added `auto_merge_send_operation_test.go` covering
`buildAutoMergedEntry` and repository admission (memory and SQLite), and
extended `TestCompactionFoldMatchesSingleAutoMerge` with a
`send_operation_id` case that asserts the fold keeps the target's identity.
All work-order verification commands pass, including the race run and lint.
Review remediation clarified that later compaction does not retarget historical
operation receipts and made each verification command root-independent; docs
validation passes.
