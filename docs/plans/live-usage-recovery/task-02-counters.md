---
id: "02-counters"
specification_version: 1
title: "OpenCode cumulative spend across adapters"
status: pending
wave: 2
depends_on: ["01-acceptance"]
finishes_after: []
plan: plan.md
requirements:
  - REQ-COSTS-CONVERSATION-USAGE-005
acceptance_criteria:
  - AC-COSTS-CONVERSATION-USAGE-005.1
  - AC-COSTS-CONVERSATION-USAGE-005.2
system_design:
  - ../../specs/costs/system-design/conversation-usage.md
---

# Task 02: OpenCode cumulative spend across adapters

## Summary

Carry absolute OpenCode samples from ACP load and prompt paths to the accepted counter. Keep increments, typed tokens, amount presence and estimates distinct. Test provider replacement and genuine creation.

## In scope

- Restart adapter before 2 and 5, reopen DB, alternate sessions, replay with and without load frames and duplicate completion.
- Interleave 2,1,2 USD, late stale samples, new epoch, failed insert, absent and equal cost, non-USD, precision limits, occupancy only and ordinary prompt increments.

## Out of scope

No changes to Codex native selection or historical writes. Follow the isolation limits in [the plan](plan.md).

## Acceptance

- Replace 4964,18419,1976,937,21332,0 with 4964,13455,1976,937,0,0 once. Excess 26296 removed. For 0.26797612 then 0.34175721 expect 2679,738.
- No rebound charge, unknown interval gap, new counter isolated, explicit zero present, incremental amounts unchanged and occupancy unpriced.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_updates.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_session_transition.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/load_burst_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/new_session_usage_test.go",
    "apps/backend/internal/task/usage/writer_integration_test.go",
    "apps/backend/internal/task/repository/sqlite/usage_events.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/usage_test.go"
  ],
  "scenarios": [
    {
      "id": "counter",
      "owner": "02-counters",
      "ac": [
        "AC-COSTS-CONVERSATION-USAGE-005.1"
      ],
      "setup": "Create one thread with USD 0.49644, 1.84198, 2.03955, 2.13326, 2.13326, 2.13326",
      "action": "Restart adapter before 2 and 5, reopen DB, alternate sessions, replay with and without load frames and duplicate completion",
      "expected": "Replace 4964,18419,1976,937,21332,0 with 4964,13455,1976,937,0,0 once. Excess 26296 removed. For 0.26797612 then 0.34175721 expect 2679,738.",
      "check": "TestOpenCodeCounterRecovery via the Go command below. Retain sanitized test output and independent before/after state.",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "boundary",
      "owner": "02-counters",
      "ac": [
        "AC-COSTS-CONVERSATION-USAGE-005.2"
      ],
      "setup": "Seed unknown resume, fork, competing owners, valid predecessor and independent accounts",
      "action": "Interleave 2,1,2 USD, late stale samples, new epoch, failed insert, absent and equal cost, non-USD, precision limits, occupancy only and ordinary prompt increments",
      "expected": "No rebound charge, unknown interval gap, new counter isolated, explicit zero present, incremental amounts unchanged and occupancy unpriced.",
      "check": "TestWriter_EndToEnd_CounterBoundaries via the Go command below. Retain sanitized test output and independent before/after state.",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    }
  ]
}
```

## Verification

Run the two monetary sequences with replay enabled and disabled. Read back
each event and the final balance after restarting. Exercise creation and reset
through the session transition path. Keep lower-frame tests for legacy deltas
separate from OpenCode high-water behavior.

Use synthetic inputs only. Capture red then green and verify actual test discovery. Nonvisual checks inspect typed output and persisted state where applicable. Use KANDEV_TEST_POSTGRES_DSN only for a fresh disposable database.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 -v ./internal/agentctl/server/adapter/transport/acp ./internal/task/usage -run 'TestOpenCodeCounterRecovery|TestWriter_EndToEnd_CounterBoundaries|TestLoadSession|TestNewSession|TestResetSession_ConsumesEachCreationBaseline|TestUsageTracker|TestConsumeUsageDelta')
```

## Files likely touched

- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_updates.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_session_transition.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/load_burst_test.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/new_session_usage_test.go`
- `apps/backend/internal/task/usage/writer_integration_test.go`
- `apps/backend/internal/task/repository/sqlite/usage_events.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/usage_test.go`

## Dependencies

01-acceptance

## Risks

Double subtraction or treating resume as a new counter silently shifts spend.

## Parallelism

sequential

## Inputs

[Conversation usage](../../specs/costs/system-design/conversation-usage.md) and [fixture notes](plan.md#analysis-evidence). Include new implementation files in the manifest before verification.

## Results

- Carried absolute cumulative USD samples through ACP load and prompt completion into the durable counter checkpoint with per-thread counter keys, restored baselines and stale decrease gaps.
- `go test -trimpath -tags fts5 -count=1 -run 'TestOpenCodeCounterRecovery|TestWriter_EndToEnd_CounterBoundaries|TestLoadSession|TestNewSession|TestResetSession_ConsumesEachCreationBaseline|TestUsageTracker|TestConsumeUsage|TestFallbackUsage|TestExtractUsage' ./internal/agentctl/server/adapter/transport/acp ./internal/task/usage` passed; full ACP package passed.
- PostgreSQL counter cases were skipped locally without `KANDEV_TEST_POSTGRES_DSN`.
