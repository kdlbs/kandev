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

Let the mid-turn provider-failover successor and an explicit manual Retry or
Try next start when their task was completed while the failed agent was working,
and leave the task completed. Refuse automatic retries and ordinary starts on a
completed task. Fixes #6496.

## In scope

- The `continuesConversation` start option and `scheduleTaskForSessionStart`.
- Setting the option in `startDynamicRelaunchCreatedSession`.
- Carrying explicit manual route-action permission through `promptTask` and
  missing-execution fallback to `startCreatedSession`.
- Capturing the dynamic route reason in ceiling-deferred replay payloads.
- Regressions for the two-sweep failed-route retry and refused-session state.
- Withholding the permission from an `auto_failed_route_retry` relaunch, with a
  regression test.
- Regressions for manual Retry and Try next on completed tasks through both
  resumable prompt and cold fresh-start fallback paths.

## Out of scope

- Office launches and workflow turn-end evaluation.
- The prompt that the failed-route retry sends.

## Acceptance

- On a completed task, candidate 2 launches once with the continuation package
  and the task stays `COMPLETED` through running and turn end.
- On a completed task, explicit manual Retry and Try next each dispatch once in
  a resumable session or start one fresh agent after `ErrExecutionNotFound`; the
  task stays `COMPLETED` through running and turn end.
- Manual Retry and Try next remain refused on a cancelled task.
- On a cancelled task no successor launches.
- On a completed task the automatic failed-route retry launches nothing, the
  session stays `WAITING_FOR_INPUT`, and the task stays `COMPLETED`.
- A due policy wait/retry on a completed task launches nothing, returns to
  `WAITING_FOR_INPUT` manual recovery and leaves the task `COMPLETED`.
- A ceiling-deferred failed-route retry that becomes eligible after the task
  completes is dropped on its first replay sweep; a second sweep cannot launch
  it.
