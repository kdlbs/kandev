---
created: 2026-11-30
status: implemented
requirements:
  - REQ-AGENTS-MISTRAL-VIBE-001
  - REQ-AGENTS-BUILTIN-MCP-003
system_design:
  - ../../specs/agents/system-design/mistral-vibe-acp.md
  - ../../specs/agents/system-design/builtin-mcp-management.md
legacy_specs: []
---

# Mistral Vibe ACP fix plan

## Root cause and evidence

Kandev starts the agent over ACP. The agent reports its capabilities in
`initialize`. Kandev uses those capabilities to select the MCP endpoints
it sends in `session/new`. The agent then connects to those endpoints to
discover tools.

Vibe 3.1.5 omits its MCP transport capabilities. Kandev drops the HTTP and
SSE entries and rejects the request before calling `session/new`. The
official Linux binary reproduced that outcome in Kandev's adapter. When
the test enabled the existing HTTP override, the same binary opened a
session and sent `tools/list` to both loopback package endpoints.
[Issue #5598 and Windows trace](https://github.com/kdlbs/kandev/issues/5598#issuecomment-7284752781)

The successful probe used `headers: []`, which the production adapter already
sends. The standalone `acpdbg mcp-probe` omitted that field.

## Fix

Apply one compatibility rule when the ACP v1 adapter stores the handshake
capabilities. If the reported implementation name is exactly
`@mistralai/mistral-vibe` and both transport flags are false, enable HTTP
for that connection. The existing custom ACP profile then uses the
standard MCP filter and sends HTTP for its selected packages.
[Requirements](../../specs/agents/requirements/mistral-vibe-acp.md) ·
[System design](../../specs/agents/system-design/mistral-vibe-acp.md)

| Handshake | Result |
| --- | --- |
| Mistral Vibe with neither transport advertised | Use Streamable HTTP for selected packages |
| Live HTTP or SSE advertisement | Use the advertised transport and the existing profile overrides |
| Other peer with no applicable transport or prepared delivery | Reject before sending the session request |

## Verification

Add one regression test that starts at `initialize` and captures the
resulting `session/new` request. Cover Vibe with missing transport
capabilities and a different peer with the same capabilities. Reuse
the existing delivery and fallback tests. For the native smoke, start
a session from a custom Vibe profile and observe tool discovery.

The baseline adapter tests and the temporary Vibe 3.1.5 adapter probe
passed. The handshake rule and its regression test are implemented; see
the work order for the exact command and result.

## Work order

- [x] [Task 01 – Enable HTTP MCP for Vibe](task-01-launch-installed-vibe.md)
