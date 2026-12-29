---
id: "02-context-state"
specification_version: 1
title: "Carry usage through replay and reload"
status: done
wave: 5
depends_on: ["17-v1-accounting", "12-draft-wire"]
plan: "plan.md"
requirements: ["REQ-AGENTS-ACP-V2-005"]
acceptance_criteria: ["AC-AGENTS-ACP-V2-005.1", "AC-AGENTS-ACP-V2-005.2", "AC-AGENTS-ACP-V2-005.3"]
system_design: ["../../specs/agents/system-design/acp-v2-preview.md"]
---

# Carry usage through replay and reload

## Summary

Commit replay then apply used=20, zero, null and capacity clear. Repeat with failed attachment and reload the chat.

## In scope

Run the [baseline](compatibility.md) and review every approved difference by fixture. Record the exact SDK SHA and normal backend CI result.

Use the group C candidate pin. Rerun the original compatibility baseline and order 17 tests. After qualification only the final merged SDK revision and its checksums may change. Test serialization, lifecycle, watcher, generation-safe persistence, broadcast, web hydration and display separately. Merge cost independently of count presence in staged and live snapshots. Stage per session, publish once at commit before queued live updates and discard failed staging. Preserve legacy inference for unrelated sources.

## Out of scope

Changes to other providers. Keep cost state available to 11 regardless of context capacity.

## Acceptance

- 20/100 follows one replay snapshot. Failure leaves active state intact. Zero remains known in data. Clears survive reload without stale values or catalog fallback.

## ASCII UI preview

Desktop and phone retain the existing context ring.

```text
Measured   20%   20 of 100 tokens
Pending     —%    — of 100 tokens
```

Hide the ring when capacity is unknown.

## Scenarios

```json
{"version": 1, "inputs": ["apps/backend/go.mod", "apps/backend/go.sum", "apps/backend/internal/agentctl/server/adapter/transport/acpv2/updates.go", "apps/backend/internal/agentctl/server/adapter/transport/acpv2/session.go", "apps/backend/internal/agentctl/server/adapter/transport/acpv2/update_order.go", "apps/backend/internal/agentctl/server/adapter/transport/acpv2/accounting_regression_test.go", "apps/backend/internal/agentctl/types/streams/agent.go", "apps/backend/internal/agent/runtime/lifecycle/events.go", "apps/backend/internal/agent/runtime/lifecycle/event_types.go", "apps/backend/internal/agent/runtime/lifecycle/manager_events.go", "apps/backend/internal/agent/runtime/lifecycle/events_context_window_test.go", "apps/backend/internal/orchestrator/watcher/watcher.go", "apps/backend/internal/orchestrator/watcher/context_window_test.go", "apps/backend/internal/orchestrator/event_handlers_context_permission.go", "apps/backend/internal/orchestrator/context_window_budget_test.go", "apps/web/hooks/domains/session/use-session-context-window.ts", "apps/web/hooks/domains/session/use-session-context-window.test.ts", "apps/web/components/task/chat/token-usage-display.test.tsx", "docs/plans/acp-schema-upgrade/audit.md"], "scenarios": [{"id": "context-state", "ac": ["AC-AGENTS-ACP-V2-005.1", "AC-AGENTS-ACP-V2-005.2", "AC-AGENTS-ACP-V2-005.3"], "owner": "02-context-state", "setup": "An active parent, a child and a resumed session with a replayed 12/100 sample.", "action": "Commit replay then apply used=20, zero, null and capacity clear. Repeat with failed attachment and reload the chat.", "expected": "20/100 follows one replay snapshot. Failure leaves active state intact. Zero remains known in data. Clears survive reload without stale values or catalog fallback.", "check": "(cd apps/backend && go test -trimpath -race ./internal/agentctl/server/adapter/transport/acpv2)\n(cd apps/backend && go test -trimpath -race ./internal/agentctl/types/streams ./internal/agent/runtime/lifecycle ./internal/orchestrator/watcher ./internal/orchestrator -run \"ContextWindow|UsagePatch\")\n(cd apps/web && pnpm exec vitest run hooks/domains/session/use-session-context-window.test.ts components/task/chat/token-usage-display.test.tsx)\n(cd apps/backend && GOWORK=off go test -trimpath -count=1 -race ./internal/agent/registry ./internal/agent/runtime/lifecycle ./internal/agentctl/server/acp ./internal/agentctl/server/process ./internal/agentctl/server/adapter/transport/acp ./internal/agentctl/server/adapter/transport/acpv2 ./internal/agentctl/server/adapter/transport/compatibility ./internal/agentctl/server/utility -run \"ACPCompatibility|LegacyRestart|ACPPreviewProcessPeer|ExtensionNotification|AuthStatusNotification|ReplayFixture|Backpressure|Usage\")", "surfaces": ["desktop", "phone"]}]}
```

## Verification

Run from the Kandev root. Confirm the named regression runs before recording the result.

```bash
(cd apps/backend && go test -trimpath -race ./internal/agentctl/server/adapter/transport/acpv2)
(cd apps/backend && go test -trimpath -race ./internal/agentctl/types/streams ./internal/agent/runtime/lifecycle ./internal/orchestrator/watcher ./internal/orchestrator -run "ContextWindow|UsagePatch")
(cd apps/web && pnpm exec vitest run hooks/domains/session/use-session-context-window.test.ts components/task/chat/token-usage-display.test.tsx)
(cd apps/backend && GOWORK=off go test -trimpath -count=1 -race ./internal/agent/registry ./internal/agent/runtime/lifecycle ./internal/agentctl/server/acp ./internal/agentctl/server/process ./internal/agentctl/server/adapter/transport/acp ./internal/agentctl/server/adapter/transport/acpv2 ./internal/agentctl/server/adapter/transport/compatibility ./internal/agentctl/server/utility -run "ACPCompatibility|LegacyRestart|ACPPreviewProcessPeer|ExtensionNotification|AuthStatusNotification|ReplayFixture|Backpressure|Usage")
```

## Files likely touched

- `apps/backend/go.mod`
- `apps/backend/go.sum`
- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/updates.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/session.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/update_order.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/accounting_regression_test.go`
- `apps/backend/internal/agentctl/types/streams/agent.go`
- `apps/backend/internal/agent/runtime/lifecycle/events.go`
- `apps/backend/internal/agent/runtime/lifecycle/event_types.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_events.go`
- `apps/backend/internal/agent/runtime/lifecycle/events_context_window_test.go`
- `apps/backend/internal/orchestrator/watcher/watcher.go`
- `apps/backend/internal/orchestrator/watcher/context_window_test.go`
- `apps/backend/internal/orchestrator/event_handlers_context_permission.go`
- `apps/backend/internal/orchestrator/context_window_budget_test.go`
- `apps/web/hooks/domains/session/use-session-context-window.ts`
- `apps/web/hooks/domains/session/use-session-context-window.test.ts`
- `apps/web/components/task/chat/token-usage-display.test.tsx`

## Dependencies

Kandev PR, group C. Requires 17-v1-accounting, 12-draft-wire. Review 02, 04 and 06 as one buildable adoption group. Share a single S4 candidate pin and run all three check sets before D.

## Risks

A dropped clear leaves old usage visible. Test the next ordered request too.

## Inputs

See [delivery and rollback](plan.md#delivery-and-rollback) and the [audit](audit.md). Record the exact external SDK revision with verification evidence.

## Results

Presence state reaches storage, clients and the context ring. Review found that `used_unknown` was discarded before persistence. It now replaces the visible reading and keeps the last native value as the compaction baseline. Tests cover SQLite, PostgreSQL 17, the handler path and the web display.
