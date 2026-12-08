---
status: current
system: tasks
requirements:
  - REQ-TASKS-WORKTREE-REUSE-PERMANENT-001
created: 2026-12-07
updated: 2026-12-07
owners:
  - kandev
---

# Worktree Reuse Permanent Classification System Design

## Purpose

This design covers the permanent refusal marker, retryable inspections, and
the settlement of an Office run when a ceiling replay stops before runtime
startup.

## Design

The task model owns `ErrWorkspaceReusePermanent`. A producer adds this marker
only when it confirms an ownership, identity, or lifecycle refusal. Worktree
and repository inspection errors keep their causes and do not receive the
marker. The producer also keeps `worktree.ErrReuseWorktreeUnavailable` where
callers use that error identity. `worktree.ErrBranchUnrecoverable` remains
available for branch recovery callers.

The ceiling replay classifier treats the permanent marker as terminal. The
executor removes the ordinary retry action only when the error has both the
worktree reuse identity and the permanent marker. Office uses the permanent
marker to select its existing immediate failure and escalation path. A raw
reuse identity alone stays on the bounded retry path.

For a start replay, `task_operations.go` binds the Office run to the prepared
session before runtime dispatch. `SettleCeilingDeferredRun` returns the claim
timestamp from the same database update that changes the run to `claimed`.
The orchestrator keeps the session and timestamp in its in-flight replay
claim. If dispatch then fails permanently, the terminal path sends both values
to Office before it clears the task deferral.

Office fails the run only when its ID, task ID, status, session ID, and
`claimed_at` still match that replay claim. This protects a successor claim.
A duplicate failure for the same claim is idempotent. If the matching claim
cannot be settled, the Office service returns an error and the orchestrator
keeps the deferral. Drops that happen before session binding keep the existing
queued-run settlement path.

The orchestrator owns the deferred launch, Office owns the run, and the
executor owns the session error and recovery actions. The fix adds no retry
policy or notification path. It uses the existing retry, escalation, session
error, and status update flows.

## Requirement mapping

| Criterion | Design behavior |
| --- | --- |
| AC-TASKS-WORKTREE-REUSE-PERMANENT-001.1 | The ceiling classifier uses the permanent marker. |
| AC-TASKS-WORKTREE-REUSE-PERMANENT-001.2 | The executor checks both reuse identity and permanent marker. |
| AC-TASKS-WORKTREE-REUSE-PERMANENT-001.3 | Office uses its existing immediate failure path for the marker. |
| AC-TASKS-WORKTREE-REUSE-PERMANENT-001.4 | Inspection errors keep their causes and do not get the marker. |
| AC-TASKS-WORKTREE-REUSE-PERMANENT-001.5 | Office settles the exact session claim before deferral removal. |
