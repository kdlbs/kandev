---
id: "01-clear"
specification_version: 1
title: "Remove the last deferred launch key atomically"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-QUEUED-SESSION-OWNERSHIP-002
acceptance_criteria:
  - AC-TASKS-QUEUED-SESSION-OWNERSHIP-002.6
  - AC-TASKS-QUEUED-SESSION-OWNERSHIP-002.7
system_design:
  - ../../specs/tasks/system-design/queued-session-ownership.md
---

# Task 01: Remove the last deferred launch key atomically

## Summary

Reproduce the skipped launch with a real task repository. Correct the shared
compare-and-set write so clearing a ceiling-only record restores normal promotion.

## In scope

1. In `TestCeilingDropThenPromotionStartsOnce`, use `newSchedulingOrphanFixture`
   with separate automatic tasks for the drop and never-deferred control.
   Store a start via `models.CeilingRecordKeys`, drop as superseded and reload.
   Check key absence with a nonfatal assertion so the failed launch is also
   observable before the fix. Set the promotion marker, call
   `handleTaskQueuePromoted` and redeliver the same event.
2. In `setTaskDeferredLaunchIfUnchanged`, retain nil rejection, lock and
   whole-value comparison. For a matched existing ceiling record with an empty
   replacement, call `removeTaskMetadataKeyWithExecutor` on the same transaction.
   Require actual removal before proceeding. Preserve other writes and existing
   semantics for unrelated inputs. Continue through conditional owner release
   and commit. Document the empty remainder in the repository contract.
3. Extend the existing replay, discard, stale-prior and rollback cases.
   Check raw metadata membership after reload. A false ceiling flag alone
   cannot distinguish absence from an empty object.

## Out of scope

No migration, reader changes, workflow routing, session admission or UI changes.
Pause and resume issue no new clear here. Existing restart guards remain in force.

## Acceptance

- A clear alone dispatches nothing. Promotion launches once in both cases,
  even on duplicate delivery. Successful replay leaves no ceiling-only key.
- Mixed records retain every non-ceiling field and unrelated metadata.
- Stale removal loses without touching the successor. Failed owner release
  rolls back deletion and matching ownership together.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/task/repository/interface.go",
    "apps/backend/internal/task/repository/sqlite/deferred_launch_cas.go",
    "apps/backend/internal/task/repository/sqlite/deferred_launch_cas_test.go",
    "apps/backend/internal/task/repository/sqlite/task.go",
    "apps/backend/internal/orchestrator/ceiling_promotion_test.go",
    "apps/backend/internal/orchestrator/ceiling_claim.go",
    "apps/backend/internal/orchestrator/ceiling_replay.go",
    "apps/backend/internal/orchestrator/ceiling_replay_test.go",
    "apps/backend/internal/orchestrator/deferred_launch_consume_test.go",
    "apps/backend/internal/orchestrator/deferred_discard.go",
    "apps/backend/internal/orchestrator/deferred_discard_test.go",
    "apps/backend/internal/orchestrator/event_handlers_workflow.go",
    "apps/backend/internal/orchestrator/scheduling_orphan_recovery.go",
    "apps/backend/internal/orchestrator/scheduling_orphan_recovery_test.go",
    "apps/backend/internal/orchestrator/scheduling_orphan_interruption_test.go"
  ],
  "scenarios": [
    {
      "id": "atomic-clear", "owner": "01-clear", "ac": ["AC-TASKS-QUEUED-SESSION-OWNERSHIP-002.6"],
      "risk": "high", "cadence": "early", "surfaces": [],
      "setup": "Read a ceiling prior, then replace it. Separately install the owner failure trigger.",
      "action": "Attempt an empty replacement with the stale prior and an owner-releasing clear under the trigger.",
      "expected": "Lost comparison preserves the successor. Trigger failure retains both the original record and owner.",
      "check": "SQLite stale-prior and rollback tests below, including empty and nonempty replacements, with persisted readback."
    },
    {
      "id": "promotion", "owner": "01-clear", "ac": ["AC-TASKS-QUEUED-SESSION-OWNERSHIP-002.7"],
      "cadence": "focused", "surfaces": [],
      "setup": "Seed eligible automatic tasks with and without a ceiling-only drop.",
      "action": "Reload, promote and repeat delivery. Separately free capacity for a refused replay.",
      "expected": "No residual key, no launch from drop alone, one launch per promoted task and one replay after release.",
      "check": "TestCeilingDropThenPromotionStartsOnce and TestDrainDeferredCeilingLaunches_StillDeferredThenSucceedsOnceSlotFrees with launch counts and metadata readback."
    },
    {
      "id": "retained-owner", "owner": "01-clear", "ac": ["AC-TASKS-QUEUED-SESSION-OWNERSHIP-002.7"],
      "surfaces": [],
      "setup": "Seed a mixed record, a ceiling-only automation discard and separate malformed startup cases.",
      "action": "Discard the ceiling intent. Run startup recovery on the independent malformed tasks.",
      "expected": "Mixed intent survives unchanged. Ceiling-only discard removes the key and releases only matching ownership. Legacy malformed tasks stay held.",
      "check": "TestDiscardDeferredCeilingLaunch cases and TestSchedulingOrphanMalformedDeferredIntentKeepsItsOwner with persisted metadata and session counts."
    }
  ]
}
```

## Verification

Run the new promotion test first to capture the failure. The highest risk is
deleting a replacement between comparison and cleanup. Run atomic-clear before
the integrated cases. Retain verbose test output with the readback and dispatch
assertions for each scenario. These checks use SQLite and the shared repository
path. PostgreSQL execution remains unverified locally.

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/task/repository/sqlite -run '^Test(SetTaskDeferredLaunch|ClearTaskDeferredLaunchAndReleaseOwnership)' -count=1 -v)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/orchestrator -run '^Test(CeilingDropThenPromotionStartsOnce|DrainDeferredCeilingLaunches|DiscardDeferredCeilingLaunch|SchedulingOrphanMalformedDeferredIntentKeepsItsOwner)' -count=1 -v)
git diff --check
```

