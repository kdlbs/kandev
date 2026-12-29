---
id: "04-v1-adoption"
specification_version: 1
title: "Adopt v1 without breaking task or utility clients"
status: done
wave: 5
depends_on: ["17-v1-accounting", "12-draft-wire"]
plan: "plan.md"
requirements: ["REQ-AGENTS-ACP-SESSION-EVENTS-010", "REQ-AGENTS-SESSION-AUTHENTICATION-002", "REQ-AGENTS-SESSION-AUTHENTICATION-001"]
acceptance_criteria: ["AC-AGENTS-ACP-SESSION-EVENTS-010.1", "AC-AGENTS-SESSION-AUTHENTICATION-002.1", "AC-AGENTS-SESSION-AUTHENTICATION-002.2", "AC-AGENTS-SESSION-AUTHENTICATION-001.5"]
system_design: ["../../specs/agents/system-design/acp-session-events.md", "../../specs/agents/system-design/session-authentication-recovery.md"]
---

# Adopt v1 without breaking task or utility clients

## Summary

Run all three connection paths through auth and session fixtures.

## In scope

Run the [baseline](compatibility.md) and review every approved difference by fixture. Record the exact SDK SHA and normal backend CI result.

Use the group C candidate pin. Rerun the original compatibility baseline and order 17 tests. After qualification only the final merged SDK revision and its checksums may change. Cover task session, utility inference and utility probe. Inspect sanitized diagnostics. Repeat 17 through the pinned writer, including Antigravity and OpenCode top-level usage and Grok result metadata. Exercise old models and prompt totals, plan paths and removal, session references, system prompts and subagent updates.

## Out of scope

Auth persistence, polling and recovery UI.

## Acceptance

- No account data or method-not-found advisory log. Requests receive responses, typed recovery still works, totals count once and references grant no control.

## Scenarios

```json
{"version": 1, "inputs": ["apps/backend/go.mod", "apps/backend/go.sum", "apps/backend/internal/agentctl/server/acp/connection.go", "apps/backend/internal/agentctl/server/acp/connection_test.go", "apps/backend/internal/agentctl/server/utility/acp_executor.go", "apps/backend/internal/agentctl/server/utility/acp_executor_test.go", "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_updates.go", "apps/backend/internal/agentctl/server/adapter/transport/acp/meta_convert.go", "docs/plans/acp-schema-upgrade/audit.md"], "scenarios": [{"id": "v1-adoption", "ac": ["AC-AGENTS-ACP-SESSION-EVENTS-010.1", "AC-AGENTS-SESSION-AUTHENTICATION-002.1", "AC-AGENTS-SESSION-AUTHENTICATION-002.2", "AC-AGENTS-SESSION-AUTHENTICATION-001.5"], "owner": "04-v1-adoption", "setup": "Legacy and current v1 peers with pre-initialize advisories, repeats and same-name requests.", "action": "Run all three connection paths through auth and session fixtures.", "expected": "No account data or method-not-found advisory log. Requests receive responses, typed recovery still works, totals count once and references grant no control.", "check": "(cd apps/backend && go test -trimpath -race ./internal/agentctl/server/acp ./internal/agentctl/server/utility ./internal/agentctl/server/adapter/transport/acp)\n(cd apps/backend && GOWORK=off go test -trimpath -count=1 -race ./internal/agent/registry ./internal/agent/runtime/lifecycle ./internal/agentctl/server/acp ./internal/agentctl/server/process ./internal/agentctl/server/adapter/transport/acp ./internal/agentctl/server/adapter/transport/acpv2 ./internal/agentctl/server/adapter/transport/compatibility ./internal/agentctl/server/utility -run \"ACPCompatibility|LegacyRestart|ACPPreviewProcessPeer|ExtensionNotification|AuthStatusNotification|ReplayFixture|Backpressure|Usage\")\n(cd apps/backend && go test -trimpath -race ./internal/agentctl/server/adapter/transport/acp ./internal/task/usage ./internal/task/repository/sqlite -run \"Grok|Antigravity|OpenCode|Usage|Cost\")", "surfaces": []}]}
```

## Verification

Run from the Kandev root. Confirm the named regression runs before recording the result.

```bash
(cd apps/backend && go test -trimpath -race ./internal/agentctl/server/acp ./internal/agentctl/server/utility ./internal/agentctl/server/adapter/transport/acp)
(cd apps/backend && GOWORK=off go test -trimpath -count=1 -race ./internal/agent/registry ./internal/agent/runtime/lifecycle ./internal/agentctl/server/acp ./internal/agentctl/server/process ./internal/agentctl/server/adapter/transport/acp ./internal/agentctl/server/adapter/transport/acpv2 ./internal/agentctl/server/adapter/transport/compatibility ./internal/agentctl/server/utility -run "ACPCompatibility|LegacyRestart|ACPPreviewProcessPeer|ExtensionNotification|AuthStatusNotification|ReplayFixture|Backpressure|Usage")
(cd apps/backend && go test -trimpath -race ./internal/agentctl/server/adapter/transport/acp ./internal/task/usage ./internal/task/repository/sqlite -run "Grok|Antigravity|OpenCode|Usage|Cost")
```

## Files likely touched

- `apps/backend/go.mod`
- `apps/backend/go.sum`
- `apps/backend/internal/agentctl/server/acp/connection.go`
- `apps/backend/internal/agentctl/server/acp/connection_test.go`
- `apps/backend/internal/agentctl/server/utility/acp_executor.go`
- `apps/backend/internal/agentctl/server/utility/acp_executor_test.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_updates.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/meta_convert.go`

## Dependencies

Kandev PR, group C. Requires 17-v1-accounting, 12-draft-wire. Review 02, 04 and 06 as one buildable adoption group. Share a single S4 candidate pin and run all three check sets before D.

## Risks

A new event may be silently dropped by an old adapter.

## Inputs

See [delivery and rollback](plan.md#delivery-and-rollback) and the [audit](audit.md). Record the exact external SDK revision with verification evidence.

## Results

The pin moved to SDK `d8f5fe14e6fd`. The [baseline](compatibility.md#recorded-baseline) shows no unapproved v1 difference. `ErrPeerDisconnected` and the byte budget are tested through the real client.
