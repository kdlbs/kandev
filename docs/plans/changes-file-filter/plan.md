---
created: 2026-12-11
status: implemented
requirements:
  - REQ-UI-CHANGES-FILE-FILTER-001
  - REQ-UI-BOUNDED-CHANGES-001
system_design:
  - ../../specs/ui/system-design/changes-file-filter.md
  - ../../specs/ui/system-design/bounded-changes-rendering.md
legacy_specs: []
---

# Implementation Plan: Changes File Filter

## Overview

Add file search to the Changes panel for
[kdlbs/kandev#5823](https://github.com/kdlbs/kandev/issues/5823), using the Files
panel interaction. A "Search files" icon button at the end of the Changes
header opens a search bar that replaces the header. Typing narrows the
unstaged, staged, provider-file, and expanded-commit file lists. Closing the
bar clears the query. The filter is a client-only projection that runs before
the existing virtualized row models. Desktop and phone share
`ChangesPanelHeader` and `ChangesPanelBody`, so one change covers both
surfaces.
Two sequential work orders deliver the feature with unit and component tests,
then the desktop and phone E2E evidence.

## Scope

### In scope

- The search entry point and search bar reused from the Files panel
  (`ToolbarButton` and `FileBrowserSearchHeader`), extracted into shared panel
  components. The Files panel keeps identical behavior.
- A pure filter module and a filter-state hook shared by the header and body.
- Filtering working-tree, provider, and loaded commit file lists in tree and list layouts.
- A commit-level "no matching files" status and a panel-level no-match empty state.
- Resetting the query on context change, plus localized copy in every supported locale.
- Unit, component, and desktop/phone E2E coverage.

### Out of scope

- Workspace root files, commit message search, diff-content search, fuzzy or glob matching.
- Backend search, persisted queries, or a keyboard shortcut to open search.
- Any change to Files panel search behavior or copy.
- Changing the targets of section-level Stage all, Unstage all, or Commit.

## Assumptions and source evidence

- The issue asks for filtering across "staged changes, unstaged changes, and
  commit file lists". Commit files load lazily (`ChangesInlineCommitState`),
  and AC-UI-BOUNDED-CHANGES-001.9 forbids fetching details while scrolling. The
  plan therefore keeps commit rows visible and filters only loaded, expanded
  commit file lists. It never fetches details to decide whether a commit
  matches. Provider (PR) files are filtered too, because they render as the
  same kind of file list.
- `useMultiSelect` (`hooks/use-multi-select.ts`) already prunes the effective
  selection to `items`. Passing filtered lists keeps hidden rows out of
  selection-based actions without new selection code.
- Section-level actions (`onRepoStageAll`, `onRepoUnstageAll`, `onRepoCommit`)
  are repository-scoped Git operations. Keeping them unchanged is the smallest
  design and matches AC-UI-BOUNDED-CHANGES-001.3. The risk is listed below.
- The user asked for the same UX as the Files panel search: an icon button
  with a "Search files" tooltip that opens a search bar replacing the header.
  `FileBrowserHeader` swaps `FileBrowserToolbar` for `FileBrowserSearchHeader`
  when search is active, and the Changes header mirrors that swap.
- `ChangesPanel` and `MobileChangesPanel` both render the header and body and
  do not remount on context change. The filter state therefore needs an
  explicit reset on `contextKey`.

## Technical approach

Follow the [system design](../../specs/ui/system-design/changes-file-filter.md):

1. Move `ToolbarButton` out of `file-browser-toolbar.tsx` into
   `panel-toolbar-icon-button.tsx` as `PanelToolbarIconButton`. Rename
   `FileBrowserSearchHeader` to `PanelSearchHeader` in `panel-search-header.tsx`
   with `placeholder` and `closeLabel` props. Update the Files callers so their
   behavior stays unchanged.
2. Add `changes-panel-file-filter.ts` with the matching helpers,
   `useFilteredTimelineProps`, and `useChangesFileFilter(contextKey)`.
3. In `ChangesPanelHeader`, return `PanelSearchHeader` when the filter is
   active. Otherwise append the search button after `PullDropdown` in
   `ChangesPanelHeaderRight`, outside the overflow menu. Call
   `useChangesFileFilter` in `ChangesPanel` and `MobileChangesPanel`, and pass
   it to the header and body.
4. In `ChangesPanelBody`, apply `useFilteredTimelineProps` with
   `props.fileQuery`. Thread `fileQuery` through
   `ChangesPanelTimelineContentProps`, `useHistorySections`, and the commit
   section input. In `appendCommitFileRows`, filter `detail.files`, and add a
   `"no-match"` commit status rendered by `CommitStatusHistoryRow`.
5. Render the no-match empty state in `ChangesPanelTimeline` when a query is
   active and nothing remains.
6. Reuse `task:searchFiles` and `task:searchFiles2`. Add `closeSearch`,
   `changesFilterNoMatches`, and `changesFilterCommitNoMatches` to every
   locale under `apps/web/src/locales/`.

Keep every touched file under 600 lines. `changes-panel-header-actions.tsx` is
590 lines, so put the search button wiring in `changes-panel-header.tsx`
(191 lines) or the new filter module, not in the actions file.

## ASCII UI preview

These views are illustrative. The required structure is: the search button as
the last header action (not in overflow), the search bar replacing the whole
header while active, commits kept visible, and the empty state below the bar.
Spacing comes from existing primitives and matches the Files panel.

```text
UI-01: Desktop Changes panel, search closed
+--------------------------------------------------------------+
| Diff  Review  Walkthrough   feature/x  Pull  ...  [Q]        |  <- [Q] tooltip "Search files"
|--------------------------------------------------------------|
| v Unstaged (12)                        Stage all   ...       |
| ...                                                          |

UI-02: Desktop, search open, query "button" (tree layout)
+--------------------------------------------------------------+
| (Q) button_______________________________________  [x]       |  <- replaces header; fixed
|--------------------------------------------------------------|
| v Unstaged (12)                        Stage all   ...       |  <- scrolls; full count
|   v apps/web/components                                     |
|       button.tsx                         M  +4 -1            |
| v Staged (3)                           Unstage all ...       |
|   v packages/ui                                              |
|       button-group.tsx                   A  +20              |
| v Commits (4)                                                |
|   > fix: align toolbar              abc123                   |  <- collapsed: shown
|   v feat: add icons                 def456                   |
|       No files match the search                              |  <- "no-match" status
|   v refactor: button api            987fed                   |
|       src/button.tsx                     M  +2 -2            |
+--------------------------------------------------------------+
| Reviewed 3 / 19                                              |  <- unfiltered totals
+--------------------------------------------------------------+
  [x] or Escape -> UI-01, query cleared, focus on [Q]

UI-03: No match anywhere (no commits), query "zzz"
| (Q) zzz__________________________________________  [x]       |
|--------------------------------------------------------------|
|            No files match "zzz"                              |

UI-04: Phone Changes (MobileChangesPanel)
closed:  | [route] [eye]  ...  [Q] |          <- [Q] 44px, outside overflow
open:    | (Q) button________  [ x ] |        <- replaces header; 44px close
         |  one content scroller (same rows) |
         |  existing bottom navigation       |
```

Mapping: UI-01 covers AC .1. UI-02 covers AC .2 to .4, .7, .8, and .11.
UI-03 covers AC .5. UI-04 covers AC .1, .6, and .11 on phone. AC .9 and .10
are behavioral and have no view.

## Work orders

| # | Work order | Depends on |
| --- | --- | --- |
| 01 | [Search model, header entry, and wiring](task-01-filter-model-and-input.md) | none |
| 02 | [Desktop and phone E2E](task-02-filter-e2e.md) | 01 |

## Risks

- **Hidden files and section actions.** Stage all, Unstage all, and Commit
  still act on the whole section while a filter hides rows (AC .8). The visible
  section counts show the full totals, which signals that more files exist.
  If users find this confusing, a follow-up can relabel or scope these actions.
  This plan does not change mutation semantics.
- **Raw selection after clearing.** `useMultiSelect` keeps raw keys, so a row
  selected before filtering can show as selected again after the query is
  cleared. That matches pre-filter user intent and is acceptable. Hidden rows
  are never targeted while filtered.
- **Virtualizer measurement.** Row-count changes reuse the live-update path
  covered by AC-UI-BOUNDED-CHANGES-001.6. Task 02 checks contiguous rows after
  filtering and after clearing.

## Verification

```bash
(cd apps/web && pnpm exec vitest run components/task/changes-panel-file-filter.test.ts components/task/changes-panel-header.test.tsx components/task/changes-timeline-model.test.ts components/task/changes-panel-timeline-history.test.tsx components/task/changes-panel-body-context.test.tsx components/task/mobile/mobile-changes-panel.test.tsx)
(cd apps/web && pnpm run lint && pnpm run lint:i18n && pnpm run typecheck)
(cd apps/web && pnpm e2e:run --project chromium tests/git/changes-file-filter.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/git/mobile-changes-file-filter.spec.ts)
(cd apps/web && pnpm e2e:run --project chromium tests/task/file-tree-search.spec.ts tests/panel-toolbars.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/mobile-panel-toolbars.spec.ts)
python3 scripts/list-docs.py validate && python3 scripts/lint-spec-files.py --all
```

Validation results: `python3 scripts/list-docs.py validate` passed (495
decisions, 2266 specifications), and `python3 scripts/lint-spec-files.py --all`
passed for every specification file.

Public docs: check with `/docs-maintainer` whether `docs/public/**` describes
the Changes panel. If it does, add one sentence about the filter in task 02.
