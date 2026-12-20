---
id: "01-launch-installed-vibe"
title: "Enable HTTP MCP for Vibe"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-MISTRAL-VIBE-001
  - REQ-AGENTS-BUILTIN-MCP-003
acceptance_criteria:
  - AC-AGENTS-MISTRAL-VIBE-001.1
  - AC-AGENTS-BUILTIN-MCP-003.5
  - AC-AGENTS-BUILTIN-MCP-003.6
system_design:
  - ../../specs/agents/system-design/mistral-vibe-acp.md
  - ../../specs/agents/system-design/builtin-mcp-management.md
---

# Task 01 Enable HTTP MCP for Vibe

## Scope and acceptance

In `Adapter.Initialize`, allow HTTP for the exact Vibe implementation name
when the ACP v1 peer reports neither transport. Let the existing session
filter choose one HTTP endpoint per selected package. Other peers with no
valid delivery channel still fail preflight.

## Test-first change

Add `TestVibeACPHandshakeDeliversBuiltinMCP` in `builtin_mcp_test.go`. Use the
existing in-memory ACP test pattern and capture peer. Keep the configured
agent ID arbitrary and use `agentInfo.name` from the handshake.

- With the Vibe name and transport flags omitted, initialize and call
  `NewSession` with Core and Rich Output, each provided as HTTP and SSE.
  Assert a session ID and exactly two HTTP entries with the original
  package names and URLs. Before the fix this case fails at MCP preflight.
- With another peer that omits the same flags, assert the preflight error
  and zero `session/new` requests.

## Verification

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/agentctl/server/adapter/transport/acp -run '^(TestVibeACPHandshakeDeliversBuiltinMCP|TestBuiltinSessionRequestsRejectUnsupportedInjection|TestMCPSessionNewAndLoadUseHTTPWithSSEFallback)$' -count=1)
git diff --check
```

For the native smoke, register the installed `vibe-acp` as a custom ACP
agent in an isolated Kandev instance. Start a task with Core and Rich Output
selected. Confirm the session starts and Vibe lists tools for both
packages. The provider owns any credentials required for the session.

## Files

- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/builtin_mcp_test.go`

## Dependencies and risks

The automated test uses an in-memory peer. The native smoke uses a Vibe
installation. If a later Vibe build omits the same flags but rejects the
HTTP payload, the provider's session error surfaces through the normal
adapter path.

## Results

Completed.

- `Adapter.Initialize` now stores the Streamable HTTP capability for the exact
  `@mistralai/mistral-vibe` implementation name when the handshake advertises
  neither MCP transport. An advertised transport always wins, and other peers
  keep their reported capabilities.
- `TestVibeACPHandshakeDeliversBuiltinMCP` starts at `initialize` and captures
  `session/new`. Vibe with omitted transports now delivers one HTTP entry per
  selected package with the original names and URLs; Vibe that advertises SSE
  keeps SSE; another peer with the same omitted flags still fails MCP preflight
  with zero `session/new` requests.
- The missing-transport case failed at MCP preflight before the change.
- Verification passed:
  `go test -trimpath -tags fts5 ./internal/agentctl/server/adapter/transport/acp -count=1`,
  `go build -trimpath -tags fts5 ./...`,
  `bash scripts/lint-go-changed <changed Go files>`, and `git diff --check`.
- The earlier Linux Vibe 3.1.5 adapter probe remains the provider-level
  evidence: with HTTP enabled, the binary listed tools on both package
  endpoints. The native custom-profile smoke was not repeated in this session.
