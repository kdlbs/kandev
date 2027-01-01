---
id: "01-lock-safe-status-apply"
specification_version: 1
title: "Make PR result application lock-safe"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-INTEGRATIONS-GITHUB-CONNECTION-AVAILABILITY-001
acceptance_criteria:
  - AC-INTEGRATIONS-GITHUB-CONNECTION-AVAILABILITY-001.1
  - AC-INTEGRATIONS-GITHUB-CONNECTION-AVAILABILITY-001.2
  - AC-INTEGRATIONS-GITHUB-CONNECTION-AVAILABILITY-001.3
system_design:
  - ../../specs/integrations/system-design/github-connection-availability.md
---
# Task 01: Make PR result application lock-safe

## Summary

Stop pull request status and discovery application from deadlocking the workspace
connection. Let nested work re-enter a live write lock, and use one lock order for
all results.

## In scope

- Stripe lease and `holdsWorkspaceMutation` helper.
- Context parameter on the PAT read-lock callback.
- Workspace lock before lifecycle lock in `applyPRWatchStatusResult`, with the
  required-review lookup still inside both.
- The same lock order in `applyPRWatchDiscoveryResult` and
  `applyEmptyPRWatchDiscoveryResult`.
- Five regressions in a new test file.

## Out of scope

- Moving provider reads out of the critical sections.
- Nested mutations on different stripes, which the design does not support.
- Changes to individual callers, schema, API or UI.
- Feedback persistence, owned by task 02.

## Acceptance

- All three entry points finish for a PAT workspace with nil `RequiredReviews`,
  including when a subscriber resolves the PAT, and a later resolution completes.
- Concurrent on-demand and poller application for one watch both finish, for status
  and discovery results, and the newer status is the final stored state.
