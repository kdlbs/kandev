---
id: "01-acceptance"
specification_version: 1
title: "Durable admission and atomic acceptance"
status: done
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
    "apps/backend/internal/backendapp/sso_upgrade_comparison_test.go",
    "apps/backend/internal/common/usagecorrection/types.go",
    "apps/backend/internal/costs/reconcile/apply.go",
    "apps/backend/internal/costs/reconcile/projection.go",
    "apps/backend/internal/costs/reconcile/reconciliation.go",
    "apps/backend/internal/costs/reconcile/reconciliation_postgres_test.go",
    "apps/backend/internal/costs/reconcile/reconciliation_round2_test.go",
    "apps/backend/internal/costs/reconcile/reconciliation_test.go",
    "apps/backend/internal/db/sqlguard/exemptions.json",
    "apps/backend/internal/events/types.go",
    "apps/backend/internal/office/costs/budgets.go",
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
    "apps/backend/internal/plugins/human_responses_audit_recovery_test.go",
    "apps/backend/internal/task/models/usage_event.go",
    "apps/backend/internal/task/repository/sqlite/task.go",
    "apps/backend/internal/task/repository/sqlite/task_transfer_projection_catalog.go",
    "apps/backend/internal/task/repository/sqlite/usage_correction_admission.go",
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
    "apps/backend/internal/task/repository/sqlite/usage_write_staging_postgres_test.go",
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

Review corrections verified on the current working tree. Attempts 1 are the independent red findings; attempts 2 are the first green runs; attempts 3 are the round-2 review-correction runs with fresh evidence.

