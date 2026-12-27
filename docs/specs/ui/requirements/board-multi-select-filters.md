---
status: draft
system: ui
created: 2026-12-22
owners:
  - kandev
---

# Board multi-select workflow and repository filters Requirements

## Overview

The display filters pick one workflow and one repository, while priority accepts many.
This makes the **workflow** and **repository** filters multi-select on every surface
showing them, zero meaning "all" as today.

## Terminology

- **Workflow selection:** the persisted set of workflow IDs chosen in the display
  filter (`workflow_filter_ids`). Empty means all workflows.
- **Repository selection:** the persisted `repository_ids` array; empty means all.
- **Legacy workflow value:** the single `workflow_filter_id` of earlier builds.
- **Option order:** workflows in workspace list order, repositories as the control
  orders them; summaries follow it.
- **Resolved selection:** the selected IDs that exist in the loaded option list of
  the active workspace (workflows: hidden ones included; a visible-only list never
  counts). While that list has never loaded successfully, every selected ID counts
  as resolved. A nonempty selection whose resolved part is empty acts as empty (all) for lanes,
  demand, counts, focus, URL and board filtering until pruned; the summary and
  persistence use the raw selection.
- **Focused workflow:** the workflow the app treats as active (`workflows.activeId`):
  the sole resolved workflow, empty with two or more, today's behaviour with none.

## Prior art

Wiki and saas-kb legs DID NOT RUN (no vault config, `llm-wiki`, `obsidian-wiki`,
`qmd`, `search_fsm_docs` unavailable). `board-priority-sort-filter.md` set the pattern
(persisted set, empty means no filtering, checkbox list); `board-repository-matching.md`
already ORs repository IDs on the board (`AC-UI-BOARD-REPOSITORY-MATCHING-001.1`);
`task-listing-display-preferences.md` `.2` makes the workflow filter a portable setting.

## Requirements

### REQ-UI-BOARD-MULTI-SELECT-FILTERS-001: Selection model and persistence

**Intent:** Both filters hold a set, persist like today's selections, and never
lose an existing user's choice.

#### Acceptance criteria

- **AC-UI-BOARD-MULTI-SELECT-FILTERS-001.1:** The workflow and repository
  filters shall each accept zero, one or many selections. An empty selection
  shall mean all, for display, board projection and List results.
- **AC-UI-BOARD-MULTI-SELECT-FILTERS-001.2:** Selections shall persist in the
  per-user display settings, survive reloads, and reach the user's other devices
  through the same settings update event as every other display setting. The
  displayed selection changes immediately on a toggle. While a save is pending or
  in flight, an incoming settings update event or fetched settings shall not overwrite
  the fields the queue sends (workspace, workflow set, repository IDs, preview on
  click, Tasks list details, hidden steps, auto-hide workflows, board sort, priority
  tokens), so a save's own echo cannot undo a newer toggle; a skipped event is
  discarded and this device's next save carries its full state.
  If a save fails, the displayed selection stays until the next event or reload, no
  error is shown (as for every other display setting), the persisted value is the
  last successful save, and later events apply normally.
- **AC-UI-BOARD-MULTI-SELECT-FILTERS-001.3:** A user whose stored settings have a
  nonempty legacy workflow value and no workflow selection shall read it as a
  one-element selection containing that ID, on the first read after upgrade,
  without user action. A stored empty legacy value reads as empty. The same read rule applies
  to the settings API response, the boot payload and the settings update event.
- **AC-UI-BOARD-MULTI-SELECT-FILTERS-001.4:** Every settings write that sets the
  workflow selection shall also set the legacy value to the sole ID when the
  selection has exactly one element and to empty otherwise. A write that supplies
  only the legacy value shall set the selection to that one ID, or to empty when
  the legacy value is empty, except that a legacy-only write equal to the currently
  stored legacy value leaves the selection unchanged. A write that changes the
  workspace ID and supplies no selection shall set both to empty, even when it
  supplies the legacy value. When both are supplied and disagree, the selection wins.
- **AC-UI-BOARD-MULTI-SELECT-FILTERS-001.5:** The stored workflow selection shall
  be normalized in this order: trim each ID, drop empty strings, deduplicate, sort
  ascending by ID. After normalization, more than 500 IDs, or any ID over 128 bytes,
  shall be rejected with a validation error and leave the stored selection
  unchanged. An omitted field leaves it unchanged; an empty array clears it. The repository selection keeps its existing storage and validation.
