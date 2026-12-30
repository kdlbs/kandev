---
id: "01-expiry"
specification_version: 1
title: "Expire receipts past protected evidence"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-PLATFORM-DELIVERY-RECLAMATION-001
acceptance_criteria:
  - AC-PLATFORM-DELIVERY-RECLAMATION-001.1
  - AC-PLATFORM-DELIVERY-RECLAMATION-001.2
  - AC-PLATFORM-DELIVERY-RECLAMATION-001.3
  - AC-PLATFORM-DELIVERY-RECLAMATION-001.4
system_design:
  - ../../specs/platform/system-design/automatic-delivery-reclamation.md
---

# Task 01. Expire receipts past protected evidence

## Summary

Advance the replay checkpoint past protected evidence and remove each expired
receipt on its own proof. Visit streams with bounded work, so one blocked stream
cannot delay the others.

## In scope

- Implement the stop, remove and retain outcomes in the existing locked transaction. Delete by exact position.
- Judge nonterminal events without the earlier-terminal condition. Judge each terminal by its own proof.
- Replace the cross-stream receipt sort with a limited cursor page and exact next-position lookup in every selection path.
- Use one accepted-outcome list that includes `stopped_recovery`. Add `mcp_startup_warning` to the SQL control types.
- Keep the cleanup phase open until both discovery sources are empty.
- Restart the retry delay after a pass that removed data and failed only at batch deadlines.
- Report removed and retained counts by bounded reason, and the discovery source on deadlines.

## Out of scope

Changes to the replay window, grace, hash format, retention format or schema.
Settlement of historical turns. Removal of retained evidence below the checkpoint.

## Acceptance

