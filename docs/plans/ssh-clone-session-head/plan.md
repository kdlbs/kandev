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
write. Keep generated ownership separate from the mutable branch. The runtime
name alone may reflect preparation intent. Physical inventory repair requires
a path and ID and remains unchanged.

| Executor and source | Behavior | Proof |
| --- | --- | --- |
| SSH agentctl, one clone | Persist confirmed head and recover early calls | Action and title tests |
| SSH, multiple slots or unavailable Git | No primary fallback, preserve unresolved outcome | Guard tests |
| Local, other remotes and physical worktrees | Existing projection and routing | Environment tests |

No offline reconstruction for ended sessions lacking any observation, schema
migration, new error copy, provider changes, UI changes or changes to reuse.
The existing preparation plans remain independent.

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

All four scenarios passed. The six backend packages passed across two runs on identical inputs after temporary storage and cache interruptions. SQL guard and race-enabled SQLite store conformance passed. See the work order for logs and limitations.

## Risks

A delayed read could overwrite a later switch. A matching pair of mutable
snapshots could authorize renaming a user branch. Exercise both before
accepting the successful dispatch path.
