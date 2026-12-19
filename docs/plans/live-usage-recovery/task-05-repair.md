---
id: "05-repair"
specification_version: 1
title: "Read-only audit and reversible correction"
status: pending
wave: 5
depends_on: ["02-counters","03-native","04-office"]
finishes_after: []
plan: plan.md
requirements:
  - REQ-COSTS-CONVERSATION-USAGE-006
acceptance_criteria:
  - AC-COSTS-CONVERSATION-USAGE-006.1
  - AC-COSTS-CONVERSATION-USAGE-006.2
system_design:
  - ../../specs/costs/system-design/conversation-usage.md
---

# Task 05: Read-only audit and reversible correction

## Summary

Add the scoped operator command, immutable corrections and effective read paths including workflow, Office and native retained projections. Document scope, dry-run, backup, digest approval, retry, verification, rollback and erasure in public docs.

## In scope

- Run audit and dry-run with read-only credentials, small row and byte caps, cancel, resume and compare before/after hashes and SQL trace.
- Apply reviewed digest, fail each dependent write, restart, race two applies, repeat, reverse and attempt stale or erased replay.

## Out of scope

No changes to collector ownership or automatic backfill. Follow the isolation limits in [the plan](plan.md).

## Acceptance

- No DB or provider writes. Record bytes and rows visited, elapsed time and cursor. Only uniquely evidenced differences proposed. No full scan or raw identifiers.
- Read back original evidence and corrected session/task/run, Office budget and selected Stats values. No partial updates. Second apply changes nothing. Undo restores prior effective totals. Ambiguous history preserved.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/task/repository/sqlite/usage_events.go",
    "apps/backend/internal/office/repository/sqlite/costs.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_publish.go",
    "apps/backend/internal/costs/reconcile/reconciliation.go",
    "apps/backend/internal/costs/reconcile/reconciliation_test.go",
    "apps/backend/cmd/usage-reconcile/main.go",
    "docs/public/usage-reconciliation.md",
    "apps/backend/internal/office/repository/sqlite/base.go",
    "apps/backend/internal/office/repository/sqlite/base_migrations.go",
    "apps/backend/internal/office/repository/sqlite/budgets.go",
    "apps/backend/internal/task/repository/sqlite/usage_events_migrations.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_projection_contributions.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_projection_publication.go",
    "docs/public/index.md",
    "docs/public/meta.json",
    "docs/public/coverage.json"
  ],
  "scenarios": [
    {
      "id": "audit",
      "owner": "05-repair",
      "ac": [
        "AC-COSTS-CONVERSATION-USAGE-006.1"
      ],
      "setup": "Seed both issue examples, retained overlap, ambiguous Codex totals, denied workspace and sparse 43 GiB synthetic inventory",
      "action": "Run audit and dry-run with read-only credentials, small row and byte caps, cancel, resume and compare before/after hashes and SQL trace",
      "expected": "No DB or provider writes. Record bytes and rows visited, elapsed time and cursor. Only uniquely evidenced differences proposed. No full scan or raw identifiers.",
      "check": "TestUsageAuditReadOnly via the Go command below. Retain sanitized test output and independent before/after state.",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "repair",
      "owner": "05-repair",
      "ac": [
        "AC-COSTS-CONVERSATION-USAGE-006.2"
      ],
      "setup": "Seed proved overcharge, missing response, wrong step and mixed pricing with active and expired retention on both engines",
      "action": "Apply reviewed digest, fail each dependent write, restart, race two applies, repeat, reverse and attempt stale or erased replay",
      "expected": "Read back original evidence and corrected session/task/run, Office budget and selected Stats values. No partial updates. Second apply changes nothing. Undo restores prior effective totals. Ambiguous history preserved.",
      "check": "TestUsageRepairRecovery via the Go command below. Retain sanitized test output and independent before/after state.",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    }
  ]
}
```

## Verification


Race apply with erasure, a changed source revision and a pending Office
delivery. Compare independent snapshots of both owners, projections, period
sums and claims. Inject failures after each helper to verify rollback on both
engines. Exercise the built command against a disposable copy using the interface below.

Use synthetic inputs only. Capture red then green and verify actual test discovery. Nonvisual checks inspect typed output and persisted state where applicable. Use KANDEV_TEST_POSTGRES_DSN only for a fresh disposable database.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 -v ./internal/costs/reconcile ./cmd/usage-reconcile -run 'TestUsageAuditReadOnly|TestUsageRepairRecovery')
fixture_dir=$(mktemp -d) || exit 1
(cd apps/backend && go build -trimpath -tags fts5 -o "$fixture_dir/usage-reconcile" ./cmd/usage-reconcile)
node scripts/validate-public-docs.mjs
```

## Files likely touched

- `apps/backend/internal/task/repository/sqlite/usage_events.go`
- `apps/backend/internal/office/repository/sqlite/costs.go`
- `apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_publish.go`
- `apps/backend/internal/costs/reconcile/reconciliation.go`
- `apps/backend/internal/costs/reconcile/reconciliation_test.go`
- `apps/backend/cmd/usage-reconcile/main.go`
- `docs/public/usage-reconciliation.md`
- `apps/backend/internal/office/repository/sqlite/base.go`
- `apps/backend/internal/office/repository/sqlite/base_migrations.go`
- `apps/backend/internal/office/repository/sqlite/budgets.go`
- `apps/backend/internal/task/repository/sqlite/usage_events_migrations.go`
- `apps/backend/internal/analytics/repository/sqlite/usage_history.go`
- `apps/backend/internal/analytics/repository/sqlite/usage_history_projection_contributions.go`
- `apps/backend/internal/analytics/repository/sqlite/usage_history_projection_publication.go`
- `docs/public/index.md`
- `docs/public/meta.json`
- `docs/public/coverage.json`

## Dependencies

02-counters, 03-native, 04-office

## Risks

A stale audit could move erased or imported usage.

## Parallelism

sequential

## Inputs

[Conversation usage](../../specs/costs/system-design/conversation-usage.md) and [fixture notes](plan.md#analysis-evidence). Include new implementation files in the manifest before verification.

## Results

- Added source-built `cmd/usage-reconcile` and `internal/costs/reconcile` audit, dry-run, digest-approved apply, backup verification, atomic correction receipts, Office/rollup effects, idempotent replay and reviewed undo; registered `docs/public/usage-reconciliation.md`.
- `go test -trimpath -tags fts5 -count=1 -run 'TestUsageAuditReadOnly|TestUsageRepairRecovery' ./internal/costs/reconcile` passed; `go build -trimpath -tags fts5 ./cmd/usage-reconcile` passed.
- `node scripts/validate-public-docs.mjs` validated 62 pages; `python3 scripts/list-docs.py validate` and `python3 scripts/lint-spec-files.py --all` passed.