## Files likely touched

Under `apps/backend/internal/`:

- `task/repository/interface.go` and `task/repository/sqlite/deferred_launch_cas.go`
- `task/repository/sqlite/deferred_launch_cas_test.go`
- `orchestrator/ceiling_promotion_test.go`, `orchestrator/ceiling_replay_test.go` and `orchestrator/deferred_discard_test.go`

## Dependencies

None.

## Risks

An early return after deletion could skip owner release. Reuse the common commit path.

## Parallelism

sequential

## Inputs

[Plan and diagnosis](plan.md), queued session ownership sections on deferred
entry and explicit discard, and the WIP take transaction.

## Results

```json
[
  {
    "id": "promotion",
    "attempt": 1,
    "revision": "d6a48f3b1afa1cf2c053e036ade41c092a2fa580",
    "digest": "1b9c2a24ee0aa761df723b1c5bdce75936587ab08d8ea6b0256a0def023db3da",
    "observed": "With just the regression added, the control launched and the cleared task retained map[] and failed to launch.",
    "evidence": [
      "~/.cache/kdev-control/runs/6213/red"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/6213/red": "e4841ff3ee7216c6db651768ecab53f81fd177930a5c593bbc4a70a3f7eea7e1"
    },
    "verdict": "fail"
  },
  {
    "id": "atomic-clear",
    "attempt": 1,
    "revision": "d6a48f3b1afa1cf2c053e036ade41c092a2fa580",
    "digest": "de257a4aa6b2d370ba022df851ae6c074787b1f915c8417e68a2a4d28ae6bb63",
    "observed": "Stale empty and nonempty replacements lost to the successor. Failed conditional release preserved both record and owner.",
    "evidence": [
      "~/.cache/kdev-control/runs/6213/green"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/6213/green": "d7991a4b2b00c61bc3106e42a5fece29b5a5c086ab6ddebbb5ebffd74ef0b021"
    },
    "verdict": "pass"
  },
  {
    "id": "promotion",
    "attempt": 2,
    "revision": "d6a48f3b1afa1cf2c053e036ade41c092a2fa580",
    "digest": "de257a4aa6b2d370ba022df851ae6c074787b1f915c8417e68a2a4d28ae6bb63",
    "observed": "Control and cleared tasks each launched once despite redelivery. The successful replay removed the metadata key.",
    "evidence": [
      "~/.cache/kdev-control/runs/6213/green"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/6213/green": "d7991a4b2b00c61bc3106e42a5fece29b5a5c086ab6ddebbb5ebffd74ef0b021"
    },
    "verdict": "pass",
    "resolution": "Remove the empty remainder under the existing locked comparison. The new promotion test moved to ceiling_promotion_test.go to keep the large replay file bounded."
  },
  {
    "id": "retained-owner",
    "attempt": 1,
    "revision": "d6a48f3b1afa1cf2c053e036ade41c092a2fa580",
    "digest": "de257a4aa6b2d370ba022df851ae6c074787b1f915c8417e68a2a4d28ae6bb63",
    "observed": "Mixed intent survived, matching ownership cleared, successor ownership survived, and malformed startup tasks stayed held.",
    "evidence": [
      "~/.cache/kdev-control/runs/6213/green"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/6213/green": "d7991a4b2b00c61bc3106e42a5fece29b5a5c086ab6ddebbb5ebffd74ef0b021"
    },
    "verdict": "pass"
  }
]
```
