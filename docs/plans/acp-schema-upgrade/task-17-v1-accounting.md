---
id: "17-v1-accounting"
specification_version: 1
title: "Verify v1 token accounting by provider"
status: done
wave: 2
depends_on: ["18-compatibility"]
plan: "plan.md"
requirements: ["REQ-COSTS-TOKEN-USAGE-007"]
acceptance_criteria: ["AC-COSTS-TOKEN-USAGE-007.1", "AC-COSTS-TOKEN-USAGE-007.2"]
system_design: ["../../specs/costs/system-design/token-usage.md"]
---

# Verify v1 token accounting by provider

## Summary

Check the complete conversion and pricing path for the three v1 providers. Correct only proven mismatches and keep source provenance.

## In scope

Run the [baseline](compatibility.md) and review every approved difference by fixture. Record the exact SDK SHA and normal backend CI result.

Reproduce wire-to-ledger behavior with synthetic v1 responses before changing dialects. Preserve typed and metadata-only paths, distinguish missing cost from explicit zero and ensure no generic subtraction affects other providers. Verify the rate inputs as well as rollups.

## Out of scope

New v1 draft negotiation, historical rewrites and a second displayed price.

## Acceptance

- Grok totals 18,870 and prices 16,254 ordinary input plus 2,560 cached and 56 output. Antigravity totals 11,606 and prices 59 output once. OpenCode preserves explicit zero without an added estimate.

## Scenarios

```json
{"version": 1, "inputs": ["apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_grok.go", "apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_grok_test.go", "apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_antigravity.go", "apps/backend/internal/agentctl/server/adapter/transport/acp/antigravity_usage_test.go", "apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_opencode.go", "apps/backend/internal/agentctl/server/adapter/transport/acp/meta_convert.go", "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt_usage.go", "apps/backend/internal/agentctl/server/adapter/transport/acp/usage_test.go", "apps/backend/internal/task/usage/build_test.go", "apps/backend/internal/task/usage/writer_integration_test.go", "docs/plans/acp-schema-upgrade/audit.md"], "scenarios": [{"id": "v1-accounting", "ac": ["AC-COSTS-TOKEN-USAGE-007.1", "AC-COSTS-TOKEN-USAGE-007.2"], "owner": "17-v1-accounting", "setup": "Grok metadata-only model and inclusive cache, Antigravity inclusive reasoning plus a disjoint legacy fixture, OpenCode disjoint parts with USD zero and missing USD controls.", "action": "Check the complete conversion and pricing path for the three v1 providers. Correct only proven mismatches and keep source provenance.", "expected": "Grok totals 18,870 and prices 16,254 ordinary input plus 2,560 cached and 56 output. Antigravity totals 11,606 and prices 59 output once. OpenCode preserves explicit zero without an added estimate.", "check": "(cd apps/backend && go test -trimpath -race ./internal/agentctl/server/adapter/transport/acp ./internal/task/usage ./internal/task/repository/sqlite -run \"Writer|Grok|Antigravity|OpenCode|Usage|Cost\")\n(cd apps/backend && GOWORK=off go test -trimpath -count=1 -race ./internal/agent/registry ./internal/agent/runtime/lifecycle ./internal/agentctl/server/acp ./internal/agentctl/server/process ./internal/agentctl/server/adapter/transport/acp ./internal/agentctl/server/adapter/transport/acpv2 ./internal/agentctl/server/adapter/transport/compatibility ./internal/agentctl/server/utility -run \"ACPCompatibility|LegacyRestart|ACPPreviewProcessPeer|ExtensionNotification|AuthStatusNotification|ReplayFixture|Backpressure|Usage\")", "surfaces": []}]}
```

## Verification

Run from the Kandev root. Confirm the named regression runs before recording the result.

```bash
(cd apps/backend && go test -trimpath -race ./internal/agentctl/server/adapter/transport/acp ./internal/task/usage ./internal/task/repository/sqlite -run "Writer|Grok|Antigravity|OpenCode|Usage|Cost")
(cd apps/backend && GOWORK=off go test -trimpath -count=1 -race ./internal/agent/registry ./internal/agent/runtime/lifecycle ./internal/agentctl/server/acp ./internal/agentctl/server/process ./internal/agentctl/server/adapter/transport/acp ./internal/agentctl/server/adapter/transport/acpv2 ./internal/agentctl/server/adapter/transport/compatibility ./internal/agentctl/server/utility -run "ACPCompatibility|LegacyRestart|ACPPreviewProcessPeer|ExtensionNotification|AuthStatusNotification|ReplayFixture|Backpressure|Usage")
```

## Files likely touched

- `apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_grok.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_grok_test.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_antigravity.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/antigravity_usage_test.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_opencode.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/meta_convert.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt_usage.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/usage_test.go`
- `apps/backend/internal/task/usage/build_test.go`
- `apps/backend/internal/task/usage/writer_integration_test.go`

## Dependencies

Kandev PR, group B. Requires 18-compatibility.

## Risks

Raw samples do not prove persisted errors. Test all dialect fixes before changing the SDK pin. Never rewrite historical rows.

## Inputs

See [delivery and rollback](plan.md#delivery-and-rollback) and the [audit](audit.md). Record the exact external SDK revision with verification evidence.

## Results

The approved cases are `v1-usage-grok` and `v1-usage-antigravity`. Review found that Grok reasoning was added on top of output. The reported total now decides whether cache and reasoning are already included. OpenCode output is unchanged, including its explicit zero.

Evidence: the adapter, writer, SQLite usage and compatibility tests pass on SDK `d8f5fe14e6fd`. Backend CI results are on the PR.
