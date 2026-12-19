---
id: "01-lifecycle-reload"
specification_version: 1
title: "Reload the agent in place with the current environment"
status: pending
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-SESSION-ENV-RELOAD-001
acceptance_criteria:
  - AC-EXECUTORS-SESSION-ENV-RELOAD-001.1
  - AC-EXECUTORS-SESSION-ENV-RELOAD-001.3
  - AC-EXECUTORS-SESSION-ENV-RELOAD-001.5
  - AC-EXECUTORS-SESSION-ENV-RELOAD-001.6
system_design:
  - ../../specs/executors/system-design/session-environment-reload.md
---

# Task 01: Reload the agent in place with the current environment

## Summary

Add `Manager.ReloadAgentEnvironment` and `Manager.EnvironmentReloadEligibility` in lifecycle, with
agentctl `unset_env` support. A reload resolves the current environment before it stops anything,
restarts only the agent, restores the same conversation without a `session/new` fallback, and
writes the launch record for the same execution.

## In scope

- Eligibility reasons `not_running`, `passthrough`, `unsupported_executor`, and `cannot_restore`,
  and the `reload` field on the `task.environment.pending` response.
- Preflight through `resolveStrictEnvironment` with the execution's launch policy; `auth_changed`
  and `agentctl_upgrade_required` failures.
- New snapshot and unset keys computed against the previous launch record; snapshot rollback when
  the agent never stopped.
- Restore-only restart options in `restartAgentProcess` and `initializeACPSessionForRestart`.
- agentctl `unset_env`, the `agent-unset-env-v1` capability, remembered unset keys, and filtering in
  shells, the runner, and interactive shells; `StripEnv` for backend-started local terminals.
- Candidate record persisted after success through the existing conditional write.

## Out of scope

- Orchestrator admission, the WebSocket action, events, and the reset interlock (task 02).
- Web presentation (task 03).
- Docker, SSH, Sprites, Kubernetes, and remote-plugin executors.

## Acceptance

- A reload that adds, rotates, and removes keys leaves the restarted agent's child process and a
  new terminal with exactly the current selected values, and the removed key absent even when the
  host environment defines it.
- A conflict or missing secret stops nothing; a load failure after the stop keeps the ACP session
  ID, never calls `session/new`, and leaves the previous record.
