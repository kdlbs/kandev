---
created: 2026-12-29
status: implemented
requirements:
  - REQ-AGENTS-ACP-PROMPT-CANCELLATION-003
system_design:
  - ../../specs/agents/system-design/acp-prompt-cancellation.md
legacy_specs: []
---

# Implementation Plan: Stop before prompt handover

## Overview

A user stopped a prompt two seconds after sending it. The agent ran it anyway, and
the session then stayed on "Working..." with "Delivery is blocked". Task 01 makes
Stop hold before the prompt reaches the agent. Task 02 lets a session recover when
an agent finishes after Stop for any other reason. Task 01 goes first because it
removes the cause of this incident. Task 02 is the safety net.

## Evidence

Observed on build `d21a0236f1`. The code on `03832454ea` has the same paths.

| Time (UTC) | Event |
| --- | --- |
| 22:25:15.642 | Prompt admitted. The turn-change checkpoint starts. |
| 22:25:17.668 | agentctl acknowledges the cancel. No prompt is active there. |
| 22:25:19.762 | The checkpoint times out. |
| 22:25:19.791 | agentctl accepts the prompt. |
| 22:25:27.684 | The cancel escalates. A `cancelled` terminal is stored at sequence 15234. |
| 22:25:30.758 | Late output opens a new turn. The session returns to `RUNNING`. |
| 22:27:34.982 | The real turn end fails to store: `writer_failed`. |

## Root causes

Both were reproduced on `03832454ea` with temporary tests, which were removed.

1. `sendPrompt` in `lifecycle/session.go` does not check for a cancel between
   admission and `triggerPrompt`. With the sender held at
   `beforePromptDispatchHook`, the test agentctl received `agent.cancel` and then
   `agent.prompt`.
2. `markSubmissionTerminalTx` accepts one terminal for each submission. A turn end
   after `CancelDeliverySubmission` returned `agent delivery sequence conflict`.
   `recordDeliveryWriteFailure` stored it as `writer_failed` and blocked delivery.
   The same end without a submission was stored, and delivery stayed open.

## Scope

### In scope

- Stop during the interval from handover registration to the agentctl reply.
- The matching interval between that reply and the first prompt frame, in ACP v1 and
  the Codex app-server.
- Stop while a queued or Send Now sender holds the session guard.
- A turn end that arrives after its prompt was settled as cancelled.

### Out of scope

- Stopping an agent process that ignores a cancel ([issue 5784](https://github.com/kdlbs/kandev/issues/5784)).
- The checkpoint timeout and why the checkpoint was slow.
- Stop before handover registration, while an earlier prompt still owns the sender lock.
- The disk figures in the "Delivery is blocked" notice, and the error text that the log relay omits.
- Repair of sessions that are already stuck. Session recovery remains their path.
- UI, schema, wire protocol, and setting changes.

## Technical approach

Follow [Stop before handover](../../specs/agents/system-design/acp-prompt-cancellation.md#stop-before-handover)
and [Late turn end](../../specs/agents/system-design/acp-prompt-cancellation.md#late-turn-end).

- **Handover:** `prompt_handover.go` gains the dispatch and cancel claims.
  `sendPrompt` creates its dispatch context before the checkpoint and claims
  dispatch before `triggerPrompt`. `cancelAgentExecution` claims cancellation
  before `client.Cancel`.
- **Settlement:** reuse `RequestNotSentError`, `settlePromptDispatchError`, and
  the generation release that cancel escalation uses.
- **Late end:** one check in the agentctl process manager before the terminal write.
  `claimUnnumberedPromptCompletion` already closes the turn and rejects the event
  when a newer prompt runs.

A check for a cancel just before `triggerPrompt` is not sufficient. A Stop that
arrives after that check would still reach agentctl first. A longer checkpoint
limit or no checkpoint only changes the size of the interval.

| Provider | Stop before handover | Late turn end |
| --- | --- | --- |
| ACP v1 agents | Shared backend claim, and a cancel that waits for the first prompt frame | Shared agentctl check |
| ACP v2 agents, including Codex | Shared backend claim. The reply already follows the reservation. | Shared agentctl check |
| Codex app-server | Shared backend claim, and a cancel that waits for the `turn/start` reply | Shared agentctl check |
| Peers without durable delivery | Shared backend claim | Not affected. No journal exists. |
| Passthrough sessions | Not affected. They do not use this sender. | Not affected |

## Tests

| Criteria | Evidence |
| --- | --- |
| 003.1, 003.2, 003.3 | `lifecycle/manager_prompt_handover_cancel_test.go` |
| 003.1, 003.2 | `orchestrator/cancel_before_dispatch_test.go`, and `task/handlers/message_handlers_resume_readiness_test.go` for the sender's reply |
| 003.3 | `transport/acp/adapter_cancel_start_test.go`, `transport/codexappserver/cancel_start_test.go`, and `server/api/prompt_start_test.go` |
| 003.4, 003.5 | `process/delivery_late_terminal_test.go` and `lifecycle/manager_delivery_cancel_test.go` |

## E2E tests

`stop-late-turn-end.spec.ts` (project `chromium`) and
`mobile-stop-late-turn-end.spec.ts` (project `mobile-chrome`) cover 003.4. An ACP v2
mock agent ignores Stop, continues to work, and then ends. ACP v1 cannot show this
case, because its adapter drops the reply of an abandoned prompt. The composer must become
ready without a delivery notice, and a second prompt must get its reply.

The Stop-before-handover race needs a held sender, which a browser cannot create
reliably. The orchestrator test covers its visible result: turn, session state,
cancel message, and next prompt.

## Work orders

- [x] [Task 01: Stop a prompt before the agent receives it](task-01-stop-before-handover.md)
- [x] [Task 02: Close the turn when an agent finishes after Stop](task-02-late-turn-end.md)

## Verification results

Both work orders passed their verification commands. Receipts are in each work order.

- The browser journeys ran with `--host`, because the runner has no Docker access here.
- Go tests ran with the inherited `KANDEV_*` variables unset.
- Go lint on the changed files reported no issues.

## Risks

- Stop, shutdown detach, and dispatch share one mutex. A wait under it can
  deadlock. Hold it only to read or set the claim.
- If a stopped prompt is classified as a retryable unsent prompt, a queue or retry
  path could send it again. Task 01 checks each consumer.
- If a late end is not matched to a cancelled submission, it could hide a real
  journal conflict. Task 02 keeps a negative control for that case.
