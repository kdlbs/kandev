---
created: 2026-12-25
status: implemented
requirements:
  - REQ-TASKS-PARENT-CHILD-MESSAGE-INTERRUPT-001
system_design:
  - ../../specs/tasks/system-design/parent-child-message-interrupt.md
legacy_specs: []
---

# Implementation Plan: Peer message turn ownership

## Overview

A session can stay `RUNNING` with an idle agent and a blocked queue. Two prompt
dispatchers race for one idle session, and the loser closes the turn that the
winner adopted. Task 01 removes the cause. Task 02 makes prompt rollback recover
when a turn disappears for any other reason. This is
[issue 4134](https://github.com/kdlbs/kandev/issues/4134).

## Root cause

Backend logs from a live incident on 2026-12-25 show this order:

1. A direct `message_task` call records its message and opens a turn.
2. A queue drain claims the session as `RUNNING` and adopts that turn.
3. The direct prompt is refused because the session is running.
4. `deleteRecordedUserMessage` calls `AbandonOpenTurns`, which closes the turn.
5. The drain finds no active turn and fails before it reaches the agent.
6. `rollbackPromptClaim` treats the missing turn as a successor and returns.

The ACP frames show a normal `end_turn` for the previous prompt and no later
prompt, so the agent protocol is not involved.

## Scope

### In scope

- Release only the provisional turn of a refused peer message, and only while no
  other prompt uses it.
- Queue a peer message that loses the race.
- Restore an unaccepted claim whose turn is missing.

### Out of scope

- Repairing sessions that are already stranded. A cancel or a backend restart
  recovers them.
- A periodic watchdog, schema changes, and UI changes.
- Turns that go silent after provider acceptance (issue 4118).

## Technical approach

- `internal/task/repository/sqlite/provisional_turn.go`: add
  `ReleaseProvisionalTurn`, one transaction that keeps, removes, or closes a turn.
- `internal/task/service/service_turns.go`: expose it and publish the matching
  turn event. Share the close bookkeeping with `AbandonOpenTurns`.
- `internal/mcp/handlers/handlers.go`: use it in `discardProvisionalTaskMessage`,
  use that helper for every failure in `promptPreparedTaskMessage`, and queue on
  `ErrAgentPromptInProgress`. Remove the session-wide cleanup helper.
- `internal/orchestrator/prompt_claim_missing_turn.go`: restore the claim through
  the existing `UpdateTaskSessionIfCurrentSnapshot`.

A check in the handler alone is not sufficient, because a claim can commit
between the check and the cleanup. The transaction needs no new column or lock.

## Tests

| Criterion | Test |
| --- | --- |
| AC-TASKS-PARENT-CHILD-MESSAGE-INTERRUPT-001.4 | `internal/mcp/handlers/message_task_prompt_race_test.go`, `internal/task/repository/sqlite/provisional_turn_test.go` |
| AC-TASKS-PARENT-CHILD-MESSAGE-INTERRUPT-001.5 | `internal/orchestrator/prompt_claim_missing_turn_test.go` |

The change has no rendered UI, so handler, orchestrator, and repository tests
give the evidence. PostgreSQL runs cover the row lock.

## Work orders

- [x] [Task 01: Release only an unused provisional turn](task-01-provisional-turn.md)
- [x] [Task 02: Restore a claim whose turn is missing](task-02-missing-turn-rollback.md)

## Verification results

- The new handler and orchestrator tests failed on `3d8db10722` before the fix,
  with the closed turn and the `RUNNING` session from the incident.
- `internal/mcp/handlers`, `internal/task/service`, and `internal/task/handlers`
  pass in full. The turn tests in `internal/task/repository/sqlite` pass.
- The full `internal/orchestrator` run had one failure, a new test case that
  wrote the execution to the wrong table. The corrected test passes. Production
  code did not change after that run.
- The race detector is clean for the peer-message and rollback tests.
- The PostgreSQL 16 claim-ordering tests pass.
- Changed-file lint, `sqlguard`, and the `cmd/kandev` build pass.

## Risks

- A turn that stays open after a refusal is adopted by the next prompt. This is
  safer than closing a turn that another prompt uses.
- Any unrelated session write between claim and rollback makes the Task 02
  comparison fail closed, so that session stays `RUNNING`.
