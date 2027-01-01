---
id: "02-env-file-session-actions"
title: "Env file session actions"
status: done
wave: 2
depends_on:
  - "01-env-file-service"
plan: "plan.md"
requirements:
  - REQ-WORKSPACES-TASK-ENV-MANAGER-005
acceptance_criteria:
  - AC-WORKSPACES-TASK-ENV-MANAGER-005.1
  - AC-WORKSPACES-TASK-ENV-MANAGER-005.2
  - AC-WORKSPACES-TASK-ENV-MANAGER-005.5
system_design:
  - ../../specs/workspaces/system-design/task-environment-manager.md
---

# Task 02: Env file session actions

## Summary

Expose the agentctl env file service to the web client through session WS
actions. Shared env files rely on the existing workspace source roots.

## In scope

- agentctl client methods `ListEnvFiles` and `EditEnvFile`.
- WS actions `workspace.env_files.list` and `workspace.env_files.edit` with the
  same session authorization as `workspace.file.update`; error codes
  `conflict`, `not_editable`, `invalid_key`, `unavailable`.
- Web WS client functions in `apps/web/lib/ws/task-environment.ts` and types.

## Out of scope

Panel UI, conflict check, promotion.

## Acceptance

1. A local worktree task whose `.env` is a Copy files symlink lists that file
   as `shared`; a remote executor lists copies as `worktree`.
2. Unauthorized sessions are rejected; values never appear in backend logs.
3. Web client functions return typed responses and map error codes.

## Verification

```bash
cd apps/backend
go test -trimpath ./internal/agent/handlers -run 'EnvFile' -count=1
go test -trimpath ./internal/agent/runtime/agentctl -run 'EnvFile' -count=1
cd ../ && pnpm --filter @kandev/web test -- lib/ws/task-environment.test.ts
```

## Likely files

- `apps/backend/internal/agent/runtime/agentctl/client_env_files.go` (+ test)
- `apps/backend/internal/agent/handlers/workspace_env_file_handlers.go` (+ test)
- `apps/backend/pkg/websocket/actions.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_launch.go`,
  `manager_workspace_rebind.go`, `executor_standalone.go`
- `apps/web/lib/ws/workspace-env-files.ts` (+ test), `apps/web/lib/types/`

## Risks

Several executors copy launch config fields explicitly; check each executor
that forwards `WorkspaceSourceRoots` and forward the new field alongside it.

## Results

- No lifecycle change: `WorkspaceSourceRoots` already carries each attached
  repository's main checkout and is refreshed on rebind/rescan, so the
  agentctl service reads it directly.
- `workspace.env_files.edit` returns coded rejections as a normal response
  payload (`{code}`), matching the web client's typed result.
- Session authorization comes from the dispatcher backstop on `session_id`.
- RED: client and handler tests failed to compile. GREEN: handler, client, and
  web client tests pass; lint reports 0 issues.
