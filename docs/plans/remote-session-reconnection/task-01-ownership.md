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
    ".changelog/pr-6129.json",
    "apps/backend/internal/agent/runtime/lifecycle/durable_adoption.go",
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
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -v ./internal/orchestrator ./internal/task/service ./internal/agent/runtime/lifecycle -run 'Test(RemotePendingReclaim|RemoteSettledReattach|RemoteRecoverySnapshot|RemoteRecoveryPreservesGuard|ExplicitStopBetweenRemoteDial|StoppedRemoteOwnerInspection)')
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

Scenario checks passed on 2026-12-23 against the final worktree. The focused backend commands ran the named ownership, reattachment, repository and backendapp regressions, including stopped-owner inspection for settled waiting and running states plus exact historical resolution checks. Evidence hashes cover the refreshed outputs and owned tests.

```json
[
  {
    "id": "reclaim",
    "attempt": 1,
    "revision": "5292bb9219da-dirty",
    "digest": "98789dc41ad4863df3b228eee63e0ec4c2ff2da53b900a34299f83c6f4fce254",
    "observed": "TestRemotePendingReclaim, TestRemoteRecoveryPreservesGuardAndStopOwnershipPastRepeatedFailures, TestExplicitStopBetweenRemoteDialAndTrackFencesCandidate, TestStoppedRemoteOwnerInspectionRequiresIntactBindings and TestStoppedRemoteOwnerInspectionAcceptsSettledPhase passed. Pending remote owners were excluded from idle cleanup and row repair while explicit Stop and local reclaim remained effective; stopped WAITING_FOR_INPUT and RUNNING owners with settled phase and intact bindings stayed inspectable.",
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
      "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_pending_inspection_test.go": "31e603b051f059c44a95c8b31f5f01f8ad7788e4d826cb46a008039defb47be0",
      "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_stopped_inspection.go": "289b3059924b75f07ebe6ad99c32406a0e407d12c3184874e6b3fa312f09f513",
      "apps/backend/internal/orchestrator/reclaim_lifecycle_test.go": "0d80e1fdcbd32298c429d7066a281fcd72231ab8e46a33fd93575f7acdfcba09",
      "apps/backend/internal/orchestrator/reconcile_liveness.go": "60093a7bea352af604b450264bb13677aca5c6f517d5672b1c7469653c1492dc",
      "docs/plans/remote-session-reconnection/evidence/results/backend-targeted.txt": "8f579f60b400c270deef76f3b6f31939972bf3e24516785e4d7960e8df20c405",
      "docs/plans/remote-session-reconnection/evidence/results/task01-backend-focused.txt": "3987ed48716d2e103b3585a52d065661a7038748a0ea2c3440d155e1b22829bc",
      "docs/plans/remote-session-reconnection/evidence/results/task01-task02-backend-focused.txt": "a2a47eecc6746f33b59752fdcbf3db99973263525a72e562a4b025eeaca31e3e"
    },
    "verdict": "pass"
  },
  {
    "id": "settled",
    "attempt": 1,
    "revision": "5292bb9219da-dirty",
    "digest": "98789dc41ad4863df3b228eee63e0ec4c2ff2da53b900a34299f83c6f4fce254",
    "observed": "TestRemoteSettledReattach passed the live settled owner across two restarts without new dispatch and all 24 historical and guarded variants. Older interrupted_unknown dispatch failures with one exact earlier resume resolution remain valid for waiting and running sessions; unresolved, open-block, ambiguous, conflicting-action, newer, pre-submission, unrelated-consumer, mismatched-generation, pending-phase, revision, proof, cursor, turn and owner variants stayed guarded. Filtered historical resolved submissions also matched the focused repository/backendapp checks.",
    "evidence": [
      "docs/plans/remote-session-reconnection/evidence/results/task01-backend-focused.txt",
      "docs/plans/remote-session-reconnection/evidence/results/task01-task02-backend-focused.txt",
      "docs/plans/remote-session-reconnection/evidence/results/backend-targeted.txt",
      "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_settled_reattach_test.go",
      "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_historical.go",
      "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_snapshot.go",
      "apps/backend/internal/task/service/remote_recovery_snapshot.go",
      "apps/backend/internal/task/repository/sqlite/remote_recovery_settled_history.go",
      "apps/backend/internal/task/models/session_continuity.go",
      "apps/backend/internal/agent/runtime/lifecycle/durable_adoption.go"
    ],
    "sha256": {
      "apps/backend/internal/agent/runtime/lifecycle/durable_adoption.go": "b6fdf4ccf095035b95701e81458ec890d48a16652d583abe6e9c809820dcb07c",
      "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_historical.go": "c45f4361bd7930684f4e860aaadfcc8a32d6c108fe83db9f9d51847909931cd1",
      "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_settled_reattach_test.go": "483fa406fc9bc94500affeb610ad9611b04f38e17aa812ffee1d4e9093892c93",
      "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_snapshot.go": "bbc4419d069acea02a3c5b51e48ba0bf458d3b79b5c4ce48b4d99a544e4a8d4f",
      "apps/backend/internal/task/models/session_continuity.go": "553f3051d569cf80ec4e32cde1ad56508c9ffb88bf22b2cd24af226660a9ed50",
      "apps/backend/internal/task/repository/sqlite/remote_recovery_settled_history.go": "258dd61670855a7560b3ed884559602c6e8fd822aef878aec0766155aaa59271",
      "apps/backend/internal/task/service/remote_recovery_snapshot.go": "5c51b5f668b87b76a5f557b773dada8fd12a219f284772ade0256dff969840e9",
      "docs/plans/remote-session-reconnection/evidence/results/backend-targeted.txt": "8f579f60b400c270deef76f3b6f31939972bf3e24516785e4d7960e8df20c405",
      "docs/plans/remote-session-reconnection/evidence/results/task01-backend-focused.txt": "3987ed48716d2e103b3585a52d065661a7038748a0ea2c3440d155e1b22829bc",
      "docs/plans/remote-session-reconnection/evidence/results/task01-task02-backend-focused.txt": "a2a47eecc6746f33b59752fdcbf3db99973263525a72e562a4b025eeaca31e3e"
    },
    "verdict": "pass"
  }
]
```
