---
id: "01-keep-local-resume-branch-untracked"
title: "Keep local resume branch-untracked"
status: complete
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-TASKS-ADDITIONAL-SESSION-WORKSPACE-REUSE-001
  - REQ-TASKS-ADDITIONAL-SESSION-WORKSPACE-REUSE-002
acceptance_criteria:
  - AC-TASKS-ADDITIONAL-SESSION-WORKSPACE-REUSE-001.1
  - AC-TASKS-ADDITIONAL-SESSION-WORKSPACE-REUSE-002.1
system_design:
  - ../../specs/tasks/system-design/additional-session-workspace-reuse.md
---

# Task 01 — Keep local resume branch-untracked

## Summary

Restore required reuse of a Local or Local PC checkout when the saved branch
differs from the repository default. Save the original canonical repository
slot so the next resume can use it.

## Scope

- Put the default-branch condition in `topLevelBranchIdentitySlug` in
  `executor_environment_reuse.go`. Use `models.IsLocalWorkspaceExecutorType`
  for `local` and `local_pc`. For required reuse with `UseWorktree` false,
  derive the Local branch only from the checkout or base branch fields.
- Use the existing calls in `topLevelLaunchRepoSpec` and
  `environmentReposForLaunch`. On merged main `551a220106ce`, remove the
  `topLevelBranchIdentityTracked` helper and both call-site predicates so the
  scoped fallback reaches admission and persistence. Honor the explicit
  identity fields, including `BranchIdentitySlug` and the persistence
  fallback to `BranchSlug`.
- Use the current repository and placement matcher and the existing
  non-replacement transition. Apply checkout, base, then the default when
  deriving a key for Worktree, clone-URL, or fresh materialization requests.
- In the SQLite transition, exclude detached history from the untracked
  sole-slot index and key it by repository and `WorkspaceRelativePath`, so an
  untracked save updates the slot that admission accepted instead of
  inserting a duplicate active row.

## Regression sequence

1. Extend
   `TestPrepareResumeRepositorySettings_LocalExecutorResumeWithUntrackedBranchMatches`
   for Local and Local PC. Set `DefaultBranch` to `master` and the task base
   and canonical row to `release-v2.56`. On unmerged main `1b266bc58854` the
   test fails with a missing `master` slot. The fix admits the ready
   environment with `BaseBranch` and `CheckoutBranch` empty.
2. Extend the merged PR's
   `TestLocalExecutorResumePersistsBranchUntrackedIdentity` through
   `prepareResumeRepositorySettings` and `persistTaskEnvironment`. Seed one
   active `release-v2.56` row, one failed historical row, and one detached
   same-repository sibling checkout. Verify the original active row ID, stored
   key, placement, and path after saving. Verify the failed and detached rows
   keep their original identities and stay ineligible. Run a second admission
   from a fresh executor using the saved SQLite inventory. Without the
   persistence fix the detached sibling makes the untracked save insert a
   fourth row.
3. Add
   `TestPrepareResumeRepositorySettings_CloneURLDefaultBranchInventoryMatches`
   to `executor_resume_checkout_identity_test.go`. Use a retained clone-URL
   session with a repository ID and only `DefaultBranch: "master"`. Verify
   that a matching row is admitted and projects `master` for persistence.
   Verify that an unrelated branch row produces `ErrWorkspaceReuseUnsafe`. The
   broad predicate at merged main `551a220106ce` fails these checks.
4. Add
   `TestPersistTaskEnvironmentTransitionUntrackedResumeSelectsMatchingPlacement`
   to the SQLite package. Seed two active placements for one repository and
   verify an untracked save reuses the row with the incoming placement instead
   of inserting a duplicate or overwriting the sibling.
5. Add
   `TestPersistTaskEnvironmentTransitionUntrackedResumeInsertsUnmatchedPlacement`
   for a transition with two untracked entries where only the first placement
   has a candidate. Verify the first row keeps its placement and the unmatched
   entry inserts its own row instead of reusing the consumed row.

## Acceptance

1. Local and Local PC resume the recorded checkout through exactly one
   eligible row for the requested repository and placement.
2. Saving and reloading the Local environment preserves the canonical row,
   checkout, failed history, and detached sibling. A second resume succeeds.
3. Worktree and clone-URL suites pass. A default-only clone-URL resume
   retains its branch identity and refuses a mismatched row.
4. An untracked SQLite save selects the eligible repository-and-placement
   slot and never inserts a duplicate active row.

## Verification

