---
id: "04-lifecycle-run-ownership"
title: "Preserve lifecycle run ownership"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-OFFICE-RUN-SETTLE-001
  - REQ-OFFICE-RUN-SETTLE-003
acceptance_criteria:
  - AC-OFFICE-RUN-SETTLE-001.8
  - AC-OFFICE-RUN-SETTLE-001.9
  - AC-OFFICE-RUN-SETTLE-003.7
system_design:
  - ../../specs/office/system-design/run-settlement-integrity.md
---

# Task 04: Preserve lifecycle run ownership

## Summary

Bind each prepared task session to its claimed Office run before the first
prompt. Resolve park and failed-stop events against that run/session identity.
Ignore a delayed session-state event that predates the failed attempt.

## In scope

- Bind the session before dispatch on direct launches, routed launches, and
  ceiling replay.
- Match parks by the claimed run's task session, independent of execution
  profile overrides.
- Fence failed stop fallback by session and preserve terminal run identity.
- Correlate a `STARTING` state event to the deferred failure timestamp.

## Out of scope

- Changing the Office task classification or provider routing policy.
- Persisting deferred failures across backend restarts.

## Acceptance

- A park published before the starter returns settles only its already-bound
  run, even when the session uses an overridden execution profile.
- A delayed failed stop for terminal run A leaves run B claimed on the same task
  and agent.
- A delayed `STARTING` event from before the failed attempt does not consume its
  pending failure.

## Verification

```bash
(cd apps/backend && go test -trimpath -count=1 -race ./internal/office/service -run 'TestParkBeforeLaunchReturnsSettlesBoundSessionWithExecutionProfileOverride|TestAgentStoppedForTerminalPredecessorDoesNotFailSuccessor|TestAgentErrorSessionVerdict_DelayedStartingDoesNotConsumeFailure')
(cd apps/backend && go test -trimpath -count=1 -race ./internal/orchestrator -run 'TestStartTaskWithLaunchContext|TestStartTaskWithRoute')
(cd apps/backend && go test -trimpath -count=1 ./internal/runs/repository/sqlite -run 'TestGetClaimedRunByTaskAndSession_IgnoresExecutionProfileOverride')
(cd apps/backend && go test -trimpath -count=1 ./internal/orchestrator -run 'TestCeilingReplayRestoresCausingRunIDAndSettlesIt')
```

## Files likely touched

- `apps/backend/internal/backendapp/main.go`
- `apps/backend/internal/office/service/run_session_park_settlement.go`
- `apps/backend/internal/office/service/event_subscribers.go`
- `apps/backend/internal/office/service/agent_error_session_verdict.go`
- `apps/backend/internal/orchestrator/task_operations.go`
- `apps/backend/internal/orchestrator/executor/executor.go`
- `apps/backend/internal/runs/repository/sqlite/runs.go`

## Dependencies

None.

## Risks

- If a run/session binding cannot be stored, the first prompt must not be sent.
- Legacy events without a run ID must fail closed when no exact session binding
  exists.

## Parallelism

`sequential`

## Inputs

- AC-OFFICE-RUN-SETTLE-001.8 and .9, and AC-OFFICE-RUN-SETTLE-003.7.
- The run claim, task session, and lifecycle event paths.

## Results

The focused regressions passed in `internal/office/service`,
`internal/runs/repository/sqlite`, `internal/backendapp`, and
`internal/orchestrator`. The tests cover early session binding,
profile-independent park matching, stale failed stops, delayed `STARTING`
delivery, and session binding before a ceiling replay dispatch.