- After success, `TaskEnvironmentPending` returns `recorded=true` with no keys; a rotation made
  between the revision read and the restart remains pending.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agent/handlers/task_environment_handlers.go",
    "apps/backend/internal/agent/handlers/task_environment_handlers_test.go",
    "apps/backend/internal/agent/runtime/agentctl/client.go",
    "apps/backend/internal/agent/runtime/agentctl/unset_env_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/environment_conflicts.go",
    "apps/backend/internal/agent/runtime/lifecycle/environment_resolution.go",
    "apps/backend/internal/agent/runtime/lifecycle/launch_environment_record.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_environment_reload.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_environment_reload_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_interaction.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_launch.go",
    "apps/backend/internal/agent/runtime/lifecycle/session.go",
    "apps/backend/internal/agentctl/server/api/agent_unset_env_test.go",
    "apps/backend/internal/agentctl/server/api/identity.go",
    "apps/backend/internal/agentctl/server/api/server.go",
    "apps/backend/internal/agentctl/server/process/interactive_shells.go",
    "apps/backend/internal/agentctl/server/process/manager.go",
    "apps/backend/internal/agentctl/server/process/manager_unset_env_test.go",
    "apps/backend/internal/agentctl/server/process/runner.go",
    "apps/backend/internal/agentctl/server/process/runner_user_shell_strip_test.go",
    "apps/backend/internal/agentctl/server/shell/session.go",
    "apps/backend/internal/agentctl/server/shell/session_test.go",
    "apps/backend/internal/agentctl/types/agent_unset_env.go",
    "apps/backend/internal/gateway/websocket/terminal_handler.go",
    "apps/backend/internal/gateway/websocket/terminal_handler_reload_test.go"
  ],
  "scenarios": [
    {
      "id": "key-replacement",
      "ac": ["AC-EXECUTORS-SESSION-ENV-RELOAD-001.1"],
      "owner": "01-lifecycle-reload",
      "setup": "Worktree execution launched with A=1, B=1 and a provider-excluded key; host environment also defines B",
      "action": "Rotate A, remove B's binding, change the excluded key, reload, then spawn a child process and a new shell in agentctl",
      "expected": "Child and new shell see A=2, no B, and the excluded key unchanged; configure request carries the overlay and unset_env [B]",
      "check": "go test lifecycle TestReloadRemovesUnselectedKeys and agentctl manager_unset_env_test.go child-process assertion",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "restore-only",
      "ac": ["AC-EXECUTORS-SESSION-ENV-RELOAD-001.3", "AC-EXECUTORS-SESSION-ENV-RELOAD-001.5"],
      "owner": "01-lifecycle-reload",
      "setup": "Execution with a saved ACP session ID; fake agentctl that fails resolution in one case and session/load in another",
      "action": "Reload with a conflicting binding, then reload with a failing session/load",
      "expected": "Conflict stops nothing and names the key; load failure returns restore_failed, keeps the ACP session ID, makes no session/new call, and leaves the record",
      "check": "go test lifecycle TestReloadConflictStopsNothing and TestReloadRestoreFailureKeepsResumeIdentity",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "record-write",
      "ac": ["AC-EXECUTORS-SESSION-ENV-RELOAD-001.6"],
      "owner": "01-lifecycle-reload",
      "setup": "Session with a launch record and a pending secret rotation; a second rotation hooked between revision read and restart",
      "action": "Reload, then call TaskEnvironmentPending; repeat after re-opening the store",
      "expected": "Record keeps the execution ID; the first rotation clears, the second stays pending, and the result survives a store re-open",
      "check": "go test lifecycle TestReloadWritesRecordForSameExecution and TestReloadKeepsRotationDuringReloadPending",
      "surfaces": []
    },
    {
      "id": "eligibility",
      "ac": ["AC-EXECUTORS-SESSION-ENV-RELOAD-001.1"],
      "owner": "01-lifecycle-reload",
      "setup": "Sessions on worktree, local_docker, a passthrough agent, an agent without session/load, and a stopped session",
      "action": "Request task.environment.pending for each",
      "expected": "reload is available only for the worktree session; others carry their reason codes and no secret data",
      "check": "go test agent/handlers TestTaskEnvironmentPendingReportsReloadEligibility",
      "surfaces": []
    }
  ]
}
```

## Verification

Run from the repository root. Port the agentctl and restart-option tests from
`feature/reload-running-task-268` and adapt them to the record-based design. Record each scenario
result with its revision.

- AC-001.1 (key-replacement, eligibility): the child-process assertion must read the environment
  of a real spawned process, not the configure request alone.
- AC-001.3, AC-001.5 (restore-only): assert the fake agentctl saw no `session/new` call.
- AC-001.6 (record-write): assert the stored record's execution ID and the pending result after a
  store re-open.

```bash
set -e
(cd apps/backend && go test -trimpath -count=1 ./internal/agent/runtime/lifecycle -run 'Reload|LaunchEnvironment|TaskEnvironmentPending')
(cd apps/backend && go test -trimpath -count=1 ./internal/agentctl/... ./internal/agent/runtime/agentctl/... ./internal/agent/handlers/... ./internal/gateway/websocket/...)
(cd apps/backend && go test -trimpath -race -count=1 ./internal/agent/runtime/lifecycle -run 'Reload')
GOMAXPROCS=8 GOMEMLIMIT=8GiB bash scripts/lint-go-changed $(git diff --name-only origin/main -- 'apps/backend/*.go')
git diff --check
```

## Files likely touched

- `apps/backend/internal/agent/runtime/lifecycle/manager_environment_reload.go` (new)
- `apps/backend/internal/agent/runtime/lifecycle/manager_interaction.go`
- `apps/backend/internal/agent/runtime/lifecycle/launch_environment_record.go`
- `apps/backend/internal/agent/runtime/agentctl/client.go`
- `apps/backend/internal/agentctl/types/agent_unset_env.go` (new)
- `apps/backend/internal/agentctl/server/process/manager.go`, `runner.go`, `interactive_shells.go`
- `apps/backend/internal/agentctl/server/shell/session.go`
- `apps/backend/internal/gateway/websocket/terminal_handler.go`
- `apps/backend/internal/agent/handlers/task_environment_handlers.go`

## Dependencies

None.

## Risks

- `environmentForPreparedLaunch` composes managed credential broker entries with the per-run
  overlay. Replacing only user-manageable keys must keep broker entries intact.
- Restart options must not change the behavior of the existing Restart session action.

## Parallelism

`sequential`

## Inputs

- [Requirements](../../specs/executors/requirements/session-environment-reload.md)
- [Design: In-place reload, Key replacement, Applied record, Eligibility](../../specs/executors/system-design/session-environment-reload.md)
- `feature/reload-running-task-268`: `lifecycle/manager_environment_reload.go` and the agentctl
  unset tests.
