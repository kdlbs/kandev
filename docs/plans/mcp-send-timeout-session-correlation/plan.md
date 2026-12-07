---
created: 2026-12-07
status: done
requirements:
  - REQ-AGENTS-MCP-BRIDGE-RELIABILITY-001
system_design:
  - ../../specs/agents/system-design/mcp-bridge-reliability.md
legacy_specs: []
---

# Restore sender session IDs in MCP timeout logs

## Evidence

Claude ACP owns the idle-compaction timer. The default delay is 54 minutes
for eligible sessions with a one-hour cache. The test used Linux, a
three-second delay, and synthetic provider usage. Both bridge versions
0.109.0 and 0.112.0 compacted and answered a follow-up on the same ACP
session. Bridge 0.112.0 bundles Claude Code 2.1.331. [Claude ACP timer](https://github.com/agentclientprotocol/claude-agent-acp/commit/a79d073)

An isolated Kandev instance also delivered a peer message after the recipient
returned to idle. The original Claude session replied and Kandev saved the
reply. The macOS report lacks the sender-side stream evidence needed to
identify the cause of the historical timeout. [Issue observation](https://github.com/kdlbs/kandev/issues/2978#issuecomment-7482687998)

An agentctl test called `message_task_kandev` with its sender detached. The
legacy send path returned the reported timeout after 5.001 seconds. The
current path held the call and passed it to the sender's writer after
reattachment at 6.001 seconds. Kandev shipped that change in 0.103.0. [Detached call wait change](https://github.com/kdlbs/kandev/pull/4809)

## Repair

`RequestPayload` captures the configured sender session ID when it registers
the pending request. PR #4809 moved the timeout warning into `sendWindow`,
which lost that field. A temporary extension of
`TestAttachedReadySendTimeoutFailsAfterSendWindow` reproduced the missing
field with an attached writer that did not consume the request.

Restore the warning correlation required by
[AC-AGENTS-MCP-BRIDGE-RELIABILITY-001.7](../../specs/agents/requirements/mcp-bridge-reliability.md#req-agents-mcp-bridge-reliability-001-reliable-backend-backed-mcp-delivery).
Pass the captured session ID through the send path to the warning.
The [detached MCP call design](../../specs/platform/system-design/detached-mcp-call-wait.md#send-loop)
defines the send timer and reattachment rules.

## Work order

- [x] [Task 01. Restore timeout log correlation](task-01-restore-timeout-log-correlation.md)

## Verification results

Implementation verification completed on 2026-12-07:

- `go test -trimpath -tags fts5 ./internal/mcp/server -run '^TestAttachedReadySendTimeoutFailsAfterSendWindow$' -count=1`: passed.
- `go test -trimpath -tags fts5 -race ./internal/mcp/server -run '^Test(AttachedReadySendTimeoutFailsAfterSendWindow|ClientWithoutSnapshotterKeepsFiveSecondSend|NoWaitCallKeepsSendTimeoutWhileDetached|RequestWaitsWhileDetachedThenDelivers|SendTimeoutRestartsAtNextWriterReady|ChannelBackendClientTerminalFailureLogIncludesConfiguredSession)$' -count=1`: passed.
- `go test -trimpath -tags fts5 ./internal/mcp/server -count=1`: passed.
- `go build -trimpath -tags fts5 ./...`: passed.
- `bash scripts/lint-go-changed apps/backend/internal/mcp/server/backend_client.go apps/backend/internal/mcp/server/backend_client_attach_test.go`: 0 issues.

The regression test now changes the configured session while the call waits,
then asserts that the warning keeps the session ID captured at registration and
omits the recipient session and prompt from the tool arguments.

## Risk

The configured session can change while a call waits. The warning must use
the ID captured when that call started.
