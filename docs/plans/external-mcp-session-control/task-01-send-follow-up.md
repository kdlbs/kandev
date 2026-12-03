---
id: "01-send-follow-up"
title: "Send and confirm a follow-up"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-INTEGRATIONS-EXTERNAL-MCP-001
  - REQ-INTEGRATIONS-EXTERNAL-MCP-003
acceptance_criteria:
  - AC-INTEGRATIONS-EXTERNAL-MCP-001.5
  - AC-INTEGRATIONS-EXTERNAL-MCP-003.1
  - AC-INTEGRATIONS-EXTERNAL-MCP-003.2
  - AC-INTEGRATIONS-EXTERNAL-MCP-003.3
  - AC-INTEGRATIONS-EXTERNAL-MCP-003.4
  - AC-INTEGRATIONS-EXTERNAL-MCP-003.5
  - AC-INTEGRATIONS-EXTERNAL-MCP-003.6
  - AC-INTEGRATIONS-EXTERNAL-MCP-003.7
system_design:
  - ../../specs/integrations/system-design/external-mcp-task-conversation.md
---

# Task 01 — Send and confirm a follow-up

## Summary

An external client can send a plain-text follow-up to a specific task session.
It can confirm acceptance after a lost response and read progress through the
existing transcript tool.

## In scope

- Register the external send and status tools with strict schemas. Add the
  session incarnation to the external session list. Update catalog tests.
- Bind the request to the external transport and user. Check the task/session
  pair and prompt scope before admission and readback.
- Reuse atomic queue admission. Add the minimal receipt projection for status.
  Preserve the authoritative replay result. Reserve the external receipt ID
  namespace against public queue submissions.
- Dispatch an eligible idle follow-up with the exact queue entry and no-turn
  guard. Pass ordinary capacity policy. Route busy sends through queue readiness.

## Out of scope

Turn cancellation and interrupt delivery belong to Task 02. Attachments and a
streaming transcript are separate capabilities.

## Acceptance

1. Through authenticated `/mcp` and legacy SSE, the user sends to an existing
   session. The idle case yields one user transcript message. The busy case
   waits in that session's queue and follows its current drain policy.
2. A retry or a readback after a lost response resolves the original admission.
   A concurrent or post-restart retry creates no second queue entry or prompt.
3. Authorization and incarnation checks precede effects. Cover a viewer, an
   unrelated workspace, a mismatched pair, a replaced session, and a second
   authorized user guessing the first user's message ID. Reject a browser
   queue request that uses an external receipt ID.

## Verification

Run the catalog test with the new tool assertions first. On the baseline,
the external catalog lacks both tools. Then run the focused integration and
queue tests.

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/mcp/server ./internal/backendapp -run '^(TestExternalMCP_ToolsListOverHTTP|TestServerModeExternal_(RegistersCorrectTools|ToolCount)|TestExternalMCPTaskMessages_(Continuation|Authorization))$' -count=1)
(cd apps/backend && go test -trimpath -race -tags fts5 ./internal/orchestrator ./internal/orchestrator/messagequeue -run '^(TestExternalUserFollowUp_(AdmissionAndDispatch|ConcurrentReplay)|TestExternalQueueReceipt_(SurvivesRestart|ScopesOwnerAndIncarnation))$' -count=1)
```

## Lifecycle evidence

- Map idle, running, and starting states to `AC-INTEGRATIONS-EXTERNAL-MCP-003.2`
  in `TestExternalUserFollowUp_AdmissionAndDispatch`. Include Auto-run off for
  pending work and a turn that starts between admission and direct dispatch.
- In the same test, prove that workflow wait, pending user input, and session
  replacement cannot deliver to a successor. Map this case to
  `AC-INTEGRATIONS-EXTERNAL-MCP-003.3`.
- Use `TestExternalUserFollowUp_ConcurrentReplay` for duplicate and changed
  requests. Reopen the queue store in `TestExternalQueueReceipt_SurvivesRestart`.
  After replay, assert a single accepted entry and a single dispatch effect.
- Use the `/mcp` journey to poll with `after` and check `author_type: user`.
  Verify that the client can reconnect with its retained IDs.

## Files likely touched

- `apps/backend/internal/mcp/server/core_registration.go`, `server_test.go`,
  `external_integration_test.go`, and new `external_task_message.go`.
- `apps/backend/internal/mcp/handlers/handlers.go`, `list_task_sessions.go`,
  and new `external_task_message.go`.
- `apps/backend/pkg/websocket/actions.go` and
  `apps/backend/internal/backendapp/helpers.go` for the external service wiring.
- `apps/backend/internal/orchestrator/queue_send_now.go` and new
  `external_user_follow_up.go` and `external_user_follow_up_test.go`.
- `apps/backend/internal/orchestrator/messagequeue/service.go`,
  `repository_admission.go`, `repository_admission_memory.go`, and new
  `external_queue_receipt_test.go`.
- `apps/backend/internal/orchestrator/handlers/queue_handlers.go` for the
  external receipt namespace check.
- `apps/backend/internal/backendapp/external_mcp_task_messages_test.go`.

## Dependencies

None.

## Risks

A split between direct and queued idempotency can duplicate a send when the
runtime changes state during a retry. The single queue receipt must govern
all sends. Refresh authorization on every replay or status read.

## Parallelism

Sequential.

## Inputs

- [External MCP requirements](../../specs/integrations/requirements/external-mcp.md)
- [Send and status design](../../specs/integrations/system-design/external-mcp-task-conversation.md#send-and-status)
- `TestExternalMCPTaskPriorityJourney`, `TestWsQueueMessageReplaysOrdinaryAdmissionWithoutDuplicatingContent`, and `TestSQLiteQueueAdmissionReceiptSurvivesRepositoryRestart`.

## Results

Implemented. The external Core catalog now registers
`send_task_message_kandev` and `get_task_message_status_kandev`; session
discovery includes `session_incarnation_id`. The backend handler derives a
`mcp-ext:` receipt identity from the caller, task, session, incarnation, and
client message ID, then admits through the existing identified queue path.
Exact retries resolve the durable receipt before mutable session checks. An
idle promptable session with one exact queue entry is offered to the existing
single-entry dispatch path; busy or deferred sends stay in the normal queue.
The browser queue action rejects the reserved external namespace.

Review remediation also landed:

- Fresh sends are state-checked after replay resolution inside the admission
  transaction, with a second check at dispatch.
- Idle dispatch now respects initial-brief, reserved FIFO, WIP, dynamic-route,
  fixed-profile, recovery, live clarification, and provider-permission gates.
- Browser Send Now retains its capacity override; external claims use bounded
  capacity.
- Receipt polling is a read-only projection.
- Incarnation and active-turn fields are external-surface projections.

Verification passed:

- `go test -trimpath -tags fts5 ./internal/mcp/server`
- `go test -trimpath -tags fts5 ./internal/orchestrator/messagequeue`
- `go test -trimpath -tags fts5 ./internal/orchestrator -run '^TestExternalUserFollowUp'`
- `go test -trimpath -race -tags fts5 ./internal/orchestrator -run '^TestExternalUserFollowUp_'`
- `go test -trimpath -race -tags fts5 ./internal/orchestrator/messagequeue -run '^TestExternalQueueReceipt'`
- `go test -trimpath -tags fts5 ./internal/orchestrator/handlers -run '^TestWsQueueMessageRejectsExternalAdmissionIdentity$'`
