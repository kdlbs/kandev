---
status: draft
system: agents
requirements:
  - REQ-AGENTS-ACP-PROMPT-CANCELLATION-001
  - REQ-AGENTS-ACP-PROMPT-CANCELLATION-002
created: 2026-12-26
owners:
  - kandev
---

# ACP Prompt Cancellation System Design

## Purpose and boundaries

The ACP v1 adapter in `internal/agentctl/server/adapter/transport/acp` and the ACP
v2 adapter in `transport/acpv2` own prompt cancellation, update order, and tool
status. Sections apply to v1 unless they name v2. Task storage owns the turn-end
safety net. The [Claude shell design](claude-background-shell-terminal-evidence.md)
owns detached shell evidence, and the
[turn settlement design](../../tasks/system-design/session-turn-settlement.md)
owns late updates to settled turns.

## Requirement mapping

| Criteria | Design section |
| --- | --- |
| `REQ-AGENTS-ACP-PROMPT-CANCELLATION-001`: 001.1 | [Abort signal](#abort-signal) |
| 001.2, 001.3 | [Cancel and release](#cancel-and-release) |
| 001.4 | [Update admission](#update-admission) |
| 001.5 | [Session load](#session-load) |
| `REQ-AGENTS-ACP-PROMPT-CANCELLATION-002`: 002.1 | [Prompt-end cleanup](#prompt-end-cleanup), [ACP v2](#acp-v2) |
| 002.2 | [Late results](#late-results), [ACP v2](#acp-v2) |
| 002.3 | [Turn-end storage](#turn-end-storage) |

## Abort signal

`signalPromptTurnAbort` reads the current turn, checks `abortCh`, and closes it
in one `promptTurnMu` critical section. All callers use this function.

## Update admission

`notifQueue` is the only order for updates and barriers. One helper admits every
item: ACP updates, Cursor and OpenCode child frames, Copilot native events, and
barriers. A mutex covers both the byte-budget wait and the queue send. A barrier
therefore cannot pass an update that waits for bytes.

The update worker never takes this mutex, so it can always release bytes. The
wait ends when the adapter closes. Prompt generation and receive time are captured
before the wait, so a delayed update keeps its original prompt.

## Session load

While a session loads, the update worker treats its updates as replayed history.
`loadSessionWithReplay` therefore sets the loading state inside a FIFO barrier, so
updates queued earlier are still handled as live. The wait ends with the request
deadline or adapter close. The load then returns that error and sends no request,
and the abandoned barrier does not set the loading state.

## Cancel and release

`updatesCh` stays lossless: a full channel blocks its sender. Cancellation must
not wait for it without a limit.

1. `CancelWithEvidence`, which `Cancel` wraps, sends `session/cancel` first.
2. It queues tool cleanup as a FIFO barrier for every provider, and waits at most
   250 ms. This extends the existing Claude rule. If the wait expires, the
   barrier stays queued.
3. It signals the abort and waits for the prompt within the cancel timeout.

An abandoned prompt queues its own cleanup barrier with the same bound, and then
releases the prompt gate. The barrier flushes the held quota notice, settles
unverified OpenCode launches, and closes open calls. The releasing goroutine does
not take `updateEmitMu`, because a blocked worker can hold it.

`Cancel` and `sendPrompt` use separate timers, so either can expire first. If
`Cancel` expires first, the RPC returns an error with the cause
`ErrTurnCancelNotAcknowledged`. `sendPrompt` handles this as the same abandoned
prompt and keeps reported usage.

`beginPromptTurn` emits `turn_started` through a barrier with the same bound.
Otherwise the next prompt would block on its own event before `session/prompt`.
FIFO order keeps `turn_started` after earlier output and before later updates.

## Prompt-end cleanup

Every path where the turn owns completion runs
`settleUnverifiedOpenCodeBackgroundWork` and then `cancelPromptEndToolCalls`,
after queued updates and before a terminal event that the adapter emits. A
handed-off predecessor closes nothing. The existing preservation rules apply.

When the agent answers a prompt with `end_turn`, the same sweep reports the
calls left open as `complete`. Every other outcome reports them as `cancelled`.

A cancel or abandon barrier can run after the next prompt has started. It leaves
the calls of that prompt open. Each active call records the prompt generation
that opened it.

Capacity evidence reads active calls. The failure path takes that snapshot
before cleanup, so cleanup cannot make a replay look safe.

## Late results

`retiredToolCalls` keeps a payload for each call that the adapter cancelled. The
payload is a display-bounded snapshot. A late final result is normalized into it
and sent with `SettledToolUpdate`. The call does not return to `activeToolCalls`.

At most 128 payloads are kept. The oldest one is released first, and its marker
stays. A late result only repairs the card. It registers no background shell,
output stream, or plugin claim.

The payload is released after one final result. Reuse of the ID, a session
replacement, and adapter close also remove it. Payloads with background work and
Monitor registrations are not restored, so a late frame cannot revive a workload.
Calls that ended normally keep only their existing marker.

## ACP v2

The v2 adapter applies updates in arrival order under one lock, and sends
`session/cancel` without waiting for output. It needs only the outcome rules.

A v2 turn records each call that opens during it, and removes the call at a final
status. When the turn ends with any outcome except `end_turn`, the adapter
projects a `cancelled` status for each remaining call before the terminal event.
This includes a lost connection and an unknown outcome. The projection uses the
merged call state, so a late result keeps its payload without a second store.

These calls stay open:

- A call bound to a child session that is not idle or reports its own background
  work, and calls inside that child.
- A call bound to a terminal that has not exited and that the agent lists as
  background work.
- A call bound to a child session while the agent reports background work.

An idle child completes its launch call, so cleanup no longer tracks that call.

After `end_turn`, v2 keeps its current behavior, because a v2 agent can finish a
call after its turn. The turn-end storage rule covers a call that never finishes.
`toolStatus` also maps `cancelled`, which it currently changes to an empty status.

## Wakeup hold

The [wakeup hold](wakeup-hold.md) after Stop blocks new agent work, but accepts
final tool updates. Cleanup and late results are final updates, so they reach the
card and neither end the hold nor start a turn. The evidence that
`CancelWithEvidence` returns does not change.

## Turn-end storage

`completePendingToolCallsForTurnTx` excludes `cancelled` with the other final
statuses, on SQLite and PostgreSQL. Existing rows are not migrated, because the
original status of a changed row is not known.

## Failure and observability

If output stays blocked, a cleanup stays queued until reading resumes or the
adapter closes. The existing warning reports cleanup that remains queued after a
cancel. No new setting, event, or metric is necessary.
