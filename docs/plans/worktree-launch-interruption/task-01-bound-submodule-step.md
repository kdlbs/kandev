---
id: "01-bound-submodule-step"
title: "Bound the submodule step"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-TASKS-TASK-LAUNCH-FAILURE-RECOVERY-004
acceptance_criteria:
  - AC-TASKS-TASK-LAUNCH-FAILURE-RECOVERY-004.13
system_design:
  - ../../specs/tasks/system-design/worktree-launch-recovery.md
---

# Task 01: Bound the submodule step

## Summary

Give the optional submodule step its own deadline. Let the live launch context
continue to register a usable checkout after the step times out.

## In scope

- Apply the 90-second limit to discovery, Git admission, and recursive update.
- Use the existing managed Git runner for process cleanup.
- Log the timeout through the existing non-fatal warning. Keep checkout options,
  Git hardening, credentials, and git-crypt behavior.

## Out of scope

Caller deadline changes, asynchronous preparation, checkout adoption, and
custom process managers.

## Acceptance

1. A slow Git shim and its child terminate within the injected step budget plus
   the managed runner's cleanup allowance. A second manager operation on the
   repository proceeds once the first creation leaves the lock.
2. A normal creation uses the parent context to commit exactly one registration
   after the optional timeout. Use the same checkout on a later manager retry.
3. Sparse checkout, Git hardening, and a live coalesced follower retain their
   existing behavior.

## Verification

Make `TestCreate_SubmoduleDeadlineReleasesRepository` fail on current code.
Start `Manager.Create` with a caller-independent context and gate the shim
on child launch. Check the original registered ID on a retry. The fixture
should use a short test-only timeout, an outer watchdog, and no remote.
Use full and sparse variants of the fixture. Verify that sparse discovery
and recursive update use the same budget.

Use a Unix process assertion for the Linux reproducer. Reuse the managed
Windows Job Object test in the Windows backend suite. The diagnostic run only
verified the Linux process group.

```bash
(cd apps/backend && go test -trimpath -race -tags fts5 ./internal/worktree -run '^(TestCreate_SubmoduleDeadlineReleasesRepository|TestInitSubmodules_|TestNewSubmoduleUpdateCmd_|TestCreateWorktree_GitCrypt|TestUnlockGitCryptAndCheckout_)' -count=1)
(cd apps/backend && go test -trimpath -race -tags fts5 ./internal/common/subproc -run '^Test(GitHelperCancellationReleasesSlot|GitDescendantPipeCleanup)' -count=1)
(cd apps/backend && go test -trimpath -race -tags fts5 ./internal/agent/runtime/lifecycle -run '^Test(ShortDeadlineLeaderDoesNotAbortLiveCoalescedWaiter|CoalescedExecutionStopsWithManager)$' -count=1)
```

The Windows native CI job runs the Job Object test as a PR closure gate.
On Windows, run from `apps/backend`:

```powershell
go test -trimpath -race -tags fts5 ./internal/common/subproc -run '^TestWindowsManagedGitJobCleanup$' -count=1
```

## Files likely touched

- `apps/backend/internal/worktree/submodule.go`
- `apps/backend/internal/worktree/manager.go`
- `apps/backend/internal/worktree/submodule_deadline_test.go`

## Dependencies and risks

No dependencies. The repository lock still covers checkout preparation.
The submodule budget limits its share of that lock hold. Process cleanup can
add a short delay, and other Git steps have separate policies.

## Results

The full and sparse Linux fixtures failed on the held lock before the fix.
The listed Linux worktree, managed Git, and lifecycle checks passed with
`-race`. The Windows Git runner test binary cross-compiled. Running the
Windows Job Object test requires Windows.