- With a protected first event, all later expired receipts that pass their own proof are removed, and every protected row and effect remains.
- Replay, acknowledgment recovery, late settlement and the supported rollback reader work with retained rows below the checkpoint.
- Both engines visit a bounded number of keys per batch without a sort that scales with receipts.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".changelog/pr-6405.json",
    "apps/backend/internal/agent/runtime/lifecycle/agent_delivery_retention_test.go",
    "apps/backend/internal/task/deliveryretention/discovery.go",
    "apps/backend/internal/task/deliveryretention/worker.go",
    "apps/backend/internal/task/deliveryretention/worker_batches.go",
    "apps/backend/internal/task/deliveryretention/worker_expiry_test.go",
    "apps/backend/internal/task/deliveryretention/worker_protected_sweep_test.go",
    "apps/backend/internal/task/models/agent_delivery.go",
    "apps/backend/internal/task/repository/repoerrors/agent_delivery.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_receipt_discovery_plan_test.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_retention.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_retention_bounds_test.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_retention_candidates.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_retention_controls_test.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_retention_direct_test.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_retention_discovery.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_retention_events.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_retention_events_test.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_retention_expiry.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_retention_expiry_test.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_retention_historical_test.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_retention_idle_preflight_test.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_retention_preflight.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_retention_preview.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_retention_progress_only.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_retention_progress_only_test.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_retention_prompt_test.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_retention_prompts.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_retention_proof.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_retention_protected_sweep_test.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_retention_scan_test.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_retention_storage_due_test.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_retention_storage_selection_test.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_retention_storage_test.go",
    "docs/agent-observability.md",
    "docs/decisions/2026-12-28-delivery-expiry-past-protected-evidence.md",
    "docs/plans/delivery-receipt-discovery-plan/plan.md",
    "docs/public/operations.md",
    "docs/specs/platform/requirements/backend-agent-delivery-retention.md",
    "docs/specs/platform/system-design/backend-agent-delivery-retention-throughput.md",
    "docs/specs/platform/system-design/backend-agent-delivery-retention.md",
    "docs/specs/platform/system-design/delivery-stream-storage.md"
  ],
  "scenarios": [
    {
      "id": "expiry",
      "ac": [
        "AC-PLATFORM-DELIVERY-RECLAMATION-001.1"
      ],
      "owner": "01-expiry",
      "setup": "Seed one stream per protected reason, each with a protected first event and expired removable events after it. Include a recent event, a sequence gap, a payload larger than the batch byte budget, and a separate normal payload that only fits a fresh batch.",
      "action": "Run default cleanup until idle on both engines.",
      "expected": "Only removable receipts and their generic effects are gone. Protected rows and effects are identical. The oversized payload is retained while the checkpoint advances past it. The checkpoint stops before the gap, the recent event and the payload that only waits for batch capacity.",
      "check": "TestDeliveryRetentionExpiryPastProtected, TestDeliveryRetentionExpiryStopsBeforeTransientPosition, TestDeliveryRetentionExpiryPayloadCapacity and TestDeliveryRetentionTaskArchivedBlockKeepsPromptPayload on SQLite and PostgreSQL",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "replay",
      "ac": [
        "AC-PLATFORM-DELIVERY-RECLAMATION-001.2"
      ],
      "owner": "01-expiry",
      "setup": "Expire a stream that retains a block-resolved terminal and a permission request.",
      "action": "Replay removed and retained positions, lose an acknowledgment, reopen, then settle the terminal with a valid outcome.",
      "expected": "Each replay returns the expired result without an action. The peer acknowledges the projected cursor. The terminal settles once. Conversation, usage and audit rows are unchanged.",
      "check": "TestDeliveryRetentionExpiryReplay on both engines and TestExpiredReplayWithRetainedEvidence in lifecycle",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "rollback",
      "ac": [
        "AC-PLATFORM-DELIVERY-RECLAMATION-001.2"
      ],
      "owner": "01-expiry",
      "setup": "Create a database that has retained rows below the checkpoint.",
      "action": "Open it with the supported previous release binary in a disposable home, receive new events, run cleanup, then reopen it with the new binary.",
      "expected": "Both binaries start. Neither repeats work nor deletes retained evidence. New events project in order.",
      "check": "Local run of the previous release binary against the fixture database",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "bounded",
      "ac": [
        "AC-PLATFORM-DELIVERY-RECLAMATION-001.3"
      ],
      "owner": "01-expiry",
      "setup": "Seed a protected head with a large suffix, empty streams, a later due stream and eligible prompt and raw payloads. Resume from an old midstream hint.",
      "action": "Run batches at limits 1 and 50. Pause after discovery, replace an owner, cancel before commit, restart and wrap.",
      "expected": "Visited keys stay within the batch budget. Later work drains. Interrupted batches change nothing. An idle sweep at reset opens no writer.",
      "check": "TestDeliveryRetentionExpiryBudget with SQLite EXPLAIN QUERY PLAN and PostgreSQL EXPLAIN ANALYZE, plus TestDeliveryRetentionWorkerRepeatsProductiveSweep, TestDeliveryRetentionWorkerFinishesReceiptSweepAfterPayloadWrap, TestDeliveryRetentionWorkerDeadlineBackoffFollowsCleanup and the existing idle and progress tests",
      "surfaces": []
    },
    {
      "id": "diagnostics",
      "ac": [
        "AC-PLATFORM-DELIVERY-RECLAMATION-001.4"
      ],
      "owner": "01-expiry",
      "setup": "Use a fake worker clock, mixed retained reasons and a discovery deadline.",
      "action": "Run a retain-only batch, a removal batch and a failed batch.",
      "expected": "Logs separate removed, retained and deadline counts, show partial coverage and contain no identifiers. A retain-only advance continues the pass.",
      "check": "TestDeliveryRetentionExpiryDiagnostics in the worker package",
      "surfaces": []
    }
  ]
}
```

## Verification

Run the expiry, replay and rollback scenarios before the other parts. If the
previous release cannot use the fixture database, stop and return to design.
The most likely defect is a checkpoint that passes an event which only waits for
capacity. Assert that no removable row stays below the checkpoint after a full
drain. Existing controls tests expect an unknown type to stop advancement. Change
that expectation to retained evidence and keep the assertion that its row survives.
A plan with a limit after a receipt sort fails, even with fast timing.

```bash
set -e
test -n "$KANDEV_TEST_POSTGRES_DSN"
(cd apps/backend && go test -trimpath -race ./internal/task/repository/sqlite -run '^TestDeliveryRetention(Expiry.*|Control.*|SkipsWriterForUnexpiredReceipts|AdvancesPastFullPinnedReceiptPage|WrapsPastProtectedReceiptTail|ChecksReceiptPageWhenPrimaryFrontierIsUnchanged|ProtectedPage.*|ProgressOnly.*|ResetIdle.*|TaskArchivedBlock.*)$' -count=1 -v)
(cd apps/backend && go test -trimpath ./internal/task/deliveryretention ./internal/agent/runtime/lifecycle -run '^Test(DeliveryRetention.*|ExpiredReplayWithRetainedEvidence)$' -count=1)
(cd apps/backend && go run ./cmd/sqlguard ./internal)
(cd apps/backend && go test -trimpath -race ./internal/persistence/storeconformance -count=1)
```

## Files likely touched

- `.changelog/pr-6405.json`
- `apps/backend/internal/agent/runtime/lifecycle/agent_delivery_retention_test.go`
- `apps/backend/internal/task/deliveryretention/discovery.go`
- `apps/backend/internal/task/deliveryretention/worker.go`
- `apps/backend/internal/task/deliveryretention/worker_batches.go`
- `apps/backend/internal/task/deliveryretention/worker_expiry_test.go`
- `apps/backend/internal/task/deliveryretention/worker_protected_sweep_test.go`
- `apps/backend/internal/task/models/agent_delivery.go`
- `apps/backend/internal/task/repository/repoerrors/agent_delivery.go`
- `apps/backend/internal/task/repository/sqlite/agent_delivery_receipt_discovery_plan_test.go`
- `apps/backend/internal/task/repository/sqlite/agent_delivery_retention.go`
- `apps/backend/internal/task/repository/sqlite/agent_delivery_retention_bounds_test.go`
- `apps/backend/internal/task/repository/sqlite/agent_delivery_retention_candidates.go`
- `apps/backend/internal/task/repository/sqlite/agent_delivery_retention_controls_test.go`
- `apps/backend/internal/task/repository/sqlite/agent_delivery_retention_direct_test.go`
- `apps/backend/internal/task/repository/sqlite/agent_delivery_retention_discovery.go`
- `apps/backend/internal/task/repository/sqlite/agent_delivery_retention_events.go`
- `apps/backend/internal/task/repository/sqlite/agent_delivery_retention_events_test.go`
- `apps/backend/internal/task/repository/sqlite/agent_delivery_retention_expiry.go`
- `apps/backend/internal/task/repository/sqlite/agent_delivery_retention_expiry_test.go`
- `apps/backend/internal/task/repository/sqlite/agent_delivery_retention_historical_test.go`
- `apps/backend/internal/task/repository/sqlite/agent_delivery_retention_idle_preflight_test.go`
- `apps/backend/internal/task/repository/sqlite/agent_delivery_retention_preflight.go`
- `apps/backend/internal/task/repository/sqlite/agent_delivery_retention_preview.go`
- `apps/backend/internal/task/repository/sqlite/agent_delivery_retention_progress_only.go`
- `apps/backend/internal/task/repository/sqlite/agent_delivery_retention_progress_only_test.go`
- `apps/backend/internal/task/repository/sqlite/agent_delivery_retention_prompt_test.go`
- `apps/backend/internal/task/repository/sqlite/agent_delivery_retention_prompts.go`
- `apps/backend/internal/task/repository/sqlite/agent_delivery_retention_proof.go`
- `apps/backend/internal/task/repository/sqlite/agent_delivery_retention_protected_sweep_test.go`
- `apps/backend/internal/task/repository/sqlite/agent_delivery_retention_scan_test.go`
- `apps/backend/internal/task/repository/sqlite/agent_delivery_retention_storage_due_test.go`
- `apps/backend/internal/task/repository/sqlite/agent_delivery_retention_storage_selection_test.go`
- `apps/backend/internal/task/repository/sqlite/agent_delivery_retention_storage_test.go`
- `docs/agent-observability.md`
- `docs/decisions/2026-12-28-delivery-expiry-past-protected-evidence.md`
- `docs/plans/delivery-receipt-discovery-plan/plan.md`
- `docs/public/operations.md`
- `docs/specs/platform/requirements/backend-agent-delivery-retention.md`
- `docs/specs/platform/system-design/backend-agent-delivery-retention-throughput.md`
- `docs/specs/platform/system-design/backend-agent-delivery-retention.md`
- `docs/specs/platform/system-design/delivery-stream-storage.md`

## Dependencies

None.

## Risks

- A transient condition classified as retained leaves a removable row in place until session deletion.
- A reader that treats the checkpoint as settlement proof would accept an unsettled terminal. Check every use of `retired_sequence`.

## Parallelism

parallel-safe

## Inputs

Use the design section for REQ-PLATFORM-DELIVERY-RECLAMATION-001 and the
[expiry decision](../../decisions/2026-12-28-delivery-expiry-past-protected-evidence.md).
Reuse the retention fixtures and barrier hooks in the existing owner tests.

## Results

The focused tests pass with the race detector on SQLite and PostgreSQL. The full
retention selection has 248 tests: 244 pass and 4 opt-in drivers skip. SQL guard
and store conformance pass.

The rehearsal exposed two worker defects that the first tests missed. Productive
passes with an expired batch increased the retry delay, and an empty payload page
ended a phase before the receipt backlog. Both have regression tests.

Review then found two more defects. A repeated sweep erased the payload of a retained
terminal, because the earlier-terminal search starts after the checkpoint. Passes
that only retained rows also restarted the retry delay. Both failed a regression
test before the fix and pass on the final code. Two tests that use the real 250 ms
batch limit first timed out while about ten race-enabled jobs ran at once. They
passed four repeats, and their complete shard passed without that load.

Review corrected the scenario contract to keep oversized payload retention
separate from temporary batch-capacity waits. A full protected payload page
that leaves the discovery vector unchanged now counts as one empty source so
receipt cleanup continues in the same pass.

```json
[{"id": "expiry", "attempt": 1, "revision": "1344827998eebb0c8d4360f71a19260f4f443616+dirty", "digest": "8c1389bd51173364e3f7ee09e66849e056de7899ac820c066a017a34ddb97f86", "observed": "Every protected reason retained its row and effects while later proven receipts were removed on both engines. The checkpoint stopped before the gap, the recent event and the unloaded payload.", "evidence": ["~/.cache/kdev-control/runs/automatic-delivery-reclamation/01-expiry.log", "~/.cache/kdev-control/runs/automatic-delivery-reclamation/01-controls.log", "~/.cache/kdev-control/runs/automatic-delivery-reclamation/01-suite.log"], "sha256": {"~/.cache/kdev-control/runs/automatic-delivery-reclamation/01-expiry.log": "f51a8c9f541e90fb65f65df268f1b8a4f1df24f24a1c10ee2d923bfc1faa2040", "~/.cache/kdev-control/runs/automatic-delivery-reclamation/01-controls.log": "e987cfdfbacb93c008b2885b0bf02a6c2ccfa105d650366e542892018f483469", "~/.cache/kdev-control/runs/automatic-delivery-reclamation/01-suite.log": "00147f3a25bddc8ca847b17560246484f851dc8be9ac0b7f34e90ed85565a443"}, "verdict": "pass"}, {"id": "replay", "attempt": 1, "revision": "1344827998eebb0c8d4360f71a19260f4f443616+dirty", "digest": "8c1389bd51173364e3f7ee09e66849e056de7899ac820c066a017a34ddb97f86", "observed": "Removed and retained positions returned the expired result without an action on both engines. The retained terminal settled once afterwards.", "evidence": ["~/.cache/kdev-control/runs/automatic-delivery-reclamation/01-expiry.log", "~/.cache/kdev-control/runs/automatic-delivery-reclamation/01-lifecycle.log"], "sha256": {"~/.cache/kdev-control/runs/automatic-delivery-reclamation/01-expiry.log": "f51a8c9f541e90fb65f65df268f1b8a4f1df24f24a1c10ee2d923bfc1faa2040", "~/.cache/kdev-control/runs/automatic-delivery-reclamation/01-lifecycle.log": "529ee803b1066cf9c1caf62078529a3ab40ae13767585f08557e1a7fe30dd38b"}, "verdict": "pass"}, {"id": "rollback", "attempt": 1, "revision": "1344827998eebb0c8d4360f71a19260f4f443616+dirty", "digest": "8c1389bd51173364e3f7ee09e66849e056de7899ac820c066a017a34ddb97f86", "observed": "The v0.111.0 binary started on a fixture database with retained rows below the checkpoint, ran cleanup and stopped cleanly. The new binary then reopened it.", "evidence": ["~/.cache/kdev-control/runs/automatic-delivery-reclamation/01-rollback-old.log", "~/.cache/kdev-control/runs/automatic-delivery-reclamation/01-rollback-new.log"], "sha256": {"~/.cache/kdev-control/runs/automatic-delivery-reclamation/01-rollback-old.log": "7b8699f5255b06b226144318894a8d8069bea5a8bd6df37d9f4cf40dd337b26d", "~/.cache/kdev-control/runs/automatic-delivery-reclamation/01-rollback-new.log": "df3cb5b36147fc7adfd8f59ab3a4b750d36942b1b46d3454094cde4290d0ea40"}, "verdict": "pass"}, {"id": "bounded", "attempt": 1, "revision": "1344827998eebb0c8d4360f71a19260f4f443616+dirty", "digest": "8c1389bd51173364e3f7ee09e66849e056de7899ac820c066a017a34ddb97f86", "observed": "Plans on both engines use bounded cursor pages and exact lookups. Worker tests cover a repeated productive sweep, a payload wrap with receipts waiting, and the retry delay after deadlines.", "evidence": ["~/.cache/kdev-control/runs/automatic-delivery-reclamation/01-expiry.log", "~/.cache/kdev-control/runs/automatic-delivery-reclamation/01-discovery.log", "~/.cache/kdev-control/runs/automatic-delivery-reclamation/01-worker.log", "~/.cache/kdev-control/runs/automatic-delivery-reclamation/01-sqlguard.log", "~/.cache/kdev-control/runs/automatic-delivery-reclamation/01-conformance.log"], "sha256": {"~/.cache/kdev-control/runs/automatic-delivery-reclamation/01-expiry.log": "f51a8c9f541e90fb65f65df268f1b8a4f1df24f24a1c10ee2d923bfc1faa2040", "~/.cache/kdev-control/runs/automatic-delivery-reclamation/01-discovery.log": "49e0ae83962bb0fe8bab77500aa686649b22714632a90767c17a938de4f22670", "~/.cache/kdev-control/runs/automatic-delivery-reclamation/01-worker.log": "872dd0adf1c4813d1ced4c02a7cbbdd69ce16894d7114073bef56650bee99ebe", "~/.cache/kdev-control/runs/automatic-delivery-reclamation/01-sqlguard.log": "28d3b9e880a77975493dc7e359144c0295a4f694cfe0af4f928c22307bc5c320", "~/.cache/kdev-control/runs/automatic-delivery-reclamation/01-conformance.log": "41c461b529dccf4b5c3612df704885c0fee6b5df44fd5ae648483612fd585ba4"}, "verdict": "pass"}, {"id": "diagnostics", "attempt": 1, "revision": "1344827998eebb0c8d4360f71a19260f4f443616+dirty", "digest": "8c1389bd51173364e3f7ee09e66849e056de7899ac820c066a017a34ddb97f86", "observed": "Snapshots separate removed, retained and deadline counts without identifiers. A pass that only retains rows continues.", "evidence": ["~/.cache/kdev-control/runs/automatic-delivery-reclamation/01-worker.log"], "sha256": {"~/.cache/kdev-control/runs/automatic-delivery-reclamation/01-worker.log": "872dd0adf1c4813d1ced4c02a7cbbdd69ce16894d7114073bef56650bee99ebe"}, "verdict": "pass"}, {"id": "expiry", "attempt": 2, "revision": "9c2c3f60039977827638d6fa211f498c8b7abc02+dirty", "digest": "be9dc684eb3e57cf1a935fa641a7c7c9805d6a5bd42b55053394ead7091ea094", "observed": "Protected rows keep their payloads through repeated sweeps on both engines, and a later row in the same stream still expires.", "evidence": ["~/.cache/kdev-control/runs/automatic-delivery-reclamation/r2/01-suite-0.log", "~/.cache/kdev-control/runs/automatic-delivery-reclamation/r2/01-suite-1.log", "~/.cache/kdev-control/runs/automatic-delivery-reclamation/r2/01-suite-2.log", "~/.cache/kdev-control/runs/automatic-delivery-reclamation/r2/01-suite-3.log"], "sha256": {"~/.cache/kdev-control/runs/automatic-delivery-reclamation/r2/01-suite-0.log": "26f0e035f0b6ca2c730ecf2611c0fae4fd4018dd7b1482d27b8db574324704c1", "~/.cache/kdev-control/runs/automatic-delivery-reclamation/r2/01-suite-1.log": "098515fe255869f8c71a4bc6a6e132157403e5a8adb35579e42baae827929c5c", "~/.cache/kdev-control/runs/automatic-delivery-reclamation/r2/01-suite-2.log": "fb2abf7c52410fd42aaa0e3ca72263b7689d3ebba593782468688fe41ac6f9b5", "~/.cache/kdev-control/runs/automatic-delivery-reclamation/r2/01-suite-3.log": "528978b85a2110f97af305e216a20eb6b39b2617815f6db4e27e47d6242ea9b9"}, "verdict": "pass", "resolution": "Review found three defects in the first version. This attempt covers the fixes on the final inputs."}, {"id": "replay", "attempt": 2, "revision": "9c2c3f60039977827638d6fa211f498c8b7abc02+dirty", "digest": "be9dc684eb3e57cf1a935fa641a7c7c9805d6a5bd42b55053394ead7091ea094", "observed": "Replay of removed and retained positions passes again on both engines.", "evidence": ["~/.cache/kdev-control/runs/automatic-delivery-reclamation/r2/01-suite-0.log", "~/.cache/kdev-control/runs/automatic-delivery-reclamation/r2/01-suite-1.log", "~/.cache/kdev-control/runs/automatic-delivery-reclamation/r2/01-suite-2.log", "~/.cache/kdev-control/runs/automatic-delivery-reclamation/r2/01-suite-3.log", "~/.cache/kdev-control/runs/automatic-delivery-reclamation/r2/01-lifecycle.log"], "sha256": {"~/.cache/kdev-control/runs/automatic-delivery-reclamation/r2/01-suite-0.log": "26f0e035f0b6ca2c730ecf2611c0fae4fd4018dd7b1482d27b8db574324704c1", "~/.cache/kdev-control/runs/automatic-delivery-reclamation/r2/01-suite-1.log": "098515fe255869f8c71a4bc6a6e132157403e5a8adb35579e42baae827929c5c", "~/.cache/kdev-control/runs/automatic-delivery-reclamation/r2/01-suite-2.log": "fb2abf7c52410fd42aaa0e3ca72263b7689d3ebba593782468688fe41ac6f9b5", "~/.cache/kdev-control/runs/automatic-delivery-reclamation/r2/01-suite-3.log": "528978b85a2110f97af305e216a20eb6b39b2617815f6db4e27e47d6242ea9b9", "~/.cache/kdev-control/runs/automatic-delivery-reclamation/r2/01-lifecycle.log": "bdb10ed6fc63b74459333167fc99f734faff87160107951a1041b5e5b99fe596"}, "verdict": "pass", "resolution": "Review found three defects in the first version. This attempt covers the fixes on the final inputs."}, {"id": "rollback", "attempt": 2, "revision": "9c2c3f60039977827638d6fa211f498c8b7abc02+dirty", "digest": "be9dc684eb3e57cf1a935fa641a7c7c9805d6a5bd42b55053394ead7091ea094", "observed": "The fixes change only the payload rule for retained terminals and retry timing. Stored format and checkpoint did not change, so the earlier previous-release run still applies.", "evidence": ["~/.cache/kdev-control/runs/automatic-delivery-reclamation/01-rollback-old.log", "~/.cache/kdev-control/runs/automatic-delivery-reclamation/01-rollback-new.log"], "sha256": {"~/.cache/kdev-control/runs/automatic-delivery-reclamation/01-rollback-old.log": "7b8699f5255b06b226144318894a8d8069bea5a8bd6df37d9f4cf40dd337b26d", "~/.cache/kdev-control/runs/automatic-delivery-reclamation/01-rollback-new.log": "df3cb5b36147fc7adfd8f59ab3a4b750d36942b1b46d3454094cde4290d0ea40"}, "verdict": "pass", "resolution": "Review found three defects in the first version. This attempt covers the fixes on the final inputs."}, {"id": "bounded", "attempt": 2, "revision": "9c2c3f60039977827638d6fa211f498c8b7abc02+dirty", "digest": "be9dc684eb3e57cf1a935fa641a7c7c9805d6a5bd42b55053394ead7091ea094", "observed": "Plan and budget tests pass on both engines, after one shard timed out under heavy local load. Retained-only passes with deadlines now use delays 1, 2 and 3.", "evidence": ["~/.cache/kdev-control/runs/automatic-delivery-reclamation/r2/01-suite-0.log", "~/.cache/kdev-control/runs/automatic-delivery-reclamation/r2/01-suite-1.log", "~/.cache/kdev-control/runs/automatic-delivery-reclamation/r2/01-suite-2.log", "~/.cache/kdev-control/runs/automatic-delivery-reclamation/r2/01-suite-3.log", "~/.cache/kdev-control/runs/automatic-delivery-reclamation/r2/01-suite-2-under-load.log", "~/.cache/kdev-control/runs/automatic-delivery-reclamation/r2/01-worker.log", "~/.cache/kdev-control/runs/automatic-delivery-reclamation/r2/01-sqlguard.log", "~/.cache/kdev-control/runs/automatic-delivery-reclamation/r2/01-conf-store.log", "~/.cache/kdev-control/runs/automatic-delivery-reclamation/r2/01-conf-upgrade.log", "~/.cache/kdev-control/runs/automatic-delivery-reclamation/r2/01-conf-rest.log"], "sha256": {"~/.cache/kdev-control/runs/automatic-delivery-reclamation/r2/01-suite-0.log": "26f0e035f0b6ca2c730ecf2611c0fae4fd4018dd7b1482d27b8db574324704c1", "~/.cache/kdev-control/runs/automatic-delivery-reclamation/r2/01-suite-1.log": "098515fe255869f8c71a4bc6a6e132157403e5a8adb35579e42baae827929c5c", "~/.cache/kdev-control/runs/automatic-delivery-reclamation/r2/01-suite-2.log": "fb2abf7c52410fd42aaa0e3ca72263b7689d3ebba593782468688fe41ac6f9b5", "~/.cache/kdev-control/runs/automatic-delivery-reclamation/r2/01-suite-3.log": "528978b85a2110f97af305e216a20eb6b39b2617815f6db4e27e47d6242ea9b9", "~/.cache/kdev-control/runs/automatic-delivery-reclamation/r2/01-suite-2-under-load.log": "3150c5606440b726afe3fcf443e72b4f355cebf372627a859b47f452b5050bb2", "~/.cache/kdev-control/runs/automatic-delivery-reclamation/r2/01-worker.log": "e2faa97b55b3b01bd52e921e3492d6b92203c4677137a0b977c19705a39714cc", "~/.cache/kdev-control/runs/automatic-delivery-reclamation/r2/01-sqlguard.log": "28d3b9e880a77975493dc7e359144c0295a4f694cfe0af4f928c22307bc5c320", "~/.cache/kdev-control/runs/automatic-delivery-reclamation/r2/01-conf-store.log": "b373bd86c0f9686b7a51cbcc1fd6639e747be975e97d153b9cc269cf2c9f7044", "~/.cache/kdev-control/runs/automatic-delivery-reclamation/r2/01-conf-upgrade.log": "968074347db684edfe1ac1c35956b85345d6690931c779a7cf3ee8b5e298e57f", "~/.cache/kdev-control/runs/automatic-delivery-reclamation/r2/01-conf-rest.log": "e5478561425a7827016ee342bde57bd295566a12abb41cfd2cc4bccc7e17dbd6"}, "verdict": "pass", "resolution": "Review found three defects in the first version. This attempt covers the fixes on the final inputs."}, {"id": "diagnostics", "attempt": 2, "revision": "9c2c3f60039977827638d6fa211f498c8b7abc02+dirty", "digest": "be9dc684eb3e57cf1a935fa641a7c7c9805d6a5bd42b55053394ead7091ea094", "observed": "Worker diagnostics pass unchanged.", "evidence": ["~/.cache/kdev-control/runs/automatic-delivery-reclamation/r2/01-worker.log"], "sha256": {"~/.cache/kdev-control/runs/automatic-delivery-reclamation/r2/01-worker.log": "e2faa97b55b3b01bd52e921e3492d6b92203c4677137a0b977c19705a39714cc"}, "verdict": "pass", "resolution": "Review found three defects in the first version. This attempt covers the fixes on the final inputs."}]
```
