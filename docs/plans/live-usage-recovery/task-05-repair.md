---
id: "05-repair"
specification_version: 1
title: "Read-only audit and reversible correction"
status: done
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
    "apps/backend/internal/analytics/repository/sqlite/usage_history_reviewed_correction.go",
    "apps/backend/internal/common/usagecorrection/types.go",
    "apps/backend/internal/costs/reconcile/apply.go",
    "apps/backend/internal/costs/reconcile/projection.go",
    "apps/backend/internal/costs/reconcile/reconciliation.go",
    "apps/backend/internal/costs/reconcile/reconciliation_postgres_test.go",
    "apps/backend/internal/costs/reconcile/reconciliation_round2_test.go",
    "apps/backend/internal/costs/reconcile/reconciliation_round3_test.go",
    "apps/backend/internal/costs/reconcile/reconciliation_test.go",
    "apps/backend/internal/db/sqlguard/exemptions.json",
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
    "apps/backend/internal/task/handlers/task_usage_handlers.go",
    "apps/backend/internal/task/models/usage_event.go",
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

Review corrections verified on the current working tree. Attempts 1 are the independent red findings; attempts 2 are the first green runs; attempts 3 are the round-2 review-correction runs with fresh evidence.

```json
[
  {
    "id": "audit",
    "attempt": 1,
    "revision": "35e7a8b40b4f before review corrections",
    "digest": "Historical red run before review corrections: 05-repair/audit",
    "observed": "Audit accepted evidence whose session belonged to another task/workspace, accepted conflicting evidence, restarted evidence at byte zero, and rescanned ledger rows beyond the page limit.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/review-red-findings.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/review-red-findings.txt": "fd02b309c9ccdb5859292f8fd12e4d9829890ede297d6e62ca12e7dc079d595c"
    },
    "verdict": "fail"
  },
  {
    "id": "audit",
    "attempt": 2,
    "revision": "35e7a8b40b4f with review-correction working tree changes",
    "digest": "116d8fe4bec35714046bbee9e5ccbe613a3f344bc7f4b17e308e3fc159e8b24c",
    "observed": "Read-only audit, scope/conflict rejection, bounded keyset and evidence-offset cursor, revision-bound cursor invalidation, opaque references, comparison readback, and workflow overlay tests passed; SQL-guard and docs/spec validators passed.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/task05-audit-repair.txt",
      "docs/plans/live-usage-recovery/evidence/task05-build-docs.txt",
      "docs/plans/live-usage-recovery/evidence/reviewer-recheck.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/task05-audit-repair.txt": "daae05abbc23a86068533a041f73c5347d6a452e17f883c89f17f52351466cc9",
      "docs/plans/live-usage-recovery/evidence/task05-build-docs.txt": "dccd1f9c092742918bab4c4d57cbd2722a3e2ca21be559bf994bec484e9c4c0d",
      "docs/plans/live-usage-recovery/evidence/reviewer-recheck.txt": "7615bf1fed5eb8d2cb21bb8c4cbe6e06f62400d7e8caf011ea41142bac14046b"
    },
    "verdict": "pass",
    "resolution": "Validate task/session ownership and provider proof, reject malformed/conflicting groups, bind cursor to scope/evidence/database revision, stream from byte offset, and compare session/workflow/Office/retained projections."
  },
  {
    "id": "repair",
    "attempt": 1,
    "revision": "35e7a8b40b4f before review corrections",
    "digest": "Historical red run before review corrections: 05-repair/repair",
    "observed": "Repair updated only session and Office rows, accepted evidence files as backups, and its target verifier returned nil whenever any row was accessible.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/review-red-findings.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/review-red-findings.txt": "fd02b309c9ccdb5859292f8fd12e4d9829890ede297d6e62ca12e7dc079d595c"
    },
    "verdict": "fail"
  },
  {
    "id": "repair",
    "attempt": 2,
    "revision": "35e7a8b40b4f with review-correction working tree changes",
    "digest": "116d8fe4bec35714046bbee9e5ccbe613a3f344bc7f4b17e308e3fc159e8b24c",
    "observed": "Atomic apply, repeat idempotency, undo readback, independent backup validation, session/workflow/Office/budget/retained projection updates, target lock and effective-value fences, and PostgreSQL dual-engine upgrade proof passed.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/task05-audit-repair.txt",
      "docs/plans/live-usage-recovery/evidence/task05-build-docs.txt",
      "docs/plans/live-usage-recovery/evidence/task01-upgrade-both-engines.txt",
      "docs/plans/live-usage-recovery/evidence/reviewer-recheck.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/task05-audit-repair.txt": "daae05abbc23a86068533a041f73c5347d6a452e17f883c89f17f52351466cc9",
      "docs/plans/live-usage-recovery/evidence/task05-build-docs.txt": "dccd1f9c092742918bab4c4d57cbd2722a3e2ca21be559bf994bec484e9c4c0d",
      "docs/plans/live-usage-recovery/evidence/task01-upgrade-both-engines.txt": "51ce1a2e080fe5676ba65f1c51f0c809f8107ed6a46f3d56b1c369c3c4646be6",
      "docs/plans/live-usage-recovery/evidence/reviewer-recheck.txt": "7615bf1fed5eb8d2cb21bb8c4cbe6e06f62400d7e8caf011ea41142bac14046b"
    },
    "verdict": "pass",
    "resolution": "Lock and verify every target owner, attribution, revision and effective value, require independent valid backup, overwrite only applicable materialized projections atomically, and verify readback on apply and undo."
  },
  {
    "id": "audit",
    "attempt": 3,
    "revision": "e2e8f4c06106 with round-2 review corrections merged onto origin/main 9cec5ae6671b",
    "digest": "2b0d784ec4fbfc0181f3e03b40cb9622e068875d71f47a2320eb0da2c6dbbf5a",
    "observed": "Round-2 correction: audit uses a fixed-size keyed-hash Bloom filter and evidence offsets instead of raw identity lists, requires proof derivation plus verified turn bindings, compares per-day Office periods and workflow-step bindings, and supports bounded continuation/apply at identical limits. SQLite and PostgreSQL repair tests plus reviewer round-2 and docs/sqlguard checks passed.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/task05-round2-repair.txt",
      "docs/plans/live-usage-recovery/evidence/task05-round2-build-docs.txt",
      "docs/plans/live-usage-recovery/evidence/reviewer-round2-recheck.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/task05-round2-repair.txt": "505455a84d6bc09f46c72ec384f7180dfc2be203b0937cd5ebb23264850ddd41",
      "docs/plans/live-usage-recovery/evidence/task05-round2-build-docs.txt": "02f4c957265faa4a13b0a8ea411626e02ff8d96d043bfd7f0ab0a89b6ae59b3f",
      "docs/plans/live-usage-recovery/evidence/reviewer-round2-recheck.txt": "82a674e2f76338b9963ff5652c8ae4ac494772023aabe4d050ddeeb89eab2524"
    },
    "verdict": "pass",
    "resolution": "Bound audit memory/privacy with a hashed cursor, require proved amounts and turn binding, and compare bounded period/step projections."
  },
  {
    "id": "repair",
    "attempt": 3,
    "revision": "e2e8f4c06106 with round-2 review corrections merged onto origin/main 9cec5ae6671b",
    "digest": "2b0d784ec4fbfc0181f3e03b40cb9622e068875d71f47a2320eb0da2c6dbbf5a",
    "observed": "Round-2 correction: repair rejects unproved replacement amounts, supports verified attribution moves with overlays/rollback/undo, fails closed when an installed analytics projection or fact/contribution is missing or over cap, and updates contribution metrics plus daily/lifetime summaries. SQLite apply/undo and PostgreSQL transaction-failure rollback tests passed.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/task05-round2-repair.txt",
      "docs/plans/live-usage-recovery/evidence/task05-round2-build-docs.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/task05-round2-repair.txt": "505455a84d6bc09f46c72ec384f7180dfc2be203b0937cd5ebb23264850ddd41",
      "docs/plans/live-usage-recovery/evidence/task05-round2-build-docs.txt": "02f4c957265faa4a13b0a8ea411626e02ff8d96d043bfd7f0ab0a89b6ae59b3f"
    },
    "verdict": "pass",
    "resolution": "Require proof derivation and unchanged amounts for moves, update all installed projection summaries atomically, and verify PostgreSQL rollback/undo."
  },
  {
    "id": "audit",
    "attempt": 4,
    "revision": "ae3b2aeea13f plus continuation changes",
    "digest": "631ebe8597f03a8d5b20af46170ce20a981f3fc57b88ae71cfe86f6804aacb1c",
    "observed": "Read-only bounded audit, ambiguous evidence and projection parity regressions passed.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/continuation-repair.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/continuation-repair.txt": "639f86417e62b0c4c091ce5a9c7648137dea45255eb62192680b0db9add02b20"
    },
    "verdict": "pass",
    "resolution": "Rechecked the owning scenario on the integrated branch and retained the earlier attempts."
  },
  {
    "id": "repair",
    "attempt": 4,
    "revision": "ae3b2aeea13f plus continuation changes",
    "digest": "631ebe8597f03a8d5b20af46170ce20a981f3fc57b88ae71cfe86f6804aacb1c",
    "observed": "Repair, repeat, rollback, undo, legacy boundary recovery and Office attribution move regressions passed on the applicable engines.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/continuation-repair.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/continuation-repair.txt": "639f86417e62b0c4c091ce5a9c7648137dea45255eb62192680b0db9add02b20"
    },
    "verdict": "pass",
    "resolution": "Rechecked the owning scenario on the integrated branch and retained the earlier attempts."
  },
  {
    "id": "audit",
    "attempt": 5,
    "revision": "9ec09dabcde8 plus PR review fixes",
    "digest": "10de5a480c33181adc0164a7eecc9b2600c0d6256d77b3025054478b4b6a25a5",
    "observed": "The bounded audit, dry-run, scope and conflict regressions passed.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/pr-fixup-repair.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-projection.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/pr-fixup-repair.txt": "16899b138228bf589856441cc868d4636076f78703853eb03a7134ac8c826cac",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-projection.txt": "db6a8698ce2ff1b19bca0766e3bd4397c1f14803c4c88abcdccb5b9b5e8a2b1e"
    },
    "verdict": "pass",
    "resolution": "Rechecked the affected behavior after addressing PR review."
  },
  {
    "id": "repair",
    "attempt": 5,
    "revision": "9ec09dabcde8 plus PR review fixes",
    "digest": "10de5a480c33181adc0164a7eecc9b2600c0d6256d77b3025054478b4b6a25a5",
    "observed": "Apply, repeat, rollback, undo, Office attribution, live replay fencing and recovered conversation turns passed.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/pr-fixup-repair.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-projection.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/pr-fixup-repair.txt": "16899b138228bf589856441cc868d4636076f78703853eb03a7134ac8c826cac",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-projection.txt": "db6a8698ce2ff1b19bca0766e3bd4397c1f14803c4c88abcdccb5b9b5e8a2b1e"
    },
    "verdict": "pass",
    "resolution": "Rechecked the affected behavior after addressing PR review."
  },
  {
    "id": "audit",
    "attempt": 6,
    "revision": "0e6288bfd77e plus Office notification recovery",
    "digest": "9c639635130933a5c556bc836005193c607efd681d2f7be61531dda4a6da2df9",
    "observed": "The bounded audit, dry-run, scope and conflict regressions passed. Office retry settlement emitted one cost notification.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/pr-fixup-repair.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-projection.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-notification.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/pr-fixup-repair.txt": "16899b138228bf589856441cc868d4636076f78703853eb03a7134ac8c826cac",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-projection.txt": "db6a8698ce2ff1b19bca0766e3bd4397c1f14803c4c88abcdccb5b9b5e8a2b1e",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-notification.txt": "952bb173d75f8bbf36d343eb229090c43cfcd69b6653cd68b06fba5141ed3d7c"
    },
    "verdict": "pass",
    "resolution": "Rechecked the Office settlement notification and carried forward the prior scenario evidence."
  },
  {
    "id": "repair",
    "attempt": 6,
    "revision": "0e6288bfd77e plus Office notification recovery",
    "digest": "9c639635130933a5c556bc836005193c607efd681d2f7be61531dda4a6da2df9",
    "observed": "Apply, repeat, rollback, undo, Office attribution, live replay fencing and recovered conversation turns passed. Office retry settlement emitted one cost notification.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/pr-fixup-repair.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-projection.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-notification.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/pr-fixup-repair.txt": "16899b138228bf589856441cc868d4636076f78703853eb03a7134ac8c826cac",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-projection.txt": "db6a8698ce2ff1b19bca0766e3bd4397c1f14803c4c88abcdccb5b9b5e8a2b1e",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-notification.txt": "952bb173d75f8bbf36d343eb229090c43cfcd69b6653cd68b06fba5141ed3d7c"
    },
    "verdict": "pass",
    "resolution": "Rechecked the Office settlement notification and carried forward the prior scenario evidence."
  },
  {
    "id": "audit",
    "attempt": 7,
    "revision": "d33807e6552b plus the cumulative admission-fence fix",
    "digest": "fe575991b1f123366cd1484d866a827359270c97fa9682be1ad8408f2d149260",
    "observed": "The bounded audit, dry-run, scope and conflict regressions passed. Office retry settlement emitted one cost notification.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/pr-fixup-repair.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-projection.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-notification.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-admission-counter-fence.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/pr-fixup-repair.txt": "16899b138228bf589856441cc868d4636076f78703853eb03a7134ac8c826cac",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-projection.txt": "db6a8698ce2ff1b19bca0766e3bd4397c1f14803c4c88abcdccb5b9b5e8a2b1e",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-notification.txt": "952bb173d75f8bbf36d343eb229090c43cfcd69b6653cd68b06fba5141ed3d7c",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-admission-counter-fence.txt": "5bb1b8499fe5aa42daa7fe417fb86ae96e5ba0d9fe802a90ff91dc5d273b4d64"
    },
    "verdict": "pass",
    "resolution": "Rechecked the integrated SQLite workflow and source selection with the admission-fence change. Earlier scenario evidence is retained."
  },
  {
    "id": "repair",
    "attempt": 7,
    "revision": "d33807e6552b plus the cumulative admission-fence fix",
    "digest": "fe575991b1f123366cd1484d866a827359270c97fa9682be1ad8408f2d149260",
    "observed": "Apply, repeat, rollback, undo, Office attribution, live replay fencing and recovered conversation turns passed. Office retry settlement emitted one cost notification.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/pr-fixup-repair.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-projection.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-notification.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-admission-counter-fence.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/pr-fixup-repair.txt": "16899b138228bf589856441cc868d4636076f78703853eb03a7134ac8c826cac",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-projection.txt": "db6a8698ce2ff1b19bca0766e3bd4397c1f14803c4c88abcdccb5b9b5e8a2b1e",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-notification.txt": "952bb173d75f8bbf36d343eb229090c43cfcd69b6653cd68b06fba5141ed3d7c",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-admission-counter-fence.txt": "5bb1b8499fe5aa42daa7fe417fb86ae96e5ba0d9fe802a90ff91dc5d273b4d64"
    },
    "verdict": "pass",
    "resolution": "Rechecked the integrated SQLite workflow and source selection with the admission-fence change. Earlier scenario evidence is retained."
  },
  {
    "id": "audit",
    "attempt": 8,
    "revision": "58fc34347373 merged with 443305d47a31 and the SSO fixture resolution",
    "digest": "45d8cbb9b2eefb5d0f864784d3ca0efb70b724fcdddf2a7c0836a4f8cc2f0d69",
    "observed": "The bounded audit, dry-run, scope and conflict regressions passed. Office retry settlement emitted one cost notification.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/pr-fixup-repair.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-projection.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-notification.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-admission-counter-fence.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-main-mcp-merge.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/pr-fixup-repair.txt": "16899b138228bf589856441cc868d4636076f78703853eb03a7134ac8c826cac",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-projection.txt": "db6a8698ce2ff1b19bca0766e3bd4397c1f14803c4c88abcdccb5b9b5e8a2b1e",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-notification.txt": "952bb173d75f8bbf36d343eb229090c43cfcd69b6653cd68b06fba5141ed3d7c",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-admission-counter-fence.txt": "5bb1b8499fe5aa42daa7fe417fb86ae96e5ba0d9fe802a90ff91dc5d273b4d64",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-main-mcp-merge.txt": "9ab25a0ab7e9ca3fa71a4a53c9bb1219c14c4bb04a47837fad349712d84e104b"
    },
    "verdict": "pass",
    "resolution": "Rechecked the merged startup and usage-admission boundaries. The earlier scenario evidence is retained."
  },
  {
    "id": "repair",
    "attempt": 8,
    "revision": "58fc34347373 merged with 443305d47a31 and the SSO fixture resolution",
    "digest": "45d8cbb9b2eefb5d0f864784d3ca0efb70b724fcdddf2a7c0836a4f8cc2f0d69",
    "observed": "Apply, repeat, rollback, undo, Office attribution, live replay fencing and recovered conversation turns passed. Office retry settlement emitted one cost notification.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/pr-fixup-repair.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-projection.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-notification.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-admission-counter-fence.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-main-mcp-merge.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/pr-fixup-repair.txt": "16899b138228bf589856441cc868d4636076f78703853eb03a7134ac8c826cac",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-projection.txt": "db6a8698ce2ff1b19bca0766e3bd4397c1f14803c4c88abcdccb5b9b5e8a2b1e",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-notification.txt": "952bb173d75f8bbf36d343eb229090c43cfcd69b6653cd68b06fba5141ed3d7c",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-admission-counter-fence.txt": "5bb1b8499fe5aa42daa7fe417fb86ae96e5ba0d9fe802a90ff91dc5d273b4d64",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-main-mcp-merge.txt": "9ab25a0ab7e9ca3fa71a4a53c9bb1219c14c4bb04a47837fad349712d84e104b"
    },
    "verdict": "pass",
    "resolution": "Rechecked the merged startup and usage-admission boundaries. The earlier scenario evidence is retained."
  }
]
```