```json
[
  {
    "id": "atomic",
    "attempt": 1,
    "revision": "35e7a8b40b4f before review corrections",
    "digest": "Historical red run before review corrections: 01-acceptance/atomic",
    "observed": "Writer overflow and failed writes were dropped without durable staging; queue saturation was not persisted for retry.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/task01-red-base.txt",
      "docs/plans/live-usage-recovery/evidence/review-red-findings.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/task01-red-base.txt": "3f511f430c2e78d7fbc3fdb9b4a0ad7d636f01794a62a093c14935b4d39e3d24",
      "docs/plans/live-usage-recovery/evidence/review-red-findings.txt": "fd02b309c9ccdb5859292f8fd12e4d9829890ede297d6e62ca12e7dc079d595c"
    },
    "verdict": "fail"
  },
  {
    "id": "atomic",
    "attempt": 2,
    "revision": "35e7a8b40b4f with review-correction working tree changes",
    "digest": "377a7ae0d4ad5d6c6c5e758d36a70b7c16ca34c672ca44e3d79163a9b0d3f268",
    "observed": "TestWriter_EndToEnd_LiveAcceptance, TestWriterDurableStagingRecoveryAndLostWakeup, sqlguard, and the live acceptance checks passed; durable staging retries failed writes and drains after restart without a new wakeup.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/task01-atomic.txt",
      "docs/plans/live-usage-recovery/evidence/task01-sqlguard.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/task01-atomic.txt": "f085a7dea82963c7bec29fef6e32e4b0ce96c329ee3a28678b913d01734f4e5a",
      "docs/plans/live-usage-recovery/evidence/task01-sqlguard.txt": "2d7f742451a34be5e600df8968889766e0b923322517fe1018455c9de47282a2"
    },
    "verdict": "pass",
    "resolution": "Stage validated typed work before admission, retry staged rows in bounded pages, and delete only terminal outcomes."
  },
  {
    "id": "upgrade",
    "attempt": 1,
    "revision": "35e7a8b40b4f before review corrections",
    "digest": "Historical red run before review corrections: 01-acceptance/upgrade",
    "observed": "Legacy review found incomplete acceptance, bounded recovery, and missing upgrade evidence across both engines.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/review-red-findings.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/review-red-findings.txt": "fd02b309c9ccdb5859292f8fd12e4d9829890ede297d6e62ca12e7dc079d595c"
    },
    "verdict": "fail"
  },
  {
    "id": "upgrade",
    "attempt": 2,
    "revision": "35e7a8b40b4f with review-correction working tree changes",
    "digest": "377a7ae0d4ad5d6c6c5e758d36a70b7c16ca34c672ca44e3d79163a9b0d3f268",
    "observed": "TestPreviousStableUpgrade_LiveAcceptance passed on SQLite and disposable PostgreSQL 16, preserving legacy rows and creating the recovery schema without historical scans; repository acceptance tests passed.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/task01-upgrade-both-engines.txt",
      "docs/plans/live-usage-recovery/evidence/task01-repository-acceptance.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/task01-upgrade-both-engines.txt": "51ce1a2e080fe5676ba65f1c51f0c809f8107ed6a46f3d56b1c369c3c4646be6",
      "docs/plans/live-usage-recovery/evidence/task01-repository-acceptance.txt": "d3736816f8703b4d02b8d4f9eabd6ecba54eaae9b1e747969491ff1bf6759846"
    },
    "verdict": "pass",
    "resolution": "Replayed additive recovery schema on both engines and verified fresh-reader preservation on pre-change fixtures."
  },
  {
    "id": "atomic",
    "attempt": 3,
    "revision": "e2e8f4c06106 with round-2 review corrections merged onto origin/main 9cec5ae6671b",
    "digest": "90858d10576508dfa68e4b188ae9a33741503d4f35c5b507dc0367a442541245",
    "observed": "Round-2 correction: durable staging preserves original occurrence time and head-of-line FIFO, the channel is a wakeup that drains staged rows, and invalid counter-gap samples are receipted without rows. Writer live acceptance, durable staging recovery, staged retry ordering, counter identity gap receipt, invalidation payload and sqlguard passed.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/task01-round2-writer.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/task01-round2-writer.txt": "d306bc1921808976ce2d0153be35a941cc6882ce2feefc4d9ccce04cd0df230d"
    },
    "verdict": "pass",
    "resolution": "Stage typed work durably, keep retry FIFO/occurrence semantics, accept only validated gap receipts, and publish invalidation as a generic map payload."
  },
  {
    "id": "upgrade",
    "attempt": 3,
    "revision": "e2e8f4c06106 with round-2 review corrections merged onto origin/main 9cec5ae6671b",
    "digest": "90858d10576508dfa68e4b188ae9a33741503d4f35c5b507dc0367a442541245",
    "observed": "Round-2 correction: previous-stable live acceptance passed on SQLite and disposable PostgreSQL 16 for v0.93.0 fixtures, preserving legacy rows while adding provider account/epoch columns. Task repository usage schema, transient retry, PostgreSQL deadlock/rollup/insert and transfer tests passed.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/task01-round2-upgrade.txt",
      "docs/plans/live-usage-recovery/evidence/task01-round2-repository.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/task01-round2-upgrade.txt": "fbf516eb1355e1630751a62dd26c2f0529c8bcaeb8cb955dd0c495f2dc513ce2",
      "docs/plans/live-usage-recovery/evidence/task01-round2-repository.txt": "6e501ec9d4d11700edb363e9f34324ae9cd53112e2fa342554ede44d417985ef"
    },
    "verdict": "pass",
    "resolution": "Re-ran both-engine previous-stable upgrade and repository recovery tests with the additive recovery columns and dialect-safe queries."
  },
  {
    "id": "atomic",
    "attempt": 4,
    "revision": "ae3b2aeea13f plus continuation changes",
    "digest": "b7fa76e788da87a89d237bc417221e7e790d37299442f9ed90c5f29b6ed27414",
    "observed": "Durable staging, lost wakeup, acceptance and rollup regressions passed.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/continuation-atomic.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/continuation-atomic.txt": "d64d0cae826284e5aa93bcaf0ec37309fabd9cd2ff37e96290b88ed2a7e9f889"
    },
    "verdict": "pass",
    "resolution": "Rechecked the owning scenario on the integrated branch and retained the earlier attempts."
  },
  {
    "id": "upgrade",
    "attempt": 4,
    "revision": "ae3b2aeea13f plus continuation changes",
    "digest": "b7fa76e788da87a89d237bc417221e7e790d37299442f9ed90c5f29b6ed27414",
    "observed": "Previous-stable upgrade, PostgreSQL usage event insertion and widened rollup columns passed.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/continuation-atomic.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/continuation-atomic.txt": "d64d0cae826284e5aa93bcaf0ec37309fabd9cd2ff37e96290b88ed2a7e9f889"
    },
    "verdict": "pass",
    "resolution": "Rechecked the owning scenario on the integrated branch and retained the earlier attempts."
  },
  {
    "id": "atomic",
    "attempt": 5,
    "revision": "9ec09dabcde8 plus PR review fixes",
    "digest": "9f75ec8b4a92aa5edce5c9b2f79e36c0d32cae68894f43e7e8203a615f9468a2",
    "observed": "Durable staging, lost wakeup, bounded concurrent admission, deleted-owner cleanup and retry passed.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/pr-fixup-atomic.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/pr-fixup-atomic.txt": "faa87388bcca91736e6c425eda40e3bdc442b053df55852b8e292b0ec62195aa"
    },
    "verdict": "pass",
    "resolution": "Rechecked the affected behavior after addressing PR review."
  },
  {
    "id": "upgrade",
    "attempt": 5,
    "revision": "9ec09dabcde8 plus PR review fixes",
    "digest": "9f75ec8b4a92aa5edce5c9b2f79e36c0d32cae68894f43e7e8203a615f9468a2",
    "observed": "Previous stable upgrades and transaction rollback passed on SQLite and PostgreSQL 18.6.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/pr-fixup-atomic.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/pr-fixup-atomic.txt": "faa87388bcca91736e6c425eda40e3bdc442b053df55852b8e292b0ec62195aa"
    },
    "verdict": "pass",
    "resolution": "Rechecked the affected behavior after addressing PR review."
  },
  {
    "id": "atomic",
    "attempt": 6,
    "revision": "0e6288bfd77e plus Office notification recovery",
    "digest": "e9351fc5e8b200cddb867f3117171f24533404d8ba8f132f71374f8758041a0f",
    "observed": "Durable staging, lost wakeup, bounded concurrent admission, deleted-owner cleanup and retry passed. Office retry settlement emitted one cost notification.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/pr-fixup-atomic.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-notification.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/pr-fixup-atomic.txt": "faa87388bcca91736e6c425eda40e3bdc442b053df55852b8e292b0ec62195aa",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-notification.txt": "952bb173d75f8bbf36d343eb229090c43cfcd69b6653cd68b06fba5141ed3d7c"
    },
    "verdict": "pass",
    "resolution": "Rechecked the Office settlement notification and carried forward the prior scenario evidence."
  },
  {
    "id": "upgrade",
    "attempt": 6,
    "revision": "0e6288bfd77e plus Office notification recovery",
    "digest": "e9351fc5e8b200cddb867f3117171f24533404d8ba8f132f71374f8758041a0f",
    "observed": "Previous stable upgrades and transaction rollback passed on SQLite and PostgreSQL 18.6. Office retry settlement emitted one cost notification.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/pr-fixup-atomic.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-notification.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/pr-fixup-atomic.txt": "faa87388bcca91736e6c425eda40e3bdc442b053df55852b8e292b0ec62195aa",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-notification.txt": "952bb173d75f8bbf36d343eb229090c43cfcd69b6653cd68b06fba5141ed3d7c"
    },
    "verdict": "pass",
    "resolution": "Rechecked the Office settlement notification and carried forward the prior scenario evidence."
  },
  {
    "id": "atomic",
    "attempt": 7,
    "revision": "05ea0a5f29a7 plus Office-disabled wiring guard",
    "digest": "aa67113b974a55744c66252ec0030b26c2d9ebe8e371469cdd4f1ee6603623f4",
    "observed": "Durable staging, lost wakeup, bounded concurrent admission, deleted-owner cleanup and retry passed. Office retry settlement emitted one cost notification. Native usage recording passed with Office disabled and no orchestrator supplied.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/pr-fixup-atomic.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-notification.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-disabled-ci.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/pr-fixup-atomic.txt": "faa87388bcca91736e6c425eda40e3bdc442b053df55852b8e292b0ec62195aa",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-notification.txt": "952bb173d75f8bbf36d343eb229090c43cfcd69b6653cd68b06fba5141ed3d7c",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-disabled-ci.txt": "1cde78ac86118cbf5e6c92ff73c4195e282d5f409455dc3358e015aeec8c03de"
    },
    "verdict": "pass",
    "resolution": "Rechecked Office-disabled construction and carried forward the prior scenario evidence."
  },
  {
    "id": "upgrade",
    "attempt": 7,
    "revision": "05ea0a5f29a7 plus Office-disabled wiring guard",
    "digest": "aa67113b974a55744c66252ec0030b26c2d9ebe8e371469cdd4f1ee6603623f4",
    "observed": "Previous stable upgrades and transaction rollback passed on SQLite and PostgreSQL 18.6. Office retry settlement emitted one cost notification. Native usage recording passed with Office disabled and no orchestrator supplied.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/pr-fixup-atomic.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-notification.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-disabled-ci.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/pr-fixup-atomic.txt": "faa87388bcca91736e6c425eda40e3bdc442b053df55852b8e292b0ec62195aa",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-notification.txt": "952bb173d75f8bbf36d343eb229090c43cfcd69b6653cd68b06fba5141ed3d7c",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-disabled-ci.txt": "1cde78ac86118cbf5e6c92ff73c4195e282d5f409455dc3358e015aeec8c03de"
    },
    "verdict": "pass",
    "resolution": "Rechecked Office-disabled construction and carried forward the prior scenario evidence."
  },
  {
    "id": "atomic",
    "attempt": 8,
    "revision": "d33807e6552b plus the cumulative admission-fence fix",
    "digest": "669a037b7e1f94884b814d129ac2e4c065d71d020e4159a9a8768cee959a349e",
    "observed": "Durable staging, lost wakeup, bounded concurrent admission, deleted-owner cleanup and retry passed. Office retry settlement emitted one cost notification. Native usage recording passed with Office disabled and no orchestrator supplied.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/pr-fixup-atomic.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-notification.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-disabled-ci.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-admission-counter-fence.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/pr-fixup-atomic.txt": "faa87388bcca91736e6c425eda40e3bdc442b053df55852b8e292b0ec62195aa",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-notification.txt": "952bb173d75f8bbf36d343eb229090c43cfcd69b6653cd68b06fba5141ed3d7c",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-disabled-ci.txt": "1cde78ac86118cbf5e6c92ff73c4195e282d5f409455dc3358e015aeec8c03de",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-admission-counter-fence.txt": "5bb1b8499fe5aa42daa7fe417fb86ae96e5ba0d9fe802a90ff91dc5d273b4d64"
    },
    "verdict": "pass",
    "resolution": "Rechecked the admission gap, stale counter endpoint, recovery and existing focused usage behavior. Earlier scenario evidence is retained."
  },
  {
    "id": "upgrade",
    "attempt": 8,
    "revision": "d33807e6552b plus the cumulative admission-fence fix",
    "digest": "669a037b7e1f94884b814d129ac2e4c065d71d020e4159a9a8768cee959a349e",
    "observed": "Previous stable upgrades and transaction rollback passed on SQLite and PostgreSQL 18.6. Office retry settlement emitted one cost notification. Native usage recording passed with Office disabled and no orchestrator supplied.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/pr-fixup-atomic.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-notification.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-disabled-ci.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-admission-counter-fence.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/pr-fixup-atomic.txt": "faa87388bcca91736e6c425eda40e3bdc442b053df55852b8e292b0ec62195aa",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-notification.txt": "952bb173d75f8bbf36d343eb229090c43cfcd69b6653cd68b06fba5141ed3d7c",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-disabled-ci.txt": "1cde78ac86118cbf5e6c92ff73c4195e282d5f409455dc3358e015aeec8c03de",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-admission-counter-fence.txt": "5bb1b8499fe5aa42daa7fe417fb86ae96e5ba0d9fe802a90ff91dc5d273b4d64"
    },
    "verdict": "pass",
    "resolution": "Rechecked the admission gap, stale counter endpoint, recovery and existing focused usage behavior. Earlier scenario evidence is retained."
  },
  {
    "id": "atomic",
    "attempt": 9,
    "revision": "58fc34347373 merged with 443305d47a31 and the SSO fixture resolution",
    "digest": "21d993bc1d370fc29a63261087822d6e91b5f26a68ac3a799c5fb263d3a24dba",
    "observed": "Durable staging, lost wakeup, bounded concurrent admission, deleted-owner cleanup and retry passed. Office retry settlement emitted one cost notification. Native usage recording passed with Office disabled and no orchestrator supplied.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/pr-fixup-atomic.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-notification.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-disabled-ci.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-admission-counter-fence.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-main-mcp-merge.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/pr-fixup-atomic.txt": "faa87388bcca91736e6c425eda40e3bdc442b053df55852b8e292b0ec62195aa",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-notification.txt": "952bb173d75f8bbf36d343eb229090c43cfcd69b6653cd68b06fba5141ed3d7c",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-disabled-ci.txt": "1cde78ac86118cbf5e6c92ff73c4195e282d5f409455dc3358e015aeec8c03de",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-admission-counter-fence.txt": "5bb1b8499fe5aa42daa7fe417fb86ae96e5ba0d9fe802a90ff91dc5d273b4d64",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-main-mcp-merge.txt": "9ab25a0ab7e9ca3fa71a4a53c9bb1219c14c4bb04a47837fad349712d84e104b"
    },
    "verdict": "pass",
    "resolution": "Rechecked the merged SSO fixture, Codex native usage and provider replacement. The earlier scenario evidence is retained."
  },
  {
    "id": "upgrade",
    "attempt": 9,
    "revision": "58fc34347373 merged with 443305d47a31 and the SSO fixture resolution",
    "digest": "21d993bc1d370fc29a63261087822d6e91b5f26a68ac3a799c5fb263d3a24dba",
    "observed": "Previous stable upgrades and transaction rollback passed on SQLite and PostgreSQL 18.6. Office retry settlement emitted one cost notification. Native usage recording passed with Office disabled and no orchestrator supplied.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/pr-fixup-atomic.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-notification.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-disabled-ci.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-admission-counter-fence.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-main-mcp-merge.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/pr-fixup-atomic.txt": "faa87388bcca91736e6c425eda40e3bdc442b053df55852b8e292b0ec62195aa",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-notification.txt": "952bb173d75f8bbf36d343eb229090c43cfcd69b6653cd68b06fba5141ed3d7c",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-disabled-ci.txt": "1cde78ac86118cbf5e6c92ff73c4195e282d5f409455dc3358e015aeec8c03de",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-admission-counter-fence.txt": "5bb1b8499fe5aa42daa7fe417fb86ae96e5ba0d9fe802a90ff91dc5d273b4d64",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-main-mcp-merge.txt": "9ab25a0ab7e9ca3fa71a4a53c9bb1219c14c4bb04a47837fad349712d84e104b"
    },
    "verdict": "pass",
    "resolution": "Rechecked the merged SSO fixture, Codex native usage and provider replacement. The earlier scenario evidence is retained."
  }
]
```
