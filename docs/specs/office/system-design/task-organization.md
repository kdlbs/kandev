---
status: current
system: office
requirements:
  - REQ-OFFICE-TASK-ORGANIZATION-001
---

# Office task update authority

## Agent permission (AC-OFFICE-TASK-ORGANIZATION-001.1)

Store the choice in the agent's existing permissions map. A missing `can_update_tasks` entry means Status only, false means Off, and true means Status and properties. Restoring the default removes the override. The editor displays the effective choice next to the other task permissions.

Human requests that create or replace an Office agent permission map require
`workspace.manage` for the agent's workspace. The by-ID agent route resolves
the workspace from the agent before checking that scope. Agent callers continue
to use their existing capability and no-escalation checks.

Permission updates are field-aware. A profile update that omits `permissions`
does not write the permission column. A request that replaces permissions uses
the permission value it read as a write precondition. If the stored value has
changed, the update fails instead of restoring a stale grant.

## Signed requests (AC-OFFICE-TASK-ORGANIZATION-001.2, AC-OFFICE-TASK-ORGANIZATION-001.3)

The signed status route keeps its workflow and QA checks. The property route accepts a title, a parent, or both. Omitted fields keep their current values. Both routes consult the current agent settings on each request and keep the signed task scope.

A task-bound run has only its task in scope. It can rename or detach that task,
but it cannot move the task to a different parent outside that scope. A
taskless run gets a bounded set of eligible tasks assigned to its agent when
the run starts. A move requires both the task and its new parent to be in that
set. The signed scope stays fixed for the life of the run. A later permission
change affects the next request, but it does not add task IDs to the token.

## Board scope and atomic updates (AC-OFFICE-TASK-ORGANIZATION-001.4, AC-OFFICE-TASK-ORGANIZATION-001.5)

The signed run must cover the edited task and any proposed parent. The task service validates the title and hierarchy and saves the supplied fields in one transaction. Explicit detachment uses the same workspace-sharing rules as the board. The transaction checks that the task and affected parents are visible, ordinary cards in the same workspace and project before changing their relationship. Office publishes the updated fields after success.

The write transaction repeats the ordinary-card and project checks for the task,
its current parent, and any proposed parent. This prevents a card that becomes
hidden or changes project after the first read from passing a stale scope check.
It also preserves the existing system-workflow exclusion.

After a successful write, `task.updated` carries the changed fields, including
`parent_id`; detachment carries an explicit empty parent. The Office WebSocket
handler maps parent-field presence into the Office task store so an open task
list updates without a reload. An event that omits `parent_id` leaves the
stored relationship unchanged.

## User-visible outcomes (AC-OFFICE-TASK-ORGANIZATION-001.6)

The Office task list derives its tree from the task store. A live title or
parent update changes the visible tree in place on desktop and phone. A failed
or denied edit publishes no success update. Task title limit errors retain the
specific title validation message in the runtime response.