Run from the repository root.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run 'Resume|Reuse|Inventory|EnvironmentReposForLaunch|BranchIdentity|WorkspacePlacement' ./internal/orchestrator/executor/)
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run 'TestLocalPreparer_ReuseRequired|TestPersistTaskEnvironmentTransitionUntrackedBranchResumeUpdatesSoleRowInPlace|TestPersistTaskEnvironmentTransitionUntrackedResumeSelectsMatchingPlacement' ./internal/agent/runtime/lifecycle/ ./internal/task/repository/sqlite/)
bash scripts/lint-go-changed \
  apps/backend/internal/orchestrator/executor/executor_environment_reuse.go \
  apps/backend/internal/orchestrator/executor/executor_execute.go \
  apps/backend/internal/orchestrator/executor/executor_environment_reuse_inventory_test.go \
  apps/backend/internal/orchestrator/executor/executor_resume_checkout_identity_test.go \
  apps/backend/internal/task/repository/sqlite/task_environment.go \
  apps/backend/internal/task/repository/sqlite/task_environment_untracked_placement_test.go
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files and dependencies

- `apps/backend/internal/orchestrator/executor/executor_environment_reuse.go`
- `apps/backend/internal/orchestrator/executor/executor_execute.go`
- `apps/backend/internal/orchestrator/executor/executor_environment_reuse_inventory_test.go`
- `apps/backend/internal/orchestrator/executor/executor_resume_checkout_identity_test.go`
- `apps/backend/internal/task/repository/sqlite/task_environment.go`
- `apps/backend/internal/task/repository/sqlite/task_environment_untracked_placement_test.go`

This is the only work order. The plan names the existing PR and the owning
system design. [Fix plan](plan.md)

## Risk

An untracked slot can match more than one eligible row. Retain the exact-one
guard. Keep both top-level callers on the shared fallback so that a successful
admission does not create an ambiguous inventory for the next resume.

## Results

- Reconciled the task workspace onto merged main `551a220106ce`. Removed
  `topLevelBranchIdentityTracked` and both caller gates. The scoped
  `topLevelBranchIdentitySlug` fallback now reaches admission and persistence,
  so a default-only clone-URL resume keeps its branch key while required Local
  and Local PC reuse stays branch-untracked.
- The SQLite transition excludes detached history from the untracked sole-slot
  index, keys that index by repository and `WorkspaceRelativePath`, and selects
  an untracked incoming slot before branch-key matching. The row admitted by
  the inventory guard is updated in place instead of inserting a duplicate.
- The Local admission regression covers both Local and Local PC with a
  `master` default and a `release-v2.56` canonical row.
- `TestLocalExecutorResumePersistsBranchUntrackedIdentity` saves through
  `persistTaskEnvironment` with one active row, one failed historical row, and
  one detached same-repository sibling. It verifies all three original rows
  keep their identities, then admits a second resume from reloaded SQLite
  inventory.
- `TestPrepareResumeRepositorySettings_CloneURLDefaultBranchInventoryMatches`
  keeps the default-only clone-URL compatibility path admitted with a matching
  row and refused with an unrelated row. The fixture was run against merged main
  `551a220106ce` and failed both subcases there, confirming it covers the
  follow-up diff.
- `TestPersistTaskEnvironmentTransitionUntrackedResumeSelectsMatchingPlacement`
  proves two eligible placements for one repository stay separate under
  repeated untracked saves.
- `TestPersistTaskEnvironmentTransitionUntrackedResumeInsertsUnmatchedPlacement`
  proves a row claimed by one untracked entry is not reused for a later entry
  without a placement candidate; the later entry inserts its own row.
- The reconciler now rejects a branch-key match that names a row already
  claimed in the same transition, fixing the CodeRabbit review finding titled
  "Untracked resume can move an existing repository placement".
- Fixup verification: the targeted SQLite and executor regressions passed,
  the full SQLite package passed in 514.5s, the full executor package passed in
  20.2s, the lifecycle reuse test passed, Go lint reported 0 issues, and the
  documentation validators plus `git diff --check` passed.
- Verification from the repository root:
  - `(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run 'Resume|Reuse|Inventory|EnvironmentReposForLaunch|BranchIdentity|WorkspacePlacement' ./internal/orchestrator/executor/)` — passed.
  - `(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run 'TestLocalPreparer_ReuseRequired|TestPersistTaskEnvironmentTransitionUntrackedBranchResumeUpdatesSoleRowInPlace|TestPersistTaskEnvironmentTransitionUntrackedResumeSelectsMatchingPlacement' ./internal/agent/runtime/lifecycle/ ./internal/task/repository/sqlite/)` — passed.
  - `(cd apps/backend && go test -trimpath -tags fts5 -count=1 -timeout 20m ./internal/orchestrator/executor/)` — passed.
  - `(cd apps/backend && go test -trimpath -tags fts5 -count=1 -timeout 20m ./internal/task/repository/sqlite/)` — passed. The first run in a parallel batch hit Go's default 10-minute timeout; the isolated run passed in 658.7s.
  - `(cd apps/backend && go test -trimpath -tags fts5 -count=1 ./internal/agent/runtime/lifecycle/)` — passed.
  - `(cd apps/backend && go build -trimpath ./...)` — passed.
  - `bash scripts/lint-go-changed` over the six changed Go files — 0 issues.
  - `python3 scripts/list-docs.py validate` — 476 decisions and 2181 specifications validated.
  - `python3 scripts/lint-spec-files.py --all` — all specification files passed.
  - `git diff --check` — clean.