- A live lease re-enters any workspace on its stripe. A released lease waits for an
  active connection writer.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/github/auth_resolver.go",
    "apps/backend/internal/github/branch_protection.go",
    "apps/backend/internal/github/poller.go",
    "apps/backend/internal/github/service.go",
    "apps/backend/internal/github/service_enterprise_hosts.go",
    "apps/backend/internal/github/service_pr_watch.go",
    "apps/backend/internal/github/service_pr_watch_batched.go",
    "apps/backend/internal/github/service_pr_watch_result.go",
    "apps/backend/internal/github/service_pr_watch_retirement.go",
    "apps/backend/internal/github/service_pr_watch_locking_test.go"
  ],
  "scenarios": [
    {
      "id": "pat-status-reentry",
      "ac": ["AC-INTEGRATIONS-GITHUB-CONNECTION-AVAILABILITY-001.1"],
      "owner": "01-lock-safe-status-apply",
      "setup": "PAT workspace using the NewService read-lock callback; one numbered watch; status with nil RequiredReviews, and one with RequiredReviews set plus a synchronous subscriber that calls resolveAutomationClient directly",
      "action": "apply through batched polling, REST polling and SyncTaskPR, then resolve the PAT again",
      "expected": "each application returns within the bound, the subscriber ran and resolved, the required review count is stored, and the later resolution completes",
      "check": "TestPRStatusApplyReleasesPATWorkspaceConnection",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "concurrent-status-lock-order",
      "ac": ["AC-INTEGRATIONS-GITHUB-CONNECTION-AVAILABILITY-001.2"],
      "owner": "01-lock-safe-status-apply",
      "setup": "same fixture; RequiredReviews populated; status case has a second task linked to the same PR so syncInboxWatchConsumers must nest a workspace mutation; discovery case creates a new association; a subscriber blocks on a barrier under the lifecycle lock",
      "action": "start an on-demand application on a plain context; when the subscriber runs, probe the workspace stripe with TryRLock, start the poller application, then release the barrier",
      "expected": "the probe fails because the stripe is held, the subscriber and the second consumer update are observed, and both applications finish",
      "check": "TestConcurrentPRWatchApplyDoesNotDeadlock",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "slow-lookup-order",
      "ac": ["AC-INTEGRATIONS-GITHUB-CONNECTION-AVAILABILITY-001.2"],
      "owner": "01-lock-safe-status-apply",
      "setup": "one watch; older status A with nil RequiredReviews gated inside the branch-protection request; newer status B with the same head, base and state, a populated count and different checks",
      "action": "wait until A enters the gate, probe the workspace stripe with TryRLock, start B, then open the gate",
      "expected": "the probe fails; both finish; watch check and review state, task checks and the last published update all match B; no A update follows B",
      "check": "TestSlowRequiredReviewLookupDoesNotOverwriteNewerStatus",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "shared-stripe",
      "ac": ["AC-INTEGRATIONS-GITHUB-CONNECTION-AVAILABILITY-001.3"],
      "owner": "01-lock-safe-status-apply",
      "setup": "two workspace IDs with the same lock stripe",
      "action": "start a mutation for the second workspace with the context of the first",
      "expected": "the nested mutation returns, and unlocking it does not release the outer lock",
      "check": "TestWorkspaceMutationReentersSharedStripe",
      "surfaces": []
    },
    {
      "id": "released-lease",
      "ac": ["AC-INTEGRATIONS-GITHUB-CONNECTION-AVAILABILITY-001.3"],
      "owner": "01-lock-safe-status-apply",
      "setup": "retain the context of a released workspace mutation; another writer holds the lock",
      "action": "resolve the PAT with the retained context, then release the writer",
      "expected": "resolution waits for the writer and then completes",
      "check": "TestReleasedWorkspaceMutationDoesNotBypassPATReadLock",
      "surfaces": []
    }
  ]
}
```

## Verification

Write the tests first. On the current code the re-entry, lock-order and shared-stripe
cases must fail, by a bounded wait or by the stripe probe. The released-lease case
passes on the current code; confirm it fails against a marker without a released
flag. The slow-lookup case fails on its probe today, because only the lifecycle lock
is held. Also confirm that its final-state assertions fail when the lookup runs
before both locks, with the probe disabled.

Keep the concerns separate. The lock-order case uses a populated count, because a nil
count can block in PAT resolution before it reaches either write lock. Coordinate
with channels at the subscriber and the provider gate, not with sleeps. Assert that
every callback ran, bound every wait and report the blocked path. The re-entry
subscriber resolves credentials directly: calling `GetPRFeedbackForAutomation` can
recurse into the shared read that task 02 repairs.

From the repository root, run:

```bash
(cd apps/backend && go test -trimpath -race ./internal/github -run 'TestPRStatusApplyReleasesPATWorkspaceConnection|TestConcurrentPRWatchApplyDoesNotDeadlock|TestSlowRequiredReviewLookupDoesNotOverwriteNewerStatus|TestWorkspaceMutationReentersSharedStripe|TestReleasedWorkspaceMutationDoesNotBypassPATReadLock' -count=10)
(cd apps/backend && go test -trimpath ./internal/github -count=1)
(cd apps/backend && go vet -trimpath ./internal/github)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- `apps/backend/internal/github/auth_resolver.go`
- `apps/backend/internal/github/service.go`
- `apps/backend/internal/github/service_enterprise_hosts.go`
- `apps/backend/internal/github/service_pr_watch_result.go`
- `apps/backend/internal/github/service_pr_watch_locking_test.go` (new)

## Dependencies

None.

## Risks

- `configureTestWorkspaceAuth` drops the real callback. Construct the service with
  `NewService`, then replace only the connection reader and automation provider.
- Do not move the required-review lookup ahead of the locks to shorten the hold time.
  That reintroduces the overwrite described in the design.
- If lint requires a shorter `applyPRWatchStatusResult`, extract the lookup but keep
  its position.

## Parallelism

`sequential`

## Inputs

- Requirement and system design, all sections.
- `lockResourceMutation` re-entry and `service_pr_watch_result_feedback_test.go`.

## Results

