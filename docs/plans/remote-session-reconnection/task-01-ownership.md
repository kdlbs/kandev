---
id: "01-ownership"
specification_version: 1
title: "Preserve and reattach verified owners"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-REMOTE-CONTINUITY-006
acceptance_criteria:
  - AC-PLATFORM-REMOTE-CONTINUITY-006.3
  - AC-PLATFORM-REMOTE-CONTINUITY-006.4
system_design:
  - ../../specs/platform/system-design/remote-executor-continuity.md
---

# Task 01: Preserve and reattach verified owners

## Summary

Protect retained executions during idle cleanup. Reconcile a completed historical submission without weakening checks on unresolved work.

## In scope

Check the exact pending owner before idle release and before row repair. Distinguish skipped cleanup from proven release. Carry phase and revision through the snapshot. Handle historical omission only for proven live owners after independent terminal and cursor checks. Include stopped rows from the observed race.

## Out of scope

Provider wake, global removal of RecoverySourcePresent and settlement by timeout.

## Acceptance

- A stale cleanup cannot release a pending execution or its successor.
- A completed omitted prompt can reattach once. Unknown work stays guarded and Stop remains available.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agent/runtime/lifecycle/executor_plugin_parked_recovery_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_foreground_wake_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_recovery.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_lifecycle.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_ssh_stop_owner_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/persistence.go",
    "apps/backend/internal/agent/runtime/lifecycle/remote_recovery.go",
    "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_bounded_retry_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_disposition.go",
    "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_disposition_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_evidence.go",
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
    "apps/backend/internal/agent/runtime/lifecycle/task08_remote_recovery_test.go",
    "apps/backend/internal/agent/runtime/runtime.go",
    "apps/backend/internal/backendapp/adapters.go",
    "apps/backend/internal/backendapp/main.go",
    "apps/backend/internal/backendapp/remote_recovery_absence_integration_test.go",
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
    "apps/backend/internal/task/service/remote_recovery_snapshot.go",
    "apps/backend/internal/task/service/remote_recovery_snapshot_test.go"
  ],
  "scenarios": [
    {
      "id": "reclaim",
      "owner": "01-ownership",
      "ac": [
        "AC-PLATFORM-REMOTE-CONTINUITY-006.3"
      ],
      "setup": "Persist two waiting sessions and hold recovery after inventory with no local handle.",
      "action": "Race idle reclaim, Stop, archive and replacement against attach, then restart services.",
      "expected": "Read back execution identity, liveness and pending work. Cleanup has no effect on a guarded owner. Explicit stop wins and local reclaim still works.",
      "check": "TestRemotePendingReclaim in reclaim_lifecycle_test.go",
      "risk": "high",
      "cadence": "early",
      "surfaces": []
    },
    {
      "id": "settled",
      "owner": "01-ownership",
      "ac": [
        "AC-PLATFORM-REMOTE-CONTINUITY-006.4"
      ],
      "setup": "Use a retained live association with settled metadata, completed matching submission, null retirement time, no open turn and a remote descriptor omitting that ID.",
      "action": "Restart twice and replay duplicate pages. Vary phase, missing terminal evidence, active turn, wrong owner, changed revision, missing cursor and history gap.",
      "expected": "Exact live match reattaches once after contiguous catch-up. Every ambiguous variant stays guarded or enters existing gap handling. Compare original message IDs, file hashes, execution IDs and zero new dispatches.",
      "check": "TestRemoteSettledReattach in task08_remote_recovery_test.go",
      "risk": "high",
      "cadence": "early",
      "surfaces": []
    }
  ]
}
```

## Verification

The worst failure is duplicate work after an omitted prompt. Interleave a newer unresolved submission before registration and assert no replacement or prompt. Save the first failure and final race trace with independent SQL readback. Nonvisual service boundary. Check named cases actually ran. Retain verbose output.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -v ./internal/orchestrator ./internal/task/service ./internal/agent/runtime/lifecycle -run 'Test(RemotePendingReclaim|RemoteSettledReattach|RemoteRecoverySnapshot|RemoteRecoveryPreservesGuard|ExplicitStopBetweenRemoteDial)')
```

## Files likely touched

- `apps/backend/internal/agent/runtime/lifecycle/manager_lifecycle.go`
- `apps/backend/internal/agent/runtime/lifecycle/remote_recovery.go`
- `apps/backend/internal/agent/runtime/lifecycle/remote_recovery_snapshot.go`
- `apps/backend/internal/agent/runtime/lifecycle/remote_recovery_stopped.go`
- `apps/backend/internal/agent/runtime/lifecycle/remote_recovery_evidence.go`
- `apps/backend/internal/agent/runtime/lifecycle/remote_recovery_bounded_retry_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/task08_remote_recovery_test.go`
- `apps/backend/internal/orchestrator/reconcile_liveness.go`
- `apps/backend/internal/orchestrator/reclaim_lifecycle_test.go`
- `apps/backend/internal/task/service/remote_recovery_snapshot.go`
- `apps/backend/internal/task/service/remote_recovery_snapshot_test.go`

## Dependencies

None. 

## Risks

The worst failure is duplicate work after an omitted prompt.

## Parallelism

sequential

## Inputs

