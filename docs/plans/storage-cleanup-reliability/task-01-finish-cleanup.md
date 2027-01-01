---
id: "01-finish-cleanup"
specification_version: 1
title: "Let one cleanup finish"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-SYSTEM-PAGE-CLEANUP-RELIABILITY-002
acceptance_criteria:
  - AC-SYSTEM-PAGE-CLEANUP-RELIABILITY-002.1
  - AC-SYSTEM-PAGE-CLEANUP-RELIABILITY-002.2
  - AC-SYSTEM-PAGE-CLEANUP-RELIABILITY-002.3
  - AC-SYSTEM-PAGE-CLEANUP-RELIABILITY-002.4
  - AC-SYSTEM-PAGE-CLEANUP-RELIABILITY-002.5
system_design:
  - ../../specs/system-page/system-design/storage-cleanup-reliability.md
---

# Task 01: Let one cleanup finish

## Summary

Keep changed files and carry on, and let a confirmed manual cleanup use several bounded passes.

## In scope

- Skipping and counting changed files in `deleteCandidates`.
- The manual pass loop, its limits and the settings check between passes.
- The new result fields, and hot protection as information instead of an error.

## Out of scope

- Web text and actions, which belong to task 05.
- Scheduler timing and per-pass limits.

## Acceptance

- A changed file survives and every other planned file is processed.
- A cache larger than one pass is reduced by one manual cleanup. Every deletion follows a valid scan of the same policy.
- A run that ends at or below the trigger is stored as succeeded.

## UI mocks

