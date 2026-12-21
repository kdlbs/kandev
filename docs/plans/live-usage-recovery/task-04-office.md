---
id: "04-office"
specification_version: 1
title: "Office projection and budget recovery"
status: done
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
    ".changelog/pr-6031.json",
    "apps/backend/cmd/usage-reconcile/main.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_events.go",
    "apps/backend/internal/agentctl/server/adapter/adapter.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_updates.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/load_burst_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/opencode_counter_recovery_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/codexappserver/adapter.go",
    "apps/backend/internal/agentctl/server/adapter/transport/codexappserver/usage.go",
    "apps/backend/internal/agentctl/server/adapter/transport/codexappserver/usage_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/shared/config.go",
    "apps/backend/internal/agentctl/types/streams/agent.go",
    "apps/backend/internal/analytics/repository/sqlite/live_usage_recovery_integration_test.go",
    "apps/backend/internal/analytics/repository/sqlite/live_usage_recovery_test.go",
    "apps/backend/internal/backendapp/main.go",
    "apps/backend/internal/common/usagecorrection/types.go",
    "apps/backend/internal/costs/reconcile/apply.go",
    "apps/backend/internal/costs/reconcile/projection.go",
    "apps/backend/internal/costs/reconcile/reconciliation.go",
    "apps/backend/internal/costs/reconcile/reconciliation_postgres_test.go",
    "apps/backend/internal/costs/reconcile/reconciliation_round2_test.go",
    "apps/backend/internal/costs/reconcile/reconciliation_test.go",
    "apps/backend/internal/db/sqlguard/exemptions.json",
    "apps/backend/internal/office/costs/budgets.go",
    "apps/backend/internal/office/costs/budgets_test.go",
    "apps/backend/internal/office/costs/prelaunch.go",
    "apps/backend/internal/office/models/models.go",
    "apps/backend/internal/office/repository/sqlite/base.go",
    "apps/backend/internal/office/repository/sqlite/base_migrations.go",
    "apps/backend/internal/office/repository/sqlite/costs.go",
    "apps/backend/internal/office/repository/sqlite/usage_recovery.go",
    "apps/backend/internal/office/service/event_subscribers.go",
    "apps/backend/internal/office/service/service.go",
    "apps/backend/internal/office/service/usage_recovery.go",
    "apps/backend/internal/office/service/usage_recovery_test.go",
    "apps/backend/internal/orchestrator/event_handlers_streaming.go",
    "apps/backend/internal/orchestrator/native_usage_binding.go",
    "apps/backend/internal/orchestrator/native_usage_recovery_test.go",
    "apps/backend/internal/orchestrator/service.go",
    "apps/backend/internal/persistence/storeconformance/upgrade_live_acceptance_test.go",
    "apps/backend/internal/persistence/storeconformance/upgrade_test.go",
    "apps/backend/internal/task/models/usage_event.go",
    "apps/backend/internal/task/repository/sqlite/task_transfer_projection_catalog.go",
    "apps/backend/internal/task/repository/sqlite/usage_corrections_overlay.go",
    "apps/backend/internal/task/repository/sqlite/usage_corrections_read.go",
    "apps/backend/internal/task/repository/sqlite/usage_events.go",
    "apps/backend/internal/task/repository/sqlite/usage_events_acceptance.go",
    "apps/backend/internal/task/repository/sqlite/usage_events_migrations.go",
    "apps/backend/internal/task/repository/sqlite/usage_events_recovery_schema.go",
    "apps/backend/internal/task/repository/sqlite/usage_events_schema.go",
    "apps/backend/internal/task/repository/sqlite/usage_events_unique.go",
    "apps/backend/internal/task/repository/sqlite/usage_recovery_store.go",
    "apps/backend/internal/task/repository/sqlite/usage_spend.go",
    "apps/backend/internal/task/repository/sqlite/usage_totals.go",
    "apps/backend/internal/task/repository/sqlite/usage_write_staging.go",
    "apps/backend/internal/task/usage/build.go",
    "apps/backend/internal/task/usage/decode.go",
    "apps/backend/internal/task/usage/metrics.go",
    "apps/backend/internal/task/usage/validate.go",
    "apps/backend/internal/task/usage/writer.go",
    "apps/backend/internal/task/usage/writer_integration_test.go",
    "apps/backend/internal/task/usage/writer_test.go",
    "apps/web/e2e/tests/chat/conversation-usage-helpers.ts",
    "apps/web/e2e/tests/chat/live-usage-recovery-real.spec.ts",
    "apps/web/e2e/tests/chat/live-usage-recovery.spec.ts",
    "apps/web/e2e/tests/chat/mobile-live-usage-recovery-real.spec.ts",
    "apps/web/e2e/tests/chat/mobile-live-usage-recovery.spec.ts",
    "docs/decisions/2026-12-19-accepted-usage.md",
    "docs/public/coverage.json",
    "docs/public/index.md",
    "docs/public/meta.json",
    "docs/public/usage-reconciliation.md",
    "docs/specs/costs/requirements/conversation-usage.md",
    "docs/specs/costs/system-design/conversation-usage.md"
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

