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

`runs/` and `instances/` move under the folder. Proof validators accept both
roots. Each output child must be a real directory inside the folder; a link or
file in its place is an error, so writes cannot leave the task. Isolated
instances keep their control state and home in `instances/`, and stop removes
the home as before. The home stays in `/tmp` only for instances started before
this change, so they can still be stopped. `start` records its process ID, and
a later `start` stops an instance whose starter and services are all gone. This
reclaim is not available on Windows. A process is only treated as this user's
instance when its owner is this user; unreadable processes of this user keep the
instance.

Long task paths do not break sockets. The LLM proxy's unix socket lives under
`/run/kandev` or the temp directory, never under the home, and the launcher
supervisor socket under the home is created only by the launcher, which isolated
instances bypass by running the backend directly.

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
