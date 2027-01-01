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
    "apps/backend/internal/agent/runtime/lifecycle/e2e_continuity_sprites_provider.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_plugin_parked_recovery_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_foreground_wake_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_provider_boundary_recovery_test.go",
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
    "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_wake_late_join_test.go",
    "apps/backend/internal/agent/runtime/runtime.go",
    "apps/backend/internal/backendapp/adapters.go",
    "apps/backend/internal/backendapp/agents.go",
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
    "revision": "f386ebac350e-dirty",
    "digest": "1a7d8578c120cc43051f79c5b41362418581d4a8c3db5a751ddb3a8a25e8a4a7",
    "observed": "The focused foreground wake, provider-boundary and progress suites passed. Late callers shared one failed wake and received its terminal reason. A matching execution attached by a concurrent retry was accepted while a replacement was rejected. Timeout, viewer cancellation, stop, replacement, stale ownership and overlapping sweeps remained distinct. Focused race detection, copylocks vet and SQL guard passed.",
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
      "apps/backend/internal/agent/runtime/lifecycle/remote_recovery.go",
      "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_wake_late_join_test.go",
      "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_provider_boundary_recovery_test.go"
    ],
    "sha256": {
      "apps/backend/internal/agent/runtime/errors.go": "c8f31a2bd3d526e04e8d8420cc84dc16daf022712bc8e1d14b67a561a0536574",
      "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_foreground_wake_test.go": "1bf174aec730cd8cc9b72ac99766da3b06363925f610c181faf983590c4cf993",
      "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_recovery.go": "fd334bef64b4792331983e28c9781245b36236ba4d59f3a2c6d7e3a4e052259a",
      "apps/backend/internal/agent/runtime/lifecycle/remote_recovery.go": "0c9078a584a25cfe29d5a6f4078091ed1f245fd312a94054d259a3dd4fa7ad2a",
      "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_wake.go": "d44bdfdbe3cc5bdd90c023ea6568cbb1239551eded60606abdf29edd772ea54e",
      "apps/backend/internal/orchestrator/handlers/handlers.go": "1507049f91e0df398fe8b27f2d77a508c5e3e2585be1266a9b70821df9934387",
      "apps/backend/internal/orchestrator/remote_recovery_foreground.go": "49cf34f837889c1b2aa257eec4369d2152648e0ab27ba9994b26bfe30b525a70",
      "apps/backend/internal/orchestrator/session_delivery_recovery.go": "afe64091385739523dab00a6f8eb63864cd1645d815426c80707453a392b37a6",
      "apps/backend/internal/orchestrator/session_launch.go": "9e98c17cefdf361791f1e7d826e8b8b03693e1870b634052499f6ac6d35d1c3b",
      "docs/plans/remote-session-reconnection/evidence/results/backend-targeted.txt": "6ea85c0f34907c2b23e21763268d1334c1ebb3ceab5af1664b49b420b8dbbb2d",
      "docs/plans/remote-session-reconnection/evidence/results/task01-task02-backend-focused.txt": "52b23949465db2a39f9a0c70a0c7593bdbee76ddc4c53aabfd59048e610e2f62",
      "docs/plans/remote-session-reconnection/evidence/results/task02-backend-focused.txt": "db57794b1d515df3fd08994520475d36e41d812c4df966b641ef1643aab1be12",
      "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_wake_late_join_test.go": "d8bd6efc28853d31eb57f8a0050ceab573002775b3dd093e9a86141fc089bea2",
      "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_provider_boundary_recovery_test.go": "4e47ba84d8d98a194f79cdfac287ac5034fca7fa1c8cb1593639be6a767cc396"
    },
    "verdict": "pass"
  },
  {
    "id": "report",
    "attempt": 1,
    "revision": "f386ebac350e-dirty",
    "digest": "1a7d8578c120cc43051f79c5b41362418581d4a8c3db5a751ddb3a8a25e8a4a7",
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
      "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_foreground_wake_test.go": "1bf174aec730cd8cc9b72ac99766da3b06363925f610c181faf983590c4cf993",
      "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_recovery_test.go": "83406932ea7c50b88c57753709ec5c40ac429bfc6d58116d55b17547415e53ab",
      "apps/backend/internal/agent/runtime/lifecycle/remote_recovery.go": "0c9078a584a25cfe29d5a6f4078091ed1f245fd312a94054d259a3dd4fa7ad2a",
      "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_progress.go": "5216d827b752fce853dba4cde306c411d5651c023ab38c1b5eb12b2869d95ef3",
      "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_wake.go": "d44bdfdbe3cc5bdd90c023ea6568cbb1239551eded60606abdf29edd772ea54e",
      "apps/backend/internal/orchestrator/remote_continuity_projection.go": "555d19a058eb97187c4f8387ce579c18c0e803b39223ea82e5b77576c2a3a1da",
      "apps/backend/internal/orchestrator/remote_continuity_projection_test.go": "738bd4716f468a421a5ba734c02f08009d0e20a3fe0d52bffd8733580780e963",
      "apps/backend/internal/task/dto/remote_continuity.go": "23db364a3a76990ae554f071f51303ee3e62280858eb5085f6efdd748e2ece53",
      "docs/plans/remote-session-reconnection/evidence/results/backend-targeted.txt": "6ea85c0f34907c2b23e21763268d1334c1ebb3ceab5af1664b49b420b8dbbb2d",
      "docs/plans/remote-session-reconnection/evidence/results/task02-backend-focused.txt": "db57794b1d515df3fd08994520475d36e41d812c4df966b641ef1643aab1be12"
    },
    "verdict": "pass"
  }
]
```
