---
id: "03-restrictions"
specification_version: 1
title: "Card chat action list and preview refusal"
status: pending
wave: 2
depends_on: ["01-admission"]
finishes_after: []
plan: plan.md
requirements:
  - REQ-PLUGINS-CARDISO-002
acceptance_criteria:
  - AC-PLUGINS-CARDISO-002.1
  - AC-PLUGINS-CARDISO-002.2
  - AC-PLUGINS-CARDISO-002.3
system_design:
  - ../../specs/plugins/system-design/chat-home-card-isolation.md
---

# Task 03 · Card chat action list and preview refusal

## Summary

A card chat can do card work, ask and name itself, and nothing else. Kandev shows no page served by its container. Security sensitive: the architect writes this.

## In scope

- Allow list enforced in `guardedMCPDispatcher` from the server principal, mirrored in the launch profile; no plugin tools or configured MCP servers.
- One helper that port proxy, tunnel, port list, editor proxy and HTML preview call after their access check.
- Confirm and test that a Docker card chat has no writable host folder or Docker socket.

## Out of scope

- Other chats and tasks; canvas or preview hosting changes.

## Acceptance

- Every registered MCP action outside the list is refused when sent raw, proven by iterating the registry so a new action is refused by default.
- Each preview route answers 403 with a stable code for a card chat and behaves as before otherwise.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/mcp/handlers/card_chat_authorization.go","apps/backend/internal/mcp/handlers/card_chat_authorization_test.go","apps/backend/internal/mcp/profile/profile.go","apps/backend/internal/orchestrator/executor/executor_execute.go","apps/backend/internal/gateway/websocket/port_proxy.go","apps/backend/internal/gateway/websocket/vscode_proxy.go","apps/backend/internal/gateway/websocket/port_tunnel.go","apps/backend/internal/agent/handlers/port_handlers.go","apps/backend/internal/agent/runtime/lifecycle/card_chat_mounts_test.go"],"scenarios":[{"id":"actions","ac":["AC-PLUGINS-CARDISO-002.1"],"setup":"card chat principal","action":"dispatch every registered action","expected":"only listed actions reach a handler","check":"Go TestCardChatActionList","surfaces":[],"risk":"high","cadence":"early","owner":"03-restrictions"},{"id":"previews","ac":["AC-PLUGINS-CARDISO-002.2"],"setup":"card chat and ordinary chat with a running server","action":"request each preview route","expected":"403 for the card chat only","check":"Go TestCardChatPreviewsRefused","surfaces":[],"risk":"high","owner":"03-restrictions","cadence":"early"},{"id":"mounts","ac":["AC-PLUGINS-CARDISO-002.3"],"setup":"card chat container config","action":"build it","expected":"no writable user path or socket","check":"Go TestCardChatContainerMounts","surfaces":[],"owner":"03-restrictions"}]}
```

## Verification

```bash
cd apps/backend && go test -trimpath -tags fts5 ./internal/mcp/... -run 'CardChat' -count=1
cd apps/backend && go test -trimpath -tags fts5 ./internal/gateway/websocket ./internal/agent/runtime/lifecycle -run 'CardChat' -count=1
```

## Files likely touched

- `apps/backend/internal/mcp/handlers/card_chat_authorization.go`
- `apps/backend/internal/mcp/handlers/card_chat_authorization_test.go`
- `apps/backend/internal/mcp/profile/profile.go`
- `apps/backend/internal/orchestrator/executor/executor_execute.go`
- `apps/backend/internal/gateway/websocket/port_proxy.go`
- `apps/backend/internal/gateway/websocket/vscode_proxy.go`
- `apps/backend/internal/gateway/websocket/port_tunnel.go`
- `apps/backend/internal/agent/handlers/port_handlers.go`
- `apps/backend/internal/agent/runtime/lifecycle/card_chat_mounts_test.go`

## Dependencies

01-admission

## Risks

- A content route missed here reopens the hole; search for every handler that proxies or serves executor bytes.

## Parallelism

sequential

## Inputs

[Design](../../specs/plugins/system-design/chat-home-card-isolation.md).

## Resume

## Results

Pending.
