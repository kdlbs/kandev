---
id: "02-wake"
specification_version: 1
title: "Wake and report progress"
status: done
wave: 2
depends_on: ["01-ownership"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-REMOTE-CONTINUITY-006
acceptance_criteria:
  - AC-PLATFORM-REMOTE-CONTINUITY-006.5
  - AC-PLATFORM-REMOTE-CONTINUITY-006.6
system_design:
  - ../../specs/platform/system-design/remote-executor-continuity.md
---

# Task 02: Wake and report progress

## Summary

Use the verified attachment path from Task 01 on foreground demand. Make the current check and eligible actions visible to clients.

## In scope

Use the existing authorized retry_connection branch before a guarded resume can claim STARTING. Coalesce only cold acquisition, recheck after wake and signal the pending attempt. Report stage changes from the manager through the existing ordered summary. Distinguish missing Sprite, asleep, controller absent, timeout, auth, mismatch and replay. Keep provider messages private.

## Out of scope

Automatic controller replacement, launch during polling, and browser layout.

## Acceptance

- A shared wake promptly schedules separate checks without changing the owner or sending.
- Progress and blockers survive snapshot refresh. Repeated polls retain the original progress time and emit no repeated warnings.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".changelog/pr-6129.json",
    "apps/backend/internal/agent/runtime/errors.go",
    "apps/backend/internal/agent/runtime/lifecycle/durable_adoption.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_plugin_parked_recovery_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_foreground_wake_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_recovery.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_recovery_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_resume_guard.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_lifecycle.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_remote_status.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_ssh_stop_owner_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/persistence.go",
    "apps/backend/internal/agent/runtime/lifecycle/remote_recovery.go",
    "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_disposition.go",
    "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_disposition_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_historical.go",
    "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_pending_inspection_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_progress.go",
    "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_settled_reattach_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_snapshot.go",
    "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_stop_delivery_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_stopped.go",
    "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_stopped_agent_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_stopped_delivery.go",
    "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_stopped_inspection.go",
    "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_wake.go",
    "apps/backend/internal/agent/runtime/runtime.go",
    "apps/backend/internal/backendapp/adapters.go",
    "apps/backend/internal/backendapp/main.go",
    "apps/backend/internal/backendapp/remote_recovery_absence_integration_test.go",
    "apps/backend/internal/orchestrator/handlers/handlers.go",
    "apps/backend/internal/orchestrator/reclaim_lifecycle_test.go",
    "apps/backend/internal/orchestrator/reconcile_liveness.go",
    "apps/backend/internal/orchestrator/remote_continuity_projection.go",
    "apps/backend/internal/orchestrator/remote_continuity_projection_test.go",
    "apps/backend/internal/orchestrator/remote_recovery_foreground.go",
    "apps/backend/internal/orchestrator/session_delivery_recovery.go",
    "apps/backend/internal/orchestrator/session_launch.go",
    "apps/backend/internal/task/dto/remote_continuity.go",
    "apps/backend/internal/task/models/session_continuity.go",
    "apps/backend/internal/task/repository/sqlite/remote_recovery_settled_history.go",
    "apps/backend/internal/task/service/remote_recovery_snapshot.go"
  ],
  "scenarios": [
    {
      "id": "wake",
      "owner": "02-wake",
      "ac": [
        "AC-PLATFORM-REMOTE-CONTINUITY-006.5"
      ],
      "setup": "Seed two retained sessions on one cold Sprite using fake Sprites 1 and 2 transports with controllable wake and deadlines.",
      "action": "Start concurrent authorized activations, cancel one waiter then all. Race a pending sweep, owner replacement and Stop. Repeat with passive reads, restricted auto-start, queue ownership and denied access.",
      "expected": "One wake for eligible concurrent callers before the next sweep. Remaining viewer attaches. Cancelled or stale work cannot register. Passive cases have zero wakes. Warm, missing and unverifiable resources retain distinct outcomes.",
      "check": "TestSpritesForegroundWake in executor_sprites_recovery_test.go",
      "risk": "high",
      "cadence": "early",
      "surfaces": []
    },
    {
      "id": "report",
      "owner": "02-wake",
      "ac": [
        "AC-PLATFORM-REMOTE-CONTINUITY-006.6"
      ],
      "setup": "Inject timeout, controller loss, missing proof and then successful attachment on a single guarded session.",
      "action": "Compare snapshot and event revisions through repeated polling and retry_connection. Inspect sanitized logs.",
      "expected": "One diagnostic per transition, stable progress timestamp on repeats, no private values. Only eligible checks are offered and ready clears the blocker.",
      "check": "TestRemoteRecoveryProgress in remote_continuity_projection_test.go",
      "risk": "high",
      "cadence": "early",
      "surfaces": []
    }
  ]
}
```

## Verification

A cancelled viewer could strand another session or wake the wrong resource. Hold the transport at the cancellation boundary and capture per-binding wake counts, ownership and event order. Use the existing managed command adapter and an isolated fake. No paid resources required. Nonvisual service boundary. Check named cases actually ran. Retain verbose output.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -v ./internal/agent/runtime/lifecycle ./internal/orchestrator -run 'Test(SpritesForegroundWake|SpritesProviderBoundaryRecovery|SpritesRecovery|RemoteRecoveryProgress|RemoteSettledReattach|RemoteRecoveryPreservesGuard|StoppedRemoteOwnerInspection)')
```

