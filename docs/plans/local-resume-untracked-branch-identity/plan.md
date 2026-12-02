---
created: 2026-12-02
status: done
requirements:
  - REQ-TASKS-ADDITIONAL-SESSION-WORKSPACE-REUSE-001
  - REQ-TASKS-ADDITIONAL-SESSION-WORKSPACE-REUSE-002
system_design:
  - ../../specs/tasks/system-design/additional-session-workspace-reuse.md
legacy_specs: []
---

# Local resume branch-untracked identity

## Outcome

A LOCAL or local_pc resume of a task whose checkout branch differs from the
repository default branch reuses its canonical environment. It does not fail
with `workspace reuse is unsafe`. This repairs issue #5648.

## Root cause

`applyResumeRepoConfig` stamps `RepositoryID` and `DefaultBranch` for a local
executor, but deliberately leaves `BaseBranch` and `CheckoutBranch` empty so
`LocalPreparer` keeps the branch on disk.
`matchingCanonicalEnvironmentRepoRows` treats a non-worktree spec with an empty
branch identity as branch-untracked and matches on repository alone.
`topLevelLaunchRepoSpec` never yields that empty identity, because
`topLevelBranchIdentitySlug` falls back from checkout to base to
**default** branch. The spec therefore requires slot `main`, the only canonical
row is `docs-agents-md`, the match count is 0, and
`validateReuseEnvironmentInventory` refuses the resume.

The existing regression
`TestPrepareResumeRepositorySettings_LocalExecutorResumeWithUntrackedBranchMatches`
misses this because its repository fixture has no `DefaultBranch` and its row
is `main`.

This violates AC-TASKS-ADDITIONAL-SESSION-WORKSPACE-REUSE-001.1 (a ready,
validated canonical environment is refused) and
AC-TASKS-ADDITIONAL-SESSION-WORKSPACE-REUSE-002.1. The system design's
"Launch admission" section now states that the default branch never supplies a
slot identity for a branch-untracked non-worktree launch.

## Approach

In `topLevelLaunchRepoSpec`, derive a branch identity only when the request
has `UseWorktree`, `CheckoutBranch`, or `BaseBranch` set. An explicit
`BranchIdentitySlug` is kept unchanged. Worktree resumes still derive identity
because they set `UseWorktree`. Clone-URL resumes still derive it because
`applyResumeRepoConfig` sets `BaseBranch` (and `BranchIdentitySlug`) for them.

Only `validateReuseEnvironmentInventory` reaches this helper without
`UseWorktree`. The other callers (`adoptCheckoutBranchCanonicalSlots`,
`reuseExistingRepositoryWorktrees`) return early on non-worktree requests, so
their behavior is unchanged.

## Work orders

- [x] [Task 01: Keep local resume branch-untracked](task-01-keep-local-resume-branch-untracked.md)

## Verification

Run the focused executor resume, reuse, and inventory suites from
`apps/backend`. The new regression must fail with the original
`branch "main"` mismatch before the correction, and pass afterward.

## Risks and exclusions

- The untracked match still requires exactly one eligible row per repository
  and placement. A local environment with two eligible rows for the same
  repository remains refused, which is unchanged behavior.
- No change to `applyResumeRepoConfig`, `LocalPreparer`, persisted slugs,
  worktree or clone-URL identity, public APIs, or UI.
- No public docs change: this restores documented reuse behavior.

## Results

The implementation derives a top-level branch identity only for worktree,
checkout-branch, or base-branch launches. A local resume with no tracked branch
keeps its branch-untracked slot and matches its canonical row by repository and
placement. The regression reproduced the original `branch "main"` refusal
before the change and passes after it. Focused resume/reuse/inventory suites,
the full executor package, the backend build, and the specification checks
pass.
