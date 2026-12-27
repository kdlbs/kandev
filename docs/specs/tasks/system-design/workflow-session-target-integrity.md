---
status: current
system: tasks
created: 2026-12-26
requirements:
  - REQ-TASKS-WORKFLOW-PROFILE-SESSIONS-002
---

# Workflow session target integrity design

## Purpose and boundaries

A step can name an earlier step as its session target. This design keeps that
name valid when an ordinary step create or update overlaps a step delete. The
[profile session lifecycle design](workflow-profile-session-lifecycle.md) owns
target selection and routing.

## Requirement mapping

| Requirement | Design sections |
| --- | --- |
| `REQ-TASKS-WORKFLOW-PROFILE-SESSIONS-002` (AC `002.14`) | Write-time checks |

## Write-time checks

The workflow controller validates a create or update before the write
transaction starts. Step create, update, and delete then take the same
workspace lock on PostgreSQL, or the writer transaction on SQLite. After that
lock, the repository checks again:

- Create and update require that the session target step and the pull source
  step still exist in the workflow. Otherwise they return
  `models.ErrWorkflowStepNotFound`.
- `Repository.DeleteStepWithReferences` refuses to delete a step that another
  step targets, returning `models.ErrWorkflowStepIsSessionTarget` (the HTTP
  handler maps it to 409). It clears transition and pull references in the same
  transaction, so a refused delete changes nothing.

Import and sync validate the complete step set first and write it in document
order, where a target can follow the step that names it. They use
`Repository.CreateStep`, `UpdateStep`, and `DeleteStep`, which skip this check.
A step delete that overlaps an import or sync can therefore still leave a target
to a deleted step. The earlier validation does not cover that overlap.

## Failure and verification

A refused write rolls back and publishes no step event. Controller tests run the
competing request between validation and the write. PostgreSQL tests hold the
lock in one transaction until the other request waits for it, with and without a
workspace row. Pull-source races have the same controller tests. A sync test
updates a step before the new step that it targets.

## Related sources

- [Requirement](../requirements/workflow-profile-session-lifecycle.md)
- [Implementation plan](../../../plans/workflow-session-target-delete-race/plan.md)
