---
status: current
system: tasks
requirements:
  - REQ-TASKS-RECENT-STATUS-001
---

# Recent task status system design

## Purpose and boundaries

The task system owns the status that the recent task switcher displays. The
[bounded task summary](../../platform/system-design/bounded-task-status-delivery.md)
supplies the runtime evidence. The switcher owns the display and visit order.

## Status sources

The switcher currently reads loaded sessions and the board's flat
`primarySessionState`. It can fall back to `sessionState` from local storage.
A background task can receive a new compact summary while all three values
remain unchanged.

Use `taskOverview.byId` for current task state. Compare its compact summary
with the matching workspace entry in `sidebarStatusSummaryByWorkspaceId`.
The workspace event handler can retain a summary for a task outside the
loaded overview. Use `pickFreshestStatusSummary` to compare revisions. A
loaded detail session cannot override the compact summary.

Explicit `has_running_session: true` confirms a running session, even when
the primary session waits. Explicit false clears Running. If the summary
reports no primary session, use the task state. A legacy summary without
the task-wide flag can confirm Running through its primary session state.
Use the flat primary session state only from a fresh task response without
a summary. Established badge labels and failure precedence still apply.

## Open and recovery

Open the dialog immediately from the shortcut or command palette. Resolve
the status in the controller's data hook. Reuse connected, current-workspace
projections for covered rows. Refresh uncovered rows, rows outside the
current workspace feed, and cached active session indicators on open. The
refresh uses the existing authorized `fetchTask` read, which returns an
enriched task snapshot. The recent list holds up to 12 tasks. Read each ID
at most once per opening, including rows added by another tab. A connection
recovery while open can run another refresh. Key the work by the open dialog,
task IDs, and context. Badge changes and keyboard cycling keep existing reads.

A row awaiting verification omits its status badge until a fresh response or
an accepted live update supplies status. One failed read leaves the other
rows usable. Reopen or reconnect to retry. Match the response to its task
and workspace context. A current authorized response can resolve an entry
whose old workspace is absent or outdated.

Apply newer live summaries while the menu stays open. Retain the newest
accepted summary for each visible row through cache eviction. Release it
when the row leaves the list or the opening ends. Reject an older response
when a newer summary revision already exists. Keep task state and summary
freshness independent. Use the existing task timestamp merge rules
for task fields. On close or context change, cancel outstanding reads and
ignore late responses. Never restore a removed row from a status response.
These reads do not load session detail or open session subscriptions.

## Persistence and presentation

Continue to read existing local-storage entries for visit order and display
metadata. Ignore their stored runtime status and stop writing runtime status
as visit history. A status refresh cannot change order, selection, or the
current task marker.

Keep the existing dialog and row interaction on every viewport. On phones,
open it from the Commands tab in task search. Both entry paths use the same
status model. A row without verified status still has its title and remains
selectable. Use the existing translated labels for verified badges.

## Requirement mapping

`REQ-TASKS-RECENT-STATUS-001` maps to the status sources, recovery, and
presentation defined above.

## Related decisions

- [Separate task summary and session stream traffic](../../../decisions/2026-08-01-separate-task-summary-session-stream-traffic.md)
- [Separate task activity from summary freshness](../../../decisions/2026-08-17-separate-task-activity-from-summary-freshness.md)
