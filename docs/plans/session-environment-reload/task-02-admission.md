---
id: "02-admission"
specification_version: 1
title: "Admit one safe reload per session"
status: pending
wave: 2
depends_on: ["01-lifecycle-reload"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-SESSION-ENV-RELOAD-001
acceptance_criteria:
  - AC-EXECUTORS-SESSION-ENV-RELOAD-001.2
  - AC-EXECUTORS-SESSION-ENV-RELOAD-001.4
  - AC-EXECUTORS-SESSION-ENV-RELOAD-001.7
  - AC-EXECUTORS-SESSION-ENV-RELOAD-001.8
  - AC-EXECUTORS-SESSION-ENV-RELOAD-001.9
system_design:
  - ../../specs/executors/system-design/session-environment-reload.md
---

# Task 02: Admit one safe reload per session

## Summary

Add `Service.RequestEnvironmentReload` and the `session.reload_environment` WebSocket action. The
orchestrator authorizes the caller, rejects busy, stale, and duplicate requests, claims the session
before the restart, keeps reset and reload from overlapping, and publishes
`session.environment_reload` with codes and key names only.

## In scope

- Authorization through `authorizeSessionControl`; server-derived task, environment, and execution.
- Per-session in-flight guard; `busy`, `in_progress`, `stale_view`, `not_pending`, and
  `reset_active` rejections.
- Settled checks: `WAITING_FOR_INPUT`, no context reset, pending clarification, pending permission,
  queued message, or agent background work (port `sessionHasAgentWork`).
- `WAITING_FOR_INPUT` to `STARTING` claim, cleanup-barrier read, and the reset-side recheck with
  claim cancellation (port from commit `84e9ec4e40`).
- Workflow and prompt fencing during the restart; return to `WAITING_FOR_INPUT`.
- `session.environment_reload` event and sanitized logs and span attributes.
- Runtime facade entry points for the orchestrator.

## Out of scope

- Lifecycle reload internals (task 01).
- Web presentation (task 03).

## Acceptance

- Two concurrent requests, or a request with an outdated execution ID or no verified pending change,
  stop nothing; exactly one reload runs for a valid request.
- A reset claimed before the `STARTING` claim makes the reload fail with `reset_active`; a reload
  that claimed first makes the reset return `ErrSessionRunning`; the two never both proceed.
- A reload does not change the workflow step, publish turn completion, or alter a sibling session's
  agent, record, or freshness.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agent/runtime/environment_reload.go",
    "apps/backend/internal/events/types.go",
    "apps/backend/internal/gateway/websocket/session_notifications.go",
    "apps/backend/internal/orchestrator/environment_reload.go",
    "apps/backend/internal/orchestrator/environment_reload_logging_test.go",
    "apps/backend/internal/orchestrator/environment_reload_reset_test.go",
    "apps/backend/internal/orchestrator/environment_reload_test.go",
    "apps/backend/internal/orchestrator/handlers/environment_reload.go",
    "apps/backend/internal/orchestrator/handlers/handlers.go",
    "apps/backend/internal/orchestrator/idle_session_reaper.go",
    "apps/backend/internal/orchestrator/service.go",
    "apps/backend/internal/task/service/service_task_environment_reset_race_test.go",
    "apps/backend/internal/task/service/service_task_environments.go",
    "apps/backend/pkg/websocket/actions.go"
  ],
  "scenarios": [
    {
      "id": "admission",
      "ac": ["AC-EXECUTORS-SESSION-ENV-RELOAD-001.4", "AC-EXECUTORS-SESSION-ENV-RELOAD-001.8"],
      "owner": "02-admission",
      "setup": "Eligible session with a verified pending change; variants with an active turn, a pending permission, a pending clarification, a queued message, an unauthorized caller, and an old execution ID",
      "action": "Send session.reload_environment for each variant, then two concurrent valid requests, then a third after success",
      "expected": "Each variant is rejected with its code and stops nothing; concurrent requests run one reload; the third returns not_pending",
      "check": "go test orchestrator TestEnvironmentReloadAdmission (table) and TestEnvironmentReloadRunsOnce",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "reset-interlock",
      "ac": ["AC-EXECUTORS-SESSION-ENV-RELOAD-001.7"],
      "owner": "02-admission",
      "setup": "Task with two sessions sharing one environment; prepared cleanup job for the reset case; sequenced running checker for the reverse order",
      "action": "Reload while the barrier is held; reset after the reload claimed STARTING; reload one session and read the sibling's record",
      "expected": "reset_active with session back to WAITING_FOR_INPUT; reset returns ErrSessionRunning and cancels its claim; sibling record and agent unchanged",
      "check": "go test orchestrator TestEnvironmentReloadRejectsWhileResetClaimed, TestEnvironmentReloadLeavesSiblingSession; task/service TestResetTaskEnvironmentBacksOffWhenASessionStartsBeforeTheClaim",
      "surfaces": []
    },
    {
      "id": "workflow-and-secrecy",
      "ac": ["AC-EXECUTORS-SESSION-ENV-RELOAD-001.2", "AC-EXECUTORS-SESSION-ENV-RELOAD-001.9"],
      "owner": "02-admission",
      "setup": "Session on a workflow step with turn-complete transitions; a secret value and ID with recognizable markers",
      "action": "Reload successfully and with a conflict failure; capture events, logs, and the WebSocket response",
      "expected": "Step unchanged, no turn-complete or failure event; payloads and logs contain key names and codes but neither marker",
      "check": "go test orchestrator TestEnvironmentReloadKeepsWorkflowStep and environment_reload_logging_test.go",
      "surfaces": []
    }
  ]
}
```

## Verification

Run from the repository root. Record each scenario result with its revision.

- AC-001.4, AC-001.8 (admission): include the request made from an outdated execution ID and the
  request after success.
- AC-001.7 (reset-interlock): use a real SQLite repository for the cleanup barrier.
- AC-001.2, AC-001.9 (workflow-and-secrecy): search captured payloads for the secret value and ID
  markers.

```bash
set -e
(cd apps/backend && go test -trimpath -count=1 ./internal/orchestrator -run 'EnvironmentReload|ResetTaskEnvironment')
(cd apps/backend && go test -trimpath -count=1 ./internal/task/service ./internal/orchestrator/handlers ./internal/gateway/websocket)
(cd apps/backend && go test -trimpath -race -count=1 ./internal/orchestrator -run 'EnvironmentReload')
GOMAXPROCS=8 GOMEMLIMIT=8GiB bash scripts/lint-go-changed $(git diff --name-only origin/main -- 'apps/backend/*.go')
make lint-architecture
git diff --check
```

## Files likely touched

- `apps/backend/internal/orchestrator/environment_reload.go` (new)
- `apps/backend/internal/orchestrator/handlers/environment_reload.go` (new)
- `apps/backend/internal/orchestrator/idle_session_reaper.go`
- `apps/backend/internal/task/service/service_task_environments.go`
- `apps/backend/internal/agent/runtime/environment_reload.go` (new facade)
- `apps/backend/pkg/websocket/actions.go`, `apps/backend/internal/events/types.go`

## Dependencies

Task 01.

## Risks

- The settled checks must match what prompt admission blocks today; a missed signal lets a reload
  stop an agent mid-work. Port `sessionHasAgentWork` with its tests.
- Moving to `STARTING` must not trigger session-start side effects such as workflow entry.

## Parallelism

`sequential`

## Inputs

- [Design: Admission, Events and refresh, Security and observability](../../specs/executors/system-design/session-environment-reload.md)
- `feature/reload-running-task-268`: `orchestrator/environment_reload.go` admission and the reset
  interlock tests from commit `84e9ec4e40`.
