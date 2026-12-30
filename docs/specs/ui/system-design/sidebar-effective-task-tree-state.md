---
status: current
system: ui
requirements:
  - REQ-UI-SIDEBAR-EFFECTIVE-TASK-TREE-STATE-001
  - REQ-UI-SIDEBAR-EFFECTIVE-TASK-TREE-STATE-002
  - REQ-UI-SIDEBAR-EFFECTIVE-TASK-TREE-STATE-003
---

# Sidebar Effective Task Tree State System Design

## Purpose and boundaries

The task system publishes authoritative task and session states. The UI derives one effective
state for sidebar placement because a parent and its nested descendants render as one tree under
one group heading.

Placement changes no backend API, persisted task state, saved sidebar-view schema, or row status.
The [group activity cue](#group-activity-cue) adds one derived page field and one row presentation. It complements the task system's
[runtime state publication order](../../tasks/system-design/runtime-state-publication-order.md).

## Requirement mapping

| Requirement | Design sections |
| --- | --- |
| `REQ-UI-SIDEBAR-EFFECTIVE-TASK-TREE-STATE-001` | [Effective-state resolution](#effective-state-resolution), [Shared grouping and sorting](#shared-grouping-and-sorting), [Responsive behavior](#responsive-behavior), [Tests](#tests) |
| `REQ-UI-SIDEBAR-EFFECTIVE-TASK-TREE-STATE-002` | [Group activity cue](#group-activity-cue) |
| `REQ-UI-SIDEBAR-EFFECTIVE-TASK-TREE-STATE-003` | [Background priority](#background-priority) |

## Components and responsibilities

- `TaskSwitcherItem` carries each task's persisted task state, projected session state, and parent
  identity without adding an aggregate-state field.
- `separateSubtasks` builds the included parent-to-children map after sidebar filters run.
- The pure resolver in `effective-task-tree-state.ts` builds an iterative, memoized aggregate for
  each included task and returns its effective group identity and sort bucket.
- `applySort` and `applyGroup` consume the same resolved value so their state semantics cannot
  diverge.
- `TaskSwitcher` and `SessionTaskSwitcherSheet` render the shared grouped result on desktop and
  mobile while each row continues to render its own status.

## Effective-state resolution

The resolver traverses every included descendant, not only direct children. It builds the reachable
task graph once, then resolves each task's aggregate with an iterative postorder walk. Memoized
aggregates keep shared descendants linear in the number of tasks and edges. An active-path set
prevents malformed parent cycles from scheduling an unbounded walk.

Resolution follows these rules:

1. If any included member has an in-progress task state or a running session classification, the
   tree resolves to `IN_PROGRESS`.
2. Otherwise, if an included member is scheduling, the tree resolves to `SCHEDULING`.
3. Otherwise, the resolver keeps the existing non-active state priority, except that it cannot
   select `COMPLETED` while any included member is not completed. Failed or cancelled members
   therefore remain visible in their existing attention state instead of being hidden by a
   completed ancestor.
4. A tree resolves to `COMPLETED` only when every included member has persisted state
   `COMPLETED`.

A member with a running session but a temporarily absent task state resolves the tree to
`IN_PROGRESS`. This is a display-only recovery for an incomplete projection; it does not write or
synthesize persisted task state.

Filtering runs before tree resolution. A descendant that is absent from the filtered task list is
not part of the included tree and cannot move its visible ancestor between groups.

## Shared grouping and sorting

The resolver returns both the state-group key and the action bucket needed by state sorting.
`applyView` computes this value from the filtered tree map and reuses it for root sorting and state
group creation. The resolver's action-bucket ordering and state-group ordering remain private to
the state module so the two consumers cannot drift.

The resolver uses `STATE_BUCKET_ORDER` only to select among non-active candidates.
The Status comparator uses the separate activity rank so background work can
change sort position without changing the state group.

Row components continue to receive the original `TaskSwitcherItem`. They do not receive or render
the effective tree state as the row's own state. The group activity cue uses a separate count.

## Background priority

UI owns Status ordering across saved views. Runtime owns the activity signals.
Refine the effective state only for the `state` comparator under the
[sort chain contract](../../../decisions/2026-10-06-composable-sidebar-sort-rules.md).
Preserve [Running](../../../decisions/2026-10-07-task-wide-running-sidebar-rank.md),
group keys, filter buckets, pinned sections and explicit sibling overrides.

For each included member use the activity precedence of `TaskStateIcon`:
generating wins, then explicit background or parked background work, then ordinary
state. Preserve higher-priority input prompts. A purple member can still have a
RUNNING session or IN_PROGRESS state. Suppress that member's generic active
fallback when computing sort priority. Track whether any other member is active
or scheduling and whether any member is background-only. Reduce these flags
along the existing filtered tree walk. In ascending order use review (0),
background (1), active (2), backlog (3). Use the existing effective bucket for
trees without activity overrides. Reverse only this comparison for descending.
Return equality within a rank so later rules and existing final ties still apply.

**Local evaluation.** Carry foreground activity and the parked flag from canonical
task and summary data through `sidebar-local-projection.ts`, matching
`buildSidebarItem`. Compute the sort rank in `effective-task-tree-state.ts`
and expose it through `stateSortRank` to both `compareLocalRule` and
`compareSortState`, including single rows. Keep the existing cycle guard and linear traversal.

**Server evaluation.** A late DTO enrichment cannot influence page membership.
For Status queries in `QuerySidebarTaskPage`, supply a server-only sparse snapshot
of current activity overrides from the existing runtime projection owners.
Copy active entries under their existing synchronization, release locks before SQL,
and restrict matches to authorized filtered task IDs. Ignore any client override.
Bind the parked IDs as one JSON array and use SQLite `json_each` or PostgreSQL
`jsonb_array_elements_text` for membership. Combine with authoritative summary activity
using the same precedence as the row projection. Carry member flags through
`sidebarStateCTEs` and aggregate before window ranking in both page paths.
Keep group calculation independent. Do not fetch every task, inspect sessions
per row, persist transient flags or expose extra data to the client.

**Refresh.** Use accepted summary and parked epoch/revision changes to invalidate
affected Status pages, including changes outside the loaded window. Recompute
covered lists and refresh the current page through existing cache invalidation
and generation checks. A prompt can mask background work. When a prompt appears
or clears and the task is no longer resident, refresh even if only its summary
is available. Keep selection by ID. Missing signals fall
back to ordinary state. Reconnect restores authoritative projections. Reuse
existing retry and stale-response handling. Check shared fixtures and the
[background ordering plan](../../../plans/sidebar-background-order/plan.md)
for parity, live demotion and cross-page promotion.

## Group activity cue

**Data.** The sidebar receives bounded pages, and collapsed descendants are absent, so rows cannot
derive this value. Each task page entry gains `running_subtask_count`, beside `subtask_count`: the
number of included descendants, excluding the row itself, with a running session. The server counts
them in the existing `page_subtask_walk` using `sidebarRunningFlagExpression`. This keeps filtering,
cycle handling, and the legacy session fallback identical to running-first sorting. Evaluate the
flag once per distinct walked task. The HTTP page and the boot payload both carry the field.

The local page evaluator computes the same count when the covered task scope includes running
state. Use a valid summary flag first, preserve the normal server query when that authority is
missing, and reuse its session fallback. Keep known false distinct from missing data. The shared
conformance fixture covers both paths. Phone facet grouping recomputes the count for every row in
each section, including intermediate parents. When descendants are collapsed or on another page,
it keeps the authoritative count available for that row.

**Refresh.** A summary change that alters the running flag already refreshes the page query. Reuse
that path; add no polling or event. Counts converge on the normal refresh cadence.

**Presentation.** `TaskStateIcon` accepts `runningSubtaskCount`. After existing precedence resolves
to the ready, turn-finished, workflow-complete, or backlog icon, a positive count selects
`GroupWorkingTaskIcon`: a `CompositorSpin` with a yellow `IconCircleDashed` and
`[animation-duration:3s]`, plus a static green check path on the same 24-unit grid. Backlog omits
the check. The icon keeps the 14 px box and offset. `CompositorSpin` supplies visibility pausing
and reduced motion. Failed and cancelled parents show a check today, so they receive the ring too;
their labels still say failed or cancelled.

The tooltip and accessible label combine the existing state label with a pluralized count.
Only sidebar rows pass the count, so other `TaskStateIcon` consumers are unchanged.

Alternatives rejected: the normal spinner hides that the parent is finished; a count beside the
total crowds narrow rows; deriving from rendered children fails when they are collapsed.

Delivered by the [sidebar group activity plan](../../../plans/sidebar-group-activity/plan.md).

## Responsive behavior

Desktop `TaskSwitcher` and mobile `SessionTaskSwitcherSheet` already consume the same `applyView`
result. The change alters shared state normalization only. It does not change composition,
navigation, scrolling, safe-area handling, pointer behavior, or touch targets.

The nearest mobile exemplar is `SessionTaskSwitcherSheet`. Existing mobile subtask coverage proves
that nested rows consume the shared task-tree model. New mobile-specific Playwright coverage is not
required for this state-only correction.

## Tests

`apply-view-effective-state.test.ts` covers completed, review, waiting-for-input, and missing-state
parents with running descendants. It also covers nested descendants, completion gating, filtering,
agreement between state sorting and grouping, and linear child-map lookups for a deep chain.

`sidebar-subtask-state-sort.spec.ts` seeds a completed parent with an in-progress child and asserts
through the rendered sidebar that the whole tree is under the `IN_PROGRESS` group. The existing
mobile sidebar subtask tests continue to cover the shared tree-rendering path.

## Failure and recovery

An absent descendant projection cannot contribute to the included tree. The next authoritative
snapshot or task event recomputes `displayTasks`, and `applyView` derives the new effective state
without a separate cache or retry path.

## Persistence

The effective state is computed during rendering and is never persisted. Existing group-collapse
keys and saved view settings remain unchanged.

## Security

The resolver uses only task and session state already available to the current sidebar. It adds no
data source, permission, or trust boundary.

## Planned sidebar query

[Sidebar task browsing](sidebar-archived-filter.md) proposes server evaluation of these
semantics for bounded pages in every sidebar view. Non-sidebar consumers keep their existing path.
A sidebar consumer must not derive complete-tree values from a partial page.
