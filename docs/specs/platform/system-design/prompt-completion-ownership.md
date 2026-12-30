---
status: current
system: platform
requirements:
  - REQ-PLATFORM-PROMPT-COMPLETION-OWNERSHIP-001
  - REQ-PLATFORM-PROMPT-COMPLETION-OWNERSHIP-002
---

# Prompt completion ownership design

## Purpose and boundaries

This design completes the existing generation-ownership contract from ADR 0035.
It covers lifecycle dispatch acknowledgement, completion finalization, and subsequent autonomous completion.
The [workflow reset design](../../tasks/system-design/workflow-step-agent-start-ownership.md) retains cancellation and reset ownership.

## Requirement mapping

| Criteria for REQ-PLATFORM-PROMPT-COMPLETION-OWNERSHIP-001 | Design section |
| --- | --- |
| `.1`, `.2`, `.5` | Completion finalization |
| `.3`, `.4` | Dispatch acknowledgement |
| `.6` | Terminal status ordering |
| `.7` | Captured terminal event |
| `.8` | Terminal event publication |
| `.9` | Terminal admission |
| `.10`, `.11` | Missing-completion compatibility |
| `.13` | Background activity and readiness |

| Criteria for REQ-PLATFORM-PROMPT-COMPLETION-OWNERSHIP-002 | Design section |
| --- | --- |
| `.1`, `.2`, `.4`, `.5` | Refused prompt release |
| `.3` | Refused queue delivery |

## Components and state

The implementation belongs in `apps/backend/internal/agent/runtime/lifecycle/`.

- `SessionManager.sendPrompt` serializes ordinary prompt calls with `promptMu`.
- `finishAcceptedPrompt` handles dispatch-only acknowledgement and blocking completion waiting.
- `claimPromptCompletion` validates execution identity and generation before terminal side effects.
- `finishPromptCompletion` settles terminal state, signals completion, and publishes an immutable terminal event after releasing the lifecycle lock.
- `ExecutionStore` protects execution identity and generation snapshots.

`dispatchedPromptPending` represents unresolved dispatch-only completion, not an unconsumed historical signal.
`promptCompletionGeneration` records an accepted numbered completion.
`promptLifecycleMu` fences acknowledgement bookkeeping and numbered completion processing.
The existing `promptDoneCh` remains the completion channel; this correction adds no competing receiver.

## Completion finalization

Keep generation validation at `claimPromptCompletion`.
A stale, duplicate, or replacement-execution event must return before barrier mutation.

Do not clear the pending flag at the start of the claim.
The claim precedes workspace finalization, transcript flushing, and history publication.
An early clear lets a successor bypass the barrier while those operations still use shared state.

For an accepted numbered success, finish transcript processing and enqueue its completion signal first.
Then clear the pending flag while the existing `promptLifecycleMu` lease still protects the accepted generation.
Clear it before that lease ends and before `AgentReady` publication can admit a successor.
Retain signal-before-`AgentReady` ordering and generation checks in waiting consumers.

For an accepted numbered error, apply FAILED or shutdown STOPPED under the lifecycle lease before signaling completion or clearing pending.
Capture the terminal event payload, terminal status, prompt generation, turn and attempt identity, and failure evidence at that transition.
Then signal completion, clear pending, and release `promptLifecycleMu`.
Persist terminal state, run failure classification or shutdown teardown, and publish the captured `AgentFailed` or `AgentStopped` payload only after unlocking. Terminal logs use the captured status so a later prompt cannot change the reported outcome.
A synchronous subscriber can wait on dispatch acknowledgement ownership without holding the lock acknowledgement needs to run its callback.
A waiting successor observes terminal status after its completion signal and cannot create another prompt generation for that execution.

A waiter that already observed a pending prompt still receives the matching signal.
A later caller can skip the completed barrier and drain the historical signal through the existing `sendPrompt` path.
Neither path clears a successor's barrier.

## Dispatch acknowledgement

Replace the unconditional flag store in `finishAcceptedPrompt` with generation-checked bookkeeping.
Serialize this operation with `promptLifecycleMu` and use the store's identity-aware snapshot when a store exists.
Retain the standalone `SessionManager` path for callers without an execution store.

Set pending only for the same execution and generation when completion has not been accepted.
If completion already owns the generation, keep pending false.
If a successor or replacement owns the state, do not mutate its barrier.
Release locks before `onDispatched`; preserve callback delivery and the dispatch result contract.

The completion mutex spans finalization, so a late acknowledgement cannot observe an unfinished claim as fully finalized.
Preserve lock order: prompt serialization, then prompt lifecycle, then short store access.
Completion handlers must not acquire `promptMu` because its owner can await their signal.

## Background activity and readiness

A READY execution returns to RUNNING only when the main agent starts a turn. The rule
lives in `recordActivityState`, above every structured adapter. An event with
`ParentToolCallID` never starts a turn. Without a parent, a message chunk, reasoning, tool
call, or plan starts one. A permission request starts one unless the adapter marks it as
background or sets `PermissionParentToolCallID`.

