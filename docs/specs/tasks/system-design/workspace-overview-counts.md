---
status: current
system: tasks
created: 2026-12-04
requirements:
  - REQ-TASKS-WORKSPACE-RUNNING-COUNTS-001
  - REQ-TASKS-WORKSPACE-OVERVIEW-COUNTS-001
---

# Workspace Overview Counts System Design

## Purpose and boundaries

The task system owns the read because it projects recorded task and session state.
Core workspace authorization supplies the set of workspaces. Office supplies its
own optional aggregate. The existing Workspace overview design owns the picker.
This read supplies waiting-input counts for the picker in #5682.
[Integrated Control design](../../ui/system-design/integrated-control-navigation.md)

## Requirement mapping

| Acceptance criteria | Design section |
| --- | --- |
| `.1`, `.6` | [Entry points](#entry-points) |
| `.2` | [Workspace access](#workspace-access) |
| `.3`, `.4` | [Count query](#count-query) |
| `.4`, `.5` | [Result and recovery](#result-and-recovery) |
| `AC-TASKS-WORKSPACE-RUNNING-COUNTS-001.5` | [Tasks heading presentation](#tasks-heading-presentation) |

## Entry points

Register `GET /api/v1/workspaces/overview/counts` alongside the ordinary workspace
routes in `internal/task/handlers`. The `backendapp` route assembly registers it
when `features.integratedControl` is enabled. Both values of `features.office`
use the same handler. When Integrated Control is disabled, the route returns 404.
The handler uses the normal workspace HTTP authentication. When authentication
is enabled, it requires a browser session cookie. It refuses requests with an
`Authorization` header in both modes. Auth-disabled local installs use the
synthetic identity supplied by the normal HTTP middleware. Count responses use
`Cache-Control: no-store`.

The handler delegates to the task service. The service owns workspace selection,
the count read, and partial results. The task repository executes the grouped
read through its read pool. The route has no WebSocket or agent entry point.

## Workspace access

Use the workspace reach resolver behind `ListWorkspaces` and pass the current
request identity. Resolve supplied organization, membership, and inherited roles
through the same policy as ordinary workspace reads. Reuse the set returned by
that resolver for both the display rows and the query. The endpoint accepts no
workspace IDs or organization selector from the client.

The new read requires a complete workspace access result. Expose errors from the
shared resolver to this caller. The ordinary workspace list keeps its existing
fail-closed behavior. Return HTTP 503 with a generic reason on resolution error.
An empty successful access result produces an empty `workspaces` array.

## Count query

Count eligible tasks once through their recorded primary session. Select the
latest primary by start time and use descending session ID to break ties.
Use the existing task visibility predicate for automation-run tasks. Exclude
archived, ephemeral, and terminal tasks. Terminal states are `COMPLETED`,
`FAILED`, and `CANCELLED`.

The service sends disjoint batches of up to 400 workspace IDs to the repository.
Each batch uses one grouped query. The service executes one batch at a time.
Bind each ID through the task repository's SQL adapter. The whole read shares
a 10-second deadline and the HTTP request's cancellation signal. The read uses
the existing schema and does not create stored counters. The same query reads
`wip_waiting_tasks` for each workspace as defined in the
[task wait-reason design](control-wait-reasons.md).

## Result and recovery

Successful HTTP responses contain `workspaces`, sorted by display name and ID,
and a Boolean `partial`. Each workspace row contains `workspace_id`, `name`, and
`status`. Status is `ready` or `unavailable`. A ready row includes the integer
`waiting_input_tasks` and `wip_waiting_tasks`, including zero. An unavailable
row omits both counts.

If the count query for a batch fails, mark that batch unavailable and keep valid
results from other batches. If the read deadline expires, mark any unresolved
rows unavailable. The service marks the response `partial` when any row is
unavailable. Cancellation of the HTTP request stops the read.

The Workspace overview picker in #5682 consumes this response with one request
per refresh. It totals ready rows. If no row is ready, it shows Unknown. It shows
Partial for an incomplete overview. The total links to the Needs-you Inbox only
when `features.needsYouInbox` is on; otherwise it is plain text. If access
resolution fails, it shows Partial and Unknown without workspace rows. The account scope and request revision guard
publication so that older responses cannot replace a newer visible set.

The existing picker entry stays the same on desktop and phone. On phone, the
overview uses the shared navigation sheet and a single vertical scroll region.
Task links and recorded reasons come from the separate #5636 read. That read must
share the ordinary task boundary and use batching or a fixed concurrency limit
before it feeds Workspace overview.

## Related decisions

- [Task-owned Workspace overview counts](../../../decisions/2026-12-04-task-owned-workspace-overview-counts.md)
- [Office workspace overview](../../office/system-design/workspace-overview.md)

## Running task counts in navigation

Expose a separate browser-only GET /api/v1/workspaces/running-task-counts through the ordinary route assembly. Reuse the overview browser authorization middleware, complete workspace access resolver, batched reads, deadline and no-store response. Keep waiting-count routes gated by Integrated Control. Return workspace_id, status and running_tasks for ready rows. Do not send task identities.

Group tasks by accessible workspace ID with an EXISTS subquery on task_sessions.task_id and RUNNING state. Apply the ordinary navigation visibility scope for archived, ephemeral and automation-origin tasks. A second running session leaves the count unchanged. A missing group in a successful batch yields zero.

One shell-level reader fetches the authorized count snapshot. Reuse the existing task.status_summary.updated handler: its payload identifies the workspace and its has_running_session flag already includes secondary sessions. Compare the incoming flag with the previous accepted summary before replacing it. An unchanged flag or stale revision requires no count read. For a first observation with unknown prior running state, reconcile conservatively. Count-affecting task creation, removal, archive, transfer and access changes also invalidate the snapshot.

With the switcher closed, refresh for the selected workspace. Defer background-only changes until the switcher opens or that workspace becomes active, then refresh once. While the switcher is open, coalesce relevant changes across rows. Allow one read in flight and one trailing refresh. Refresh on reconnect and visibility regain. The counter adds no WebSocket event or session subscription. Raw session metadata updates and idle time cause zero count reads.

Clear the snapshot on access changes and reject stale responses from an earlier scope. Select the row keyed by the active workspace ID, including immediately after switching. Use its count and availability even if another row is unavailable. Hide the badge when there is no selection.

Render the selected workspace’s count beside the Tasks heading on desktop and phone wherever that heading is visible. Give the badge tabular digits and a localized accessible description that names that workspace. In the open switcher, append each count after the existing type badge. Retain the type icon, name, Active marker, Kanban or Office label, separator and feature-dependent workspace creation actions. The closed trigger keeps its full name slot and chevron. Preserve row selection, active badges, keyboard focus, touch targets and the phone sheet scroll owner. Use a placeholder in reserved count space during unknown states. The empty picker retains its existing empty message. Keep IconActivity in the workspace picker and reuse the existing tooltip primitive. Localize singular, plural and unknown descriptions. Associate the description with the Tasks control or focused menu item so the icon introduces no nested action and keyboard users get the same explanation.

### Tasks heading presentation

For AC-TASKS-WORKSPACE-RUNNING-COUNTS-001.1 and .4 through .5, pass a heading
variant to `WorkspaceRunningTaskCountBadge` from `TasksSection` and the phone
`InlineTaskHeader`. Keep the existing default for workspace rows.
Use the selected row's ready state to distinguish a hidden zero from the
existing unknown dash. Keep the localized description on the owning control.

For positive values, center a 6px amber dot and tabular digits inline.
In Figtree at the heading's 11px size, the numeral line box already aligns to
the dot without an optical offset; re-check the rendered heading if its font
or size changes. Keep the core opaque and center the decorative halo in its
14px slot. Set the `workspace-running-task-count-halo` animation in
`apps/web/app/globals.css` under `prefers-reduced-motion: no-preference`.
Use a 1.6-second ease-in-out cycle. At its start and end, the halo is 9px wide
at 20% opacity. Halfway through, it is 13.5px wide at 60% opacity. Apply scale
and opacity to the halo so the pulse fits the slot and the count and controls
hold their positions. The halo's base opacity of zero leaves the stationary
core visible in reduced-motion mode.
