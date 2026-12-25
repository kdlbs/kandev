---
id: "02-agent-started-turns"
specification_version: 1
title: "Hand off agent-started turns"
status: done
wave: 2
depends_on:
  - 01-successor-launch
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-DYNAMIC-PROFILE-RECOVERY-001
acceptance_criteria:
  - AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-001.1
  - AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-001.5
system_design:
  - ../../specs/agents/system-design/dynamic-profile-route-recovery.md
---

# Hand off agent-started turns

## Summary

Admit a provider-capacity failure of a turn that the agent started itself, and
prove the complete path to the next candidate's launch. Fixes #6162.

## In scope

- Publish `NativeAsyncFailure` for a live native error terminal that is not maintenance-only.
- Accept that marker in `midTurnCurrentAttempt` while no prompt attempt record exists.
- State in the public guide that the setting also covers turns the agent starts itself.

## Out of scope

- New provider terminals, ACP v1 changes and Office sessions.

## Acceptance

- A marked failure hands off once, including on redelivery and when the turn failed before output.
- An unmarked, maintenance-only or setting-off failure, or one that a newer prompt owns, does not hand off.
- The successor launches without the completed prompt as its instruction.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "docs/specs/agents/requirements/dynamic-agent-routing-rollout-blockers.md",
    "apps/backend/internal/agent/runtime/lifecycle/manager_events.go",
    "apps/backend/internal/orchestrator/dynamic_midturn_failover_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/event_types.go",
    "apps/backend/internal/agent/runtime/lifecycle/events.go",
    "apps/backend/internal/agent/runtime/lifecycle/native_notification_error_test.go",
    "apps/backend/internal/orchestrator/dynamic_midturn_failover.go",
    "apps/backend/internal/orchestrator/dynamic_midturn_agent_turn_test.go",
    "apps/backend/internal/orchestrator/watcher/watcher.go",
    "docs/public/agents-and-profiles.md",
    "apps/backend/internal/orchestrator/dynamic_launch.go",
    "apps/backend/internal/orchestrator/event_handlers_agent.go",
    "apps/backend/internal/orchestrator/execution_failure_cleanup.go",
    "apps/backend/internal/orchestrator/dynamic_midturn_replacement_test.go",
    "apps/backend/internal/orchestrator/execution_teardown_ownership_test.go",
    "apps/backend/internal/orchestrator/dynamic_relaunch_messages_test.go"
  ],
  "scenarios": [
    {
      "id": "async-marker",
      "ac": [
        "AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-001.5"
      ],
      "owner": "02-agent-started-turns",
      "setup": "A live execution whose dispatched prompt settled",
      "action": "Deliver native error terminals: ordinary, maintenance-only and recovered",
      "expected": "Only the ordinary terminal publishes the marker",
      "check": "TestNativeAsyncNotificationErrorSafeguards",
      "surfaces": []
    },
    {
      "id": "async-admission",
      "ac": [
        "AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-001.5"
      ],
      "owner": "02-agent-started-turns",
      "setup": "A settled prompt with its attempt record cleared",
      "action": "Deliver marked, repeated, unmarked, setting-off and newer-prompt failures",
      "expected": "Exactly one route action for the marked failure and none for the others",
      "check": "TestMidTurnFailover_AgentStartedTurn",
      "surfaces": []
    },
    {
      "id": "async-launch",
      "ac": [
        "AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-001.1",
        "AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-001.5"
      ],
      "owner": "02-agent-started-turns",
      "setup": "The same session with a resumable runtime row and a completed user request",
      "action": "Deliver the failure through handleAgentFailed and wait for the workers",
      "expected": "Candidate 2 launches once with the continuation instruction first",
      "check": "TestMidTurnFailover_AgentStartedTurn",
      "cadence": "integrated",
      "surfaces": []
    }
  ]
}
```

## Verification

Run from the repository root. Write each regression first and see it fail.

```bash
(cd apps/backend && go test -trimpath -race ./internal/orchestrator -run 'MidTurn|NativeAsync|RegisterExecutionReplacementStopOwner|FailedRoute' -count=1)
(cd apps/backend && go test -trimpath -race ./internal/agent/runtime/lifecycle -run 'NativeAsync' -count=1)
gofmt -l apps/backend/internal/orchestrator apps/backend/internal/agent/runtime/lifecycle
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- `docs/specs/agents/requirements/dynamic-agent-routing-rollout-blockers.md`
- `apps/backend/internal/agent/runtime/lifecycle/manager_events.go`
- `apps/backend/internal/orchestrator/dynamic_midturn_failover_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/event_types.go`
- `apps/backend/internal/agent/runtime/lifecycle/events.go`
- `apps/backend/internal/agent/runtime/lifecycle/native_notification_error_test.go`
- `apps/backend/internal/orchestrator/dynamic_midturn_failover.go`
- `apps/backend/internal/orchestrator/dynamic_midturn_agent_turn_test.go`
- `apps/backend/internal/orchestrator/watcher/watcher.go`
- `docs/public/agents-and-profiles.md`

## Dependencies

Task 01. The launch must work before this path can be proven.

## Risks

- A stale failure could replace a healthy agent. The marker requires a live terminal, and any prompt attempt record blocks the handoff.

## Parallelism

`sequential`

## Inputs

- The patch in [#6162](https://github.com/kdlbs/kandev/issues/6162) and the changes in [the plan](plan.md#technical-approach).
- `isNativeAsyncIdleCompletion` and `streams.IsMaintenanceOnlyCompletion`.

## Results

```json
[
  {
    "id": "async-marker",
    "attempt": 1,
    "revision": "53e9dccbfb+worktree",
    "digest": "91a6166028f7d49d1e9272d54c63f06ff1ec3529044726e7896b4584c67e20fb",
    "observed": "Only the live agent-started terminal was marked. Maintenance-only, recovered, unidentified and non-idle terminals were not.",
    "evidence": [
      "~/.cache/kdev-control/runs/dynamic-midturn/lifecycle-02.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/dynamic-midturn/lifecycle-02.log": "8e3b02da78daff2d664be768f6572550034d8bf8170ca4c2b3f284f34a54eec4"
    },
    "verdict": "pass"
  },
  {
    "id": "async-admission",
    "attempt": 1,
    "revision": "53e9dccbfb+worktree",
    "digest": "91a6166028f7d49d1e9272d54c63f06ff1ec3529044726e7896b4584c67e20fb",
    "observed": "Marked failures handed off once with and without output, including on redelivery. Unmarked, setting-off and newer-prompt failures did not.",
    "evidence": [
      "~/.cache/kdev-control/runs/dynamic-midturn/orchestrator-02.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/dynamic-midturn/orchestrator-02.log": "ac2691715ee321220824e9488cadaa7c16402ca9d8c3a164552377454e23b22f"
    },
    "verdict": "pass"
  },
  {
    "id": "async-launch",
    "attempt": 1,
    "revision": "53e9dccbfb+worktree",
    "digest": "91a6166028f7d49d1e9272d54c63f06ff1ec3529044726e7896b4584c67e20fb",
    "observed": "Candidate 2 launched once and the completed request appeared only in the package.",
    "evidence": [
      "~/.cache/kdev-control/runs/dynamic-midturn/orchestrator-02.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/dynamic-midturn/orchestrator-02.log": "ac2691715ee321220824e9488cadaa7c16402ca9d8c3a164552377454e23b22f"
    },
    "verdict": "pass"
  }
]
```
