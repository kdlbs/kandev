---
id: "01-skip-blocked-tasks"
specification_version: 1
title: "Skip blocked tasks in pulls"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-WIP-LIMIT-PULL-SYSTEM-001
acceptance_criteria:
  - AC-TASKS-WIP-LIMIT-PULL-SYSTEM-001.12
  - AC-TASKS-WIP-LIMIT-PULL-SYSTEM-001.13
  - AC-TASKS-WIP-LIMIT-PULL-SYSTEM-001.14
system_design:
  - ../../specs/tasks/system-design/wip-limit-pull-system.md
  - ../../specs/tasks/system-design/task-dependencies.md
---

# Task 01: Skip blocked tasks in pulls

## Scope and acceptance

- A pull into a limited step passes over blocked tasks in the step's queue and in
  its feeder, and admits the next ready task.
- A resolved dependency admits the waiting task when a slot is free. Its recorded
  start runs once.
- A dependency-resolution pull leaves unrelated blocked tasks in their current
  steps, including when its destination step is unlimited. A limited-step
  promotion rechecks dependencies before it commits.
- A task with a saved start intent stays in an auto-start feeder until it starts
  there, even when another task's dependency resolution triggers a pull.
- A transient admission error does not lose a saved start intent; recovery
  retries the launch.
- Manual moves and manual starts do not change.

## Out of scope

- Pulling when a predecessor is deleted or its edge is removed.
- Ordinary pulls into steps without a WIP limit.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/office/repository/sqlite/blocked_tasks_in_steps_test.go",
    "apps/backend/internal/office/repository/sqlite/blockers.go",
    "apps/backend/internal/orchestrator/dependency_launch_sweeper.go",
    "apps/backend/internal/orchestrator/dependency_admission_test.go",
    "apps/backend/internal/orchestrator/deferred_launch_consume_test.go",
    "apps/backend/internal/orchestrator/event_handlers_dependencies.go",
    "apps/backend/internal/orchestrator/event_handlers_feeder_lifecycle_test.go",
    "apps/backend/internal/orchestrator/event_handlers_workflow_auto_start_recovery_test.go",
    "apps/backend/internal/orchestrator/lifecycle_sweep_fixup_test.go",
    "apps/backend/internal/orchestrator/lifecycle_sweep_startup_test.go",
    "apps/backend/internal/orchestrator/service.go",
    "apps/backend/internal/orchestrator/session_launch_dependency_test.go",
    "apps/backend/internal/orchestrator/workflow_store.go",
    "apps/backend/internal/task/repository/sqlite/task.go",
    "apps/backend/internal/task/service/service_tasks.go",
    "apps/backend/internal/task/service/service_workflow.go",
    "apps/backend/internal/task/service/service_workflow_blocked_pull.go",
    "apps/backend/internal/task/service/service_workflow_blocked_pull_test.go"
  ],
  "scenarios": [
    {
      "id": "pull-skips-blocked",
      "owner": "01-skip-blocked-tasks",
      "ac": [
        "AC-TASKS-WIP-LIMIT-PULL-SYSTEM-001.12",
        "AC-TASKS-WIP-LIMIT-PULL-SYSTEM-001.14"
      ],
      "setup": "A WIP-limited step that pulls from a feeder, with blocked and ready tasks in the feeder and in the step's queue.",
      "action": "Open a slot, and move a blocked task by hand.",
      "expected": "The next ready task is admitted, blocked tasks keep their place, the slot stays free if no task is ready, and the manual move is admitted.",
      "check": "TestPull*, TestVacancyPullSkipsBlockedTasks, TestManualMoveOfBlockedTaskIsAdmitted and a live HTTP run.",
      "surfaces": []
    },
    {
      "id": "resolution-admits",
      "owner": "01-skip-blocked-tasks",
      "ac": [
        "AC-TASKS-WIP-LIMIT-PULL-SYSTEM-001.13"
      ],
      "setup": "A task that waits for its last dependency, with and without a recorded start.",
      "action": "Complete the dependency with a free slot, with a full step, twice at the same time, and while the backend is down.",
      "expected": "The task is admitted without a move and starts once, after admission.",
      "check": "TestChainRunsThroughOneSlotAgainstBoardOrder, TestStartWhenUnblocked*, TestConcurrentResolutionsAdmitAndStartTheTaskOnce, TestStartupAdmitsTaskUnblockedWhileDown, TestDependencyAdmissionRetriesStepListFailure and a live HTTP run.",
      "surfaces": []
    },
    {
      "id": "dependency-pull-edge-cases",
      "owner": "01-skip-blocked-tasks",
      "ac": [
        "AC-TASKS-WIP-LIMIT-PULL-SYSTEM-001.12",
        "AC-TASKS-WIP-LIMIT-PULL-SYSTEM-001.13"
      ],
      "setup": "A feeder contains ready and blocked tasks, including a task with a saved start intent in an auto-start step.",
      "action": "Resolve one dependency, add an edge between the initial blocked-candidate read and promotion, and inject one transient step-list failure.",
      "expected": "The pull leaves unresolved tasks in place, does not move a feeder start-intent task before it starts, skips a candidate that became blocked, and retries a saved launch after the transient error.",
      "check": "TestAnotherDependencyResolutionDoesNotPullFeederStartIntent, TestDependencyResolutionDoesNotPullUnrelatedBlockedTasksIntoUnlimitedStep, TestWorkflowStorePullKeepsStartIntentInAutoStartFeeder, TestAtomicPromotionRejectsDependencyAddedAfterPullSnapshot and TestDependencyAdmissionRetriesStepListFailure.",
      "surfaces": []
    }
  ]
}
```

## Verification

`DSN` is a disposable PostgreSQL database.

```bash
(cd apps/backend && KANDEV_TEST_POSTGRES_DSN="$DSN" go test -trimpath -count=1 ./internal/office/repository/sqlite -run 'ListBlockedTaskIDsInSteps')
(cd apps/backend && go test -trimpath -count=1 ./internal/task/service -run '^(TestPull|TestManualMoveOfBlockedTask|TestTaskThatLostItsDependency|TestAtomicPromotionRejectsDependencyAddedAfterPullSnapshot)')
(cd apps/backend && go test -trimpath -count=1 ./internal/orchestrator -run '^(TestVacancyPullSkips|TestChainRuns|TestStartWhenUnblocked|TestConcurrentResolutions|TestStartupAdmits|TestAnotherDependencyResolution|TestDependencyResolutionDoesNotPullUnrelatedBlockedTasksIntoUnlimitedStep|TestWorkflowStorePullKeepsStartIntentInAutoStartFeeder|TestDependencyAdmissionRetriesStepListFailure)')
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Results

