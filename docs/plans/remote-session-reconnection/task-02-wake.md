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
    "apps/backend/internal/agent/runtime/errors.go",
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
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -v ./internal/agent/runtime/lifecycle ./internal/orchestrator -run 'Test(SpritesForegroundWake|SpritesRecovery|RemoteRecoveryProgress|RemoteSettledReattach|RemoteRecoveryPreservesGuard)')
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

Scenario checks passed on 2026-12-23 against the final worktree. The focused backend commands ran the named foreground wake, guarded resume, projection and progress regressions. Evidence hashes cover the saved outputs and owned tests.

```json
[
  {
    "id": "wake",
    "attempt": 1,
    "revision": "5292bb9219da-dirty",
    "digest": "6c54925d380d2677bf40fffa8b44f0330939e2d6bd1bb2d638d02e9639666b4d",
    "observed": "TestSpritesForegroundWake and TestSpritesRecoveryAttachesSavedSpriteWithoutProvisioning passed with the focused foreground access, auto-start, guarded-resume and backend targeted checks. Only eligible cold foreground demand shared one wake before separate checks; passive and restricted paths did not wake.",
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
      "apps/backend/internal/agent/runtime/errors.go"
    ],
    "sha256": {
      "apps/backend/internal/agent/runtime/errors.go": "c8f31a2bd3d526e04e8d8420cc84dc16daf022712bc8e1d14b67a561a0536574",
      "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_foreground_wake_test.go": "9530bb49cac05f255930c0be1a6c190219d897537a20a32ea5d16d7fa2022721",
      "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_recovery.go": "a1f19ef6c857d2dcc6a77a3c3c3e363e74c1061beaf1deb35f916d6319ea95e9",
      "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_wake.go": "94c6fd56af97983a9dbb4babdb5a8269dc7f5af7d4cb292ff5c1adecf0306ccf",
      "apps/backend/internal/orchestrator/handlers/handlers.go": "1507049f91e0df398fe8b27f2d77a508c5e3e2585be1266a9b70821df9934387",
      "apps/backend/internal/orchestrator/remote_recovery_foreground.go": "7954decaf54c2f6084943e842e4e02593e939b886507dac6feae51555ce0b77c",
      "apps/backend/internal/orchestrator/session_delivery_recovery.go": "afe64091385739523dab00a6f8eb63864cd1645d815426c80707453a392b37a6",
      "apps/backend/internal/orchestrator/session_launch.go": "9e98c17cefdf361791f1e7d826e8b8b03693e1870b634052499f6ac6d35d1c3b",
      "docs/plans/remote-session-reconnection/evidence/results/backend-targeted.txt": "0812035d5eafc7c880fefbf38eb529697751c2374f97f1318e987fe6b3e44203",
      "docs/plans/remote-session-reconnection/evidence/results/task01-task02-backend-focused.txt": "895680d77c521d047946cc34daa550cd5cbdde124b35762e3356bc225ef1c249",
      "docs/plans/remote-session-reconnection/evidence/results/task02-backend-focused.txt": "ec1a6b211ef8205a8a44958ad53e531951adc4a0d5bb4b8c00a2e26ee641a8fd"
    },
    "verdict": "pass"
  },
  {
    "id": "report",
    "attempt": 1,
    "revision": "5292bb9219da-dirty",
    "digest": "6c54925d380d2677bf40fffa8b44f0330939e2d6bd1bb2d638d02e9639666b4d",
    "observed": "TestRemoteRecoveryProgress and TestRemoteRecoveryProgressPendingOwnershipBeatsStoppedRow passed with the projection tests in the focused run. Meaningful stage and blocker transitions retained stable timestamps on repeats and exposed only sanitized reasons and eligible recheck support.",
    "evidence": [
      "docs/plans/remote-session-reconnection/evidence/results/task02-backend-focused.txt",
      "docs/plans/remote-session-reconnection/evidence/results/backend-targeted.txt",
      "apps/backend/internal/orchestrator/remote_continuity_projection_test.go",
      "apps/backend/internal/orchestrator/remote_continuity_projection.go",
      "apps/backend/internal/task/dto/remote_continuity.go",
      "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_progress.go",
      "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_recovery_test.go",
      "apps/backend/internal/agent/runtime/lifecycle/remote_recovery.go"
    ],
    "sha256": {
      "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_recovery_test.go": "e719f3d079b1249fb3ddf6f39db4e274fb6ce899a0b40cd80c2c91a78de7c710",
      "apps/backend/internal/agent/runtime/lifecycle/remote_recovery.go": "b22237aa57c913eacbcee7f2ff7d61e1ced162004f9994c995a0eed72ef1227d",
      "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_progress.go": "516bbcba02f394bfa9621a4c82ff169875c708a86e46c439f33668a3b5cfe01d",
      "apps/backend/internal/orchestrator/remote_continuity_projection.go": "555d19a058eb97187c4f8387ce579c18c0e803b39223ea82e5b77576c2a3a1da",
      "apps/backend/internal/orchestrator/remote_continuity_projection_test.go": "738bd4716f468a421a5ba734c02f08009d0e20a3fe0d52bffd8733580780e963",
      "apps/backend/internal/task/dto/remote_continuity.go": "23db364a3a76990ae554f071f51303ee3e62280858eb5085f6efdd748e2ece53",
      "docs/plans/remote-session-reconnection/evidence/results/backend-targeted.txt": "0812035d5eafc7c880fefbf38eb529697751c2374f97f1318e987fe6b3e44203",
      "docs/plans/remote-session-reconnection/evidence/results/task02-backend-focused.txt": "ec1a6b211ef8205a8a44958ad53e531951adc4a0d5bb4b8c00a2e26ee641a8fd"
    },
    "verdict": "pass"
  }
]
```
