---
id: "05-maintenance"
specification_version: 1
title: "Reduce idle work and duplicate refreshes"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-RUNTIME-EFFICIENCY-001
acceptance_criteria:
  - AC-PLATFORM-RUNTIME-EFFICIENCY-001.5
system_design:
  - ../../specs/platform/system-design/runtime-efficiency.md
---

# Task 05: Reduce idle work and duplicate refreshes

## Summary

Back off empty usage passes, wake from committed work and bound fallback. Yield optional retention work after pressure without changing deadlines or protection. Trace status projection reads across duplicate events and share only proven identical outstanding snapshot requests. Preserve every semantic broadcast and debug call.

## In scope

Burst same-revision hints, submit a different revision, drop a wake, stop mid-batch, restart with the same database, release pressure and read usage and summary.

## Out of scope

Live instance mutations, log suppression and changes to other work orders' contracts.

## Acceptance

- Empty checks back off to 30 seconds or less between checks. Work wakes promptly or reconciles on the next timer. Retention advances safely, equivalent reads collapse and distinct transitions arrive in order exactly once.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/analytics/service/usage_history_worker.go",
    "apps/backend/internal/analytics/service/usage_history_worker_test.go",
    "apps/backend/internal/analytics/service/usage_history.go",
    "apps/backend/internal/task/deliveryretention/worker.go",
    "apps/backend/internal/task/deliveryretention/worker_batches.go",
    "apps/backend/internal/task/deliveryretention/worker_batches_test.go",
    "apps/backend/internal/task/statussummary/projector.go",
    "apps/backend/internal/task/statussummary/projector_contention_test.go",
    "apps/backend/internal/analytics/repository/sqlite/repository.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_contract.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_contract_test.go",
    "apps/backend/internal/task/deliveryretention/worker_productive_test.go",
    "apps/backend/internal/task/deliveryretention/worker_protected_sweep_test.go"
  ],
  "scenarios": [
    {
      "id": "maintenance-under-load",
      "ac": [
        "AC-PLATFORM-RUNTIME-EFFICIENCY-001.5"
      ],
      "owner": "05-maintenance",
      "setup": "Idle worker with fake clock, writer contention, protected delivery rows and repeated projection requests for two distinct revisions.",
      "action": "Burst same-revision hints, submit a different revision, drop a wake, stop mid-batch, restart with the same database, release pressure and read usage and summary.",
      "expected": "Empty checks back off to 30 seconds or less between checks. Work wakes promptly or reconciles on the next timer. Retention advances safely, equivalent reads collapse and distinct transitions arrive in order exactly once.",
      "check": "TestMaintenancePressure via Verification commands. A lost wake may strand pending usage. Record calls, timestamps, protected rows, resume cursor, event sequence and persisted totals after restart.",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    }
  ]
}
```

## Verification

For AC-PLATFORM-RUNTIME-EFFICIENCY-001.5, use the scenario above. A lost wake may strand pending usage. Record calls, timestamps, protected rows, resume cursor, event sequence and persisted totals after restart. Run the new regression against the unoptimized path first. Confirm the named test actually runs in each affected package and retain failing and passing evidence.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run 'TestMaintenancePressure|UsageHistoryProjectionWorker|DeliveryRetentionWorker|ProjectorCoalesces|ProjectorConcurrent|UsageHistoryContractImmutable|UsageHistoryGenerationReplay|UsageHistoryProjectionScan' ./internal/analytics/service ./internal/task/deliveryretention ./internal/task/statussummary ./internal/analytics/repository/sqlite)
```

## Files likely touched

- `apps/backend/internal/analytics/service/usage_history_worker.go`
- `apps/backend/internal/analytics/service/usage_history_worker_test.go`
- `apps/backend/internal/analytics/service/usage_history.go`
- `apps/backend/internal/task/deliveryretention/worker.go`
- `apps/backend/internal/task/deliveryretention/worker_batches.go`
- `apps/backend/internal/task/deliveryretention/worker_batches_test.go`
- `apps/backend/internal/task/statussummary/projector.go`
- `apps/backend/internal/task/statussummary/projector_contention_test.go`

## Dependencies

None.

## Risks

A lost wake may strand pending usage. Record calls, timestamps, protected rows, resume cursor, event sequence and persisted totals after restart.

## Parallelism

sequential

## Inputs

[Requirement](../../specs/platform/requirements/runtime-efficiency.md) and [design](../../specs/platform/system-design/runtime-efficiency.md). Use the manifest's baseline and expand scenario inputs for any additional changed dependencies.

## Results

Focused checks from Verification ran in combined package groups with verbose output. Earlier red runs and fixture corrections are included in the evidence.

```json
[
  {
    "id": "maintenance-under-load",
    "attempt": 1,
    "revision": "8999931fd77f + working tree",
    "digest": "355683f9e26e4217d0c2c9da1ca0eed583791950284b315f0a4ef273e6218b01",
    "observed": "An idle worker ran 17 times in 16 simulated seconds before backoff and five after. Hints wake it immediately. Excluding discovery-only progress from write throttling restored the staggered frontier test. Replay, committed hints, restart, protection and distinct versus equivalent projection tests passed. Existing projection coalescing suffices, so no broadcast filtering was introduced.",
    "evidence": [
      "/root/.cache/kdev-control/runs/runtime-efficiency-0372/g35b",
      "/root/.cache/kdev-control/runs/runtime-efficiency-0372/red5",
      "/root/.cache/kdev-control/runs/runtime-efficiency-0372/g35"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/runtime-efficiency-0372/g35b": "d490b0a5760eb37ac1616341bfee87c9cdcdbda38d2dcfa184d5bb0ab6204c64",
      "/root/.cache/kdev-control/runs/runtime-efficiency-0372/red5": "6a54e231d7308bb0d2edd835858840ff33efc7971b0de26a9bcb4d0f64f630bf",
      "/root/.cache/kdev-control/runs/runtime-efficiency-0372/g35": "3680eaf56abccf52983de53e69d1e99ea43e265c4c86a6991224de8816800e6c"
    },
    "verdict": "pass"
  }
]
```
