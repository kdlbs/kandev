---
id: "01-implementation"
title: "fix(mcp): release unbound pending requests and refresh catalog on reconnect"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-MCP-BRIDGE-RELIABILITY-001
acceptance_criteria:
  - AC-AGENTS-MCP-BRIDGE-RELIABILITY-001.5
  - AC-AGENTS-MCP-BRIDGE-RELIABILITY-001.9
  - AC-AGENTS-MCP-BRIDGE-RELIABILITY-001.10
system_design:
  - ../../specs/agents/system-design/mcp-bridge-reliability.md
---

# fix(mcp): release unbound pending requests and refresh catalog on reconnect

## Outcome and scope

Release pending MCP requests that were published for a closed backend stream
but not yet bound to a stream identifier, and refresh the agentctl MCP catalog
before streams reconnect so the agent receives the current `kandev` catalog.

Out of scope: common response deadlines, MCP transport re-dial, and tool
definition changes.

## Implementation acceptance

1. The affected MCP bridge entrypoints follow the linked requirement and design
   while preserving unrelated behavior and history.
2. Rejected, stale and failed operations retain their existing refusal or
   rollback semantics.
3. The focused implementation checks and linked documentation coverage have
   honest recorded results.

## Files and dependencies

- `apps/backend/internal/mcp/server/backend_client.go` — `FailStreamRequests`
  also releases published-but-unbound pending requests (`streamID == ""`);
  requests bound to another live stream stay alive.
- `apps/backend/internal/mcp/server/server.go` — `RefreshCatalog()` rebuilds
  the current registry; `SetTools` emits one `tools/list_changed` to
  initialized clients only.
- `apps/backend/internal/agentctl/server/api/server.go` — new
  `POST /api/v1/mcp/refresh-catalog` endpoint.
- `apps/backend/internal/agent/runtime/agentctl/client.go` — new
  `RefreshMCPCatalog` client method.
- `apps/backend/internal/agent/runtime/lifecycle/streams.go` — `ReconnectAll`
  calls `RefreshMCPCatalog` before reconnecting streams.
- `apps/backend/internal/agent/runtime/agentctl/agent.go` — `StreamUpdatesFrom`
  write failures are wrapped as `agent stream connection is closed: ...`.

## Verification and results

Checked against upstream `main` `5c7be37b6617`:

- `go build ./...`
- `go test ./internal/mcp/server/ -run TestChannelBackendClient` — ok
- `go test ./internal/agent/runtime/agentctl/ -run 'TestStreamWrite|TestDispatchMCPRequest|TestStreamUpdates'` — ok
- `go test ./internal/agent/runtime/lifecycle/ -run TestReconnect` — ok

Documentation coverage is verified with the existing
`.github/scripts/pr-docs.cjs` `validateCoverage` entrypoint using the changed
paths and the candidate documents.
