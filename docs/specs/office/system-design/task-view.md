---
status: current
system: office
requirements:
  - REQ-OFFICE-TASK-VIEW-001
---

# Office task view preferences

For AC-OFFICE-TASK-VIEW-001.1, partition tasks by stable property ID before building each
filtered, sorted tree. Preserve same-group nesting. A child in a different
group joins the sorted roots of its own section. Resolve names using Office metadata,
workspace project and agent selectors, and loaded parent titles. An unresolved
reference has an Unknown heading. Tasks without an assignment share a
separate heading. Status and priority sections follow the Office metadata order.
Other sections follow their heading order. Hide empty groups and
show the existing empty state once. Keep board workflow columns and drag
semantics; expose the grouping control in list mode and restore it on return.

For AC-OFFICE-TASK-VIEW-001.2, bind a single project choice to the existing projectIds
field. Send the ID through the existing paginated project query. Reuse
the workspace project selector. Search results still pass through the active
project predicate.

For AC-OFFICE-TASK-VIEW-001.3, the backend owns the saved filters. The existing
user-settings PATCH applies each supplied filter field to one authorized workspace.
Boot data, HTTP settings responses, and settings events carry the saved filters.
An empty saved entry records an explicit clear. The browser can import the old
filter record while the backend entry is absent. The backend checks absence inside
the settings write so an older browser cannot replace a saved choice.

The browser stores the sort, group, view mode, and nesting choice in a versioned
workspace record. The page reads these choices before its first task request.
Search text, query results, and pagination stay in memory.
The page prompts the user to select a workspace when none is active. It shows a
loading message while it reads that workspace's preferences.

For AC-OFFICE-TASK-VIEW-001.4, page requests carry the workspace, query, and
first-page request identity. A load-more response applies only to the same
accepted first page. A late refresh cannot replace a newer first page.

For AC-OFFICE-TASK-VIEW-001.5, phones open a drawer from a touch-sized Filter
button. The drawer uses the same filter fields as the desktop popover and has
one scroll area. The Office page remains the scroll owner for the task list.
