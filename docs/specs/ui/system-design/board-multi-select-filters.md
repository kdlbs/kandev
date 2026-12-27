---
status: draft
system: ui
created: 2026-12-22
requirements:
  - REQ-UI-BOARD-MULTI-SELECT-FILTERS-001
  - REQ-UI-BOARD-MULTI-SELECT-FILTERS-002
  - REQ-UI-BOARD-MULTI-SELECT-FILTERS-003
  - REQ-UI-BOARD-MULTI-SELECT-FILTERS-004
owners:
  - kandev
---

# Board multi-select workflow and repository filters System Design

## Purpose and boundaries

Workflow becomes a persisted set (`workflow_filter_ids`) beside the existing
legacy scalar. Repository storage is already a set (`repository_ids`) and the
board projection already ORs repository IDs, so repository work is control,
summary and List-query only. The focused workflow (`workflows.activeId`) stays
a single value derived from the set, so the many consumers keyed on it
(`use-kanban-data`, headers, navigation, plugin context) are untouched.

## Requirement mapping

| Requirement | Mechanism |
| --- | --- |
| `REQ-UI-BOARD-MULTI-SELECT-FILTERS-001` | Settings contract, migration and store normalization |
| `REQ-UI-BOARD-MULTI-SELECT-FILTERS-002` | Checkbox sections and summary builder |
| `REQ-UI-BOARD-MULTI-SELECT-FILTERS-003` | Swimlane selection, reorder and demand |
| `REQ-UI-BOARD-MULTI-SELECT-FILTERS-004` | Repeated query parameters on the task-list endpoint |

## Settings contract (`-001`)

Backend (`apps/backend/internal/user`): add `WorkflowFilterIDs []string`
(`workflow_filter_ids`) to the settings model, DTO response and patch DTO (patch
is `*[]string`, nil means unchanged, pointer to empty means clear), service
request, and the settings catalog entry in
`internal/settingscatalog/defaults.go`.

- Normalization in the service: trim, drop empties, dedupe, sort ascending,
  then reject over 500 IDs or any ID over 128 bytes (`AC-...-001.5`), checked after
  trim, empty-drop and dedupe. This is a new function: the existing
  `normalizeWorkflowIDsWithAutoHideEmptySteps` (`service.go`) caps count and total
  bytes only and does not trim or drop empties, so it is a style reference, not
  reusable.
- Write rule (`.4`), checked in this order: if the patch carries `workflow_filter_ids`, set the
  selection and set `WorkflowFilterID` to the sole ID or `""`. Else if it
  carries only `workflow_filter_id`: when it equals the stored `WorkflowFilterID`
  leave the selection unchanged (older tab re-sending an unchanged value),
  otherwise set the selection to `[id]` or `[]`. A write whose `workspace_id`
  differs from the stored one and that carries no `workflow_filter_ids` sets the
  selection and `WorkflowFilterID` to empty even when it carries the legacy value (an
  older tab always sends both); this rule is evaluated before the legacy-only rule. If
  both are present and disagree, the selection wins. The pair therefore stays
  consistent after every write.
- Read rule (`.3`): when the stored selection is empty and the stored legacy
  value is nonempty, the response and boot payload expose `[legacy]`. Because
  every write keeps the pair consistent, "selection empty and legacy nonempty"
  can only come from a pre-upgrade row, so no one-time migration job or schema
  change is needed and the rule is idempotent. The legacy field is kept for
  rollback and for older web builds.
- Persistence and fan-out. Every place that lists settings fields by hand needs
  the new field: the stored JSON map and its decode struct in
  `user/store/sqlite.go` (both lists), `publishUserSettingsEvent` in
  `user/service/service.go` (the event carries the read-rule result), the
  controller/DTO, `settingscatalog/defaults.go`, and on the web
  `lib/ssr/user-settings.ts` and `lib/types/http-user-settings.ts`. The JSON
  payload column needs no schema change; a missing key decodes to an empty set.
- Boot payload: `mapUserSettingsState` in
  `backendapp/boot_state_routes.go` emits `workflowFilterIds` (after the read
  rule) and still emits `workflowId` (the legacy value). Server-side route
  hydration in `boot_state.go` and `boot_state_routes.go` that reads
  `Settings.WorkflowFilterID` as the active workflow uses the sole ID when the
  effective selection has exactly one element and none otherwise. The Tasks
  page boot query is separate and is specified under `List view`.

