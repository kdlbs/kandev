---
created: 2026-12-06
status: implemented
requirements:
  - REQ-OFFICE-TASK-WORKSPACE-001
  - REQ-OFFICE-TASK-WORKSPACE-002
  - REQ-OFFICE-HUMAN-DONE-001
  - REQ-UI-TASK-VIEW-CONTROLS-001
  - REQ-UI-TASK-VIEW-CONTROLS-002
  - REQ-UI-WORKFLOW-STEP-EDITOR-LAYOUT-001
  - REQ-OFFICE-SETTINGS-LAYOUT-001
  - REQ-OFFICE-SETTINGS-LAYOUT-002
  - REQ-OFFICE-SETTINGS-LAYOUT-003
system_design:
  - ../../specs/office/system-design/task-workspace.md
  - ../../specs/office/system-design/human-done-final-step.md
  - ../../specs/ui/system-design/task-view-controls.md
  - ../../specs/ui/system-design/workflow-step-editor-layout.md
  - ../../specs/office/system-design/settings-layout.md
legacy_specs: []
---

# Task and Office usability implementation plan

## Overview

Make Office task details readable on phones and make the task list usable for triage.
Then align the regular task views, focus the workflow step editor, and simplify the reviewed Office settings.

The browser audit used Kandev at `17cba5371f82` and Itsaplan Community v1.14.0.
The Office task title measured 25 CSS pixels at a 393 px viewport.
Selecting Group by Priority left the Office list flat.
The published Itsaplan workflow editor is a visual reference. The shipped Community view provides a locked preview.

## Scope

### In scope

- Office task detail, list and board, regular Kanban and Tasks, and workflow settings.
- Office Preferences, Routing, routine detail, project detail, and agent configuration.
- Changes to the relevant public instructions and labels.
- Matched desktop and phone screenshots, reviewer setup, and deep links in the PR.

### Out of scope

- Data model, execution engine, permission, scheduling, and provider contract changes.
- New view sharing, custom fields, or agent delegation.
- A new hosted deployment system or an expanded task tracking scope.

## Requirements and ownership

- [Office task browsing and details](../../specs/office/requirements/task-workspace.md) owns task grouping, Office detail, and review state presentation.
- [Human Done](../../specs/office/requirements/human-done-final-step.md) defines the completion outcomes for desktop Board moves, phone Board moves, and the task status picker.
- [Board and list controls](../../specs/ui/requirements/task-view-controls.md) owns reusable view controls and regular card presentation.
- [Workflow settings layout](../../specs/ui/requirements/workflow-step-editor-layout.md) owns how operators edit an existing workflow.
- [Office settings layout](../../specs/office/requirements/settings-layout.md) owns how operators find specific Office settings.

The designs reuse existing task, view, draft, permissions, and move contracts.
The initiative has no new architecture decision that changes those contracts.
The work orders preserve the distinction between changing a view and changing a task.

## Technical approach

1. Split Office task data from page composition. Keep the wide detail pane and the phone detail page on one data and action path.
2. Share a small toolbar composition around existing query and navigation owners. Keep regular and Office state in their current stores.
3. Use filtered Office data to group the list. Reuse Office task pickers and the standard creation path.
4. Give the ordered workflow steps a focused editor. Keep the settings save provider and current sync status.
5. Improve each Office settings route with the shared settings groups and rows. Keep its current write and authorization boundaries.
6. Deliver one reviewer scenario and the PR evidence after all product work orders pass.

Use the existing design tokens and components in `DESIGN.md`.
Use localized labels and validate all supported locales with the current catalog tools.
Keep one scroll region in each phone surface. Use safe-area padding and touch targets from the existing mobile primitives.

## ASCII UI preview

The order of controls, heading hierarchy, and phone presentation are required.
Names and sample values are illustrative. The browser checks in each work order verify structure and user actions.

### UI-01 Office task detail

Open this view from Office Tasks or a canonical task link.
On the current phone view, the properties rail leaves little width for the task.
The new layout puts the task first, with navigation and the current review action in reach.

