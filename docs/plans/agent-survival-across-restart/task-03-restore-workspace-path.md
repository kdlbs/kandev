---
id: "03-restore-workspace-path"
title: "Restore the workspace path of sessions without a git worktree"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-SURVIVAL-002
acceptance_criteria:
  - AC-EXECUTORS-SURVIVAL-002.3
  - AC-EXECUTORS-SURVIVAL-002.14
system_design:
  - ../../specs/executors/system-design/agent-survival-across-restart-03.md
---

# Task 03: Restore the workspace path of sessions without a git worktree

## Summary

Recovery took the workspace path of a re-tracked execution only from the
recovery-inventory record's worktree path. That column is empty for a session
without a git worktree, so its execution came back without a workspace path and
every shell terminal request failed with HTTP 503. Read the path from the
durable task-environment record when the inventory record has none.

## In scope

- Fill an empty workspace path, and an empty original workspace path, while
  hydrating a re-tracked execution from its task environment.
- Keep a recorded worktree path unchanged.

## Out of scope

- Docker and remote executors, which do not recover through this path.
- Frontend terminal retry and backoff.

## Acceptance

- A re-tracked session without a git worktree opens a shell terminal in its
  task-environment workspace after a backend restart.
- A ready environment without a live execution still opens a shell terminal.

## Verification

```bash
(cd apps/backend && go test -trimpath -race -count=1 ./internal/gateway/websocket)
(cd apps/backend && go test -trimpath -count=1 ./internal/agent/runtime/lifecycle)
(cd apps/backend && go test -trimpath -count=1 ./internal/task/service -run TestRetainedDetachedLocalColdProjectionPreservesOtherContexts)
bash scripts/lint-go-changed \
  apps/backend/internal/agent/runtime/lifecycle/manager_lifecycle.go \
  apps/backend/internal/agent/runtime/lifecycle/manager_recovery_task_environment_test.go \
  apps/backend/internal/agent/runtime/lifecycle/types.go \
  apps/backend/internal/gateway/websocket/terminal_restart_recovery_test.go \
  apps/backend/internal/task/service/service_turns.go \
  apps/backend/internal/task/service/service_workspace_info_environment_test.go \
  apps/backend/internal/task/service/workspace_info_detached_local.go
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
```

## Results

- Without the fix, the terminal test for a re-tracked session fails with 503.
  With it, both terminal cases and both packages pass.
- On an isolated instance with a mock agent, the terminal WebSocket returned
  503 after a restart before the fix and 101 after it.
