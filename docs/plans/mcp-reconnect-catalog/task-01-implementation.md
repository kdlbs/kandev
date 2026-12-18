---
id: "01-implementation"
title: "fix(mcp): release pending requests and refresh catalog"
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

# fix(mcp): refresh agentctl catalog on stream reconnect

## Outcome and scope

Fail pending MCP requests only when the closed backend stream owns them. Keep
unbound requests available to a replacement writer. Refresh the agentctl MCP
catalog after the replacement stream is attached, including idle socket
reattachment and retained remote recovery. Keep failed stream writes
identifiable as closed agent stream connections.

Out of scope: the common response deadline, MCP transport re-dial, and tool
definition changes.

## Implementation acceptance

1. A disconnected writer fails only its bound pending calls. Unbound and other
   stream calls keep their existing wait and retry behavior.
2. Recovery refreshes the live Core and selected package registries after the
   replacement stream is attached. An MCP client can list and call a Kandev
   tool after the authenticated refresh route runs.
3. Focused bridge, route, reattachment and documentation coverage checks have
   honest recorded results.

## Files and dependencies

- `apps/backend/internal/mcp/server/backend_client.go` — `FailStreamRequests`
  fails only calls bound to the ended stream; unbound calls remain eligible for
  a replacement writer.
- `apps/backend/internal/mcp/server/backend_client_attach_test.go` — the
  unbound-call regression test confirms a disconnect does not end a call while
  the replacement stream can still handle it.
- `apps/backend/internal/mcp/server/server.go` — `RefreshCatalog()` sends
  `tools/list_changed` from the live Core and selected package registries.
- `apps/backend/internal/mcp/server/builtin_packages_test.go` — verifies each
  selected registry is notified and remains the same live registry.
- `apps/backend/internal/agentctl/server/api/server.go` — new
  `POST /api/v1/mcp/refresh-catalog` endpoint remains under instance auth.
- `apps/backend/internal/agentctl/server/api/mcp_catalog_refresh_test.go` —
  checks the route auth, then uses a real MCP client and WebSocket writer to
  list and call `get_task_plan_kandev` after stream attachment.
- `apps/backend/internal/agent/runtime/agentctl/client.go` — new
  `RefreshMCPCatalog` client method. It treats a missing route on an older
  agentctl as an unsupported optional refresh.
- `apps/backend/internal/agent/runtime/lifecycle/streams.go` — backend recovery
  waits for stream attachment before catalog refresh. If health is not
  confirmed, it keeps the best-effort stream reconnect and skips refresh.
- `apps/backend/internal/agent/runtime/lifecycle/streams_reattach.go` — idle
  durable socket reattachment refreshes the catalog after a successful dial;
  the reattachment test checks this order. A lifecycle test also verifies
  `ReconnectAll` refreshes only after the agent stream attaches.
- `apps/backend/internal/agent/runtime/lifecycle/remote_recovery.go` — retained
  remote recovery uses the same attach-then-refresh boundary.
- `apps/backend/internal/agent/runtime/agentctl/agent_session_test.go` — removes
  a test that built the production error string itself.

## Verification and results

Previous PR checks used head `808b1be125e8aad22d3baa27b655f4325f64b353` and
base `5c7be37b66178ccabd1a47f7455308feb98ef9f6`:

- `go build ./...`
- `go test ./internal/mcp/server/ -run TestChannelBackendClient` — reported ok,
  but this filter omitted `TestUnboundCallIsNotFailedByStreamEnd` and did not
  cover the ownership regression.
- `go test ./internal/agent/runtime/agentctl/ -run 'TestStreamWrite|TestDispatchMCPRequest|TestStreamUpdates'` — ok
- `go test ./internal/agent/runtime/lifecycle/ -run TestReconnect` — ok

Reviewed recovery implementation `69bcd0f30f80cdd344374afa91556d180001ba12` includes the
contributor's pending-call correction (`0ecc8baca5e29c1c2e83f29a38410b10609eedb1`)
and the recovery fixes (`1fe73343d6a2b5d8b485d2fdf23add260ad391f5`,
`69bcd0f30f80cdd344374afa91556d180001ba12`):

- `go test ./internal/mcp/server ./internal/agent/runtime/lifecycle ./internal/agent/runtime/agentctl ./internal/agentctl/server/api -run 'TestUnboundCallIsNotFailedByStreamEnd|TestRefreshCatalogNotifiesEachSelectedRegistryWithoutReplacingIt|TestReconnectAllRefreshesCatalogAfterWriterAttaches|TestReattachRefreshesMCPCatalogAfterStreamConnect|TestRefreshCatalogRouteAndMCPClientRecoverAfterStreamAttach|TestDispatchMCPRequest_WritesAnErrorFrameOnHandlerFailure' -count=1` — passed for all four packages.
- `git diff --check` — passed before commit.
- Commit hooks — passed on both recovery commits, including formatting and
  applicable Go and architecture checks.

Both recovery commits were pushed over SSH to the contributor branch. The PR
remains open and mergeable. The requested reviewer and `safe-to-review` label
remain set. All ten review threads identified during the fix pass were replied
to and resolved. A top-level PR comment describes the improvements.

The route test rejects an unauthenticated refresh request, accepts the
authenticated request, then lists and calls a Kandev tool through the real MCP
HTTP endpoint after the authenticated WebSocket writer is ready. One lifecycle
test verifies that `ReconnectAll` refreshes after the stream attaches. Another
verifies that idle reattachment refreshes only after the replacement connect
succeeds. Retained remote recovery uses the same tested connect-and-refresh
helper.

### CI fixup

Backend Tests (2/4) found a `stopChannelContext.mergeStops` goroutine after
the lifecycle suite finished. Running `TestReattachUpdatesStreamSucceedsAfterTransientAgentctlFailure`
alone with `-race` reproduced the leak. The same test passed with the request
cleanup fix before any fixture changes. Catalog refresh now releases its stop
watcher when the request ends. The reattach fixtures drain their stream managers
and release blocked test upgrades during cleanup. The full recovery test checks
the client connection state when the refresh request arrives.

The focused reconnect and stop cases passed 20 runs with the race detector:

```bash
go test -trimpath -race -covermode=atomic -p 2 -count=20 -timeout 8m ./internal/agent/runtime/lifecycle -run '^Test(Reattach|ReconnectAllRefreshes|DialReattached|ScheduleStreamReattach|StreamDropReattach|StopChannelContext|StreamContextCancels)'
```
