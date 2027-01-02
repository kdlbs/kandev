---
status: current
system: tasks
requirements:
  - REQ-TASKS-ARCHIVE-CONFIRMATION-001
  - REQ-TASKS-ARCHIVE-CONFIRMATION-002
created: 2026-08-24
updated: 2027-01-01
owners:
  - kandev
---

# Task Archive Confirmation System Design

## Context and boundaries

The task system owns the user-level archive-confirmation preference and the
post-archive task selection contract. Archive execution, deletion, and
programmatic archive callers remain separate contracts.

## Requirement mapping

| Requirement | Design sections |
| --- | --- |
| REQ-TASKS-ARCHIVE-CONFIRMATION-001 | Preference, archive flow, navigation, failure behavior |
| REQ-TASKS-ARCHIVE-CONFIRMATION-002 | [Archive impact details](#archive-impact-details) |

## Components and responsibilities

- The user-settings service reads and writes the preference.
- Task archive actions ask the settings state whether confirmation is required.
- The shared archive confirmation remains responsible for cleanup summary and optional
  cascade selection.
- The task-navigation coordinator selects a surviving task or the task
  overview after a successful archive.
- Desktop and mobile archive surfaces use the same preference and navigation
  coordinator.

## Data and API contracts

The existing user settings JSON stores `confirm_task_archive`. A missing value
means true for backward compatibility. The existing user-settings GET, PATCH,
and `user.settings.updated` contracts carry the boolean. The existing archive
execution endpoint and payload are unchanged. This design adds the read-only
`GET /api/v1/tasks/:id/archive-preflight` endpoint below.

## Control flow

When confirmation is enabled, user archive actions open the confirmation
surface. The [UI mobile confirmation design](../../ui/system-design/mobile-action-confirmations.md)
owns phone presentation; this task contract does not prescribe a dialog or
sheet. The confirmation may request cascade archive. When confirmation is disabled, the
action archives only the requested task immediately; it never silently adds
subtasks.

After an active task is archived, navigation and the URL update as one
transaction from the user's perspective. A cascade archive excludes the
archived tree from replacement-task selection. If no safe task remains, the
overview is the destination.

## Failure and recovery

The settings client keeps the previous value when persistence fails. Until
settings load successfully, the client requires confirmation. If an archive
fails after temporary navigation, recovery preserves any subsequent user
navigation and restores only an available original task. The shared [removal
coordinator](removal-navigation.md) defines the departure gate and
uncertain-response recovery for local task actions.

## Archive impact details

`GET /api/v1/tasks/:id/archive-preflight` is a read-only, `no-store` request. It
uses the same access check as `/subtask-count`. That endpoint stays separate
because it enables the Archive button, and a Git check must not delay it.

```json
{
  "repositories": [
    {"repository_id": "repo-1", "name": "web", "branch": "feature/login",
     "state": "dirty", "changed_files": 3},
    {"repository_id": "repo-1", "name": "web", "branch": "feature/signup",
     "state": "unknown", "changed_files": 0},
    {"repository_id": "repo-2", "name": "api",
     "state": "dirty", "changed_files": 1}
  ],
  "blocked_subtasks": 1
}
```

- Each entry is one affected worktree, ordered by repository name and then
  branch. A repository with several affected worktrees has several entries.
- The server sends `branch` only when the task has more than one recorded
  worktree for that repository. It counts them before it omits any entry, so a
  lone dirty worktree still shows which branch it belongs to.
- The service loads the task's recorded worktrees and applies
  `filterSharedWorktreesForTaskCleanup`, the same filter that cleanup uses. A
  worktree whose references cannot be counted is `unknown`.
- It calls `InspectDirtyWorktrees` once per worktree. An inspection failure
  marks that worktree `unknown` and does not hide other results. Checks share a
  five-second deadline. Unfinished checks are `unknown`. Clean worktrees are
  omitted.
- `blocked_subtasks` counts the children that `markOrphanedInheritParentChild`
  would mark. Both callers use one predicate.
- The response has counts only. Paths and file names stay on the server.

`useArchivePreflight` runs when a single-task confirmation opens, and stops
applying results when it closes or its task changes. Every single-task surface
(the anchored popover, the inline step, and the dialog or phone sheet) renders
one shared component below the cleanup warning. It shows one line per entry, such
as `web (feature/login): 3 files`, or `api: 1 file` without a branch. Bulk
confirmations do not call it. A failed request renders nothing.

## Persistence and compatibility

The preference survives restarts in the existing per-user settings record and
applies across workspaces for that user. Delete confirmations, API/CLI/MCP
archive callers, and programmatic archive operations do not consult this
preference.

## Verification

- Unit-test missing, true, false, and failed settings mutations.
- Test archive navigation with unrelated tasks, cascade trees, and no safe
  destination.
- Cover desktop and mobile archive entry points with the existing task-surface
  integration tests.

## Related records

- [Archive Confirmation Preference](../../../plans/archive-confirmation-preference/plan.md)
- [Cascade Archive Navigation](../../../plans/cascade-archive-navigation/plan.md)
- [Task removal navigation](../../../plans/task-removal-navigation/plan.md)
