---
id: "02-quiet-ack"
specification_version: 1
title: "Drain quiet backlogs through verified acknowledgments"
status: in_progress
wave: 2
depends_on: ["01-cursor-status"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-BACKLOG-RESUME-001
acceptance_criteria:
  - AC-PLATFORM-BACKLOG-RESUME-001.2
  - AC-PLATFORM-BACKLOG-RESUME-001.7
system_design:
  - ../../specs/platform/system-design/delivery-backlog-resume.md
---

# Task 02: Drain quiet backlogs through verified acknowledgments

## Summary

Move the worker's ownership check to the cursor view. Demonstrate that it can release a large projected prefix even if activity stops immediately.

## In scope

Retain one worker, bounded request time, retry backoff and the durability gate. Distinguish status, barrier and release delay with safe diagnostics. Exercise concurrent arrivals, duplicate responses and replacement against the real releaser.

Own the [release under pressure](../../specs/platform/system-design/delivery-backlog-resume.md#release-under-pressure)
gate. Measure a healthy incident-scale transaction with eligible payloads and
concurrent readers. Keep the existing transaction and inline compaction.
Implement [stall reporting](../../specs/platform/system-design/delivery-backlog-resume.md#stalled-acknowledgment)
and update the operator guide. Use the existing retry cadence.

## Out of scope

No changes to SQL durability, submission retirement policy, cursor authority or user settings.

## Acceptance

- An idle worker catches up on the same connection and after replacement without waiting for another event.
- A failed barrier, stale owner or invalid cursor cannot discard events. A lost response produces an idempotent retry.

- Report a continuous stall once after five minutes. Confirmed progress rearms the alert.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agentctl/journal/recovery.go",
    "apps/backend/internal/agentctl/journal/journal_operation.go",
    "apps/backend/internal/agentctl/journal/journal_recovery_scheduled_test.go",
    "apps/backend/internal/agentctl/server/process/manager.go",
    "apps/backend/internal/agentctl/server/api/durable_delivery.go",
    "apps/backend/internal/agentctl/server/api/durable_delivery_stream_test.go",
    "apps/backend/internal/agent/runtime/agentctl/client_delivery.go",
    "apps/backend/internal/agent/runtime/agentctl/client_delivery_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/durable_delivery_ack.go",
    "apps/backend/internal/agent/runtime/lifecycle/durable_delivery_ack_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/durable_delivery_ack_replacement_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/delivery_journal_releaser.go",
    "apps/backend/internal/agent/runtime/lifecycle/delivery_journal_releaser_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/durable_delivery_stream.go",
    "apps/backend/internal/agentctl/journal/journal.go",
    "apps/backend/internal/agent/runtime/agentctl/client.go",
    "apps/backend/internal/agent/runtime/lifecycle/managed_runtime_event_generation.go",
    "apps/backend/internal/agent/runtime/lifecycle/delivery_stream_bootstrap_replay_test.go",
    "apps/backend/internal/agentctl/journal/journal_test.go",
    "apps/backend/internal/agentctl/journal/journal_shutdown_test.go",
    "apps/backend/internal/agentctl/journal/disk_capacity_test.go",
    "apps/backend/internal/agentctl/journal/close_test.go",
    "apps/backend/internal/agentctl/journal/stream_rollover.go",
    "apps/backend/internal/agentctl/journal/successor_stream.go",
    "apps/backend/internal/agentctl/journal/journal_operation_test.go",
    "apps/backend/internal/agentctl/journal/successor_stream_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/backlog_recovery_integration_test.go",
    "apps/backend/internal/agentctl/journal/backlog_release_test.go",
    "docs/agent-observability.md"
  ],
  "scenarios": [
    {
      "id": "quiet-drain",
      "ac": [
        "AC-PLATFORM-BACKLOG-RESUME-001.2"
      ],
      "owner": "02-quiet-ack",
      "setup": "Start the real worker and journal with a projected backlog, a failed first status request and a newer pending cursor. Saturate the index to force a slow full-view control.",
      "action": "Release the failure without emitting more output. Lose one successful ACK response and reopen the journal.",
      "expected": "The pinned current peer converges to the highest covered sequence, leaves the suffix replayable and never needs another prompt.",
      "check": "TestDeliveryAckBacklogConverges with journal readback",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "replacement",
      "ac": [
        "AC-PLATFORM-BACKLOG-RESUME-001.2"
      ],
      "owner": "02-quiet-ack",
      "setup": "Hold the barrier or status call and replace the execution, then supply a foreign descriptor.",
      "action": "Fail the barrier, cancel the stale worker and allow only the successor to retry.",
      "expected": "No release on barrier failure or owner mismatch. Only the current owner advances the watermark.",
      "check": "Outstanding, not written in full: TestDeliveryAckBacklogOwnership plus existing replacement and barrier tests",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "release-timeout",
      "ac": [
        "AC-PLATFORM-BACKLOG-RESUME-001.2"
      ],
      "owner": "02-quiet-ack",
      "setup": "Use the 8,280-event fixture with a completed submission retaining its payload and an unprojected suffix.",
      "action": "Expire during payload pruning. Run a healthy atomic release with concurrent readers. Lose a committed response during compaction.",
      "expected": "Readback shows atomic rollback, followed by verified release with the durability barrier, intact suffix and convergence without new output.",
      "check": "Outstanding, not written in full: TestJournalBacklogReleaseRollback and TestDeliveryAckBacklogReleaseTimeout",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "compaction-progress",
      "ac": [
        "AC-PLATFORM-BACKLOG-RESUME-001.2"
      ],
      "owner": "02-quiet-ack",
      "setup": "Cross the compaction threshold with sufficient headroom and repeat below reserve.",
      "action": "Hold the copy, expire the client, release the copy, exercise concurrent read and append and race shutdown separately.",
      "expected": "Committed progress survives reopen, waiters finish after unlock, no unsafe swap or leaked maintenance. Low headroom skips the copy.",
      "check": "TestJournalBacklogCompaction plus shutdown and capacity tests",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "ack-stall",
      "ac": [
        "AC-PLATFORM-BACKLOG-RESUME-001.7"
      ],
      "owner": "02-quiet-ack",
      "setup": "Keep a quiet stream pending with verified acknowledgment unchanged.",
      "action": "Advance through five minutes, retry, add targets, confirm higher progress, stall again and retire the owner.",
      "expected": "Exactly one error per stall, none before threshold or from a retired worker. No payloads or secrets.",
      "check": "TestDeliveryAckStallSignal",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    }
  ]
}
```

## Verification

The highest risk is releasing an uncommitted suffix during replacement. Extend durable_delivery_ack_replacement_test.go with both named scenarios. Capture requests and independent stream metadata before and after reopen. Check a full status control delayed beyond three seconds and a cursor response within the unchanged worker budget. Run the incident-scale case in this order. Time each stage independently. Use journal_test.go for rollback and compaction and durable_delivery_ack_replacement_test.go for release timeout. Force cancellation at the payload-pruning boundary and verify event, payload and watermark state after reopening. Report healthy release timings. Retain rollback, lost-response and
post-compaction liveness tests regardless of timings. A healthy miss blocks
completion for further diagnosis. Use controlled timestamps and an observed
logger in durable_delivery_ack_test.go to exercise the five-minute boundary
without sleeping. Verify fields and severity, including quiet retries,
concurrent arrivals, recovery, cancellation and ownership replacement.

```bash
(cd apps/backend && KANDEV_TEST_LARGE_BACKLOG=1 go test -trimpath -tags fts5 -count=1 -v -run '^(TestJournalBacklog.*|TestJournalReplayCursorAndAcknowledgement|TestJournalCompactionPreservesCommittedRecords|TestAcknowledgmentSkipsCompactionWithoutCopyHeadroom|TestJournalShutdownLifecycle|TestJournalOperationsAfterClose|TestDeliveryAckStallSignal|TestDeliveryAckBacklogConverges|TestDurableDeliveryAckWorkerRetriesHighestCursor|TestDurableAckReplacementUsesCurrentConnectionWithoutNewOutput|TestQuietRecoveredStreamAcknowledgesProjectedCursor|TestDeliveryAckRejectsForeignOwner|TestDeliveryAckOwnerMismatchStopsQuietWorker|TestDeliveryAckSenderAwaitsDurability|TestJournalReleaseBarrierFailureRetainsProgress|TestNoDirectJournalReleaseCalls)$' ./internal/agent/runtime/lifecycle ./internal/agentctl/journal)
git diff --check
```

## Files likely touched
- `apps/backend/internal/agent/runtime/lifecycle/durable_delivery_ack.go`
- `apps/backend/internal/agent/runtime/lifecycle/durable_delivery_ack_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/durable_delivery_ack_replacement_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/delivery_journal_releaser.go`
- `apps/backend/internal/agent/runtime/lifecycle/delivery_journal_releaser_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/durable_delivery_stream.go`
- `apps/backend/internal/agentctl/journal/journal.go`
- `apps/backend/internal/agentctl/journal/journal_test.go`
- `apps/backend/internal/agentctl/journal/journal_shutdown_test.go`
- `apps/backend/internal/agentctl/journal/disk_capacity_test.go`
- `apps/backend/internal/agentctl/journal/close_test.go`

- `docs/agent-observability.md`

## Dependencies

01-cursor-status.

## Risks

A late ACK can discard evidence after an owner change.

## Parallelism

`sequential`

## Inputs

[Requirement](../../specs/platform/requirements/delivery-backlog-resume.md),
[design](../../specs/platform/system-design/delivery-backlog-resume.md) and the production and fixture paths in Scenarios.

## Results

Focused worker tests passed for a quiet recovered stream, replacement, owner refusal and stalled progress. The generated 8,280-event journal verified rollback during submission pruning, then release and inline compaction with a concurrent reader in 126 ms. Reopen confirmed the watermark, pruned payload and unprojected suffix. This timing covers the journal call. The HTTP and durability barrier checks ran separately.

`TestDeliveryAckBacklogConverges` drives the real acknowledgment worker, HTTP
API and journal. With 8,280 events, one projected cursor drained the quiet
backlog in 310 ms. The first response was dropped after commit, and the worker
settled from the cursor without a second release. The unprojected event survived.
Existing owner and replacement tests cover ownership. No
`TestDeliveryAckBacklogOwnership` or `TestDeliveryAckBacklogReleaseTimeout`
was added.
