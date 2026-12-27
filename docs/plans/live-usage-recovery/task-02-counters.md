---
id: "02-counters"
specification_version: 1
title: "OpenCode cumulative spend across adapters"
status: done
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
    ".changelog/pr-6031.json",
    "apps/backend/cmd/usage-reconcile/main.go",
    "apps/backend/internal/agent/runtime/agentctl/control.go",
    "apps/backend/internal/agent/runtime/lifecycle/container.go",
    "apps/backend/internal/agent/runtime/lifecycle/docker_launch.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_docker.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_operations.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_ssh_operations.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_standalone.go",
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
    "apps/backend/internal/agentctl/server/adapter/transport/shared/usage_identity.go",
    "apps/backend/internal/agentctl/server/adapter/transport/shared/usage_identity_test.go",
    "apps/backend/internal/agentctl/server/config/config.go",
    "apps/backend/internal/agentctl/server/instance/instance.go",
    "apps/backend/internal/agentctl/server/instance/manager.go",
    "apps/backend/internal/agentctl/server/instance/manager_usage_identity_test.go",
    "apps/backend/internal/agentctl/server/process/manager.go",
    "apps/backend/internal/agentctl/server/process/manager_usage_identity_test.go",
    "apps/backend/internal/agentctl/types/streams/agent.go",
    "apps/backend/internal/analytics/repository/sqlite/live_usage_recovery_integration_test.go",
    "apps/backend/internal/analytics/repository/sqlite/live_usage_recovery_test.go",
    "apps/backend/internal/common/usagecorrection/types.go",
    "apps/backend/internal/costs/reconcile/apply.go",
    "apps/backend/internal/costs/reconcile/projection.go",
    "apps/backend/internal/costs/reconcile/reconciliation.go",
    "apps/backend/internal/costs/reconcile/reconciliation_postgres_test.go",
    "apps/backend/internal/costs/reconcile/reconciliation_round2_test.go",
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

Review corrections verified on the current working tree. Attempts 1 are the independent red findings; attempts 2 are the first green runs; attempts 3 are the round-2 review-correction runs with fresh evidence.

