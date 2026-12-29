---
id: "06-preview-adoption"
specification_version: 1
title: "Adopt beta.9 with safe notification handling"
status: done
wave: 5
depends_on: ["17-v1-accounting", "12-draft-wire"]
plan: "plan.md"
requirements: ["REQ-AGENTS-ACP-V2-005", "REQ-AGENTS-SESSION-AUTHENTICATION-002", "REQ-AGENTS-SESSION-AUTHENTICATION-001"]
acceptance_criteria: ["AC-AGENTS-ACP-V2-005.2", "AC-AGENTS-ACP-V2-005.4", "AC-AGENTS-SESSION-AUTHENTICATION-002.1", "AC-AGENTS-SESSION-AUTHENTICATION-002.2", "AC-AGENTS-SESSION-AUTHENTICATION-001.5"]
system_design: ["../../specs/agents/system-design/acp-v2-preview.md", "../../specs/agents/system-design/session-authentication-recovery.md"]
---

# Adopt beta.9 with safe notification handling

## Summary

Connect, resume, retry and close each session.

## In scope

Run the [baseline](compatibility.md) and review every approved difference by fixture. Record the exact SDK SHA and normal backend CI result.

Use the group C candidate pin. Rerun the original compatibility baseline and order 17 tests. After qualification only the final merged SDK revision and its checksums may change. Keep the auth filter unless equivalent handling is proven in group C. Cover repeats, early and malformed advisories, strict replies, prompt retries, failed replay, v1 fallback and request ordering.

## Out of scope

Changing provider recovery policy.

## Acceptance

- No recovery or account logging from advisories. Requests remain visible, replay stays ordered and no cleanup sends deletion or tool cancellation.

## Scenarios

```json
{"version": 1, "inputs": ["apps/backend/go.mod", "apps/backend/go.sum", "apps/backend/internal/agentctl/server/adapter/transport/acpv2/update_order.go", "apps/backend/internal/agentctl/server/adapter/transport/acpv2/updates.go", "apps/backend/cmd/mock-agent/acp_preview.go", "docs/plans/acp-schema-upgrade/audit.md"], "scenarios": [{"id": "preview-adoption", "ac": ["AC-AGENTS-ACP-V2-005.2", "AC-AGENTS-ACP-V2-005.4", "AC-AGENTS-SESSION-AUTHENTICATION-002.1", "AC-AGENTS-SESSION-AUTHENTICATION-002.2", "AC-AGENTS-SESSION-AUTHENTICATION-001.5"], "owner": "06-preview-adoption", "setup": "Mock beta.1, beta.9 and legacy peers, including a request using the advisory name.", "action": "Connect, resume, retry and close each session.", "expected": "No recovery or account logging from advisories. Requests remain visible, replay stays ordered and no cleanup sends deletion or tool cancellation.", "check": "(cd apps/backend && go test -trimpath -race ./internal/agentctl/server/adapter/transport/acpv2)\n(cd apps/backend && go test -trimpath ./cmd/mock-agent)\n(cd apps/backend && GOWORK=off go test -trimpath -count=1 -race ./internal/agent/registry ./internal/agent/runtime/lifecycle ./internal/agentctl/server/acp ./internal/agentctl/server/process ./internal/agentctl/server/adapter/transport/acp ./internal/agentctl/server/adapter/transport/acpv2 ./internal/agentctl/server/adapter/transport/compatibility ./internal/agentctl/server/utility -run \"ACPCompatibility|LegacyRestart|ACPPreviewProcessPeer|ExtensionNotification|AuthStatusNotification|ReplayFixture|Backpressure|Usage\")", "surfaces": []}]}
```

## Verification

Run from the Kandev root. Confirm the named regression runs before recording the result.

```bash
(cd apps/backend && go test -trimpath -race ./internal/agentctl/server/adapter/transport/acpv2)
(cd apps/backend && go test -trimpath ./cmd/mock-agent)
(cd apps/backend && GOWORK=off go test -trimpath -count=1 -race ./internal/agent/registry ./internal/agent/runtime/lifecycle ./internal/agentctl/server/acp ./internal/agentctl/server/process ./internal/agentctl/server/adapter/transport/acp ./internal/agentctl/server/adapter/transport/acpv2 ./internal/agentctl/server/adapter/transport/compatibility ./internal/agentctl/server/utility -run "ACPCompatibility|LegacyRestart|ACPPreviewProcessPeer|ExtensionNotification|AuthStatusNotification|ReplayFixture|Backpressure|Usage")
```

## Files likely touched

- `apps/backend/go.mod`
- `apps/backend/go.sum`
- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/update_order.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/updates.go`
- `apps/backend/cmd/mock-agent/acp_preview.go`

## Dependencies

Kandev PR, group C. Requires 17-v1-accounting, 12-draft-wire. Review 02, 04 and 06 as one buildable adoption group. Share a single S4 candidate pin and run all three check sets before D.

## Risks

Removing the guard too early could suppress a later request.

## Inputs

See [delivery and rollback](plan.md#delivery-and-rollback) and the [audit](audit.md). Record the exact external SDK revision with verification evidence.

## Results

The baseline approves one v2 case, `v2-session-state`. The other nine v2 cases match the original pin.
