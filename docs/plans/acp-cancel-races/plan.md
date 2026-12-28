---
created: 2026-12-26
status: done
requirements:
  - REQ-AGENTS-ACP-PROMPT-CANCELLATION-001
  - REQ-AGENTS-ACP-PROMPT-CANCELLATION-002
system_design:
  - ../../specs/agents/system-design/acp-prompt-cancellation.md
legacy_specs: []
---

# Implementation Plan: ACP cancellation races

## Overview

Fix issues [6206](https://github.com/kdlbs/kandev/issues/6206),
[6207](https://github.com/kdlbs/kandev/issues/6207),
[6209](https://github.com/kdlbs/kandev/issues/6209),
[6210](https://github.com/kdlbs/kandev/issues/6210),
[6211](https://github.com/kdlbs/kandev/issues/6211), and
[6212](https://github.com/kdlbs/kandev/issues/6212) in one PR. They share the
same cancel path, update queue, and prompt-end cleanup. Task 01 makes ordering
and release dependable. Task 02 uses that ordering to correct tool outcomes. Task
03 applies the same outcomes to ACP v2, which has the gap of issue 6209 B without
an issue of its own.

## Base branch

This work starts from `main` at `2d63902b6bf5`, which contains
[PR 6251](https://github.com/kdlbs/kandev/pull/6251). That PR changed `Cancel` in
both adapters.

## Root causes

All were reproduced on the base commit. The v1 issues used the tests in the
issues, and the v2 gap used a temporary wire test.

| Issue | Root cause |
| --- | --- |
| 6207 | `signalPromptTurnAbort` checks and closes `abortCh` without a lock. |
| 6210 | `enqueueACPUpdate` waits for bytes before it enters `notifQueue`. A barrier does not wait and passes it. |
| 6206 | `loadSessionWithReplay` sets the loading state at once, so the worker drops older live updates as replay. |
| 6212 | Three waits on the full output have no limit: tool cleanup before `session/cancel`, the abandoned prompt's drain and quota flush, and `turn_started` of the next prompt. The issue reports the first two. |
| 6211 | The abandoned-prompt path returns without `cancelPromptEndToolCalls`. |
| 6209 A | Cancel removes the call payload, so a late result has nowhere to store its text. |
| 6209 B | The prompt error path returns without `cancelPromptEndToolCalls`. |
| 6209 C | The turn-end update does not treat `cancelled` as final. |
| v2 gap | `finishTurn` never closes open calls, and `toolStatus` drops `cancelled`. |

## Scope

### In scope

- Cancel, prompt release, update admission, session load, and tool cleanup in the ACP v1 adapter.
- Open calls at the end of an ACP v2 turn.
- The turn-end status filter in task storage.
- Regression tests at the adapter and task service boundaries.

### Out of scope

- Stopping a process that ignores a cancel (issue 5784).
- Bounded release of prompts that the agent ended normally.
- Repair of rows already stored as `complete`.
- The check mark on failed or cancelled approved calls (issue 6205), which PR 6260 fixed.
- Denied background commands (issue 6253), which need their own PR.
- UI, schema, protocol, and configuration changes.
- Publication is deferred to the assigned PR step.

## Technical approach

Follow the [system design](../../specs/agents/system-design/acp-prompt-cancellation.md).
The fix reuses the FIFO barrier `syncNotifQueueThenBounded`, which Claude
cancellation already uses. It adds one admission mutex, one turn field, and a
payload in the existing `retiredToolCalls` map. A larger or non-blocking output
buffer would lose output or only delay the fault.

| Provider | Change | Fallback |
| --- | --- | --- |
| Claude, verified bridge | Same barrier. `session/cancel` order is unchanged. | Cleanup stays queued |
| Other ACP agents | Cleanup moves from before `session/cancel` to a barrier after it | Cleanup stays queued |
| OpenCode | Unverified launches settle in the same barrier, before the sweep | Existing unknown state |
| Cursor and Copilot child or native frames | Same admission helper | Existing close behavior |
| Any ACP v2 agent | Open calls close on every outcome except `end_turn` | Turn-end storage rule |
| Codex app-server | Not changed | None |

## Retained safety net

The issue test for a stored `in_progress` call still reports `complete`. That is
the behavior in AC-AGENTS-ACP-PROMPT-CANCELLATION-002.3, not a target of this fix.
CI owns the complete `task/repository/sqlite` package.

## Tests

| Criteria | Evidence |
| --- | --- |
| 001.1 to 001.5 | `acp/adapter_cancel_order_test.go` |
| 002.1, 002.2 | `acp/adapter_cancel_outcome_test.go` and `acpv2/open_calls_test.go` |
| 002.3 | `TestSQLiteRepository_CompletePendingToolCallsForTurn` and `TestCompleteTurnKeepsCancelledToolCall` |

## E2E tests

No browser test is necessary. Rendering does not change, and desktop and phone
read the same stored status. The faults need a stopped reader or controlled frame
timing, which a browser cannot create reliably. The task service test reads the
stored card data back.

## Work orders

- [x] [Task 01: Make cancellation ordered and bounded](task-01-ordered-cancel.md)
- [x] [Task 02: Keep truthful tool outcomes](task-02-tool-outcomes.md)
- [x] [Task 03: Close open calls in ACP v2](task-03-v2-tool-outcomes.md)

## Verification results

All work order checks passed on `2d63902b6bf5` with these changes. The complete
v1 and v2 ACP packages passed with `-race`. Each regression test failed first
for the expected reason. The work orders hold the evidence. Publication is
deferred to the PR step, and CI owns the complete task storage packages.

## Risks

- Non-Claude agents now receive `session/cancel` before their calls become
  cancelled. A result already queued then wins, which is intended.
- A healthy but slow worker can delay cancel cleanup or a new prompt by up to
  250 ms for each barrier.
- With blocked output, a permission request of the next prompt can register its
  call outside the queue. An older cleanup could then close that call.
- At most 128 cancelled calls keep a display-bounded payload. A very late result
  of an older call repairs its status without card data.

## Review follow-up

PR 6262 review added these corrections. The system design records the behavior.

- A plain session load stops waiting at its request deadline.
- Delayed cancel cleanup leaves the calls of a later prompt open.
- A late result registers no background shell, output stream, or plugin claim.
- ACP v2 keeps only the terminals that the agent lists as background work, the
  calls of a child with its own background work, and a finished child launch.

Tests are in `acp/adapter_cancel_scope_test.go` and `acpv2/open_calls_test.go`.
The complete v1 and v2 packages passed with `-race`.
