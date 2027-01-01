---
id: "13-model-usage"
specification_version: 1
title: "Attribute model calls and estimate Codex spend"
status: done
wave: 10
depends_on: ["09-titles"]
plan: "plan.md"
requirements: ["REQ-COSTS-CONVERSATION-USAGE-008", "REQ-COSTS-TOKEN-USAGE-006"]
acceptance_criteria: ["AC-COSTS-CONVERSATION-USAGE-008.2", "AC-COSTS-CONVERSATION-USAGE-008.3", "AC-COSTS-TOKEN-USAGE-006.1", "AC-COSTS-TOKEN-USAGE-006.2", "AC-COSTS-TOKEN-USAGE-006.3", "AC-COSTS-TOKEN-USAGE-006.4"]
system_design: ["../../specs/costs/system-design/acp-v2-cost.md", "../../specs/costs/system-design/token-usage.md"]
---

# Attribute model calls and estimate Codex spend

## Summary

Collect live deltas, reload the ledger, replay a terminal batch, then disable intake and repeat.

## In scope

Apply the [independent runtime controls](plan.md#independent-runtime-controls). For an unknown agent version or an operator denial, ignore draft frames while preserving reported cost and context. Test both global and route-specific disable without a revert.

Run the [baseline](compatibility.md) and review every approved difference by fixture. Record the exact SDK SHA and normal backend CI result.

Prefer explicit models. For model-less Codex frames defer attribution to matching idle _meta.quota.model_usage[].model only. Ignore token_count there. Test malformed, multiple, absent, cross-turn and switched-model cases. Verify transcript parity over the observed interval separately for children and compaction.

Use the existing group C pin. Qualify intake per agent and version in group F. Group direct and child deltas by original turn and effective model. Test identical calls, retry idempotency, unknown model, switches, idle, resume, late children, compaction and out-of-order reported cost. Use the costs design arithmetic and scoped observation keys.

## Out of scope

Adding cumulativeUsage, inferring call counts from timestamps or repricing v1.

## Acceptance

- The unqualified and disabled paths ignore draft frames while preserving reported cost and context.
- A single valid matching Codex model can price one unswitched turn. Ambiguity leaves counts unpriced. Extra Claude internal spend alone creates no gap or synthetic usage.
- 140 tokens and 310 subcents estimated. Reported spend supersedes estimates once while preserving counts. No missed usage reconstruction, double pricing or draft processing when disabled.

## Scenarios

```json
{"version": 1, "inputs": ["apps/backend/go.mod", "apps/backend/go.sum", "apps/backend/internal/agentctl/server/adapter/transport/acpv2/prompt.go", "apps/backend/internal/agentctl/server/adapter/transport/acpv2/updates.go", "apps/backend/internal/agentctl/server/adapter/transport/acpv2/session.go", "apps/backend/internal/agentctl/server/adapter/transport/acpv2/turn.go", "apps/backend/internal/orchestrator/event_handlers_streaming.go", "apps/backend/internal/task/usage/build.go", "apps/backend/internal/task/usage/writer_integration_test.go", "apps/backend/internal/agentctl/server/adapter/transport/acpv2/settings.go", "apps/backend/internal/agentctl/server/adapter/transport/acpv2/token_usage_test.go", "apps/backend/internal/task/usage/validate.go", "apps/backend/internal/task/usage/build_test.go", "apps/backend/internal/task/repository/sqlite/repository_usage_test.go", "docs/plans/acp-schema-upgrade/audit.md"], "scenarios": [{"id": "model-usage", "ac": ["AC-COSTS-CONVERSATION-USAGE-008.2", "AC-COSTS-CONVERSATION-USAGE-008.3", "AC-COSTS-TOKEN-USAGE-006.1", "AC-COSTS-TOKEN-USAGE-006.2", "AC-COSTS-TOKEN-USAGE-006.3", "AC-COSTS-TOKEN-USAGE-006.4"], "owner": "13-model-usage", "setup": "100 input including 30 reads and 10 writes, 40 output including 8 thought, with synthetic rates from the token design. Include scoped Claude counters with direct and child tokens. A known Codex switch mid-turn, a clean switch between turns and a Claude sample with extra internal Haiku spend. Repeat with an unqualified version and an explicit operational disable.", "action": "Collect live deltas, reload the ledger, replay a terminal batch, then disable intake and repeat.", "expected": "140 tokens and 310 subcents estimated. Reported spend supersedes estimates once while preserving counts. No missed usage reconstruction, double pricing or draft processing when disabled. A single valid matching Codex model can price one unswitched turn. Ambiguity leaves counts unpriced. Extra Claude internal spend alone creates no gap or synthetic usage. Disabled paths ignore draft frames while preserving reported cost and context.", "check": "(cd apps/backend && go test -trimpath -race ./internal/agentctl/server/adapter/transport/acpv2 ./internal/task/usage ./internal/task/repository/sqlite ./internal/orchestrator -run \"Usage|Cost|Counter|Terminal\")\n(cd apps/backend && go test -trimpath -race ./internal/agentctl/server/acp ./internal/agentctl/server/utility ./internal/agentctl/server/adapter/transport/acp)\n(cd apps/backend && GOWORK=off go test -trimpath -count=1 -race ./internal/agent/registry ./internal/agent/runtime/lifecycle ./internal/agentctl/server/acp ./internal/agentctl/server/process ./internal/agentctl/server/adapter/transport/acp ./internal/agentctl/server/adapter/transport/acpv2 ./internal/agentctl/server/adapter/transport/compatibility ./internal/agentctl/server/utility -run \"ACPCompatibility|LegacyRestart|ACPPreviewProcessPeer|ExtensionNotification|AuthStatusNotification|ReplayFixture|Backpressure|Usage\")", "surfaces": []}]}
```

## Verification

Run from the Kandev root. Confirm the named regression runs before recording the result.

```bash
(cd apps/backend && go test -trimpath -race ./internal/agentctl/server/adapter/transport/acpv2 ./internal/task/usage ./internal/task/repository/sqlite ./internal/orchestrator -run "Usage|Cost|Counter|Terminal")
(cd apps/backend && go test -trimpath -race ./internal/agentctl/server/acp ./internal/agentctl/server/utility ./internal/agentctl/server/adapter/transport/acp)
(cd apps/backend && GOWORK=off go test -trimpath -count=1 -race ./internal/agent/registry ./internal/agent/runtime/lifecycle ./internal/agentctl/server/acp ./internal/agentctl/server/process ./internal/agentctl/server/adapter/transport/acp ./internal/agentctl/server/adapter/transport/acpv2 ./internal/agentctl/server/adapter/transport/compatibility ./internal/agentctl/server/utility -run "ACPCompatibility|LegacyRestart|ACPPreviewProcessPeer|ExtensionNotification|AuthStatusNotification|ReplayFixture|Backpressure|Usage")
```

## Files likely touched

- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/prompt.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/updates.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/session.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/turn.go`
- `apps/backend/internal/orchestrator/event_handlers_streaming.go`
- `apps/backend/internal/task/usage/build.go`
- `apps/backend/internal/task/usage/writer_integration_test.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/settings.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/token_usage_test.go`
- `apps/backend/internal/task/usage/validate.go`
- `apps/backend/internal/task/usage/build_test.go`
- `apps/backend/internal/task/repository/sqlite/repository_usage_test.go`

## Dependencies

Kandev PR, group F. Requires 09-titles.

## Risks

Disable intake without reverting the PR. Keep reported accounting. Escalate to whole-PR rollback if needed.

## Inputs

See [delivery and rollback](plan.md#delivery-and-rollback) and the [audit](audit.md). Record the exact external SDK revision with verification evidence.

## Results

Intake is qualified by adapter ID and minimum version, with an operator denial. Review found double counting, reports lost outside a prompt, and wrong pricing after a model change, including for a report that arrives as the next prompt starts. Accounting now separates cached input and reasoning, keeps reports per turn, and leaves ambiguous models unpriced.

PR review added these limits:

- Reports with no proven owner are left out: idle work, and a child of an earlier turn. No separate late observation is published for such a child.
- Model-less child counts stay unpriced, because state metadata names only the root model.
- Claude turns that arrive without cost are not estimated, because a later cumulative amount covers them. The same applies to any session that has reported cost.
- A session that is estimated first and reports cost only later can still count the overlap twice. The pinned Codex adapter was not observed to report cost.
