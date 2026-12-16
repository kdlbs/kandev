---
status: current
system: agents
requirements:
  - REQ-AGENTS-MISTRAL-VIBE-001
created: 2026-11-30
updated: 2026-11-30
owners:
  - kandev
---

# Mistral Vibe ACP system design

## Purpose and requirement mapping

The agent system owns the ACP handshake and the capability values it uses to
choose MCP transports. AC-AGENTS-MISTRAL-VIBE-001.1 uses the existing
[custom ACP flow](custom-acp-agents.md).

## ACP v1 compatibility

In `acp.Adapter.Initialize`, set the stored HTTP capability when
`agentInfo.name` is exactly `@mistralai/mistral-vibe` and both HTTP and SSE
capability flags are false. The ACP v1 decoder also represents omitted
flags as false. Vibe 3.1.5 accepts HTTP server entries and discovers tools
through them despite omitting the flags. [Vibe initialization source](https://github.com/mistralai/mistral-vibe/blob/v3.1.5/vibe/acp/agent.py)

The stored capability feeds the existing transport filter for session
creation and restoration. Only the HTTP capability is supplied by the
rule. The existing session preflight requires a delivery channel for
each selected package. The execution's authorized package selection
governs MCP registration and dispatch. [Built-in MCP management](builtin-mcp-management.md#transport-registration-and-dispatch)

## Implementation plan

[Vibe ACP fix plan](../../../plans/mistral-vibe-acp/plan.md)
