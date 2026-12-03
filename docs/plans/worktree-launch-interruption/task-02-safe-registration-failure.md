---
id: "02-safe-registration-failure"
title: "Make registration cancellation safe"
status: done
wave: 2
depends_on:
  - "01-bound-submodule-step"
plan: "plan.md"
requirements:
  - REQ-TASKS-TASK-LAUNCH-FAILURE-RECOVERY-004
acceptance_criteria:
  - AC-TASKS-TASK-LAUNCH-FAILURE-RECOVERY-004.14
system_design:
  - ../../specs/tasks/system-design/worktree-launch-recovery.md
---

# Task 02: Make registration cancellation safe

## Summary

Handle a failed store write between checkout and registration. Base
compensation on the stored outcome and the exact checkout this attempt created.

## In scope

- Separate the bounded registration readback and compensation context from
  request cancellation. Use a 10-second budget for both operations.
- Serialize readback and any removal with the existing repository and
  target-path locks. Keep the existing lock order. Refuse ambiguous readback,
  path replacement, changed branch or HEAD, and dirty checkouts.
- Keep valid committed rows and pre-existing checkouts. Preserve uncertain
  outcomes for the retry path in work order 03.

## Out of scope

Cleanup of historical stranded checkouts or branch deletion. The separate
initial environment finalization path belongs to work order 03.

## Acceptance

1. Cancel the store write after Git creates a checkout. When readback confirms
   no commit and the checkout remains untouched, remove only that worktree.
   Retry through a fresh manager and register once at the assigned path.
2. If the write committed, preserve its files and reuse its registration.
   If a successor owns the slot or readback is uncertain, preserve the
   checkout. Preserve any dirty, retained, or replaced path.
3. Timeout or failure during readback and cleanup returns the original failure
   with the cleanup result. Releasing this attempt must leave other cache
   entries and worktree refs intact.

## Verification

Start with `TestCreate_RegistrationCancellationCanRetry`. Current code leaves
the valid linked worktree in the assigned slot. Inject the failure after Git
returns. Check Git registrations and filesystem contents on both outcomes.
Use `TestCreate_RegistrationReadbackPreservesUncertainCheckout` for ambiguous
write, committed write, replaced path, and modified checkout cases. Keep the
existing retained-checkout and multi-repository rollback cases.

```bash
(cd apps/backend && go test -trimpath -race -tags fts5 ./internal/worktree -run '^(TestCreate_Registration|TestCreate_RetainedCheckout)' -count=1)
(cd apps/backend && go test -trimpath -race -tags fts5 ./internal/agent/runtime/lifecycle -run '^TestWorktreePreparer_MultiRepo_Rollback' -count=1)
```

The lock-order regression also runs as part of the full Worktree package.

```bash
(umask 022 && cd apps/backend && go test -trimpath -race -tags fts5 ./internal/worktree -count=1)
```

## Files likely touched

- `apps/backend/internal/worktree/manager_lifecycle.go`
- `apps/backend/internal/worktree/manager_state.go`
- `apps/backend/internal/worktree/manager_cleanup.go`
- `apps/backend/internal/worktree/store.go`
- `apps/backend/internal/worktree/manager_registration_failure.go`
- `apps/backend/internal/worktree/manager_registration_failure_test.go`
- `apps/backend/internal/worktree/manager_cleanup_capture_test.go`

## Dependencies and risks

Follow work order 01. Git, filesystem, and database outcomes can differ.
A write error alone gives no authority to remove files. Use a removal path that refuses to discard changes. If Git refuses safe
removal, retain the checkout and report the reason.

## Results

The cancellation and preservation tests failed before the fix. The listed
worktree, retained checkout, and lifecycle rollback tests passed with `-race`.

CI exposed a cleanup-capture fixture that still waited on the path lock first.
The fixture now waits for the repository lock before taking the path lock.
The full Worktree package passed with the race detector.
