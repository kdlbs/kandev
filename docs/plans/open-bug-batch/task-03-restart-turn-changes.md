---
id: "03-restart-turn-changes"
specification_version: 1
title: "Keep changed files for remote turns that span a restart"
status: done
wave: 3
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-TURN-CHANGES-003
acceptance_criteria:
  - AC-TASKS-TURN-CHANGES-003.4
  - AC-TASKS-TURN-CHANGES-003.5
system_design:
  - ../../specs/tasks/system-design/turn-change-preservation.md
---





# Task 03: Keep changed files for remote turns that span a restart

## Summary

A remote turn that is running during a backend restart loses its changed-files record because recovery omits the checkout identities ([#5568](https://github.com/kdlbs/kandev/issues/5568)).

## In scope

Follow [durability and recovery](../../specs/tasks/system-design/turn-change-preservation.md#durability-and-recovery).
In `prepareRemoteExecution`, call `populateLaunchTurnChangeCheckouts` after the legacy session evidence is applied and before delivery is restored.

## Out of scope

Turns that ended without an accepted end boundary, local executors, and new persisted state.

## Acceptance

- A reattached remote execution has the same checkout identities as a fresh launch, including multiple repositories.
- A missing or mismatched manifest does not block recovery and does not create a false record.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agent/runtime/lifecycle/remote_recovery.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_turn_changes.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_turn_changes_test.go"
  ],
  "scenarios": [
    {
      "id": "S1",
      "ac": [
        "AC-TASKS-TURN-CHANGES-003.4",
        "AC-TASKS-TURN-CHANGES-003.5"
      ],
      "owner": "lifecycle remote recovery tests",
      "setup": "A persisted remote execution with a two-repository workspace manifest and a turn in progress",
      "action": "Recover it with a new manager",
      "expected": "Turn admission returns the checkout identities of the original launch before delivery resumes",
      "check": "(cd apps/backend && go test ./internal/agent/runtime/lifecycle -run 'TurnChange|RemoteRecovery' -count=1)",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "S2",
      "ac": [
        "AC-TASKS-TURN-CHANGES-003.5"
      ],
      "owner": "lifecycle remote recovery tests",
      "setup": "The same execution with a missing manifest, then a mismatched one",
      "action": "Recover it",
      "expected": "Recovery succeeds with no checkout identities",
      "check": "(cd apps/backend && go test ./internal/agent/runtime/lifecycle -run 'TurnChange|RemoteRecovery' -count=1)",
      "surfaces": []
    }
  ]
}
```

## Verification

```bash
(cd apps/backend && go test ./internal/agent/runtime/lifecycle -run 'TurnChange|RemoteRecovery' -count=1)
```

## Files likely touched

- `apps/backend/internal/agent/runtime/lifecycle/remote_recovery.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_turn_changes_test.go`

## Dependencies

None.

## Risks

Calling it after delivery is restored would leave a race with the first terminal event.

## Parallelism

Independent of the other orders. Run Go test builds one at a time on a memory-limited host.

## Inputs

`populateLaunchTurnChangeCheckouts` and the existing remote recovery fixtures.

## Results

```json
[
  {
    "id": "S1",
    "attempt": 1,
    "revision": "7de642e177498427e126ce6c8402ba430d853b23 plus Task 03 regression test, before the recovery fix",
    "digest": "fef88dd78b3c103e866d2c385419a00cdb38aa966c069a61f975b08aa62ad7ff",
    "observed": "The recovered execution had no checkout identities although the matching manifest held two repositories.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-60e5aac0-f130-43de-91a0-4444524e9458-implement/task-03-turn-recovery.md"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-60e5aac0-f130-43de-91a0-4444524e9458-implement/task-03-turn-recovery.md": "124e5ec2826c6721009b96d33e0ad91270f765eb7b46f56e3f651d8e4d0538f2"
    },
    "verdict": "fail"
  },
  {
    "id": "S1",
    "attempt": 2,
    "resolution": "Populate the recovered execution's launch checkout identities before restoring delivery, then rerun the regression and work-order checks.",
    "revision": "7de642e177498427e126ce6c8402ba430d853b23 plus Task 03 source and test changes",
    "digest": "f3fde46b596010c99a1acbbd0f41d7f9073833d6aab3330e003ddd0382ab327c",
    "observed": "Recovery restored both repository checkout identities and returned no identities without a matching manifest.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-60e5aac0-f130-43de-91a0-4444524e9458-implement/task-03-turn-recovery.md"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-60e5aac0-f130-43de-91a0-4444524e9458-implement/task-03-turn-recovery.md": "124e5ec2826c6721009b96d33e0ad91270f765eb7b46f56e3f651d8e4d0538f2"
    },
    "verdict": "pass"
  },
  {
    "id": "S2",
    "attempt": 1,
    "revision": "7de642e177498427e126ce6c8402ba430d853b23 plus Task 03 regression test, before the recovery fix",
    "digest": "fef88dd78b3c103e866d2c385419a00cdb38aa966c069a61f975b08aa62ad7ff",
    "observed": "Missing and mismatched manifests were not read during recovery.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-60e5aac0-f130-43de-91a0-4444524e9458-implement/task-03-turn-recovery.md"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-60e5aac0-f130-43de-91a0-4444524e9458-implement/task-03-turn-recovery.md": "124e5ec2826c6721009b96d33e0ad91270f765eb7b46f56e3f651d8e4d0538f2"
    },
    "verdict": "fail"
  },
  {
    "id": "S2",
    "attempt": 2,
    "resolution": "Lookup the manifest during reconstruction while retaining the existing fail-open behavior for absent or mismatched manifests.",
    "revision": "7de642e177498427e126ce6c8402ba430d853b23 plus Task 03 source and test changes",
    "digest": "f3fde46b596010c99a1acbbd0f41d7f9073833d6aab3330e003ddd0382ab327c",
    "observed": "Recovery succeeded with no checkout identities for both missing and mismatched manifests.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-60e5aac0-f130-43de-91a0-4444524e9458-implement/task-03-turn-recovery.md"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-60e5aac0-f130-43de-91a0-4444524e9458-implement/task-03-turn-recovery.md": "124e5ec2826c6721009b96d33e0ad91270f765eb7b46f56e3f651d8e4d0538f2"
    },
    "verdict": "pass"
  },
  {
    "id": "S1",
    "attempt": 3,
    "resolution": "Refreshed the receipt against the updated work-order and linked design inputs; reran the focused scenario checks on the current working tree.",
    "command": "(cd apps/backend && go test ./internal/agent/runtime/lifecycle -run 'TurnChange|RemoteRecovery' -count=1)",
    "revision": "baacaca6ed9ccae7145abd553680ce9f2eab43e0 plus tested working tree",
    "digest": "d0ec4f7921be7d1d32ba5abc74d5c14cdb4180f24fb4a17c63eb20091a7c7ce3",
    "observed": "Lifecycle turn-change tests passed.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/final-implementation-run.md"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/final-implementation-run.md": "41a8d1887d92dc3ef07e3e7bebadb36161419fe4ec62b605a0c9350e0624f254"
    },
    "verdict": "pass"
  },
  {
    "id": "S2",
    "attempt": 3,
    "resolution": "Refreshed the receipt against the updated work-order and linked design inputs; reran the focused scenario checks on the current working tree.",
    "command": "(cd apps/backend && go test ./internal/agent/runtime/lifecycle -run 'TurnChange|RemoteRecovery' -count=1)",
    "revision": "baacaca6ed9ccae7145abd553680ce9f2eab43e0 plus tested working tree",
    "digest": "d0ec4f7921be7d1d32ba5abc74d5c14cdb4180f24fb4a17c63eb20091a7c7ce3",
    "observed": "Remote-recovery lifecycle tests passed.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/final-implementation-run.md"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/final-implementation-run.md": "41a8d1887d92dc3ef07e3e7bebadb36161419fe4ec62b605a0c9350e0624f254"
    },
    "verdict": "pass"
  }
]
```
