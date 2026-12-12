---
status: current
system: ui
requirements:
  - REQ-UI-CHANGES-FILE-FILTER-001
---

# Changes File Filter System Design

## Boundary

The filter is a client-only view projection. It changes no store slice,
WebSocket subscription, backend request, or Git mutation. Desktop
`ChangesPanel` and phone `MobileChangesPanel` both render
`ChangesPanelHeader` and `ChangesPanelBody`. Each owns one filter state and
passes it to both, so one implementation covers both surfaces.

The interaction reuses the Files panel search pattern. A toolbar icon button
(`PanelToolbarIconButton` in `panel-toolbar-icon-button.tsx`) opens a search bar
that replaces the header (`PanelSearchHeader` in `panel-search-header.tsx`).
The Files panel keeps its server-side search. Changes reuses only the
presentation.

The design reuses the virtualized timeline from
[bounded Changes rendering](bounded-changes-rendering.md). It filters inputs
before the existing row models run and adds no second row pipeline.

## Components and responsibilities

| Component | Responsibility |
| --- | --- |
| `PanelToolbarIconButton` (moved from `ToolbarButton`, new `panel-toolbar-icon-button.tsx`) | A shared tooltip icon button with 24px desktop and 44px `max-md`/`pointer:coarse` geometry. The Files toolbar and the Changes header both use it. |
| `PanelSearchHeader` (renamed from `FileBrowserSearchHeader`, `panel-search-header.tsx`) | The shared search bar: search or loading icon, focused `Input`, Escape handling, and a close button. Callers pass `placeholder` and `closeLabel`. The close button gains the `aria-label` it currently lacks. The Files panel passes its existing copy. |
| `useChangesFileFilter(contextKey)` (new, `changes-panel-file-filter.ts`) | Owns `{ active, query, hasOpened }`, `open`, `close` (clears the query and restores focus to the search button), `onQueryChange`, and `deferredQuery` through `useDeferredValue`. It resets to closed, empty, and not-yet-opened when `contextKey` changes. |
| Filter helpers (same module) | `normalizeChangesFileQuery`, `matchesChangesFileQuery(file, query)`, and `filterChangesFiles(files, query)`. Matching is a case-insensitive substring test on `path`, then `oldPath`. An empty query returns the input array by identity. `useFilteredTimelineProps` memoizes the filtered `unstagedFiles`, `stagedFiles`, and `prFiles`, recomputes `hasUnstaged`, `hasStaged`, and `hasPRFiles`, and preserves complete section and per-repository counts. |
| `ChangesPanelHeader` | It accepts an optional `fileFilter` prop. When `fileFilter.active` is true, it returns `PanelSearchHeader` instead of `PanelHeaderBarSplit`, as `FileBrowserHeader` does. Otherwise it appends a search `PanelToolbarIconButton` to the end of `ChangesPanelHeaderRight`, after `PullDropdown`. The button is outside the overflow menu. It renders when any content source exists or after search has been opened, so focus can return after a live update empties the panel. |
| `ChangesPanel` / `MobileChangesPanel` | Call `useChangesFileFilter(data.contextKey)`. Pass the filter to the header and `fileQuery={filter.deferredQuery}` to the body. |
| `ChangesPanelBody` | Applies `useFilteredTimelineProps(props, props.fileQuery)` before `ChangesPanelTimeline`. Leaves counts, actions, and review progress unfiltered. |
| History model (`changes-timeline-history-model.ts`) | Commit sections receive `fileQuery`. The caller filters `detail.files` before it calls `appendCommitFileRows`; that helper builds rows only from the files it receives. If a loaded detail has files but none match, the model emits the existing commit status row with a new `"no-match"` status. |
| `CommitStatusHistoryRow` (`changes-timeline-history-row.tsx`) | Renders the localized `"no-match"` status in a polite live region. |
| `ChangesPanelTimeline` (in `changes-panel-body.tsx`) | When the query is active and no filtered section, local commit, or provider commit remains, it shows the no-match empty state while keeping the disclosure owner mounted. The message is exposed through a polite status region. |

## Data flow

```text
ChangesPanel / MobileChangesPanel
  filter = useChangesFileFilter(contextKey)
  ChangesPanelHeader(fileFilter=filter)
    active ? PanelSearchHeader : toolbar + [search button]
  ChangesPanelBody(fileQuery=filter.deferredQuery)
    useFilteredTimelineProps -> filtered lists and has* flags
    -> ChangesWorkingTree (useMultiSelect items = filtered keys)
    -> useHistorySections(..., fileQuery) -> commit file rows filtered
```

Tree layout builds `buildChangesTree` from the filtered file list. Directories
with no matching descendant are therefore never created (AC .3). Collapsed
directory keys are path based and remain in disclosure state, so closing search
restores the previous expansion (AC .6).

`useMultiSelect` derives its effective selection by pruning raw keys against
`items`. Filtered selection items keep hidden rows out of range selection,
select-all, and bulk actions (AC .7). Section-level `onRepoStageAll`,
`onRepoUnstageAll`, and `onRepoCommit` act per repository and ignore row lists.
`reviewedCount` and `totalFileCount` come from unfiltered data (AC .8).

## Open, close, and focus

Opening sets `active`. The search bar focuses its input on mount, as
`useFileBrowserSearch` does. Escape and the close button call `close`, which
clears the query, sets `active=false`, and focuses the search button on the
next frame through a ref the header owns (AC .6). An empty query with an open
bar shows every row. The bar stays open after a live update empties the
collection, so an active filter cannot get stranded (AC .5).

## Context reset

`useChangesFileFilter` stores the `contextKey` it was opened for and resets on
change (AC .9). State lives only in component memory.

## Performance

`useDeferredValue` keeps keystrokes urgent and lets the filter render at lower
priority. The filter is one linear pass per section with a lowercased query,
and its results are memoized on `(files, deferredQuery)` (AC .10). The
virtualizer bounds the rendered rows.

## Localization

The search button and search bar reuse `task:searchFiles` ("Search files") and
`task:searchFiles2` ("Search files..."), as in the Files panel. New `task` keys
are `closeSearch`, `changesFilterNoMatches` (with `{{query}}`), and
`changesFilterCommitNoMatches`. All supported locales, including `pseudo`, get
these keys.

## Requirement mapping

| Criterion | Design section |
| --- | --- |
| AC-UI-CHANGES-FILE-FILTER-001.1 | Components (`ChangesPanelHeader`, `PanelToolbarIconButton`) |
| AC-UI-CHANGES-FILE-FILTER-001.2 | Components (filter helpers) |
| AC-UI-CHANGES-FILE-FILTER-001.3 | Data flow |
| AC-UI-CHANGES-FILE-FILTER-001.4 | Components (history model, status row) |
| AC-UI-CHANGES-FILE-FILTER-001.5 | Components (`ChangesPanelTimeline`), Open, close, and focus |
| AC-UI-CHANGES-FILE-FILTER-001.6 | Open, close, and focus; Data flow |
| AC-UI-CHANGES-FILE-FILTER-001.7 | Data flow |
| AC-UI-CHANGES-FILE-FILTER-001.8 | Data flow |
| AC-UI-CHANGES-FILE-FILTER-001.9 | Context reset |
| AC-UI-CHANGES-FILE-FILTER-001.10 | Performance |
| AC-UI-CHANGES-FILE-FILTER-001.11 | Components (`PanelSearchHeader`, `ChangesPanelHeader`) |
