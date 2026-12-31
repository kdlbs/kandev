---
id: "01-completed-task-successor"
specification_version: 1
title: "Continue on a completed task"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-DYNAMIC-PROFILE-RECOVERY-001
acceptance_criteria:
  - AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-001.8
system_design:
  - ../../specs/agents/system-design/dynamic-profile-route-recovery.md
---

# Task 01: Continue on a completed task

## Summary

Let the mid-turn provider-failover successor start when its task was completed
while the failed agent was working, and leave the task completed. Refuse an
automatic failed-route Retry on a completed task. Fixes #6496.

## In scope

- The `continuesConversation` start option and `scheduleTaskForSessionStart`.
- Setting the option in `startDynamicRelaunchCreatedSession`.
- Two regression tests.
- Withholding the permission from an `auto_failed_route_retry` relaunch, with a
  regression test.

## Out of scope

- Manual recovery actions, Office launches and workflow turn-end evaluation.
- The prompt that the failed-route retry sends.

## Acceptance

- On a completed task, candidate 2 launches once with the continuation package
  and the task stays `COMPLETED` through running and turn end.
- On a cancelled task no successor launches.
- On a completed task the automatic failed-route retry launches nothing and the
  task stays `COMPLETED`.
- Other starts on a completed task are still refused.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/orchestrator/task_operations.go",
    "apps/backend/internal/orchestrator/dynamic_launch.go",
    "apps/backend/internal/orchestrator/dynamic_midturn_replacement_test.go",
    "apps/backend/internal/orchestrator/dynamic_midturn_failover_test.go",
    "apps/backend/internal/orchestrator/event_handlers_streaming_test.go",
    "apps/backend/internal/orchestrator/event_handlers_streaming.go"
  ],
  "scenarios": [
    {
      "id": "completed-task-successor",
      "ac": ["AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-001.8"],
      "owner": "01-completed-task-successor",
      "setup": "mid-turn fixture with a completed task and the production runtime-state hook",
      "action": "fail the working candidate with a usage limit, then report the successor running and end its turn",
      "expected": "one continuation launch and the task stays COMPLETED",
      "check": "focused orchestrator Go test",
      "surfaces": []
    },
    {
      "id": "completed-task-new-start-refused",
      "ac": ["AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-001.8"],
      "owner": "01-completed-task-successor",
      "setup": "a completed task with a waiting session",
      "action": "schedule ordinary new work for the session",
      "expected": "scheduling is refused and the task stays COMPLETED",
      "check": "focused orchestrator Go test",
      "surfaces": []
    },
    {
      "id": "completed-task-retry-refused",
      "ac": ["AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-001.8"],
      "owner": "01-completed-task-successor",
      "setup": "a completed task whose session has the auto_failed_route_retry route reason",
      "action": "relaunch the successor",
      "expected": "no launch, manual recovery and the task stays COMPLETED",
      "check": "focused orchestrator Go test",
      "surfaces": []
    },
    {
      "id": "cancelled-task-refused",
      "ac": ["AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-001.8"],
      "owner": "01-completed-task-successor",
      "setup": "mid-turn fixture with a cancelled task",
      "action": "fail the working candidate with a usage limit",
      "expected": "no successor launch",
      "check": "focused orchestrator Go test",
      "surfaces": []
    }
  ]
}
```

## Verification

Write the completed-task test first and confirm it fails with
`dynamic route action successor launch failed`. The likely hidden failure is a
later runtime write reopening the task, so the test must call
`SetOnTaskRuntimeStateReconcile(f.svc.reconcileTaskStateForRuntime)` on the
fixture's executor, then drive the running reconcile and `writeTaskReviewState`
and read the task from the SQLite repository. Unset inherited `KANDEV_*`
variables before running tests.

```bash
(cd apps/backend && go test -trimpath -race ./internal/orchestrator -run 'MidTurn|DynamicRelaunch|FailedRoute|LaunchDynamicRouteAction|DynamicRouteAction|ScheduleTaskForSession|StartCreatedSession' -count=1)
bash scripts/lint-go-changed apps/backend/internal/orchestrator/task_operations.go apps/backend/internal/orchestrator/dynamic_launch.go apps/backend/internal/orchestrator/dynamic_midturn_replacement_test.go
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Lifecycle evidence

