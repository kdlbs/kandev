---
id: "02-control-active-turn"
title: "Stop or interrupt an observed turn"
status: done
wave: 2
depends_on:
  - "01-send-follow-up"
plan: "plan.md"
requirements:
  - REQ-INTEGRATIONS-EXTERNAL-MCP-004
acceptance_criteria:
  - AC-INTEGRATIONS-EXTERNAL-MCP-004.1
  - AC-INTEGRATIONS-EXTERNAL-MCP-004.2
  - AC-INTEGRATIONS-EXTERNAL-MCP-004.3
  - AC-INTEGRATIONS-EXTERNAL-MCP-004.4
  - AC-INTEGRATIONS-EXTERNAL-MCP-004.5
system_design:
  - ../../specs/integrations/system-design/external-mcp-task-conversation.md
---

# Task 02 — Stop or interrupt an observed turn

## Summary

An external client can stop an observed active turn or replace it with a user
follow-up. The same explicit session target and current authorization apply.

## In scope

- Add optional external `active_turn_id` readback to the bounded transcript
  response. Preserve cursor behavior.
- Expose `stop_task_session_kandev` via `CancelAuthorizedTurn`.
- Add `delivery_mode: "interrupt"` and the expected turn field to send.
  Admit the replacement before cancellation. Reuse the repository's replay
  result and the exact-entry dispatch guard from Task 01.
- Update the public External MCP section with discovery, send, status, and
  turn-control examples. Document both transports and the difference between
  a queue receipt and transcript delivery.

## Out of scope

Task-wide termination, backlog clearing, and changes to browser controls.

## Acceptance

1. Stop settles the authorized observed turn and creates no follow-up. A
   sibling, successor turn, or session incarnation is outside its target.
2. Interrupt offers only the exact accepted replacement. Stale turn, changed
   queue entry, and pending barrier cases retain the normal queue outcome.
   Replaying the same client message ID causes no second cancellation.
3. A client must have control access. Interrupt also requires prompt access.
   Agent and automation surfaces cannot call the external actions.

## Verification

Add the stop assertion to `TestExternalMCP_ToolsListOverHTTP`. On the baseline,
the external catalog lacks that tool. Exercise both turn control paths against
the existing backend dispatcher and cancellation coordinator.

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/mcp/server ./internal/backendapp -run '^(TestExternalMCP_ToolsListOverHTTP|TestServerModeExternal_(RegistersCorrectTools|ToolCount)|TestExternalMCPTaskControl_(ObservedTurn|Authorization))$' -count=1)
(cd apps/backend && go test -trimpath -race -tags fts5 ./internal/orchestrator ./internal/orchestrator/handlers -run '^(TestExternalUserTurnControl_ExactReplacement|TestWsCancelTurnValidatesAndScopesRequest|TestCancelTurn_(SuccessorTurnInsideGuardIsNotCancelled|OtherCancellationInFlightIsRefusedNotJoined|CallerContextEndingDoesNotAbortTheDetachedOperation))$' -count=1)
node --test scripts/validate-public-docs.test.mjs
node scripts/validate-public-docs.mjs
```

## Lifecycle evidence

- Use `TestExternalMCPTaskControl_ObservedTurn` for the complete read, stop,
  and continue journey. Assert task and sibling state plus the active turn
  before and after the call. Cover `AC-INTEGRATIONS-EXTERNAL-MCP-004.1` through
  `AC-INTEGRATIONS-EXTERNAL-MCP-004.3`.
- In `TestExternalUserTurnControl_ExactReplacement`, use a controlled turnover
  between admission and cancellation. Add queue edit and duplicate request
  interleavings. Assert the scoped prompt and cancellation counts. Verify
  restart recovery of an admitted entry never reissues the interrupt.
- In `TestExternalMCPTaskControl_Authorization`, exercise scoped users, denied
  callers, and rejected non-external dispatch. Assert that rejection reaches
  neither the queue nor the runtime. Cover `AC-INTEGRATIONS-EXTERNAL-MCP-004.5`.

## Files likely touched

- `apps/backend/internal/mcp/server/core_task_tools.go`, `handlers.go`,
  `external_task_message.go`, and the catalog tests from Task 01.
- `apps/backend/internal/mcp/handlers/handlers.go`, `external_task_message.go`,
  and `apps/backend/pkg/websocket/actions.go`.
- `apps/backend/internal/orchestrator/external_user_follow_up.go`,
  `queue_send_now.go`, and new `external_user_turn_control_test.go`.
- `apps/backend/internal/backendapp/external_mcp_task_control_test.go`.
- `docs/public/automation-and-mcp.md`.

## Dependencies

Task 01 supplies the external identity boundary, reusable receipt, exact
session target, and guarded single-entry dispatch. [Task 01](task-01-send-follow-up.md)

## Risks

Separate cancel and send calls can race a replacement turn. Carry the expected
turn into the existing single-entry cancellation guard. The first response can
confirm a dispatch request. The durable receipt confirms only admission.

## Parallelism

Sequential.

## Inputs

- [External MCP requirements](../../specs/integrations/requirements/external-mcp.md)
- [Turn control design](../../specs/integrations/system-design/external-mcp-task-conversation.md#turn-control)
- `TestCancelTurn_SuccessorTurnInsideGuardIsNotCancelled` and
  `TestExecuteSendNowClaimRejectsRecreatedSessionBeforePrompt`.

## Results

Implemented. `get_task_conversation_kandev` accepts `include_active_turn` and
returns `active_turn_id` only while the named session has an active turn.
`stop_task_session_kandev` routes through `CancelAuthorizedTurn` and maps stale
turns or overlapping cancellations to `CONFLICT`.
`send_task_message_kandev` supports `delivery_mode: "interrupt"` with
`expected_turn_id`: it admits the message first, keeps the interrupt entry out
of automatic merging, and offers only that exact entry to the guarded Send Now
replacement path. A stale successor or unavailable dispatch leaves the durable
entry queued; a receipt replay never cancels again. The public External MCP
documentation describes discovery, send, status, interrupt, stop, and the
difference between a queue receipt and transcript delivery.

Review remediation also landed:

- The accepted entry snapshot is carried through the cancellation guard and
  Send Now claim, so a queue edit or merge cannot become the replacement.
- Interrupt uses the execution, prompt-generation, and activity-epoch fence;
  runtime turnover defers without cancelling.
- Live clarification and provider-permission waits keep the turn; the accepted
  follow-up remains queued.
- Conversation active-turn readback uses one transcript/turn snapshot.
- The combined send tool advertises its destructive interrupt capability.

Verification passed:

- `go test -trimpath -tags fts5 ./internal/mcp/server`
- `go test -trimpath -tags fts5 ./internal/orchestrator` (full package)
- `go test -trimpath -tags fts5 ./internal/orchestrator/handlers` (full package)
- `go test -trimpath -race -tags fts5 ./internal/orchestrator -run '^TestExternalUserTurnControl'`
- Focused cases for queue edit before claim, runtime permission/clarification
  ownership, pending FIFO reservation, WIP-blocked idle dispatch, terminal
  state at admission, and read-only receipt polling.
- `node scripts/validate-public-docs.mjs`
