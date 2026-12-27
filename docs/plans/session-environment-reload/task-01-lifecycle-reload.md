---
id: "01-lifecycle-reload"
specification_version: 1
title: "Reload the agent in place with the current environment"
status: done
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
    "apps/backend/internal/agent/runtime/environment_conflicts.go",
    "apps/backend/internal/agent/runtime/lifecycle/copilot_plugins_process_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/copilot_plugins_review_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/environment_conflicts.go",
    "apps/backend/internal/agent/runtime/lifecycle/environment_resolution.go",
    "apps/backend/internal/agent/runtime/lifecycle/execution_reload_environment.go",
    "apps/backend/internal/agent/runtime/lifecycle/launch_environment_record.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_environment_reload.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_environment_reload_mcp_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_environment_reload_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_execution.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_interaction.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_interaction_copilot_async.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_interaction_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_launch.go",
    "apps/backend/internal/agent/runtime/lifecycle/mcp_restart_client_lease_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/mcp_secret_lifecycle_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/provider_mcp_dispatch.go",
    "apps/backend/internal/agent/runtime/lifecycle/session.go",
    "apps/backend/internal/agent/runtime/lifecycle/types.go",
    "apps/backend/internal/agentctl/server/api/agent_unset_env_test.go",
    "apps/backend/internal/agentctl/server/api/identity.go",
    "apps/backend/internal/agentctl/server/api/server.go",
    "apps/backend/internal/agentctl/server/process/interactive_shells.go",
    "apps/backend/internal/agentctl/server/process/manager.go",
    "apps/backend/internal/agentctl/server/process/manager_unset_env_process_test.go",
    "apps/backend/internal/agentctl/server/process/manager_unset_env_test.go",
    "apps/backend/internal/agentctl/server/process/provider_environment.go",
    "apps/backend/internal/agentctl/server/process/runner.go",
    "apps/backend/internal/agentctl/server/process/runner_user_shell_strip_test.go",
    "apps/backend/internal/agentctl/server/process/testmain_test.go",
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
      "setup": "Worktree execution launched with A=1, B=1; host environment also defines B",
      "action": "Rotate A, remove B's binding, reload, then spawn a child process and a new shell in agentctl",
      "expected": "Child and new shell see A=2 and no B; configure request carries the overlay and unset_env [B]",
      "check": "go test lifecycle TestReloadRemovesUnselectedKeys, agentctl TestReloadedEnvironmentReachesANewChildProcess, shell and runner strip tests, and gateway TestRemovedKeysNotInKeepsKeysTheShellSetsAgain",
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
      "action": "Reload, then compare the stored record with the current definitions",
      "expected": "Record keeps the execution and environment IDs; the first rotation clears and the second stays pending; a write rejected for a replaced execution reports record_failed",
      "check": "go test lifecycle TestReloadRemovesUnselectedKeys, TestReloadKeepsRotationDuringReloadPending, and TestReloadRecordFailureIsReported",
      "surfaces": []
    },
    {
      "id": "eligibility",
      "ac": ["AC-EXECUTORS-SESSION-ENV-RELOAD-001.1"],
      "owner": "01-lifecycle-reload",
      "setup": "Sessions on worktree, local_docker, a passthrough agent, an agent without session/load, and a stopped session; a pending response from a checker reporting each reason",
      "action": "Request task.environment.pending for each",
      "expected": "reload is available only for the worktree session; others carry their reason codes and no secret data",
      "check": "go test lifecycle TestEnvironmentReloadEligibility and agent/handlers TestTaskEnvironmentPendingReportsReloadEligibility",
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
- AC-001.6 (record-write): assert the stored record's execution ID and the pending result. The
  conditional write and its durability stay covered by the existing launch-record store tests.
- Provider-excluded keys never enter a launch record's `Keys`, so reload cannot unset them; the
  existing `SelectSources` tests cover the exclusion.
- Run these tests without `-trimpath`: with it, the cached go-sqlite3 cgo build crashes in
  `sqlite3_open_v2` on this host (lifecycle, handlers, gateway/websocket and transport/acp), on
  clean `main` as well.

```bash
set -e
(cd apps/backend && go test -count=1 ./internal/agent/runtime/lifecycle -run 'Reload|LaunchEnvironment|TaskEnvironmentPending|Restart')
(cd apps/backend && go test -count=1 ./internal/agentctl/... ./internal/agent/runtime/agentctl/... ./internal/agent/handlers/... ./internal/gateway/websocket/...)
(cd apps/backend && go test -race -count=1 ./internal/agent/runtime/lifecycle -run 'Reload')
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

## Results

```json
[
  {
    "id": "key-replacement",
    "attempt": 1,
    "revision": "7073cff62f+worktree",
    "digest": "e093fb3ca871963f778817be0d62df70a808efd7b97cbf36455d8e253f18f8e3",
    "observed": "Reload configured REGION=us and the rotated token with unset_env [OLD_FLAG] while the host defined OLD_FLAG; a real child process started after configure printed QA_ROTATED=v2 and QA_REMOVED_TOKEN unset; shells and user shells strip removed keys unless set again",
    "evidence": [
      "~/.cache/kdev-control/runs/session-environment-reload/task-01/t01-lifecycle-reload-v.log",
      "~/.cache/kdev-control/runs/session-environment-reload/task-01/t01-agentctl-process.log",
      "~/.cache/kdev-control/runs/session-environment-reload/task-01/t01-agentctl-api.log",
      "~/.cache/kdev-control/runs/session-environment-reload/task-01/t01-shell.log",
      "~/.cache/kdev-control/runs/session-environment-reload/task-01/t01-handlers.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/session-environment-reload/task-01/t01-lifecycle-reload-v.log": "976d181d0db5350a22a7cd48551d07de416d62e6d81e121b676926020cbc0a38",
      "~/.cache/kdev-control/runs/session-environment-reload/task-01/t01-agentctl-process.log": "4220b336970895a048505ef83dbd03a867b7b25212027d4e79848e87d7b3c6cd",
      "~/.cache/kdev-control/runs/session-environment-reload/task-01/t01-agentctl-api.log": "057445f9bbbbb51c3cbbff04963dbc26b97b0eaaf315fdd0af211cb34f800118",
      "~/.cache/kdev-control/runs/session-environment-reload/task-01/t01-shell.log": "a9e2a4a4fe16430d6d825bd6637fedad10604f7713f9a8b5e307fcd2d0966309",
      "~/.cache/kdev-control/runs/session-environment-reload/task-01/t01-handlers.log": "dd9360bb6f607de815cc47dcf34391f713d77f794d859c2d7da5513747e43ecb"
    },
    "verdict": "pass"
  },
  {
    "id": "restore-only",
    "attempt": 1,
    "revision": "7073cff62f+worktree",
    "digest": "e093fb3ca871963f778817be0d62df70a808efd7b97cbf36455d8e253f18f8e3",
    "observed": "A conflicting agentctl without unset support and a missing secret stop nothing and configure nothing; a failing session/load returns restore_failed, keeps the ACP session ID, issues no session/new, and leaves the previous record",
    "evidence": [
      "~/.cache/kdev-control/runs/session-environment-reload/task-01/t01-lifecycle-reload-v.log",
      "~/.cache/kdev-control/runs/session-environment-reload/task-01/t01-race.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/session-environment-reload/task-01/t01-lifecycle-reload-v.log": "976d181d0db5350a22a7cd48551d07de416d62e6d81e121b676926020cbc0a38",
      "~/.cache/kdev-control/runs/session-environment-reload/task-01/t01-race.log": "20c5cdc0886228628df1e730b7ca8d41e0bca341ed2dd164545a30c836996dab"
    },
    "verdict": "pass"
  },
  {
    "id": "record-write",
    "attempt": 1,
    "revision": "7073cff62f+worktree",
    "digest": "e093fb3ca871963f778817be0d62df70a808efd7b97cbf36455d8e253f18f8e3",
    "observed": "The stored record keeps exec-1 and env-1 with no pending keys after reload; a rotation hooked during the reload stays pending; a write rejected for a replaced execution returns record_failed",
    "evidence": [
      "~/.cache/kdev-control/runs/session-environment-reload/task-01/t01-lifecycle-reload-v.log",
      "~/.cache/kdev-control/runs/session-environment-reload/task-01/t01-lifecycle.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/session-environment-reload/task-01/t01-lifecycle-reload-v.log": "976d181d0db5350a22a7cd48551d07de416d62e6d81e121b676926020cbc0a38",
      "~/.cache/kdev-control/runs/session-environment-reload/task-01/t01-lifecycle.log": "d0915caf3d75f04c58fae2b124db544a413c2e19b891e1ddbccab02b3f6f5c6f"
    },
    "verdict": "pass"
  },
  {
    "id": "eligibility",
    "attempt": 1,
    "revision": "7073cff62f+worktree",
    "digest": "e093fb3ca871963f778817be0d62df70a808efd7b97cbf36455d8e253f18f8e3",
    "observed": "Eligibility is available only for the restorable worktree session and reports not_running, passthrough, unsupported_executor and cannot_restore otherwise; task.environment.pending carries reload {available, reason} with key names only",
    "evidence": [
      "~/.cache/kdev-control/runs/session-environment-reload/task-01/t01-lifecycle-reload-v.log",
      "~/.cache/kdev-control/runs/session-environment-reload/task-01/t01-handlers.log",
      "~/.cache/kdev-control/runs/session-environment-reload/task-01/t01-lint.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/session-environment-reload/task-01/t01-lifecycle-reload-v.log": "976d181d0db5350a22a7cd48551d07de416d62e6d81e121b676926020cbc0a38",
      "~/.cache/kdev-control/runs/session-environment-reload/task-01/t01-handlers.log": "dd9360bb6f607de815cc47dcf34391f713d77f794d859c2d7da5513747e43ecb",
      "~/.cache/kdev-control/runs/session-environment-reload/task-01/t01-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass"
  },
  {
    "id": "key-replacement",
    "attempt": 2,
    "revision": "697b2d8aab+worktree",
    "digest": "8606c0236d27be9933eb2bc37583db444697de0538a27bbf389081cc0aeb8416",
    "observed": "Reload still configures the rotated values with unset_env [OLD_FLAG]; a real child process prints QA_ROTATED=v2 and QA_REMOVED_TOKEN unset; shells strip removed keys unless set again",
    "evidence": [
      "~/.cache/kdev-control/runs/session-environment-reload/task-01/attempt-2/t01-lifecycle-reload-v.log",
      "~/.cache/kdev-control/runs/session-environment-reload/task-01/attempt-2/t01-agentctl-process.log",
      "~/.cache/kdev-control/runs/session-environment-reload/task-01/attempt-2/t01-agentctl-api.log",
      "~/.cache/kdev-control/runs/session-environment-reload/task-01/attempt-2/t01-shell.log",
      "~/.cache/kdev-control/runs/session-environment-reload/task-01/attempt-2/t01-handlers.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/session-environment-reload/task-01/attempt-2/t01-lifecycle-reload-v.log": "1be115d7924b59b0c4d983286119f6b3481ea97741259c6afd87307c5e16b19c",
      "~/.cache/kdev-control/runs/session-environment-reload/task-01/attempt-2/t01-agentctl-process.log": "1c78b865ee10acc3665f703975e3cfab71015b1771801274bdb6643a56ba52ab",
      "~/.cache/kdev-control/runs/session-environment-reload/task-01/attempt-2/t01-agentctl-api.log": "f6e700dfa188c00c3563ec9015a65aee7eed43e98bfd225781fb8aefe857877a",
      "~/.cache/kdev-control/runs/session-environment-reload/task-01/attempt-2/t01-shell.log": "469e9e7c6970c9d2799d642298dbbf4f5232631ce5c5e4c026d98c6be8ab99a2",
      "~/.cache/kdev-control/runs/session-environment-reload/task-01/attempt-2/t01-handlers.log": "61a53bf8b0d6484e0aacc96f65ee24f6252e813a36d96d8118ce9d96b6125bba"
    },
    "verdict": "pass",
    "resolution": "Task 02 added EnvironmentReloadPending, a reload span, and the runtime facade to task-01 inputs and changed the linked design; the checks were rerun on the new inputs"
  },
  {
    "id": "restore-only",
    "attempt": 2,
    "revision": "697b2d8aab+worktree",
    "digest": "8606c0236d27be9933eb2bc37583db444697de0538a27bbf389081cc0aeb8416",
    "observed": "Conflict and missing-secret cases stop and configure nothing; a failing session/load returns restore_failed, keeps the ACP session ID, issues no session/new, and leaves the record",
    "evidence": [
      "~/.cache/kdev-control/runs/session-environment-reload/task-01/attempt-2/t01-lifecycle-reload-v.log",
      "~/.cache/kdev-control/runs/session-environment-reload/task-01/attempt-2/t01-race.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/session-environment-reload/task-01/attempt-2/t01-lifecycle-reload-v.log": "1be115d7924b59b0c4d983286119f6b3481ea97741259c6afd87307c5e16b19c",
      "~/.cache/kdev-control/runs/session-environment-reload/task-01/attempt-2/t01-race.log": "ef893e3712505fe0a6d1d98e4f12f1d5d128c34ee59ae1784408ae9b0c720042"
    },
    "verdict": "pass",
    "resolution": "Task 02 added EnvironmentReloadPending, a reload span, and the runtime facade to task-01 inputs and changed the linked design; the checks were rerun on the new inputs"
  },
  {
    "id": "record-write",
    "attempt": 2,
    "revision": "697b2d8aab+worktree",
    "digest": "8606c0236d27be9933eb2bc37583db444697de0538a27bbf389081cc0aeb8416",
    "observed": "The record keeps exec-1 and env-1; EnvironmentReloadPending is false after launch, true after a rotation, and false after reload; a rotation during reload stays pending; a rejected write returns record_failed",
    "evidence": [
      "~/.cache/kdev-control/runs/session-environment-reload/task-01/attempt-2/t01-lifecycle-reload-v.log",
      "~/.cache/kdev-control/runs/session-environment-reload/task-01/attempt-2/t01-lifecycle.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/session-environment-reload/task-01/attempt-2/t01-lifecycle-reload-v.log": "1be115d7924b59b0c4d983286119f6b3481ea97741259c6afd87307c5e16b19c",
      "~/.cache/kdev-control/runs/session-environment-reload/task-01/attempt-2/t01-lifecycle.log": "00f7b1dccf7c8a17952e48641ded11eec31b587adb1114704981c8bedc13cc8f"
    },
    "verdict": "pass",
    "resolution": "Task 02 added EnvironmentReloadPending, a reload span, and the runtime facade to task-01 inputs and changed the linked design; the checks were rerun on the new inputs"
  },
  {
    "id": "eligibility",
    "attempt": 2,
    "revision": "697b2d8aab+worktree",
    "digest": "8606c0236d27be9933eb2bc37583db444697de0538a27bbf389081cc0aeb8416",
    "observed": "Eligibility is available only for the restorable worktree session with reasons otherwise; task.environment.pending carries reload {available, reason} with key names only",
    "evidence": [
      "~/.cache/kdev-control/runs/session-environment-reload/task-01/attempt-2/t01-lifecycle-reload-v.log",
      "~/.cache/kdev-control/runs/session-environment-reload/task-01/attempt-2/t01-handlers.log",
      "~/.cache/kdev-control/runs/session-environment-reload/task-01/attempt-2/t01-lint.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/session-environment-reload/task-01/attempt-2/t01-lifecycle-reload-v.log": "1be115d7924b59b0c4d983286119f6b3481ea97741259c6afd87307c5e16b19c",
      "~/.cache/kdev-control/runs/session-environment-reload/task-01/attempt-2/t01-handlers.log": "61a53bf8b0d6484e0aacc96f65ee24f6252e813a36d96d8118ce9d96b6125bba",
      "~/.cache/kdev-control/runs/session-environment-reload/task-01/attempt-2/t01-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass",
    "resolution": "Task 02 added EnvironmentReloadPending, a reload span, and the runtime facade to task-01 inputs and changed the linked design; the checks were rerun on the new inputs"
  },
  {
    "id": "key-replacement",
    "attempt": 3,
    "resolution": "The branch was rebased onto main at cfe6b9455b, which changed the shared restart path and other inputs; the checks were rerun on the rebased tree.",
    "revision": "f0023e049c",
    "observed": "The lifecycle run and the agentctl packages passed: reload unsets removed keys for the agent, a real child process, and shells. The package run's only failure was TestNewAgentProcessGenerationRejectsOldTurnProcessGroupHandles, which also fails intermittently on main. The full lifecycle package failed only its two Cursor CLI tests, which fail on main on this host too.",
    "digest": "db38039b7f890957ac4ec4090e95056d959d7d1f19f269fafdd3cbf47191dc63",
    "verdict": "pass",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-f0023e049c/go-lifecycle.log",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-f0023e049c/go-packages.log",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-f0023e049c/go-lifecycle-full.log"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-f0023e049c/go-lifecycle.log": "2334081ca357f3a4868a23e4eb395f0c136da0227dfae6d8d60988c83e90da76",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-f0023e049c/go-packages.log": "a4425b989f03981408be85f06866e7bdbcd4f3b77f483f1359c709c98b5c6a33",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-f0023e049c/go-lifecycle-full.log": "eac1a2fdc706fbe608448989b5e88d20859828751672130d3f38ede500fcf689"
    }
  },
  {
    "id": "restore-only",
    "attempt": 3,
    "resolution": "The branch was rebased onto main at cfe6b9455b, which changed the shared restart path and other inputs; the checks were rerun on the rebased tree.",
    "revision": "f0023e049c",
    "observed": "The lifecycle run passed, also under the race detector: conflicts and missing secrets stop nothing, and a failed restore keeps the ACP session ID without session/new.",
    "digest": "db38039b7f890957ac4ec4090e95056d959d7d1f19f269fafdd3cbf47191dc63",
    "verdict": "pass",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-f0023e049c/go-lifecycle.log",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-f0023e049c/go-race.log"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-f0023e049c/go-lifecycle.log": "2334081ca357f3a4868a23e4eb395f0c136da0227dfae6d8d60988c83e90da76",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-f0023e049c/go-race.log": "5c10665977a8454b4a588252901b87c0d80480bbc50497ad3210562df84630cc"
    }
  },
  {
    "id": "record-write",
    "attempt": 3,
    "resolution": "The branch was rebased onto main at cfe6b9455b, which changed the shared restart path and other inputs; the checks were rerun on the rebased tree.",
    "revision": "f0023e049c",
    "observed": "The lifecycle run passed: reload writes the record for the same execution, and a rotation during reload stays pending.",
    "digest": "db38039b7f890957ac4ec4090e95056d959d7d1f19f269fafdd3cbf47191dc63",
    "verdict": "pass",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-f0023e049c/go-lifecycle.log"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-f0023e049c/go-lifecycle.log": "2334081ca357f3a4868a23e4eb395f0c136da0227dfae6d8d60988c83e90da76"
    }
  },
  {
    "id": "eligibility",
    "attempt": 3,
    "resolution": "The branch was rebased onto main at cfe6b9455b, which changed the shared restart path and other inputs; the checks were rerun on the rebased tree.",
    "revision": "f0023e049c",
    "observed": "The lifecycle and handler runs passed: only a restorable Local or Worktree session is eligible, with a reason otherwise. Changed-file lint reported 0 issues.",
    "digest": "db38039b7f890957ac4ec4090e95056d959d7d1f19f269fafdd3cbf47191dc63",
    "verdict": "pass",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-f0023e049c/go-lifecycle.log",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-f0023e049c/go-task.log",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-f0023e049c/go-lint.log"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-f0023e049c/go-lifecycle.log": "2334081ca357f3a4868a23e4eb395f0c136da0227dfae6d8d60988c83e90da76",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-f0023e049c/go-task.log": "7e795d12c54f7c4725ed9e6e83bf4af697e6400e23a079224da5dadac576ed6a",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-f0023e049c/go-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    }
  },
  {
    "id": "key-replacement",
    "attempt": 4,
    "resolution": "PR review fixes changed the reset scope, the pre-reset push, and the shared inputs; the checks were rerun at the fix commit.",
    "revision": "2fce0e0015",
    "observed": "The lifecycle run and the agentctl packages passed: reload unsets removed keys for the agent, a real child process, and shells. The package run's only failure was TestNewAgentProcessGenerationRejectsOldTurnProcessGroupHandles, which also fails intermittently on main. The full lifecycle package failed only its two Cursor CLI tests, which fail on main on this host too.",
    "digest": "cdc410734d1e96a15e3f383206fb1be5abc9f2076b59c3a6cb4629923ddccf2e",
    "verdict": "pass",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-1/go-lifecycle.log",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-1/go-packages.log",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-1/go-lifecycle-full.log"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-1/go-lifecycle.log": "e6311439b57e39360aad8255812dd1e4ad99280a84752e07644ff1bf50a3a816",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-1/go-packages.log": "2909822b541cc7eac89e8d6e998ae06079ad0fdc9a4989644bd117288301f40e",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-1/go-lifecycle-full.log": "eac1a2fdc706fbe608448989b5e88d20859828751672130d3f38ede500fcf689"
    }
  },
  {
    "id": "restore-only",
    "attempt": 4,
    "resolution": "PR review fixes changed the reset scope, the pre-reset push, and the shared inputs; the checks were rerun at the fix commit.",
    "revision": "2fce0e0015",
    "observed": "The lifecycle run passed, also under the race detector: conflicts and missing secrets stop nothing, and a failed restore keeps the ACP session ID without session/new.",
    "digest": "cdc410734d1e96a15e3f383206fb1be5abc9f2076b59c3a6cb4629923ddccf2e",
    "verdict": "pass",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-1/go-lifecycle.log",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-1/go-race.log"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-1/go-lifecycle.log": "e6311439b57e39360aad8255812dd1e4ad99280a84752e07644ff1bf50a3a816",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-1/go-race.log": "48e771ed25ebddb6b59a737b9177592867754e3f6cc4a2c83438ccbdb1de82b4"
    }
  },
  {
    "id": "record-write",
    "attempt": 4,
    "resolution": "PR review fixes changed the reset scope, the pre-reset push, and the shared inputs; the checks were rerun at the fix commit.",
    "revision": "2fce0e0015",
    "observed": "The lifecycle run passed: reload writes the record for the same execution, and a rotation during reload stays pending.",
    "digest": "cdc410734d1e96a15e3f383206fb1be5abc9f2076b59c3a6cb4629923ddccf2e",
    "verdict": "pass",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-1/go-lifecycle.log"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-1/go-lifecycle.log": "e6311439b57e39360aad8255812dd1e4ad99280a84752e07644ff1bf50a3a816"
    }
  },
  {
    "id": "eligibility",
    "attempt": 4,
    "resolution": "PR review fixes changed the reset scope, the pre-reset push, and the shared inputs; the checks were rerun at the fix commit.",
    "revision": "2fce0e0015",
    "observed": "The lifecycle and handler runs passed: only a restorable Local or Worktree session is eligible, with a reason otherwise. Reasons that call for a reset become shared_environment when another task owns the environment. Changed-file lint reported 0 issues.",
    "digest": "cdc410734d1e96a15e3f383206fb1be5abc9f2076b59c3a6cb4629923ddccf2e",
    "verdict": "pass",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-1/go-lifecycle.log",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-1/go-task.log",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-1/go-lint.log"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-1/go-lifecycle.log": "e6311439b57e39360aad8255812dd1e4ad99280a84752e07644ff1bf50a3a816",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-1/go-task.log": "9b9c1c2e3ee6615edb6c669fff8e530b63deaa12c409dec0e41e5ba460fed8db",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-1/go-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    }
  },
  {
    "id": "key-replacement",
    "attempt": 5,
    "resolution": "A review follow-up scoped the reset's running check to the environment. Go and E2E checks were rerun; checks whose code did not change keep their 2fce0e0015 evidence.",
    "revision": "da5692f492",
    "observed": "The lifecycle run and the agentctl packages passed: reload unsets removed keys for the agent, a real child process, and shells. The package run's only failure was TestNewAgentProcessGenerationRejectsOldTurnProcessGroupHandles, which also fails intermittently on main. The full lifecycle package failed only its two Cursor CLI tests, which fail on main on this host too.",
    "digest": "3ef99a171c2a62ce88301adc0bff0d04959dcbcfcdc33c17eb63367971d21029",
    "verdict": "pass",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-2/go-lifecycle.log",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-1/go-packages.log",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-1/go-lifecycle-full.log"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-2/go-lifecycle.log": "8806cc8a81ad2a038ac36a5e88ad6028a60622cbadec101d60c4dcffba01f6eb",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-1/go-packages.log": "2909822b541cc7eac89e8d6e998ae06079ad0fdc9a4989644bd117288301f40e",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-1/go-lifecycle-full.log": "eac1a2fdc706fbe608448989b5e88d20859828751672130d3f38ede500fcf689"
    }
  },
  {
    "id": "restore-only",
    "attempt": 5,
    "resolution": "A review follow-up scoped the reset's running check to the environment. Go and E2E checks were rerun; checks whose code did not change keep their 2fce0e0015 evidence.",
    "revision": "da5692f492",
    "observed": "The lifecycle run passed, also under the race detector: conflicts and missing secrets stop nothing, and a failed restore keeps the ACP session ID without session/new.",
    "digest": "3ef99a171c2a62ce88301adc0bff0d04959dcbcfcdc33c17eb63367971d21029",
    "verdict": "pass",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-2/go-lifecycle.log",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-2/go-race.log"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-2/go-lifecycle.log": "8806cc8a81ad2a038ac36a5e88ad6028a60622cbadec101d60c4dcffba01f6eb",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-2/go-race.log": "c102ddfa58d3837651cf34c535066fe993b87b77c81c091260fd8b2fe516ee4e"
    }
  },
  {
    "id": "record-write",
    "attempt": 5,
    "resolution": "A review follow-up scoped the reset's running check to the environment. Go and E2E checks were rerun; checks whose code did not change keep their 2fce0e0015 evidence.",
    "revision": "da5692f492",
    "observed": "The lifecycle run passed: reload writes the record for the same execution, and a rotation during reload stays pending.",
    "digest": "3ef99a171c2a62ce88301adc0bff0d04959dcbcfcdc33c17eb63367971d21029",
    "verdict": "pass",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-2/go-lifecycle.log"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-2/go-lifecycle.log": "8806cc8a81ad2a038ac36a5e88ad6028a60622cbadec101d60c4dcffba01f6eb"
    }
  },
  {
    "id": "eligibility",
    "attempt": 5,
    "resolution": "A review follow-up scoped the reset's running check to the environment. Go and E2E checks were rerun; checks whose code did not change keep their 2fce0e0015 evidence.",
    "revision": "da5692f492",
    "observed": "The lifecycle and handler runs passed: only a restorable Local or Worktree session is eligible, with a reason otherwise. Reasons that call for a reset become shared_environment when another task owns the environment. Changed-file lint reported 0 issues.",
    "digest": "3ef99a171c2a62ce88301adc0bff0d04959dcbcfcdc33c17eb63367971d21029",
    "verdict": "pass",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-2/go-lifecycle.log",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-2/go-task.log",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-2/go-lint.log"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-2/go-lifecycle.log": "8806cc8a81ad2a038ac36a5e88ad6028a60622cbadec101d60c4dcffba01f6eb",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-2/go-task.log": "cca06370654259ae69d4c04133fc1cf4cd03c1a9e00265b20d6507d614aeacd7",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-2/go-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    }
  }
]
```
