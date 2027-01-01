# ADR-2026-12-29-task-artifact-ownership: Keep temporary task files in the task workspace

**Status:** accepted
**Date:** 2026-12-29
**Area:** backend, workflow

## Context

Repository skills and scripts write test output to a global cache that no task
owns. [ADR 0045](0045-install-wide-storage-maintenance.md) keeps inherited
`TMPDIR` and rejects per-agent temp roots and scratch under Kandev home,
because they duplicated caches and left many GiB behind.

## Decision

Worktree tasks get an opt-in folder, `.kandev-artifacts`, in the task root,
named by `KANDEV_TASK_ARTIFACTS_DIR`. Temp variables and caches do not change,
so ADR 0045 and [registered temporary artifacts](2026-08-08-owned-temp-artifact-cleanup.md)
stay in force. Tools remove builds after each run. Archive removes the folder
with the task root ([archived directory cleanup](2026-10-13-archived-task-directory-cleanup.md)),
and normal deletion removes this folder only.

This is acceptable where 0045 objected to task scratch: nothing is redirected
implicitly, no cache is duplicated, and the folder has a definite end of life.

## Consequences

Evidence is gone after archive; anything worth keeping belongs in the pull
request or repository. Tools that do not opt in still write elsewhere.

## Alternatives considered

- Point `TMPDIR` at the folder: brings back the duplication 0045 removed.
- Keep evidence through archive: keeps the disk growth and needs new exclusions.
- Expire the global cache by age: age cannot show which task owns a folder.