## Files likely touched

- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_recovery.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_recovery_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/remote_recovery.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_remote_status.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_resume_guard.go`
- `apps/backend/internal/orchestrator/session_delivery_recovery.go`
- `apps/backend/internal/orchestrator/handlers/handlers.go`
- `apps/backend/internal/orchestrator/remote_continuity_projection.go`
- `apps/backend/internal/orchestrator/remote_continuity_projection_test.go`
- `apps/backend/internal/task/dto/remote_continuity.go`

## Dependencies

01-ownership. Uses the verified live-owner path before triggering foreground acquisition.

## Risks

A cancelled viewer could strand another session or wake the wrong resource.

## Parallelism

sequential

## Inputs

[Plan](plan.md), [continuity requirements](../../specs/platform/requirements/remote-executor-continuity.md) and [shared workspace design](../../specs/platform/system-design/remote-executor-continuity.md#returning-to-a-shared-remote-workspace). Extend the existing tests in the scenario inputs first.

## Results

Scenario checks passed on 2026-12-23 against the final worktree. The focused backend commands ran the named foreground wake, provider-boundary, guarded resume, projection and progress regressions. Evidence hashes cover the refreshed outputs and owned tests.

```json
[
  {
    "id": "wake",
    "attempt": 1,
    "revision": "5292bb9219da-dirty",
    "digest": "b1c7b4931ed5be35e6c85d78d363a5519bac118857686e8e2d828eb827d0e479",
    "observed": "TestSpritesForegroundWake, TestSpritesForegroundWakeRetriesAfterCompletedFailure, TestSpritesForegroundWakeTimeoutAndViewerCancellationSeparate, TestSpritesForegroundWakeStopAndReplacementRace, TestSpritesProviderBoundaryRecoveryRetryAndProgress and TestSpritesProviderBoundaryRecoveryOverlapAndProgress passed with the guarded-resume, stopped-owner and backend targeted checks. Only eligible cold foreground demand shared one wake before separate checks; completed failed operations clean up for retry, manager deadlines publish provider_timeout with safe recheck separately from viewer cancellation, and post-wake probes run after overlapping pre-wake sweeps.",
    "evidence": [
      "docs/plans/remote-session-reconnection/evidence/results/task02-backend-focused.txt",
      "docs/plans/remote-session-reconnection/evidence/results/task01-task02-backend-focused.txt",
      "docs/plans/remote-session-reconnection/evidence/results/backend-targeted.txt",
      "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_foreground_wake_test.go",
      "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_recovery.go",
      "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_wake.go",
      "apps/backend/internal/orchestrator/remote_recovery_foreground.go",
      "apps/backend/internal/orchestrator/session_launch.go",
      "apps/backend/internal/orchestrator/session_delivery_recovery.go",
      "apps/backend/internal/orchestrator/handlers/handlers.go",
      "apps/backend/internal/agent/runtime/errors.go",
      "apps/backend/internal/agent/runtime/lifecycle/remote_recovery.go"
    ],
    "sha256": {
      "apps/backend/internal/agent/runtime/errors.go": "c8f31a2bd3d526e04e8d8420cc84dc16daf022712bc8e1d14b67a561a0536574",
      "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_foreground_wake_test.go": "bc25cab0c5e0676c1ff4dc195f75e5f2c34cf38a0c8af7df6d5ec15fcf5deef4",
      "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_recovery.go": "a1f19ef6c857d2dcc6a77a3c3c3e363e74c1061beaf1deb35f916d6319ea95e9",
      "apps/backend/internal/agent/runtime/lifecycle/remote_recovery.go": "0c9078a584a25cfe29d5a6f4078091ed1f245fd312a94054d259a3dd4fa7ad2a",
      "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_wake.go": "ee5465e39378bc2f50b9a1b04b655d6209fc1d4b9c39d4a8bfeb6658cafe0bc6",
      "apps/backend/internal/orchestrator/handlers/handlers.go": "1507049f91e0df398fe8b27f2d77a508c5e3e2585be1266a9b70821df9934387",
      "apps/backend/internal/orchestrator/remote_recovery_foreground.go": "7954decaf54c2f6084943e842e4e02593e939b886507dac6feae51555ce0b77c",
      "apps/backend/internal/orchestrator/session_delivery_recovery.go": "afe64091385739523dab00a6f8eb63864cd1645d815426c80707453a392b37a6",
      "apps/backend/internal/orchestrator/session_launch.go": "9e98c17cefdf361791f1e7d826e8b8b03693e1870b634052499f6ac6d35d1c3b",
      "docs/plans/remote-session-reconnection/evidence/results/backend-targeted.txt": "6ea85c0f34907c2b23e21763268d1334c1ebb3ceab5af1664b49b420b8dbbb2d",
      "docs/plans/remote-session-reconnection/evidence/results/task01-task02-backend-focused.txt": "52b23949465db2a39f9a0c70a0c7593bdbee76ddc4c53aabfd59048e610e2f62",
      "docs/plans/remote-session-reconnection/evidence/results/task02-backend-focused.txt": "5a2ccfba3e6104a8ad89b0c87d6f1849975761abf93f4d0d02d793c8beb9ca07"
    },
    "verdict": "pass"
  },
  {
    "id": "report",
    "attempt": 1,
    "revision": "5292bb9219da-dirty",
    "digest": "b1c7b4931ed5be35e6c85d78d363a5519bac118857686e8e2d828eb827d0e479",
    "observed": "TestRemoteRecoveryProgress, TestRemoteRecoveryProgressPendingOwnershipBeatsStoppedRow and the provider-boundary retry/overlap cases passed with stepped-owner and focused backend checks. Confirmed progress clears transient transport or timeout blockers while owner, auth, missing-resource, data and replay safety fences remain; repeated polls retain timestamps and emit no repeated warnings, and stop/replacement races are clean under the race detector.",
    "evidence": [
      "docs/plans/remote-session-reconnection/evidence/results/task02-backend-focused.txt",
      "docs/plans/remote-session-reconnection/evidence/results/backend-targeted.txt",
      "apps/backend/internal/orchestrator/remote_continuity_projection_test.go",
      "apps/backend/internal/orchestrator/remote_continuity_projection.go",
      "apps/backend/internal/task/dto/remote_continuity.go",
      "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_progress.go",
      "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_recovery_test.go",
      "apps/backend/internal/agent/runtime/lifecycle/remote_recovery.go",
      "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_wake.go",
      "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_foreground_wake_test.go"
    ],
    "sha256": {
      "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_foreground_wake_test.go": "bc25cab0c5e0676c1ff4dc195f75e5f2c34cf38a0c8af7df6d5ec15fcf5deef4",
      "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_recovery_test.go": "83406932ea7c50b88c57753709ec5c40ac429bfc6d58116d55b17547415e53ab",
      "apps/backend/internal/agent/runtime/lifecycle/remote_recovery.go": "0c9078a584a25cfe29d5a6f4078091ed1f245fd312a94054d259a3dd4fa7ad2a",
      "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_progress.go": "35e1841033f6f7d60968abc77d6bacbcbbdb04c13e5852def18faf6fe5ad05c0",
      "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_wake.go": "ee5465e39378bc2f50b9a1b04b655d6209fc1d4b9c39d4a8bfeb6658cafe0bc6",
      "apps/backend/internal/orchestrator/remote_continuity_projection.go": "555d19a058eb97187c4f8387ce579c18c0e803b39223ea82e5b77576c2a3a1da",
      "apps/backend/internal/orchestrator/remote_continuity_projection_test.go": "738bd4716f468a421a5ba734c02f08009d0e20a3fe0d52bffd8733580780e963",
      "apps/backend/internal/task/dto/remote_continuity.go": "23db364a3a76990ae554f071f51303ee3e62280858eb5085f6efdd748e2ece53",
      "docs/plans/remote-session-reconnection/evidence/results/backend-targeted.txt": "6ea85c0f34907c2b23e21763268d1334c1ebb3ceab5af1664b49b420b8dbbb2d",
      "docs/plans/remote-session-reconnection/evidence/results/task02-backend-focused.txt": "5a2ccfba3e6104a8ad89b0c87d6f1849975761abf93f4d0d02d793c8beb9ca07"
    },
    "verdict": "pass"
  }
]
```