```json
[
  {
    "id": "counter",
    "attempt": 1,
    "revision": "35e7a8b40b4f before review corrections",
    "digest": "Historical red run before review corrections: 02-counters/counter",
    "observed": "Restored sessions without a replay-created tracker reported fresh, and quantizer overflow was accepted.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/review-red-findings.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/review-red-findings.txt": "fd02b309c9ccdb5859292f8fd12e4d9829890ede297d6e62ca12e7dc079d595c"
    },
    "verdict": "fail"
  },
  {
    "id": "counter",
    "attempt": 2,
    "revision": "35e7a8b40b4f with review-correction working tree changes",
    "digest": "5f0ca74495411f08838b0608d58314a98cb4eb289b6e1327bf7dd91a90075813",
    "observed": "OpenCode counter recovery and restore-without-tracker passed with restored mode, checked quantization overflow rejection, account/epoch-scoped counter keys, and opaque correlation IDs. Reviewer regression tests also pass.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/task02-counters.txt",
      "docs/plans/live-usage-recovery/evidence/reviewer-recheck.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/task02-counters.txt": "cb91b78fe70292ae0dd6075d31f5e89de3f8e3d23caee97ff27b1c40b6fcad4a",
      "docs/plans/live-usage-recovery/evidence/reviewer-recheck.txt": "7615bf1fed5eb8d2cb21bb8c4cbe6e06f62400d7e8caf011ea41142bac14046b"
    },
    "verdict": "pass",
    "resolution": "Persist restored intent separately, scope counter keys by provider account and epoch, reject overflowing USD quantization, and retain the durable high water."
  },
  {
    "id": "boundary",
    "attempt": 1,
    "revision": "35e7a8b40b4f before review corrections",
    "digest": "Historical red run before review corrections: 02-counters/boundary",
    "observed": "A trusted replay baseline of 197750 against high water 197500 charged 300 instead of the proved 50 delta.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/review-red-findings.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/review-red-findings.txt": "fd02b309c9ccdb5859292f8fd12e4d9829890ede297d6e62ca12e7dc079d595c"
    },
    "verdict": "fail"
  },
  {
    "id": "boundary",
    "attempt": 2,
    "revision": "35e7a8b40b4f with review-correction working tree changes",
    "digest": "5f0ca74495411f08838b0608d58314a98cb4eb289b6e1327bf7dd91a90075813",
    "observed": "TestWriter_EndToEnd_CounterBoundaries and TestWriterTrustedBaselineBoundsFirstObservation passed: trusted baseline bounds the delta to 50, stale decreases keep high water, and concurrent first insert/revision updates are fenced. Reviewer regression tests also pass.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/task02-counters.txt",
      "docs/plans/live-usage-recovery/evidence/reviewer-recheck.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/task02-counters.txt": "cb91b78fe70292ae0dd6075d31f5e89de3f8e3d23caee97ff27b1c40b6fcad4a",
      "docs/plans/live-usage-recovery/evidence/reviewer-recheck.txt": "7615bf1fed5eb8d2cb21bb8c4cbe6e06f62400d7e8caf011ea41142bac14046b"
    },
    "verdict": "pass",
    "resolution": "Apply the trusted baseline as an effective start floor on existing and first-insert counters and fence counter revision updates."
  },
  {
    "id": "counter",
    "attempt": 3,
    "revision": "e2e8f4c06106 with round-2 review corrections merged onto origin/main 9cec5ae6671b",
    "digest": "b6b2161ec1b23f95c7bf8c7d92d8202b4b3d303da66f4899bc46c9b16a12ae0f",
    "observed": "Round-2 correction: ACP requires verified account and epoch identity; unverified cumulative samples record a missing_counter_identity gap instead of sharing default/current counters. OpenCode counter recovery/restore/identity-gap and writer counter boundary tests passed with race; reviewer round-2 TestAdjacentReplay and TestReviewFirstObservation passed.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/task02-round2-counters.txt",
      "docs/plans/live-usage-recovery/evidence/reviewer-round2-recheck.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/task02-round2-counters.txt": "2a7f202785b32677ed549bd3925554b2d5e61491cf94ae9f66dfa9b4420b1332",
      "docs/plans/live-usage-recovery/evidence/reviewer-round2-recheck.txt": "82a674e2f76338b9963ff5652c8ae4ac494772023aabe4d050ddeeb89eab2524"
    },
    "verdict": "pass",
    "resolution": "Withhold cumulative accounting when verified counter identity is absent, and verify replay idempotency across sessions."
  },
  {
    "id": "boundary",
    "attempt": 3,
    "revision": "e2e8f4c06106 with round-2 review corrections merged onto origin/main 9cec5ae6671b",
    "digest": "b6b2161ec1b23f95c7bf8c7d92d8202b4b3d303da66f4899bc46c9b16a12ae0f",
    "observed": "Round-2 correction: counter boundaries retain trusted baseline bounded deltas, stale decrease high-water behavior, staged FIFO retry occurrence and reviewed identity gaps. ACP/session and writer boundary suites passed with race; reviewer round-2 ACP TestReviewUpgrade passed.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/task02-round2-counters.txt",
      "docs/plans/live-usage-recovery/evidence/reviewer-round2-recheck.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/task02-round2-counters.txt": "2a7f202785b32677ed549bd3925554b2d5e61491cf94ae9f66dfa9b4420b1332",
      "docs/plans/live-usage-recovery/evidence/reviewer-round2-recheck.txt": "82a674e2f76338b9963ff5652c8ae4ac494772023aabe4d050ddeeb89eab2524"
    },
    "verdict": "pass",
    "resolution": "Re-ran ACP tracker, session baseline and writer counter-boundary suites with the reviewed identity rules."
  },
  {
    "id": "counter",
    "attempt": 4,
    "revision": "ae3b2aeea13f plus continuation changes",
    "digest": "2f108dfed2e0135d3281cbd2e24bc1b3787b4d6c391b13619d62c23090143f56",
    "observed": "The OpenCode cumulative and resumed counter fixtures passed.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/continuation-counters.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/continuation-counters.txt": "6aedd0e28ce1734dd7050187a054db7c175c88a8be47c4275d6e2ad6614c584d"
    },
    "verdict": "pass",
    "resolution": "Rechecked the owning scenario on the integrated branch and retained the earlier attempts."
  },
  {
    "id": "boundary",
    "attempt": 4,
    "revision": "ae3b2aeea13f plus continuation changes",
    "digest": "2f108dfed2e0135d3281cbd2e24bc1b3787b4d6c391b13619d62c23090143f56",
    "observed": "The writer applied proved baselines and withheld unproved counter intervals.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/continuation-counters.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/continuation-counters.txt": "6aedd0e28ce1734dd7050187a054db7c175c88a8be47c4275d6e2ad6614c584d"
    },
    "verdict": "pass",
    "resolution": "Rechecked the owning scenario on the integrated branch and retained the earlier attempts."
  },
  {
    "id": "counter",
    "attempt": 5,
    "revision": "9ec09dabcde8 plus PR review fixes",
    "digest": "6af52027ef59d9401a70c595af2b4c32d1bf5580dc2f2f5b99ffc154ae619786",
    "observed": "OpenCode cumulative values and restored counter fixtures passed.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/pr-fixup-counters.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/pr-fixup-counters.txt": "ab2d91f8c7e3f77c34947e55fa35f16d85d304491d25b79847fc5c6cf72221cd"
    },
    "verdict": "pass",
    "resolution": "Rechecked the affected behavior after addressing PR review."
  },
  {
    "id": "boundary",
    "attempt": 5,
    "revision": "9ec09dabcde8 plus PR review fixes",
    "digest": "6af52027ef59d9401a70c595af2b4c32d1bf5580dc2f2f5b99ffc154ae619786",
    "observed": "A missing counter endpoint fences the interval and a later sample safely reanchors it while preserving independently measured tokens.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/pr-fixup-counters.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/pr-fixup-counters.txt": "ab2d91f8c7e3f77c34947e55fa35f16d85d304491d25b79847fc5c6cf72221cd"
    },
    "verdict": "pass",
    "resolution": "Rechecked the affected behavior after addressing PR review."
  },
  {
    "id": "counter",
    "attempt": 6,
    "revision": "0e6288bfd77e plus Office notification recovery",
    "digest": "fe52b6684f6f37c153d2359a0ed782ed12fddbc7ef82ef858d16a75fc5659688",
    "observed": "OpenCode cumulative values and restored counter fixtures passed. Office retry settlement emitted one cost notification.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/pr-fixup-counters.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-notification.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/pr-fixup-counters.txt": "ab2d91f8c7e3f77c34947e55fa35f16d85d304491d25b79847fc5c6cf72221cd",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-notification.txt": "952bb173d75f8bbf36d343eb229090c43cfcd69b6653cd68b06fba5141ed3d7c"
    },
    "verdict": "pass",
    "resolution": "Rechecked the Office settlement notification and carried forward the prior scenario evidence."
  },
  {
    "id": "boundary",
    "attempt": 6,
    "revision": "0e6288bfd77e plus Office notification recovery",
    "digest": "fe52b6684f6f37c153d2359a0ed782ed12fddbc7ef82ef858d16a75fc5659688",
    "observed": "A missing counter endpoint fences the interval and a later sample safely reanchors it while preserving independently measured tokens. Office retry settlement emitted one cost notification.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/pr-fixup-counters.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-notification.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/pr-fixup-counters.txt": "ab2d91f8c7e3f77c34947e55fa35f16d85d304491d25b79847fc5c6cf72221cd",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-notification.txt": "952bb173d75f8bbf36d343eb229090c43cfcd69b6653cd68b06fba5141ed3d7c"
    },
    "verdict": "pass",
    "resolution": "Rechecked the Office settlement notification and carried forward the prior scenario evidence."
  },
  {
    "id": "counter",
    "attempt": 7,
    "revision": "d33807e6552b plus the cumulative admission-fence fix",
    "digest": "3201fbfd99e2ca848698ba48eaff6fe10adb0482f85b462ec300dabac5e20320",
    "observed": "OpenCode cumulative values and restored counter fixtures passed. Office retry settlement emitted one cost notification.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/pr-fixup-counters.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-notification.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-admission-counter-fence.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/pr-fixup-counters.txt": "ab2d91f8c7e3f77c34947e55fa35f16d85d304491d25b79847fc5c6cf72221cd",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-notification.txt": "952bb173d75f8bbf36d343eb229090c43cfcd69b6653cd68b06fba5141ed3d7c",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-admission-counter-fence.txt": "5bb1b8499fe5aa42daa7fe417fb86ae96e5ba0d9fe802a90ff91dc5d273b4d64"
    },
    "verdict": "pass",
    "resolution": "Rechecked the admission gap, stale counter endpoint, recovery and existing focused usage behavior. Earlier scenario evidence is retained."
  },
  {
    "id": "boundary",
    "attempt": 7,
    "revision": "d33807e6552b plus the cumulative admission-fence fix",
    "digest": "3201fbfd99e2ca848698ba48eaff6fe10adb0482f85b462ec300dabac5e20320",
    "observed": "A missing counter endpoint fences the interval and a later sample safely reanchors it while preserving independently measured tokens. Office retry settlement emitted one cost notification.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/pr-fixup-counters.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-notification.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-admission-counter-fence.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/pr-fixup-counters.txt": "ab2d91f8c7e3f77c34947e55fa35f16d85d304491d25b79847fc5c6cf72221cd",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-notification.txt": "952bb173d75f8bbf36d343eb229090c43cfcd69b6653cd68b06fba5141ed3d7c",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-admission-counter-fence.txt": "5bb1b8499fe5aa42daa7fe417fb86ae96e5ba0d9fe802a90ff91dc5d273b4d64"
    },
    "verdict": "pass",
    "resolution": "Rechecked the admission gap, stale counter endpoint, recovery and existing focused usage behavior. Earlier scenario evidence is retained."
  },
  {
    "id": "counter",
    "attempt": 8,
    "revision": "58fc34347373 merged with 443305d47a31 and the SSO fixture resolution",
    "digest": "ebff46627a0d7c1b9b64335f1d6da8a8d99f71bb466ed9c19f5b32ee92b8201d",
    "observed": "OpenCode cumulative values and restored counter fixtures passed. Office retry settlement emitted one cost notification.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/pr-fixup-counters.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-notification.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-admission-counter-fence.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-main-mcp-merge.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/pr-fixup-counters.txt": "ab2d91f8c7e3f77c34947e55fa35f16d85d304491d25b79847fc5c6cf72221cd",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-notification.txt": "952bb173d75f8bbf36d343eb229090c43cfcd69b6653cd68b06fba5141ed3d7c",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-admission-counter-fence.txt": "5bb1b8499fe5aa42daa7fe417fb86ae96e5ba0d9fe802a90ff91dc5d273b4d64",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-main-mcp-merge.txt": "9ab25a0ab7e9ca3fa71a4a53c9bb1219c14c4bb04a47837fad349712d84e104b"
    },
    "verdict": "pass",
    "resolution": "Rechecked the merged SSO fixture, Codex native usage and provider replacement. The earlier scenario evidence is retained."
  },
  {
    "id": "boundary",
    "attempt": 8,
    "revision": "58fc34347373 merged with 443305d47a31 and the SSO fixture resolution",
    "digest": "ebff46627a0d7c1b9b64335f1d6da8a8d99f71bb466ed9c19f5b32ee92b8201d",
    "observed": "A missing counter endpoint fences the interval and a later sample safely reanchors it while preserving independently measured tokens. Office retry settlement emitted one cost notification.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/pr-fixup-counters.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-notification.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-admission-counter-fence.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-main-mcp-merge.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/pr-fixup-counters.txt": "ab2d91f8c7e3f77c34947e55fa35f16d85d304491d25b79847fc5c6cf72221cd",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-notification.txt": "952bb173d75f8bbf36d343eb229090c43cfcd69b6653cd68b06fba5141ed3d7c",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-admission-counter-fence.txt": "5bb1b8499fe5aa42daa7fe417fb86ae96e5ba0d9fe802a90ff91dc5d273b4d64",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-main-mcp-merge.txt": "9ab25a0ab7e9ca3fa71a4a53c9bb1219c14c4bb04a47837fad349712d84e104b"
    },
    "verdict": "pass",
    "resolution": "Rechecked the merged SSO fixture, Codex native usage and provider replacement. The earlier scenario evidence is retained."
  }
]
```
