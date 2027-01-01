---
status: current
system: tasks
requirements:
  - REQ-TASKS-TITLE-LENGTH-LIMIT-001
created: 2026-12-05
owners:
  - kandev
---
# Task title length limit System Design

## Purpose and boundaries

The task system owns the limit for new and renamed task titles. The
[requirement](../requirements/title-length-limit.md) defines the product
behavior. This design describes the backend rule, user input, remote titles,
and the Office runtime adapter. The [Office agent runtime design](../../office/system-design/agents-03.md)
owns agent capabilities and task scope.

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| `REQ-TASKS-TITLE-LENGTH-LIMIT-001` | [Task title contract](#task-title-contract), [Web input and remote titles](#web-input-and-remote-titles), [Watcher titles](#watcher-titles), [Office runtime adapter](#office-runtime-adapter) |

## Task title contract

`internal/task/contract.TaskTitleMaxLength` sets the limit to 60 Unicode code
points. `internal/task/service.ValidateTaskTitle` returns
`ErrTaskTitleTooLong` when a title is longer. `Service.CreateTask` checks the
title before it writes task data. `Service.UpdateTask` checks a replacement
title only when the request includes `title`.

The task service owns the final write rule. HTTP, WebSocket, MCP, Office, and
other service adapters use this service and map its error to their existing
response shape. The MCP tool schema also declares a maximum length of 60. The
schema gives agents early feedback; the service check still applies when a
caller skips schema validation.

The task repository owns stored task data. The limit adds no database field or
migration. Existing titles remain readable. An update to another field does
not reject or rewrite a legacy title.

## Web input and remote titles

`apps/web/lib/task-title.ts` defines the same limit for the web client. Its
`clampTaskTitleInput` helper caps typed or pasted input. The title fields use
`useTaskTitleSelectionRestore` to keep the caret in place when the helper
clamps text. The create, edit, rename, subtask, automation, and Office dialogs
use the existing form state. Desktop and mobile use these same title rules.

The `truncateRemoteTaskTitle` helper shortens remote titles to 59 code points
and adds `…`. GitHub, GitLab, Jira, and Linear launchers use it before they
place a remote title in task form state. The full remote context remains in the
description or linked item. The web constant mirrors the Go contract; the
backend remains the final authority for every write.

## Watcher titles

Watcher sources build a title from a remote item, then the shared watcher
dispatch path calls `service.TruncateTaskTitle` before task creation. GitHub
review and issue handlers also use this helper when they build their titles.
The automation-trigger path also uses this helper. It counts Unicode code
points and keeps the final title within 60 code points. This keeps generated
tasks from failing the task service check.

## Office runtime adapter

The Office runtime create-task and create-subtask handlers pass titles through
the Office task action and task service. The runtime has no second title limit.
When the task service returns `ErrTaskTitleTooLong`,
`respondRuntimeError` returns HTTP 400 and appends a denied run event.

For `createSubtask`, the handler resolves the parent from the request's
`parent_task_id`, or from the signed task when the request omits that field.
The handler and action use this same resolution rule. The handler uses the
resolved parent for the denied event's `target_id`. The action uses it for the
caller task-scope check and task creation. This keeps the audit target aligned
with the task that the request tried to change.

The request and response shapes do not change. A rejected title creates no
task. A successful request persists task data through the task repository and
returns the task ID to the runtime caller.
