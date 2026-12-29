---
id: 02-delete-cleanup
specification_version: 1
title: Remove the artifact folder on task deletion
status: done
wave: 2
depends_on: ["01-artifact-folder"]
finishes_after: []
plan: plan.md
requirements: [REQ-TASKS-ARTIFACTS-001]
acceptance_criteria: ["AC-TASKS-ARTIFACTS-001.4", "AC-TASKS-ARTIFACTS-001.5", "AC-TASKS-ARTIFACTS-001.6", "AC-TASKS-ARTIFACTS-001.7"]
system_design: [../../specs/tasks/system-design/task-artifacts.md]
---

# Task 02: Remove the artifact folder on task deletion

## Summary

Deletion reclaims the folder and then the empty task root.

## In scope

Worktree manager removal, cleanup job step and lifecycle tests.

## Out of scope

Archive code and other executors.

## Acceptance

- Delete removes the folder and no other loose file.
- Keep-files, borrowed and foreign roots are preserved.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/worktree/manager_cleanup_artifacts.go","apps/backend/internal/task/service/resource_cleanup_artifacts.go","apps/backend/internal/task/service/resource_cleanup_artifacts_test.go","apps/backend/internal/task/service/resource_cleanup_jobs.go","apps/backend/internal/system/storage/workspaces/marker.go","apps/backend/internal/task/repository/sqlite/session.go","apps/backend/internal/worktree/manager_lifecycle.go","apps/backend/internal/worktree/manager_lifecycle_artifacts_test.go"],"scenarios":[{"id":"cleanup","ac":["AC-TASKS-ARTIFACTS-001.4","AC-TASKS-ARTIFACTS-001.5","AC-TASKS-ARTIFACTS-001.6","AC-TASKS-ARTIFACTS-001.7"],"owner":"02-delete-cleanup","setup":"worktree task with folder, loose file and sentinels","action":"archive, delete, keep files, and delete with a borrower","expected":"only the specified files disappear","check":"go test ./internal/task/service ./internal/worktree; go test ./internal/task/repository/sqlite -run 'Environment|Session'","surfaces":[],"risk":"high","cadence":"early"}]}
```

## Verification

```bash
(cd apps/backend && go test -trimpath ./internal/task/service ./internal/worktree)
(cd apps/backend && go test -trimpath ./internal/task/repository/sqlite -run 'Environment|Session')
```

## Files likely touched

The scenario inputs.

## Dependencies

01-artifact-folder

## Risks

Deleting a folder that another task still uses.

## Parallelism

`sequential`

## Inputs

Existing task-directory cleanup tests.

## Results

```json
[{"id": "cleanup", "attempt": 1, "revision": "1373a115a3+dirty", "digest": "cbfd7ccc9485a57b04f4aa31cf3171738f41ee5fe57d83f9ddd04efd30363c51", "observed": "Delete removes only the folder; keep-files and borrowed roots preserved; worktree failures predate the change", "evidence": ["/Users/cfl12/.cache/kdev-control/runs/task-artifacts-impl/cleanup.txt"], "sha256": {"/Users/cfl12/.cache/kdev-control/runs/task-artifacts-impl/cleanup.txt": "680b73ce4588d2252b8411cf36cab5d07ee9c0214c913db5ca975691b87279cd"}, "verdict": "pass"}, {"id": "cleanup", "attempt": 2, "revision": "1373a115a3+dirty", "digest": "3a6ce70f6b084c2fb372b3529f0bd2d5ccb18fdc03e304b8a7df5fef45ddd85c", "observed": "Scenario tests pass; remaining failures also occur without this change", "evidence": ["/Users/cfl12/.cache/kdev-control/runs/task-artifacts-impl/cleanup-2.txt"], "sha256": {"/Users/cfl12/.cache/kdev-control/runs/task-artifacts-impl/cleanup-2.txt": "25d3439600a3139c8b30f19fb22f130c8372f325a03a33b4272bcfd0ea891226"}, "verdict": "pass", "resolution": "Verification commands were added to the order, so the checks were rerun"}, {"id": "cleanup", "attempt": 3, "revision": "edbf14f79e+dirty", "digest": "eb3d67903f6e9dcdf6a8c71bf1ba56412829bb80341902ff8800071711b1012e", "observed": "task/service passes; worktree shows 21 failing top-level tests, the same count and families as on main", "evidence": ["/Users/cfl12/.cache/kdev-control/runs/task-artifacts-impl/cleanup-3.txt"], "sha256": {"/Users/cfl12/.cache/kdev-control/runs/task-artifacts-impl/cleanup-3.txt": "ac12eb7848ddfca994ee360da5c3a0ab9bae00df70eb2f1b81a23eca5ee12ea8"}, "verdict": "pass", "resolution": "Rechecked after the instance folder moved into the task folder, the symlink refusal, and the Linux process-owner guard changed"}, {"id": "cleanup", "attempt": 4, "revision": "238d61a8f5+dirty", "digest": "764254b285896115158bc3a47b30102869e45a655d9b1c2632272b167cfacf8c", "observed": "Service package and sqlite environment and session tests pass, including an IDLE borrower keeping the folder; the worktree package has the same baseline failures as the merge base, and one timing-sensitive test fails only in the full run. Its full-order run hangs in TestRefreshLockRetryBudget, which passes alone and whose leaked-slot wait predates this change", "evidence": ["/Users/cfl12/.cache/kdev-control/runs/task-artifacts-impl/cleanup-combined-6.txt"], "sha256": {"/Users/cfl12/.cache/kdev-control/runs/task-artifacts-impl/cleanup-combined-6.txt": "dc8f6d3e48bd4717edc77225ad263cac68b8b0bfe9c8c8386528495acb5310ae"}, "verdict": "pass", "resolution": "Verification command rebuilt after the borrower-count and placement fixes; the worktree package was rerun with the hanging test skipped and the failures compared with the merge base"}]
```
