---
id: "03-journals"
specification_version: 1
title: "Compact small owned journals"
status: done
wave: 3
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-PLATFORM-DELIVERY-RECLAMATION-003
acceptance_criteria:
  - AC-PLATFORM-DELIVERY-RECLAMATION-003.1
  - AC-PLATFORM-DELIVERY-RECLAMATION-003.2
system_design:
  - ../../specs/platform/system-design/automatic-delivery-reclamation.md
---

# Task 03. Compact small owned journals

## Summary

Reclaim free pages in small bbolt files at idle after successful owner startup. Retain every logical record.

## In scope

- Gate the attempt on exclusive ownership, successful publication, completed recovery, idle delivery, reusable space and disk headroom.
- Prepare a cancellable snapshot and recheck its transaction ID under the swap barrier. Skip stale copies and keep shutdown free of new maintenance.

## Out of scope

Filesystem sweeps, journal deletion, deadline extensions, remote detach and changing ACK semantics.

## Acceptance

- Readiness precedes compaction, allocation falls once, every logical key, value and sequence matches and no work is duplicated.
- Shutdown starts no rewrite, stale snapshots are discarded, close completes within the existing budget and the authoritative file reopens with all records.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agentctl/journal/journal.go",
    "apps/backend/internal/agentctl/journal/journal_allocation_unix.go",
    "apps/backend/internal/agentctl/journal/journal_allocation_windows.go",
    "apps/backend/internal/agentctl/journal/journal_reclaim.go",
    "apps/backend/internal/agentctl/journal/journal_reclaim_test.go",
    "apps/backend/internal/agentctl/journal/metrics.go",
    "apps/backend/internal/agentctl/server/instance/instance.go",
    "apps/backend/internal/agentctl/server/instance/manager.go",
    "apps/backend/internal/agentctl/server/instance/manager_journal_reclaim_test.go",
    "apps/backend/internal/agentctl/server/instance/manager_shutdown_test.go",
    "apps/backend/internal/agentctl/server/process/delivery_journal_set_aside_test.go",
    "apps/backend/internal/agentctl/server/process/delivery_journal_start.go",
    "apps/backend/internal/agentctl/server/process/journal_reclaim.go",
    "apps/backend/internal/agentctl/server/process/journal_reclaim_test.go",
    "apps/backend/internal/agentctl/server/process/manager.go"
  ],
  "scenarios": [
    {
      "id": "compact",
      "ac": [
        "AC-PLATFORM-DELIVERY-RECLAMATION-003.1"
      ],
      "owner": "03-journals",
      "setup": "Create a small fragmented owned journal with acknowledged and unacknowledged events, active and uncertain submissions and nested buckets.",
      "action": "Kill the owner without teardown. Restart, hold the copy, observe readiness, complete recovery, release the idle copy, reopen twice and replay a duplicate.",
      "expected": "Readiness precedes compaction, allocation falls once, every logical key, value and sequence matches and no work is duplicated.",
      "check": "TestSmallJournalReclamation and TestJournalReclamationAfterPublication",
      "surfaces": []
    },
    {
      "id": "failure",
      "ac": [
        "AC-PLATFORM-DELIVERY-RECLAMATION-003.2"
      ],
      "owner": "03-journals",
      "setup": "Use active, detached, inspection, low-disk and expired contexts plus injected copy and swap faults.",
      "action": "Race a late write and teardown against preparation. Kill a subprocess on each side of rename and verify recovery on reopen.",
      "expected": "Shutdown starts no rewrite, stale snapshots are discarded, close completes within the existing budget and the authoritative file reopens with all records.",
      "check": "TestManagerJournalReclamationGuard, TestJournalReclamationCrash and existing journal shutdown tests",
      "surfaces": []
    }
  ]
}
```

## Verification

Prove startup can finish with the compactor paused and shutdown cancels preparation. Record filesystem block counts before and after and compare recursive bucket digests. Verify the normal idle path actually compacts after recovery, even when the previous process was killed.

- AC-PLATFORM-DELIVERY-RECLAMATION-003.1 uses TestSmallJournalReclamation and TestJournalReclamationAfterPublication.
- AC-PLATFORM-DELIVERY-RECLAMATION-003.2 uses TestManagerJournalReclamationGuard, TestJournalReclamationCrash and existing journal shutdown tests.

```bash
set -e
cd apps/backend
go test -trimpath -race ./internal/agentctl/journal -run '^Test(SmallJournalReclamation|JournalReclamation.*|JournalShutdownLifecycle|JournalCloseDuringReplay|AcknowledgmentSkipsCompactionWithoutCopyHeadroom)$' -count=1
go test -trimpath -race ./internal/agentctl/server/instance -run '^TestJournalReclamationAfterPublication$' -count=1
go test -trimpath -race ./internal/agentctl/server/process -run '^TestManager(JournalReclamationGuard|_StopForTeardownCancelsAndDrainsOwnedOperation|_TeardownAdmissionDrainHonorsContextAndRetries)$' -count=1
```

## Files likely touched

- `apps/backend/internal/agentctl/journal/journal.go`
- `apps/backend/internal/agentctl/journal/journal_allocation_unix.go`
- `apps/backend/internal/agentctl/journal/journal_allocation_windows.go`
- `apps/backend/internal/agentctl/journal/journal_reclaim.go`
- `apps/backend/internal/agentctl/journal/journal_reclaim_test.go`
- `apps/backend/internal/agentctl/journal/metrics.go`
- `apps/backend/internal/agentctl/server/instance/instance.go`
- `apps/backend/internal/agentctl/server/instance/manager.go`
- `apps/backend/internal/agentctl/server/instance/manager_journal_reclaim_test.go`
- `apps/backend/internal/agentctl/server/instance/manager_shutdown_test.go`
- `apps/backend/internal/agentctl/server/process/delivery_journal_set_aside_test.go`
- `apps/backend/internal/agentctl/server/process/delivery_journal_start.go`
- `apps/backend/internal/agentctl/server/process/journal_reclaim.go`
- `apps/backend/internal/agentctl/server/process/journal_reclaim_test.go`
- `apps/backend/internal/agentctl/server/process/manager.go`

## Dependencies

None.

## Risks

A write between snapshot and swap could be lost without transaction revalidation. A failed rename must leave the original usable.

## Parallelism

parallel-safe

## Inputs

Use the paired design section for REQ-PLATFORM-DELIVERY-RECLAMATION-003 and the existing owner tests listed above.
This is internal lifecycle behavior. There is no separate API or rendered entry point.

## Results

The three commands pass with the race detector on Linux. macOS and Windows
binaries build. Windows skips the rewrite because it reports no allocated size.

Review found that a kill before the swap left one copy per attempt. The copy now has
one fixed name. The next owner removes it after it takes the journal lock.
The snapshot size is checked before copying, foreground admissions wait for an
active attempt, and the swap rechecks admission before it replaces the journal.

```json
[{"id": "compact", "attempt": 1, "revision": "1344827998eebb0c8d4360f71a19260f4f443616+dirty", "digest": "94306c98f60ae16c7a93d491c4ab196655361bd7298f042f39465624d61535dd", "observed": "The rewrite ran after publication, reduced allocated space once and kept every key, value and sequence.", "evidence": ["~/.cache/kdev-control/runs/automatic-delivery-reclamation/03-journal.log", "~/.cache/kdev-control/runs/automatic-delivery-reclamation/03-instance.log"], "sha256": {"~/.cache/kdev-control/runs/automatic-delivery-reclamation/03-journal.log": "594255d6d0ed4f36b630c0e56a9c3bfca9d468701535913d60476517bdc16d7b", "~/.cache/kdev-control/runs/automatic-delivery-reclamation/03-instance.log": "83882207aaad305e5ed310b7f4fbf81cc10733709c262293a425493d76516076"}, "verdict": "pass"}, {"id": "failure", "attempt": 1, "revision": "1344827998eebb0c8d4360f71a19260f4f443616+dirty", "digest": "94306c98f60ae16c7a93d491c4ab196655361bd7298f042f39465624d61535dd", "observed": "Shutdown started no rewrite, stale snapshots were discarded, and an interrupted replacement left a readable journal.", "evidence": ["~/.cache/kdev-control/runs/automatic-delivery-reclamation/03-journal.log", "~/.cache/kdev-control/runs/automatic-delivery-reclamation/03-process.log"], "sha256": {"~/.cache/kdev-control/runs/automatic-delivery-reclamation/03-journal.log": "594255d6d0ed4f36b630c0e56a9c3bfca9d468701535913d60476517bdc16d7b", "~/.cache/kdev-control/runs/automatic-delivery-reclamation/03-process.log": "d54e82efcedc4657ab219a8c5e08c7abf3ae282f8027d85fe20bfdfbe694b3cf"}, "verdict": "pass"}, {"id": "compact", "attempt": 2, "revision": "9c2c3f60039977827638d6fa211f498c8b7abc02+dirty", "digest": "c3595b6185a50271f2ab8288e628289276d595ff0d1244e187afdf0a2d2682b8", "observed": "The full journal package and the publication test pass with the race detector.", "evidence": ["~/.cache/kdev-control/runs/automatic-delivery-reclamation/r2/03-journal.log", "~/.cache/kdev-control/runs/automatic-delivery-reclamation/r2/03-instance.log"], "sha256": {"~/.cache/kdev-control/runs/automatic-delivery-reclamation/r2/03-journal.log": "694ea5681634215c987cb5c2252a27d8ed89310966cfcb3ebe001b1fe1bad059", "~/.cache/kdev-control/runs/automatic-delivery-reclamation/r2/03-instance.log": "b142ce5fb62a375cff5311e74c77708c4626548b999b95f149fbb0ae345343c6"}, "verdict": "pass", "resolution": "Review found three defects in the first version. This attempt covers the fixes on the final inputs."}, {"id": "failure", "attempt": 2, "revision": "9c2c3f60039977827638d6fa211f498c8b7abc02+dirty", "digest": "c3595b6185a50271f2ab8288e628289276d595ff0d1244e187afdf0a2d2682b8", "observed": "Three kills before the swap left one copy, and reopen removed it with all records intact. Live copies, links and other names stayed. Shutdown started no work.", "evidence": ["~/.cache/kdev-control/runs/automatic-delivery-reclamation/r2/03-journal.log", "~/.cache/kdev-control/runs/automatic-delivery-reclamation/r2/03-process.log"], "sha256": {"~/.cache/kdev-control/runs/automatic-delivery-reclamation/r2/03-journal.log": "694ea5681634215c987cb5c2252a27d8ed89310966cfcb3ebe001b1fe1bad059", "~/.cache/kdev-control/runs/automatic-delivery-reclamation/r2/03-process.log": "3e0bd43939eedbcb9eaf63db700723e94650b10ca6cbb03dc02a28ee6469cb4c"}, "verdict": "pass", "resolution": "Review found three defects in the first version. This attempt covers the fixes on the final inputs."}]
```
