---
created: 2026-12-23
status: implemented
requirements:
  - REQ-TASKS-SESSION-TURN-SETTLEMENT-002
  - REQ-UI-MESSAGE-QUEUE-SEND-NOW-001
system_design:
  - ../../specs/tasks/system-design/session-turn-settlement.md
  - ../../specs/ui/system-design/message-queue-send-now.md
legacy_specs: []
---

# Implementation Plan: Stop Copilot agent-started work

## Overview

At 22:10:21 UTC on December 23, Stop settled the turn. Copilot issued new
50-second shell reads at 22:10:35 and 22:11:31 without a user prompt. The
first Send Now hit the 30-second readiness timeout and workspace teardown
failed with a permission error. The restored message reached the next turn
only after another attempt. These were fresh calls, not updates to old IDs.

## Scope

Confirm interruption before settlement and queued replacement. Preserve
workspace processes, native history, queue ordering and workflow policy.
No UI, schema, protocol, permission or general process cleanup changes.

## Technical approach

`adapter_prompt_cancel.go` returns success without a prompt RPC to join.
`manager_interaction.go` can then return success with no open waiter.
Close this gap in lifecycle, not by hiding ongoing work in the transcript.
Use the [turn settlement design](../../specs/tasks/system-design/session-turn-settlement.md)
and the existing agent-only stop and exit checks in `leftover_agent.go`.
Keep [Send Now](../../specs/ui/system-design/message-queue-send-now.md)
as the sole replacement owner. One order covers both because cancellation
cannot be considered fixed until the same session accepts the next prompt.

| Runtime and ownership | Behavior | Proof |
| --- | --- | --- |
| Copilot ACP, owned agent-started work | Confirm process exit, resume on demand | Stop and replacement scenarios |
| Copilot ACP, numbered or dispatch-only prompt | Keep RPC or dispatch settlement | Control cases |
| Other agents or idle execution | No new teardown | Control cases |
| Stale ownership or uncertain exit | No destructive fallback or replacement | Failure scenario |

## Tests

`manager_interaction_copilot_async_cancel_test.go`: `TestCopilotAsyncCancel`
and its companion cases cover AC-TASKS-SESSION-TURN-SETTLEMENT-002.12,
ownership controls and native resume against a controlled agentctl peer.
`TestLifecycleAdapter_CopilotAsyncResume` checks production adapter wiring.

## E2E tests

`queue_send_now_copilot_test.go`: `TestSendNowCopilotAsync` drives the backend
from queue action through a simulated retired agent manager and persisted
turns for AC-TASKS-SESSION-TURN-SETTLEMENT-002.13 and
AC-UI-MESSAGE-QUEUE-SEND-NOW-001.2, .7 and .10. Nonvisual; no layout changes.

## Work orders

- [x] [Task 01: Confirm interruption before replacement](task-01-interrupt.md)

## Verification results

Implementation verification passed for lifecycle exit confirmation, native replacement, Send Now
queue ownership and the existing cancellation escalation controls.
The CI lint follow-up passed scoped Go lint and repeated the race-enabled
regressions without changing cancellation policy.

## Risks

A stale owner could kill a successor. An unconfirmed stop could permit two
writers. Require ownership and exit evidence, not silence or a timer.
