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

- In `topLevelLaunchRepoSpec`, call `topLevelBranchIdentitySlug` only when
  `req.UseWorktree`, `req.CheckoutBranch`, or `req.BaseBranch` is set. Keep an
  explicit `req.BranchIdentitySlug` unchanged.
- Keep the comment to the invariant: the default branch never names a
  branch-untracked non-worktree slot.
- Add one regression through `prepareResumeRepositorySettings`.

## Owned files

- `apps/backend/internal/orchestrator/executor/executor_environment_reuse.go`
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

## Acceptance

1. The new regression fails for the expected reason before the change and
   passes after it.
2. Existing local, worktree, clone-URL, legacy empty-branch, and placement
   inventory tests still pass unchanged.

## Verification

From `apps/backend`:

```bash
go test -trimpath -tags fts5 -run 'Resume|Reuse|Inventory' ./internal/orchestrator/executor/ -count=1
go test -trimpath -race -tags fts5 -run '^TestPrepareResumeRepositorySettings_LocalExecutorResume' ./internal/orchestrator/executor/ -count=1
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

## Results

- RED: `TestPrepareResumeRepositorySettings_LocalExecutorResumeIgnoresDefaultBranchIdentity`
  failed with `canonical workspace repository inventory has no matching entry
  for repository "repo-1" branch "main"`.
- GREEN: the regression passes, and `req.CheckoutBranch` and `req.BaseBranch`
  stay empty.
- `go test -trimpath -tags fts5 -run 'Resume|Reuse|Inventory' ./internal/orchestrator/executor/ -count=1`
  passed.
- `go test -trimpath -race -tags fts5 -run '^TestPrepareResumeRepositorySettings_LocalExecutorResume' ./internal/orchestrator/executor/ -count=1`
  passed.
- `go test -trimpath -tags fts5 ./internal/orchestrator/executor/ -count=1` passed.
- `go build -trimpath -tags fts5 ./...` passed.
- `bash scripts/lint-go-changed` reported 0 issues.
- `python3 scripts/list-docs.py validate` and
  `python3 scripts/lint-spec-files.py --all` passed.