- Other starts on a completed task are still refused.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".changelog/pr-6555.json",
    "apps/backend/internal/orchestrator/task_operations.go",
    "apps/backend/internal/orchestrator/dynamic_launch.go",
    "apps/backend/internal/orchestrator/ceiling_replay.go",
    "apps/backend/internal/orchestrator/ceiling_seam5.go",
    "apps/backend/internal/orchestrator/dynamic_midturn_replacement_test.go",
    "apps/backend/internal/orchestrator/dynamic_midturn_failover_test.go",
    "apps/backend/internal/orchestrator/event_handlers_streaming_test.go",
    "apps/backend/internal/orchestrator/event_handlers_streaming.go",
    "apps/backend/internal/orchestrator/event_handlers_workflow.go",
    "apps/backend/internal/orchestrator/prompt_dispatch_failure_handoff_test.go",
    "apps/backend/internal/orchestrator/wake_request_settlement_test.go",
    "apps/backend/internal/orchestrator/dynamic_completed_task_manual_recovery_test.go",
    "apps/backend/internal/orchestrator/dynamic_policy_recovery.go",
    "apps/backend/internal/orchestrator/dynamic_policy_recovery_race_test.go"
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
      "setup": "an automatic failed-route Retry is ceiling-deferred while its task is active, then the task completes before replay",
      "action": "run two retryOneDeferredCeilingLaunch sweeps",
      "expected": "no launch; the record is dropped; the session remains WAITING_FOR_INPUT with action_required manual recovery; the task stays COMPLETED",
      "check": "focused orchestrator Go test",
      "surfaces": []
    },
    {
      "id": "completed-task-manual-route-action",
      "ac": ["AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-001.8"],
      "owner": "01-completed-task-successor",
      "setup": "a completed task with a route in action_required and either a resumable execution or a missing execution",
      "action": "select Retry or Try next and launch the route action",
      "expected": "one prompt dispatch or one fresh launch; the task remains COMPLETED through running and turn end",
      "check": "focused orchestrator Go test",
      "surfaces": []
    },
    {
      "id": "completed-task-manual-retry-replay",
      "ac": ["AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-001.8"],
      "owner": "01-completed-task-successor",
      "setup": "a persisted manual-origin dynamic relaunch deferral whose task completes before replay, including an older payload without a route reason",
      "action": "run two retryOneDeferredCeilingLaunch sweeps",
      "expected": "one fresh launch on the first sweep, no duplicate on the second, and the task remains COMPLETED",
      "check": "focused orchestrator Go test",
      "surfaces": []
    },
    {
      "id": "completed-task-manual-cancelled-refused",
      "ac": ["AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-001.8"],
      "owner": "01-completed-task-successor",
      "setup": "a cancelled task with an explicit manual Retry route action",
      "action": "launch the route action",
      "expected": "no prompt or agent launch; task remains CANCELLED",
      "check": "focused orchestrator Go test",
      "surfaces": []
    },
    {
      "id": "completed-task-policy-retry-refused",
      "ac": ["AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-001.8"],
      "owner": "01-completed-task-successor",
      "setup": "a due dynamic route policy wait/retry whose task has completed",
      "action": "run the dynamic policy recovery sweep",
      "expected": "no launch; the task stays COMPLETED and the route returns to WAITING_FOR_INPUT manual recovery",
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
(cd apps/backend && go test -trimpath -race ./internal/orchestrator -run 'MidTurn|DynamicRelaunch|DynamicRouteAction|DynamicPolicyRecovery|FailedRoute|LaunchDynamicRouteAction|ScheduleTaskForSession|StartCreatedSession' -count=1)
bash scripts/lint-go-changed apps/backend/internal/orchestrator/ceiling_replay.go apps/backend/internal/orchestrator/dynamic_launch.go apps/backend/internal/orchestrator/event_handlers_workflow.go apps/backend/internal/orchestrator/prompt_dispatch_failure_handoff_test.go apps/backend/internal/orchestrator/task_operations.go apps/backend/internal/orchestrator/wake_request_settlement_test.go apps/backend/internal/orchestrator/dynamic_completed_task_manual_recovery_test.go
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
  verifies that a completed task keeps its manual recovery, stays
  `WAITING_FOR_INPUT`, and launches no successor. The two-sweep deferred replay
  test verifies that the route reason is stored in the payload, the first sweep
  drops the now-ineligible retry, and a second sweep cannot relaunch it.
- The due policy recovery test runs the real timer sweep after completing the
  task and verifies that the policy retry launches no successor, the task stays
  `COMPLETED`, and the session returns to `WAITING_FOR_INPUT` manual recovery.
- The deferred-replay test replays a ceiling-deferred successor on a completed
  task and checks the persisted task state.
- Manual Retry and Try next are exercised through `LaunchDynamicRouteAction`
  with both a prompt-ready execution and an `ErrExecutionNotFound` fallback.
  The test checks route activation and preserves `COMPLETED` through running
  reconciliation and turn end. Manual actions on cancelled tasks launch nothing.
- Manual ceiling replay uses a persisted `launchOriginManual` record because
  live manual admission overrides the ceiling. Current and legacy payloads
  replay on the first sweep, do not launch again on the second, and preserve
  the completed task state.
- Duplicate delivery and stale generations use the existing cases in the same
  focused race-test selection.
- Automatic continuation permission is selected from the captured route reason;
  explicit manual permission is selected from launch origin and carried through
  prompt fallback. Deferred replay uses the stored launch origin, while the
  route reason remains available for automatic prompt selection.

## Files likely touched

- `.changelog/pr-6555.json`
- `apps/backend/internal/orchestrator/task_operations.go`
- `apps/backend/internal/orchestrator/dynamic_launch.go`
- `apps/backend/internal/orchestrator/ceiling_replay.go`
- `apps/backend/internal/orchestrator/ceiling_seam5.go`
- `apps/backend/internal/orchestrator/dynamic_midturn_replacement_test.go`
- `apps/backend/internal/orchestrator/dynamic_completed_task_manual_recovery_test.go`
- `apps/backend/internal/orchestrator/event_handlers_workflow.go`
- `apps/backend/internal/orchestrator/prompt_dispatch_failure_handoff_test.go`
- `apps/backend/internal/orchestrator/wake_request_settlement_test.go`
- `apps/backend/internal/orchestrator/dynamic_policy_recovery.go`
- `apps/backend/internal/orchestrator/dynamic_policy_recovery_race_test.go`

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
- `ceiling_replay.go` and `ceiling_seam5.go`: persisted route reason and
  terminal replay result for a completed-task failed-route retry.
- `dynamic_midturn_replacement_test.go`: `recordSuccessorLaunches`, `failWithUsageLimit`, `requireContinuationLaunch`.
- `event_handlers_workflow.go`: prompt-dispatch failure handoff and
  missing-execution fresh-start fallback.
- `dynamic_policy_recovery.go` and `dynamic_policy_recovery_race_test.go`: due
  timer recovery path and fixture setup for a completed-task policy retry.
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
  },
  {
    "id": "completed-task-successor",
    "attempt": 5,
    "revision": "14fe6b2547+dirty",
    "digest": "325392cc6bf0bebd7e80eb8a05116e1cadff4b1dd50c93c8696e55eed3e0bd17",
    "observed": "The current focused orchestrator race selection passed. The completed-task provider-failover successor launched with continuation context, persisted task state stayed COMPLETED through running and turn end, and its ceiling replay remained allowed.",
    "evidence": [
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/review-qa/focused-race-policy-retry-green.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/review-qa/focused-race-policy-retry-green.txt": "3804c3ee8c3eee62759485499869cc10b568bacf811121ff7f503d51a4b37444"
    },
    "verdict": "pass",
    "resolution": "Limit completed-task continuation to the captured auto_provider_failover reason while preserving its direct and ceiling-deferred continuation paths."
  },
  {
    "id": "completed-task-new-start-refused",
    "attempt": 4,
    "revision": "14fe6b2547+dirty",
    "digest": "325392cc6bf0bebd7e80eb8a05116e1cadff4b1dd50c93c8696e55eed3e0bd17",
    "observed": "The current focused orchestrator race selection passed; ordinary scheduling on a completed task was refused and the task stayed COMPLETED.",
    "evidence": [
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/review-qa/focused-race-policy-retry-green.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/review-qa/focused-race-policy-retry-green.txt": "3804c3ee8c3eee62759485499869cc10b568bacf811121ff7f503d51a4b37444"
    },
    "verdict": "pass",
    "resolution": "Retain the completed-task check for ordinary scheduling while allowing only the automatic provider-failover successor."
  },
  {
    "id": "completed-task-retry-refused",
    "attempt": 3,
    "revision": "14fe6b2547+dirty",
    "digest": "325392cc6bf0bebd7e80eb8a05116e1cadff4b1dd50c93c8696e55eed3e0bd17",
    "observed": "The two-sweep deferred failed-route Retry regression reproduced the second-sweep launch after the first refusal changed the session projection.",
    "evidence": [
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/review-qa/deferred-retry-two-sweeps-red.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/review-qa/deferred-retry-two-sweeps-red.txt": "81895c9423defff55103dec603b0a283b7121e92a96b1f8ca724ca275cb85d03"
    },
    "verdict": "fail",
    "resolution": "Capture the route reason in the deferred payload, refuse completed-task failed-route Retry, restore WAITING_FOR_INPUT manual recovery, and terminally drop the deferred record."
  },
  {
    "id": "completed-task-retry-refused",
    "attempt": 4,
    "revision": "14fe6b2547+dirty",
    "digest": "325392cc6bf0bebd7e80eb8a05116e1cadff4b1dd50c93c8696e55eed3e0bd17",
    "observed": "The current focused orchestrator race selection passed. Two replay sweeps launched no agent; the first refusal dropped the deferred record, kept the route action_required, restored WAITING_FOR_INPUT, and left the task COMPLETED.",
    "evidence": [
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/review-qa/focused-race-policy-retry-green.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/review-qa/focused-race-policy-retry-green.txt": "3804c3ee8c3eee62759485499869cc10b568bacf811121ff7f503d51a4b37444"
    },
    "verdict": "pass",
    "resolution": "Preserve the captured route reason through replay and make completed-task failed-route retry refusal terminal."
  },
  {
    "id": "completed-task-policy-retry-refused",
    "attempt": 1,
    "revision": "14fe6b2547+dirty",
    "digest": "325392cc6bf0bebd7e80eb8a05116e1cadff4b1dd50c93c8696e55eed3e0bd17",
    "observed": "Before narrowing the continuation flag, the real due policy recovery sweep launched one agent on a completed task.",
    "evidence": [
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/review-qa/policy-retry-completed-red.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/review-qa/policy-retry-completed-red.txt": "aa6a76b55b8b171c7286ed359564f7f8f5a024cdd03e80b157a2523c6ca6e271"
    },
    "verdict": "fail",
    "resolution": "Set continuation permission only for RouteReasonAutoProviderFailover and cover the due retry through runDynamicPolicyRecovery."
  },
  {
    "id": "completed-task-policy-retry-refused",
    "attempt": 2,
    "revision": "14fe6b2547+dirty",
    "digest": "325392cc6bf0bebd7e80eb8a05116e1cadff4b1dd50c93c8696e55eed3e0bd17",
    "observed": "The focused policy recovery regression and combined orchestrator race selection passed. A due policy retry launched no agent, returned the session to WAITING_FOR_INPUT/action_required manual recovery, and left the task COMPLETED.",
    "evidence": [
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/review-qa/policy-retry-completed-green.txt",
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/review-qa/focused-race-policy-retry-green.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/review-qa/policy-retry-completed-green.txt": "db314f9192894714ae36591b0a01ac8dbf08a789b684cf395552f3b4fb93fdf7",
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/review-qa/focused-race-policy-retry-green.txt": "3804c3ee8c3eee62759485499869cc10b568bacf811121ff7f503d51a4b37444"
    },
    "verdict": "pass",
    "resolution": "Permit completed-task continuation only for auto_provider_failover; due policy retries keep their captured retry_due reason and remain refused."
  },
  {
    "id": "cancelled-task-refused",
    "attempt": 4,
    "revision": "14fe6b2547+dirty",
    "digest": "325392cc6bf0bebd7e80eb8a05116e1cadff4b1dd50c93c8696e55eed3e0bd17",
    "observed": "The current focused orchestrator race selection passed; a cancelled task launched no successor and remained cancelled.",
    "evidence": [
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/review-qa/focused-race-policy-retry-green.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/review-qa/focused-race-policy-retry-green.txt": "3804c3ee8c3eee62759485499869cc10b568bacf811121ff7f503d51a4b37444"
    },
    "verdict": "pass",
    "resolution": "Keep the cancelled-task guard independent from the provider-failover continuation permission."
  },
  {
    "id": "completed-task-successor",
    "attempt": 6,
    "revision": "14fe6b2547+dirty",
    "digest": "325392cc6bf0bebd7e80eb8a05116e1cadff4b1dd50c93c8696e55eed3e0bd17",
    "observed": "The final focused orchestrator race selection passed. Only the auto_provider_failover successor and its ceiling replay continued the completed task; it stayed COMPLETED through the running reconcile and turn end.",
    "evidence": [
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/review-qa/focused-race-provider-only-final.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/review-qa/focused-race-provider-only-final.txt": "3afb827a8d26176bd832e1ca622896e3010f34247e9a6eb36f62531fd93d3220"
    },
    "verdict": "pass",
    "resolution": "Restrict continuation permission to auto_provider_failover and preserve the successor and deferred replay paths."
  },
  {
    "id": "completed-task-new-start-refused",
    "attempt": 5,
    "revision": "14fe6b2547+dirty",
    "digest": "325392cc6bf0bebd7e80eb8a05116e1cadff4b1dd50c93c8696e55eed3e0bd17",
    "observed": "The final focused orchestrator race selection passed; ordinary scheduling on a completed task was refused and the task stayed COMPLETED.",
    "evidence": [
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/review-qa/focused-race-provider-only-final.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/review-qa/focused-race-provider-only-final.txt": "3afb827a8d26176bd832e1ca622896e3010f34247e9a6eb36f62531fd93d3220"
    },
    "verdict": "pass",
    "resolution": "Keep ordinary scheduling refused while allowing only the automatic provider-failover continuation."
  },
  {
    "id": "completed-task-retry-refused",
    "attempt": 5,
    "revision": "14fe6b2547+dirty",
    "digest": "325392cc6bf0bebd7e80eb8a05116e1cadff4b1dd50c93c8696e55eed3e0bd17",
    "observed": "The final focused orchestrator race selection passed. A ceiling-deferred failed-route Retry on a completed task launched no agent over two sweeps, dropped its record, restored WAITING_FOR_INPUT/action_required manual recovery, and left the task COMPLETED.",
    "evidence": [
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/review-qa/focused-race-provider-only-final.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/review-qa/focused-race-provider-only-final.txt": "3afb827a8d26176bd832e1ca622896e3010f34247e9a6eb36f62531fd93d3220"
    },
    "verdict": "pass",
    "resolution": "Persist the route reason and terminally refuse completed-task non-continuation relaunches."
  },
  {
    "id": "completed-task-policy-retry-refused",
    "attempt": 3,
    "revision": "14fe6b2547+dirty",
    "digest": "325392cc6bf0bebd7e80eb8a05116e1cadff4b1dd50c93c8696e55eed3e0bd17",
    "observed": "The final focused orchestrator race selection passed. The real due policy recovery sweep launched no agent and returned the completed task session to WAITING_FOR_INPUT/action_required manual recovery.",
    "evidence": [
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/review-qa/focused-race-provider-only-final.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/review-qa/focused-race-provider-only-final.txt": "3afb827a8d26176bd832e1ca622896e3010f34247e9a6eb36f62531fd93d3220"
    },
    "verdict": "pass",
    "resolution": "Set completed-task continuation permission only for auto_provider_failover; refuse and terminally drop other completed-task relaunches."
  },
  {
    "id": "cancelled-task-refused",
    "attempt": 5,
    "revision": "14fe6b2547+dirty",
    "digest": "325392cc6bf0bebd7e80eb8a05116e1cadff4b1dd50c93c8696e55eed3e0bd17",
    "observed": "The final focused orchestrator race selection passed; a cancelled task launched no successor and remained cancelled.",
    "evidence": [
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/review-qa/focused-race-provider-only-final.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/review-qa/focused-race-provider-only-final.txt": "3afb827a8d26176bd832e1ca622896e3010f34247e9a6eb36f62531fd93d3220"
    },
    "verdict": "pass",
    "resolution": "Keep cancellation refusal independent from the provider-failover continuation."
  },
  {
    "id": "completed-task-successor",
    "attempt": 7,
    "revision": "14fe6b2547+dirty",
    "digest": "325392cc6bf0bebd7e80eb8a05116e1cadff4b1dd50c93c8696e55eed3e0bd17",
    "observed": "The final focused orchestrator race selection passed. Only the auto_provider_failover successor and its ceiling replay continued the completed task; it stayed COMPLETED through the running reconcile and turn end.",
    "evidence": [
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/review-qa/focused-race-final-review-fix.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/review-qa/focused-race-final-review-fix.txt": "e77b76df15bd669d2ccfd9c7fb9525eefa0fa6d86c8568317e6586ddcbd7ceab"
    },
    "verdict": "pass",
    "resolution": "Restrict continuation permission to auto_provider_failover and preserve the successor and deferred replay paths."
  },
  {
    "id": "completed-task-new-start-refused",
    "attempt": 6,
    "revision": "14fe6b2547+dirty",
    "digest": "325392cc6bf0bebd7e80eb8a05116e1cadff4b1dd50c93c8696e55eed3e0bd17",
    "observed": "The final focused orchestrator race selection passed; ordinary scheduling on a completed task was refused and the task stayed COMPLETED.",
    "evidence": [
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/review-qa/focused-race-final-review-fix.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/review-qa/focused-race-final-review-fix.txt": "e77b76df15bd669d2ccfd9c7fb9525eefa0fa6d86c8568317e6586ddcbd7ceab"
    },
    "verdict": "pass",
    "resolution": "Keep ordinary scheduling refused while allowing only the automatic provider-failover continuation."
  },
  {
    "id": "completed-task-retry-refused",
    "attempt": 6,
    "revision": "14fe6b2547+dirty",
    "digest": "325392cc6bf0bebd7e80eb8a05116e1cadff4b1dd50c93c8696e55eed3e0bd17",
    "observed": "The final focused orchestrator race selection passed. A ceiling-deferred failed-route Retry on a completed task launched no agent over two sweeps, dropped its record, restored WAITING_FOR_INPUT/action_required manual recovery, and left the task COMPLETED.",
    "evidence": [
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/review-qa/focused-race-final-review-fix.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/review-qa/focused-race-final-review-fix.txt": "e77b76df15bd669d2ccfd9c7fb9525eefa0fa6d86c8568317e6586ddcbd7ceab"
    },
    "verdict": "pass",
    "resolution": "Persist the route reason and terminally refuse completed-task non-continuation relaunches."
  },
  {
    "id": "completed-task-policy-retry-refused",
    "attempt": 4,
    "revision": "14fe6b2547+dirty",
    "digest": "325392cc6bf0bebd7e80eb8a05116e1cadff4b1dd50c93c8696e55eed3e0bd17",
    "observed": "The final focused orchestrator race selection passed. The real due policy recovery sweep launched no agent and returned the completed task session to WAITING_FOR_INPUT/action_required manual recovery.",
    "evidence": [
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/review-qa/focused-race-final-review-fix.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/review-qa/focused-race-final-review-fix.txt": "e77b76df15bd669d2ccfd9c7fb9525eefa0fa6d86c8568317e6586ddcbd7ceab"
    },
    "verdict": "pass",
    "resolution": "Set completed-task continuation permission only for auto_provider_failover; refuse and terminally drop other completed-task relaunches."
  },
  {
    "id": "cancelled-task-refused",
    "attempt": 6,
    "revision": "14fe6b2547+dirty",
    "digest": "325392cc6bf0bebd7e80eb8a05116e1cadff4b1dd50c93c8696e55eed3e0bd17",
    "observed": "The final focused orchestrator race selection passed; a cancelled task launched no successor and remained cancelled.",
    "evidence": [
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/review-qa/focused-race-final-review-fix.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/review-qa/focused-race-final-review-fix.txt": "e77b76df15bd669d2ccfd9c7fb9525eefa0fa6d86c8568317e6586ddcbd7ceab"
    },
    "verdict": "pass",
    "resolution": "Keep cancellation refusal independent from the provider-failover continuation."
  },
  {
    "id": "completed-task-successor",
    "attempt": 8,
    "revision": "6df8987d2d+dirty",
    "digest": "1b77adf5495398cb6685d2fddab00d3c99c6804f36a8011a77dfed0330fe42f6",
    "observed": "The focused race selection passed with the automatic provider-failover successor and its deferred replay preserving COMPLETED through running reconciliation and turn end.",
    "evidence": [
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/manual-recovery-20270101/focused-race.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/manual-recovery-20270101/focused-race.txt": "284ec6266f59e0d264e41b1d9bfccfe8a1e07120760799dab53c52cac880e11e"
    },
    "verdict": "pass",
    "resolution": "Retain automatic provider-failover continuation while adding manual route-action permission from its explicit origin."
  },
  {
    "id": "completed-task-new-start-refused",
    "attempt": 7,
    "revision": "6df8987d2d+dirty",
    "digest": "1b77adf5495398cb6685d2fddab00d3c99c6804f36a8011a77dfed0330fe42f6",
    "observed": "The focused race selection passed; ordinary scheduling on a completed task remained refused while manual route actions used the explicit-origin path.",
    "evidence": [
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/manual-recovery-20270101/focused-race.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/manual-recovery-20270101/focused-race.txt": "284ec6266f59e0d264e41b1d9bfccfe8a1e07120760799dab53c52cac880e11e"
    },
    "verdict": "pass",
    "resolution": "Keep ordinary scheduling refused while allowing only explicit manual route actions and the provider-failover successor."
  },
  {
    "id": "completed-task-retry-refused",
    "attempt": 7,
    "revision": "6df8987d2d+dirty",
    "digest": "1b77adf5495398cb6685d2fddab00d3c99c6804f36a8011a77dfed0330fe42f6",
    "observed": "The focused race selection passed; automatic failed-route Retry on a completed task launched nothing and its deferred record was dropped on the first sweep.",
    "evidence": [
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/manual-recovery-20270101/focused-race.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/manual-recovery-20270101/focused-race.txt": "284ec6266f59e0d264e41b1d9bfccfe8a1e07120760799dab53c52cac880e11e"
    },
    "verdict": "pass",
    "resolution": "Keep the automatic failed-route refusal and terminal replay drop separate from manual Retry and Try next."
  },
  {
    "id": "completed-task-manual-route-action",
    "attempt": 1,
    "revision": "6df8987d2d+dirty",
    "digest": "1b77adf5495398cb6685d2fddab00d3c99c6804f36a8011a77dfed0330fe42f6",
    "observed": "Retry and Try next each dispatched once on a completed task through both resumable prompt and cold ErrExecutionNotFound fallback paths. The task remained COMPLETED through launch, running reconciliation, and turn end.",
    "evidence": [
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/manual-recovery-20270101/focused-race.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/manual-recovery-20270101/focused-race.txt": "284ec6266f59e0d264e41b1d9bfccfe8a1e07120760799dab53c52cac880e11e"
    },
    "verdict": "pass"
  },
  {
    "id": "completed-task-manual-retry-replay",
    "attempt": 1,
    "revision": "6df8987d2d+dirty",
    "digest": "1b77adf5495398cb6685d2fddab00d3c99c6804f36a8011a77dfed0330fe42f6",
    "observed": "Current and legacy manual-origin ceiling records each launched once on the first sweep, did not relaunch on the second sweep, and preserved the completed task state.",
    "evidence": [
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/manual-recovery-20270101/focused-race.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/manual-recovery-20270101/focused-race.txt": "284ec6266f59e0d264e41b1d9bfccfe8a1e07120760799dab53c52cac880e11e"
    },
    "verdict": "pass"
  },
  {
    "id": "completed-task-manual-cancelled-refused",
    "attempt": 1,
    "revision": "6df8987d2d+dirty",
    "digest": "1b77adf5495398cb6685d2fddab00d3c99c6804f36a8011a77dfed0330fe42f6",
    "observed": "A manual Retry on a cancelled task emitted no prompt or fresh launch, and the task remained CANCELLED.",
    "evidence": [
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/manual-recovery-20270101/focused-race.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/manual-recovery-20270101/focused-race.txt": "284ec6266f59e0d264e41b1d9bfccfe8a1e07120760799dab53c52cac880e11e"
    },
    "verdict": "pass"
  },
  {
    "id": "completed-task-policy-retry-refused",
    "attempt": 5,
    "revision": "6df8987d2d+dirty",
    "digest": "1b77adf5495398cb6685d2fddab00d3c99c6804f36a8011a77dfed0330fe42f6",
    "observed": "The focused race selection passed; the due policy recovery sweep launched nothing on a completed task and returned it to manual recovery.",
    "evidence": [
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/manual-recovery-20270101/focused-race.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/manual-recovery-20270101/focused-race.txt": "284ec6266f59e0d264e41b1d9bfccfe8a1e07120760799dab53c52cac880e11e"
    },
    "verdict": "pass",
    "resolution": "Keep timed policy retries refused while explicit manual route actions are allowed."
  },
  {
    "id": "cancelled-task-refused",
    "attempt": 7,
    "revision": "6df8987d2d+dirty",
    "digest": "1b77adf5495398cb6685d2fddab00d3c99c6804f36a8011a77dfed0330fe42f6",
    "observed": "The focused race selection passed; cancelled tasks refused both the automatic successor and manual Retry and remained CANCELLED.",
    "evidence": [
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/manual-recovery-20270101/focused-race.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/https-github-com-kdl_i8t5nmgj/.kandev-artifacts/runs/dynamic-completed-task-successor/manual-recovery-20270101/focused-race.txt": "284ec6266f59e0d264e41b1d9bfccfe8a1e07120760799dab53c52cac880e11e"
    },
    "verdict": "pass",
    "resolution": "Keep cancellation refusal independent from manual continuation permission."
  }
]
```
