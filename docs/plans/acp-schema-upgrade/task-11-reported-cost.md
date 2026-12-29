---
id: "11-reported-cost"
specification_version: 1
title: "Record reported cost on v2 terminal events"
status: done
wave: 6
depends_on: ["02-context-state", "04-v1-adoption", "06-preview-adoption"]
plan: "plan.md"
requirements: ["REQ-COSTS-CONVERSATION-USAGE-008"]
acceptance_criteria: ["AC-COSTS-CONVERSATION-USAGE-008.1", "AC-COSTS-CONVERSATION-USAGE-008.2", "AC-COSTS-CONVERSATION-USAGE-008.3"]
system_design: ["../../specs/costs/system-design/acp-v2-cost.md"]
---

# Record reported cost on v2 terminal events

## Summary

Commit and abort staged resumes and repeat terminal delivery through the real writer.

## In scope

Run immediately after the combined group C adoption. Reopen the database and resume the same native identity in a new process with no cost in replay. Pass the restored start mode to advanceExistingUsageCounterTx. Do not initialize a new counter from that first live sample. Exercise a higher and lower replay baseline, missing row, unobserved row, unresolved interrupted candidate and failed attachment.

Share v1 identity, counter and baseline rules. Populate terminal usage for normal, synthetic, failed and cancelled turns. Handle unsolicited work, idle cost, descendants, replacement, gaps and stale generations. Preserve counts independently of spend.

## Out of scope

Draft consumption belongs to 12 and 13.

## Acceptance

- Preserve the USD 0.004860 difference before precision conversion. Missing row plus no baseline yields a gap. Existing interruption and decrease guards remain active.
- Only USD 0.15 is added in the valid case. No replay, child or duplicate charge. Gaps remain unpriced and replacement never inherits a counter.

## Scenarios

```json
{"version": 1, "inputs": ["apps/backend/internal/agentctl/server/adapter/transport/acpv2/prompt.go", "apps/backend/internal/agentctl/server/adapter/transport/acpv2/updates.go", "apps/backend/internal/agentctl/server/adapter/transport/acpv2/session.go", "apps/backend/internal/agentctl/server/adapter/transport/acpv2/turn.go", "apps/backend/internal/orchestrator/event_handlers_streaming.go", "apps/backend/internal/task/usage/build.go", "apps/backend/internal/task/usage/writer_integration_test.go", "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt_usage.go", "apps/backend/internal/agentctl/server/adapter/transport/shared/usage_identity.go", "apps/backend/internal/task/repository/sqlite/repository_usage.go", "apps/backend/internal/agentctl/server/adapter/transport/acpv2/accounting_regression_test.go", "docs/plans/acp-schema-upgrade/audit.md", "apps/backend/internal/task/repository/sqlite/usage_events_acceptance.go", "apps/backend/internal/task/repository/sqlite/repository_usage_test.go"], "scenarios": [{"id": "reported-cost", "ac": ["AC-COSTS-CONVERSATION-USAGE-008.1", "AC-COSTS-CONVERSATION-USAGE-008.2", "AC-COSTS-CONVERSATION-USAGE-008.3"], "owner": "11-reported-cost", "setup": "A replay baseline of USD 1.20, a live amount of 1.35, a child cost and duplicate terminal. Include explicit zero, omitted, cleared, invalid, decreasing and non-USD samples. Stored USD 0.093245, no replay cost, live USD 0.098105.", "action": "Commit and abort staged resumes and repeat terminal delivery through the real writer.", "expected": "Only USD 0.15 is added in the valid case. No replay, child or duplicate charge. Gaps remain unpriced and replacement never inherits a counter. Preserve the USD 0.004860 difference before precision conversion. Missing row plus no baseline yields a gap. Existing interruption and decrease guards remain active.", "check": "(cd apps/backend && go test -trimpath -race ./internal/agentctl/server/adapter/transport/acpv2 ./internal/task/usage ./internal/task/repository/sqlite ./internal/orchestrator -run \"Usage|Cost|Counter|Terminal\")", "surfaces": []}]}
```

## Verification

Run from the Kandev root. Confirm the named regression runs before recording the result.

```bash
(cd apps/backend && go test -trimpath -race ./internal/agentctl/server/adapter/transport/acpv2 ./internal/task/usage ./internal/task/repository/sqlite ./internal/orchestrator -run "Usage|Cost|Counter|Terminal")
```

## Files likely touched

- `apps/backend/internal/task/repository/sqlite/repository_usage_test.go`
- `apps/backend/internal/task/repository/sqlite/usage_events_acceptance.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/prompt.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/updates.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/session.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/turn.go`
- `apps/backend/internal/orchestrator/event_handlers_streaming.go`
- `apps/backend/internal/task/usage/build.go`
- `apps/backend/internal/task/usage/writer_integration_test.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt_usage.go`
- `apps/backend/internal/agentctl/server/adapter/transport/shared/usage_identity.go`
- `apps/backend/internal/task/repository/sqlite/repository_usage.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/accounting_regression_test.go`

## Dependencies

Kandev PR, group D. Requires 02-context-state, 04-v1-adoption, 06-preview-adoption.

## Risks

Preserve durable evidence and verify old-reader compatibility in H. Follow the whole-PR rollback procedure.

## Inputs

See [delivery and rollback](plan.md#delivery-and-rollback) and the [audit](audit.md). Record the exact external SDK revision with verification evidence.

## Results

Terminal events carry reported cost. Review found lost cost on agent-started turns and a non-USD amount that kept the previous value. Both are fixed: the turn settles with its usage, and a non-USD report marks a gap. The resume case records only the difference.
