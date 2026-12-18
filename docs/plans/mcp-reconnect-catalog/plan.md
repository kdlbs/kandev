---
status: in_progress
created: 2026-12-18
requirements:
  - REQ-AGENTS-MCP-BRIDGE-RELIABILITY-001
system_design:
  - ../../specs/agents/system-design/mcp-bridge-reliability.md
---

# fix(mcp): refresh agentctl catalog on stream reconnect

After a Kandev backend restart or a socket cut, an opencode-acp session's Code
Mode MCP catalog can stay empty: the MCP connection dropped and the catalog
never recovered. This delivery fails only calls bound to the disconnected
stream, refreshes the agentctl MCP catalog after a replacement stream is
attached, and keeps failed stream writes identifiable as closed connections.

## Delivery order and dependencies

The implementation is one existing PR slice. Preserve existing dispatcher
binding, pending-call ownership and timeout behavior. Cover full recovery,
retained remote recovery, and idle socket reattachment.

- [Implementation and verification](task-01-implementation.md)

## Scope and risks

Out of scope: changing the common response deadline, re-dialing MCP transport,
and altering tool definitions. The refresh sends `tools/list_changed` from the
current Core and selected package registries. It does not rebuild or replace
those live registries.

## Verification strategy

The focused Go checks passed. The work order records the exact package filters,
the authenticated refresh route, and the MCP client list and call after stream
attachment.
