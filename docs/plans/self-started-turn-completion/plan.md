---
created: 2026-12-26
status: implemented
requirements:
  - REQ-TASKS-STEP-AUTHORITY-001
system_design:
  - ../../specs/tasks/system-design/workflow-completion.md
  - ../../specs/tasks/system-design/workflow-self-started-completion.md
legacy_specs: []
---

# Implementation Plan: Let self-started turns complete their step

## Overview

Fix [issue 6280](https://github.com/kdlbs/kandev/issues/6280). After background work ends, the owning agent can wake itself but cannot signal completion. One work order delivers the recorded continuation and its use at admission together, because neither has an effect alone.

## Root cause

Two defects from [PR 6088](https://github.com/kdlbs/kandev/pull/6088) each cause the refusal:

1. `canonicalDeliveryTurnMetadataTx` stamps a turn without its session ID. `stampTurnWorkflowOwnerEpochTx` then sees a destination mismatch and omits the owner epoch.
2. The MCP endpoint identifies the last prompted turn. `workflowOwnerInvocationIsCurrent` requires the endpoint's turn to be the latest, which is now the self-started turn. `handleWorkflowWait` has the same restriction.

`TestHandleStepComplete_DeliveryFallbackTurn` misses both because its task has no committed route and its request has no invocation ID.

## Scope

### In scope

- Owner epoch and continuation stamps for self-started turns opened by text, reasoning or a tool call.
- Shared admission for `step_complete_kandev` and `wait_for_event_kandev`.

### Out of scope

- Endpoint replacement while an agent is running, schema changes, backfill, UI and refusal wording.
- Public docs. `docs/public/automation-and-mcp.md` already describes the intended behavior.
- Publication is deferred to the assigned PR step.

## Technical approach

- Add `TurnMetaKeyWorkflowInvocationTurnID` in `task/models/self_started_turn.go`.
- Add one repository helper that applies the continuation rule. Call it from `canonicalDeliveryTurnMetadataTx`, which also receives the session ID, and from the `CreateTurnWithStepStamp` variants when the turn has a delivery origin.
- Pass the delivery origin into turn creation from the orchestrator's stream and request paths. `createTurn` already accepts it for message-created turns.
- In `stepCompletionInvocationLaunch`, resolve the bound turn to its recorded continuation. In `currentWorkflowWaitLaunch`, accept that resolved turn. Keep every later check.

A smaller fix that only passes the session ID still fails the reporter's second case. Accepting whichever turn is latest would let an endpoint retired by a newer prompt act for that prompt.

A temporary prototype of the canonical path passed all three of the reporter's cases, the full `mcp/handlers` and `task/repository/sqlite` packages and the related orchestrator tests. It was reverted. It did not cover turns opened by a tool call or waits.

## Tests

| Criterion | Evidence |
| --- | --- |
| 001.3 accepted | `TestSelfStartedOwnerCompletion` in `mcp/handlers/step_complete_self_started_test.go` |
| 001.3 refused | `TestSelfStartedOwnerRefusals` in the same file |
| 001.3 movement | `TestSelfStartedOwnerAdvancesOnce` in `orchestrator/self_started_owner_test.go` |
| 001.3 stamps | `TestSelfStartedTurnContinuationStamp` and `TestPostgresSelfStartedTurnContinuationStamp` in `task/repository/sqlite` |

## Work orders

- [x] [Task 01: Continue the owner's endpoint in self-started turns](task-01-continuation.md)

## Verification results

The work order's verification commands passed, including PostgreSQL. The full `mcp/handlers`, `orchestrator`, `task/models` and `task/repository/sqlite` packages passed. The full `task/service` package has 89 failing tests and subtests in worktree, archive and repository discovery code; the same 89 fail on an unmodified `HEAD` on this machine. These full package runs predate the review corrections, after which the verification commands were rerun. See the work order's Results.

## Risks

- A tool call can reach the backend before the event that creates its turn. The latest turn is then the closed prompted turn and the claim is refused, as it is today for unrouted steps. The work order confirmed this. Nothing is stored, and a retry after the turn exists succeeds.
- Self-started turns created before the upgrade have no continuation. They still need one user message.
- A self-started turn opened by a tool call keeps the existing settlement rule. Its accepted signal moves the task through the watchdog, about 10 minutes after the signal, not at the idle terminal.
