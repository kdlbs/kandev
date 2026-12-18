---
id: "01-implementation"
title: "fix(mcp): refresh agentctl catalog on stream reconnect"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-MCP-BRIDGE-RELIABILITY-001
acceptance_criteria:
  - AC-AGENTS-MCP-BRIDGE-RELIABILITY-001.5
  - AC-AGENTS-MCP-BRIDGE-RELIABILITY-001.9
system_design:
  - ../../specs/agents/system-design/mcp-bridge-reliability.md
---

# fix(mcp): refresh agentctl catalog on stream reconnect

## Outcome and scope

Refresh the agentctl MCP catalog before streams reconnect so the agent receives
the current `kandev` catalog, and report a failed stream write as a closed agent
stream connection.

Out of scope: the common response deadline, request ownership across stream
cuts, and tool definition changes.

## Implementation acceptance

1. The affected MCP bridge entrypoints follow the linked requirement and design
   while preserving unrelated behavior and history.
2. Rejected, stale and failed operations retain their existing refusal or
   rollback semantics.
3. The focused implementation checks and linked documentation coverage have
   honest recorded results.

## Files and dependencies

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