Web: `UserSettingsState` gains `workflowFilterIds: string[]`;
`workflowId` is retained as the derived single value (sole ID or null) so
unmigrated readers keep working. `use-user-display-settings.ts` carries the
set through `CommitPayload`, `buildNormalizedSettings` (dedupe, sort),
`isSettingsUnchanged` (order-insensitive compare), and
`buildSettingsUpdatePayload` (send `workflow_filter_ids` and the derived
`workflow_filter_id`). Add a prune hook beside `usePruneStaleRepositoryIds`
that drops IDs absent from the active workspace's loaded workflows. Workspace
change commits `workflowFilterIds: []` and `repositoryIds: []` exactly as
`onWorkspaceChange` clears them today.

Write path and concurrency (`.2`, `.7`): `persistSettingsPayload` today sends over
WebSocket, falls back to HTTP on failure and swallows a second failure, so it
cannot order writes. Replace it with ONE module-scoped save queue (not a per-mount
`useRef`, because `useUserDisplaySettings` is mounted in many components) that every
display-settings write uses: option toggles, sort, priority, column commits, prunes
and the `workflow.deleted` handler (a non-hook caller, so the queue is a plain
module with `enqueueSettingsSave()`). Each caller updates the store synchronously
first, then marks the queue dirty. At most one request is in flight; when it
settles, a dirty queue sends one more request built at send time from
`store.getState().userSettings` (so rapid changes coalesce and the payload is never
stale). Transport keeps today's WebSocket then HTTP fallback for that same payload
only; nothing older is ever resent after a newer state exists. A failed save is
dropped silently and leaves the store as is. The queue sends exactly the fields
`buildSettingsUpdatePayload` builds: `workspace_id`, `workflow_filter_ids` and
`workflow_filter_id`, `repository_ids`, `enable_preview_on_click`,
`tasks_list_show_details`, `kanban_hidden_step_ids`,
`workflow_ids_with_auto_hide_empty_steps`, `kanban_sort`,
`kanban_priority_filter_tokens`; the echo guard protects the same fields. The Tasks list sort and group (`tasks_list_sort`, `tasks_list_group`,
written by their own promise chain in `tasks-page-desktop-client.tsx`) stay outside
the queue and the guard, exactly as today. Serializing client requests cannot order
a WebSocket request that timed out client-side yet runs late on the server; that
single exposure is accepted (`001.7`) and converges at the next save, which carries
the full state. Toggle handlers and `commitSettings`
read the store at call time, never `userSettingsRef` (refreshed in an effect, stale
between two rapid commits).

Echo guard (`.2`): `lib/ws/handlers/users.ts` applies any newer-revision
`user.settings.updated` event, and a local commit does not advance the revision, so
the echo of an earlier save would reset a newer toggle. The queue exposes
`isSettingsSavePending()` (a save is in flight or dirty); the handler, and every
fetched-settings `hydrate` (`kanban-route.tsx`, `useRouteData` in `spa-routes.tsx`,
which accept an equal revision), skip applying only the fields the queue sends while
it is true (sidebar preferences already skip
under `syncPending`; thread views defer instead, which this does not copy). An event
skipped in the window is discarded, not replayed: the local device's next save is
later by definition and carries the full state, so the server converges to what this
device shows. Accepted consequence: a remote write that lands between this device's
save committing and its reply leaves this device showing its own value until its
next save or a reload. Events after the queue drains, including after a failed save
and including a delayed echo of an earlier save, apply normally (`001.2`: the
display then shows the persisted value). Cross-device races stay last-write-wins.

