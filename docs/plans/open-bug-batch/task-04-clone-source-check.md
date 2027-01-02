---
id: "04-clone-source-check"
specification_version: 1
title: "Refuse local-only repositories on executors that must clone"
status: done
wave: 4
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-REMOTE-DOCKER-001
acceptance_criteria:
  - AC-EXECUTORS-REMOTE-DOCKER-001.15
system_design:
  - ../../specs/executors/system-design/remote-docker-executor.md
---

# Task 04: Refuse local-only repositories on executors that must clone

## Summary

A repository without a remote can be paired with an executor that must clone it. The task is created and then fails with an unclear message ([#3778](https://github.com/kdlbs/kandev/issues/3778)).

## In scope

Follow the [source rules](../../specs/executors/system-design/remote-docker-executor.md#source-rules).
Check the named executor and every selected repository in `prepareTaskForCreation`, after repository selection. Reuse `runnerRepositoryHasCloneURL`.
Wrap the refusal in `ErrInvalidWorkspaceSource` so that the create API returns it as a rejected request.
Rewrite the `ErrNoCloneURL` text with the same cause and remedies.

## Out of scope

Filtering executors in the create dialog, new error codes, Local Docker, and tasks that reuse an existing workspace.

## Acceptance

- Creation with a named clone-based executor and a repository without a remote is refused, and no task is stored.
- Repositories with a remote, Local Docker, reused workspaces, and failed lookups are not refused at creation.
- The create and launch messages name the missing remote and both remedies.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/task/service/service_tasks.go",
    "apps/backend/internal/task/service/service_runner_switch.go",
    "apps/backend/internal/task/service/workspace_layout.go",
    "apps/backend/internal/task/service/clone_source_test.go",
    "apps/backend/internal/task/handlers/task_http_create_rejection.go",
    "apps/backend/internal/orchestrator/executor/executor.go",
    "apps/backend/internal/orchestrator/executor/executor_execute.go",
    "apps/backend/internal/orchestrator/executor/executor_environment_test.go"
  ],
  "scenarios": [
    {
      "id": "S1",
      "ac": [
        "AC-EXECUTORS-REMOTE-DOCKER-001.15"
      ],
      "owner": "task service and create handler tests",
      "setup": "A local repository without origin and an SSH executor profile named in the request",
      "action": "Create the task, alone and as the second of two repositories",
      "expected": "The request is rejected with the cause and remedies, and no task row exists",
      "check": "(cd apps/backend && go test -gcflags='-c=3' ./internal/task/service -run 'CloneSource|SwitchTaskRunner' -count=1)\n(cd apps/backend && go test ./internal/task/handlers -run 'CreateRejection' -count=1)",
      "surfaces": []
    },
    {
      "id": "S2",
      "ac": [
        "AC-EXECUTORS-REMOTE-DOCKER-001.15"
      ],
      "owner": "task service tests",
      "setup": "A repository with origin, Local Docker, an inherited workspace, and a lookup that times out",
      "action": "Create a task for each case",
      "expected": "Creation is allowed in every case",
      "check": "(cd apps/backend && go test -gcflags='-c=3' ./internal/task/service -run 'CloneSource|SwitchTaskRunner' -count=1)",
      "surfaces": []
    },
    {
      "id": "S3",
      "ac": [
        "AC-EXECUTORS-REMOTE-DOCKER-001.15"
      ],
      "owner": "executor tests",
      "setup": "A local-only repository and a clone-based executor chosen after creation",
      "action": "Launch the task",
      "expected": "ErrNoCloneURL before provisioning, with the cause and remedies in the message",
      "check": "(cd apps/backend && go test ./internal/orchestrator/executor -run 'NoCloneURL|ApplyRepositoryConfig' -count=1)",
      "surfaces": []
    }
  ]
}
```

## Verification

```bash
(cd apps/backend && go test -gcflags='-c=3' ./internal/task/service -run 'CloneSource|SwitchTaskRunner' -count=1)
(cd apps/backend && go test ./internal/task/handlers -run 'CreateRejection' -count=1)
(cd apps/backend && go test ./internal/orchestrator/executor -run 'NoCloneURL|ApplyRepositoryConfig' -count=1)
```

## Files likely touched

- `apps/backend/internal/task/service/service_tasks.go`
- `apps/backend/internal/task/service/service_runner_switch.go`
- `apps/backend/internal/task/service/clone_source_test.go`
- `apps/backend/internal/task/handlers/task_http_create_rejection_test.go`
- `apps/backend/internal/orchestrator/executor/executor.go`
- `apps/backend/internal/orchestrator/executor/executor_environment_test.go`

## Dependencies

None.

## Risks

A false refusal would block valid tasks, so only a completed lookup with no remote refuses. Reading `origin` uses the existing time limit.

## Parallelism

Independent of the other orders. Run Go test builds one at a time on a memory-limited host.

## Inputs

The runner switch compatibility check and the existing `ErrNoCloneURL` launch tests.

## Results

```json
[
  {
    "id": "S1",
    "attempt": 1,
    "revision": "55625c331860fb7cc8eb7db4bc54e9c0e4a453ce plus the Task 04 regression test with clone-source admission temporarily absent",
    "digest": "890622d05653546d554bee143d28cd7d3a08017a31664acd23d7eb5c099d3943",
    "observed": "Both local-only repository selections were accepted and stored a task row; the single-repository and second-of-two cases failed the regression.",
    "evidence": ["/home/worker/.cache/kdev-control/runs/task-60e5aac0-f130-43de-91a0-4444524e9458-implement/task-04-clone-source.md"],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-60e5aac0-f130-43de-91a0-4444524e9458-implement/task-04-clone-source.md": "05ef5ae470470b0d79eac3f870bccabc2a21ca18d6a7a8459bed8981d007410e"
    },
    "verdict": "fail"
  },
  {
    "id": "S1",
    "attempt": 2,
    "resolution": "Reject an exhausted clone-source lookup before inserting the task, with the missing remote and both remedies named.",
    "revision": "55625c331860fb7cc8eb7db4bc54e9c0e4a453ce plus Task 04 source and test changes",
    "digest": "b5fb661b56c987b109a336f13b9f104d612dc1829a4f09756865fbf2ea435f81",
    "observed": "The local-only repository was refused alone and as the second selected repository; both errors named the cause and remedies, and no task row was stored.",
    "evidence": ["/home/worker/.cache/kdev-control/runs/task-60e5aac0-f130-43de-91a0-4444524e9458-implement/task-04-clone-source.md"],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-60e5aac0-f130-43de-91a0-4444524e9458-implement/task-04-clone-source.md": "05ef5ae470470b0d79eac3f870bccabc2a21ca18d6a7a8459bed8981d007410e"
    },
    "verdict": "pass"
  },
  {
    "id": "S2",
    "attempt": 1,
    "revision": "55625c331860fb7cc8eb7db4bc54e9c0e4a453ce plus Task 04 source and test changes",
    "digest": "b5fb661b56c987b109a336f13b9f104d612dc1829a4f09756865fbf2ea435f81",
    "observed": "A remote URL and Local Docker were accepted; an inherited workspace bypassed create-time clone lookup; an origin lookup timeout remained inconclusive and creation succeeded.",
    "evidence": ["/home/worker/.cache/kdev-control/runs/task-60e5aac0-f130-43de-91a0-4444524e9458-implement/task-04-clone-source.md"],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-60e5aac0-f130-43de-91a0-4444524e9458-implement/task-04-clone-source.md": "05ef5ae470470b0d79eac3f870bccabc2a21ca18d6a7a8459bed8981d007410e"
    },
    "verdict": "pass"
  },
  {
    "id": "S3",
    "attempt": 1,
    "revision": "55625c331860fb7cc8eb7db4bc54e9c0e4a453ce plus Task 04 tests with the old ErrNoCloneURL text restored",
    "digest": "0fba6de991035c08ee0d61efc1eb61e5a69ef2135c2761525ada4882727e8cb7",
    "observed": "The prior ErrNoCloneURL text did not name a missing cloneable remote, an origin remote, or a local-executor remedy.",
    "evidence": ["/home/worker/.cache/kdev-control/runs/task-60e5aac0-f130-43de-91a0-4444524e9458-implement/task-04-clone-source.md"],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-60e5aac0-f130-43de-91a0-4444524e9458-implement/task-04-clone-source.md": "05ef5ae470470b0d79eac3f870bccabc2a21ca18d6a7a8459bed8981d007410e"
    },
    "verdict": "fail"
  },
  {
    "id": "S3",
    "attempt": 2,
    "resolution": "Replace the launch sentinel text with the same cause and remedies used by create-time refusal, then rerun the executor checks.",
    "revision": "55625c331860fb7cc8eb7db4bc54e9c0e4a453ce plus Task 04 source and test changes",
    "digest": "b5fb661b56c987b109a336f13b9f104d612dc1829a4f09756865fbf2ea435f81",
    "observed": "ErrNoCloneURL named the missing cloneable remote and both remedies; launch-time refusal checks passed.",
    "evidence": ["/home/worker/.cache/kdev-control/runs/task-60e5aac0-f130-43de-91a0-4444524e9458-implement/task-04-clone-source.md"],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-60e5aac0-f130-43de-91a0-4444524e9458-implement/task-04-clone-source.md": "05ef5ae470470b0d79eac3f870bccabc2a21ca18d6a7a8459bed8981d007410e"
    },
    "verdict": "pass"
  },
  {
    "id": "S1",
    "attempt": 3,
    "resolution": "Refresh the implementation receipt against the current work-order and package inputs.",
    "revision": "Current implementation checkout; Task 04 regression suite rerun and recorded in the package evidence log.",
    "digest": "b220b3d1b29ddb7af6be310c62e39f2edb0882812968dec7d9dd167ff2dbb66e",
    "observed": "The local-only repository was refused alone and as the second selected repository; both errors named the cause and remedies, and no task row was stored.",
    "evidence": ["docs/plans/open-bug-batch/evidence/task-04-clone-source-check.log"],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-04-clone-source-check.log": "8c033821f4789fa3ef9f5a335087e8e9c2f1b2e8cefc2598dfe12d598f213bf0"
    },
    "verdict": "pass"
  },
  {
    "id": "S2",
    "attempt": 2,
    "resolution": "Refresh the implementation receipt against the current work-order and package inputs.",
    "revision": "Current implementation checkout; Task 04 regression suite rerun and recorded in the package evidence log.",
    "digest": "b220b3d1b29ddb7af6be310c62e39f2edb0882812968dec7d9dd167ff2dbb66e",
    "observed": "Remote-backed, Local Docker, and inherited-workspace creation remained allowed; an inconclusive origin lookup remained non-blocking.",
    "evidence": ["docs/plans/open-bug-batch/evidence/task-04-clone-source-check.log"],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-04-clone-source-check.log": "8c033821f4789fa3ef9f5a335087e8e9c2f1b2e8cefc2598dfe12d598f213bf0"
    },
    "verdict": "pass"
  },
  {
    "id": "S3",
    "attempt": 3,
    "resolution": "Refresh the implementation receipt against the current work-order and package inputs.",
    "revision": "Current implementation checkout; Task 04 regression suite rerun and recorded in the package evidence log.",
    "digest": "b220b3d1b29ddb7af6be310c62e39f2edb0882812968dec7d9dd167ff2dbb66e",
    "observed": "ErrNoCloneURL named the missing cloneable remote and both remedies; launch-time refusal checks passed.",
    "evidence": ["docs/plans/open-bug-batch/evidence/task-04-clone-source-check.log"],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-04-clone-source-check.log": "8c033821f4789fa3ef9f5a335087e8e9c2f1b2e8cefc2598dfe12d598f213bf0"
    },
    "verdict": "pass"
  }
]
```