```json
[
 {
  "id": "pat-status-reentry",
  "attempt": 1,
  "revision": "fe528ad74e",
  "digest": "75e7005541df79fa4c363e759f2e0999b4f30a30db1acfbf5d111a11633b4115",
  "observed": "Batched, REST, task-sync and subscriber cases returned; required review count stored and later PAT resolution completed. All four blocked before the fix.",
  "evidence": [
   "~/.cache/kdev-control/runs/gh6394/task01-race.log",
   "~/.cache/kdev-control/runs/gh6394/package.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/gh6394/task01-race.log": "19fc953f4a37cd387533aca2e17b5312d3b15af3e0652b949e5671a7b8b7d346",
   "~/.cache/kdev-control/runs/gh6394/package.log": "06c5bb512dd32e950506ea256239796549babb8c244185e3689e3109adfc88bf"
  },
  "verdict": "pass"
 },
 {
  "id": "concurrent-status-lock-order",
  "attempt": 1,
  "revision": "fe528ad74e",
  "digest": "75e7005541df79fa4c363e759f2e0999b4f30a30db1acfbf5d111a11633b4115",
  "observed": "Workspace stripe held at publication; status and discovery pairs both finished and the second consumer updated. Failed before the fix.",
  "evidence": [
   "~/.cache/kdev-control/runs/gh6394/task01-race.log",
   "~/.cache/kdev-control/runs/gh6394/package.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/gh6394/task01-race.log": "19fc953f4a37cd387533aca2e17b5312d3b15af3e0652b949e5671a7b8b7d346",
   "~/.cache/kdev-control/runs/gh6394/package.log": "06c5bb512dd32e950506ea256239796549babb8c244185e3689e3109adfc88bf"
  },
  "verdict": "pass"
 },
 {
  "id": "slow-lookup-order",
  "attempt": 1,
  "revision": "fe528ad74e",
  "digest": "75e7005541df79fa4c363e759f2e0999b4f30a30db1acfbf5d111a11633b4115",
  "observed": "Newer checks were final in watch, task row and last event. With the lookup moved ahead of the locks the state assertion failed.",
  "evidence": [
   "~/.cache/kdev-control/runs/gh6394/task01-race.log",
   "~/.cache/kdev-control/runs/gh6394/package.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/gh6394/task01-race.log": "19fc953f4a37cd387533aca2e17b5312d3b15af3e0652b949e5671a7b8b7d346",
   "~/.cache/kdev-control/runs/gh6394/package.log": "06c5bb512dd32e950506ea256239796549babb8c244185e3689e3109adfc88bf"
  },
  "verdict": "pass"
 },
 {
  "id": "shared-stripe",
  "attempt": 1,
  "revision": "fe528ad74e",
  "digest": "75e7005541df79fa4c363e759f2e0999b4f30a30db1acfbf5d111a11633b4115",
  "observed": "Nested mutation on the same stripe returned and the outer lock stayed held. Blocked before the fix.",
  "evidence": [
   "~/.cache/kdev-control/runs/gh6394/task01-race.log",
   "~/.cache/kdev-control/runs/gh6394/package.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/gh6394/task01-race.log": "19fc953f4a37cd387533aca2e17b5312d3b15af3e0652b949e5671a7b8b7d346",
   "~/.cache/kdev-control/runs/gh6394/package.log": "06c5bb512dd32e950506ea256239796549babb8c244185e3689e3109adfc88bf"
  },
  "verdict": "pass"
 },
 {
  "id": "released-lease",
  "attempt": 1,
  "revision": "fe528ad74e",
  "digest": "75e7005541df79fa4c363e759f2e0999b4f30a30db1acfbf5d111a11633b4115",
  "observed": "Resolution waited for the writer. Failed against a marker without the released flag.",
  "evidence": [
   "~/.cache/kdev-control/runs/gh6394/task01-race.log",
   "~/.cache/kdev-control/runs/gh6394/package.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/gh6394/task01-race.log": "19fc953f4a37cd387533aca2e17b5312d3b15af3e0652b949e5671a7b8b7d346",
   "~/.cache/kdev-control/runs/gh6394/package.log": "06c5bb512dd32e950506ea256239796549babb8c244185e3689e3109adfc88bf"
  },
  "verdict": "pass"
 },
 {
  "id": "pat-status-reentry",
  "attempt": 2,
  "revision": "a5fc0f3d19",
  "digest": "bec7c1e4fa85bf8d345c50102aa2d3e73ae4032f16d299b647e1b29fff302c83",
  "observed": "Batched, REST, task-sync and subscriber cases returned; required review count stored and later PAT resolution completed. All four blocked before the fix. Rechecked after PR review changes to tests and guidance.",
  "evidence": [
   "~/.cache/kdev-control/runs/gh6394/fix-task01.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/gh6394/fix-task01.log": "070f9dc25d3693d3d53f8d6d9d7f53d3d3b02d386783e4b5ce2392db381da129"
  },
  "verdict": "pass",
  "resolution": "PR review changed tests and guidance, which made attempt 1 stale. Reran the checks on the revised files."
 },
 {
  "id": "concurrent-status-lock-order",
  "attempt": 2,
  "revision": "a5fc0f3d19",
  "digest": "bec7c1e4fa85bf8d345c50102aa2d3e73ae4032f16d299b647e1b29fff302c83",
  "observed": "Workspace stripe held at publication; status and discovery pairs both finished and the second consumer updated. Failed before the fix. Rechecked after PR review changes to tests and guidance.",
  "evidence": [
   "~/.cache/kdev-control/runs/gh6394/fix-task01.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/gh6394/fix-task01.log": "070f9dc25d3693d3d53f8d6d9d7f53d3d3b02d386783e4b5ce2392db381da129"
  },
  "verdict": "pass",
  "resolution": "PR review changed tests and guidance, which made attempt 1 stale. Reran the checks on the revised files."
 },
 {
  "id": "slow-lookup-order",
  "attempt": 2,
  "revision": "a5fc0f3d19",
  "digest": "bec7c1e4fa85bf8d345c50102aa2d3e73ae4032f16d299b647e1b29fff302c83",
  "observed": "Newer checks were final in watch, task row and last event. With the lookup moved ahead of the locks the state assertion failed. Rechecked after PR review changes to tests and guidance.",
  "evidence": [
   "~/.cache/kdev-control/runs/gh6394/fix-task01.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/gh6394/fix-task01.log": "070f9dc25d3693d3d53f8d6d9d7f53d3d3b02d386783e4b5ce2392db381da129"
  },
  "verdict": "pass",
  "resolution": "PR review changed tests and guidance, which made attempt 1 stale. Reran the checks on the revised files."
 },
 {
  "id": "shared-stripe",
  "attempt": 2,
  "revision": "a5fc0f3d19",
  "digest": "bec7c1e4fa85bf8d345c50102aa2d3e73ae4032f16d299b647e1b29fff302c83",
  "observed": "Nested mutation on the same stripe returned and the outer lock stayed held. Blocked before the fix. Rechecked after PR review changes to tests and guidance.",
  "evidence": [
   "~/.cache/kdev-control/runs/gh6394/fix-task01.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/gh6394/fix-task01.log": "070f9dc25d3693d3d53f8d6d9d7f53d3d3b02d386783e4b5ce2392db381da129"
  },
  "verdict": "pass",
  "resolution": "PR review changed tests and guidance, which made attempt 1 stale. Reran the checks on the revised files."
 },
 {
  "id": "released-lease",
  "attempt": 2,
  "revision": "a5fc0f3d19",
  "digest": "bec7c1e4fa85bf8d345c50102aa2d3e73ae4032f16d299b647e1b29fff302c83",
  "observed": "Resolution waited for the writer. Failed against a marker without the released flag. Rechecked after PR review changes to tests and guidance.",
  "evidence": [
   "~/.cache/kdev-control/runs/gh6394/fix-task01.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/gh6394/fix-task01.log": "070f9dc25d3693d3d53f8d6d9d7f53d3d3b02d386783e4b5ce2392db381da129"
  },
  "verdict": "pass",
  "resolution": "PR review changed tests and guidance, which made attempt 1 stale. Reran the checks on the revised files."
 }
]
```
