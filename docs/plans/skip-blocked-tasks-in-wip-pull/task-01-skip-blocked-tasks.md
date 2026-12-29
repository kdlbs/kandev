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
- A transient admission error, including a failed read inside the pull, is
  retried for tasks with and without a saved start.
- A manually unblocked task does not stay stuck in an auto-start feeder.
- Manual moves and manual starts do not change.

## Out of scope

- Pulling when a predecessor is deleted or its edge is removed.
- Ordinary pulls into steps without a WIP limit.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".changelog/pr-6400.json",
    "docs/public/tasks-and-workflows.md",
    "docs/public/workflow-tips.md",
    "apps/backend/internal/office/repository/sqlite/blocked_tasks_in_steps_test.go",
    "apps/backend/internal/office/repository/sqlite/blockers.go",
    "apps/backend/internal/office/repository/sqlite/blockers_exact.go",
    "apps/backend/internal/office/repository/sqlite/blockers_test.go",
    "apps/backend/internal/orchestrator/deferred_launch_consume_test.go",
    "apps/backend/internal/orchestrator/dependency_admission_test.go",
    "apps/backend/internal/orchestrator/dependency_launch_sweeper.go",
    "apps/backend/internal/orchestrator/event_handlers_dependencies.go",
    "apps/backend/internal/orchestrator/event_handlers_feeder_lifecycle_test.go",
    "apps/backend/internal/orchestrator/event_handlers_workflow.go",
    "apps/backend/internal/orchestrator/event_handlers_workflow_auto_start_recovery_test.go",
    "apps/backend/internal/orchestrator/lifecycle_sweep_fixup_test.go",
    "apps/backend/internal/orchestrator/lifecycle_sweep_startup_test.go",
    "apps/backend/internal/orchestrator/service.go",
    "apps/backend/internal/orchestrator/session_launch_dependency_test.go",
    "apps/backend/internal/orchestrator/workflow_store.go",
    "apps/backend/internal/task/models/models.go",
    "apps/backend/internal/task/models/public_metadata.go",
    "apps/backend/internal/task/models/public_metadata_test.go",
    "apps/backend/internal/task/repository/sqlite/step_transition_writers_pin_test.go",
    "apps/backend/internal/task/repository/sqlite/task.go",
    "apps/backend/internal/task/repository/sqlite/task_closure_writers_pin_test.go",
    "apps/backend/internal/task/service/service_dependencies.go",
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
      "action": "Complete the dependency with a free slot, with a full step, twice at the same time, and while the backend is down. Open the full step later.",
      "expected": "An auto-start destination starts the task once on entry, waiting for capacity if full. A full destination without auto-start lets the saved start run in the feeder.",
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
      "action": "Resolve one dependency, add an edge between the initial blocked-candidate read and promotion, inject a transient step-list failure, fail a launch, and remove the last unfinished predecessor.",
      "expected": "The pull leaves unresolved tasks in place, does not move a feeder start-intent task before it starts, skips a candidate that became blocked, and retries the admission error. Neither a failed launch nor manual unblocking triggers dependency recovery.",
      "check": "TestAnotherDependencyResolutionDoesNotPullFeederStartIntent, TestDependencyResolutionDoesNotPullUnrelatedBlockedTasksIntoUnlimitedStep, TestWorkflowStorePullKeepsStartIntentInAutoStartFeeder, TestAtomicPromotionRejectsDependencyAddedAfterPullSnapshot, TestDependencyAdmissionRetriesStepListFailure, TestManuallyUnblockedTaskLeavesAutoStartFeeder and TestDependencyRetry*.",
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
(cd apps/backend && go test -trimpath -count=1 ./internal/orchestrator -run '^(TestVacancyPullSkips|TestChainRuns|TestStartWhenUnblocked|TestConcurrentResolutions|TestStartupAdmits|TestAnotherDependencyResolution|TestDependencyResolutionDoesNotPullUnrelatedBlockedTasksIntoUnlimitedStep|TestWorkflowStorePullKeepsStartIntentInAutoStartFeeder|TestDependencyAdmissionRetriesStepListFailure|TestManuallyUnblockedTask|TestDependencyRetry)')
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
  },
  {
    "id": "pull-skips-blocked",
    "attempt": 2,
    "revision": "9ba0b5e415 + dependency recovery working tree",
    "digest": "9d68bdd35c3dddb6b8e7e7aad6fee814021b54fc7b7d443bcb8bfc846e905b40",
    "proof_kind": "local",
    "observed": "The HTTP move freed a slot. Ready A entered Build and started while B stayed in Todo. Service tests covered queue order, manual moves and the transactional recheck.",
    "commands": [
      "See Verification.",
      "go test -trimpath -overlay=/tmp/6400overlay.json -count=1 -v ./internal/orchestrator -run ^TestLive6400"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/pr6400-dependency-recovery/6400suite",
      "~/.cache/kdev-control/runs/pr6400-dependency-recovery/6400live",
      "~/.cache/kdev-control/runs/pr6400-dependency-recovery/6400fixture.go",
      "~/.cache/kdev-control/runs/pr6400-dependency-recovery/6400http.go"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/pr6400-dependency-recovery/6400suite": "0c263f85656ec08a299ec13ccf67a9b0718551eccdd6a8a6f9e858a3431fcc61",
      "~/.cache/kdev-control/runs/pr6400-dependency-recovery/6400live": "2f53895c0e14178e9dbd05fbf4b25e8a347fae419c69c1efa88110bd8a95e9ff",
      "~/.cache/kdev-control/runs/pr6400-dependency-recovery/6400fixture.go": "5084e90a0ffb762766074d4158aa425679dbfe5b6ef5eefb11ced923f11eb38b",
      "~/.cache/kdev-control/runs/pr6400-dependency-recovery/6400http.go": "a891cacc50f0cbf0ce694f7461663404e0ed167424124c45c20443da48c9051d"
    },
    "verdict": "pass",
    "resolution": "Repeated the focused tests and HTTP probe with the updated recovery logic and complete input list."
  },
  {
    "id": "resolution-admits",
    "attempt": 2,
    "revision": "9ba0b5e415 + dependency recovery working tree",
    "digest": "9d68bdd35c3dddb6b8e7e7aad6fee814021b54fc7b7d443bcb8bfc846e905b40",
    "proof_kind": "local",
    "observed": "After the HTTP move and completion of A, B entered Build with one session. Full auto-start steps waited for capacity. A full passive step allowed the saved start in the feeder.",
    "commands": [
      "See Verification.",
      "go test -trimpath -overlay=/tmp/6400overlay.json -count=1 -v ./internal/orchestrator -run ^TestLive6400"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/pr6400-dependency-recovery/6400suite",
      "~/.cache/kdev-control/runs/pr6400-dependency-recovery/6400live",
      "~/.cache/kdev-control/runs/pr6400-dependency-recovery/6400fixture.go",
      "~/.cache/kdev-control/runs/pr6400-dependency-recovery/6400http.go"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/pr6400-dependency-recovery/6400suite": "0c263f85656ec08a299ec13ccf67a9b0718551eccdd6a8a6f9e858a3431fcc61",
      "~/.cache/kdev-control/runs/pr6400-dependency-recovery/6400live": "2f53895c0e14178e9dbd05fbf4b25e8a347fae419c69c1efa88110bd8a95e9ff",
      "~/.cache/kdev-control/runs/pr6400-dependency-recovery/6400fixture.go": "5084e90a0ffb762766074d4158aa425679dbfe5b6ef5eefb11ced923f11eb38b",
      "~/.cache/kdev-control/runs/pr6400-dependency-recovery/6400http.go": "a891cacc50f0cbf0ce694f7461663404e0ed167424124c45c20443da48c9051d"
    },
    "verdict": "pass",
    "resolution": "Repeated the focused tests and HTTP probe with the updated recovery logic and complete input list."
  },
  {
    "id": "dependency-pull-edge-cases",
    "attempt": 1,
    "revision": "9ba0b5e415 + dependency recovery working tree",
    "digest": "9d68bdd35c3dddb6b8e7e7aad6fee814021b54fc7b7d443bcb8bfc846e905b40",
    "proof_kind": "local",
    "observed": "The transient admission error recovered. Ten retry passes and startup recovery did not create another failed session. Deletion and unlinking did not start a dependent with only completed predecessors left. SQLite and PostgreSQL passed candidate selection and edge removal.",
    "commands": [
      "See Verification."
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/pr6400-dependency-recovery/6400suite",
      "~/.cache/kdev-control/runs/pr6400-dependency-recovery/6400test"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/pr6400-dependency-recovery/6400suite": "0c263f85656ec08a299ec13ccf67a9b0718551eccdd6a8a6f9e858a3431fcc61",
      "~/.cache/kdev-control/runs/pr6400-dependency-recovery/6400test": "af7d6b1123ffadc2c24513b542c874493db6a773993df03d89ebe6683c018688"
    },
    "verdict": "pass"
  },
  {
    "id": "pull-skips-blocked",
    "attempt": 3,
    "revision": "303351a2ab + review fixes working tree",
    "digest": "6e0552d596277e0a1b7db7bb6db7dcfb5457b68b400a1b4e1ad7487c72fa417f",
    "proof_kind": "local",
    "observed": "The focused queue, feeder, manual move and transactional recheck tests pass after the pull refactoring. The HTTP probe was not repeated.",
    "commands": [
      "See Verification."
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/pr6400-review-fixes/regressions.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/pr6400-review-fixes/regressions.log": "a0541ab2ef24ea3108f67e84f61121742ec9f5f80e1eaa98beaae9fef42955fd"
    },
    "verdict": "pass",
    "resolution": "Repeated the focused tests after the review fixes."
  },
  {
    "id": "resolution-admits",
    "attempt": 3,
    "revision": "303351a2ab + review fixes working tree",
    "digest": "6e0552d596277e0a1b7db7bb6db7dcfb5457b68b400a1b4e1ad7487c72fa417f",
    "proof_kind": "local",
    "observed": "The chain, saved start, concurrency and startup tests pass after the pull refactoring. The HTTP probe was not repeated.",
    "commands": [
      "See Verification."
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/pr6400-review-fixes/regressions.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/pr6400-review-fixes/regressions.log": "a0541ab2ef24ea3108f67e84f61121742ec9f5f80e1eaa98beaae9fef42955fd"
    },
    "verdict": "pass",
    "resolution": "Repeated the focused tests after the review fixes."
  },
  {
    "id": "dependency-pull-edge-cases",
    "attempt": 2,
    "revision": "303351a2ab + review fixes working tree",
    "digest": "6e0552d596277e0a1b7db7bb6db7dcfb5457b68b400a1b4e1ad7487c72fa417f",
    "proof_kind": "local",
    "observed": "A failed dependency read inside a pull and a failed admission without a saved start are retried. A manually unblocked task leaves an auto-start feeder through both pull paths. All three cases failed before the fix.",
    "commands": [
      "See Verification."
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/pr6400-review-fixes/regressions.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/pr6400-review-fixes/regressions.log": "a0541ab2ef24ea3108f67e84f61121742ec9f5f80e1eaa98beaae9fef42955fd"
    },
    "verdict": "pass",
    "resolution": "Repeated the focused tests after the review fixes."
  },
  {
    "id": "pull-skips-blocked",
    "attempt": 4,
    "revision": "rebased on 0615f7a456 + working tree",
    "digest": "c11cbc3e9ae279208f8ff14cb1e99d7ce090ce26c9d80b7e483bfc5052a434f1",
    "proof_kind": "local",
    "observed": "The focused tests pass on the rebased branch, including the promotion and closure writer checks. The HTTP probe was not repeated.",
    "commands": [
      "See Verification."
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/pr6400-rebase/regressions.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/pr6400-rebase/regressions.log": "4ed12f459267e5fd7931760b48858356e6659514410a148c81a1fda2247c39bd"
    },
    "verdict": "pass",
    "resolution": "Repeated the focused tests after the rebase."
  },
  {
    "id": "resolution-admits",
    "attempt": 4,
    "revision": "rebased on 0615f7a456 + working tree",
    "digest": "c11cbc3e9ae279208f8ff14cb1e99d7ce090ce26c9d80b7e483bfc5052a434f1",
    "proof_kind": "local",
    "observed": "The focused tests pass on the rebased branch, including the promotion and closure writer checks. The HTTP probe was not repeated.",
    "commands": [
      "See Verification."
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/pr6400-rebase/regressions.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/pr6400-rebase/regressions.log": "4ed12f459267e5fd7931760b48858356e6659514410a148c81a1fda2247c39bd"
    },
    "verdict": "pass",
    "resolution": "Repeated the focused tests after the rebase."
  },
  {
    "id": "dependency-pull-edge-cases",
    "attempt": 3,
    "revision": "rebased on 0615f7a456 + working tree",
    "digest": "c11cbc3e9ae279208f8ff14cb1e99d7ce090ce26c9d80b7e483bfc5052a434f1",
    "proof_kind": "local",
    "observed": "The focused tests pass on the rebased branch, including the promotion and closure writer checks. The HTTP probe was not repeated.",
    "commands": [
      "See Verification."
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/pr6400-rebase/regressions.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/pr6400-rebase/regressions.log": "4ed12f459267e5fd7931760b48858356e6659514410a148c81a1fda2247c39bd"
    },
    "verdict": "pass",
    "resolution": "Repeated the focused tests after the rebase."
  }
]
```

## Fix-up scope

Dependency recovery retries failed reads and admissions for the affected task.
The startup query filters active dependency intents. Manual removal of the last
unfinished predecessor and failed launches leave the saved request available
without making it eligible for dependency recovery. The HTTP probe uses the
production move route with SQLite and a substituted agent runtime.
