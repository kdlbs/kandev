---
created: 2026-12-26
status: implemented
requirements:
  - REQ-AGENTS-SPAWN-SESSION-EFFECTIVE-PROFILE-001
system_design:
  - ../../specs/agents/system-design/spawn-session-effective-profile.md
legacy_specs: []
---

# Implementation Plan: Spawn Into an Unused Prepared Session

## Overview

Make `spawn_session_kandev` start a task's unused prepared session instead of
adding a second one. One work order covers the launch change, regressions, and
contract text because none is useful alone.

## Root cause

1. An agent creates a child with `start_agent=false`. The task stores the
   creator's effective model and options as a one-time initial runtime seed.
2. A user opens the child. The browser sends `session.launch` with prepare
   intent. The first session row consumes the seed, but no agent starts.
3. The creator calls `spawn_session_kandev` with the same profile. Explicit
   spawns always allocate a row, and the seed is gone. The second session runs
   the profile's base model.

In the observed case the seed held `gpt-6.2-sol` medium. The prepared session
kept it, and the spawned session ran `gpt-6-luna` xhigh. Database rows and
backend logs confirm the order: create, browser prepare after 30 seconds, spawn
10 seconds later while preparation was still running.

## Scope

### In scope

- Reuse of a sole, unused, matching prepared session by explicit spawns.
- Tool description and public documentation for the exception.

### Out of scope

- A model or options argument, or a model field in the response, for
  `spawn_session_kandev`.
- Changes to seed consumption, task opening, ordinary workflow launches, or
  dependency launches.
- Repair of existing duplicate sessions.
- Publication is deferred to the assigned PR step.

## Technical approach

- `internal/orchestrator/dependency_prepared_session.go`: add
  `claimPreparedSpawnPrimary` beside `claimPreparedDependencyPrimary`. Share the
  existing lock, candidate, profile, executor, and empty-conversation checks.
  Add the sole-session and workflow-recipient checks. Return no claim, not
  `ErrExecutionAlreadyRunning`, when the session has become active.
- `internal/orchestrator/task_operations.go`: call it before
  `prepareSessionForStart` when `opts.PreserveWorkflowSourceBinding` is set, the
  task is not an Office task, and no session is selected. Hold the release until
  `startTask` returns, as the dependency claim does.
- `internal/mcp/server/server.go`: state the exception in the tool description.
- `docs/public/agent-communication.md`: state the exception beside the
  distinct-session rule and in the tool table.

This is the simplest sufficient change. It reuses an existing claim and marker,
and adds no API field, schema, or frontend change.

## Tests

All handler tests use the real handler, orchestrator, and temporary SQLite, with
only the agent runtime faked.

| Criteria | Evidence |
|---|---|
| 001.11 | `internal/mcp/handlers/spawn_session_prepared_test.go`: `TestHandleSpawnSession_StartsUnusedPreparedSession` |
| 001.12 | Same file: `TestHandleSpawnSession_KeepsIneligiblePreparedSession` (table) |
| 001.13 | Same file: `TestHandleSpawnSession_ConcurrentSpawnsClaimPreparedSessionOnce` |
| 001.9, 001.10 | Existing `spawn_session_integration_test.go` and `spawn_session_binding_test.go`, unchanged |

`TestHandleSpawnSession_StartsUnusedPreparedSession` must fail before the change
with two sessions and no runtime override on the launched one.

There is no rendered UI change, so no browser test is planned.

## Work orders

- [x] [Task 01: Start the unused prepared session](task-01-claim-prepared-session.md)

## Verification results

All Task 01 verification commands passed. See the work order Results.

## Risks

- The spawn can arrive while preparation is still running. The claim must wait
  for or join that preparation, never start a second runtime. The first
  regression includes this case.
- A user can change the model in the prepared tab before the spawn. The spawn
  then runs the user's choice.
- A user can have unsent text in the prepared tab. It stays unsent, and a later
  submit follows normal running-session delivery.
