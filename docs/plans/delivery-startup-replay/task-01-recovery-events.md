---
id: "01-recovery-events"
specification_version: 1
title: "Publish committed recovery changes"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-DELIVERY-RETENTION-003
acceptance_criteria:
  - AC-PLATFORM-DELIVERY-RETENTION-003.5
system_design:
  - ../../specs/platform/system-design/delivery-settlement-replay.md
---

# Task 01: Publish committed recovery changes

## Summary

The orchestrator discards the changed result of a recovery clear.
Use it to avoid publishing redundant state to every session consumer.

## In scope

Guard publication in clearAgentDeliveryRecoveryNotice after error handling.
Publish committed terminal block changes once even when no notice exists.
Extend recovery tests with a counting subscriber and repository read spy.

## Out of scope

Startup filtering, recovery matching and other session event sources.

## Acceptance

- Return immediately on unchanged clears and preserve errors.
- Publish once on real changes including block-only repair.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/orchestrator/agent_delivery_terminal_projection_test.go",
    "apps/backend/internal/orchestrator/agent_delivery_settlement.go",
    "apps/backend/internal/task/repository/interface.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_settlement.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_archived_settlement.go",
    "apps/backend/internal/orchestrator/agent_delivery_recovery_state.go",
    "apps/backend/internal/orchestrator/agent_delivery_recovery_state_test.go",
    "apps/backend/internal/orchestrator/agent_delivery_settlement_test.go",
    "apps/backend/internal/orchestrator/peer_message_initial_launch_test.go",
    "apps/backend/internal/orchestrator/repo_double_test.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_recovery_state.go"
  ],
  "scenarios": [
    {
      "id": "clear-events",
      "ac": [
        "AC-PLATFORM-DELIVERY-RETENTION-003.5"
      ],
      "owner": "01-recovery-events",
      "setup": "Subscribe to session state with a bound recovery notice and independent block",
      "action": "Clear with wrong identity, clear correctly, repeat and inject a store error",
      "expected": "No reload or event on mismatch, repeat or failure. One event per committed metadata or block-only change. Error reaches caller.",
      "check": "TestTerminalSettlementPublishesWithoutRuntimeRecoveryRecord verifies the block projection on replay. TestDeliveryRecoveryClearPublication checks event count, session reads and persisted recovery revision",
      "surfaces": [],
      "cadence": "focused",
      "risk": "standard"
    }
  ]
}
```

## Verification

Run the new case before editing the helper. Capture the unexpected reload
on the second clear. After the fix retain event counts and independent readback.
A metadata-only check would miss a newly bound block.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -v ./internal/orchestrator -run '^(TestTerminalSettlementPublishesWithoutRuntimeRecoveryRecord|TestDeliveryRecoveryClearPublication|TestAgentctlDisconnectPersistsRecoveryAndPublishesWithoutSettlingSession)$')
git diff --check
```

## Files likely touched

- `apps/backend/internal/orchestrator/agent_delivery_recovery_state.go`
- `apps/backend/internal/orchestrator/agent_delivery_recovery_state_test.go`
- `apps/backend/internal/task/repository/sqlite/agent_delivery_recovery_state.go`

## Dependencies

None

## Risks

Suppressing a committed clear would leave a stale recovery indicator.

## Parallelism

sequential

## Inputs

[Settlement design](../../specs/platform/system-design/delivery-settlement-replay.md)
and [crash recovery criteria](../../specs/platform/requirements/backend-agent-delivery-retention.md).
Use the existing delivery fixtures. All checks are nonvisual.

## Results

```json
[
  {
    "id": "clear-events",
    "attempt": 1,
    "revision": "479299fbc793ad4188691ad304f2f09b75e27bdd + working tree",
    "digest": "03a5276140605c4d01ff65e60f9cf5a3d2e48304c04d995dfdc6d540b238fa39",
    "observed": "Mismatch, duplicate and cancelled clear caused zero session reads or updates. Metadata revision advanced once. Block-only repair emitted another update. Both targeted cases passed. Initial failing run saw six reads across three clears.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/6318/red1",
      "/home/worker/.cache/kdev-control/runs/6318/final1"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/6318/red1": "753aff1e1e580c7f0076dab5abce9e93e234347cfc1021ec32ab297718c1ca7f",
      "/home/worker/.cache/kdev-control/runs/6318/final1": "f46e38758cf8272ca294e77cf3953118d3a1fcb1b4a94b68912f6d91ff362866"
    },
    "verdict": "pass"
  },
  {
    "id": "clear-events",
    "attempt": 2,
    "resolution": "Preserve committed block updates separately from notice changes and defer unreadable startup hints to guarded recovery.",
    "revision": "4be9f067212c297d8582c6b046ee121e16c87f0d + working tree",
    "digest": "46db6ba36c3325ceb017e38f03d3bdd33e0e49e37ef93bb8843c5bb95e0c2ca4",
    "observed": "The existing projection case reproduced zero events. After correction a waiting session with no notice received one explicit empty block projection across two reconciliations. Clear mismatch, failure and repeat stayed silent.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/6318/fixred",
      "/home/worker/.cache/kdev-control/runs/6318/fix1"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/6318/fixred": "f988283975fd225bc5c76088d1237ad631aa5d113691a6ab9fd703c1f174f8de",
      "/home/worker/.cache/kdev-control/runs/6318/fix1": "3f356f24d16e11e3b0fe0141f3a5579c28f413c32bb8992d56d7b270f54d7899"
    },
    "verdict": "pass"
  },
  {
    "id": "clear-events",
    "attempt": 3,
    "resolution": "Repeated focused checks after correcting the plan test counts. Preserve committed block updates separately from notice changes and defer unreadable startup hints to guarded recovery.",
    "revision": "4be9f067212c297d8582c6b046ee121e16c87f0d + working tree",
    "digest": "edfa372375cc79e10f4ac1d19d7958500a30fcc1ed8200f899e3f9b53b47053f",
    "observed": "The existing projection case reproduced zero events. After correction a waiting session with no notice received one explicit empty block projection across two reconciliations. Clear mismatch, failure and repeat stayed silent.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/6318/fixred",
      "/home/worker/.cache/kdev-control/runs/6318/renew1"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/6318/fixred": "f988283975fd225bc5c76088d1237ad631aa5d113691a6ab9fd703c1f174f8de",
      "/home/worker/.cache/kdev-control/runs/6318/renew1": "bbbdfe451c6d9dd5d8f6075f459422a77e6171b7d1cec9c3b835ecaee2f0583f"
    },
    "verdict": "pass"
  }
]
```
