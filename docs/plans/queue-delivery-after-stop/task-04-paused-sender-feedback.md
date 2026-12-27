---
id: "04-paused-sender-feedback"
specification_version: 1
title: "Tell senders when a queue is paused"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-PARENT-CHILD-MESSAGE-INTERRUPT-001
acceptance_criteria:
  - AC-TASKS-PARENT-CHILD-MESSAGE-INTERRUPT-001.6
system_design:
  - ../../specs/tasks/system-design/parent-child-message-interrupt.md
---

# Task 04: Tell senders when a queue is paused

## Summary

When `message_task_kandev` leaves a message in a paused queue, its result includes
`queue_paused: true`. The sending agent can then report it or choose another action.

## In scope

- Set `queue_paused` once, where `handleMessageTask` builds the response, for every `queued` result.
- Add one sentence about the field to the tool description and `docs/public/agent-communication.md`.

## Out of scope

- Resuming the target queue from the sender.
- The external MCP message tool and stored operation outcomes.

## Acceptance

- Every `queued` return reports a paused queue, and a `sent` result never has the field.
- A failed snapshot read or a replay omits the field without changing the result. The docs do not present absence as proof that Auto-run is ON.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/mcp/handlers/handlers.go",
    "apps/backend/internal/mcp/handlers/message_task_queue_paused_test.go",
    "apps/backend/internal/mcp/server/server.go",
    "docs/public/agent-communication.md"
  ],
  "scenarios": [
    {
      "id": "paused-target",
      "ac": [
        "AC-TASKS-PARENT-CHILD-MESSAGE-INTERRUPT-001.6"
      ],
      "owner": "04-paused-sender-feedback",
      "setup": "target with Auto-run OFF",
      "action": "send through an ordinary queue, an interrupt that errors after insertion, an interrupt that does not dispatch, and workflow promotion",
      "expected": "each result is queued with queue_paused true, one entry is pending, and Auto-run stays OFF",
      "check": "table-driven Go MCP handler test",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "field-absent",
      "ac": [
        "AC-TASKS-PARENT-CHILD-MESSAGE-INTERRUPT-001.6"
      ],
      "owner": "04-paused-sender-feedback",
      "setup": "Auto-run ON; a dispatched interrupt returning sent; a failed snapshot read; and a replayed operation",
      "action": "send the message in each case",
      "expected": "the send succeeds with its existing status and without the field",
      "check": "Go MCP handler test",
      "surfaces": []
    }
  ]
}
```

## Verification

Write the regression first and confirm that it fails for the stated reason.
Backend scenarios are nonvisual; their boundary is the Go service or repository.

```bash
(cd apps/backend && go test -trimpath ./internal/mcp/handlers -run 'MessageTask' -count=1)
(cd apps/backend && go test -trimpath ./internal/mcp/server ./internal/sysprompt -run '.' -count=1)
```

## Files likely touched

- `apps/backend/internal/mcp/handlers/handlers.go`
- `apps/backend/internal/mcp/handlers/message_task_queue_paused_test.go`
- `apps/backend/internal/mcp/server/server.go`
- `docs/public/agent-communication.md`

## Dependencies

None.

## Risks

- Tool description tests can enforce a size or wording limit. Keep the added sentence short.

## Parallelism

`sequential`

## Inputs

- `handleMessageTask` and `queueTaskMessageForIdentity` in `handlers.go`.

## Results

Completed. `handleMessageTask` sets `queue_paused: true` via a snapshot read after dispatch handling when the response status is `queued` and `AutoRun` is false (omitting the field on `sent`, snapshot failures, and replays). Updated the `message_task_kandev` tool description (within the 650-rune limit) and `docs/public/agent-communication.md`.

- `go test -trimpath ./internal/mcp/handlers -run 'MessageTask' -count=1` -> ok
- `go test -trimpath ./internal/mcp/server ./internal/sysprompt -run '.' -count=1` -> ok (16.970s / 0.036s)
