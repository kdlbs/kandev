---
created: 2027-01-02
status: implemented
requirements:
  - REQ-WORKSPACES-WORKTREE-BASE-REFRESH-001
  - REQ-WORKSPACES-WORKTREE-BASE-REFRESH-002
system_design:
  - ../../specs/workspaces/system-design/worktree-base-refresh.md
  - ../../specs/workspaces/system-design/worktree-base-refresh-recovery.md
  - ../../specs/workspaces/system-design/worktree-first-start-refresh.md
legacy_specs: []
---

# Implementation Plan: Bare source repository refresh

## Overview

Start tasks normally when Git marks the source repository as bare. Skip the
unnecessary pull and select the base from the refs that were just fetched.
One work order is sufficient because the decision has one owner.

## Evidence and root cause

On 2027-01-02 at 11:16:33 UTC, a pull-request task failed during preparation.
Its shared managed clone had `core.bare = true` while its files and checked-out
`main` were still present. The fetch succeeded. The pull failed with exit code
128 and `fatal: this operation must be run in a work tree`.

- `resolveLocalBaseRefWithOutcome` selects the pull when the current branch
  matches the base. A bare repository still reports that branch.
- `pullCurrentBranchWithOutcome` then verified `origin/main` as usable, but
  failed because pull-request refresh is required.
- An ordinary task hit the same error 22 seconds later. It continued from
  `origin/main` with a warning.
- The diagnostic was `unknown`, and the user saw only `exit status 128`.

The process that changed `core.bare` was not identified. The setting was still
correct at the last successful pull, at 10:43:54 UTC. The live clone was
repaired by hand, and its next pull succeeded.

## Decision

Kandev neither repairs the setting nor asks the user to repair it.

| Option | Assessment |
| --- | --- |
| Continue from the fetched ref | Chosen. The task needs no checkout, so the setting no longer matters. |
| Set `core.bare` to false automatically | Rejected. It can break an intentional bare repository and changes configuration shared by all worktrees. |
| Ask the user to approve a repair | Rejected. It stops a task that can start safely. |

## Scope

### In scope

- Detect a bare source repository before the base pull.
- Use the existing ref selection for pull-request, ordinary and first-start refresh.
- Add the `work_tree_required` diagnostic category and a skip log entry.

### Out of scope

- Changing repository configuration, for managed or user-owned repositories.
- Relaxing required refresh for other pull failures.
- Standalone `git clone --bare` directories. Kandev still rejects them before refresh.
- Identifying the process that changed the setting in this incident.
- UI, API, schema and settings changes.
- The ready PR is opened in the assigned Implement & PR step.

## Technical approach

In `apps/backend/internal/worktree/manager_git.go`, add a small bare-repository
probe and use it in `resolveLocalBaseRefWithOutcome`. When the repository is
bare, continue to the existing `selectContainingRef` branch. In
`refresh_diagnostics.go`, classify Git's missing-work-tree refusal.

This is the simplest sufficient approach because it reuses the route for a base
that is not checked out. It adds no policy, setting or recovery action. No ADR is
needed because existing base selection keeps its authority.

## Tests

New file: `apps/backend/internal/worktree/manager_bare_repository_test.go`.

| Criteria | Evidence |
| --- | --- |
| .36 | `TestBareRepositoryRefreshUsesFetchedBase` |
| .36, .5, .35 | `TestBareRepositoryRefreshKeepsDivergencePolicy` |
| .36, 002.1 | `TestBareRepositoryFirstStartRefreshUsesFetchedBase` |
| .36, .10 | `TestBareRepositoryProbeFailureKeepsPullPolicy`, `TestBareRepositoryRefreshCancellationDoesNotCreateWorktree` |
| .37 | `TestBareRepositoryRefreshUsesFetchedBase` checks the setting and log |
| .37, .14 | `TestRefreshDiagnosticClassification` gains one case |

No browser test is needed. The change is backend-only, and the launch surfaces
do not change.

## Work orders

- [x] [Task 01: Refresh bare source repositories](task-01-refresh-bare-repositories.md)

## Verification results

Focused backend checks with `-tags fts5`, race-detector checks, changed-file Go lint, an explicit `gofmt` check, document validation, spec lint, and `git diff --check` passed. Task 01 Results contain a portable verification summary. Linux was the local platform; macOS and Windows remain CI coverage.

## Risks

- A disposable experiment with Git 2.47.3 on Linux set `core.bare=true` on a
  checkout that was behind its origin. Fetch, ancestry checks and `worktree add`
  passed. Only the pull failed, with exit code 128. The new worktree contained
  the remote commit and was not bare. macOS and Windows were not tested.
- The local base branch of a bare repository no longer advances. Ref selection
  prefers the fetched ref when it contains the local one.
- An unknown process can change the setting again. The log entry records when
  Kandev next observes it.
