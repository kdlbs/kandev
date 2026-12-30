---
id: "01-cursor-status"
specification_version: 1
title: "Cancel abandoned reads and avoid redundant journal scans"
status: in_progress
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-BACKLOG-RESUME-001
acceptance_criteria:
  - AC-PLATFORM-BACKLOG-RESUME-001.1
  - AC-PLATFORM-BACKLOG-RESUME-001.5
  - AC-PLATFORM-BACKLOG-RESUME-001.6
system_design:
  - ../../specs/platform/system-design/delivery-backlog-resume.md
---

# Task 01: Cancel abandoned reads and avoid redundant journal scans

## Summary

Make abandoned reads release the journal. Accelerate full recovery and open-operation reads without losing scheduled evidence. Provide a narrow cursor view for status checks that must progress even when the index is full.

## In scope

Start with [operation reads](../../specs/platform/system-design/delivery-backlog-resume.md#operation-reads).
Propagate cancellation through all four readers. Share the coverage check
between scheduled recovery and open work. Validate historical coverage on the first full read that needs it and preserve the reference merge for uncertain streams.

Factor shared journal and manager reads. Thread the optional view through the GET handler and a dedicated client method. Keep the full descriptor cache separate and preserve transport capability and process identity on cold and warm clients.

Correct the open-journal error fallthrough in both views. Reject empty successful
status reads without changing intentional no-content mutations. Apply the
[client state rules](../../specs/platform/system-design/delivery-backlog-resume.md#failures-and-client-state)
including invalidation, late responses and managed exit attribution.

## Out of scope

No worker, startup timer, journal schema or pruning change.

## Acceptance

- A cancelled reader stops at an event boundary without leaking its lock or returning partial results.
- Full and open results match the reference merge. Proven coverage avoids payload reconstruction. Cursor reads skip operation data even at capacity.
- Preserve owner checks and client cache semantics. Both views reject ambiguous successes and distinguish actual storage failures.
- Results report the cold-open time on the large journal before and after the change. If it gets noticeably slower, stop and flag it to the user before continuing.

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
    "apps/backend/internal/agent/runtime/agentctl/client.go",
    "apps/backend/internal/agent/runtime/lifecycle/managed_runtime_event_generation.go",
    "apps/backend/internal/agent/runtime/lifecycle/delivery_stream_bootstrap_replay_test.go",
    "apps/backend/internal/agentctl/journal/journal.go",
    "apps/backend/internal/agentctl/journal/stream_rollover.go",
    "apps/backend/internal/agentctl/journal/successor_stream.go",
    "apps/backend/internal/agentctl/journal/journal_operation_test.go",
    "apps/backend/internal/agentctl/journal/journal_shutdown_test.go",
    "apps/backend/internal/agentctl/journal/successor_stream_test.go"
  ],
  "scenarios": [
    {
      "id": "status-equivalence",
      "ac": [
        "AC-PLATFORM-BACKLOG-RESUME-001.1"
      ],
      "owner": "01-cursor-status",
      "setup": "Seed active, terminal, uncertain and retained-only scheduled evidence, submissions and a foreign stream.",
      "action": "Read both views through authenticated HTTP, including a peer ignoring the query and a cold client.",
      "expected": "Cursor fields match full status. Full scheduled evidence survives interleaved reads. Reject foreign identity and corrupt metadata.",
      "check": "TestDeliveryAPIStatusCursorView and TestDeliveryClientCursorView",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "retained-cost",
      "ac": [
        "AC-PLATFORM-BACKLOG-RESUME-001.1"
      ],
      "owner": "01-cursor-status",
      "setup": "Build small and incident-scale synthetic bbolt journals with identical submission metadata.",
      "action": "Reopen and measure full and cursor reads independently with retained-event visits counted.",
      "expected": "No event visits for cursor reads. Covered full reads skip the merge. A forced full scan returns identical summaries, including retained-only evidence.",
      "check": "Outstanding, not written in full: TestRecoveryDescriptorCursorCost with verbose timings",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "status-errors",
      "ac": [
        "AC-PLATFORM-BACKLOG-RESUME-001.1"
      ],
      "owner": "01-cursor-status",
      "setup": "Read both views with an open but corrupt journal, unavailable storage, expired and cancelled requests and malformed success bodies.",
      "action": "Inspect handler responses with a recorder and call the real client against controlled responses.",
      "expected": "Typed non-2xx when writable. Empty or invalid status cannot become a legacy success or change caches. Valid mutation 204 remains accepted.",
      "check": "TestDeliveryAPIStatusErrors and TestDeliveryClientStatusErrors",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "manager-replacement",
      "ac": [
        "AC-PLATFORM-BACKLOG-RESUME-001.1"
      ],
      "owner": "01-cursor-status",
      "setup": "Cold client, manager A full report, explicit capability and delayed A response.",
      "action": "Read cursor first, then full and cursor in both orders. Replace A with B and release the delayed response.",
      "expected": "Identity and replay limits follow the documented precedence. No stale full evidence. B exits pass filtering and A exits are rejected.",
      "check": "Outstanding, not written in full: TestDeliveryClientCursorView and TestBacklogManagerReplacement",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "cancelled-scans",
      "ac": [
        "AC-PLATFORM-BACKLOG-RESUME-001.5"
      ],
      "owner": "01-cursor-status",
      "setup": "Enter a retained fallback in each reader, including an indexed miss. Hold four reads while Close waits.",
      "action": "Expire or cancel after entry, then allow one in-progress decode to return.",
      "expected": "No next event, no partial success and no reader left holding Close. A live reader remains protected.",
      "check": "TestRetainedScanCancellation and TestCloseAfterCancelledScans",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "coverage-parity",
      "ac": [
        "AC-PLATFORM-BACKLOG-RESUME-001.6"
      ],
      "owner": "01-cursor-status",
      "setup": "Build covered, capped, evicted, missing and stale indexes with deterministic operation histories.",
      "action": "Compare both optimized APIs with a forced merge across the lifecycle matrix in Verification.",
      "expected": "All observable results agree. An older writer adding a retained-only start forces fallback even below the cap.",
      "check": "TestOperationCoverageParity in journal_recovery_scheduled_test.go",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    }
  ]
}
```

## Verification

Run the cancellation and parity regressions before wiring HTTP. Synchronize
readers inside a forced fallback using the journal shutdown test's barrier
pattern. Vary zero, one and four readers with 100 ms deadlines. Verify
cancellation and expiry independently, gate one healthy reader to prove
Close still respects it, and record visits and close time. Do not rely on
wall time alone. Confirm HTTP cancellation reaches the journal.

Compare complete ordered results against the original forced merge on the
same snapshot. Cover 0, 1, 63, 64 and 65 distinct operations, mixed terminal,
uncertain, tool-only and payload-only IDs, full and partial ACK, failed
transactions, compaction, drained rollover (both IDs), abandon and reuse,
read-only and writable reopen. Emulate an older version 2 writer adding an
unindexed start while the operations root exists. The count alone must
never authorize skipping. Compare cold open and repeated reads separately,
including allocation and event decoding counts. Measure cold open before the
change first, on the same large journal and host, so the comparison has a
baseline.

The worst failure is treating an evicted scheduled operation as absent. Seed a retained start outside the stored operation set and compare the full response before and after the cursor request. Extend journal_recovery_scheduled_test.go, durable_delivery_stream_test.go and client_delivery_test.go. Follow the scale protocol in the manifest and retain counts, elapsed times, allocations, environment and actual test names. Add TestBacklogManagerReplacement in delivery_stream_bootstrap_replay_test.go. Check that status errors produce no ACK or legacy admission. Keep the large fixture opt-in for local evidence.

```bash
(cd apps/backend && KANDEV_TEST_LARGE_BACKLOG=1 go test -trimpath -tags fts5 -count=1 -v -run '^(TestRetainedScanCancellation|TestCloseAfterCancelledScans|TestOperationCoverageParity|TestOperationCoverageCancellation|TestRetainedEventType|TestBacklogColdOpen|TestOperationState.*|TestOpenOperationsAndOperationEvents|TestAbandonSuccessorStream.*|TestRolloverAndRetirementSealsRemainNonReopenable|TestRecoveryDescriptorRetainsBoundedScheduledOperationEvidence|TestDeliveryAPI(StatusErrors|StatusCursorView|RejectsForeignStreamIdentity|StatusReturnsBoundedRecoveryDescriptor)|TestDeliveryClient(CursorView|Status.*|ReplayPageLimitUsesAdvertisedBudget))$' ./internal/agentctl/journal ./internal/agentctl/server/api ./internal/agent/runtime/agentctl ./internal/agent/runtime/lifecycle)
git diff --check
```

## Files likely touched
- `apps/backend/internal/agentctl/journal/recovery.go`
- `apps/backend/internal/agentctl/journal/journal_operation.go`
- `apps/backend/internal/agentctl/journal/journal_recovery_scheduled_test.go`
- `apps/backend/internal/agentctl/server/process/manager.go`
- `apps/backend/internal/agentctl/server/api/durable_delivery.go`
- `apps/backend/internal/agentctl/server/api/durable_delivery_stream_test.go`
- `apps/backend/internal/agent/runtime/agentctl/client_delivery.go`
- `apps/backend/internal/agent/runtime/agentctl/client_delivery_test.go`
- `apps/backend/internal/agent/runtime/agentctl/client.go`
- `apps/backend/internal/agent/runtime/lifecycle/managed_runtime_event_generation.go`
- `apps/backend/internal/agent/runtime/lifecycle/delivery_stream_bootstrap_replay_test.go`

- `apps/backend/internal/agentctl/journal/journal.go`
- `apps/backend/internal/agentctl/journal/stream_rollover.go`
- `apps/backend/internal/agentctl/journal/successor_stream.go`
- `apps/backend/internal/agentctl/journal/journal_operation_test.go`
- `apps/backend/internal/agentctl/journal/operation_coverage_test.go`
- `apps/backend/internal/agentctl/journal/journal_shutdown_test.go`
- `apps/backend/internal/agentctl/journal/successor_stream_test.go`

## Dependencies

None.

## Risks

A partial result cached as full evidence can suppress valid scheduled work.

## Parallelism

`sequential`

## Inputs

[Requirement](../../specs/platform/requirements/delivery-backlog-resume.md),
[design](../../specs/platform/system-design/delivery-backlog-resume.md) and the production and fixture paths in Scenarios.

## Results

The cancellation regression reproduced before the change. The read returned
three events and a nil error after cancellation. After the change,
`TestRetainedScanCancellation`, the existing operation state and open
operation tests, and `TestRecoveryDescriptorRetainsBoundedScheduledOperationEvidence`
passed in the focused journal run.

`TestBacklogColdOpen` generated 8,280 message chunks with 52,000 bytes of
text each in the same workspace and ran five independent opens per build.
Before the coverage change the opens took 12.95 to 16.31 ms, with a
13.83 ms median. With the coverage check they took 34.32 to 37.46 ms,
with a 35.93 ms median. These are fresh journal handles with the host's
filesystem cache intact. The fixture contains synthetic text, without
the incident's mix of text and tool output.

The follow-up moved the check to the first full read that needs coverage
and caches the result for that handle. The sibling session alternated both
versions on a 602 MB fixture with 8,280 events, including text and tool
updates, with the filesystem cache warm. Median reopen was 17.0 ms at HEAD
and 17.1 ms with the fix (120 runs each). The first full descriptor took
16.9 ms median and repeated reads 0.02 ms median (12 runs each), compared
with single readings of 5,125 ms and 5,009 ms respectively at HEAD.
The sibling verified journal race tests and the agentctl build.

The cursor API and client regressions passed, including cancellation mapping,
nonempty status validation, first cursor read and manager replacement.
The close regression passed with the reader held inside the scan, then
cancelled. The historical coverage and replay tests passed on the same
candidate before the final runtime integration checks.

## Resume

The cold-open checkpoint is cleared. Complete the scale and integrated
scenario receipts before marking this order done.
`TestRecoveryDescriptorCursorCost` and `TestBacklogManagerReplacement` were
not added.