- **AC-UI-BOARD-MULTI-SELECT-FILTERS-001.6:** The selections belong to the
  stored `workspace_id`. When the active workspace differs from it by any path (sidebar,
  deep link, route), the client shall commit the new workspace with both selections
  empty; until then they count as empty everywhere, the List included. A selected ID absent from the
  active workspace shall be ignored for filtering and removed from the persisted
  selection only when the list proving its absence is authoritative: repositories,
  once the workspace repository list has loaded (an empty list counts); workflows,
  once a hidden-inclusive list has loaded for the workspace on any route, or at once
  when a live workflow-deleted event names a selected workflow. A prune removes only the
  named IDs from the selection current at that moment, and is discarded if the
  active workspace has changed. If every selected ID is pruned the result is empty.
  No automatic prune runs on the Tasks list page (`004.6`); a deleted event still
  prunes there, and a prune computed on the board stands. Authority belongs to the list's
  workspace and is lost when the list is replaced by another workspace's or a visible-only
  one; a failed refresh keeps the last successful list and its authority.
- **AC-UI-BOARD-MULTI-SELECT-FILTERS-001.7:** Each toggle shall be computed from
  the latest committed selection, read from the store at call time, so two quick
  toggles both take effect. All
  display-settings writes, prunes and deleted-event updates shall share one ordered
  save queue with at most one request in flight; changes made while one is in flight
  coalesce into one next request carrying the latest full state when it is sent, so
  from this client an older save cannot land after a newer one (a timed-out WebSocket
  request that still runs late on the server is the one accepted exposure). Across devices the last write wins. Re-applying an identical selection (compared order-insensitively)
  shall not issue a save, but still ends a route override per `003.8`.
- **AC-UI-BOARD-MULTI-SELECT-FILTERS-001.8:** A selection of every available
  option stays explicit and never collapses to empty.
- **AC-UI-BOARD-MULTI-SELECT-FILTERS-001.9:** A `workflowId` route parameter naming
  a workflow of the active workspace, not written by the selection rewrite of `003.8`, shall override the persisted workflow selection
  for display and filtering as a one-element selection, never written to settings or
  present in settings state. While workflow metadata has not loaded the route ID is
  honoured as given; once loaded, an ID naming no workspace workflow is ignored. A
  non-workflow change persists the stored workflow selection unchanged and leaves
  the override. A toggle, All row or navigator choice computes the next selection
  from the displayed effective selection and persists it, per `003.8`.
- **AC-UI-BOARD-MULTI-SELECT-FILTERS-001.10:** At 500 selected options in a filter,
  its unselected rows shall be disabled; deselecting re-enables them.

### REQ-UI-BOARD-MULTI-SELECT-FILTERS-002: Controls and summary

**Intent:** People choose several workflows or repositories in one place and read
the choice at a glance.

#### Acceptance criteria

- **AC-UI-BOARD-MULTI-SELECT-FILTERS-002.1:** In the desktop display popover the
  Workflow and Repository sections shall each render an **All** row followed by one
  checkbox row per option in option order, in place of the single-select menus. The
  All row is checked exactly when the selection is empty; activating it clears the
  selection and does nothing when already empty. Toggling an option adds or removes
  only that ID, computed from the raw selection so an unresolved ID stays until pruned. The popover hides these sections on the Tasks list page as today.
- **AC-UI-BOARD-MULTI-SELECT-FILTERS-002.2:** The phone display options shall
  provide the same All row and checkbox rows wherever they show these controls today
  (including Threads), with touch targets of at least 44px and no horizontal
  overflow. Controls hidden today stay hidden; the phone Board keeps no workflow
  control there (its choice is the navigator, `003.6`).
- **AC-UI-BOARD-MULTI-SELECT-FILTERS-002.3:** The filters summary shall list the
  selected workflow names and then the selected repository names, each joined by a
  comma and a space in option order, followed by the priority summary in its
  existing wording. An empty workflow selection reads "All Workflows", an empty
  repository selection "All repositories". While repositories are loading with none
  known the summary reads the existing loading text, with none available the
  existing placeholder. The workflow summary has no loading state (`.4` applies).
- **AC-UI-BOARD-MULTI-SELECT-FILTERS-002.4:** A selected ID with no matching option
  shall appear as the existing "Unavailable" text, after all resolved names of its
  group in ascending ID order, rather than being omitted, until pruned. The summary
  never reads "All" for a nonempty selection and the All row stays unchecked. The
  summary may truncate visually; its full text stays available as accessible name.
- **AC-UI-BOARD-MULTI-SELECT-FILTERS-002.5:** The repository section shall be
  disabled with the existing placeholder when the workspace has no repositories, and
  the workflow section shall list active-workspace options only. A list
  never loaded after a failed fetch renders no options and every selected ID follows `.4`. The
  popover stays open across toggles.
