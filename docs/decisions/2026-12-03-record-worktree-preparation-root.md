# ADR-2026-12-03-record-worktree-preparation-root: Record the Worktree preparation root before Git

**Status:** accepted
**Date:** 2026-12-03
**Area:** backend

## Context

Git can create a checkout before Kandev commits its repository inventory.
A process exit can prevent both registration and rollback. Without durable
evidence of the allocated root, a later launch can select the same path.
Generated branch names contain a random suffix. A retry cannot reconstruct
the prior branch as an authoritative expected branch.

## Decision

Save the validated preparation root on the elected host Worktree environment
before its first checkout mutation. Use this evidence to preserve an interrupted
root and exclude it from replacement allocation. Keep canonical checkout
identity in the normal repository inventory. Use the existing failed
environment replacement checks for retry.

## Consequences

The database can protect the root when the original process and cache are gone.
An interrupted task can consume extra disk space until the user resolves the
retained workspace. Existing branch and repository admission rules still apply.
One field per environment covers all repositories placed within its managed root.
Older environments with no recorded preparation root retain their current rules.

## Alternatives considered

- Limit only submodule initialization. A shorter wait reduces the interval
  before inventory publication. A process exit or failed write can still leave
  a checkout behind.
- Rely on rollback after every failed write. A process exit cannot run rollback.
  A write error can also leave the commit outcome unknown.
- Store a journal for every checkout and resume it in place. This would require
  durable branch, Git preparation phase, and per-repository ownership checks.
  The existing preserve-and-replace contract needs only the root.
- Infer identity from a healthy Git checkout or the task branch template. Both
  can describe a checkout that this launch lacks authority to adopt.

## Related specifications

- [Requirements](../specs/tasks/requirements/task-launch-failure-recovery.md)
- [System design](../specs/tasks/system-design/worktree-launch-recovery.md)
- [Implementation plan](../plans/worktree-launch-interruption/plan.md)
