---
status: done
created: 2026-12-18
requirements:
  - REQ-AGENTS-MCP-BRIDGE-RELIABILITY-001
system_design:
  - ../../specs/agents/system-design/mcp-bridge-reliability.md
---

# fix(mcp): release unbound pending requests and refresh catalog on reconnect

After a Kandev backend restart or a socket cut, an opencode-acp session's Code
Mode MCP catalog can stay empty: the MCP connection dropped and the catalog
never recovered. This delivery releases requests that were published around a
stream cut and refreshes the agentctl MCP catalog before streams reconnect.

## Delivery order and dependencies

The implementation is one existing PR slice. Preserve existing dispatcher
binding, request ownership and timeout behavior.

- [Implementation and verification](task-01-implementation.md)

## Scope and risks

Out of scope: changing the common response deadline, re-dialing MCP transport,
and altering tool definitions. The refresh only re-reads the current registry
and notifies initialized clients.

## Verification strategy

Reuse the focused Go checks recorded in the work order. Documentation coverage
uses the existing `.github/scripts/pr-docs.cjs` evaluator.