Prune (`.6`): the repository hook's `repositories.length === 0` guard is replaced
by the repository slice's per-workspace loaded flag
(`repositories.loadedByWorkspaceId[workspaceId]`), so an empty authoritative list
prunes. The store holds one `workflows.items`, filled without hidden workflows by the
Tasks and route-context boots and with them by `boot_state.go` and
`useEnsureWorkspaceWorkflows`, so a route proves nothing. Add a workflows-slice flag
`hiddenLoadedByWorkspaceId[workspaceId]` whose invariant is "the current
`workflows.items` for this workspace was fetched with hidden workflows included":
every write that replaces `items` sets it in the same update (true for a
hidden-inclusive fetch or boot payload, false for a visible-only one such as the
route-context fetch in `spa-routes.tsx` `useRouteData`); a failed fetch writes
nothing, so the last list and flag stand; the `workflow.created` and
`workflow.deleted` handlers patch `items` in place and preserve the flag. When the
flag is unset for the active workspace and no hidden-inclusive fetch is in flight the
ensure hook starts one (the trigger is the unset flag, not "not loaded"), so a board
reached from the Tasks page regains authority; its failure is recorded against its own
request, so a later visible-only success cannot hide it, and the List then shows the
failed state. The flag map holds one entry, the workspace `workflows.items` belongs to:
every write replacing `items` replaces the whole map, a workspace context reset clears
it, and a response for a workspace that is no longer active is dropped, so returning to
a workspace never revives an old `true`. A failed refresh keeps the last successful list
and flag, so the failed state shows only when no list ever loaded for the workspace. The workflow prune hook and the
List availability check (`004.6`) treat the workflow list as authoritative only when
that flag is true. Both prune hooks (workflows and repositories) take an `enabled` argument that is false on the
Tasks list page, so a persisted dead ID stays as the `004.6` unavailable state until
the user removes it; the deleted-event prune is unaffected. The `workflow.deleted`
handler in `lib/ws/handlers/workflows.ts` removes the deleted ID on every route. A prune is applied to the store when computed and then enqueued, so one computed on the
board before navigating to Tasks stands; none is computed on Tasks. A
prune is computed at call time from the current store selection as "remove exactly
these IDs", so it cannot overwrite a newer toggle in the same workspace, goes through
the save queue, and carries the workspace id it was computed for and is dropped if
the active workspace has since changed.

Workspace scoping (`.6`): `onWorkspaceChange` in `use-kanban-display-settings.ts` has
no caller, and `use-select-workspace.ts` (sidebar), deep links and route hydration set
the active workspace without writing settings, so the clear cannot live in a handler.
`useUserDisplaySettings` gets one effect: once settings are loaded and the stored
`workspaceId` is nonempty and differs from the active workspace, commit the active
workspace with `workflowFilterIds: []` and `repositoryIds: []` (the existing adoption
of the stored workspace on mount and the first write of an empty stored workspace keep
their behaviour and do not clear). A selector `scopedSelection(settings,
activeWorkspaceId)` returns empty while the stored workspace differs from the active
one, and every reader of the two selections (board, summary, List, boot) goes through
it, so a dead selection never flashes before the commit lands. The Tasks page boot
treats persisted selections as empty when the stored workspace differs from the boot
workspace.