- The completed-task successor test follows the automatic mid-turn route
  through launch, a running reconcile, and the turn-end review write. It checks
  the persisted task state after both writes.
- The cancelled-task test checks cancellation ownership by asserting that the
  successor launch does not occur and the persisted task remains cancelled.
- The ordinary-start test checks the entry-path boundary: only a dynamic
  continuation may keep a completed task; ordinary scheduling stays refused.
- The failed-route Retry test checks the separate automatic route reason. It
  verifies that a completed task keeps its manual recovery and launches no
  successor. The deferred replay path retains the session route reason and uses
  the same launcher boundary; a separate completed-task retry replay test is
  not present.
- The deferred-replay test replays a ceiling-deferred successor on a completed
  task and checks the persisted task state.
- Duplicate delivery and stale generations use the existing cases in the same
  focused race-test selection.
- There is no stored continuation permission to recover after restart. Each
  automatic relaunch supplies the permission at its shared launch boundary.

## Files likely touched

- `apps/backend/internal/orchestrator/task_operations.go`
- `apps/backend/internal/orchestrator/dynamic_launch.go`
- `apps/backend/internal/orchestrator/dynamic_midturn_replacement_test.go`

## Dependencies

None.

## Risks

- `startCreatedSession` carries lint suppressions for its size; add no branches
  there.

## Parallelism

`sequential`

## Inputs

- [Route recovery design](../../specs/agents/system-design/dynamic-profile-route-recovery.md), continuation bullets.
- `task_operations.go`: `startCreatedSessionOptions`, `startCreatedSession`,
  `scheduleTaskForSession`, and its continuation-aware state helpers.
- `dynamic_launch.go`: `startDynamicRelaunchCreatedSession`.
- `dynamic_midturn_replacement_test.go`: `recordSuccessorLaunches`, `failWithUsageLimit`, `requireContinuationLaunch`.
- `event_handlers_streaming_test.go`: persisted task-service adapter used to exercise production task-state reconciliation.
- The patch in issue #6496, written against `9d1780ff1`.

## Results

