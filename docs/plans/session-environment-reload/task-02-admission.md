---
id: "02-admission"
specification_version: 1
title: "Admit one safe reload per session"
status: done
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
    "apps/backend/internal/agent/runtime/environment_conflicts.go",
    "apps/backend/internal/agent/runtime/environment_reload.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_environment_reload.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_environment_reload_test.go",
    "apps/backend/internal/agentctl/tracing/transport.go",
    "apps/backend/internal/backendapp/adapters.go",
    "apps/backend/internal/events/types.go",
    "apps/backend/internal/gateway/websocket/session_notifications.go",
    "apps/backend/internal/orchestrator/environment_reload.go",
    "apps/backend/internal/orchestrator/environment_reload_logging_test.go",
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
      "setup": "Task with two sessions sharing one environment; prepared cleanup job for the reset case, on the session's task or on the task that owns its inherited environment; sequenced running checker for the reverse order",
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
- Run these tests without `-trimpath`: with it, the cached go-sqlite3 cgo build crashes in
  `sqlite3_open_v2` on this host, on clean `main` as well.

```bash
set -e
(cd apps/backend && go test -count=1 ./internal/orchestrator -run 'EnvironmentReload|ResetTaskEnvironment|IdleSession|Reaper|KnownIdleWork')
(cd apps/backend && go test -count=1 ./internal/task/service ./internal/orchestrator/handlers ./internal/gateway/websocket ./internal/backendapp ./internal/agent/runtime/...)
(cd apps/backend && go test -race -count=1 ./internal/orchestrator -run 'EnvironmentReload')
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

## Results

```json
[
  {
    "id": "admission",
    "attempt": 1,
    "revision": "697b2d8aab+worktree",
    "digest": "6f4f837105ff7491289d08563b34588895b0e7c1ded106b8c18421eb0783b7d5",
    "observed": "Active turn, pending permission, pending clarification, and queued message return busy; an outdated execution returns stale_view; an ineligible agent returns its reason; nothing pending returns not_pending; a denied caller gets the access error. None reloads or changes state. Concurrent requests run one reload (second in_progress, session STARTING meanwhile) and a request after success returns not_pending",
    "evidence": [
      "~/.cache/kdev-control/runs/session-environment-reload/task-02/t02-orch-v.log",
      "~/.cache/kdev-control/runs/session-environment-reload/task-02/t02-orch.log",
      "~/.cache/kdev-control/runs/session-environment-reload/task-02/t02-race.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/session-environment-reload/task-02/t02-orch-v.log": "7e5fbed140b9aadfc9938c902ad4bc73c54710b50199638968f6ad15a0f7d18c",
      "~/.cache/kdev-control/runs/session-environment-reload/task-02/t02-orch.log": "a0a943d5f4373aef3690b5590dbc217e90c69a1cb577eb6fa865ab16e7f649ac",
      "~/.cache/kdev-control/runs/session-environment-reload/task-02/t02-race.log": "1ad47aaf19cb7ded7332e2ba9d438d2b07f356fa0466d49f5c0e026d18bec981"
    },
    "verdict": "pass"
  },
  {
    "id": "reset-interlock",
    "attempt": 1,
    "revision": "697b2d8aab+worktree",
    "digest": "6f4f837105ff7491289d08563b34588895b0e7c1ded106b8c18421eb0783b7d5",
    "observed": "A prepared reset cleanup job makes the reload return reset_active with the session back in WAITING_FOR_INPUT and no reload; a reset that sees a session start after its claim returns ErrSessionRunning and cancels the claim; reloading session1 leaves session2's state and events untouched",
    "evidence": [
      "~/.cache/kdev-control/runs/session-environment-reload/task-02/t02-orch-v.log",
      "~/.cache/kdev-control/runs/session-environment-reload/task-02/t02-reset-v.log",
      "~/.cache/kdev-control/runs/session-environment-reload/task-02/t02-pkgs.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/session-environment-reload/task-02/t02-orch-v.log": "7e5fbed140b9aadfc9938c902ad4bc73c54710b50199638968f6ad15a0f7d18c",
      "~/.cache/kdev-control/runs/session-environment-reload/task-02/t02-reset-v.log": "aec968fd9efd883d1e74ffa1728f1e5c4f0a03b4a4c9277d5aec4a95bd63daad",
      "~/.cache/kdev-control/runs/session-environment-reload/task-02/t02-pkgs.log": "d92f936e0667aca3cdbe6095b16a82c4f6239838fe7077d65a0fed3110b93b98"
    },
    "verdict": "pass"
  },
  {
    "id": "workflow-and-secrecy",
    "attempt": 1,
    "revision": "697b2d8aab+worktree",
    "digest": "6f4f837105ff7491289d08563b34588895b0e7c1ded106b8c18421eb0783b7d5",
    "observed": "A reload on a step with move_to_step on turn complete keeps step1, publishes running then succeeded, and no turn.completed, task.moved, or agent.turn_failed; failures with value and secret ID markers in the error text yield restart_failed and secret_unavailable with key NPM_TOKEN, and neither marker appears in the result, events, or logs",
    "evidence": [
      "~/.cache/kdev-control/runs/session-environment-reload/task-02/t02-orch-v.log",
      "~/.cache/kdev-control/runs/session-environment-reload/task-02/t02-lint.log",
      "~/.cache/kdev-control/runs/session-environment-reload/task-02/t02-arch.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/session-environment-reload/task-02/t02-orch-v.log": "7e5fbed140b9aadfc9938c902ad4bc73c54710b50199638968f6ad15a0f7d18c",
      "~/.cache/kdev-control/runs/session-environment-reload/task-02/t02-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "~/.cache/kdev-control/runs/session-environment-reload/task-02/t02-arch.log": "305e81bc2aa8d04ad0531d4543851994b072b260c709affd9a1732b5fa219f85"
    },
    "verdict": "pass"
  },
  {
    "id": "admission",
    "attempt": 2,
    "resolution": "The branch was rebased onto main at cfe6b9455b, which changed the shared restart path and other inputs; the checks were rerun on the rebased tree.",
    "revision": "f0023e049c",
    "observed": "The orchestrator run passed, also under the race detector: busy, stale, ineligible, unchanged, and unauthorized requests reload nothing, and concurrent requests run one reload.",
    "digest": "7c0657090a2c7a4ee2a4ee782724b39e4454fe06673487f5adb90672c8ce8c9c",
    "verdict": "pass",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-f0023e049c/go-orchestrator.log",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-f0023e049c/go-race.log"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-f0023e049c/go-orchestrator.log": "a2d0ad0432bec6c807b8d8dd9b910024f326f415d966d3e3e42f511cb1b0664b",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-f0023e049c/go-race.log": "5c10665977a8454b4a588252901b87c0d80480bbc50497ad3210562df84630cc"
    }
  },
  {
    "id": "reset-interlock",
    "attempt": 2,
    "resolution": "The branch was rebased onto main at cfe6b9455b, which changed the shared restart path and other inputs; the checks were rerun on the rebased tree.",
    "revision": "f0023e049c",
    "observed": "The orchestrator and task service runs passed: an active reset blocks reload, and a reset that sees a session start cancels its claim.",
    "digest": "7c0657090a2c7a4ee2a4ee782724b39e4454fe06673487f5adb90672c8ce8c9c",
    "verdict": "pass",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-f0023e049c/go-orchestrator.log",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-f0023e049c/go-task.log"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-f0023e049c/go-orchestrator.log": "a2d0ad0432bec6c807b8d8dd9b910024f326f415d966d3e3e42f511cb1b0664b",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-f0023e049c/go-task.log": "7e795d12c54f7c4725ed9e6e83bf4af697e6400e23a079224da5dadac576ed6a"
    }
  },
  {
    "id": "workflow-and-secrecy",
    "attempt": 2,
    "resolution": "The branch was rebased onto main at cfe6b9455b, which changed the shared restart path and other inputs; the checks were rerun on the rebased tree.",
    "revision": "f0023e049c",
    "observed": "The orchestrator run passed: reload keeps the workflow step, and no secret value or ID reaches results, events, or logs. Lint and architecture checks passed.",
    "digest": "7c0657090a2c7a4ee2a4ee782724b39e4454fe06673487f5adb90672c8ce8c9c",
    "verdict": "pass",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-f0023e049c/go-orchestrator.log",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-f0023e049c/go-lint.log",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-f0023e049c/docs-arch.log"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-f0023e049c/go-orchestrator.log": "a2d0ad0432bec6c807b8d8dd9b910024f326f415d966d3e3e42f511cb1b0664b",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-f0023e049c/go-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-f0023e049c/docs-arch.log": "f5f27ab2503f1490db74d0e4a1d5018f055f6f11fc4901623907d43e745c203c"
    }
  },
  {
    "id": "admission",
    "attempt": 3,
    "resolution": "PR review fixes changed the reset scope, the pre-reset push, and the shared inputs; the checks were rerun at the fix commit.",
    "revision": "2fce0e0015",
    "observed": "The orchestrator run passed, also under the race detector: busy, stale, ineligible, unchanged, and unauthorized requests reload nothing, and concurrent requests run one reload.",
    "digest": "7ba08b4947726857e7dd0dc3dd994d11c882957819486328bc847f9fbed0c601",
    "verdict": "pass",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-1/go-orchestrator.log",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-1/go-race.log"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-1/go-orchestrator.log": "0d35b55ad187da8bac7b1d5273374473b47afc51c6de092bbb2e95f4d2aacf77",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-1/go-race.log": "48e771ed25ebddb6b59a737b9177592867754e3f6cc4a2c83438ccbdb1de82b4"
    }
  },
  {
    "id": "reset-interlock",
    "attempt": 3,
    "resolution": "PR review fixes changed the reset scope, the pre-reset push, and the shared inputs; the checks were rerun at the fix commit.",
    "revision": "2fce0e0015",
    "observed": "The orchestrator and task service runs passed: a reset of the session's task, or of the task that owns its inherited environment, blocks reload; the inherited case failed before the fix. A reset that sees a session start cancels its claim.",
    "digest": "7ba08b4947726857e7dd0dc3dd994d11c882957819486328bc847f9fbed0c601",
    "verdict": "pass",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-1/go-orchestrator.log",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-1/go-task.log"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-1/go-orchestrator.log": "0d35b55ad187da8bac7b1d5273374473b47afc51c6de092bbb2e95f4d2aacf77",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-1/go-task.log": "9b9c1c2e3ee6615edb6c669fff8e530b63deaa12c409dec0e41e5ba460fed8db"
    }
  },
  {
    "id": "workflow-and-secrecy",
    "attempt": 3,
    "resolution": "PR review fixes changed the reset scope, the pre-reset push, and the shared inputs; the checks were rerun at the fix commit.",
    "revision": "2fce0e0015",
    "observed": "The orchestrator run passed: reload keeps the workflow step, and no secret value or ID reaches results, events, or logs. Lint and architecture checks passed.",
    "digest": "7ba08b4947726857e7dd0dc3dd994d11c882957819486328bc847f9fbed0c601",
    "verdict": "pass",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-1/go-orchestrator.log",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-1/go-lint.log",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-1/docs-arch.log"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-1/go-orchestrator.log": "0d35b55ad187da8bac7b1d5273374473b47afc51c6de092bbb2e95f4d2aacf77",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-1/go-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-1/docs-arch.log": "c3348f5367c052408ff9ede493074202db093327dd27c0214eb46aa1c54c2479"
    }
  },
  {
    "id": "admission",
    "attempt": 4,
    "resolution": "A review follow-up scoped the reset's running check to the environment. Go and E2E checks were rerun; checks whose code did not change keep their 2fce0e0015 evidence.",
    "revision": "da5692f492",
    "observed": "The orchestrator run passed, also under the race detector: busy, stale, ineligible, unchanged, and unauthorized requests reload nothing, and concurrent requests run one reload.",
    "digest": "3a315f33b3fa22eb086e3f474b76c0a44fc028402a4bc77c6a69415cfc3ad908",
    "verdict": "pass",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-2/go-orchestrator.log",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-2/go-race.log"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-2/go-orchestrator.log": "545b624894ffce21d668e99c79b9548f401cd426bd2ebfe3c8c717a494c9f71b",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-2/go-race.log": "c102ddfa58d3837651cf34c535066fe993b87b77c81c091260fd8b2fe516ee4e"
    }
  },
  {
    "id": "reset-interlock",
    "attempt": 4,
    "resolution": "A review follow-up scoped the reset's running check to the environment. Go and E2E checks were rerun; checks whose code did not change keep their 2fce0e0015 evidence.",
    "revision": "da5692f492",
    "observed": "The orchestrator and task service runs passed: a reset of the session's task, or of the task that owns its inherited environment, blocks reload; the inherited case failed before the fix. A reset that sees a session start cancels its claim.",
    "digest": "3a315f33b3fa22eb086e3f474b76c0a44fc028402a4bc77c6a69415cfc3ad908",
    "verdict": "pass",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-2/go-orchestrator.log",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-2/go-task.log"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-2/go-orchestrator.log": "545b624894ffce21d668e99c79b9548f401cd426bd2ebfe3c8c717a494c9f71b",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-2/go-task.log": "cca06370654259ae69d4c04133fc1cf4cd03c1a9e00265b20d6507d614aeacd7"
    }
  },
  {
    "id": "workflow-and-secrecy",
    "attempt": 4,
    "resolution": "A review follow-up scoped the reset's running check to the environment. Go and E2E checks were rerun; checks whose code did not change keep their 2fce0e0015 evidence.",
    "revision": "da5692f492",
    "observed": "The orchestrator run passed: reload keeps the workflow step, and no secret value or ID reaches results, events, or logs. Lint and architecture checks passed.",
    "digest": "3a315f33b3fa22eb086e3f474b76c0a44fc028402a4bc77c6a69415cfc3ad908",
    "verdict": "pass",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-2/go-orchestrator.log",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-2/go-lint.log",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-2/docs-arch.log"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-2/go-orchestrator.log": "545b624894ffce21d668e99c79b9548f401cd426bd2ebfe3c8c717a494c9f71b",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-2/go-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-2/docs-arch.log": "2c5d0371771d27fea46f82144a20567660789efbd3204c19c080c05f6398a346"
    }
  }
]
```
