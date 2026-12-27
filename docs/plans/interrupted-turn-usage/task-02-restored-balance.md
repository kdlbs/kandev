---
id: "02-restored-balance"
specification_version: 1
title: "Recover cost from the restored balance"
status: in_progress
wave: 2
depends_on: ["01-failed-terminal"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-COSTS-CONVERSATION-USAGE-007
acceptance_criteria:
  - AC-COSTS-CONVERSATION-USAGE-007.1
  - AC-COSTS-CONVERSATION-USAGE-007.2
  - AC-COSTS-CONVERSATION-USAGE-007.3
system_design:
  - ../../specs/costs/system-design/interrupted-turn-usage.md
---

# Task 02: Recover cost from the restored balance

## Summary

Detect spend between the recorded high water and a proved start. Record it for the one interrupted turn, or leave an explicit gap.

## In scope

- Consumed reading as the next in-process baseline.
- Candidate selection, recovered row and gap receipt in the acceptance transaction.
- Late terminal, retry and concurrent acceptance.

## Out of scope

- Schema changes.
- Repair of historical rows.

## Acceptance

- The probe sequence records 1000, 4000 and 1000 for turns 1, 2 and 3.
- Two candidates, no candidate or no predecessor record a gap and no invented amount.
- With an observed counter and restored start but no baseline, a candidate causes an `unknown_counter_interval` gap; with no candidate, the current cumulative delta keeps the existing charge behavior.
- Retry, a late terminal and concurrent acceptance leave the total at 6000. A failed insert rolls back the full decision.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_updates.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/opencode_counter_recovery_test.go",
    "apps/backend/internal/task/repository/sqlite/usage_events_acceptance.go",
    "apps/backend/internal/task/repository/sqlite/usage_interrupted_recovery.go",
    "apps/backend/internal/task/repository/sqlite/usage_interrupted_recovery_test.go",
    "apps/backend/internal/task/repository/sqlite/usage_interrupted_recovery_postgres_test.go",
    "apps/backend/internal/task/models/usage_event.go",
    "apps/backend/internal/task/usage/writer_integration_test.go"
  ],
  "scenarios": [
    {
      "id": "restored-recovery",
      "ac": [
        "AC-COSTS-CONVERSATION-USAGE-007.1",
        "AC-COSTS-CONVERSATION-USAGE-007.2"
      ],
      "owner": "02-restored-balance",
      "setup": "turn 1 accepted at 1000 and turn 2 ended without usage",
      "action": "accept turn 3 with baseline 5000 and end 6000, retry, then deliver the late turn 2 terminal",
      "expected": "rows of 1000, 4000 and 1000, turn 2 partial, one Office obligation per row, late tokens at zero cost",
      "check": "TestInterruptedUsageRecovery on SQLite",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "restored-ambiguity",
      "ac": ["AC-COSTS-CONVERSATION-USAGE-007.3"],
      "owner": "02-restored-balance",
      "setup": "zero and two candidate turns, no counter row, missing baseline, decrease and new epoch",
      "action": "accept the resumed turn",
      "expected": "the gap or existing rule from each design table row, no amount moved",
      "check": "TestInterruptedUsageRecovery subtests",
      "surfaces": []
    },
    {
      "id": "restored-postgres",
      "ac": [
        "AC-COSTS-CONVERSATION-USAGE-007.2",
        "AC-COSTS-CONVERSATION-USAGE-007.3"
      ],
      "owner": "02-restored-balance",
      "setup": "fresh disposable PostgreSQL database",
      "action": "repeat recovery with two concurrent writers",
      "expected": "one recovered row and total 6000",
      "check": "TestInterruptedUsageRecoveryPostgres",
      "surfaces": [],
      "prerequisites": ["disposable PostgreSQL in KANDEV_TEST_POSTGRES_DSN"]
    }
  ]
}
```

## Verification

The most damaging failure is a double charge from a late terminal. `restored-recovery` exposes it. A skipped PostgreSQL test is not a pass.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 -v ./internal/task/repository/sqlite -run 'TestInterruptedUsageRecovery')
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -v ./internal/task/usage ./internal/agentctl/server/adapter/transport/acp -run 'TestWriter_EndToEnd|TestOpenCodeCounter|TestUsageTracker|TestConsumeUsageDelta')
(cd apps/backend && go run ./cmd/sqlguard ./internal)
```

## Files likely touched

- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_updates.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/opencode_counter_recovery_test.go`
- `apps/backend/internal/task/repository/sqlite/usage_events_acceptance.go`
- `apps/backend/internal/task/repository/sqlite/usage_interrupted_recovery.go`
- `apps/backend/internal/task/repository/sqlite/usage_interrupted_recovery_test.go`
- `apps/backend/internal/task/repository/sqlite/usage_interrupted_recovery_postgres_test.go`
- `apps/backend/internal/task/models/usage_event.go`
- `apps/backend/internal/task/usage/writer_integration_test.go`

## Dependencies

01-failed-terminal

## Risks

- The existing six-sample counter fixture must keep its totals.
- The writer can accept a turn after the next turn starts. Select by turn order, not by counter update time.

## Parallelism

`sequential`

## Inputs

- [System design](../../specs/costs/system-design/interrupted-turn-usage.md)
- [Plan root cause and reproduction](plan.md#root-cause)

## Results

Restored-balance recovery, ambiguity, late-terminal, retry, and transaction
rollback cases pass on SQLite. `TestInterruptedUsageRecoveryPostgres` is present
but skipped because `KANDEV_TEST_POSTGRES_DSN` is not configured. `go run
./cmd/sqlguard ./internal` also passed. Keep this work order in progress until
the PostgreSQL concurrency case runs in CI or a disposable database is
available.

Review follow-up: `TestOpenCodeCounterRecovery` also covers two prompts in the
same adapter after load replay; both retain the previous cumulative reading as
the next baseline and are charged once. `TestInterruptedUsageRecovery` covers
restored starts with and without candidates. The gap-predecessor cases prove a
counter-advancing gap receipt prevents recovery onto an earlier turn and still
allows recovery onto the one later candidate. Those SQLite and ACP checks
passed before the latest predecessor correction. The updated SQLite cases have
not been run locally because the package compile approached the VM memory
ceiling; they need fresh CI evidence. The PostgreSQL variant remains unrun
without a disposable DSN.

PR review follow-up: an accepted receipt and `unknown_counter_interval` or
`missing_baseline` gap receipt establish the sampled cumulative endpoint even
when its value is unchanged; `counter_decrease` remains ineligible. Regressions
cover a no-op endpoint protecting an earlier interrupted turn, recovery to the
only later candidate, a gap when there is no later candidate, and a zero-cost
starting endpoint. These updated cases await CI because the SQLite package
compile approached the VM memory ceiling locally. The PostgreSQL concurrency
test uses multiple connections and waits until the second writer is blocked on
the counter row. Its first CI attempt exposed a missing workspace in the shared
fixture; the PostgreSQL test now seeds that workspace. Fresh CI must rerun both
PostgreSQL cases before this work order can complete.
