---
created: 2026-12-03
status: done
requirements:
  - REQ-TASKS-TASK-LAUNCH-FAILURE-RECOVERY-004
system_design:
  - ../../specs/tasks/system-design/worktree-launch-recovery.md
legacy_specs: []
---

# Implementation Plan: Prevent stranded Worktree checkouts

## Overview

Keep host Worktree launches retryable when optional submodule initialization
stalls or checkout registration is interrupted. Use ordinary launch and recovery
entry points. Preserve the existing expected-branch check.

[Requirements](../../specs/tasks/requirements/task-launch-failure-recovery.md)
and [system design](../../specs/tasks/system-design/worktree-launch-recovery.md)
cover AC-004.11 through AC-004.15 as applicable. The
[preparation-root decision](../../decisions/2026-12-03-record-worktree-preparation-root.md)
records the proposed restart behavior.

## Diagnosis

The reported base fetch fell back to local `main`. Git created the checkout
and git-crypt completed. The launch waited inside recursive submodule
initialization while holding the repository lock. The later submodule reflog
establishes a successful checkout at that time. The original stall and the
attempt that wrote that reflog entry remain unknown.

`awaitCoalescedResult` can return when its caller stops waiting.
`coalescedExecutionContext` gives the shared operation a separate lifetime.
`initSubmodules` uses that context without a step deadline. The managed runner
can terminate descendants when its context expires. It receives no expiry here.

`Create` holds the repository lock while `createInTaskDir` calls
`gitAddWorktreeLocked` and then `persistAndCacheWorktree`. A canceled
`CreateWorktree` call currently gives the canceled context to
`removeWorktreeDir`. This can block both Git removal and filesystem fallback.
If initial registration is deferred to `persistTaskEnvironment`, process exit
before that transaction can also leave an unregistered checkout. The retained
checkout guard needs an explicit branch or saved record. A valid Git branch at
that path cannot supply either.

## Diagnostic evidence

The temporary Linux Go fixture used `Manager.Create`, a real local repository,
and a Git shim that intercepted only the recursive submodule step. The commit
contained a gitlink and used a synthetic URL. The shim started a slow child and
recorded both PIDs. A second creation on the same repository remained blocked.
The first checkout already existed. When the fixture supplied a two-second
deadline, both processes stopped and the second creation returned. The fixture
provided the deadline missing from production. It used no remote transport.

A separate run canceled the context at the store's first `CreateWorktree`
call. The fixture used a mock store with an injected cancellation. The checkout
had a named branch and an empty status, including ignored files. The store held
zero rows. A new manager retried and returned
`branch identity is unavailable for an unregistered checkout`. This isolated
the registration window from submodule initialization. It did not simulate a
process crash or an actual database commit failure.

The temporary fixture was removed at the design checkpoint. The permanent
regressions exercise the same failure boundaries.

## Work orders

1. [Bound the submodule step](task-01-bound-submodule-step.md).
2. [Make registration cancellation safe](task-02-safe-registration-failure.md).
3. [Preserve interrupted preparation roots](task-03-preserve-interrupted-root.md).

## Scope and compatibility

Use a 90-second internal budget per repository. Keep base refresh policy,
git-crypt, sparse checkout, setup order, remote executor contracts, and the
retained checkout guard. Preserve caller-independent coalescing. The total
launch may include multiple repository budgets and other preparation steps.

The restart design applies to new, task-local host Worktree materializations.
Existing worktree registrations remain authoritative where valid. Existing
unregistered checkouts require a separate preservation decision. The supported
[guarded repair](../../public/operations.md#recover-a-preserved-worktree-inventory-mismatch)
requires reciprocal server-owned evidence. With zero inventory and no session
worktrees, the executor requires a matching current or prior runtime record
with the worktree ID, path, and branch. The handoff does not establish that
record. A healthy linked checkout alone is insufficient to recommend repair.
Keep the checkout, refs, and contents while that authority is investigated.

## Verification results

- The Linux fixture reproduced the held lock and the stranded retry. Both
  diagnostic tests passed because they asserted current behavior.
- Managed Git descendant cleanup and caller-independent coalescing tests passed.
- The existing zero-row repair test accepted matching prior runtime identity.
  Its companion test refused a prior runtime from a different environment.
- The targeted Linux regression suite passed with the race detector. The
  restart test used ordinary launch admission, a reopened SQLite database,
  a fresh worktree manager, and two competing retry bindings.
- PostgreSQL 18 replacement checks, SQLite and PostgreSQL store conformance,
  SQL guard, changed-file Go lint, and documentation checks passed. The Windows Git runner tests
  cross-compiled.

## Pull request closure gate

The Windows native CI job must pass the managed Git Job Object test.
The Linux host cross-compiled its test binary.
