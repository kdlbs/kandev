---
id: "02-reset-needed-check"
title: "Reset-needed check"
status: done
wave: 2
depends_on:
  - "01-launch-environment-record"
plan: "plan.md"
requirements:
  - REQ-WORKSPACES-TASK-ENV-MANAGER-004
acceptance_criteria:
  - AC-WORKSPACES-TASK-ENV-MANAGER-004.6
  - AC-WORKSPACES-TASK-ENV-MANAGER-004.7
system_design:
  - ../../specs/workspaces/system-design/task-environment-manager.md
---

# Task 02: Reset-needed check

## Summary

Add `task.environment.pending`, which compares the session's launch record
with the current definitions and returns added, removed, and changed keys.
Design: [Reset-needed check](../../specs/workspaces/system-design/task-environment-manager.md#reset-needed-check).

## In scope

- `Manager.TaskEnvironmentPending`, reusing the collector of
  `TaskEnvironmentConflicts`.
- WS handler in `task_environment_handlers.go` with caller-scoped session and
  task reads; route registration; web action type.
- `recorded: false` when no record exists.

## Out of scope

Panel marks (Task 05).

## Acceptance

1. After a launch, changing a binding target, a bound secret's value, a
   profile literal, or removing a binding reports that key as `changed` or
   `removed`; reverting the change reports nothing.
2. A session without a record returns `recorded: false`; a caller without
   access to the session gets the existing access error.
3. The response contains only key names and change kinds.

## Verification

```bash
cd apps/backend && go test ./internal/agent/runtime/lifecycle/ -run 'TaskEnvironmentPending' -count=1
cd apps/backend && go test ./internal/agent/handlers/ -run 'TaskEnvironment' -count=1
bash scripts/lint-go-changed <changed-go-files>
make -C apps/backend lint-architecture
```

## Likely files

- `apps/backend/internal/agent/runtime/lifecycle/environment_conflicts.go` or a sibling `environment_pending.go` (+ test)
- `apps/backend/internal/agent/handlers/task_environment_handlers.go` (+ test)
- `apps/backend/pkg/websocket/` action constants
- `apps/web/lib/ws/` or the existing conflict-check client module

## Risks

Definitions at check time must use launch selection without secret reads;
only `ValueRevisions` touches the secret store.

## Results

- `Manager.TaskEnvironmentPending` and WS `task.environment.pending`; the
  lifecycle test covers changed, removed, added, revert, and no record.
- A successful reset deletes the launch records of the task's sessions
  (`DeleteTaskLaunchEnvironments`); a failed teardown keeps them. Service and
  repository tests cover both.
