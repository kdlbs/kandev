---
id: "01-diverged-pr-base"
title: "Use the refreshed remote base for diverged PR bases"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-WORKSPACES-WORKTREE-BASE-REFRESH-001
acceptance_criteria:
  - AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.35
system_design:
  - ../../specs/workspaces/system-design/worktree-base-refresh.md
---

# Task 01: Use the refreshed remote base for diverged PR bases

## Summary

When a pull-request base refresh succeeds and the local base has diverged,
select `origin/<base>` with a warning instead of failing the launch.

## In scope

- Return a typed divergence error from base-ref selection.
- Prefer the refreshed remote ref on divergence for PR tasks on the provider
  refresh, missing-base fallback, and `git pull --ff-only` paths.
- Accept divergence after a pull only when Git refused the fast-forward. Keep
  deadline, cancellation, and exhausted-lock failures fatal.
- Carry the divergence warning through the missing-base fallback.

## Exclusions

- Do not change local-first selection for non-PR tasks.
- Do not reset, delete, or force-update the local base branch.

## Implementation acceptance

- A PR task with a force-pushed parent base launches on the refreshed remote
  base, whether or not the base is checked out in the main repository.
- A timed-out or lock-exhausted pull with diverged refs still fails.
- The fallback warning names the missing base and both diverged refs.

## Likely files

- `apps/backend/internal/worktree/manager_git.go`
- `apps/backend/internal/worktree/manager_lifecycle.go`
- `apps/backend/internal/worktree/manager_stacked_pr_base_fallback_test.go`
- `apps/backend/internal/worktree/manager_refresh_lock_test.go`
