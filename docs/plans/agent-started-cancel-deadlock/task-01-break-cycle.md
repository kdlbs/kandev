---
id: "01-break-cycle"
specification_version: 1
title: "Break the cancellation cycle"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-SESSION-TURN-SETTLEMENT-002
acceptance_criteria:
  - AC-TASKS-SESSION-TURN-SETTLEMENT-002.12
system_design:
  - ../../specs/tasks/system-design/session-turn-settlement.md
---

# Task 01: Break the cancellation cycle

## Summary

Cancellation of an agent-started turn returns while the ready subscriber waits
on it, with or without provider turn-end evidence.

## In scope

Turn-end evidence ordering and the bounded drain during process retirement.

## Out of scope

Orchestrator ready handling, event bus delivery and other cancellation paths.

## Acceptance

1. Stop on an agent-started turn returns while the ready subscriber waits on it.
2. A confirmed turn end does not retire the agent process.
3. Retirement still rejects callbacks from the stopped process.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/agent/runtime/lifecycle/manager_events.go","apps/backend/internal/agent/runtime/lifecycle/types.go","apps/backend/internal/agent/runtime/lifecycle/manager_interaction_copilot_async.go","apps/backend/internal/agent/runtime/lifecycle/manager_interaction_agent_started_deadlock_test.go","apps/backend/internal/agent/runtime/lifecycle/manager_interaction_copilot_async_cancel_test.go"],"scenarios":[{"id":"cycle","ac":["AC-TASKS-SESSION-TURN-SETTLEMENT-002.12"],"owner":"01-break-cycle","setup":"Agent-started turn with a ready subscriber that blocks until cancel returns","action":"Cancel, with provider end evidence and without it","expected":"Cancel returns; confirmed end keeps the process, unconfirmed end retires and fences it","check":"go test -race TestAgentStartedCancel and TestCopilotAsyncCancel","surfaces":[]}]}
```

## Verification

```bash
(cd apps/backend && go test -race -trimpath -tags fts5 -count=1 -v ./internal/agent/runtime/lifecycle -run 'Cancel|AgentStarted|StartupAttempt|TurnEnd|Retire|Wakeup')
git diff --check
```

## Files likely touched

- `apps/backend/internal/agent/runtime/lifecycle/`

## Dependencies

None.

## Risks

A callback that outlives the bounded drain can finish after retirement.

## Parallelism

`sequential`

## Inputs

[Turn settlement](../../specs/tasks/requirements/session-turn-settlement.md) and
its system design.

## Results

```json
[
 {
  "id": "cycle",
  "attempt": 1,
  "revision": "2fcf7076c6",
  "digest": "783cff54170f7b7ac694d7fb82d154fa401e51b41b9009b6f81606cc1b70863c",
  "observed": "Race-enabled cancel tests passed: both deadlock cases return, the confirmed case keeps the agent process and the unconfirmed case retires and fences it. Both failed with the deadlock before the fix.",
  "evidence": [
   "/Users/cfl12/.cache/kdev-control/runs/agent-started-cancel-deadlock/race.txt"
  ],
  "sha256": {
   "/Users/cfl12/.cache/kdev-control/runs/agent-started-cancel-deadlock/race.txt": "a9eeab46e9f513fdf4a3114121e4809eb408ca3378fa2e1d8cde27f47a6b2f5c"
  },
  "verdict": "pass"
 }
]
```