A tool update starts a turn only under
[AC-TASKS-SESSION-TURN-SETTLEMENT-002.6](../../tasks/requirements/session-turn-settlement.md):
it must report an active status. A subagent card or an active background workload is not
main-agent work, so its updates do not qualify. The existing
[settled tool origin check](../../tasks/system-design/session-turn-settlement.md#late-command-output-0029-00210)
excludes late output for commands from a completed turn. Existing exclusions for provider
diagnostics remain.

Background events still update activity timestamps and the activity epoch, so idle
suspension and stall detection keep seeing live work. They are still published and stored.

Adapters own attribution. ACP v2 and Codex app-server set `ParentToolCallID` on child
content. ACP v1 also reads the parent from message and thought chunk metadata. It sets
`PermissionParentToolCallID` from recorded tool lineage. That field is separate because a
[held session](../../agents/system-design/wakeup-hold.md#wakeup-guard) stores events with
`ParentToolCallID` as history without notifying the user, which would hide the request.
In ACP v1, child chunks without a provider message ID use a synthetic ID separate from
the main agent's. Child events do not
postpone a pending idle completion once the main agent has been active in that turn.
Child-only activity keeps extending its own idle window. Child content that a provider
sends without any identity remains main-agent content.

## Refused prompt release

`admitPrompt` opens a generation before the transport write. Every later exit from
`sendPrompt` must either mark that generation dispatched or resolve it. The rule lives
in lifecycle, above the ACP v1, ACP v2, and Codex app-server adapters, so it needs no
provider-specific branch.

A failure is proven unsent when it carries `RequestNotSentError` or
`ErrPromptNotDispatched`. That includes a deferred admission, a missing client, and a
failure to save the turn binding. For such a failure, retire the generation under
`promptLifecycleMu` and the store lock, only if the same execution still owns it and it
was never dispatched. Retiring records it in `promptCompletionGeneration`. It publishes
no terminal event and sends no completion signal. If the execution was READY at
admission and no agent activity followed, restore READY so later autonomous activity
still announces RUNNING.

An idle report can arrive between admission and refusal. While a handoff is in progress,
keep only the latest native idle completion that the open generation fenced. After
retirement, process it through the normal completion path. Discard it when the prompt is
dispatched, the execution is replaced, or a newer generation begins. The existing
delivery sequence check prevents a second application.

The replay runs on its own goroutine, so it carries the generation and startup attempt
that received the report. The completion claim rejects it under `promptLifecycleMu` when
either is no longer current, without saving it for the newer generation. A replay does
not record agent activity a second time. Every access to the held report and the
dispatched generation takes `promptLifecycleMu` and then the store lock.

As a backstop, a successful native idle completion can settle an execution whose current
generation was never dispatched and has no handoff in progress. This path does not mark
the generation complete, so a late numbered completion for an uncertain prompt remains
valid. It does not resolve a recovery block. Dispatched generations keep the existing
rejection of unnumbered completions.

Log each unapplied idle completion with the execution, current, dispatched, and completed
generations. These are diagnostics only and create no session message.

## Refused queue delivery

The orchestrator already restores a refused message at the head of the queue. If the
provider reports idle while that dispatch is still unsettled, the drain is skipped. Record
the report on that exact dispatch reservation. Only a successful native idle from the live
execution and current resume attempt counts, so a stale or numbered ready event cannot
cause a retry. After restoring the message and releasing the reservation, the worker
consumes the record once and sets the existing `queuedDispatchDrainPending` flag. A
replacement dispatch needs a report of its own. Do not retry on a timer or immediately
after refusal, because the provider can still be busy. Pause, permission, and recovery
checks continue to apply to the later drain.

## Failure and compatibility

Generation-zero completion retains its existing autonomous-work path.
It remains rejected while a dispatch-only foreground prompt is pending.
Unnumbered events do not gain admission while a dispatched foreground prompt is running.
Startup-owner deferral remains limited to generation-zero process-exit failures; an error attached to a numbered prompt is a terminal prompt result, including before session initialization completes.

Preserve cancellation ownership, timeout behavior, reset cleanup, and blocking-prompt completion consumption.
Update test fixtures that currently require pending state after an already accepted completion.
Do not weaken their ownership, timeout, or next-prompt assertions.
Keep the existing bounded wait without clearing pending state when completion is absent.
Preserve cancellation escalation and its original transport or completion error.
Reject a later prompt request after a numbered completion makes the execution FAILED or STOPPED.
Apply failed/stopped status before releasing the error completion fence, and never publish its synchronous terminal event while holding `promptLifecycleMu`.

The separate recursive startup-lock problem in issue #4149 remains outside this correction.
Tests for this package must not claim that generation-zero completion is safe against that unrelated pending-writer race.
Coordinate release with that repair because this correction allows more valid unnumbered completions through.

## Persistence and interfaces

All changed state is execution-local. There is no migration, new protocol field, API, configuration, or runtime flag.
Provider metadata and notification rendering remain unchanged.

## Verification

Use real lifecycle event handlers for both completion/acknowledgement orders.
Use the existing WebSocket mock for same-execution successor delivery.
Cover blocked finalization, waiting consumers, errors, stale generations, duplicate completions, and replacement executions.
Run cancellation, context-reset, wakeup, and steering compatibility tests under the race detector.

## Related decisions

- [ADR 0035: Prompt generation identity](../../../decisions/0035-version-agent-ready-events-by-prompt-generation.md)

## Implementation plans

- [Dispatch completion and wakeup](../../../plans/dispatch-completion-wakeup/plan.md)
- [Refused prompt ownership](../../../plans/refused-prompt-ownership/plan.md)
- [Background activity prompt readiness](../../../plans/background-activity-prompt-readiness/plan.md)