```text
Wide desktop from Tasks
Tasks                          | Task ID              [Open full] [...]
-------------------------------+--------------------------------------
Review access rules            | Send incident updates to subscribers
Send incident updates          | Review pending       [Properties]
                               | Description
                               | Subtasks (2)
                               | Activity         [Agent run]

Phone detail
[Back to Tasks]             [...]
Send incident updates
Review pending      [Properties]
Description
Subtasks (2)
Activity            [Agent run]

Properties sheet
Status            Review pending
Priority                    High
Assignee                  Morgan
Project            Status portal
```

In the full desktop detail, the title starts the brief and status is in the right rail.
On phones, the task body and properties sheet each scroll within their own surface.
See `AC-OFFICE-TASK-WORKSPACE-001.1` through `001.6`.

### UI-02 Regular Board and List

Open this view from regular workspace Home or Tasks. The current card titles clip after one line.
The new layout uses one task toolbar and legible cards. The mobile toolbar opens the existing menu sheet.

```text
Desktop
Tasks [Board icon | List icon] [Search_______] [Filter icon] [Display icon]
Backlog 2               In progress 2       Review 1
+--------------------+  +----------------+
| Add incident       |  | Update email   |
| filters by service |  | templates      |
+--------------------+  +----------------+

Phone
Tasks     [Search]    [View settings]
[Backlog 2 v]
Add incident filters by service
```

Show the active view and scope in the toolbar or sheet. The board keeps its own scroll region.
See `AC-UI-TASK-VIEW-CONTROLS-001.1` through `001.5` and `002.1` through `002.4`.

### UI-03 Office task list and board

Open this view from Office Tasks. Tinted group headers contain the collapse and Add actions.
Wide lists align the task properties in columns and display labels as outlined chips.

```text
Desktop
Tasks [Search_______] [New task] [Board icon | List icon] [Filter icon] [Display icon]
Title                          Priority    Project         Labels
v High (2 loaded)                                                  [+]
  Send incident updates        High        Status portal   [customer-facing]
  Review access rules          High        Status portal
> Medium (3 loaded)
[Load more]

Phone
[Search tasks_____________________] [+] [View settings icon]
v High (2)                                      [+]
  Send incident updates              [Properties icon]
  In Review
Board: [In review 2 v] then its cards
```

On phones, the settings sheet owns filters and grouping. A row tap opens detail.
See `AC-OFFICE-TASK-WORKSPACE-002.1` through `002.8`.

### UI-04 Workflow settings

Open Development from workspace Workflows. The step cards show the workflow order.
Selecting a card opens that step's settings.

```text
Desktop
Workflows              [Add workflow] [...]
Development  Backlog > Work > Review > Done
--------------------------------------------
 [Backlog]──[Work]──[Review]──[Done] | Review
View tasks                     | Agent         [Reviewer v]
                               | Instructions  [           ]
                               | Transitions
                               | After turn    [Move to Done]
                               | Advanced      [Show]

Phone workflow
Development                    [...]
Backlog                       >
Work                          >
Review                        >
Done                          >

Phone editor
[Back] Review
Agent                      [Reviewer]
Instructions               [        ]
Transitions
Advanced
[Save changes]
```

The focused phone editor owns its scroll region. The existing settings save state follows the selected workflow.
See `AC-UI-WORKFLOW-STEP-EDITOR-LAYOUT-001.1` through `001.6`.

### UI-05 Office Preferences and Routing

Open Office Preferences or Routing. One heading marks each group.

```text
Preferences
General
Approvals
Recovery
Configuration and sync
  Local files                [Sync]
  Repository sync            [Open]
  Export                     [Export]

Routing
  Default tier               [Balanced]
  Automatic fallback         [Off]
  Provider order              [...]
  Role and event overrides   [Open]
```

Phone uses one column. The full override form has one scroll region and its current save actions.
See `AC-OFFICE-SETTINGS-LAYOUT-001.1` through `001.3`.

### UI-06 Office routine detail

Open a scheduled or unscheduled routine from Office Routines.
On the current phone view, the missed-run policy clips in the two-column form.

```text
Review open incidents     [Run now] [Save]
Morgan | Enabled | Weekdays at 09:00 UTC
Next run: Monday at 09:00 UTC

When it runs
  Schedule
  Time zone
Run behavior
  If a run is already active
    [Skip if active                      v]
  If a run was missed
    [Summarize missed runs               v]
```

On phones, each label and its control share one full-width row or stack.
See `AC-OFFICE-SETTINGS-LAYOUT-002.1` through `002.3`.

