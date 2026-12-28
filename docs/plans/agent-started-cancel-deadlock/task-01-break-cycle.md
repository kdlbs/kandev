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
on it, when the provider reports the end of the turn.

## In scope

Turn-end evidence ordering at completion publication.

## Out of scope

Orchestrator ready handling, event bus delivery, retirement of adapters without
turn-end evidence and other cancellation paths.

## Acceptance

1. Stop on an agent-started turn returns while the ready subscriber waits on it.
2. A confirmed turn end does not retire the agent process.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/agent/runtime/lifecycle/manager_events.go","apps/backend/internal/agent/runtime/lifecycle/types.go","apps/backend/internal/agent/runtime/lifecycle/manager_interaction_copilot_async.go","apps/backend/internal/agent/runtime/lifecycle/manager_interaction_agent_started_deadlock_test.go","apps/backend/internal/agent/runtime/lifecycle/manager_interaction_copilot_async_cancel_test.go"],"scenarios":[{"id":"cycle","ac":["AC-TASKS-SESSION-TURN-SETTLEMENT-002.12"],"owner":"01-break-cycle","setup":"Agent-started turn with a ready subscriber that blocks until cancel returns","action":"Cancel with provider end evidence","expected":"Cancel returns and the agent process is kept","check":"go test -race TestAgentStartedCancel and TestCopilotAsyncCancel","surfaces":[]}]}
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

Retirement without turn-end evidence can still wait on a publishing callback.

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
 },
 {
  "id": "cycle",
  "attempt": 2,
  "revision": "39eb4dbc8f-dirty",
  "digest": "018594318edae5922e68231c3727823dfb70a97a3b4f1782529f34a0cbf0fca2",
  "observed": "Race-enabled cancel tests passed. The confirmed turn end case returns and keeps the agent process; it fails with the deadlock when the reorder is reverted.",
  "resolution": "Review found the bounded retirement drain could let a late callback fail a cancelled session and could move the hang to the next prompt. Removed the drain and its scenario case.",
  "evidence": [
   "/Users/cfl12/.cache/kdev-control/runs/agent-started-cancel-deadlock/race-2.txt"
  ],
  "sha256": {
   "/Users/cfl12/.cache/kdev-control/runs/agent-started-cancel-deadlock/race-2.txt": "2e6ee06281af3a0951df2790513a9f7c349483aa0e53d497b9c0a43bb0e8503a"
  },
  "verdict": "pass"
 }
]
```