Effective selection and focus (`.9`, `003.1`, `003.2`): a pure helper
`effectiveWorkflowSelection(routeWorkflowId, persistedIds, workspaceWorkflowIds | undefined)`
returns the route ID as `[id]` when workflow metadata is not loaded
(`undefined`) or the ID names a workspace workflow, otherwise the persisted IDs.
It does not drop persisted IDs that lack an option: a second pure helper
`resolveSelection(ids, optionIds | undefined)` returns `ids` unchanged when the list
is not authoritative (not loaded, failed, or for workflows the hidden flag unset)
and `ids ∩ optionIds` otherwise, and an empty result is treated as empty. Lanes
(`selectWorkflowSwimlanes`), demand, the one-versus-two-or-more tests (`canSort`,
`focused`, `shouldHideHeaders`), focus, URL and board filtering use the resolved
set; the summary, the controls' checked state and persistence use the raw set
(`002.4`). The same helper resolves repositories for board matching. Toggle and clear handlers compute the next set from the RAW effective selection
(the route override when present, else the persisted set), so an unresolved ID is
kept until pruned. Board repository matching (`lib/kanban/filters.ts`, which today
intersects the selection with the known repositories and so admits every task
before the list loads) reads the resolved set, which is the given IDs while the list
is unloaded. A route override is a `workflowId` parameter the app did not write: every URL written
by the selection rewrite (a toggle or an automatic change, both replacing the entry) carries
`history.state.workflowSelectionUrl = true`, which survives reload, and a parameter on
an entry without it is the override; a parameter on a marked entry, or one ignored as
invalid, is not, so an automatic change then rewrites the URL (removing the parameter
for any other selection). The route override is display-only: a non-workflow commit sends the stored workflow set
unchanged; a workflow change commits and then rewrites the URL (`003.8`). `kanban-board.tsx`'s
`resolveDesiredWorkflowId` is fed the sole resolved ID (or none) so
`setActiveWorkflow` keeps its single-value contract. Focus is a function of the
resolved effective selection and is recomputed whenever the persisted set changes
from any source (`003.8`): with exactly one resolved ID the `workflows.activeId`
websocket fallbacks (next workflow on delete, first visible when the active one
becomes hidden) must not move it, with two or more it is null, and with an empty
resolved selection today's fallbacks apply unchanged. Route hydration
(`kanban-route.tsx`, `kanban-route-hydration.ts`, `mapUserSettingsStateWithWorkflow`)
stops writing the route workflow into `userSettings.workflowId`; the override lives
only in the effective-selection helper, so no save or compare can leak it. A
user-initiated toggle or All row ends an override and rewrites the URL with
`replaceState`, as an automatic change does; a navigator choice ends it through
today's `replaceTaskOverviewHistory`, which pushes a new entry. An automatic change
(prune, deleted event, another device's update) goes through the same focus rule
but, on the board route, replaces the history entry with `replaceState`, and with an
override present it changes neither override nor URL (`003.8`). On every other route (Tasks list,
Threads, task and settings pages) the rule updates focus only, because the shared
history helper builds a listing URL that would wipe `workflow`, `repository`, `q`,
`taskId` or the page URL. Focus is derived, so when the resolved selection changes
through workflow metadata loading or failing, or an invalid route ID is dropped,
the same derivation re-runs on the metadata change and writes no URL. Persistence
idempotency (`isSettingsUnchanged`) only skips the save: the focus, override and URL
effects of a user-initiated change run even when nothing is saved, so All with stored
`[]` and an override present still ends the override.

## Controls and summary (`-002`)

- `apps/web/components/kanban-display-dropdown.tsx`: replace `WorkflowSection`
  and `RepositorySection` selects with one shared `MultiSelectFilterSection`
  (All row plus checkbox rows, modeled on `PriorityFilterSection`). Test IDs:
  `display-workflow-filter`, `display-workflow-filter-option-<id>`,
  `display-workflow-filter-all`, and the repository equivalents.
- `apps/web/components/kanban/mobile-display-options.tsx`: the same rows using
  the existing mobile field classes and 44px row targets; test IDs prefixed
  `mobile-display-`.
- `useKanbanDisplaySettings` exposes `workflowFilterIds`, `repositoryIds`,
  `onWorkflowToggle(id)`, `onWorkflowClear()`, `onRepositoryToggle(id)`,
  `onRepositoryClear()`. `onWorkflowChange(id|null)` remains for the phone
  navigator and sets a one-element or empty selection. All four workflow
  handlers call one `applyWorkflowSelection(next)` that commits settings, sets
  the focused workflow and rewrites the URL (`003.8`); the URL rule must not live
  only in `onWorkflowChange`. The unselected rows of a filter at 500 selections
  are disabled (`001.10`).
- `display-settings-summary.ts`: `workflowSummary` and `repositorySummary` take
  arrays, map each selected ID to its option name in option order, use
  `common:unavailable` for a missing ID, and `.join(", ")` like
  `prioritySummary`; IDs with no option follow the resolved names in ascending
  ID order. Empty arrays keep the existing "all" and loading and placeholder
  branches. The workflow summary has no loading branch; an unloaded list shows
  "Unavailable" per selected ID. A failed list renders no options. The popover summary element receives the full string as
  `title`.
- i18n: reuse existing `kanban:allWorkflowsTitleCase`, `allRepositories`,
  `workflow`, `repository`. New keys only for accessible labels (for example
  `kanban:workflowFilterAll`), added to every locale file under
  `apps/web/src/locales/*/kanban.json`.

## Board projection (`-003`)

- `lib/kanban/workflow-swimlanes.ts`: `selectWorkflowSwimlanes`,
  `selectVisibleWorkflows` and `selectBoardDemandCandidates` take
  `workflowFilterIds: string[]` in place of the nullable scalar. They take the
  RESOLVED set: nonempty means "exactly these, in workflow list order, regardless of
  hidden or empty"; empty (including a nonempty selection that resolves to nothing)
  keeps the current all-workflows branch verbatim. Callers pass `[id]` for the
  single case so single-workflow behaviour is the same code path.
- `components/kanban/swimlane-container.tsx`: `workflowFilter: string | null`
  becomes `workflowFilterIds: string[]`. The three decisions that tested "a
  filter is set" split: `canSort` becomes `selected.length !== 1 && ordered > 1`;
  `focused` and `shouldHideHeaders` use `selected.length === 1`.
- Reorder (`useWorkflowReorder`, unexported in `swimlane-container.tsx`):
  compute the dragged order for the rendered subset, then merge into the
  order of the active workspace read at drop time from the workflow list in the
  store that the lanes render from (dragged IDs that no longer exist are ignored) by writing the new subset sequence into the indices
  the subset occupied and leaving every other ID in place, then call
  `reorderWorkflowItems(fullOrder)` and the `reorderWorkflows` API. The
  full active-workspace order is sent (unselected IDs in their existing positions)
  and workflows of other workspaces never are, because the backend rejects the whole request if
  any ID is foreign. A failed request is swallowed as today.
- `kanban-board.tsx` passes `workflowFilterIds` (effective selection) and
  `selectedRepositoryIds` (already passed). Repository matching keeps its OR
  semantics but reads the resolved set (see Effective selection).
- Phone navigator: today `kanban-board.tsx` `handlePersistedWorkflowChange`
  commits `workflowId` (a one-element selection after this change) and
  `use-swimlane-render-data.ts` offers all workspace workflows when a filter is
  set. Keep both for zero or one selected; with two or more, bound
  `selectMobileNavigatorWorkflows` candidates to the selected set and default
  the shown workflow to the first selected in workflow order without committing
  (display only). The shown entry is local navigator state, not
  `workflows.activeId`: it resets to the first offered entry whenever the offered set
  changes (reorder, delete, selection change, breakpoint change) and is never
  persisted. The navigator's change handler fires on every pick, including the
  already shown entry, and commits `[id]`. With one or zero resolved entries the
  zero-or-one rule applies. Pipeline is not available on phones, so the restore path
  is the desktop display options or the phone Threads display options. Display options on
  phone Board keep the workflow control hidden (`use-mobile-menu-sheet-state.ts`
  `showWorkflow`).
- Other readers of the focused workflow: `eligibleWorkflows` in
  `use-kanban-display-settings.ts` (Columns control) takes the selection set so a
  selected hidden workflow stays eligible; `buildPipelineStepIndexOf` in
  `use-task-multi-select.ts` orders over the rendered lanes; the new-task dialog
  default is unchanged for an empty focused workflow (`003.9`).
- Boot: `addKanbanSnapshotsState` seeds the snapshot of the first loadable resolved
  selected workflow; the other selected boards load after first paint through the
  board's snapshot demand. An unknown route `workflowId` is ignored at boot, so the
  saved selection still applies. An unselected workflow's tasks are not loaded on
  first paint.
- URL: `onWorkflowChange`'s `replaceTaskOverviewHistory` rule becomes "one
  selected: `workflowId=<id>`; else workspace only", on the board route only, per
  Effective selection and focus.
- Loading (`003.7`): an unloaded desktop lane today renders a blank
  `min-h-56` div (`swimlane-container.tsx`), which stays for exactly one resolved
  workflow (`003.1`). With two or more, render the lane header plus a
  skeleton block with `data-testid=swimlane-loading-<workflowId>`; lane order
  derives from the workflow list, not from snapshot arrival. A failed snapshot
  renders the header with the empty body.

## List view (`-004`)

Backend: in `task/handlers/task_http_handlers.go`, read `c.QueryArray("workflow_id")`
and `c.QueryArray("repository_id")`, trim, drop empties, dedupe, then reject over
500 values with 400. The service signature currently takes two strings; replace
with slices (`workflowIDs`, `repositoryIDs`) through `ListTasksByWorkspace`,
`ListTasksByWorkspaceWithArchiveMode`, `ListTasksByWorkspaceForCommandPanel`,
`listTasksByWorkspace`, `queryAllTasks`, `searchTasks` and every caller,
including the Tasks page boot query. Both store paths already match any linked
repository (`queryAllTasks`: `id IN (SELECT task_id FROM task_repositories ...)`;
`searchTasks`: `tr.repository_id = ?` on the joined link row). Non-search uses
`workflow_id IN (...)` and the `IN` subselect with a slice. Search keeps its
joined-row shape with `t.workflow_id IN (...)` and `tr.repository_id IN (...)`
so a repository-name match applies only to a selected linked repository
(`004.8`); `COUNT(DISTINCT t.id)` keeps totals single-counted. Ordering and
tiebreaks are unchanged. Command-panel mode requires exactly one distinct
workflow after normalization.

Surface: `app/tasks/tasks-page-client.tsx` renders `MobileTasksPageClient` on
phones and `TasksPageDesktopClient` otherwise; only the latter uses
`tasks-list-filters.tsx`, so REQ-004 covers the non-phone page (phone List is out of
scope; its `lib/tasks/mobile-list-query.ts` reads one `workflow`/`repository`
value). The List availability check (`004.6`) reads the workflows slice
`hiddenLoadedByWorkspaceId` flag and the repository loaded flag; a hidden selected
workflow is a resolved ID with its name as the chip label, and the options offered
stay what the page offers today.

Boot: `tasksPageBootData` (`backendapp/boot_state_routes.go`) passes the full
persisted workflow selection and all persisted `RepositoryIDs` as given to
`tasksForWorkspace`, replacing the scalar `settingsWorkflowID` / `RepositoryIDs[0]`.
When any selected workflow is absent from the workspace's workflows loaded with
hidden ones included, or any repository is absent from the workspace repository
list, it supplies no rows and the client renders the `004.6` unavailable state. The Tasks boot also carries the hidden-inclusive workflow list and sets
`hiddenLoadedByWorkspaceId`, so at first paint the client sees the same authority
the server used and renders the `004.6` state itself. A list read that fails at boot withholds rows and leaves its authority flag unset, so
the client loads the list through the ensure hooks and then queries as without boot
data (a failed read is never an authoritative empty list). The client accepts boot rows
only when the URL has no scope parameters (`canUseTasksListBootData`), so the query
selection equals the persisted selection the server used. The list query stays
disabled (existing loading state, no request) until the workflow flag and the
repository loaded flag are set, and a failed list keeps the existing failed state;
IDs are never sent as given on this page.

Web: `lib/api/domains/kanban-api.ts` list helper accepts `workflowIds` and
`repositoryIds` arrays and appends each as a repeated parameter (a single-element
array serializes identically to today). `lib/tasks/tasks-list-query.ts`
(`TasksListScope`, `resolveTasksListQuery`, `tasksListFilterStatus`) move from
single IDs to ID arrays: repeated `workflow`/`repository` URL params, `all`
meaning explicit empty, any missing ID makes the dimension unavailable. The
workflow list used for that check includes hidden workflows. The controls in
`app/tasks/tasks-list-filters.tsx` (`TasksListScopeFields`, applied chips, count,
Clear, and the drawer used on phone) become All plus checkbox rows reusing the
shared section component; `tasks-page-desktop-client.tsx` `persistScope` and the
query state pass sets instead of `repositoryIds[0]` and `display.activeWorkflowId`.
The query key includes the sorted sets so a changed selection resets to page
one and the existing request-sequence guard discards stale replies.

## Failure and edge behaviour

- Unknown or other-workspace IDs in a request are accepted by the settings API
  (it has no workflow table access) and pruned client-side where authoritative
  (`001.6`); the List endpoint treats an unknown ID as matching nothing.
- A repository selection over 500 written through the settings API makes the List
  request fail with 400; the List shows its existing request-error state.
- A settings save failure keeps the displayed value, shows nothing, and the next
  page load shows the last successful write (`001.2`).
- Empty everywhere means all; there is no "none" state.

## Verification approach

Pure helpers (effective selection, subset reorder merge, summary builder,
normalization, settings read/write rule) get unit tests; the Go settings and
list handler get table tests including the legacy matrix; one desktop and one
phone Playwright flow cover select two workflows, summary, reload, reorder, and
repository multi-select.

## Risks

- `workflows.activeId` has many readers; deriving it from the set keeps them
  valid, but the board's route hydration (`kanban-route.tsx`,
  `kanban-route-hydration.ts`, `spa-routes.tsx`) must be exercised for the
  zero and two-or-more cases.
- Collapsing a multi-selection when a phone user picks a navigator entry is
  deliberate (`003.6`); it matches how the navigator commits today.
- Rollback to an older binary reads only the legacy single value, so a
  multi-selection reads as all workflows there.