### UI-07 Office project and agent

Open an Office project or an agent's Configuration page.
The order applies at each viewport. On phones the fields stack.

```text
Status portal                            [...]
Tasks (7)
  Send incident updates                    >
  Review access rules                      >
Repositories
Executor

Morgan / Configuration
Identity
Execution
Can do                     [Permissions]
```

Project tasks are the first content group. Readable capability information remains available in the agent settings.
See `AC-OFFICE-SETTINGS-LAYOUT-003.1` through `003.3`.

## Tests

On a fresh checkout, install the workspace dependencies and the Chromium browser before the first work order.

```bash
pnpm --dir apps install --frozen-lockfile
pnpm --dir apps/web exec playwright install --with-deps chromium
```

The Office group projection needs an isolated test for hierarchy, counts, and missing parents.
Navigation and workflow tests cover the existing view preferences and settings draft ownership.
Reuse current property and settings tests for permission and save behavior.

## E2E tests

| Work order | Desktop flow | Phone flow |
| --- | --- | --- |
| 01 | Open and close task detail from Tasks. Open the full task. | Read a task, change a property in the sheet, and return. |
| 02 | Keep scope across Board and List. Change card details. | Use the view menu and keep search usable. |
| 03 | Group, edit, filter, and add an Office task. | Use the Office view sheet, grouped rows, and a focused board status. |
| 04 | Edit a step, retain its draft, and open task history. | Open a step, edit it, return, and save. |
| 05 | Open Preferences and Routing. Edit and save through the right control. | Open the override controls and save. Check containment. |
| 06 | Read the schedule state and save a routine policy. | Read the complete selected policy and save it. |
| 07 | Open project tasks and agent permissions from the revised pages. | Reach the project and agent settings from their existing navigation. |

Use the exact specs and commands in each work order. The capture work order records the frame, route, and source revision for each result.

## Work orders

1. [Office task detail](task-01-office-task-detail.md)
2. [Regular Board and List](task-02-regular-task-views.md)
3. [Office task list and board](task-03-office-task-views.md)
4. [Workflow step editor](task-04-workflow-step-editor.md)
5. [Office Preferences and Routing](task-05-office-workspace-settings.md)
6. [Office routine editor](task-06-office-routine-editor.md)
7. [Office project and agent](task-07-office-project-agent.md)
8. [Reviewer evidence and documentation](task-08-pr-review-evidence.md)

Follow the dependencies in each work order. Task 03 uses the detail and toolbar integrations from 01 and 02.
The primary session coordinates implementation, verification, and publication. Record the baseline early and verify the candidate after the product checks pass.

## Reviewer evidence

Capture before from the PR base and after from the candidate revision.
Use clean builds, the same fictional workspace data, theme, viewport, and interaction state.
Record both revisions and the seed identity in the PR.

Use the existing hosted preview when it serves the candidate and the linked data.
The current preview deploy starts with a fresh database and the production profile disables Office by default.
Provide a local seed command and direct URLs for its exact records, including Office.
Check every PR deep link by opening it and checking for its expected task or setting.
See [capture and publication steps](task-08-pr-review-evidence.md).

## Verification results

The web build, typecheck, lint, localization, and 229 targeted unit tests passed.
Managed Playwright passed 153 desktop and 62 phone cases, including the targeted reruns.
The specification and public documentation checks passed. The PR documentation validator accepted all eight work orders.
The review follow-up passed 54 targeted unit tests, 48 desktop browser cases, and 41 phone browser cases.
The compact-list follow-up passed 20 targeted unit tests, 36 desktop browser cases, and 22 phone browser cases.
After bringing in workspace view preferences from main, 34 focused unit tests passed. A fresh phone browser restored the saved project filter from the server.
The grouped table, title-first task detail, and step editor refinements passed 80 focused unit tests, 84 desktop browser cases, and 21 phone browser cases.
The screenshot pairs and reviewer links are recorded in work order 08 and the PR.

## Risks

- Group counts can mislead while Office results have more pages. The list identifies loaded scope.
- An inline change can move a focused row to another group. Use a predictable focus target.
- View changes can lose scope or reload drafts. Test Back, reload, and viewport changes.
- Preview deploys can replace sample records. Use verified URLs for the active deployment and keep local reproduction available.
