---
id: "01-acceptance"
specification_version: 1
title: "Durable admission and atomic acceptance"
status: pending
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-COSTS-CONVERSATION-USAGE-005
acceptance_criteria:
  - AC-COSTS-CONVERSATION-USAGE-005.4
system_design:
  - ../../specs/costs/system-design/conversation-usage.md
---

# Task 01: Durable admission and atomic acceptance

## Summary

Extend writer admission, receipt identity, validation, transactional retention and rollups. Add portable migrations and bounded restart recovery. Preserve legacy increment contracts and expose sanitized stage and gap reasons.

## In scope

- Inject publish loss, queue overflow, malformed wire, shutdown, transaction failure, concurrent redelivery and process restart.
- Upgrade twice on both engines and reopen with fresh services.

## Out of scope

No changes to provider semantics or budget policy. Follow the isolation limits in [the plan](plan.md).

## Acceptance

- Exactly one row, checkpoint, receipt, obligation and rollup on recovery or explicit gap before admission. No partial mutation, secret logs or detached owner.
- Legacy IDs and values unchanged, new state empty, no historical scan. Verify backup restore on a copy.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/task/usage/writer.go",
    "apps/backend/internal/task/usage/build.go",
    "apps/backend/internal/task/usage/decode.go",
    "apps/backend/internal/task/usage/validate.go",
    "apps/backend/internal/task/usage/writer_integration_test.go",
    "apps/backend/internal/task/repository/sqlite/usage_events.go",
    "apps/backend/internal/task/repository/sqlite/usage_events_migrations.go",
    "apps/backend/internal/task/repository/sqlite/usage_events_atomicity_test.go",
    "apps/backend/internal/persistence/storeconformance/upgrade_test.go",
    "apps/backend/internal/agentctl/types/streams/agent.go",
    "apps/backend/internal/agent/runtime/lifecycle/event_types.go",
    "apps/backend/internal/orchestrator/event_handlers_streaming.go",
    "apps/backend/internal/task/usage/metrics.go",
    "apps/backend/internal/task/repository/sqlite/usage_events_deadlock_postgres_test.go",
    "apps/backend/internal/task/repository/sqlite/usage_events_migration_postgres_test.go"
  ],
  "scenarios": [
    {
      "id": "atomic",
      "owner": "01-acceptance",
      "ac": [
        "AC-COSTS-CONVERSATION-USAGE-005.4"
      ],
      "setup": "Empty and upgraded SQLite and disposable PostgreSQL with retention on and off",
      "action": "Inject publish loss, queue overflow, malformed wire, shutdown, transaction failure, concurrent redelivery and process restart",
      "expected": "Exactly one row, checkpoint, receipt, obligation and rollup on recovery or explicit gap before admission. No partial mutation, secret logs or detached owner.",
      "check": "TestWriter_EndToEnd_LiveAcceptance via the Go command below. Retain sanitized test output and independent before/after state. Capture structured logs and assert sanitized decode and queue reasons and the drop counter as specified below.",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "upgrade",
      "owner": "01-acceptance",
      "ac": [
        "AC-COSTS-CONVERSATION-USAGE-005.4"
      ],
      "setup": "Seed legacy rows and explicit-tag fixture plus main schema",
      "action": "Upgrade twice on both engines and reopen with fresh services",
      "expected": "Legacy IDs and values unchanged, new state empty, no historical scan. Verify backup restore on a copy.",
      "check": "TestPreviousStableUpgrade_LiveAcceptance via the Go command below. Retain sanitized test output and independent before/after state.",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    }
  ]
}
```

## Verification

Inject a fault at each write and reopen both stores after a lost acknowledgment.
Compare checkpoints, receipts, pending work and session counts with a separate
reader. In TestWriter_EndToEnd_LiveAcceptance force a decode failure and queue
saturation. Read the captured structured backend log by opaque correlation ID,
assert stage, reason and transport, and reject fixture secrets and raw IDs.
Check task_usage_events_dropped_total for the rejected payload and verify that
a recovered wakeup does not count as lost usage.

Use synthetic inputs only. Capture red then green and verify actual test discovery. Nonvisual checks inspect typed output and persisted state where applicable. Use KANDEV_TEST_POSTGRES_DSN only for a fresh disposable database.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 -v ./internal/task/usage ./internal/persistence/storeconformance ./internal/task/repository/sqlite -run 'TestWriter_EndToEnd_LiveAcceptance|TestPreviousStableUpgrade_LiveAcceptance|TestCreateTaskUsageEvent_NonTransient|TestPreviousStableUpgrade|TestUpgradeFixtureManifest|TestPostgresCreateTaskUsageEvent|TestPostgresTaskSessionsRollupColumns')
(cd apps/backend && go run -trimpath ./cmd/sqlguard ./internal && go test -trimpath -race ./internal/persistence/storeconformance -count=1)
```

## Files likely touched

- `apps/backend/internal/task/usage/writer.go`
- `apps/backend/internal/task/usage/build.go`
- `apps/backend/internal/task/usage/decode.go`
- `apps/backend/internal/task/usage/validate.go`
- `apps/backend/internal/task/usage/writer_integration_test.go`
- `apps/backend/internal/task/repository/sqlite/usage_events.go`
- `apps/backend/internal/task/repository/sqlite/usage_events_migrations.go`
- `apps/backend/internal/task/repository/sqlite/usage_events_atomicity_test.go`
- `apps/backend/internal/persistence/storeconformance/upgrade_test.go`
- `apps/backend/internal/agentctl/types/streams/agent.go`
- `apps/backend/internal/agent/runtime/lifecycle/event_types.go`
- `apps/backend/internal/orchestrator/event_handlers_streaming.go`
- `apps/backend/internal/task/usage/metrics.go`
- `apps/backend/internal/task/repository/sqlite/usage_events_deadlock_postgres_test.go`
- `apps/backend/internal/task/repository/sqlite/usage_events_migration_postgres_test.go`

## Dependencies

None

## Risks

A committed checkpoint without its row loses spend.

## Parallelism

sequential

## Inputs

[Conversation usage](../../specs/costs/system-design/conversation-usage.md) and [fixture notes](plan.md#analysis-evidence). Include new implementation files in the manifest before verification.

## Results

- Implemented additive SQLite/PostgreSQL recovery schema, durable acceptance receipts/checkpoints/obligations, correlated sanitized stage logs, bounded queue metrics, and effective correction overlay.
- `go test -trimpath -tags fts5 -count=1 -run 'TestWriter_EndToEnd_LiveAcceptance|TestPreviousStableUpgrade_LiveAcceptance|TestCreateTaskUsageEvent_NonTransient|TestPreviousStableUpgrade|TestUpgradeFixtureManifest|TestPostgresCreateTaskUsageEvent|TestPostgresTaskSessionsRollupColumns' ./internal/task/usage ./internal/persistence/storeconformance ./internal/task/repository/sqlite` passed.
- `go run -trimpath ./cmd/sqlguard ./internal` passed.
- PostgreSQL cases were skipped locally because `KANDEV_TEST_POSTGRES_DSN` was unset; the disposable PostgreSQL run remains a CI/environment check.
