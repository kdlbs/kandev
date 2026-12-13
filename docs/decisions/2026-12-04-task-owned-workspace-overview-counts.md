# ADR-2026-12-04-task-owned-workspace-overview-counts: Task-owned Workspace overview counts

**Status:** accepted
**Date:** 2026-12-04
**Area:** backend, protocol

## Context

Workspace overview uses recorded task counts on local and organization installs.
The draft counts in #4628 run through the Office dashboard and issue one request
per workspace. Office is disabled by default in production. #5683 assigns counts,
task-level reasons, and picker delivery to separate pull requests.

## Decision

The task system provides one scoped batch read for Workspace overview counts.
It uses the core workspace permission resolver and the existing Integrated Control
toggle. Count results carry per-workspace failures for Partial totals.

Office owns the agent, approval, and activity aggregate discussed in #4018.
The picker and task links belong to #5682. #5636 owns the task-level reasons used
by that view.

## Consequences

Local and organization installs use the same count read. The browser makes one
count request per refresh. The service limits concurrent queries and uses stored
task and session data. The dependent branches must adopt the new route before
delivery of Workspace overview.

## Alternatives considered

- Keep the view on the Office dashboard. This reuses the draft handler and requires Office on every install that uses the overview.
- Put a client concurrency limit on per-workspace dashboard reads. This bounds concurrent requests and still sends one count request per workspace.
- Store rollup counts. This adds write paths and a consistency contract for a read whose grouped query can use existing records.

## References

- [Workspace overview direction](https://github.com/kdlbs/kandev/issues/5683#issuecomment-7390165726)
- [Workspace overview count design](../specs/tasks/system-design/workspace-overview-counts.md)
