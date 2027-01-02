---
id: "01-reliable-unarchive"
specification_version: 1
title: "Make unarchive wait for cleanup and report the real result"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-UNARCHIVE-001
acceptance_criteria:
  - AC-TASKS-UNARCHIVE-001.1
  - AC-TASKS-UNARCHIVE-001.2
  - AC-TASKS-UNARCHIVE-001.3
  - AC-TASKS-UNARCHIVE-001.4
  - AC-TASKS-UNARCHIVE-001.5
  - AC-TASKS-UNARCHIVE-001.7
system_design:
  - ../../specs/tasks/system-design/task-unarchive.md
---

# Task 01: Make unarchive wait for cleanup and report the real result

## Summary

An ordinary unarchive waits for running archive cleanup, with a 20-second limit. The web endpoint then reports the state that the task really has.

## In scope

- The 20-second cleanup wait before restore, and the existing two-minute
  operation deadline that continues through task, membership, and group restore.
- `ErrTaskNotArchived`, `ErrArchiveCleanupStillRunning`, and the response table in the design.
- Response write deadlines on the web and external handlers.

## Out of scope

- Web client changes (order 03).
- Branch status values (order 02).
- Agent project wait duration.

## Acceptance

- A restore that starts during cleanup completes without a second request.
- On timeout no task changes, and cancelled cleanup is scheduled again.
- External status codes and fields do not change.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/task/service/handoff_cascade.go",
    "apps/backend/internal/task/service/handoff_service.go",
    "apps/backend/internal/task/service/handoff_cascade_test.go",
    "apps/backend/internal/task/service/handoff_unarchive_test.go",
    "apps/backend/internal/task/service/handoff_unarchive_wait_test.go",
    "apps/backend/internal/task/service/resource_cleanup_jobs_test.go",
    "apps/backend/internal/task/service/resource_cleanup_archive_reclaim_test.go",
    "apps/backend/internal/task/handlers/task_http_handlers.go",
    "apps/backend/internal/task/handlers/task_http_unarchive.go",
    "apps/backend/internal/task/handlers/errors.go",
    "apps/backend/internal/task/handlers/external_management_tasks.go",
    "apps/backend/internal/task/handlers/task_http_unarchive_workspace_test.go",
    "apps/backend/internal/task/handlers/external_management_resources_test.go"
  ],
  "scenarios": [
    {
      "id": "wait",
      "ac": ["AC-TASKS-UNARCHIVE-001.1"],
      "owner": "01-reliable-unarchive",
      "setup": "an archived ordinary task and a three-task cascade, with cleanup held by a test barrier",
      "action": "unarchive, then release the barrier",
      "expected": "each task stays archived until release, then becomes active",
      "check": "TestUnarchiveTaskTreeWaitsForRunningArchiveCleanup",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "timeout",
      "ac": ["AC-TASKS-UNARCHIVE-001.2"],
      "owner": "01-reliable-unarchive",
      "setup": "cleanup that does not stop, and a short injected limit",
      "action": "unarchive a cascade whose second member is blocked",
      "expected": "409 archive_cleanup_in_progress; all tasks archived; the first member has its cleanup job again",
      "check": "TestUnarchiveTaskTreeCleanupTimeoutRestoresJobs and TestHTTPUnarchiveCleanupStillRunning",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "restore-deadline",
      "ac": ["AC-TASKS-UNARCHIVE-001.1"],
      "owner": "01-reliable-unarchive",
      "setup": "manual root and cascade with a 10ms cleanup wait and a restore operation that takes 40ms",
      "action": "unarchive each task",
      "expected": "both restores finish after the cleanup wait expires because the operation deadline remains active",
      "check": "TestUnarchiveRestoreUsesOperationDeadlineAfterCleanupWait",
      "surfaces": []
    },
    {
      "id": "follow-up",
      "ac": ["AC-TASKS-UNARCHIVE-001.3", "AC-TASKS-UNARCHIVE-001.4"],
      "owner": "01-reliable-unarchive",
      "setup": "one failing step that leaves the root active, one membership failure that archives it again, a partial cascade that restores a child before the root fails, and an unreadable branch-history record",
      "action": "unarchive",
      "expected": "200 with follow_up_incomplete, then 503 unarchive_not_restored; unarchived_ids lists only active tasks, branch/workspace recovery runs for an active child, and an unreadable branch history sets follow_up_incomplete",
      "check": "TestHTTPUnarchiveReportsActualState, TestHTTPUnarchiveRecoversActiveDescendantsWhenRootStaysArchived, and TestHTTPUnarchiveMarksUnreadableBranchRecoveryIncomplete",
      "surfaces": []
    },
    {
      "id": "idempotent",
      "ac": ["AC-TASKS-UNARCHIVE-001.5"],
      "owner": "01-reliable-unarchive",
      "setup": "an active task",
      "action": "unarchive",
      "expected": "200 already_active, no event, no changed row, and no branch or workspace recovery call",
      "check": "TestHTTPUnarchiveAlreadyActive and the updated TestUnarchiveTaskTree_NotArchivedErrors",
      "surfaces": []
    },
    {
      "id": "readback-retry",
      "ac": ["AC-TASKS-UNARCHIVE-001.3", "AC-TASKS-UNARCHIVE-001.4"],
      "owner": "01-reliable-unarchive",
      "setup": "a committed restore whose first task read fails, and one whose reads all fail",
      "action": "unarchive",
      "expected": "after one failed read, the same request returns 200 and recovers branches and workspace files; when all three reads fail, 503 unarchive_not_restored and no recovery call",
      "check": "TestHTTPUnarchiveRetriesReadbackBeforeRecovery",
      "surfaces": []
    },
    {
      "id": "external",
      "ac": ["AC-TASKS-UNARCHIVE-001.7"],
      "owner": "01-reliable-unarchive",
      "setup": "the same timeout and follow-up failures through the external API",
      "action": "unarchive",
      "expected": "documented 503 responses and the current fields",
      "check": "TestExternalUnarchiveKeepsContract and check-external-openapi",
      "surfaces": []
    }
  ]
}
```

## Verification

- wait (AC-TASKS-UNARCHIVE-001.1): an archived ordinary task and a three-task cascade, with cleanup held by a test barrier; unarchive, then release the barrier; expect each task stays archived until release, then becomes active. Check: TestUnarchiveTaskTreeWaitsForRunningArchiveCleanup.
- timeout (AC-TASKS-UNARCHIVE-001.2): cleanup that does not stop, and a short injected limit; unarchive a cascade whose second member is blocked; expect 409 archive_cleanup_in_progress; all tasks archived; the first member has its cleanup job again. Check: TestUnarchiveTaskTreeCleanupTimeoutRestoresJobs and TestHTTPUnarchiveCleanupStillRunning.
- restore-deadline (AC-TASKS-UNARCHIVE-001.1): manual root and cascade with a 10ms cleanup wait and a restore operation that takes 40ms; unarchive each task; expect both restores finish after the cleanup wait expires because the operation deadline remains active. Check: TestUnarchiveRestoreUsesOperationDeadlineAfterCleanupWait.
- follow-up (AC-TASKS-UNARCHIVE-001.3, AC-TASKS-UNARCHIVE-001.4): one failing step that leaves the root active, one membership failure that archives it again, a partial cascade that restores a child before the root fails, and an unreadable branch-history record; unarchive; expect 200 with follow_up_incomplete, then 503 unarchive_not_restored; unarchived_ids lists only active tasks, branch/workspace recovery runs for an active child, and unreadable branch history sets follow_up_incomplete. Check: TestHTTPUnarchiveReportsActualState, TestHTTPUnarchiveRecoversActiveDescendantsWhenRootStaysArchived, and TestHTTPUnarchiveMarksUnreadableBranchRecoveryIncomplete.
- idempotent (AC-TASKS-UNARCHIVE-001.5): an active task; unarchive; expect 200 already_active, no event, no changed row, and no branch or workspace recovery call. Check: TestHTTPUnarchiveAlreadyActive and the updated TestUnarchiveTaskTree_NotArchivedErrors.
- readback-retry (AC-TASKS-UNARCHIVE-001.3, AC-TASKS-UNARCHIVE-001.4): a committed restore whose first task read fails, and one whose reads all fail; unarchive; expect recovery in the same request after one failed read, and 503 unarchive_not_restored without recovery when all three reads fail. Check: TestHTTPUnarchiveRetriesReadbackBeforeRecovery.
- external (AC-TASKS-UNARCHIVE-001.7): the same timeout and follow-up failures through the external API; unarchive; expect documented 503 responses and the current fields. Check: TestExternalUnarchiveKeepsContract and check-external-openapi.

```bash
for name in $(env | sed -n 's/^\(KANDEV_[A-Z0-9_]*\)=.*/\1/p'); do unset "$name"; done
go -C apps/backend test -c -trimpath -gcflags='-c=3 -N -l' -o /tmp/task-service.test ./internal/task/service
(cd apps/backend/internal/task/service && /tmp/task-service.test -test.run 'Unarchive|CleanupCancellation|ArchiveReclaim')
go -C apps/backend test -trimpath ./internal/task/handlers -run 'Unarchive|Archive' -count=1
make -C apps/backend check-external-openapi
```

## Files likely touched

- `apps/backend/internal/task/service/handoff_cascade.go`
- `apps/backend/internal/task/service/handoff_cascade_test.go`
- `apps/backend/internal/task/service/handoff_unarchive_test.go`
- `apps/backend/internal/task/service/handoff_unarchive_wait_test.go`
- `apps/backend/internal/task/service/resource_cleanup_jobs_test.go`
- `apps/backend/internal/task/service/resource_cleanup_archive_reclaim_test.go`
- `apps/backend/internal/task/handlers/task_http_unarchive.go`
- `apps/backend/internal/task/handlers/errors.go`
- `apps/backend/internal/task/handlers/external_management_tasks.go`
- `apps/backend/internal/task/handlers/task_http_unarchive_workspace_test.go`
- `apps/backend/internal/task/handlers/external_management_resources_test.go`

## Dependencies

None.

## Risks

- The cascade lock is held for up to 20 seconds. A second archive, unarchive, or delete of that task waits.
- The `internal/task/service` test build needs about 7 GB. Run nothing beside it.

## Parallelism

`sequential`

## Inputs

- Design: [task-unarchive.md](../../specs/tasks/system-design/task-unarchive.md).
- `handoff_cascade.go`: `unarchiveTaskTree`, `cancelCascadeArchiveCleanup`, `unarchiveManualRoot`, `cancelProjectArchiveResourceCleanup`, `preserveCascadeAfterMembershipFailure`.
- `handoff_cascade_test.go`: `TestUnarchiveAgentProjectTreeRetriesWhileArchiveCleanupRuns`, the pattern for the wait test.
- `resource_cleanup_jobs_test.go`: `TestUnarchiveRefusesClaimedArchiveCleanup` asserts the immediate refusal and must use the short limit.
- `task_http_handlers.go`: `httpArchiveTask`, the pattern for the write deadline.

## Resume

```json
{
  "progress": "All seven scenarios pass on the final implementation commit.",
  "files": "The unarchive wait, readback retry, recovery boundaries, response contracts, and regression tests are present in f289992222c89e1d19b6810579f401f656a86ed1.",
  "evidence": ".kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.backend-focused-verbose.log and .kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.external-openapi.XN00gyhD.log",
  "remaining": "Independent reviewer recheck and PR Delivery checks remain.",
  "next": "Keep this order done while Delivery completes reviewer recheck, CI, and thread resolution."
}
```

## Results

```json
[
  {
    "id": "wait",
    "attempt": 1,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "5a2c2b3504656dc9b6a64718b0634818bb493460ff8b4b200a89962968e934cb",
    "observed": "Ordinary unarchive and a three-task cascade stayed archived while cleanup held the barrier, then restored all tasks after release.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270101/order-01-service.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270101/order-01-service.log": "34eb2cd5b6775c0502f2ff28e55adc4eb7cb7a13c167a80d57d4bf8f96d99f34"
    },
    "verdict": "pass"
  },
  {
    "id": "timeout",
    "attempt": 1,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "5a2c2b3504656dc9b6a64718b0634818bb493460ff8b4b200a89962968e934cb",
    "observed": "A cleanup timeout left the cascade archived and requeued canceled cleanup; the web handler returned 409 archive_cleanup_in_progress.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270101/order-01-service.log",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270101/order-01-handlers.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270101/order-01-service.log": "34eb2cd5b6775c0502f2ff28e55adc4eb7cb7a13c167a80d57d4bf8f96d99f34",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270101/order-01-handlers.log": "3e2d6dd231dd2d6f1ba363ef5e29764cdefa3f0d353834eb27ff5c5a8937ae72"
    },
    "verdict": "pass"
  },
  {
    "id": "follow-up",
    "attempt": 1,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "5a2c2b3504656dc9b6a64718b0634818bb493460ff8b4b200a89962968e934cb",
    "observed": "Post-commit readback returned active tasks with follow_up_incomplete, and tasks restored to archived state returned 503 unarchive_not_restored.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270101/order-01-handlers.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270101/order-01-handlers.log": "3e2d6dd231dd2d6f1ba363ef5e29764cdefa3f0d353834eb27ff5c5a8937ae72"
    },
    "verdict": "pass"
  },
  {
    "id": "idempotent",
    "attempt": 1,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "5a2c2b3504656dc9b6a64718b0634818bb493460ff8b4b200a89962968e934cb",
    "observed": "An already-active task returned 200 already_active without a changed row or event.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270101/order-01-service.log",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270101/order-01-handlers.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270101/order-01-service.log": "34eb2cd5b6775c0502f2ff28e55adc4eb7cb7a13c167a80d57d4bf8f96d99f34",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270101/order-01-handlers.log": "3e2d6dd231dd2d6f1ba363ef5e29764cdefa3f0d353834eb27ff5c5a8937ae72"
    },
    "verdict": "pass"
  },
  {
    "id": "external",
    "attempt": 1,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "5a2c2b3504656dc9b6a64718b0634818bb493460ff8b4b200a89962968e934cb",
    "observed": "External unarchive retained its documented 503 response shape and the OpenAPI contract check passed.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270101/order-01-handlers.log",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270101/order-01-openapi.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270101/order-01-handlers.log": "3e2d6dd231dd2d6f1ba363ef5e29764cdefa3f0d353834eb27ff5c5a8937ae72",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270101/order-01-openapi.log": "2d21a8996ebaf0552df1c6ea21f4b379b826862f68ca3b521f10bf185828bca2"
    },
    "verdict": "pass"
  },
  {
    "id": "wait",
    "attempt": 2,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "0db3af63c8ba63e4d9901258484eda8f158cdf5a1bf0eab0ca47c84c6820f48c",
    "observed": "Ordinary unarchive and a three-task cascade stayed archived while cleanup held the barrier, then restored all tasks after release.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270101/order-01-service-resumed.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270101/order-01-service-resumed.log": "4a03e897a8c32ba119ffef0ccd20def6e2608f866d988f5c476ed31fbff4292d"
    },
    "verdict": "pass",
    "resolution": "Refreshed the stale receipt by rerunning the exact verification against the current work order and shared plan inputs."
  },
  {
    "id": "timeout",
    "attempt": 2,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "0db3af63c8ba63e4d9901258484eda8f158cdf5a1bf0eab0ca47c84c6820f48c",
    "observed": "A cleanup timeout left the cascade archived and requeued canceled cleanup; the web handler returned 409 archive_cleanup_in_progress.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270101/order-01-service-resumed.log",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270101/order-01-handlers-resumed.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270101/order-01-service-resumed.log": "4a03e897a8c32ba119ffef0ccd20def6e2608f866d988f5c476ed31fbff4292d",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270101/order-01-handlers-resumed.log": "23dab9f4f9b4f0ea37dbebcb0f9128e48245c9d9ec6c62823c70bcf894b63a93"
    },
    "verdict": "pass",
    "resolution": "Refreshed the stale receipt by rerunning the exact verification against the current work order and shared plan inputs."
  },
  {
    "id": "follow-up",
    "attempt": 2,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "0db3af63c8ba63e4d9901258484eda8f158cdf5a1bf0eab0ca47c84c6820f48c",
    "observed": "Post-commit readback returned active tasks with follow_up_incomplete, and tasks restored to archived state returned 503 unarchive_not_restored.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270101/order-01-handlers-resumed.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270101/order-01-handlers-resumed.log": "23dab9f4f9b4f0ea37dbebcb0f9128e48245c9d9ec6c62823c70bcf894b63a93"
    },
    "verdict": "pass",
    "resolution": "Refreshed the stale receipt by rerunning the exact verification against the current work order and shared plan inputs."
  },
  {
    "id": "idempotent",
    "attempt": 2,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "0db3af63c8ba63e4d9901258484eda8f158cdf5a1bf0eab0ca47c84c6820f48c",
    "observed": "An already-active task returned 200 already_active without a changed row or event.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270101/order-01-service-resumed.log",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270101/order-01-handlers-resumed.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270101/order-01-service-resumed.log": "4a03e897a8c32ba119ffef0ccd20def6e2608f866d988f5c476ed31fbff4292d",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270101/order-01-handlers-resumed.log": "23dab9f4f9b4f0ea37dbebcb0f9128e48245c9d9ec6c62823c70bcf894b63a93"
    },
    "verdict": "pass",
    "resolution": "Refreshed the stale receipt by rerunning the exact verification against the current work order and shared plan inputs."
  },
  {
    "id": "external",
    "attempt": 2,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "0db3af63c8ba63e4d9901258484eda8f158cdf5a1bf0eab0ca47c84c6820f48c",
    "observed": "External unarchive retained its documented 503 response shape and the OpenAPI contract check passed.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270101/order-01-handlers-resumed.log",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270101/order-01-openapi-resumed.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270101/order-01-handlers-resumed.log": "23dab9f4f9b4f0ea37dbebcb0f9128e48245c9d9ec6c62823c70bcf894b63a93",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270101/order-01-openapi-resumed.log": "2d21a8996ebaf0552df1c6ea21f4b379b826862f68ca3b521f10bf185828bca2"
    },
    "verdict": "pass",
    "resolution": "Refreshed the stale receipt by rerunning the exact verification against the current work order and shared plan inputs."
  },
  {
    "id": "wait",
    "command": "service-focused unarchive and cleanup tests",
    "observed": "The ordinary task and three-task cascade stayed archived while cleanup held the barrier, then became active after the barrier released.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/service-focused-green.log"
    ],
    "attempt": 3,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "707dba582dc4fce99343bbb90e6cd7a6105a1e496d0f3ab176674f7e3a0185a8",
    "verdict": "pass",
    "resolution": "Reran this scenario against the current work order and shared design inputs after the recovery contract updates.",
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/service-focused-green.log": "e32776c8ba703d56ebca964913ad7f2a541787b83228eae264ae586a59ce8e4e"
    }
  },
  {
    "id": "timeout",
    "command": "service and handler focused unarchive tests",
    "observed": "A cleanup timeout left the cascade archived, requeued canceled cleanup, and returned 409 archive_cleanup_in_progress.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/service-focused-green.log",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/handlers-focused-green.log"
    ],
    "attempt": 3,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "707dba582dc4fce99343bbb90e6cd7a6105a1e496d0f3ab176674f7e3a0185a8",
    "verdict": "pass",
    "resolution": "Reran this scenario against the current work order and shared design inputs after the recovery contract updates.",
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/handlers-focused-green.log": "3cc656874c2a872e08bff85c56d46758a1b522ddbbfe17080e1cfc704f3f29e5",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/service-focused-green.log": "e32776c8ba703d56ebca964913ad7f2a541787b83228eae264ae586a59ce8e4e"
    }
  },
  {
    "id": "follow-up",
    "command": "handler focused archive and unarchive tests",
    "observed": "Readback returned active IDs with follow_up_incomplete; a failed membership restore returned 503 unarchive_not_restored.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/handlers-focused-green.log"
    ],
    "attempt": 3,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "707dba582dc4fce99343bbb90e6cd7a6105a1e496d0f3ab176674f7e3a0185a8",
    "verdict": "pass",
    "resolution": "Reran this scenario against the current work order and shared design inputs after the recovery contract updates.",
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/handlers-focused-green.log": "3cc656874c2a872e08bff85c56d46758a1b522ddbbfe17080e1cfc704f3f29e5"
    }
  },
  {
    "id": "idempotent",
    "command": "service and handler focused unarchive tests",
    "observed": "An active task returned 200 already_active without a changed row or an unarchive event.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/service-focused-green.log",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/handlers-focused-green.log"
    ],
    "attempt": 3,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "707dba582dc4fce99343bbb90e6cd7a6105a1e496d0f3ab176674f7e3a0185a8",
    "verdict": "pass",
    "resolution": "Reran this scenario against the current work order and shared design inputs after the recovery contract updates.",
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/handlers-focused-green.log": "3cc656874c2a872e08bff85c56d46758a1b522ddbbfe17080e1cfc704f3f29e5",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/service-focused-green.log": "e32776c8ba703d56ebca964913ad7f2a541787b83228eae264ae586a59ce8e4e"
    }
  },
  {
    "id": "external",
    "command": "handler focused tests and make -C apps/backend check-external-openapi",
    "observed": "External unarchive retained its documented 503 response fields, and the OpenAPI contract check passed.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/handlers-focused-green.log",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/openapi-focused-green.log"
    ],
    "attempt": 3,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "707dba582dc4fce99343bbb90e6cd7a6105a1e496d0f3ab176674f7e3a0185a8",
    "verdict": "pass",
    "resolution": "Reran this scenario against the current work order and shared design inputs after the recovery contract updates.",
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/handlers-focused-green.log": "3cc656874c2a872e08bff85c56d46758a1b522ddbbfe17080e1cfc704f3f29e5",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/openapi-focused-green.log": "2d21a8996ebaf0552df1c6ea21f4b379b826862f68ca3b521f10bf185828bca2"
    }
  },
  {
    "id": "wait",
    "command": "service-focused unarchive and cleanup tests",
    "observed": "The ordinary task and three-task cascade stayed archived while cleanup held the barrier, then became active after the barrier released.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/service-final.log"
    ],
    "attempt": 4,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "5d1fba0f89c7c3086185dde6b0a783ee19a39ece2533a177f28b12082394c126",
    "verdict": "pass",
    "resolution": "Reran the affected checks after the plan formatter canonicalized the scenario blocks; implementation files were unchanged.",
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/service-final.log": "b848a4be999069984bb1c5f14b4cffba443445011478c549f764d663fe4c3b74"
    }
  },
  {
    "id": "timeout",
    "command": "service and handler focused unarchive tests",
    "observed": "A cleanup timeout left the cascade archived, requeued canceled cleanup, and returned 409 archive_cleanup_in_progress.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/service-final.log",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/handlers-final.log"
    ],
    "attempt": 4,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "5d1fba0f89c7c3086185dde6b0a783ee19a39ece2533a177f28b12082394c126",
    "verdict": "pass",
    "resolution": "Reran the affected checks after the plan formatter canonicalized the scenario blocks; implementation files were unchanged.",
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/handlers-final.log": "e34200241f405f7cef9fb3a8f1b2e07c1d17d8c9f733e454767cb9b5eba6bb1c",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/service-final.log": "b848a4be999069984bb1c5f14b4cffba443445011478c549f764d663fe4c3b74"
    }
  },
  {
    "id": "follow-up",
    "command": "handler focused archive and unarchive tests",
    "observed": "Readback returned active IDs with follow_up_incomplete; a failed membership restore returned 503 unarchive_not_restored.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/handlers-final.log"
    ],
    "attempt": 4,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "5d1fba0f89c7c3086185dde6b0a783ee19a39ece2533a177f28b12082394c126",
    "verdict": "pass",
    "resolution": "Reran the affected checks after the plan formatter canonicalized the scenario blocks; implementation files were unchanged.",
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/handlers-final.log": "e34200241f405f7cef9fb3a8f1b2e07c1d17d8c9f733e454767cb9b5eba6bb1c"
    }
  },
  {
    "id": "idempotent",
    "command": "service and handler focused unarchive tests",
    "observed": "An active task returned 200 already_active without a changed row or an unarchive event.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/service-final.log",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/handlers-final.log"
    ],
    "attempt": 4,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "5d1fba0f89c7c3086185dde6b0a783ee19a39ece2533a177f28b12082394c126",
    "verdict": "pass",
    "resolution": "Reran the affected checks after the plan formatter canonicalized the scenario blocks; implementation files were unchanged.",
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/handlers-final.log": "e34200241f405f7cef9fb3a8f1b2e07c1d17d8c9f733e454767cb9b5eba6bb1c",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/service-final.log": "b848a4be999069984bb1c5f14b4cffba443445011478c549f764d663fe4c3b74"
    }
  },
  {
    "id": "external",
    "command": "handler focused tests and make -C apps/backend check-external-openapi",
    "observed": "External unarchive retained its documented 503 response fields, and the OpenAPI contract check passed.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/handlers-final.log",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/openapi-final.log"
    ],
    "attempt": 4,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "5d1fba0f89c7c3086185dde6b0a783ee19a39ece2533a177f28b12082394c126",
    "verdict": "pass",
    "resolution": "Reran the affected checks after the plan formatter canonicalized the scenario blocks; implementation files were unchanged.",
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/handlers-final.log": "e34200241f405f7cef9fb3a8f1b2e07c1d17d8c9f733e454767cb9b5eba6bb1c",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/openapi-final.log": "2d21a8996ebaf0552df1c6ea21f4b379b826862f68ca3b521f10bf185828bca2"
    }
  },
  {
    "id": "wait",
    "attempt": 5,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "196fb40966f4e31b2a043a1ec02cad7d561d8fac0db187c9cfe1528a07ab193c",
    "command": "Focused scenario checks listed in this work order; see hashed evidence logs.",
    "observed": "The ordinary task and full cascade remained archived while cleanup held the barrier, then restored after release.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/order-recheck-service.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/order-recheck-service.log": "96ac87ce118fb0555a6af644f6721e7c473166e3dbdec4c176069d377be77132"
    },
    "verdict": "pass",
    "resolution": "Re-ran this scenario against the current linked design and work-order contract; all assertions passed."
  },
  {
    "id": "timeout",
    "attempt": 5,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "196fb40966f4e31b2a043a1ec02cad7d561d8fac0db187c9cfe1528a07ab193c",
    "command": "Focused scenario checks listed in this work order; see hashed evidence logs.",
    "observed": "The timeout left the cascade archived, requeued canceled cleanup, and returned 409 archive_cleanup_in_progress.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/order-recheck-service.log",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/order-recheck-handlers.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/order-recheck-handlers.log": "44bafb0f39094fd269a452bfa0cf1447727e70111692b77b883c8f38e89d50a3",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/order-recheck-service.log": "96ac87ce118fb0555a6af644f6721e7c473166e3dbdec4c176069d377be77132"
    },
    "verdict": "pass",
    "resolution": "Re-ran this scenario against the current linked design and work-order contract; all assertions passed."
  },
  {
    "id": "follow-up",
    "attempt": 5,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "196fb40966f4e31b2a043a1ec02cad7d561d8fac0db187c9cfe1528a07ab193c",
    "command": "Focused scenario checks listed in this work order; see hashed evidence logs.",
    "observed": "The response reflected the actual partial state: follow_up_incomplete for an active root and unarchive_not_restored when membership failed.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/order-recheck-service.log",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/order-recheck-handlers.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/order-recheck-handlers.log": "44bafb0f39094fd269a452bfa0cf1447727e70111692b77b883c8f38e89d50a3",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/order-recheck-service.log": "96ac87ce118fb0555a6af644f6721e7c473166e3dbdec4c176069d377be77132"
    },
    "verdict": "pass",
    "resolution": "Re-ran this scenario against the current linked design and work-order contract; all assertions passed."
  },
  {
    "id": "idempotent",
    "attempt": 5,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "196fb40966f4e31b2a043a1ec02cad7d561d8fac0db187c9cfe1528a07ab193c",
    "command": "Focused scenario checks listed in this work order; see hashed evidence logs.",
    "observed": "Already-active unarchive returned already_active without changing the row or emitting an event.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/order-recheck-service.log",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/order-recheck-handlers.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/order-recheck-handlers.log": "44bafb0f39094fd269a452bfa0cf1447727e70111692b77b883c8f38e89d50a3",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/order-recheck-service.log": "96ac87ce118fb0555a6af644f6721e7c473166e3dbdec4c176069d377be77132"
    },
    "verdict": "pass",
    "resolution": "Re-ran this scenario against the current linked design and work-order contract; all assertions passed."
  },
  {
    "id": "external",
    "attempt": 5,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "196fb40966f4e31b2a043a1ec02cad7d561d8fac0db187c9cfe1528a07ab193c",
    "command": "Focused scenario checks listed in this work order; see hashed evidence logs.",
    "observed": "The external API retained its documented timeout and follow-up status codes and fields; the OpenAPI check passed.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/order-recheck-handlers.log",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/order-recheck-openapi.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/order-recheck-handlers.log": "44bafb0f39094fd269a452bfa0cf1447727e70111692b77b883c8f38e89d50a3",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/order-recheck-openapi.log": "2d21a8996ebaf0552df1c6ea21f4b379b826862f68ca3b521f10bf185828bca2"
    },
    "verdict": "pass",
    "resolution": "Re-ran this scenario against the current linked design and work-order contract; all assertions passed."
  },
  {
    "id": "wait",
    "attempt": 6,
    "revision": "aeecae09a57cd25bd480675cc39ab4471882507a",
    "digest": "baac0ed9a998974e49d8247ea0553d80f33c9c521e7a91d75b11c81f5eeb579a",
    "command": "go -C apps/backend test -trimpath ./internal/task/service -run 'Unarchive|Cleanup' -count=1; go -C apps/backend test -trimpath ./internal/task/handlers -run 'HTTPUnarchive|ExternalUnarchive' -count=1",
    "observed": "Ordinary and cascade unarchive waited through the cleanup barrier; tasks stayed archived until cleanup released and then restored.",
    "evidence": [
      "apps/backend/internal/task/service/handoff_unarchive_wait_test.go"
    ],
    "sha256": {
      "apps/backend/internal/task/service/handoff_unarchive_wait_test.go": "d76769c255a1d57aa81cdda69f111b3760715370838e8d7e0c58865c0ae07ebe"
    },
    "verdict": "pass",
    "resolution": "Rebound the passing receipt to committed head aeecae09a57cd25bd480675cc39ab4471882507a with repository-accessible test evidence."
  },
  {
    "id": "timeout",
    "attempt": 6,
    "revision": "aeecae09a57cd25bd480675cc39ab4471882507a",
    "digest": "baac0ed9a998974e49d8247ea0553d80f33c9c521e7a91d75b11c81f5eeb579a",
    "command": "go -C apps/backend test -trimpath ./internal/task/service -run 'Unarchive|Cleanup' -count=1; go -C apps/backend test -trimpath ./internal/task/handlers -run 'HTTPUnarchive|ExternalUnarchive' -count=1",
    "observed": "The shared cleanup wait returned archive_cleanup_in_progress without restoring any task and requeued canceled cleanup.",
    "evidence": [
      "apps/backend/internal/task/service/handoff_unarchive_wait_test.go",
      "apps/backend/internal/task/handlers/task_http_unarchive_workspace_test.go"
    ],
    "sha256": {
      "apps/backend/internal/task/service/handoff_unarchive_wait_test.go": "d76769c255a1d57aa81cdda69f111b3760715370838e8d7e0c58865c0ae07ebe",
      "apps/backend/internal/task/handlers/task_http_unarchive_workspace_test.go": "1ddc537bdb73c511169f66fb6792e6eb717dffcd99961d3d2ec9e30ab96b3cc4"
    },
    "verdict": "pass",
    "resolution": "Rebound the passing receipt to committed head aeecae09a57cd25bd480675cc39ab4471882507a with repository-accessible test evidence."
  },
  {
    "id": "restore-deadline",
    "attempt": 1,
    "revision": "aeecae09a57cd25bd480675cc39ab4471882507a",
    "digest": "baac0ed9a998974e49d8247ea0553d80f33c9c521e7a91d75b11c81f5eeb579a",
    "command": "go -C apps/backend test -trimpath ./internal/task/service -run 'Unarchive|Cleanup' -count=1; go -C apps/backend test -trimpath ./internal/task/handlers -run 'HTTPUnarchive|ExternalUnarchive' -count=1",
    "observed": "The 20-second cleanup wait budget did not cancel manual-root or cascade restoration; both completed within the operation deadline.",
    "evidence": [
      "apps/backend/internal/task/service/handoff_unarchive_wait_test.go"
    ],
    "sha256": {
      "apps/backend/internal/task/service/handoff_unarchive_wait_test.go": "d76769c255a1d57aa81cdda69f111b3760715370838e8d7e0c58865c0ae07ebe"
    },
    "verdict": "pass"
  },
  {
    "id": "follow-up",
    "attempt": 6,
    "revision": "aeecae09a57cd25bd480675cc39ab4471882507a",
    "digest": "baac0ed9a998974e49d8247ea0553d80f33c9c521e7a91d75b11c81f5eeb579a",
    "command": "go -C apps/backend test -trimpath ./internal/task/service -run 'Unarchive|Cleanup' -count=1; go -C apps/backend test -trimpath ./internal/task/handlers -run 'HTTPUnarchive|ExternalUnarchive' -count=1",
    "observed": "Partial cascade recovery processed confirmed-active descendants; branch-history read failure returned follow_up_incomplete and did not block workspace recovery.",
    "evidence": [
      "apps/backend/internal/task/handlers/task_http_unarchive_workspace_test.go",
      "apps/backend/internal/task/service/service_branch_recovery_test.go"
    ],
    "sha256": {
      "apps/backend/internal/task/handlers/task_http_unarchive_workspace_test.go": "1ddc537bdb73c511169f66fb6792e6eb717dffcd99961d3d2ec9e30ab96b3cc4",
      "apps/backend/internal/task/service/service_branch_recovery_test.go": "a9723ff8cc246e3eb027f657bb909cd69d7d5e064b0263de22dba5d79963eac8"
    },
    "verdict": "pass",
    "resolution": "Rebound the passing receipt to committed head aeecae09a57cd25bd480675cc39ab4471882507a with repository-accessible test evidence."
  },
  {
    "id": "idempotent",
    "attempt": 6,
    "revision": "aeecae09a57cd25bd480675cc39ab4471882507a",
    "digest": "baac0ed9a998974e49d8247ea0553d80f33c9c521e7a91d75b11c81f5eeb579a",
    "command": "go -C apps/backend test -trimpath ./internal/task/service -run 'Unarchive|Cleanup' -count=1; go -C apps/backend test -trimpath ./internal/task/handlers -run 'HTTPUnarchive|ExternalUnarchive' -count=1",
    "observed": "Retries after readback failure recovered the active task, and an ordinary already-active request returned an empty restored-ID list.",
    "evidence": [
      "apps/backend/internal/task/handlers/task_http_unarchive_workspace_test.go"
    ],
    "sha256": {
      "apps/backend/internal/task/handlers/task_http_unarchive_workspace_test.go": "1ddc537bdb73c511169f66fb6792e6eb717dffcd99961d3d2ec9e30ab96b3cc4"
    },
    "verdict": "pass",
    "resolution": "Rebound the passing receipt to committed head aeecae09a57cd25bd480675cc39ab4471882507a with repository-accessible test evidence."
  },
  {
    "id": "external",
    "attempt": 6,
    "revision": "aeecae09a57cd25bd480675cc39ab4471882507a",
    "digest": "baac0ed9a998974e49d8247ea0553d80f33c9c521e7a91d75b11c81f5eeb579a",
    "command": "go -C apps/backend test -trimpath ./internal/task/service -run 'Unarchive|Cleanup' -count=1; go -C apps/backend test -trimpath ./internal/task/handlers -run 'HTTPUnarchive|ExternalUnarchive' -count=1",
    "observed": "External unarchive retained its response fields and status contract; its write deadline covers the continuation recovery window.",
    "evidence": [
      "apps/backend/internal/task/handlers/external_management_resources_test.go"
    ],
    "sha256": {
      "apps/backend/internal/task/handlers/external_management_resources_test.go": "e9160edf38445c7d5f92010325b4e73f317d890141c80f1e321c193b8b713681"
    },
    "verdict": "pass",
    "resolution": "Rebound the passing receipt to committed head aeecae09a57cd25bd480675cc39ab4471882507a with repository-accessible test evidence."
  },
  {
    "id": "wait",
    "attempt": 7,
    "revision": "aeecae09a57cd25bd480675cc39ab4471882507a",
    "digest": "848d6316f3cc3ac6993a52513782cc710fde06498ed44c9cde630780ddaeb5aa",
    "command": "go -C apps/backend test -trimpath ./internal/task/service -run 'Unarchive|Cleanup' -count=1; go -C apps/backend test -trimpath ./internal/task/handlers -run 'HTTPUnarchive|ExternalUnarchive' -count=1",
    "observed": "Ordinary and cascade unarchive waited through the cleanup barrier; tasks stayed archived until cleanup released and then restored.",
    "evidence": [
      "apps/backend/internal/task/service/handoff_unarchive_wait_test.go"
    ],
    "sha256": {
      "apps/backend/internal/task/service/handoff_unarchive_wait_test.go": "d76769c255a1d57aa81cdda69f111b3760715370838e8d7e0c58865c0ae07ebe"
    },
    "verdict": "pass",
    "resolution": "Refreshed the passing receipt for the declared inputs at committed code head aeecae09a57cd25bd480675cc39ab4471882507a; the implementation and scenarios are unchanged, and the affected focused checks passed."
  },
  {
    "id": "timeout",
    "attempt": 7,
    "revision": "aeecae09a57cd25bd480675cc39ab4471882507a",
    "digest": "848d6316f3cc3ac6993a52513782cc710fde06498ed44c9cde630780ddaeb5aa",
    "command": "go -C apps/backend test -trimpath ./internal/task/service -run 'Unarchive|Cleanup' -count=1; go -C apps/backend test -trimpath ./internal/task/handlers -run 'HTTPUnarchive|ExternalUnarchive' -count=1",
    "observed": "The shared cleanup wait returned archive_cleanup_in_progress without restoring any task and requeued canceled cleanup.",
    "evidence": [
      "apps/backend/internal/task/service/handoff_unarchive_wait_test.go",
      "apps/backend/internal/task/handlers/task_http_unarchive_workspace_test.go"
    ],
    "sha256": {
      "apps/backend/internal/task/service/handoff_unarchive_wait_test.go": "d76769c255a1d57aa81cdda69f111b3760715370838e8d7e0c58865c0ae07ebe",
      "apps/backend/internal/task/handlers/task_http_unarchive_workspace_test.go": "1ddc537bdb73c511169f66fb6792e6eb717dffcd99961d3d2ec9e30ab96b3cc4"
    },
    "verdict": "pass",
    "resolution": "Refreshed the passing receipt for the declared inputs at committed code head aeecae09a57cd25bd480675cc39ab4471882507a; the implementation and scenarios are unchanged, and the affected focused checks passed."
  },
  {
    "id": "follow-up",
    "attempt": 7,
    "revision": "aeecae09a57cd25bd480675cc39ab4471882507a",
    "digest": "848d6316f3cc3ac6993a52513782cc710fde06498ed44c9cde630780ddaeb5aa",
    "command": "go -C apps/backend test -trimpath ./internal/task/service -run 'Unarchive|Cleanup' -count=1; go -C apps/backend test -trimpath ./internal/task/handlers -run 'HTTPUnarchive|ExternalUnarchive' -count=1",
    "observed": "Partial cascade recovery processed confirmed-active descendants; branch-history read failure returned follow_up_incomplete and did not block workspace recovery.",
    "evidence": [
      "apps/backend/internal/task/handlers/task_http_unarchive_workspace_test.go",
      "apps/backend/internal/task/service/service_branch_recovery_test.go"
    ],
    "sha256": {
      "apps/backend/internal/task/handlers/task_http_unarchive_workspace_test.go": "1ddc537bdb73c511169f66fb6792e6eb717dffcd99961d3d2ec9e30ab96b3cc4",
      "apps/backend/internal/task/service/service_branch_recovery_test.go": "a9723ff8cc246e3eb027f657bb909cd69d7d5e064b0263de22dba5d79963eac8"
    },
    "verdict": "pass",
    "resolution": "Refreshed the passing receipt for the declared inputs at committed code head aeecae09a57cd25bd480675cc39ab4471882507a; the implementation and scenarios are unchanged, and the affected focused checks passed."
  },
  {
    "id": "idempotent",
    "attempt": 7,
    "revision": "aeecae09a57cd25bd480675cc39ab4471882507a",
    "digest": "848d6316f3cc3ac6993a52513782cc710fde06498ed44c9cde630780ddaeb5aa",
    "command": "go -C apps/backend test -trimpath ./internal/task/service -run 'Unarchive|Cleanup' -count=1; go -C apps/backend test -trimpath ./internal/task/handlers -run 'HTTPUnarchive|ExternalUnarchive' -count=1",
    "observed": "Retries after readback failure recovered the active task, and an ordinary already-active request returned an empty restored-ID list.",
    "evidence": [
      "apps/backend/internal/task/handlers/task_http_unarchive_workspace_test.go"
    ],
    "sha256": {
      "apps/backend/internal/task/handlers/task_http_unarchive_workspace_test.go": "1ddc537bdb73c511169f66fb6792e6eb717dffcd99961d3d2ec9e30ab96b3cc4"
    },
    "verdict": "pass",
    "resolution": "Refreshed the passing receipt for the declared inputs at committed code head aeecae09a57cd25bd480675cc39ab4471882507a; the implementation and scenarios are unchanged, and the affected focused checks passed."
  },
  {
    "id": "external",
    "attempt": 7,
    "revision": "aeecae09a57cd25bd480675cc39ab4471882507a",
    "digest": "848d6316f3cc3ac6993a52513782cc710fde06498ed44c9cde630780ddaeb5aa",
    "command": "go -C apps/backend test -trimpath ./internal/task/service -run 'Unarchive|Cleanup' -count=1; go -C apps/backend test -trimpath ./internal/task/handlers -run 'HTTPUnarchive|ExternalUnarchive' -count=1",
    "observed": "External unarchive retained its response fields and status contract; its write deadline covers the continuation recovery window.",
    "evidence": [
      "apps/backend/internal/task/handlers/external_management_resources_test.go"
    ],
    "sha256": {
      "apps/backend/internal/task/handlers/external_management_resources_test.go": "e9160edf38445c7d5f92010325b4e73f317d890141c80f1e321c193b8b713681"
    },
    "verdict": "pass",
    "resolution": "Refreshed the passing receipt for the declared inputs at committed code head aeecae09a57cd25bd480675cc39ab4471882507a; the implementation and scenarios are unchanged, and the affected focused checks passed."
  },
  {
    "id": "restore-deadline",
    "attempt": 2,
    "revision": "aeecae09a57cd25bd480675cc39ab4471882507a",
    "digest": "848d6316f3cc3ac6993a52513782cc710fde06498ed44c9cde630780ddaeb5aa",
    "command": "go -C apps/backend test -trimpath ./internal/task/service -run 'Unarchive|Cleanup' -count=1; go -C apps/backend test -trimpath ./internal/task/handlers -run 'HTTPUnarchive|ExternalUnarchive' -count=1",
    "observed": "The 20-second cleanup wait budget did not cancel manual-root or cascade restoration; both completed within the operation deadline.",
    "evidence": [
      "apps/backend/internal/task/service/handoff_unarchive_wait_test.go"
    ],
    "sha256": {
      "apps/backend/internal/task/service/handoff_unarchive_wait_test.go": "d76769c255a1d57aa81cdda69f111b3760715370838e8d7e0c58865c0ae07ebe"
    },
    "verdict": "pass",
    "resolution": "Refreshed the passing receipt for the declared inputs at committed code head aeecae09a57cd25bd480675cc39ab4471882507a; the implementation and scenarios are unchanged, and the affected focused checks passed."
  },
  {
    "id": "wait",
    "attempt": 8,
    "revision": "f289992222c89e1d19b6810579f401f656a86ed1",
    "digest": "73bcb45a2a7f280e04e3164471fc504eb1eefe1ede15caa4addb9807026dea76",
    "command": "go -C apps/backend test -trimpath -tags fts5 -p=1 -count=1 -v -timeout=3m ./internal/task/handlers ./internal/task/service ./internal/orchestrator ./internal/worktree -run '<targeted unarchive and branch-recovery test regex>'",
    "observed": "Cleanup wait held ordinary and cascade restores until cleanup finished.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.backend-focused-verbose.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.backend-focused-verbose.log": "5b804f6915c0a2729f2ffc6dad15d1f791d6bec7d8e329f41225db39997acdeb"
    },
    "verdict": "pass",
    "resolution": "Rechecked the final implementation after correcting the recovery boundary and branch-history eligibility; this supersedes the earlier candidate receipt."
  },
  {
    "id": "timeout",
    "attempt": 8,
    "revision": "f289992222c89e1d19b6810579f401f656a86ed1",
    "digest": "73bcb45a2a7f280e04e3164471fc504eb1eefe1ede15caa4addb9807026dea76",
    "command": "go -C apps/backend test -trimpath -tags fts5 -p=1 -count=1 -v -timeout=3m ./internal/task/handlers ./internal/task/service ./internal/orchestrator ./internal/worktree -run '<targeted unarchive and branch-recovery test regex>'",
    "observed": "A stuck cleanup returned 409, kept the cascade archived, and requeued cleanup; active tasks received no recovery writes.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.backend-focused-verbose.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.backend-focused-verbose.log": "5b804f6915c0a2729f2ffc6dad15d1f791d6bec7d8e329f41225db39997acdeb"
    },
    "verdict": "pass",
    "resolution": "Rechecked the final implementation after correcting the recovery boundary and branch-history eligibility; this supersedes the earlier candidate receipt."
  },
  {
    "id": "restore-deadline",
    "attempt": 3,
    "revision": "f289992222c89e1d19b6810579f401f656a86ed1",
    "digest": "73bcb45a2a7f280e04e3164471fc504eb1eefe1ede15caa4addb9807026dea76",
    "command": "go -C apps/backend test -trimpath -tags fts5 -p=1 -count=1 -v -timeout=3m ./internal/task/handlers ./internal/task/service ./internal/orchestrator ./internal/worktree -run '<targeted unarchive and branch-recovery test regex>'",
    "observed": "A manual root and cascade completed restore under the operation deadline after the shorter cleanup wait.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.backend-focused-verbose.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.backend-focused-verbose.log": "5b804f6915c0a2729f2ffc6dad15d1f791d6bec7d8e329f41225db39997acdeb"
    },
    "verdict": "pass",
    "resolution": "Rechecked the final implementation after correcting the recovery boundary and branch-history eligibility; this supersedes the earlier candidate receipt."
  },
  {
    "id": "follow-up",
    "attempt": 8,
    "revision": "f289992222c89e1d19b6810579f401f656a86ed1",
    "digest": "73bcb45a2a7f280e04e3164471fc504eb1eefe1ede15caa4addb9807026dea76",
    "command": "go -C apps/backend test -trimpath -tags fts5 -p=1 -count=1 -v -timeout=3m ./internal/task/handlers ./internal/task/service ./internal/orchestrator ./internal/worktree -run '<targeted unarchive and branch-recovery test regex>'",
    "observed": "Confirmed active tasks received branch and workspace follow-up recovery; an archived result returned 503 without claiming success.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.backend-focused-verbose.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.backend-focused-verbose.log": "5b804f6915c0a2729f2ffc6dad15d1f791d6bec7d8e329f41225db39997acdeb"
    },
    "verdict": "pass",
    "resolution": "Rechecked the final implementation after correcting the recovery boundary and branch-history eligibility; this supersedes the earlier candidate receipt."
  },
  {
    "id": "idempotent",
    "attempt": 8,
    "revision": "f289992222c89e1d19b6810579f401f656a86ed1",
    "digest": "73bcb45a2a7f280e04e3164471fc504eb1eefe1ede15caa4addb9807026dea76",
    "command": "go -C apps/backend test -trimpath -tags fts5 -p=1 -count=1 -v -timeout=3m ./internal/task/handlers ./internal/task/service ./internal/orchestrator ./internal/worktree -run '<targeted unarchive and branch-recovery test regex>'",
    "observed": "An already-active task returned already_active with no branch/workspace recovery call or checkout_branch write.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.backend-focused-verbose.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.backend-focused-verbose.log": "5b804f6915c0a2729f2ffc6dad15d1f791d6bec7d8e329f41225db39997acdeb"
    },
    "verdict": "pass",
    "resolution": "Rechecked the final implementation after correcting the recovery boundary and branch-history eligibility; this supersedes the earlier candidate receipt."
  },
  {
    "id": "readback-retry",
    "attempt": 1,
    "revision": "f289992222c89e1d19b6810579f401f656a86ed1",
    "digest": "73bcb45a2a7f280e04e3164471fc504eb1eefe1ede15caa4addb9807026dea76",
    "command": "go -C apps/backend test -trimpath -tags fts5 -p=1 -count=1 -v -timeout=3m ./internal/task/handlers ./internal/task/service ./internal/orchestrator ./internal/worktree -run '<targeted unarchive and branch-recovery test regex>'",
    "observed": "A transient first read failure recovered in the same request; three failed reads returned 503 with no recovery.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.backend-focused-verbose.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.backend-focused-verbose.log": "5b804f6915c0a2729f2ffc6dad15d1f791d6bec7d8e329f41225db39997acdeb"
    },
    "verdict": "pass"
  },
  {
    "id": "external",
    "attempt": 8,
    "revision": "f289992222c89e1d19b6810579f401f656a86ed1",
    "digest": "73bcb45a2a7f280e04e3164471fc504eb1eefe1ede15caa4addb9807026dea76",
    "command": "go -C apps/backend test -trimpath -tags fts5 -p=1 -count=1 -v -timeout=3m ./internal/task/handlers ./internal/task/service ./internal/orchestrator ./internal/worktree -run '<targeted unarchive and branch-recovery test regex>'",
    "observed": "The external unarchive response contract stayed unchanged and generated OpenAPI bindings matched.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.backend-focused-verbose.log",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.external-openapi.XN00gyhD.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.backend-focused-verbose.log": "5b804f6915c0a2729f2ffc6dad15d1f791d6bec7d8e329f41225db39997acdeb",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.external-openapi.XN00gyhD.log": "2d21a8996ebaf0552df1c6ea21f4b379b826862f68ca3b521f10bf185828bca2"
    },
    "verdict": "pass",
    "resolution": "Rechecked the final implementation after correcting the recovery boundary and branch-history eligibility; this supersedes the earlier candidate receipt."
  }
]
```
