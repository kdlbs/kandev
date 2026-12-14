---
id: "01-blocker-status"
title: "Return live blockers with sync status"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-TASKS-SYNC-BLOCKERS-001
system_design:
  - ../../specs/tasks/system-design/workflow-sync-blockers.md
acceptance_criteria:
  - AC-TASKS-SYNC-BLOCKERS-001.1
---

# Task 01: Return live blockers with sync status

## Summary and scope

Extend TestApplySyncedWorkflows_KeepsVanishedWorkflowWithTasks in
workflow/service/sync_apply_test.go to require structured identity beside the
string. It fails today because only the count survives. Carry references through
poll and force status and hydrate authorized reads as designed.

## Out of scope

Bulk actions and changes to provider selection or permanent step configuration.

## Acceptance

- TestWorkflowSyncBlockers in task/repository/sqlite/workflow_sync_blockers_test.go compares IDs and count across two same-name workflows, archived, ephemeral, automation-origin and foreign workspace rows.
- TestBlockedWorkflowStatus in workflowsync/service_test.go covers parse warning offsets, reload, denied reads, stale IDs, failed lookup, reset and deletion after the last blocker leaves. Extend store_test.go and store_postgres_test.go for schema upgrades and round trips.

## Verification

Run from the repository root.

```bash
make -C apps/backend test
```

## Files likely touched

Under apps/backend/internal, workflow/service/sync_apply.go, task/repository/interface.go,
task/repository/sqlite/task.go, task/service/service_workflow.go and workflowsync/{models,store,service,service_host_binding}.go plus tests above.

## Dependencies

None.

## Risks

An offset error can attach controls to an unrelated warning.

## Parallelism

sequential

## Inputs

[Requirement](../../specs/tasks/requirements/workflow-sync-blockers.md) and
[design](../../specs/tasks/system-design/workflow-sync-blockers.md), criteria 1.

## Results

Done. `SyncApplyResult.BlockedWorkflows` carries workflow ID, source path,
name and the zero-based warning index. `workflowsync` offsets those indexes
past parse warnings, persists references in the new
`workflow_sync_configs.last_blocked_workflows` column (with schema upgrade),
and clears them on failure or source reset. Authorized config reads resolve
references against current workflows and the shared count predicate, returning
live task titles with an always-present `tasks` array. Tests cover same-name
workflows, archived, ephemeral, automation-origin and foreign-workspace rows,
warning offsets, reload, denied reads, stale IDs, failed lookups, reset,
corruption fallback and deletion after the last blocker leaves.

Verification: `go build ./...` passed; `go test ./internal/workflowsync
./internal/workflow/service ./internal/task/service` passed; `go test
./internal/task/repository/sqlite -run TestWorkflowSyncBlockers` passed;
`go test ./internal/persistence/storeconformance` passed.

The local full backend run stopped because the build cache lacked imported
packages. The [backend CI gate](https://github.com/kdlbs/kandev/actions/runs/49378013780/job/151989935366)
passed for implementation commit `444168cc3f5e`. Subsequent changes require
fresh CI results.