- **AC-UI-BOARD-MULTI-SELECT-FILTERS-002.6:** Every new user-visible string shall use
  i18next in every supported locale, with no Unicode em dash; IDs, comparison tokens
  and workflow and repository names are not translated.
- **AC-UI-BOARD-MULTI-SELECT-FILTERS-002.7:** Checkbox rows shall be keyboard toggleable, expose their checked state to
  assistive technology, and carry stable per-option test identifiers.

### REQ-UI-BOARD-MULTI-SELECT-FILTERS-003: Board projection and swimlanes

**Intent:** The board shows exactly the selected workflows and repositories and
keeps single-workflow behaviour when one workflow is selected.

#### Acceptance criteria

- **AC-UI-BOARD-MULTI-SELECT-FILTERS-003.1:** With exactly one resolved workflow the
  board, Pipeline and phone navigator shall behave exactly as they do today for a
  single workflow filter: that lane renders even if empty or hidden, reordering is
  unavailable, the focused workflow is that workflow, and the phone navigator offers
  what it offers today under a workflow filter.
- **AC-UI-BOARD-MULTI-SELECT-FILTERS-003.2:** With two or more resolved workflows the
  board and Pipeline shall render the lanes of those workflows only, in the user's
  workflow order, each even when it has no tasks or all its steps are hidden; a
  selected hidden workflow renders as under today's single filter. The focused
  workflow is empty. The phone Board shows one lane at a time per `003.6`.
- **AC-UI-BOARD-MULTI-SELECT-FILTERS-003.3:** With two or more rendered selected
  lanes, workflow reordering by drag shall be available. A reorder moves only the
  selected workflows among the positions the selected set already occupies in the
  active workspace's workflow order read at drop time from the workflow list the
  lanes render from; unselected workflows keep their positions and the full
  active-workspace order is persisted through the existing reorder request, while
  workflows of other workspaces are never sent. A failed request is silent.
  With no selection, reordering applies to all rendered lanes as today.
- **AC-UI-BOARD-MULTI-SELECT-FILTERS-003.4:** A task shall be shown only when it
  passes the resolved workflow selection, the resolved repository selection (OR
  within, per `AC-UI-BOARD-REPOSITORY-MATCHING-001.1`), and the existing step,
  priority, search and plugin filters, combined with AND, and shall not appear
  twice. A selection with no resolved ID in a dimension does not constrain it
  (`Resolved selection`; repositories not yet loaded filter by the IDs as given); a selection with some resolved IDs constrains by those.