```json
[
  {
    "id": "pull-skips-blocked",
    "attempt": 1,
    "revision": "ffdf4224e + working tree",
    "digest": "994ffb549c1d934c5bdb1e2694cfa50cbc10e875b83ce98813ad55d6c6628d4f",
    "proof_kind": "local",
    "observed": "Before the change the pull admitted the blocked task in the skip tests. In the running application, on the version before the shared-feeder repair, blocked B took the only slot and ready A stayed in the feeder. With the change A was admitted and started, and B kept its place.",
    "commands": [
      "See Verification."
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/skip-blocked-tasks-in-wip-pull/regressions.log",
      "~/.cache/kdev-control/runs/skip-blocked-tasks-in-wip-pull/live-unchanged.log",
      "~/.cache/kdev-control/runs/skip-blocked-tasks-in-wip-pull/live-changed.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/skip-blocked-tasks-in-wip-pull/regressions.log": "888a7f5c4ceb8c1b3ad4bf30ff59c3fe9d97b20e69384a9f068f5cdcefcf0da2",
      "~/.cache/kdev-control/runs/skip-blocked-tasks-in-wip-pull/live-unchanged.log": "d628c87789b05e3e2fff915d4a1d5f36de991595db81a12a3a64019969717a37",
      "~/.cache/kdev-control/runs/skip-blocked-tasks-in-wip-pull/live-changed.log": "31b563ac6c44e7e1abeaa40eab86e89da09469cff09af7063062978f5b79095a"
    },
    "verdict": "pass"
  },
  {
    "id": "resolution-admits",
    "attempt": 1,
    "revision": "ffdf4224e + working tree",
    "digest": "994ffb549c1d934c5bdb1e2694cfa50cbc10e875b83ce98813ad55d6c6628d4f",
    "proof_kind": "local",
    "observed": "Before the change the recorded start ran in the feeder. With the change the tests pass. In the running application, on the version before the shared-feeder repair, moving A to Done admitted B without a move and started one session.",
    "commands": [
      "See Verification."
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/skip-blocked-tasks-in-wip-pull/regressions.log",
      "~/.cache/kdev-control/runs/skip-blocked-tasks-in-wip-pull/live-changed.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/skip-blocked-tasks-in-wip-pull/regressions.log": "888a7f5c4ceb8c1b3ad4bf30ff59c3fe9d97b20e69384a9f068f5cdcefcf0da2",
      "~/.cache/kdev-control/runs/skip-blocked-tasks-in-wip-pull/live-changed.log": "31b563ac6c44e7e1abeaa40eab86e89da09469cff09af7063062978f5b79095a"
    },
    "verdict": "pass"
  }
]
```

## Fix-up status

The scenario inputs above include the dependency admission and lifecycle cases
from the PR, plus regressions for feeder start intent, unlimited-step dependency
resolution, atomic dependency recheck, and transient admission retry. These new
cases have not been run locally because the PR review instruction prohibits
local tests and validation commands. The result receipts above describe the
earlier implementation revision and do not claim these fix-up cases passed.
