---
status: current
system: office
requirements:
  - REQ-OFFICE-TASK-WORKSPACE-001
  - REQ-OFFICE-TASK-WORKSPACE-002
---

# Office task browsing and details

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| `REQ-OFFICE-TASK-WORKSPACE-001` | [Task detail](#task-detail) |
| `REQ-OFFICE-TASK-WORKSPACE-002` | [Task list and board](#task-list-and-board) |

## Task detail

`useIssueData` and `useTaskOptimisticHelpers` in the Office task route remain the task data and edit owners.
Extract the shared detail content for the selected task from the route wrapper.
Render one simple task body at a time. Use `OfficeSimplePane`, `TaskProperties`, and `ChatActivityTabs` for the shared controls.
Place one editable title at the start of the body. The shell uses the task identifier when available. Put identifier copy and hold indicators near the title.

Use the status control in the full desktop Properties rail. Put compact status and the Properties action near the title on phones and in the task preview. Keep pending decisions visible and preserve the separate execution indicator.
Keep the blocker-aware subtask stepper as the subtask list when it applies.
Move secondary tree commands into the task menu and use their existing confirmations.
Preserve the visible workspace pause control.
`TaskDocuments` exposes its existing add action. Show the related-task block when the service has related tasks to show.
Existing comment run links and session links supply activity destinations. A missing or unreadable run gets the current unavailable treatment.

A wide desktop Tasks view holds one selected task beside the list or board.
Each pane stays within its own width. The preview and full task page wrap long title and description text.
Keep that view mounted. If the task disappears or access is denied, show its existing recovery state and let the user close the detail.
Closing returns focus to the originating task. If that row is gone, focus the containing group or Tasks toolbar.
The full-page link uses the canonical task route. Closing a peek and leaving a direct task route retain their distinct navigation.

At narrow widths, navigate to the task page. Use the phone task layout and `MobilePickerSheet` as composition precedents.
Use one full-height content scroll region. Mount the properties in a bottom sheet with an internal scroll region and safe-area padding.
Use the same edit handlers in the rail and sheet. If the viewport changes, preserve local edits and avoid mounting a second mutation owner.
Restore focus to Properties after dismissal. A width change never submits a draft.

## Task list and board

`TasksList` owns the current query, filters, sort, and paged results. `usePaginatedTasks` and `useServerSearch` keep their read boundaries.
Apply the current workspace and query fence before grouping. Consume the same filtered records for Board and List.
Derive list groups from the task rows before group collapse. Count matching loaded tasks, including hidden descendants under a collapsed heading.
Retain Load more as the one route to the next page. Label counts as loaded when another page exists.

Use Office status and priority order for numeric group order. Sort named groups by label with stable identities for ties.
Use the [Office task view preferences](task-view.md) contract for grouping and persistence.
When nesting is on, place a child beneath its parent in the same group. A child in a different group or without a matching parent is a visible root.
Parent grouping uses the direct relationship and presents flat rows so it does not duplicate the tree.
When a referenced parent is unavailable, use an unavailable label without fetching unauthorized properties.
Use explicit Unassigned, No project, and No parent groups for records with absent values.
Key collapse state by workspace, field, and group identity.
Use the shared task list row and group headings. Put the group count beside its label and indent subtasks.
On wide lists, align the property headings and row fields. Show labels as outlined chips with colored dots. Keep the project arrow within its field.
Put the standard content gap after the Office Tasks toolbar in List and Board.

Use the standard task property pickers and Office update path for priority and project changes.
Keep the title and status readable in the list beside a preview and at phone widths.
Show the first label beside the status when one exists. Keep row edits available through a Properties popover on desktop and a touch-sized Properties button with a sheet on phones.
Keep the row's focus target after regrouping. Reuse its optimistic rollback and authoritative data refresh.
Opening Add task uses `NewTaskDialog`, the existing task submission, and valid group defaults.
Use defaults for a fresh draft and preserve an existing draft. Show required fields before submission.
The current form requires a project and handles attachments. Reuse its validation, backend eligibility checks, and start behavior.
If an active filter hides a new task, show a link in its success feedback.

`TaskBoard` keeps Office status columns and `useBoardDrag` keeps the move policy.
List nesting, group collapse, and viewport changes affect presentation. Board consumes matching task records independent of those row choices.
The phone renders one status at a time. Use `MobileColumnTabs` as the nearest shipped pattern and filter choices to current Office statuses.
Expose Move to in a visible task menu. Align touch and desktop moves with the same guarded operations.

## Related contracts

- [Office tasks](../requirements/tasks.md)
- [Office task update authority](task-organization.md)
- [Board and list controls](../../ui/system-design/task-view-controls.md)
- [Activity and run observation](../requirements/run-observation.md)