- **AC-UI-BOARD-MULTI-SELECT-FILTERS-003.5:** Board data demand shall be limited to
  the resolved selected workflows when the resolved selection is nonempty. The first
  page boot seeds only the first loadable selected workflow (for exactly one,
  that workflow; for none, today's choice). The other selected boards load after first
  paint. Before metadata loads, the selected IDs are used as given.
- **AC-UI-BOARD-MULTI-SELECT-FILTERS-003.6:** On the phone Board the navigator
  remains the only workflow control. With zero or one resolved workflow it offers
  what it offers today. With two or more it offers only those and shows the first in
  workflow order; showing it commits nothing. Picking any entry, including the one
  shown, commits a one-element selection containing it, as the navigator commits
  today, so the multi-selection collapses on every device; the user restores it
  from the desktop display options or the phone Threads display options. The shown
  entry is display-only: it resets to the first offered entry whenever the offered
  set changes, and is never persisted or the focused workflow.
- **AC-UI-BOARD-MULTI-SELECT-FILTERS-003.7:** With two or more resolved workflows, a
  lane whose snapshot has not loaded shall render its header with a skeleton body
  (`data-testid` `swimlane-loading-<workflowId>`) in its workflow-list position, without reordering other lanes on arrival; a lane whose snapshot failed
  renders its header with the empty body and keeps its existing retry.
- **AC-UI-BOARD-MULTI-SELECT-FILTERS-003.8:** Every change to the persisted workflow
  selection from any source (toggle, All row, navigator choice, prune,
  workflow-deleted event, another device's update) shall update the focused workflow
  from the resolved effective selection, which also follows metadata loading or
  failing without writing the URL. On the board route only, a change also rewrites
  the URL: exactly one resolved workflow writes `workflowId=<id>`, any other
  selection removes it, keeping the workspace. A toggle or All row ends a route override
  and replaces the history entry. A navigator choice keeps today's history method. An automatic change (prune, deleted
  event, another device) replaces the entry too, but leaves a present override and URL
  unchanged. Each URL written here is marked app-written in its history entry state, which survives reload; an unmarked
  `workflowId` is a route override, an ignored invalid one is not. Other routes keep their URL.
- **AC-UI-BOARD-MULTI-SELECT-FILTERS-003.9:** With two or more resolved workflows:
  the phone Columns control stays available for every rendered lane, hidden ones included; bulk task selection ordering follows the rendered lanes
  only; and the new-task dialog preselects as for an empty selection today.

### REQ-UI-BOARD-MULTI-SELECT-FILTERS-004: List view scope

**Intent:** The Tasks list honours the same selections as the board.

#### Acceptance criteria

- **AC-UI-BOARD-MULTI-SELECT-FILTERS-004.1:** The Tasks list (non-phone page) shall
  request and show tasks in any selected workflow and any linked selected
  repository, ANDed with search, archive and sort choices; an empty selection in a
  dimension does not constrain it. Its own Workflow and Repository controls
  (`apps/web/app/tasks/tasks-list-filters.tsx`: selects, chips, drawer fields) shall
  become the same All row plus checkbox rows control, with one removable chip per
  selected ID (an unresolved ID shows "Unavailable") and a filter count equal to
  the number of selected IDs in both dimensions.
- **AC-UI-BOARD-MULTI-SELECT-FILTERS-004.2:** The workspace task-list endpoint shall
  accept `workflow_id` and `repository_id` more than once; one occurrence behaves
  as today. Values are trimmed, empties dropped and duplicates removed first; the rest combine with OR within a parameter and AND across parameters, and
  more than 500 remaining values in one parameter are rejected with HTTP 400. The
  total counts the filtered set, each task once. Order and pagination are unchanged.
- **AC-UI-BOARD-MULTI-SELECT-FILTERS-004.3:** The command-panel listing mode that
  requires a workflow shall continue to require exactly one `workflow_id` after the
  normalization of `.2`; zero or several distinct values are rejected as today.
- **AC-UI-BOARD-MULTI-SELECT-FILTERS-004.4:** Changing a List selection shall reset
  to the first result page, and a reply for an older selection shall not replace a
  newer one's rows, total or error state (`AC-UI-TASK-LISTING-DISPLAY-PREFERENCES-001.15`).
- **AC-UI-BOARD-MULTI-SELECT-FILTERS-004.5:** The Tasks page URL shall carry the
  selections as repeated `workflow` and `repository` parameters; the literal `all`
  means an explicit empty selection, also when mixed with other values. URL parameters take precedence
  over the persisted selection per dimension, as today; single-value URLs stay
  valid. Changing a selection updates the URL and persists the selection to
  settings, so reload and Back restore it.
- **AC-UI-BOARD-MULTI-SELECT-FILTERS-004.6:** When any selected ID of a List
  dimension, from the URL or the persisted selection, is absent from the workspace
  once its list is authoritative (workflows: a hidden-inclusive list loaded per
  `001.6`), the List shall show the existing unavailable-filter state and send no
  request; removing the chip or the All row resolves it, and the automatic prune
  never removes a persisted ID on this page. This differs from the board, which
  ignores unresolved IDs. Before the lists are authoritative the List keeps its
  existing loading state, and a list never loaded after a failure its existing failed state, sending no request.
- **AC-UI-BOARD-MULTI-SELECT-FILTERS-004.7:** On a URL without scope parameters the
  server-rendered first page shall use the full persisted selections as given; when any
  selected ID is absent from the workspace (workflows hidden included) it supplies no rows
  and the client renders the `004.6` state, so first paint equals the client result; the
  boot payload carries the hidden-inclusive workflow list marked authoritative. A list
  read that failed at boot withholds rows and marks nothing authoritative, so the client
  loads the list and then queries. With scope parameters boot rows are unused.
- **AC-UI-BOARD-MULTI-SELECT-FILTERS-004.8:** With a search term and a repository
  selection, a task matches when its title or description matches, or when the name
  or path of one of its linked repositories that is itself a selected repository
  matches; with a single selected repository this is today's result.

## Out of scope

- Saved or named filter presets.
- Filters for plugin-provided dimensions.
- Changing the priority filter, board sort or column visibility.
- Per-workspace selections: one global pair, cleared on workspace change.
- Phone Tasks list: repeated `workflow`/`repository` parameters apply the first
  value only, as today (`mobile-list-query.ts`).
- Threads: its workflow control is converted with the shared controls.
- Rolling back to an older binary (it reads the legacy value only).

## Related specifications

- [Board repository matching](board-repository-matching.md)
- [Board step visibility filter](board-step-visibility-filter.md)
- [Task listing display preferences](task-listing-display-preferences.md)
- [Board priority sort and filter](../../tasks/requirements/board-priority-sort-filter.md)
- [System design](../system-design/board-multi-select-filters.md)
