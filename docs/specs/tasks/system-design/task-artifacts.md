---
status: draft
system: tasks
requirements:
  - REQ-TASKS-ARTIFACTS-001
---

# Task-owned artifacts system design

## Purpose and boundaries

This adds one folder to the managed task root and reuses task cleanup. It adds
no record, table, snapshot field or collector. See [runtime cleanup](runtime-cleanup.md)
and [workspace root files](workspace-root-files.md).

## Requirement mapping

`REQ-TASKS-ARTIFACTS-001`: path (.1, .9), tools (.2, .3, .8, .10), cleanup (.4 to .7).

## Path

The folder is `<task-root>/.kandev-artifacts`. It belongs to the workspace, so
tasks that borrow a workspace share it and it lives as long as its owner.
Lifecycle sets `KANDEV_TASK_ARTIFACTS_DIR` only for the worktree executor, after
reading the root's ownership marker from the workspace path or its parent. No
marker means no variable. Tools create the folder on first use.

The leading dot keeps it out of the multi-repository **Outside repositories**
group. A single checkout never sees it. The Files tab of a multi-repository
task can show it.

## Tools

`scripts/task-artifacts.mjs` and `scripts/task_artifacts.py` share one rule:
unset means `~/.cache/kdev-control`; set means an absolute path named
`.kandev-artifacts`, beside an ownership marker, that is a real directory.
Anything else is an error. This catches mistakes; it is not a security
boundary against the agent that owns the process environment.

`runs/` moves under the folder. Proof validators accept both roots. Isolated
instance homes stay where they are and are removed on stop: their launchers and
removal guards depend on that location. `start` records its process ID, and a
later `start` stops an instance whose starter and services are all gone. This
reclaim is not available on Windows.

## Cleanup

Archive already removes the managed task root. Normal deletion only removes an
empty root, so it first removes `.kandev-artifacts` after runtime stop succeeds,
when the task still owns its worktree environment, the root marker names the
task, and no other task has an active session there. Removal uses `os.Root`, so
links cannot lead outside the root. Failure keeps the cleanup job retryable.
Other files beside checkouts are untouched.

## Related decisions

[Task artifact ownership](../../../decisions/2026-12-29-task-artifact-ownership.md).

## Implementation plans

[Task-owned artifacts](../../../plans/task-owned-artifacts/plan.md).
