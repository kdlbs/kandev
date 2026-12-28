---
id: "01-stop-receipt-discovery-at-limit"
specification_version: 1
title: "Stop receipt discovery at its row limit"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-DELIVERY-RETENTION-005
acceptance_criteria:
  - AC-PLATFORM-DELIVERY-RETENTION-005.1
  - AC-PLATFORM-DELIVERY-RETENTION-005.5
system_design:
  - ../../specs/platform/system-design/backend-agent-delivery-retention-throughput.md
---

# Task 01: Stop receipt discovery at its row limit

## Summary

Give SQLite a receipt discovery query that returns ordered rows without a sort,
with or without planner statistics. PostgreSQL keeps its current query.

## In scope

- Add a driver argument to `agentDeliveryReceiptCandidateQuery` and
  `agentDeliveryReceiptDiscoveryQuery`, and use the SQLite form from the
  [plan](plan.md#technical-approach).
- Pass `r.db.DriverName()` from both calls in
  `selectAgentDeliveryReceiptCandidates` and from
  `agentDeliveryRetentionReceiptPageExhausted`. Update the calls in
  `captureRetentionScanPlans` and `TestDeliveryRetentionStorageDiscoveryPlan`.

## Out of scope

- Eligibility rules, schema, indexes, time limits and the compaction query.

## Acceptance

1. After `ANALYZE`, the SQLite plan has no `USE TEMP B-TREE`, from the beginning
   and from a saved position.
2. The SQLite and portable queries return the same ordered rows on every page.
3. The generated PostgreSQL query is unchanged.

## Test sequence

1. Add `TestReceiptDiscoveryStopsAtLimitWithStatistics` in a new file. Seed
   300 streams with 20 receipts each, mixing expired, recent and already retired
   sequences, then run `ANALYZE`.
2. For an empty and a saved position, check the plan with
   `retentionSQLiteExplain`. Require the receipts index and no temporary B-tree.
3. Page through all receipts with a small limit. Compare each page with the
   portable query, which also runs on SQLite.
4. Before the production change, confirm that the test fails because the plan
   contains `USE TEMP B-TREE FOR ORDER BY`.
5. Implement the change and run every command below.

## Scenarios

```json
{"version":1,"inputs":[".changelog/pr-6392.json","apps/backend/internal/task/repository/sqlite/agent_delivery_retention_discovery.go","apps/backend/internal/task/repository/sqlite/agent_delivery_retention_preflight.go","apps/backend/internal/task/repository/sqlite/agent_delivery_retention_scan_test.go","apps/backend/internal/task/repository/sqlite/agent_delivery_retention_storage_due_test.go","apps/backend/internal/task/repository/sqlite/agent_delivery_receipt_discovery_plan_test.go"],"scenarios":[{"id":"bounded-receipt-page","ac":["AC-PLATFORM-DELIVERY-RETENTION-005.1"],"owner":"01-stop-receipt-discovery-at-limit","setup":"seed many SQLite streams with compacted receipts and run ANALYZE","action":"explain receipt discovery from the beginning and from a saved position","expected":"the plan uses the receipts index and has no temporary B-tree","check":"TestReceiptDiscoveryStopsAtLimitWithStatistics","surfaces":[]},{"id":"complete-receipt-pages","ac":["AC-PLATFORM-DELIVERY-RETENTION-005.5"],"owner":"01-stop-receipt-discovery-at-limit","setup":"mix expired, recent and already retired receipts","action":"page through discovery with a small limit","expected":"every page matches the portable query and no eligible receipt is missed","check":"TestReceiptDiscoveryStopsAtLimitWithStatistics","surfaces":[]}]}
```

## Verification

The PostgreSQL cases need `KANDEV_TEST_POSTGRES_DSN`. Without it they are skipped
and must be confirmed in CI.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -race ./internal/task/repository/sqlite -run '^(TestReceiptDiscoveryStopsAtLimitWithStatistics|TestRetentionScanProgress)$' -count=1 -timeout=10m)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/task/repository/sqlite -run 'Retention' -count=1 -timeout=10m)
(cd apps/backend && go run ./cmd/sqlguard ./internal)
(cd apps/backend && go test -trimpath -tags fts5 -race ./internal/persistence/storeconformance -count=1 -timeout=10m)
git diff --check
```

## Files likely touched

- `apps/backend/internal/task/repository/sqlite/agent_delivery_retention_discovery.go`
- `apps/backend/internal/task/repository/sqlite/agent_delivery_retention_preflight.go`
- `apps/backend/internal/task/repository/sqlite/agent_delivery_retention_scan_test.go`
- `apps/backend/internal/task/repository/sqlite/agent_delivery_retention_storage_due_test.go`
- `apps/backend/internal/task/repository/sqlite/agent_delivery_receipt_discovery_plan_test.go`

## Dependencies

None.

## Risks

- A future SQLite version could plan the sort key differently. The regression
  test detects this.

## Parallelism

`sequential`

## Inputs

- [Retention requirements](../../specs/platform/requirements/backend-agent-delivery-retention.md).
- `unboundWorkflowCountQuery` and `agent_delivery_unbound_count_plan_test.go`.

## Results

RED: with the driver argument added but the query unchanged,
`TestReceiptDiscoveryStopsAtLimitWithStatistics` failed on SQLite 3.51.1 because
the plan contained `USE TEMP B-TREE FOR ORDER BY`. GREEN: it passed with `-race`
after the change, together with `TestRetentionScanProgress`.

The 180 retention tests ran in three shards: 154 passed and 26 were skipped.
`sqlguard` and the race-enabled store conformance suite passed. Of the
skipped tests, 23 need PostgreSQL, which was not available locally, and must be
confirmed in CI. The other 3 are opt-in or helper tests.

```json
[{"id": "bounded-receipt-page", "attempt": 1, "revision": "ffdf4224e222 plus the uncommitted change", "digest": "ba9a084c0750a77e36bbd98270864705f764bcb3cebaf77dbcd9c27a9dbef9eb", "observed": "After ANALYZE both plans used the receipts index without a temporary B-tree", "evidence": ["~/.cache/kdev-control/runs/issue-6389/focused.log"], "sha256": {"~/.cache/kdev-control/runs/issue-6389/focused.log": "85eb0b9561a68a13c92e40d01001587135cdd521b673e04f9b2e7c484a896d60"}, "verdict": "pass"}, {"id": "complete-receipt-pages", "attempt": 1, "revision": "ffdf4224e222 plus the uncommitted change", "digest": "ba9a084c0750a77e36bbd98270864705f764bcb3cebaf77dbcd9c27a9dbef9eb", "observed": "Every page matched the portable query and all 4300 eligible receipts were found", "evidence": ["~/.cache/kdev-control/runs/issue-6389/focused.log"], "sha256": {"~/.cache/kdev-control/runs/issue-6389/focused.log": "85eb0b9561a68a13c92e40d01001587135cdd521b673e04f9b2e7c484a896d60"}, "verdict": "pass"}, {"id": "bounded-receipt-page", "attempt": 2, "revision": "ffdf4224e222 plus the uncommitted change", "digest": "14bf7b8e330086667a6768199e56598377719bfe171c0fb4468b02bc44a32c10", "observed": "After ANALYZE both plans used the receipts index without a temporary B-tree", "evidence": ["~/.cache/kdev-control/runs/issue-6389/focused-2.log"], "sha256": {"~/.cache/kdev-control/runs/issue-6389/focused-2.log": "657c71a25993e55c56b061545f493b5bc2ee95baac9faf68184b329e0f6edbf8"}, "verdict": "pass", "resolution": "A risk note was added to the plan, so the checks were repeated on the new inputs"}, {"id": "complete-receipt-pages", "attempt": 2, "revision": "ffdf4224e222 plus the uncommitted change", "digest": "14bf7b8e330086667a6768199e56598377719bfe171c0fb4468b02bc44a32c10", "observed": "Every page matched the portable query and all 4300 eligible receipts were found", "evidence": ["~/.cache/kdev-control/runs/issue-6389/focused-2.log"], "sha256": {"~/.cache/kdev-control/runs/issue-6389/focused-2.log": "657c71a25993e55c56b061545f493b5bc2ee95baac9faf68184b329e0f6edbf8"}, "verdict": "pass", "resolution": "A risk note was added to the plan, so the checks were repeated on the new inputs"}, {"id": "bounded-receipt-page", "attempt": 3, "revision": "ffdf4224e222 plus the uncommitted change", "digest": "eccd2b9373fb5a7c14e6440db8ab563860c378a70ca709a38750160630610feb", "observed": "After ANALYZE both plans used the receipts index without a temporary B-tree", "evidence": ["~/.cache/kdev-control/runs/issue-6389/focused-3.log"], "sha256": {"~/.cache/kdev-control/runs/issue-6389/focused-3.log": "f41bb3a93281ffbcba251eda285bc1ccd3a1ee543472990a4cd4a2fa5bba180a"}, "verdict": "pass", "resolution": "Review feedback added a seek assertion and a risk note, so the checks were repeated"}, {"id": "complete-receipt-pages", "attempt": 3, "revision": "ffdf4224e222 plus the uncommitted change", "digest": "eccd2b9373fb5a7c14e6440db8ab563860c378a70ca709a38750160630610feb", "observed": "Every page matched the portable query and all 4300 eligible receipts were found", "evidence": ["~/.cache/kdev-control/runs/issue-6389/focused-3.log"], "sha256": {"~/.cache/kdev-control/runs/issue-6389/focused-3.log": "f41bb3a93281ffbcba251eda285bc1ccd3a1ee543472990a4cd4a2fa5bba180a"}, "verdict": "pass", "resolution": "Review feedback added a seek assertion and a risk note, so the checks were repeated"}, {"id": "bounded-receipt-page", "attempt": 4, "revision": "ffdf4224e222 plus the uncommitted change", "digest": "d97dbc8d009835507fc6422056c0fd7a795fe9f3b1c6a2eeb80e0a03b76fb148", "observed": "After ANALYZE both plans used the receipts index without a temporary B-tree", "evidence": ["~/.cache/kdev-control/runs/issue-6389/focused-3.log"], "sha256": {"~/.cache/kdev-control/runs/issue-6389/focused-3.log": "f41bb3a93281ffbcba251eda285bc1ccd3a1ee543472990a4cd4a2fa5bba180a"}, "verdict": "pass", "resolution": "The release highlight was declared as an input; code and test are unchanged since attempt 3"}, {"id": "complete-receipt-pages", "attempt": 4, "revision": "ffdf4224e222 plus the uncommitted change", "digest": "d97dbc8d009835507fc6422056c0fd7a795fe9f3b1c6a2eeb80e0a03b76fb148", "observed": "Every page matched the portable query and all 4300 eligible receipts were found", "evidence": ["~/.cache/kdev-control/runs/issue-6389/focused-3.log"], "sha256": {"~/.cache/kdev-control/runs/issue-6389/focused-3.log": "f41bb3a93281ffbcba251eda285bc1ccd3a1ee543472990a4cd4a2fa5bba180a"}, "verdict": "pass", "resolution": "The release highlight was declared as an input; code and test are unchanged since attempt 3"}]
```
