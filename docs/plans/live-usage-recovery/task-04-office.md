---
id: "04-office"
specification_version: 1
title: "Office projection and budget recovery"
status: pending
wave: 4
depends_on: ["01-acceptance"]
finishes_after: []
plan: plan.md
requirements:
  - REQ-COSTS-CONVERSATION-USAGE-005
acceptance_criteria:
  - AC-COSTS-CONVERSATION-USAGE-005.4
system_design:
  - ../../specs/costs/system-design/conversation-usage.md
---

# Task 04: Office projection and budget recovery

## Summary

Consume committed task obligations with captured attribution and prices. Preserve taskless handling, deduplicate delivery and recover budget effects without replaying runs.

## In scope

- Fail task commit, fail Office write, retry after period rollover, replay concurrently and change current workflow owner.

## Out of scope

No changes to taskless policy or historical correction. Follow the isolation limits in [the plan](plan.md).

## Acceptance

- Compare accepted IDs to Office rows and budget balances on both stores. Exactly one original-period effect, no child run or independent raw repricing.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/office/service/event_subscribers.go",
    "apps/backend/internal/office/service/usage_recovery_test.go",
    "apps/backend/internal/office/repository/sqlite/costs.go",
    "apps/backend/internal/office/repository/sqlite/costs_test.go",
    "apps/backend/internal/task/repository/sqlite/usage_events.go",
    "apps/backend/internal/task/usage/writer.go",
    "apps/backend/internal/office/repository/sqlite/base.go",
    "apps/backend/internal/office/repository/sqlite/base_migrations.go",
    "apps/backend/internal/office/repository/sqlite/budgets.go",
    "apps/backend/internal/office/repository/sqlite/cost_event_contract_postgres_test.go",
    "apps/backend/internal/office/repository/sqlite/costs_window_postgres_test.go",
    "apps/backend/internal/office/repository/sqlite/budget_claims_postgres_test.go"
  ],
  "scenarios": [
    {
      "id": "budget",
      "owner": "04-office",
      "ac": [
        "AC-COSTS-CONVERSATION-USAGE-005.4"
      ],
      "setup": "Create task-backed and taskless runs across budget windows with child, unpriced and zero events",
      "action": "Fail task commit, fail Office write, retry after period rollover, replay concurrently and change current workflow owner",
      "expected": "Compare accepted IDs to Office rows and budget balances on both stores. Exactly one original-period effect, no child run or independent raw repricing.",
      "check": "TestOfficeUsageRecovery via the Go command below. Retain sanitized test output and independent before/after state.",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    }
  ]
}
```

## Verification

Withhold Office delivery after task commit and read the pending diagnostic.
Commit Office, lose the acknowledgment and restart across a period boundary.
Check one receipt and cost event, the original and next window sums, policy
revision and threshold claim count. Confirm pending clears after retry.

Use synthetic inputs only. Capture red then green and verify actual test discovery. Nonvisual checks inspect typed output and persisted state where applicable. Use KANDEV_TEST_POSTGRES_DSN only for a fresh disposable database.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 -v ./internal/office/service ./internal/office/repository/sqlite -run 'TestOfficeUsageRecovery|TestCreateCostEvent|TestPeriodAwareRollups|TestPostgresCostEventContractMigration|TestPostgresCostsWindowQueries|TestPostgresBudgetClaims')
```

## Files likely touched

- `apps/backend/internal/office/service/event_subscribers.go`
- `apps/backend/internal/office/service/usage_recovery_test.go`
- `apps/backend/internal/office/repository/sqlite/costs.go`
- `apps/backend/internal/office/repository/sqlite/costs_test.go`
- `apps/backend/internal/task/repository/sqlite/usage_events.go`
- `apps/backend/internal/task/usage/writer.go`
- `apps/backend/internal/office/repository/sqlite/base.go`
- `apps/backend/internal/office/repository/sqlite/base_migrations.go`
- `apps/backend/internal/office/repository/sqlite/budgets.go`
- `apps/backend/internal/office/repository/sqlite/cost_event_contract_postgres_test.go`
- `apps/backend/internal/office/repository/sqlite/costs_window_postgres_test.go`
- `apps/backend/internal/office/repository/sqlite/budget_claims_postgres_test.go`

## Dependencies

01-acceptance

## Risks

A crash after Office commit can spend twice.

## Parallelism

sequential

## Inputs

[Conversation usage](../../specs/costs/system-design/conversation-usage.md) and [fixture notes](plan.md#analysis-evidence). Include new implementation files in the manifest before verification.

## Results

- Routed accepted task-backed usage to durable obligations delivered atomically with Office cost events, delivery receipts, bounded retries, original-period budget evaluation and no independent raw repricing.
- `go test -trimpath -tags fts5 -count=1 -run 'TestOfficeUsageRecovery|TestCreateCostEvent|TestPeriodAwareRollups|TestPromptUsage|TestPostgresCostEventContractMigration|TestPostgresCostsWindowQueries|TestPostgresBudgetClaims|TestCheckBudget' ./internal/office/service ./internal/office/repository/sqlite ./internal/office/costs` passed; full Office costs and repository packages passed.
- PostgreSQL contract/window/claims cases were skipped locally without `KANDEV_TEST_POSTGRES_DSN`.
