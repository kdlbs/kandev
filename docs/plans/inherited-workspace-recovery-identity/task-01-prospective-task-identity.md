---
id: "01-prospective-task-identity"
title: "Preserve prospective task identity during inherited-workspace recovery admission"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-TASKS-WORKFLOW-PROFILE-SESSIONS-001
  - REQ-TASKS-WORKTREE-METADATA-RECOVERY-001
acceptance_criteria:
  - AC-TASKS-WORKFLOW-PROFILE-SESSIONS-001.2
  - AC-TASKS-WORKFLOW-PROFILE-SESSIONS-001.11
  - AC-TASKS-WORKTREE-METADATA-RECOVERY-001.2
system_design:
  - ../../specs/tasks/system-design/workflow-profile-session-lifecycle.md
  - ../../specs/tasks/system-design/worktree-metadata-recovery.md
---

# Task 01: Preserve prospective task identity during inherited-workspace recovery admission

## Summary

Keep the requesting task identity in a recovery selection snapshot when the
replacement session has no row yet and borrows another task's environment. The
profile switch can then prepare the fresh session in the inherited parent
workspace instead of failing the admission comparison.

## In scope

- Read the expected task ID for an absent prospectively created session.
- Keep using the selected environment row for owner, generation, status, and
  active inventory, and keep persisted sessions bound to their stored task.
- Add the store-level identity regression and the manager-level admission
  regression that reproduces the reported error.

## Out of scope

- Environment inheritance or workflow routing changes.
- Recovery policy or ownership changes.
- Schema or migration changes.

## Acceptance

1. A prospective child-task session borrowing a parent-owned environment is
   admitted against an unchanged materialized or unmaterialized inventory.
2. A prospective session still stops when the environment inventory, owner
   generation, or binding changes.
3. Persisted sessions still use their stored task and environment identities.

## Verification

Run from the repository root:

```bash
cd apps/backend && go test ./internal/worktree -run 'TestSQLiteStore_ReadRecoverySelectionSnapshotKeepsProspectiveTaskIdentity|TestManagerAdmitRecoveryAcceptsProspectiveChildInParentEnvironment' -count=1 -v
cd apps/backend && go test ./internal/worktree -run 'TestSQLiteStore_ReadRecoverySelectionSnapshot' -count=1
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- `apps/backend/internal/worktree/store.go`
- `apps/backend/internal/worktree/recovery_selection_inherited_test.go` (new)
- `docs/specs/tasks/system-design/worktree-metadata-recovery.md`
- This plan and work order.

## Dependencies

None.

## Risks

The expected task ID is used only when the session row is absent, matching the
existing prospective-session contract. The environment owner remains independently
read from the environment row, so an ownership change still invalidates the
snapshot.

## Parallelism

`sequential`

## Results

The regression tests failed before the fix with the reported admission error and
pass after it. The focused snapshot-reader suite, specification lint, and diff
check pass.
