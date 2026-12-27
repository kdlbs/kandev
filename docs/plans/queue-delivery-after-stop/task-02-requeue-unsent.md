---
id: "02-requeue-unsent"
specification_version: 1
title: "Keep unsent queued messages"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-IDLE-QUEUE-DRAIN-001
acceptance_criteria:
  - AC-TASKS-IDLE-QUEUE-DRAIN-001.5
system_design:
  - ../../specs/tasks/system-design/idle-queue-drain.md
---

# Task 02: Keep unsent queued messages

## Summary

A queued message that Kandev took for dispatch but never sent returns to the head of its
queue. It is no longer discarded with a log line.

## In scope

- In `handleQueuedMessageExecutionError`, requeue when the error is an `agentruntime.RequestNotSentError` and is not `ErrExecutionNotFound`.
- Confirm that the requeue removes the matching `queue_dispatch_claims` row.
- Remove the obsolete dead-letter TODO only if the remaining drop path no longer needs it.

## Out of scope

- Resending messages with an uncertain outcome.
- Plan-comment and managed-input receipts, which already have their own requeue path.

## Acceptance

- A message rejected by the settlement fence stays first in the queue, keeps its ID, has one conversation row, and leaves no dispatch claim.
- An uncertain delivery and a missing execution keep their current handling.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/orchestrator/event_handlers_agent.go",
    "apps/backend/internal/orchestrator/queue_unsent_requeue_test.go",
    "apps/backend/internal/orchestrator/event_handlers_queue_round64_test.go"
  ],
  "scenarios": [
    {
      "id": "fence-rejection-requeues",
      "ac": [
        "AC-TASKS-IDLE-QUEUE-DRAIN-001.5"
      ],
      "owner": "02-requeue-unsent",
      "setup": "queued messages A and B, with a prompt error wrapping ErrPromptSettlementPending in RequestNotSentError",
      "action": "drain the queue",
      "expected": "A then B remain pending, no claim remains, and no immediate second attempt occurs",
      "check": "Go orchestrator test on SQLite",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "retry-delivers-once",
      "ac": [
        "AC-TASKS-IDLE-QUEUE-DRAIN-001.5"
      ],
      "owner": "02-requeue-unsent",
      "setup": "message A requeued after an unsent dispatch",
      "action": "drain again with prompts accepted",
      "expected": "A is delivered once with one conversation row",
      "check": "Go orchestrator test on SQLite",
      "surfaces": []
    },
    {
      "id": "uncertain-not-resent",
      "ac": [
        "AC-TASKS-IDLE-QUEUE-DRAIN-001.5"
      ],
      "owner": "02-requeue-unsent",
      "setup": "dispatch fails with ErrUncertainPromptDelivery",
      "action": "handle the failure",
      "expected": "the message is not requeued",
      "check": "Go orchestrator test",
      "surfaces": []
    }
  ]
}
```

## Verification

Write the regression first and confirm that it fails for the stated reason.
Backend scenarios are nonvisual; their boundary is the Go service or repository.

```bash
(cd apps/backend && go test -trimpath -race ./internal/orchestrator -run 'QueueUnsent|HandleQueuedMessageExecutionError|IdleQueueDrain|Undispatched' -count=1)
```

## Files likely touched

- `apps/backend/internal/orchestrator/event_handlers_agent.go`
- `apps/backend/internal/orchestrator/queue_unsent_requeue_test.go`
- `apps/backend/internal/orchestrator/event_handlers_queue_round64_test.go`

## Dependencies

None.

## Risks

- `RequestNotSentError` also covers a missing client. The sweep requires a ready execution, so such a message waits instead of looping.

## Parallelism

`sequential`

## Inputs

- `requeueMessageForSession` in `event_handlers_agent.go`.
- `event_handlers_queue_round64_test.go`.

## Results

Completed. `handleQueuedMessageExecutionError` now requeues errors matching `*agentruntime.RequestNotSentError` unless `errors.Is(err, executor.ErrExecutionNotFound)`. Verified red phase first (fence-rejected entries dropped), then green with:

- `go test -trimpath -race ./internal/orchestrator -run 'TestQueueUnsent|HandleQueuedMessageExecutionError|IdleQueueDrain|Undispatched' -count=1` -> ok

Review follow-up: `TestQueueUnsent_RetryDeliversOnce` now runs both attempts
through `executeQueuedMessage` on SQLite. It proves one accepted prompt, one
conversation row, and no remaining entry or claim after the retry. An error that
also reports uncertain delivery is never treated as unsent.