```json
[
  {
    "id": "completed-task-successor",
    "attempt": 1,
    "revision": "a26fdb844b+dirty",
    "digest": "0d67bb1688c9ce06a8493e0ef2c4c695dfd23c967f6e619d37297ed2cef46312",
    "observed": "The completed-task mid-turn regression failed at successor launch with the expected dynamic route action successor launch failed error.",
    "evidence": [
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/red-baseline.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/red-baseline.txt": "5d5d71e092f6a085f59e6e5e64dd91f4ebc6e237ceac49c4e9f3b2139babf23a"
    },
    "verdict": "fail"
  },
  {
    "id": "completed-task-successor",
    "attempt": 2,
    "revision": "a26fdb844b+dirty",
    "digest": "b5abc8aaa6e74066fb63a5058b547bd24b2c964d800a5c80ceed15f34680dcff",
    "observed": "The focused race selection passed. The dynamic successor launched once with continuation context, and persisted task state remained COMPLETED after running reconciliation and the turn-end review write.",
    "evidence": [
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/focused-race-tests.txt",
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/verification-summary.md"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/focused-race-tests.txt": "3ecd042215f13e2578e6b0996a39a4753de0b5db149eadc46b29163a60956248",
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/verification-summary.md": "21974fbeee6ac9812a94f19818d34e3f727a3d0d0024d814ce1955185853e56c"
    },
    "verdict": "pass",
    "resolution": "Permit only automatic dynamic successor launches to continue a completed task, preserve completed state on both scheduling paths, and verify ordinary starts and cancellations remain refused."
  },
  {
    "id": "completed-task-new-start-refused",
    "attempt": 1,
    "revision": "a26fdb844b+dirty",
    "digest": "b5abc8aaa6e74066fb63a5058b547bd24b2c964d800a5c80ceed15f34680dcff",
    "observed": "The focused race selection passed; ordinary scheduling on a completed task was refused and the task stayed COMPLETED.",
    "evidence": [
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/focused-race-tests.txt",
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/verification-summary.md"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/focused-race-tests.txt": "3ecd042215f13e2578e6b0996a39a4753de0b5db149eadc46b29163a60956248",
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/verification-summary.md": "21974fbeee6ac9812a94f19818d34e3f727a3d0d0024d814ce1955185853e56c"
    },
    "verdict": "pass"
  },
  {
    "id": "cancelled-task-refused",
    "attempt": 1,
    "revision": "a26fdb844b+dirty",
    "digest": "b5abc8aaa6e74066fb63a5058b547bd24b2c964d800a5c80ceed15f34680dcff",
    "observed": "The focused race selection passed; a cancelled task did not launch a successor and remained cancelled.",
    "evidence": [
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/focused-race-tests.txt",
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/verification-summary.md"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/focused-race-tests.txt": "3ecd042215f13e2578e6b0996a39a4753de0b5db149eadc46b29163a60956248",
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/verification-summary.md": "21974fbeee6ac9812a94f19818d34e3f727a3d0d0024d814ce1955185853e56c"
    },
    "verdict": "pass"
  },
  {
    "id": "completed-task-successor",
    "attempt": 3,
    "revision": "23cd127724+dirty",
    "digest": "da7ab2b79d117ede41a917e664add18e7111153f45736810ebd9e75d4be3e82d",
    "observed": "Focused race selection passed including the new ceiling-deferred replay case, which failed without the continuation permission. Direct and replayed successors launched once and the task stayed COMPLETED.",
    "evidence": [
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/review-qa/focused-race-tests.txt",
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/review-qa/deferred-red.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/review-qa/focused-race-tests.txt": "11f9cf1c2d37c3937979565427ef1518fbf2a4884ebe0d561701b8ced76f467e",
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/review-qa/deferred-red.txt": "e6d7568b30879c4f380a3d7b0bbe5fd28bc7ca7bf7d0fd74120aa2964a6c798a"
    },
    "verdict": "pass",
    "resolution": "The continuation permission added for the original failure covers the deferred replay; review added its regression test and refreshed the proof."
  },
  {
    "id": "completed-task-new-start-refused",
    "attempt": 2,
    "revision": "23cd127724+dirty",
    "digest": "da7ab2b79d117ede41a917e664add18e7111153f45736810ebd9e75d4be3e82d",
    "observed": "Focused race selection passed; ordinary scheduling on a completed task was refused.",
    "evidence": [
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/review-qa/focused-race-tests.txt",
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/review-qa/deferred-red.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/review-qa/focused-race-tests.txt": "11f9cf1c2d37c3937979565427ef1518fbf2a4884ebe0d561701b8ced76f467e",
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/review-qa/deferred-red.txt": "e6d7568b30879c4f380a3d7b0bbe5fd28bc7ca7bf7d0fd74120aa2964a6c798a"
    },
    "verdict": "pass",
    "resolution": "Review added the ceiling-deferred replay regression test and refreshed the proof on the changed inputs."
  },
  {
    "id": "cancelled-task-refused",
    "attempt": 2,
    "revision": "23cd127724+dirty",
    "digest": "da7ab2b79d117ede41a917e664add18e7111153f45736810ebd9e75d4be3e82d",
    "observed": "Focused race selection passed; a cancelled task launched no successor.",
    "evidence": [
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/review-qa/focused-race-tests.txt",
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/review-qa/deferred-red.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/review-qa/focused-race-tests.txt": "11f9cf1c2d37c3937979565427ef1518fbf2a4884ebe0d561701b8ced76f467e",
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/review-qa/deferred-red.txt": "e6d7568b30879c4f380a3d7b0bbe5fd28bc7ca7bf7d0fd74120aa2964a6c798a"
    },
    "verdict": "pass",
    "resolution": "Review added the ceiling-deferred replay regression test and refreshed the proof on the changed inputs."
  },
  {
    "id": "completed-task-successor",
    "attempt": 4,
    "revision": "f864642a3a+dirty",
    "digest": "0ce7bd2ca59248aff53b409b2a992e1422233cf86adc63ef4971da4170eb2c0e",
    "observed": "The focused orchestrator race selection passed. The automatic provider-failover successor and its completed-task ceiling replay launched once with continuation context; task state remained COMPLETED through the running reconcile and turn-end review write.",
    "evidence": [
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/review-qa/focused-race-final.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/review-qa/focused-race-final.txt": "55a0aba17e35c68e792741a5741c10354ec4686bbdfb1e839fff300c3d4176ec"
    },
    "verdict": "pass",
    "resolution": "Preserve the completion permission for the automatic provider-failover successor while refusing the separate automatic failed-route Retry on completed tasks."
  },
  {
    "id": "completed-task-new-start-refused",
    "attempt": 3,
    "revision": "f864642a3a+dirty",
    "digest": "0ce7bd2ca59248aff53b409b2a992e1422233cf86adc63ef4971da4170eb2c0e",
    "observed": "The focused orchestrator race selection passed; ordinary scheduling on a completed task was refused and the task stayed COMPLETED.",
    "evidence": [
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/review-qa/focused-race-final.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/review-qa/focused-race-final.txt": "55a0aba17e35c68e792741a5741c10354ec4686bbdfb1e839fff300c3d4176ec"
    },
    "verdict": "pass",
    "resolution": "Keep the continuation permission limited to the automatic provider-failover route reason."
  },
  {
    "id": "cancelled-task-refused",
    "attempt": 3,
    "revision": "f864642a3a+dirty",
    "digest": "0ce7bd2ca59248aff53b409b2a992e1422233cf86adc63ef4971da4170eb2c0e",
    "observed": "The focused orchestrator race selection passed; a cancelled task launched no successor and remained cancelled.",
    "evidence": [
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/review-qa/focused-race-final.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/review-qa/focused-race-final.txt": "55a0aba17e35c68e792741a5741c10354ec4686bbdfb1e839fff300c3d4176ec"
    },
    "verdict": "pass",
    "resolution": "The narrowed route-reason guard leaves cancelled-task refusal unchanged."
  },
  {
    "id": "completed-task-retry-refused",
    "attempt": 1,
    "revision": "f864642a3a+dirty",
    "digest": "2feb0a28a7ef79e004ae73a0998d49d86fd9720429b38fb96626a5998d177de7",
    "observed": "Before the route-reason guard, the completed-task automatic failed-route Retry returned success and dispatched a successor, contrary to the new expected refusal.",
    "evidence": [
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/review-qa/completed-retry-red.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/review-qa/completed-retry-red.txt": "883a7214a1f8a183b207059e860d2a14f445c484c528aabce6ce85c797cd1b0a"
    },
    "verdict": "fail"
  },
  {
    "id": "completed-task-retry-refused",
    "attempt": 2,
    "revision": "f864642a3a+dirty",
    "digest": "0ce7bd2ca59248aff53b409b2a992e1422233cf86adc63ef4971da4170eb2c0e",
    "observed": "The focused race selection passed. The auto_failed_route_retry launch was refused, no agent launched, the route returned to action_required manual recovery, and task state remained COMPLETED.",
    "evidence": [
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/review-qa/completed-retry-green.txt",
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/review-qa/focused-race-final.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/review-qa/completed-retry-green.txt": "7fa5fdcf97abe3f9f8bdbd55c503d2546885ccb7bbabb38d2b5fb66d135fa4aa",
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/review-qa/focused-race-final.txt": "55a0aba17e35c68e792741a5741c10354ec4686bbdfb1e839fff300c3d4176ec"
    },
    "verdict": "pass",
    "resolution": "Withhold continuesConversation when the session route reason is auto_failed_route_retry; keep the existing retry prompt unchanged and preserve manual recovery on completed tasks."
  }
]
```
