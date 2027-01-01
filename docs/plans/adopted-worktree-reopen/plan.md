---
created: 2026-12-06
status: complete
requirements:
  - REQ-TASKS-AGENT-WORKTREE-ADOPTION-002
  - REQ-TASKS-AGENT-WORKTREE-ADOPTION-003
  - REQ-TASKS-AGENT-WORKTREE-ADOPTION-004
system_design:
  - ../../specs/tasks/system-design/agent-worktree-adoption.md
legacy_specs: []
---

# Implementation plan for adopted worktrees after restart

## Overview

When a Worktree task starts with one repository, its session workspace is the primary checkout.
It can later adopt linked worktrees elsewhere inside the enclosing task directory. The incident
had three registered checkouts and eight pending changes in an adopted worktree. After restart,
the live runtime reported only the primary checkout and Changes returned `live_source_unavailable`.

Workspace-only execution startup omits `TaskWorkspaceRoot` from `ExecutorCreateRequest` in
`manager_execution.go`. Agentctl then uses its working directory as the discovery boundary. A
disposable test reproduced the missing sibling despite supplying both checkout paths in the source
allowlist. Supplying the enclosing task directory made both checkouts visible.

`AC-TASKS-AGENT-WORKTREE-ADOPTION-003.6` requires restart continuity. Agentctl restores trackers
from persisted inventory. [Adoption requirements](../../specs/tasks/requirements/agent-worktree-adoption.md)
and [recovery design](../../specs/tasks/system-design/agent-worktree-adoption.md#failure-and-recovery).
The earlier nested checkout admission repair is in the
[original delivery plan](../agent-worktree-adoption/plan.md).

## Scope

Restore the existing Changes groups and pending file rows when opening a repository-layout task
with an adopted worktree after a cold backend restart. Cover workspace access before agent start
and reuse of that execution when the session resumes.

## Technical approach

Use the existing host task-root resolution for regular agent launch and workspace-only execution
startup. Populate `ExecutorCreateRequest.TaskWorkspaceRoot` from the persisted workspace layout and
task directory identity in `WorkspaceInfo`. Pass it to agentctl alongside the existing source
roots. Keep `WorkspacePath` bound to the session's working directory.

For host Worktree tasks, use the parent of a repository-layout checkout only when the persisted
task directory name identifies that parent. Keep discovery inside the checkout for legacy flat
layouts. Host task-root layouts and Local executors use their workspace path.

## Tests

`TestPrepareWorkspaceExecutionUsesTaskWorkspaceRoot` in `manager_launch_workspace_root_test.go`
exercises workspace-only request assembly with a registered sibling. Before the fix, the request
has a source root for that sibling and an empty `TaskWorkspaceRoot`. The test also covers legacy
containment and complements the existing normal-launch and agentctl discovery tests.

## E2E tests

- `chromium`, `tests/task/agent-worktree-adoption.spec.ts`. Extend the reattachment scenario with a
  fixture backend restart. Open Files to prepare workspace access, then open Changes and verify
  a live status update restores the existing adopted group and its pending file. Check the same
  group and file after the agent resumes. Covers `AC-TASKS-AGENT-WORKTREE-ADOPTION-003.6` and
  `AC-TASKS-AGENT-WORKTREE-ADOPTION-004.1`.
- `mobile-chrome`, `tests/task/mobile-agent-worktree-adoption.spec.ts`. Run the existing adopted
  worktree scenario through the phone's Changes navigation. Both layouts consume the same
  workspace Git status. Covers the phone outcome of `AC-TASKS-AGENT-WORKTREE-ADOPTION-004.1`.

## Work orders

- [x] [Task 01: Restore the Git discovery root on reopen](task-01-restore-git-discovery-root.md)

## Verification results

The live incident and disposable agentctl test confirmed the loss of the sibling tracker. The new
lifecycle test covers the request that previously left `TaskWorkspaceRoot` empty: workspace-only
creation now supplies the owning task directory, the adopted checkout source root, and the primary
working directory. Verified with the focused lifecycle and agentctl tests, the desktop restart
scenario on `chromium`, the existing mobile Changes scenario on `mobile-chrome`, Go lint on the
changed files, and web typecheck. The desktop scenario also proves resume keeps the restored
execution and that a correlated Git refresh after resume contains the adopted root and pending
file.

## Risks

Legacy flat worktrees can share a parent with other tasks. Use the existing containment rule to
bind discovery to the owning task, as required by `AC-TASKS-AGENT-WORKTREE-ADOPTION-002.2`.
