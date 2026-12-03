---
id: "01-keep-local-resume-branch-untracked"
title: "Keep local resume branch-untracked"
status: done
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

# Task 01: Keep local resume branch-untracked

## Outcome

A required-reuse LOCAL resume with no checkout or base branch matches its
canonical inventory row by repository, whatever the repository default branch
is.

## Scope

- Share a tracked-identity predicate that is true only when `req.UseWorktree`,
  `req.CheckoutBranch`, or `req.BaseBranch` is set. Keep an explicit
  `req.BranchIdentitySlug` unchanged.
- In `topLevelLaunchRepoSpec`, derive `topLevelBranchIdentitySlug` only when
  that predicate is true.
- Apply the same predicate in `environmentReposForLaunch`, so a branch-untracked
  resume persists an empty slot and the canonical store reuses its sole row
  instead of inserting a default-branch duplicate.
- Keep the comment to the invariant: the default branch never names a
  branch-untracked non-worktree slot.
- Add one admission regression and one saved-resume regression.

## Owned files

- `apps/backend/internal/orchestrator/executor/executor_environment_reuse.go`
- `apps/backend/internal/orchestrator/executor/executor_execute.go`
- `apps/backend/internal/orchestrator/executor/executor_environment_reuse_inventory_test.go`
- This work order and its sibling plan.

## Regression test (RED first)

`TestPrepareResumeRepositorySettings_LocalExecutorResumeIgnoresDefaultBranchIdentity`
in `executor_environment_reuse_inventory_test.go`, modelled on
`TestPrepareResumeRepositorySettings_LocalExecutorResumeWithUntrackedBranchMatches`:

- Repository `repo-1` with `DefaultBranch: "main"` and a local path.
- Task repository attachment with base `main` and checkout `docs/agents-md`.
- One active canonical row on `env-1` (executor `local`) with
  `BranchSlug: "docs-agents-md"`.
- Request: `ExecutorType: "local"`, `WorkspaceReuseRequired: true`.

Before the fix it fails with `... repository "repo-1" branch "main"`. After the
fix `prepareResumeRepositorySettings` returns nil, and `req.CheckoutBranch` and
`req.BaseBranch` remain empty (the on-disk branch is not changed).

`TestLocalExecutorResumePersistsBranchUntrackedIdentity` extends the same
fixture through the SQL store: `environmentReposForLaunch` must return a row
with an empty branch slug, persisting it must retain the original
`docs-agents-md` row, and a second admission must succeed. Before the fix the
saved inventory carries `main` and the canonical row is duplicated.

## Acceptance

1. Both regressions fail for the expected reason before the change and pass
   after it.
2. A saved branch-untracked resume keeps one canonical row, and a second
   admission succeeds.
3. Existing local, worktree, clone-URL, legacy empty-branch, and placement
   inventory tests still pass unchanged.

## Verification

From `apps/backend`:

```bash
go test -trimpath -tags fts5 -run 'Resume|Reuse|Inventory' ./internal/orchestrator/executor/ -count=1
go test -trimpath -race -tags fts5 -run 'LocalExecutorResume' ./internal/orchestrator/executor/ -count=1
go test -trimpath -tags fts5 ./internal/orchestrator/executor/ -count=1
```

From the repository root:

```bash
bash scripts/lint-go-changed apps/backend/internal/orchestrator/executor/executor_environment_reuse.go apps/backend/internal/orchestrator/executor/executor_environment_reuse_inventory_test.go
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
```

## Dependencies and exclusions

No dependency. No change to `applyResumeRepoConfig`, `LocalPreparer`,
persistence, worktree or clone-URL identity, APIs, or UI.

## Risks

The untracked match must still require exactly one eligible row. Do not widen
it for worktree launches or for requests that carry a base or checkout branch.
Persistence must stay branch-untracked too: a non-empty incoming slug inserts a
duplicate row and makes the next resume ambiguous.

## Results

- RED: `TestPrepareResumeRepositorySettings_LocalExecutorResumeIgnoresDefaultBranchIdentity`
  failed with `canonical workspace repository inventory has no matching entry
  for repository "repo-1" branch "main"`.
- RED: `TestLocalExecutorResumePersistsBranchUntrackedIdentity` failed with a
  saved inventory row that carried `main` instead of an untracked slot.
- GREEN: both regressions pass, `req.CheckoutBranch` and `req.BaseBranch` stay
  empty, the persisted canonical row keeps `docs-agents-md`, and a second
  admission succeeds.
- `go test -trimpath -tags fts5 -run 'Resume|Reuse|Inventory' ./internal/orchestrator/executor/ -count=1`
  passed.
- `go test -trimpath -race -tags fts5 -run 'LocalExecutorResume' ./internal/orchestrator/executor/ -count=1`
  passed.
- `go test -trimpath -tags fts5 ./internal/orchestrator/executor/ -count=1` passed.
- `go build -trimpath -tags fts5 ./...` passed.
- `bash scripts/lint-go-changed` reported 0 issues.
- `python3 scripts/list-docs.py validate` and
  `python3 scripts/lint-spec-files.py --all` passed.
