---
id: "01-remote-shell-start"
title: "Preserve remote shell start settings"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-TASKS-TERMINAL-TARGET-003
acceptance_criteria:
  - AC-TASKS-TERMINAL-TARGET-003.1
  - AC-TASKS-TERMINAL-TARGET-003.2
  - AC-TASKS-TERMINAL-TARGET-003.7
  - AC-TASKS-TERMINAL-TARGET-003.8
system_design:
  - ../../specs/tasks/system-design/terminal-target-lifecycle.md
---

# Task 01: Preserve remote shell start settings

## Summary

Pass the initial command and saved working directory through the existing
remote shell start request. Agentctl shall apply the command only when it
creates a shell and shall validate the working directory before PTY creation.
Report command delivery to the gateway and check support before using the
extended start settings.

## In scope

- Extend the internal agentctl shell-start request and client.
- Return the creation and command delivery result through
  `StartTerminalShell` and the API. Keep retries idempotent by terminal ID
  and verified scope.
- Resolve the directory in agentctl against the live workspace and source
  roots. Fall back to the default for an empty, invalid, or disallowed path.
- Negotiate the capability before claiming a one-shot command. Keep the old
  start for compatible plain shells. Use the documented permanent connection
  outcome when the older runtime cannot apply the options.
- Mark Cursor MCP authentication started on delivery confirmation. Cover
  confirmed failures and retries that recover a lost delivery result.

## Out of scope

- New plugin-facing API or persisted command-delivery state.
- Changes to the host-local shell startup path.
- Releasing a consumed one-shot claim after an ambiguous failure. A new
  explicit authentication attempt can create a fresh terminal.

## Acceptance

- Creation writes the command once. A lost response and retry report delivery
  without a second write. Stream reconnect reuses the shell. The gateway sets
  the authentication started marker only on delivery confirmation.
- A saved path under the workspace or a configured source root is honored.
  An empty, missing, or disallowed path uses the workspace default.
- An older agentctl can open a compatible plain shell. Extended settings
  require advertised support. A confirmed lack of support stops browser retry
  without consuming the one-shot claim.

## Verification

```bash
cd apps/backend && go test -trimpath -race ./internal/gateway/websocket ./internal/agent/runtime/agentctl ./internal/agentctl/server/api ./internal/agentctl/server/process ./internal/agentctl/server/shell
```

```bash
cd apps/web && pnpm test components/task/use-passthrough-terminal.test.ts
```

## Files likely touched

- `apps/backend/internal/gateway/websocket/terminal_handler.go`
- `apps/backend/internal/gateway/websocket/terminal_handler_remote_test.go`
- `apps/backend/internal/agent/runtime/agentctl/client_shell_terminal.go`
- `apps/backend/internal/agent/runtime/agentctl/client_shell_terminal_test.go`
- `apps/backend/internal/agentctl/server/api/shell_terminal.go`
- `apps/backend/internal/agentctl/server/api/shell_terminal_test.go`
- `apps/backend/internal/agentctl/server/shell/manager.go`
- `apps/backend/internal/agentctl/server/process/manager.go`
- `apps/backend/internal/agentctl/server/process/terminal_directory.go` (new)
- `apps/backend/internal/gateway/websocket/terminal_remote_start.go` (new)
- Browser reconnect and passthrough terminal tests for the terminal upgrade
  close outcome.

## Dependencies

None.

## Risks

- A retry may reach agentctl after the first request created the shell. The
  manager must not send the command again for that terminal ID.
- The path validator must account for symlinks inside the remote workspace.
- The database claim cannot prove delivery. Keep its existing at-most-once
  policy when the gateway cannot confirm the result.

## Results

The focused Go race checks passed for command delivery, source-root paths,
fallback paths, the compatibility close, and Cursor MCP confirmation.
The browser reconnect test passed for all three permanent close outcomes.
