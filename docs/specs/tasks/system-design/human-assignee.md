---
status: current
system: tasks
requirements:
  - REQ-TASKS-HUMAN-ASSIGNEE-001
---

# Human Assignee System Design

## Purpose and boundaries

The task system owns the human-assignee value and its assignment flow. The
human assignee is independent of the agent profile that runs the task.

Authentication supplies the current mode and user identity. Organization units
define whether a selected user can reach the task workspace.

## Requirement mapping

| Requirement | Design sections |
| --- | --- |
| `REQ-TASKS-HUMAN-ASSIGNEE-001` | [Data and contracts](#data-and-contracts), [Assignment flow](#assignment-flow), [Interface exposure](#interface-exposure) |

## Data and contracts

`models.Task.AssigneeUserID` stores the human assignee separately from
`AssigneeAgentProfileID`. An empty value means that the task has no human
assignee.

The task HTTP and WebSocket update requests accept `assignee_user_id`. The
Office task update route delegates this field to the task service.

Task DTOs, the boot payload, and `task.updated` events carry the field to
connected clients. Events include an explicit empty value when an assignment is
cleared.

## Assignment flow

The task service requires `task.write` for an assignment. The service accepts
self-assignment and reassignment without a confirmation step.

The service refuses a target user who cannot reach the task workspace. An
assignment does not change the agent, session, worktree, executor, or current
agent turn.

### Workspace candidates (AC-TASKS-HUMAN-ASSIGNEE-001.10)

Add GET `/api/v1/workspaces/:id/task-assignees` alongside member handlers.
Require the caller to read the workspace before enumerating anyone. Preserve
tenant and directory visibility. Return the existing reduced directory shape
(users with id and display_name). Deduplicate caller-visible directory and
permitted member identities, including the authenticated caller. Filter active
accounts using the same account and workspace reach rules as resolveTaskAssignee,
including inherited access. Never return private membership metadata. A missing
workspace fails the read. Propagate lookup failures separately from exclusions.

Load the workspace once. Keep this query off the card path and check query
cost for larger directories before shipping. Every write still checks current
permissions and reach independently of the discovery result.

## Interface exposure

The frontend auth state mirrors the backend auth payload. Authentication has
three modes: `disabled`, `setup`, and `enabled`.

Disabled mode intentionally provides an authenticated synthetic
`default-user`. Therefore, user presence and `authenticated` are not valid
tests for multi-user feature exposure.

Human-assignee controls and indicators are available only when
`auth.mode === "enabled"` and `auth.user` exists. All other states hide
these surfaces.

This gate applies to the task-topbar picker, the Office task property row, and
kanban card indicators. Hidden surfaces do not request directory data.

The gate changes presentation only. It does not clear `assignee_user_id` or
change the disabled-mode synthetic identity used by backend services.

### Picker behavior (AC-TASKS-HUMAN-ASSIGNEE-001.11 through .13)

Keep the auth gate and archived-task behavior. In a task-specific useTaskAssignees hook, load
candidates for the task's workspace ID, including task.workspaceId in Office.
Key results by identity and workspace, discard late responses, and refetch on
reopening or switching workspaces. Leave useDirectoryNames for card labels and useAssignablePeople for settings.
The Office row owns the lookup so it can omit both label and picker.

Render the picker if a saved assignee exists or a ready result contains a
person other than the viewer. Recompute on task.updated, including clear.
Do not change the card badge predicate. Use the existing combobox with a
compact desktop trigger, localized accessible name and tooltip giving the
owner or unassigned state. Keep the Office text trigger and touch targets.
Use one self option labelled Assign to me with the viewer name searchable,
or their selected name when assigned. Remove the separate Office shortcut.
Represent a former owner by saved name or ID as a current value only.
Keep Unassigned available to clear. Restore focus to a stable adjacent
control if clearing removes the picker.

## Failure and recovery

For AC-TASKS-HUMAN-ASSIGNEE-001.14, absent auth suppresses lookup.
Missing workspace context, pending requests and read failures provide no
choices beyond clearing a saved owner. Avoid flashing an unassigned trigger.
Retry on reopen. A rejected mutation keeps or restores the previous value,
surfaces the server error and refreshes candidates. No automatic writes.

## Security

Interface hiding is not an authorization boundary. The task service always
enforces `task.write` and target-user reach.

The synthetic disabled-mode identity remains available to backend operations.
This behavior preserves single-user compatibility.

## Test strategy

Component tests use the real disabled-mode auth shape: `mode: "disabled"`,
`authenticated: true`, and a synthetic `default-user`.

The tests cover hidden topbar, Office, and card surfaces. Existing enabled-mode
tests continue to cover assignment and display behavior.

A Playwright test uses the default authentication-disabled fixture. It proves
that the task page does not show the picker and the board does not show a
persisted synthetic assignment.

## Related decisions

- [Opt-in Authentication and Per-User Workspace Scoping](../../../decisions/2026-07-24-opt-in-authentication.md)