No visual change in this work order.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/system/storage/gocache/cleanup_hot_protection_test.go",
    "apps/backend/internal/system/storage/gocache/cleanup_session.go",
    "apps/backend/internal/system/storage/gocache/cleanup_session_invalidation_test.go",
    "apps/backend/internal/system/storage/gocache/cleanup_session_ops.go",
    "apps/backend/internal/system/storage/gocache/cleanup_session_recovery_test.go",
    "apps/backend/internal/system/storage/gocache/direct_cleanup.go",
    "apps/backend/internal/system/storage/gocache/direct_cleanup_safety_test.go",
    "apps/backend/internal/system/storage/gocache/direct_cleanup_test.go",
    "apps/backend/internal/system/storage/gocache/provider.go",
    "apps/backend/internal/system/storage/gocache/provider_test.go",
    "apps/backend/internal/system/storage/gocache/retention.go",
    "apps/backend/internal/system/storage/operations.go",
    "apps/backend/internal/system/storage/operations_test.go",
    "apps/backend/internal/system/storage/runner.go",
    "apps/backend/internal/system/storage/runner_go_cache_test.go"
  ],
  "scenarios": [
    {
      "id": "changed-file-survives",
      "ac": [
        "AC-SYSTEM-PAGE-CLEANUP-RELIABILITY-002.1",
        "AC-SYSTEM-PAGE-CLEANUP-RELIABILITY-002.5"
      ],
      "owner": "01-finish-cleanup",
      "setup": "A temporary cache above its trigger, with one planned file touched, replaced or linked after the scan.",
      "action": "Run cleanup.",
      "expected": "That file remains and is counted. Other planned files are deleted. The run succeeds at or below the trigger.",
      "check": "Run the gocache tests. Change `TestCleanupSkipsChangedCandidate` to expect the skip.",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "manual-passes",
      "ac": [
        "AC-SYSTEM-PAGE-CLEANUP-RELIABILITY-002.2",
        "AC-SYSTEM-PAGE-CLEANUP-RELIABILITY-002.4"
      ],
      "owner": "01-finish-cleanup",
      "setup": "A small injected entry limit, an injected clock, and a second caller waiting for the mutation gate.",
      "action": "Run explicit cleanup. Repeat with a policy change, cancellation, no progress and the time limit.",
      "expected": "Passes continue to the goal. The other caller runs between passes. Each stop condition ends the work with the bytes removed so far. A scheduled call runs one pass.",
      "check": "Run the gocache and storage tests with the race detector.",
      "surfaces": []
    },
    {
      "id": "unsafe-change-stops",
      "ac": ["AC-SYSTEM-PAGE-CLEANUP-RELIABILITY-002.3"],
      "owner": "01-finish-cleanup",
      "setup": "A replaced parent folder, a changed mount identity and a replaced root during deletion.",
      "action": "Continue the manual cleanup.",
      "expected": "No file is deleted through the replacement. A new scan proves the trigger again, at most three times. A changed root ends the cleanup.",
      "check": "Run the existing safety, invalidation and mount tests plus the restart limit test.",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    }
  ]
}
```

## Verification

Run from the repository root. Browser tests need the prerequisites in the
[E2E quick start](../../../apps/web/e2e/README.md).

```bash
(cd apps/backend && go test -trimpath -race ./internal/system/storage/gocache ./internal/system/storage)
```

## Files likely touched

- The files in the scenario inputs.

## Dependencies

None.

## Risks

- Skipping must apply only to the final file check. Folder, mount and root failures must keep their stricter path.
- Bytes over several passes must not be counted twice.

## Parallelism

`parallel-safe with tasks 03 and 04`

## Inputs

- [Requirement 002](../../specs/system-page/requirements/storage-cleanup-reliability.md) and [cleanup passes](../../specs/system-page/system-design/storage-cleanup-reliability.md#cleanup-passes).
- `TestCleanupRetiresInvalidatedScanDuringRemoval`, `TestCleanupDoesNotDiscoverUserDefaultCache` and the hot protection tests stay as controls.

## Results

```json
[
  {
    "id": "changed-file-survives",
    "attempt": 1,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d",
    "digest": "7c6acba856fb3828ef1c52040e7752dd806d43144016c46ff09dadce043a585f",
    "observed": "The first changed-file regression failed with cache_scan_invalidated and reclaimed no bytes. The fixed regression passes: the changed candidate remains, other planned files are deleted, and the changed file is counted.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/task-01/changed-file-survives.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/task-01/changed-file-survives.txt": "1a9e864b4c2ac78898496bc536e3d322cb15a2737e028a2be974dabb87c72075"
    },
    "verdict": "pass"
  },
  {
    "id": "manual-passes",
    "attempt": 1,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d",
    "digest": "7c6acba856fb3828ef1c52040e7752dd806d43144016c46ff09dadce043a585f",
    "observed": "Focused tests cover multiple bounded passes with the mutation gate available between passes, policy changes, cancellation, the overall deadline, no progress, and the scheduled single-pass limit. The required race command passes for both storage packages.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/task-01/manual-passes.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/task-01/manual-passes.txt": "c5cce97915d38f058d99b59972fd0b2089001723beeeb2118d50020c40e0b5df"
    },
    "verdict": "pass"
  },
  {
    "id": "unsafe-change-stops",
    "attempt": 1,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d",
    "digest": "7c6acba856fb3828ef1c52040e7752dd806d43144016c46ff09dadce043a585f",
    "observed": "The required race run passes the existing parent-directory, mount-identity, root-replacement and invalidation safety cases plus the three-restart cap regression.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/task-01/unsafe-change-stops.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/task-01/unsafe-change-stops.txt": "fec8847cfbbcb631c15d828db02ee7316b14b0f26acd6caec78a29d0f0fe2d3c"
    },
    "verdict": "pass"
  },
  {
    "id": "changed-file-survives",
    "attempt": 2,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d",
    "digest": "ea78b7e7fab3ee69f3684c1826d7f9bbe2d1536c27555c98ee8c621f34fd3027",
    "observed": "The refreshed race suite passes: a changed cache candidate remains and is counted while other planned files are deleted; the run succeeds at or below its trigger.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-resume/task-01-race-attempt-2.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-resume/task-01-race-attempt-2.txt": "58509b7815155b1561ef4f4cc8aca8b9fd934225db5038c1151716eb8846d8d6"
    },
    "verdict": "pass",
    "resolution": "Refreshed the stale receipt against the current cleanup inputs and provider implementation."
  },
  {
    "id": "manual-passes",
    "attempt": 2,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d",
    "digest": "ea78b7e7fab3ee69f3684c1826d7f9bbe2d1536c27555c98ee8c621f34fd3027",
    "observed": "The first refreshed race run failed in the time-limit case: hot-protected entries alone returned a nil CanContinue value instead of false.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-resume/task-01-race.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-resume/task-01-race.txt": "f3026e58e6bd71baaac16162fa71d34b2f7b4f5d573d2b62ded177ed476d116b"
    },
    "verdict": "fail",
    "resolution": "Set CanContinue false when the time limit is reached with only hot-protected entries, then reran the full gocache/storage race command."
  },
  {
    "id": "manual-passes",
    "attempt": 3,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d",
    "digest": "ea78b7e7fab3ee69f3684c1826d7f9bbe2d1536c27555c98ee8c621f34fd3027",
    "observed": "The full race suite passes with bounded repeated passes, gate availability between passes, policy-change and cancellation stops, time-limit and no-progress stops, and the scheduled single-pass limit.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-resume/task-01-race-attempt-2.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-resume/task-01-race-attempt-2.txt": "58509b7815155b1561ef4f4cc8aca8b9fd934225db5038c1151716eb8846d8d6"
    },
    "verdict": "pass",
    "resolution": "The time-limit continuation regression now passes with the corrected CanContinue value."
  },
  {
    "id": "unsafe-change-stops",
    "attempt": 2,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d",
    "digest": "ea78b7e7fab3ee69f3684c1826d7f9bbe2d1536c27555c98ee8c621f34fd3027",
    "observed": "The full race suite passes the parent-directory, mount-identity, root-replacement and invalidation cases plus the three-restart cap.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-resume/task-01-race-attempt-2.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-resume/task-01-race-attempt-2.txt": "58509b7815155b1561ef4f4cc8aca8b9fd934225db5038c1151716eb8846d8d6"
    },
    "verdict": "pass",
    "resolution": "Refreshed the stale receipt against the current cleanup inputs and race-tested the unchanged safety boundary."
  },
  {
    "id": "changed-file-survives",
    "attempt": 3,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d",
    "digest": "e7e0cce765f3d051b793392f169301fb062b6b12d5b71b73dcd91516abbe955f",
    "observed": "The gocache/storage race suite passes after the incomplete-scan string was moved to a package constant. Changed cache candidates remain and are counted while other planned files are deleted; the run succeeds at or below its trigger.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-resume/task-01-race-attempt-3.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-resume/task-01-race-attempt-3.txt": "f9151e32d95cd6be86b5ac68efaeb11a278cc1ec5455f640ff8880ced8bf34ff"
    },
    "verdict": "pass",
    "resolution": "Reran the required race command after the lint-only constant extraction; its value and cleanup behavior are unchanged."
  },
  {
    "id": "manual-passes",
    "attempt": 4,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d",
    "digest": "e7e0cce765f3d051b793392f169301fb062b6b12d5b71b73dcd91516abbe955f",
    "observed": "The gocache/storage race suite passes bounded repeated cleanup, mutation-gate availability, policy-change and cancellation stops, time-limit and no-progress stops, and the scheduled single-pass limit.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-resume/task-01-race-attempt-3.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-resume/task-01-race-attempt-3.txt": "f9151e32d95cd6be86b5ac68efaeb11a278cc1ec5455f640ff8880ced8bf34ff"
    },
    "verdict": "pass",
    "resolution": "Reran the race suite after the lint-only constant extraction; the hot-protection time-limit regression remains green."
  },
  {
    "id": "unsafe-change-stops",
    "attempt": 3,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d",
    "digest": "e7e0cce765f3d051b793392f169301fb062b6b12d5b71b73dcd91516abbe955f",
    "observed": "The gocache/storage race suite passes parent-directory, mount-identity, root-replacement and invalidation cases plus the three-restart cap.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-resume/task-01-race-attempt-3.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-resume/task-01-race-attempt-3.txt": "f9151e32d95cd6be86b5ac68efaeb11a278cc1ec5455f640ff8880ced8bf34ff"
    },
    "verdict": "pass",
    "resolution": "Reran the race suite after the lint-only constant extraction; replacement-root protections continue to pass."
  },
  {
    "id": "changed-file-survives",
    "attempt": 4,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d",
    "digest": "fc0b9fba4d46440b04fc22587aca0cc1039f1fde64ddd0d405aadd59c2dc5216",
    "observed": "The gocache/storage race suite passes with the accepted persistence-contention decision and the November decision superseded. Changed cache candidates remain and are counted while other planned files are deleted; the run succeeds at or below its trigger.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-resume/task-01-race-attempt-3.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-resume/task-01-race-attempt-3.txt": "f9151e32d95cd6be86b5ac68efaeb11a278cc1ec5455f640ff8880ced8bf34ff"
    },
    "verdict": "pass",
    "resolution": "Refreshed the receipt to bind the accepted ADR and superseded decision; cleanup source and test behavior were unchanged."
  },
  {
    "id": "manual-passes",
    "attempt": 5,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d",
    "digest": "fc0b9fba4d46440b04fc22587aca0cc1039f1fde64ddd0d405aadd59c2dc5216",
    "observed": "The gocache/storage race suite passes bounded repeated cleanup, mutation-gate availability, policy-change and cancellation stops, time-limit and no-progress stops, and the scheduled single-pass limit.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-resume/task-01-race-attempt-3.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-resume/task-01-race-attempt-3.txt": "f9151e32d95cd6be86b5ac68efaeb11a278cc1ec5455f640ff8880ced8bf34ff"
    },
    "verdict": "pass",
    "resolution": "Refreshed the receipt to bind the accepted ADR and superseded decision; the already-tested race cases remain unchanged."
  },
  {
    "id": "unsafe-change-stops",
    "attempt": 4,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d",
    "digest": "fc0b9fba4d46440b04fc22587aca0cc1039f1fde64ddd0d405aadd59c2dc5216",
    "observed": "The gocache/storage race suite passes parent-directory, mount-identity, root-replacement and invalidation cases plus the three-restart cap.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-resume/task-01-race-attempt-3.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-resume/task-01-race-attempt-3.txt": "f9151e32d95cd6be86b5ac68efaeb11a278cc1ec5455f640ff8880ced8bf34ff"
    },
    "verdict": "pass",
    "resolution": "Refreshed the receipt to bind the accepted ADR and superseded decision; replacement-root protections continue to pass."
  },
  {
    "id": "changed-file-survives",
    "attempt": 5,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d",
    "digest": "7b5536fa5d9243d7fbb9c7155b6a9b45d72037b927c5567ce84995a8eb57865c",
    "observed": "In the isolated storage checkout, `(cd apps/backend && go test -trimpath -race ./internal/system/storage/gocache ./internal/system/storage)` passes. The changed candidate is retained and counted while other planned files are deleted; the run succeeds at or below its trigger.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-isolated/task-01-race.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-isolated/task-01-race.txt": "d3107b888747db4837159262b44b747fb4027e53a83c573be745d28db5d937c6"
    },
    "verdict": "pass",
    "resolution": "Fresh isolated implementation rerun after the storage package inputs were split from persistence. Previous attempts remain unchanged; this attempt binds the current order digest and the storage-only worktree."
  },
  {
    "id": "manual-passes",
    "attempt": 6,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d",
    "digest": "7b5536fa5d9243d7fbb9c7155b6a9b45d72037b927c5567ce84995a8eb57865c",
    "observed": "The isolated race command passes multiple bounded manual passes, yields the mutation gate between passes, and covers policy changes, cancellation, deadline, no progress, and the scheduled single-pass limit.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-isolated/task-01-race.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-isolated/task-01-race.txt": "d3107b888747db4837159262b44b747fb4027e53a83c573be745d28db5d937c6"
    },
    "verdict": "pass",
    "resolution": "Fresh isolated implementation rerun after the storage package inputs were split from persistence. Previous attempts remain unchanged; this attempt binds the current order digest and the storage-only worktree."
  },
  {
    "id": "unsafe-change-stops",
    "attempt": 5,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d",
    "digest": "7b5536fa5d9243d7fbb9c7155b6a9b45d72037b927c5567ce84995a8eb57865c",
    "observed": "The isolated race command passes the parent replacement, mount identity, root replacement, invalidation, and restart-cap safety cases; deletion stops before crossing an unsafe replacement.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-isolated/task-01-race.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/implement-isolated/task-01-race.txt": "d3107b888747db4837159262b44b747fb4027e53a83c573be745d28db5d937c6"
    },
    "verdict": "pass",
    "resolution": "Fresh isolated implementation rerun after the storage package inputs were split from persistence. Previous attempts remain unchanged; this attempt binds the current order digest and the storage-only worktree."
  },
  {
    "id": "changed-file-survives",
    "attempt": 6,
    "revision": "ab61bdf470d46eedb1a72ebda3ea2cb55f764968",
    "digest": "b52193ac889e5ded853ce50232ddca94355f59fbfd5ac03fe02ccf1b3a26ad63",
    "observed": "Storage race tests pass: a changed candidate stays and is counted while other planned files go. A live run with a recently used file kept it and succeeded.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/review-qa/backend-race.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/review-qa/backend-race.txt": "f519bed38f9e3d2a91652f512ebf3c234e7541725b701edf9d13f1d93a30d3f0"
    },
    "verdict": "pass",
    "resolution": "Review & QA rerun after the review fixes changed this order's inputs. Earlier attempts remain as history."
  },
  {
    "id": "manual-passes",
    "attempt": 7,
    "revision": "ab61bdf470d46eedb1a72ebda3ea2cb55f764968",
    "digest": "b52193ac889e5ded853ce50232ddca94355f59fbfd5ac03fe02ccf1b3a26ad63",
    "observed": "Storage race tests pass repeated bounded passes, gate release, policy change, cancellation, no progress and the time limit.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/review-qa/backend-race.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/review-qa/backend-race.txt": "f519bed38f9e3d2a91652f512ebf3c234e7541725b701edf9d13f1d93a30d3f0"
    },
    "verdict": "pass",
    "resolution": "Review & QA rerun after the review fixes changed this order's inputs. Earlier attempts remain as history."
  },
  {
    "id": "unsafe-change-stops",
    "attempt": 6,
    "revision": "ab61bdf470d46eedb1a72ebda3ea2cb55f764968",
    "digest": "b52193ac889e5ded853ce50232ddca94355f59fbfd5ac03fe02ccf1b3a26ad63",
    "observed": "Storage race tests pass parent, mount and root replacement and the restart limit.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/review-qa/backend-race.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/review-qa/backend-race.txt": "f519bed38f9e3d2a91652f512ebf3c234e7541725b701edf9d13f1d93a30d3f0"
    },
    "verdict": "pass",
    "resolution": "Review & QA rerun after the review fixes changed this order's inputs. Earlier attempts remain as history."
  },
  {
    "id": "changed-file-survives",
    "attempt": 7,
    "revision": "9785e063d21bf56383a2cb425080f2908f6d6aad",
    "digest": "8b3ac8084b274d74a1e3f5ee9b65a912faacd15b148fa181336853d2907b5733",
    "observed": "The Go cache race suite passes. TestCleanupSkipsChangedCandidate confirms replacement content survives and the cleanup reports a skip.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-20270101/backend-storage-race.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-20270101/backend-storage-race.txt": "1fa751aa6c675acc8ba8f0053b3f96e42bef62d119fbc47a730752ada112621b"
    },
    "verdict": "pass",
    "resolution": "Fresh race-detector attempt against the amended inputs; earlier attempts remain as history.",
    "proof_environment": "Local Go storage packages and backendapp tests with the race detector."
  },
  {
    "id": "manual-passes",
    "attempt": 8,
    "revision": "9785e063d21bf56383a2cb425080f2908f6d6aad",
    "digest": "8b3ac8084b274d74a1e3f5ee9b65a912faacd15b148fa181336853d2907b5733",
    "observed": "Storage, Go cache and backendapp storage tests pass under the race detector, including bounded manual cleanup passes.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-20270101/backend-storage-race.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-20270101/backend-storage-race.txt": "1fa751aa6c675acc8ba8f0053b3f96e42bef62d119fbc47a730752ada112621b"
    },
    "verdict": "pass",
    "resolution": "Fresh race-detector attempt against the amended inputs; earlier attempts remain as history.",
    "proof_environment": "Local Go storage packages and backendapp tests with the race detector."
  },
  {
    "id": "unsafe-change-stops",
    "attempt": 7,
    "revision": "9785e063d21bf56383a2cb425080f2908f6d6aad",
    "digest": "8b3ac8084b274d74a1e3f5ee9b65a912faacd15b148fa181336853d2907b5733",
    "observed": "Safety, invalidation, mount mismatch, scan failure and restart-limit cases pass under the race detector.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-20270101/backend-storage-race.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/storage-cleanup-reliability/delivery-20270101/backend-storage-race.txt": "1fa751aa6c675acc8ba8f0053b3f96e42bef62d119fbc47a730752ada112621b"
    },
    "verdict": "pass",
    "resolution": "Fresh race-detector attempt against the amended inputs; earlier attempts remain as history.",
    "proof_environment": "Local Go storage packages and backendapp tests with the race detector."
  }
]
```
