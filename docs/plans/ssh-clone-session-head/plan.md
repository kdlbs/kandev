---
created: 2026-12-22
status: implemented
requirements:
  - REQ-EXECUTORS-REPOSITORY-BRANCH-003
system_design:
  - ../../specs/executors/system-design/repository-branch-resolution.md
legacy_specs: []
---

# Implementation plan for SSH clone session heads

## Overview

[Issue #6097](https://github.com/kdlbs/kandev/issues/6097) affects a single SSH
clone that stays on its initial branch. One backend work order connects the
[executor requirement](../../specs/executors/requirements/repository-branch-resolution.md)
to both consumers of the same session inventory.

## Reproduction and root cause

Trace at `954139563b7` with one SSH repository, base `main`, observed
`feature/example-abc123`, no physical worktree and no later switch.
`SSHPreparer.Prepare` supplies a requested branch. In
`orchestrator/executor/executor_execute.go`, both no-worktree branches of
`environmentReposForLaunch` leave the head empty. The poller in
`agentctl/server/process/workspace_git_poll.go` primes its branch cache from
the checkout. An unchanged branch produces no switch. The initial base capture
discards the branch. The active row reaches both session reads through
`task/repository/sqlite/session.go`. In `plugins/action_handlers.go`,
`verifyTaskSessionAction` returns 404 before dispatch. In
`orchestrator/task_title_branch_runtime.go`, the title owner sees an unavailable
branch. The reporter observed this empty field in 17 of 18 active rows.
This is a source trace using reported inputs, without a live SSH deployment.

## Scope and technical approach

Use the [SSH observation design](../../specs/executors/system-design/repository-branch-resolution.md#ssh-clone-head-observation).
Reuse initial status and fill missing observations on demand. Share one guarded
write. Allow a correctly bound `prepared` execution to complete initial
capture. If fresh recovery cannot return a head, use a stored live executor
branch only for a matching single-repository, single pathless slot and a live
or resumable suspended execution. Keep generated ownership separate from the
mutable branch: the runtime name alone may reflect preparation intent, so a
fresh SSH execution owns it only after the Kandev checkout postlude confirms
that it created the branch. Persist title renames with a row revision compare-
and-swap so a concurrent user branch switch survives.

| Executor and source | Behavior | Proof |
| --- | --- | --- |
| SSH agentctl, one clone | Persist confirmed head and recover early calls | Action and title tests |
| SSH, one pathless slot and matching live execution | Recover from a validated executor branch and report actionable recovery errors | Action fallback and error tests |
| SSH, multiple slots, physical checkout or unavailable Git | No primary fallback or guessed branch | Guard and negative action tests |
| Local, other remotes and physical worktrees | Existing projection and routing | Environment tests |

No offline reconstruction for ended sessions lacking any observation, schema
migration, provider changes, UI changes or changes to workspace reuse. The
existing preparation plans remain independent.

## Tests and end-to-end evidence

Paths below are relative to `apps/backend/internal`. Backend HTTP dispatch
and title service calls are the consuming surfaces. No layout or browser
state changes.

- AC-EXECUTORS-REPOSITORY-BRANCH-003.1 uses `plugins/ssh_clone_action_test.go`,
  `TestSSHCloneAction`, with persisted readback and a recording provider.
- AC-EXECUTORS-REPOSITORY-BRANCH-003.2 uses `orchestrator/task_title_branch_service_test.go`,
  `TestSSHCloneTitle`, with a recording runtime and independent readback.
- AC-EXECUTORS-REPOSITORY-BRANCH-003.3 uses `task/repository/sqlite/ssh_clone_branch_test.go`,
  `TestSSHCloneBranchGuard`, and the negative action cases.

## Work orders

- [x] [Task 01: Record and consume the verified SSH head](task-01-ssh-head.md)

## Verification results

The initial implementation's focused checks passed, but its combined backend
package command did not finish in one successful invocation because of a
temporary-storage exhaustion and shared Go-cache interruptions. See the work
order for the exact prior evidence. Focused review-fixup checks are recorded in
the work order.

## Risks

A delayed read could overwrite a later switch. A matching pair of mutable
snapshots could authorize renaming a user branch. A title snapshot could race
a branch switch after the runtime rename. The work order covers each boundary.