Review corrections verified on the current working tree. Attempts 1 are the independent red findings; attempts 2 are the first green runs; attempts 3 are the round-2 review-correction runs with fresh evidence.

```json
[
  {
    "id": "budget",
    "attempt": 1,
    "revision": "35e7a8b40b4f before review corrections",
    "digest": "Historical red run before review corrections: 04-office/budget",
    "observed": "Office delivery drained one page, marked obligations settled before budget evaluation, and only logged budget failures.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/review-red-findings.txt",
      "docs/plans/live-usage-recovery/evidence/task04-red-base.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/review-red-findings.txt": "fd02b309c9ccdb5859292f8fd12e4d9829890ede297d6e62ca12e7dc079d595c",
      "docs/plans/live-usage-recovery/evidence/task04-red-base.txt": "3c3f95c5446819813fe1bc976881addcc1bde30ddbcb4acf40b3fd36f1678973"
    },
    "verdict": "fail"
  },
  {
    "id": "budget",
    "attempt": 2,
    "revision": "35e7a8b40b4f with review-correction working tree changes",
    "digest": "c78258834017b283165e1f7c94be3afdc6dab5c2ba54ccfe9117d83a4a4e4939",
    "observed": "Office recovery, 150-obligation backlog drain, budget-failure pending/retry settlement, and Postgres budget/cost contract tests passed; obligations settle only after Office receipt and budget evaluation succeed, with no duplicate cost event.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/task04-office-budget.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/task04-office-budget.txt": "3e78238d5cbf3ed7c4fa9d3941390dd7d3686b87c3e705d18402adcd928b5bd6"
    },
    "verdict": "pass",
    "resolution": "Drain bounded keyset pages, keep obligations pending through budget evaluation, settle atomically after success, and retry idempotently against the existing delivery receipt."
  },
  {
    "id": "budget",
    "attempt": 3,
    "revision": "e2e8f4c06106 with round-2 review corrections merged onto origin/main 9cec5ae6671b",
    "digest": "b28867d51091ea5defa220496f1f9aaf3bb4c3d9d3b0a530ed57c0cea8f512fc",
    "observed": "Round-2 correction: when obligations exist, task-backed Office frames route through obligations; a blocked predecessor stops the drain and schedules a bounded timer retry; PostgreSQL boolean binding uses dialect-safe values. Office recovery, backlog drain, blocked-predecessor retry, cost/rollup and PostgreSQL contract/window/claim tests passed with race.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/task04-round2-office.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/task04-round2-office.txt": "57eadd8d90e900a567ec6ffd41fa7d396b42c9fa3b1f5338300b7345f7194743"
    },
    "verdict": "pass",
    "resolution": "Route all task-backed delivery through obligations, preserve blocked-predecessor ordering with timer retry, and use dialect-safe PostgreSQL bindings."
  },
  {
    "id": "budget",
    "attempt": 4,
    "revision": "ae3b2aeea13f plus continuation changes",
    "digest": "14524a8e59936793e60a2224c3b490016f6fee7c89d1a67c8c7eaf2512f28c91",
    "observed": "Office obligations, cost events, budget settlement and PostgreSQL contract and window queries passed.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/continuation-office.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/continuation-office.txt": "cb4866807d31a7f0444db11d88c38d086b8d4c80bcec231141dd7f57ac8cb540"
    },
    "verdict": "pass",
    "resolution": "Rechecked the owning scenario on the integrated branch and retained the earlier attempts."
  },
  {
    "id": "budget",
    "attempt": 5,
    "revision": "9ec09dabcde8 plus PR review fixes",
    "digest": "ed20232680d04679bf6c734481941ded641573c9c3f06f023cf2379477e9830d",
    "observed": "Original-period budget evaluation, independent workspace delivery and retry, and PostgreSQL window queries passed.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office.txt": "abac0509a690e2c4a9e9ca145094d63c8aee98cb5f2b49a6febd8ce93efd8c0a"
    },
    "verdict": "pass",
    "resolution": "Rechecked the affected behavior after addressing PR review."
  },
  {
    "id": "budget",
    "attempt": 6,
    "revision": "0e6288bfd77e plus Office notification recovery",
    "digest": "8fd704c733655e69c51170c405b88320b996b1e2c2ca96a959eefaf14f3d3353",
    "observed": "Original-period budget evaluation, independent workspace delivery and retry, and PostgreSQL window queries passed. Office retry settlement emitted one cost notification.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-notification.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office.txt": "abac0509a690e2c4a9e9ca145094d63c8aee98cb5f2b49a6febd8ce93efd8c0a",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-notification.txt": "952bb173d75f8bbf36d343eb229090c43cfcd69b6653cd68b06fba5141ed3d7c"
    },
    "verdict": "pass",
    "resolution": "Rechecked the Office settlement notification and carried forward the prior scenario evidence."
  },
  {
    "id": "budget",
    "attempt": 7,
    "revision": "05ea0a5f29a7 plus Office-disabled wiring guard",
    "digest": "bfa39fdca2e38a752e2ecc224c7ca0390ff9ce0c9dfc5cea2957def774b9b196",
    "observed": "Original-period budget evaluation, independent workspace delivery and retry, and PostgreSQL window queries passed. Office retry settlement emitted one cost notification. Native usage recording passed with Office disabled and no orchestrator supplied.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-notification.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-disabled-ci.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office.txt": "abac0509a690e2c4a9e9ca145094d63c8aee98cb5f2b49a6febd8ce93efd8c0a",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-notification.txt": "952bb173d75f8bbf36d343eb229090c43cfcd69b6653cd68b06fba5141ed3d7c",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-disabled-ci.txt": "1cde78ac86118cbf5e6c92ff73c4195e282d5f409455dc3358e015aeec8c03de"
    },
    "verdict": "pass",
    "resolution": "Rechecked Office-disabled construction and carried forward the prior scenario evidence."
  },
  {
    "id": "budget",
    "attempt": 8,
    "revision": "d33807e6552b plus the cumulative admission-fence fix",
    "digest": "7551530c5124bafa089f03fb5bfc3135344f065164a0ec6d02769b6de34bc8ad",
    "observed": "Original-period budget evaluation, independent workspace delivery and retry, and PostgreSQL window queries passed. Office retry settlement emitted one cost notification. Native usage recording passed with Office disabled and no orchestrator supplied.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-notification.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-disabled-ci.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-admission-counter-fence.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office.txt": "abac0509a690e2c4a9e9ca145094d63c8aee98cb5f2b49a6febd8ce93efd8c0a",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-notification.txt": "952bb173d75f8bbf36d343eb229090c43cfcd69b6653cd68b06fba5141ed3d7c",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-disabled-ci.txt": "1cde78ac86118cbf5e6c92ff73c4195e282d5f409455dc3358e015aeec8c03de",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-admission-counter-fence.txt": "5bb1b8499fe5aa42daa7fe417fb86ae96e5ba0d9fe802a90ff91dc5d273b4d64"
    },
    "verdict": "pass",
    "resolution": "Rechecked the integrated SQLite workflow and source selection with the admission-fence change. Earlier scenario evidence is retained."
  },
  {
    "id": "budget",
    "attempt": 9,
    "revision": "58fc34347373 merged with 443305d47a31 and the SSO fixture resolution",
    "digest": "33674bef730c57e1b83ed2c8c06b15b619dd418e09191d8fa2d7a368dd3803fd",
    "observed": "Original-period budget evaluation, independent workspace delivery and retry, and PostgreSQL window queries passed. Office retry settlement emitted one cost notification. Native usage recording passed with Office disabled and no orchestrator supplied.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-notification.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-disabled-ci.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-admission-counter-fence.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-main-mcp-merge.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office.txt": "abac0509a690e2c4a9e9ca145094d63c8aee98cb5f2b49a6febd8ce93efd8c0a",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-notification.txt": "952bb173d75f8bbf36d343eb229090c43cfcd69b6653cd68b06fba5141ed3d7c",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-disabled-ci.txt": "1cde78ac86118cbf5e6c92ff73c4195e282d5f409455dc3358e015aeec8c03de",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-admission-counter-fence.txt": "5bb1b8499fe5aa42daa7fe417fb86ae96e5ba0d9fe802a90ff91dc5d273b4d64",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-main-mcp-merge.txt": "9ab25a0ab7e9ca3fa71a4a53c9bb1219c14c4bb04a47837fad349712d84e104b"
    },
    "verdict": "pass",
    "resolution": "Rechecked the merged startup and usage-admission boundaries. The earlier scenario evidence is retained."
  }
]
```
