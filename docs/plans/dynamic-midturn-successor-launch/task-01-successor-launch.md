---
id: "01-successor-launch"
specification_version: 1
title: "Launch the mid-turn successor"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-DYNAMIC-PROFILE-RECOVERY-001
acceptance_criteria:
  - AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-001.1
system_design:
  - ../../specs/agents/system-design/dynamic-profile-route-recovery.md
---

# Launch the mid-turn successor

## Summary

Let the selected candidate start after the failed turn's cleanup has claimed the
old execution. Give it a continuation instruction instead of the failed prompt.
Fixes #6164.

## In scope

- Add `failureCleanup` to `executionTeardownClaim` and set it under the session guard for `StopReasonRecoverableAgentFailure`.
- Let `registerExecutionReplacementStopOwnerLocked` take over only a marked claim and set `preserveActiveTurn`.
- Log the launch error in `launchDynamicRouteAction`.
- Return the continuation instruction from `dynamicRelaunchPrompt` for `RouteReasonAutoProviderFailover`.

## Out of scope

- Agent-started turns (task 02).
- Automatic failed-route retry and manual action prompts.

## Acceptance

- After a mid-turn limit and its cleanup, candidate 2 launches once and a late stop event of the old execution cannot complete the new turn.
- The launch prompt starts with the continuation instruction. The last user request appears only inside the package.
- A requested stop still rejects the replacement launch.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/orchestrator/dynamic_midturn_failover_test.go",
    "apps/backend/internal/orchestrator/dynamic_midturn_failover.go",
    "apps/backend/internal/orchestrator/dynamic_launch.go",
    "apps/backend/internal/orchestrator/event_handlers_agent.go",
    "apps/backend/internal/orchestrator/execution_failure_cleanup.go",
    "apps/backend/internal/orchestrator/dynamic_midturn_replacement_test.go",
    "apps/backend/internal/orchestrator/execution_teardown_ownership_test.go",
    "apps/backend/internal/orchestrator/dynamic_relaunch_messages_test.go"
  ],
  "scenarios": [
    {
      "id": "launch-after-cleanup",
      "ac": [
        "AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-001.1"
      ],
      "owner": "01-successor-launch",
      "setup": "Failover enabled, a resumable runtime row for candidate 1, observed output and a saved user request",
      "action": "Deliver the usage-limit failure through handleAgentFailed",
      "expected": "Candidate 2 launches once, preserves its turn and gets the instruction first with the request only in the package; a relaunch replayed from a ceiling deferral uses the same prompt",
      "check": "TestMidTurnFailover_LaunchesSuccessorAfterFailureCleanup",
      "surfaces": []
    },
    {
      "id": "stop-ownership",
      "ac": [
        "AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-001.1"
      ],
      "owner": "01-successor-launch",
      "setup": "One claim from failure cleanup and one from a requested stop",
      "action": "Register a replacement stop owner for each, also while cleanup is still stopping the execution",
      "expected": "Only the failure cleanup claim is taken over",
      "check": "TestRegisterExecutionReplacementStopOwner_TakesOverOnlyFailureCleanup",
      "surfaces": []
    }
  ]
}
```

## Verification

Run from the repository root. Write each regression first and see it fail.

```bash
(cd apps/backend && go test -trimpath -race ./internal/orchestrator -run 'MidTurn|RegisterExecutionReplacementStopOwner|ExecutionTeardown|FailedRoute|DynamicRelaunch|LaunchDynamicRouteAction' -count=1)
gofmt -l apps/backend/internal/orchestrator
git diff --check
```

## Files likely touched

- `apps/backend/internal/orchestrator/dynamic_midturn_failover_test.go`
- `apps/backend/internal/orchestrator/dynamic_midturn_failover.go`
- `apps/backend/internal/orchestrator/dynamic_launch.go`
- `apps/backend/internal/orchestrator/event_handlers_agent.go`
- `apps/backend/internal/orchestrator/execution_failure_cleanup.go`
- `apps/backend/internal/orchestrator/dynamic_midturn_replacement_test.go`
- `apps/backend/internal/orchestrator/execution_teardown_ownership_test.go`
- `apps/backend/internal/orchestrator/dynamic_relaunch_messages_test.go`

## Dependencies

None.

## Risks

- The cleanup and the handoff run concurrently. Test both orders, and the takeover while the stop is still in progress.

## Parallelism

`sequential`

## Inputs

- The patch in [#6164](https://github.com/kdlbs/kandev/issues/6164) and the changes in [the plan](plan.md#technical-approach).
- `newMidTurnFixture` in `dynamic_midturn_failover_test.go`.

## Results

```json
[
  {
    "id": "launch-after-cleanup",
    "attempt": 1,
    "revision": "53e9dccbfb+worktree",
    "digest": "7afaa6f34136aabea907b8b56189a45f923d736da2f6cd50107f1fe2f5db6f12",
    "observed": "Candidate 2 launched once with the continuation instruction, plan mode kept, and the earlier request only in the package. A replayed ceiling deferral used the same prompt.",
    "evidence": [
      "~/.cache/kdev-control/runs/dynamic-midturn/orchestrator.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/dynamic-midturn/orchestrator.log": "98cca48a6694ebeec353a10a9f2efa63ffbe360aa6febc5f56c82f822bf023a0"
    },
    "verdict": "pass"
  },
  {
    "id": "stop-ownership",
    "attempt": 1,
    "revision": "53e9dccbfb+worktree",
    "digest": "7afaa6f34136aabea907b8b56189a45f923d736da2f6cd50107f1fe2f5db6f12",
    "observed": "A replacement took over finished and in-progress failure cleanup. Requested stops and other cleanups rejected it.",
    "evidence": [
      "~/.cache/kdev-control/runs/dynamic-midturn/orchestrator.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/dynamic-midturn/orchestrator.log": "98cca48a6694ebeec353a10a9f2efa63ffbe360aa6febc5f56c82f822bf023a0"
    },
    "verdict": "pass"
  }
]
```
