---
id: "02-remote-shell-lifecycle"
title: "Stop and report remote terminal shells"
status: done
wave: 2
depends_on:
  - "01-remote-shell-start"
plan: "plan.md"
requirements:
  - REQ-TASKS-TERMINAL-TARGET-003
system_design:
  - ../../specs/tasks/system-design/terminal-target-lifecycle.md
acceptance_criteria:
  - AC-TASKS-TERMINAL-TARGET-003.3
  - AC-TASKS-TERMINAL-TARGET-003.4
  - AC-TASKS-TERMINAL-TARGET-003.5
  - AC-TASKS-TERMINAL-TARGET-003.6
  - AC-TASKS-TERMINAL-TARGET-003.8
---

# Task 02: Stop and report remote terminal shells

## Summary

Use scoped agentctl shell status for terminal lists. Stop matching shells on
explicit destroy and before cleanup loses the client. Carry the ordinary task
scope or the unmanaged environment scope through both operations.

## In scope

- Add one authenticated status batch per execution. Apply the shared timeout
  and concurrent request limit in the design. Keep known records and map
  unavailable remote status to `stopped`.
- Share a scoped remote adapter across the service and unmanaged shell
  handlers. Preserve the local `PTYBackend` seam and authorization checks.
- Route ordinary shells by their persisted task owner. Route script and fixed
  shells by the existing environment scope and its verified owner.
- Stop before task or environment cleanup detaches a live owner. Use
  confirmed instance teardown as the equivalent stop when available.
- Exercise the remote PTY status read in Cursor MCP recovery, including
  reuse of live shells and replacement of stopped shells.

## Out of scope

- New persistent ownership fields or provider-specific state.
- Changing frontend status values or terminal menu layout.

## Acceptance

- WebSocket and HTTP lists report scoped remote status without restoring an
  execution. A failed batch uses the documented fallback within the budget.
  Cursor MCP recovery reuses a matching live login shell.
- Explicit destroy and cleanup stop the right ordinary, script, and fixed
  shells. Verify stop before live detach, or confirmed full instance stop,
  even if the task event arrives after client release. Preserve sibling and
  still-owned shared shells.
- A fake agentctl server receives no DELETE on park or WebSocket close. A list
  after either action still reports the live shell.

## Verification

```bash
cd apps/backend && go test -trimpath -race ./internal/agent/handlers ./internal/terminal/service ./internal/gateway/websocket ./internal/agent/runtime/lifecycle ./internal/agent/runtime/agentctl ./internal/agentctl/server/api ./internal/task/handlers ./internal/task/service ./internal/backendapp
```

```bash
cd apps/web && pnpm e2e:run --project chromium tests/terminal/terminal-first-class.spec.ts
```

## Files likely touched

- `apps/backend/internal/agent/handlers/shell_handlers.go`
- `apps/backend/internal/agent/handlers/shell_remote_list.go` (new)
- `apps/backend/internal/agent/handlers/shell_stop.go` (new)
- `apps/backend/internal/terminal/service/service.go`
- `apps/backend/internal/terminal/service/remote_shells.go` (new)
- `apps/backend/internal/terminal/service/remote_shells_test.go` (new)
- `apps/backend/internal/gateway/websocket/terminal_owner.go`
- `apps/backend/internal/agent/runtime/lifecycle/terminal_shell_execution.go` (new)
- `apps/backend/internal/agent/runtime/agentctl/client_shell_terminal.go`
- `apps/backend/internal/agentctl/server/api/shell_terminal.go`
- `apps/backend/internal/agent/runtime/lifecycle/task_environment_execution_test.go`
- `apps/backend/internal/backendapp/gateway.go`
- `apps/web/e2e/tests/terminal/terminal-first-class.spec.ts`

## Dependencies

Task 01 completes the agentctl shell-start contract first. The same terminal ID
and workspace identity are used for status and stop operations.

## Risks

- A fixed ID alone does not identify a remote shell. Confirm its environment
  scope and instance before issuing a stop.
- A status or stop operation must not restore an execution as a side effect.
- The event subscriber can run after runtime stop. Verify ownership and
  cleanup before client release. An absent connection does not confirm that
  a retained instance stopped its shells.

## Results

The focused Go race checks passed for the scoped status batch, stop, park,
disconnect, instance teardown, and lookup of an existing task-owned client.
The host Chromium test passed for parking a running local terminal and
reloading the page.
