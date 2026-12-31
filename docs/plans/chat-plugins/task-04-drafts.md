---
id: "04-drafts"
specification_version: 1
title: "Create, check and list from chat"
status: done
wave: 3
depends_on: ["03-compiler"]
finishes_after: []
plan: plan.md
requirements:
  - REQ-PLUGINS-CHAT-002
acceptance_criteria:
  - AC-PLUGINS-CHAT-002.2
system_design:
  - ../../specs/plugins/system-design/chat-plugins.md
---

# Task 04 · Create, check and list from chat

## Summary

Bind a private authoring session to a trusted principal. Return the checked starter, editable errors and operation readback over MCP.

## In scope

Replay Create, race Check, resume List after restart and probe foreign transcript, events and tool calls.

## Out of scope

Apply and Share.

## Acceptance

One durable draft survives, stale writes conflict, source stays private and no candidate runs.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/mcp/profile/profile.go","apps/backend/internal/mcp/server/plugin_tools.go","apps/backend/internal/mcp/server/plugin_tools_test.go","apps/backend/internal/orchestrator/executor/executor_execute.go","apps/backend/internal/task/service/quick_chat_sessions.go","apps/backend/internal/mcp/server/server.go","apps/backend/internal/mcp/profile/builtin_catalog.go","apps/backend/internal/plugins/compiler.go","apps/backend/internal/plugins/draft.go","apps/backend/internal/plugins/draft_test.go"],"scenarios":[{"id":"drafts","ac":["AC-PLUGINS-CHAT-002.2"],"owner":"04-drafts","setup":"Use a local author and a remote agentctl stream with empty working directory plus a second principal","action":"Replay Create, race Check, resume List after restart and probe foreign transcript, events and tool calls","expected":"One durable draft survives, stale writes conflict, source stays private and no candidate runs","check":"Compare TestDraftReplay persisted revisions and TestAuthorTools profile, wire and peer denials","surfaces":[],"risk":"high","cadence":"early"}]}
```

## Verification

AC-PLUGINS-CHAT-002.2 · Use a local author and a remote agentctl stream with empty working directory plus a second principal. Compare TestDraftReplay persisted revisions and TestAuthorTools profile, wire and peer denials. Keep the focused test output as nonvisual evidence.

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/plugins ./internal/mcp/server -run 'TestDraftReplay|TestAuthorTools')
```

## Files likely touched

- `apps/backend/internal/mcp/profile/profile.go`
- `apps/backend/internal/mcp/server/plugin_tools.go`
- `apps/backend/internal/mcp/server/plugin_tools_test.go`
- `apps/backend/internal/orchestrator/executor/executor_execute.go`
- `apps/backend/internal/task/service/quick_chat_sessions.go`
- `apps/backend/internal/mcp/server/server.go`
- `apps/backend/internal/mcp/profile/builtin_catalog.go`
- `apps/backend/internal/plugins/compiler.go`
- `apps/backend/internal/plugins/draft.go`
- `apps/backend/internal/plugins/draft_test.go`

## Dependencies

03-compiler.

## Risks

Workspace chat history may expose tool output even if List denies it.

## Parallelism

sequential

## Inputs

[Design](../../specs/plugins/system-design/chat-plugins.md) · REQ-PLUGINS-CHAT-002. See scenario inputs for the verification boundary.

## Results

Done. `DraftStore` persists private drafts and immutable revisions with replay receipts, stale-write conflicts, bounded caps and no path leakage. Authoring requires a bound execution stream, a private Home chat, workspace management, a sole active reader, an admin author and loopback-only local mode. MCP tools `create_home_card_kandev`, `check_home_card_kandev` and `list_home_cards_kandev` are listed only with `plugin-authoring`, relayed by local and remote streams, and checked again on every call. Covered by `TestDraftReplay*`, `TestAuthorTools*` and existing MCP catalog tests.
