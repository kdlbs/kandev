---
id: "03-merge-by-sender-session"
specification_version: 1
title: "Merge queued messages by sender session"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-MESSAGE-QUEUE-AUTO-SORT-MERGE-001
acceptance_criteria:
  - AC-UI-MESSAGE-QUEUE-AUTO-SORT-MERGE-001.6
  - AC-UI-MESSAGE-QUEUE-AUTO-SORT-MERGE-001.7
  - AC-UI-MESSAGE-QUEUE-AUTO-SORT-MERGE-001.11
system_design:
  - ../../specs/ui/system-design/message-queue-auto-sort-merge.md
---

# Task 03: Merge queued messages by sender session

## Summary

Sorted Auto-merge finds the latest entry from the same sender session instead of the same
sender task. Interleaved sessions of one child task no longer block each other's merges.

## In scope

- One sender key made from the sender task and sender session.
- Use of that key in memory admission, SQL admission, and session compaction.

## Out of scope

- Compatibility rules, barriers, edit leases, manual merge, capacity, and settings copy.
- Compaction of rows that are already pending when the backend is upgraded.

## Acceptance

- Interleaved entries from two sessions of one task produce one entry per session in both
  repositories, at normal and full capacity. Content order and the target ID are preserved.
- An incompatible or edited latest entry from the same session still stops the search.
- Compaction groups the same rows in the same way as admission.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/orchestrator/messagequeue/auto_sort_merge.go","apps/backend/internal/orchestrator/messagequeue/repository_auto_sort_merge.go","apps/backend/internal/orchestrator/messagequeue/compaction.go","apps/backend/internal/orchestrator/messagequeue/auto_sort_merge_test.go","apps/backend/internal/orchestrator/messagequeue/service_auto_sort_merge_test.go","apps/backend/internal/orchestrator/messagequeue/service_auto_sort_merge_compaction_test.go","apps/backend/internal/orchestrator/messagequeue/types.go","apps/backend/internal/orchestrator/messagequeue/auto_sort_merge_session_test.go","docs/public/coordination.md","docs/public/operations.md","docs/public/sessions-and-review.md"],"scenarios":[{"id":"interleaved-sessions","ac":["AC-UI-MESSAGE-QUEUE-AUTO-SORT-MERGE-001.6"],"owner":"03-merge-by-sender-session","setup":"memory and SQLite queues with two sessions of one sender task, below and at capacity","action":"admit A1, B1, A2, B2","expected":"two entries, A1+A2 and B1+B2, with the first IDs retained","check":"go test AutoSortMerge","surfaces":[]},{"id":"latest-target-only","ac":["AC-UI-MESSAGE-QUEUE-AUTO-SORT-MERGE-001.7"],"owner":"03-merge-by-sender-session","setup":"latest same-session entry is incompatible or leased; an older one is compatible","action":"admit another message from that session","expected":"the older entry is unchanged and the message stays at the tail","check":"go test AutoSortMerge","surfaces":[]},{"id":"compaction-sessions","ac":["AC-UI-MESSAGE-QUEUE-AUTO-SORT-MERGE-001.11"],"owner":"03-merge-by-sender-session","setup":"interleaved separate rows with Auto-merge off","action":"turn session Auto-merge on","expected":"one entry per sender session","check":"go test AutoSortMerge","surfaces":[]}]}
```

## Verification

```bash
(cd apps/backend && go test -trimpath -race ./internal/orchestrator/messagequeue -run 'AutoSortMerge|SortedFold|SortedAdmission|AutoMerge|Compact' -count=1)
(cd apps/backend && go run ./cmd/sqlguard ./internal)
```

## Files likely touched

- `apps/backend/internal/orchestrator/messagequeue/auto_sort_merge.go`
- `apps/backend/internal/orchestrator/messagequeue/repository_auto_sort_merge.go`
- `apps/backend/internal/orchestrator/messagequeue/compaction.go`
- Existing sorted-merge tests in the same package

## Dependencies

None.

## Risks

- A session's message can move ahead of another session's message from the same task. This
  matches the existing behavior between different sender tasks.

## Parallelism

`parallel-safe`

## Inputs

- System design sections "Target selection and admission" and "Compaction pass".

## Results

Done on 2026-12-30.

- `foldSenderKey` groups by sender task and sender session in admission (both
  repositories) and compaction. New tests are in `auto_sort_merge_session_test.go`.
- The new tests failed before the change. The full `messagequeue` package passed with the
  race detector, and `sqlguard` passed.
- PostgreSQL cases were not run: `KANDEV_TEST_POSTGRES_DSN` is not set.

```json
[{"id":"interleaved-sessions","attempt":1,"revision":"a6b61c4aaa98+uncommitted","digest":"e7004f0bbcd5ec73427eeff73356124760a6b1c1f98e3c2997284eeb92117407","observed":"two sessions of one task produced one entry each, memory and SQLite, below and at capacity","evidence":["/root/.cache/kdev-control/runs/refused-prompt-ownership/task-03.log"],"sha256":{"/root/.cache/kdev-control/runs/refused-prompt-ownership/task-03.log":"aa6bc8861ed671ef5ebbc9b2470228a2af81fd4defab6e0d49d3ec960be31c89"},"verdict":"pass"},{"id":"latest-target-only","attempt":1,"revision":"a6b61c4aaa98+uncommitted","digest":"e7004f0bbcd5ec73427eeff73356124760a6b1c1f98e3c2997284eeb92117407","observed":"existing latest-target-only cases passed with the session key","evidence":["/root/.cache/kdev-control/runs/refused-prompt-ownership/task-03.log"],"sha256":{"/root/.cache/kdev-control/runs/refused-prompt-ownership/task-03.log":"aa6bc8861ed671ef5ebbc9b2470228a2af81fd4defab6e0d49d3ec960be31c89"},"verdict":"pass"},{"id":"compaction-sessions","attempt":1,"revision":"a6b61c4aaa98+uncommitted","digest":"e7004f0bbcd5ec73427eeff73356124760a6b1c1f98e3c2997284eeb92117407","observed":"compaction produced one entry per sender session","evidence":["/root/.cache/kdev-control/runs/refused-prompt-ownership/task-03.log"],"sha256":{"/root/.cache/kdev-control/runs/refused-prompt-ownership/task-03.log":"aa6bc8861ed671ef5ebbc9b2470228a2af81fd4defab6e0d49d3ec960be31c89"},"verdict":"pass"},{"id":"interleaved-sessions","attempt":2,"revision":"2bb095dd595b","digest":"ee9a35570169257cc14c7e8ba36f97217fc730374178f46265a78c5a04ffcc93","observed":"two sessions of one task produced one entry each, memory and SQLite, below and at capacity","evidence":["/root/.cache/kdev-control/runs/refused-prompt-ownership/task-03-attempt2.log"],"sha256":{"/root/.cache/kdev-control/runs/refused-prompt-ownership/task-03-attempt2.log":"7fe147b9f709f6c17edfbe0e549ff64af91bd2a8cde13bac701d832104698931"},"verdict":"pass","resolution":"Attempt 1 digest went stale after the rebase onto main and the code commit. Reran the same checks on the committed tree."},{"id":"latest-target-only","attempt":2,"revision":"2bb095dd595b","digest":"ee9a35570169257cc14c7e8ba36f97217fc730374178f46265a78c5a04ffcc93","observed":"existing latest-target-only cases passed with the session key","evidence":["/root/.cache/kdev-control/runs/refused-prompt-ownership/task-03-attempt2.log"],"sha256":{"/root/.cache/kdev-control/runs/refused-prompt-ownership/task-03-attempt2.log":"7fe147b9f709f6c17edfbe0e549ff64af91bd2a8cde13bac701d832104698931"},"verdict":"pass","resolution":"Attempt 1 digest went stale after the rebase onto main and the code commit. Reran the same checks on the committed tree."},{"id":"compaction-sessions","attempt":2,"revision":"2bb095dd595b","digest":"ee9a35570169257cc14c7e8ba36f97217fc730374178f46265a78c5a04ffcc93","observed":"compaction produced one entry per sender session","evidence":["/root/.cache/kdev-control/runs/refused-prompt-ownership/task-03-attempt2.log"],"sha256":{"/root/.cache/kdev-control/runs/refused-prompt-ownership/task-03-attempt2.log":"7fe147b9f709f6c17edfbe0e549ff64af91bd2a8cde13bac701d832104698931"},"verdict":"pass","resolution":"Attempt 1 digest went stale after the rebase onto main and the code commit. Reran the same checks on the committed tree."}]
```