[Plan](plan.md), [continuity requirements](../../specs/platform/requirements/remote-executor-continuity.md) and [shared workspace design](../../specs/platform/system-design/remote-executor-continuity.md#returning-to-a-shared-remote-workspace). Extend the existing tests in the scenario inputs first.

## Results

Scenario checks passed on 2026-12-23 against the final worktree. The focused backend commands ran the named ownership, reattachment, repository and backendapp regressions. Evidence hashes cover the saved outputs and owned tests.

```json
[
  {
    "id": "reclaim",
    "attempt": 1,
    "revision": "5292bb9219da-dirty",
    "digest": "3d6d240380cfde9c9dfa5f5d3840884d3e6a3e9431756500c9b8bae871d9de06",
    "observed": "TestRemotePendingReclaim, TestRemoteRecoveryPreservesGuardAndStopOwnershipPastRepeatedFailures and TestExplicitStopBetweenRemoteDialAndTrackFencesCandidate passed. Pending remote owners were excluded from idle cleanup and row repair while explicit Stop and local reclaim remained effective.",
    "evidence": [
      "docs/plans/remote-session-reconnection/evidence/results/task01-backend-focused.txt",
      "docs/plans/remote-session-reconnection/evidence/results/task01-task02-backend-focused.txt",
      "docs/plans/remote-session-reconnection/evidence/results/backend-targeted.txt",
      "apps/backend/internal/orchestrator/reclaim_lifecycle_test.go",
      "apps/backend/internal/orchestrator/reconcile_liveness.go",
      "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_historical.go",
      "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_stopped_inspection.go",
      "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_pending_inspection_test.go"
    ],
    "sha256": {
      "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_historical.go": "c45f4361bd7930684f4e860aaadfcc8a32d6c108fe83db9f9d51847909931cd1",
      "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_pending_inspection_test.go": "9db36a55cd418cdcab220690a9503ca15a08cda2e6264876e0641186784ed4e4",
      "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_stopped_inspection.go": "fc26d0c02df5db362d94b10c9bd9f490a6cee62d787bfd7f8027713a943a8f8c",
      "apps/backend/internal/orchestrator/reclaim_lifecycle_test.go": "0d80e1fdcbd32298c429d7066a281fcd72231ab8e46a33fd93575f7acdfcba09",
      "apps/backend/internal/orchestrator/reconcile_liveness.go": "60093a7bea352af604b450264bb13677aca5c6f517d5672b1c7469653c1492dc",
      "docs/plans/remote-session-reconnection/evidence/results/backend-targeted.txt": "0812035d5eafc7c880fefbf38eb529697751c2374f97f1318e987fe6b3e44203",
      "docs/plans/remote-session-reconnection/evidence/results/task01-backend-focused.txt": "6e669ecd56ebd417e565b4a2d89414c563a6589192b75c51a9688c7333fc675a",
      "docs/plans/remote-session-reconnection/evidence/results/task01-task02-backend-focused.txt": "895680d77c521d047946cc34daa550cd5cbdde124b35762e3356bc225ef1c249"
    },
    "verdict": "pass"
  },
  {
    "id": "settled",
    "attempt": 1,
    "revision": "5292bb9219da-dirty",
    "digest": "3d6d240380cfde9c9dfa5f5d3840884d3e6a3e9431756500c9b8bae871d9de06",
    "observed": "TestRemoteSettledReattach passed the live settled owner across two restarts without new dispatch plus all thirteen guarded variants. The focused backend run and repository/backendapp targeted checks also passed.",
    "evidence": [
      "docs/plans/remote-session-reconnection/evidence/results/task01-backend-focused.txt",
      "docs/plans/remote-session-reconnection/evidence/results/task01-task02-backend-focused.txt",
      "docs/plans/remote-session-reconnection/evidence/results/backend-targeted.txt",
      "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_settled_reattach_test.go",
      "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_historical.go",
      "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_snapshot.go",
      "apps/backend/internal/task/service/remote_recovery_snapshot.go",
      "apps/backend/internal/task/repository/sqlite/remote_recovery_settled_history.go",
      "apps/backend/internal/task/models/session_continuity.go"
    ],
    "sha256": {
      "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_historical.go": "c45f4361bd7930684f4e860aaadfcc8a32d6c108fe83db9f9d51847909931cd1",
      "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_settled_reattach_test.go": "c1b4c336af147e2f7dec7cae655ffb92b477bdc7f1b348acf7cb0f5bf63cdbfc",
      "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_snapshot.go": "bbc4419d069acea02a3c5b51e48ba0bf458d3b79b5c4ce48b4d99a544e4a8d4f",
      "apps/backend/internal/task/models/session_continuity.go": "553f3051d569cf80ec4e32cde1ad56508c9ffb88bf22b2cd24af226660a9ed50",
      "apps/backend/internal/task/repository/sqlite/remote_recovery_settled_history.go": "8039a406b9cfa143613bfe9232560fc8b60e7069b83f101805f59b7b8226a3c2",
      "apps/backend/internal/task/service/remote_recovery_snapshot.go": "5c51b5f668b87b76a5f557b773dada8fd12a219f284772ade0256dff969840e9",
      "docs/plans/remote-session-reconnection/evidence/results/backend-targeted.txt": "0812035d5eafc7c880fefbf38eb529697751c2374f97f1318e987fe6b3e44203",
      "docs/plans/remote-session-reconnection/evidence/results/task01-backend-focused.txt": "6e669ecd56ebd417e565b4a2d89414c563a6589192b75c51a9688c7333fc675a",
      "docs/plans/remote-session-reconnection/evidence/results/task01-task02-backend-focused.txt": "895680d77c521d047946cc34daa550cd5cbdde124b35762e3356bc225ef1c249"
    },
    "verdict": "pass"
  }
]
```
