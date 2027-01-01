---
id: "01-restore-timeout-log-correlation"
title: "Restore timeout log correlation"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-MCP-BRIDGE-RELIABILITY-001
acceptance_criteria:
  - AC-AGENTS-MCP-BRIDGE-RELIABILITY-001.7
system_design:
  - ../../specs/agents/system-design/mcp-bridge-reliability.md
---

# Task 01. Restore timeout log correlation

## Summary

Restore the sender session ID in the warning for an MCP send timeout. Use the
ID that `RequestPayload` captures at registration.

## Scope

- Carry the captured session ID from `RequestPayload` to `sendWindow` through
  `publish`. Add `session_id` to the existing warning fields.
- Extend `TestAttachedReadySendTimeoutFailsAfterSendWindow` with a warning
  observer. Set a sender session before the call. Use `testing/synctest` to
  change the configured session while the call waits for the writer.
- Exercise `mcp.message_task` with a distinct recipient session and prompt.
  Check that the warning omits tool arguments.

## Acceptance

- The timeout returns `timeout sending request to agent stream`. It emits one
  warning with the request ID, action, duration, and original sender session ID.
- The warning omits the recipient session ID and prompt from the tool
  arguments. The reattachment and untracked timeout tests pass.

## Verification

From the repository root, run these checks.

```bash
go -C apps/backend test -trimpath -tags fts5 ./internal/mcp/server -run '^TestAttachedReadySendTimeoutFailsAfterSendWindow$' -count=1
go -C apps/backend test -trimpath -tags fts5 -race ./internal/mcp/server -run '^Test(AttachedReadySendTimeoutFailsAfterSendWindow|ClientWithoutSnapshotterKeepsFiveSecondSend|NoWaitCallKeepsSendTimeoutWhileDetached|RequestWaitsWhileDetachedThenDelivers|SendTimeoutRestartsAtNextWriterReady|ChannelBackendClientTerminalFailureLogIncludesConfiguredSession)$' -count=1
bash scripts/lint-go-changed apps/backend/internal/mcp/server/backend_client.go apps/backend/internal/mcp/server/backend_client_attach_test.go
```

## Files likely touched

- `apps/backend/internal/mcp/server/backend_client.go`
- `apps/backend/internal/mcp/server/backend_client_attach_test.go`

## Dependencies

This is the only work order in the plan.

## Risk

Read the captured session ID throughout the send window. A new read of the
configured session at timeout can attribute the warning to a different sender.

## Inputs

- [MCP bridge observability design](../../specs/agents/system-design/mcp-bridge-reliability.md#observability)
- [Detached call wait rules](../../specs/platform/system-design/detached-mcp-call-wait.md#send-loop)
- `TestChannelBackendClientTerminalFailureLogIncludesConfiguredSession` for
  the warning observer pattern.

## Results

Implemented on 2026-12-07. `RequestPayload` passes the session ID captured at
registration through `publish` and `sendWindow`, and the timeout warning now
includes `session_id`. The extended
`TestAttachedReadySendTimeoutFailsAfterSendWindow` uses `testing/synctest`,
changes the configured session during the wait, and verifies the warning keeps
the original sender session while omitting the `mcp.message_task` recipient
session and prompt.

All verification commands listed above passed, including the full
`./internal/mcp/server` package suite, the backend build, and the changed-file
Go lint.
