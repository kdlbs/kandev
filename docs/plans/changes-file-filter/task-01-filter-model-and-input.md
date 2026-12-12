---
id: "01-filter-model-and-input"
title: "Changes file search model, header entry, and wiring"
status: complete
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-UI-CHANGES-FILE-FILTER-001
acceptance_criteria:
  - AC-UI-CHANGES-FILE-FILTER-001.1
  - AC-UI-CHANGES-FILE-FILTER-001.2
  - AC-UI-CHANGES-FILE-FILTER-001.3
  - AC-UI-CHANGES-FILE-FILTER-001.4
  - AC-UI-CHANGES-FILE-FILTER-001.5
  - AC-UI-CHANGES-FILE-FILTER-001.6
  - AC-UI-CHANGES-FILE-FILTER-001.7
  - AC-UI-CHANGES-FILE-FILTER-001.8
  - AC-UI-CHANGES-FILE-FILTER-001.9
  - AC-UI-CHANGES-FILE-FILTER-001.10
  - AC-UI-CHANGES-FILE-FILTER-001.11
system_design:
  - ../../specs/ui/system-design/changes-file-filter.md
---

# Task 01: Changes File Search Model, Header Entry, and Wiring

## Summary

Reuse the Files panel search UX in the Changes panel. A "Search files" icon
button at the end of the header opens a search bar that replaces the header.
The query projects working-tree, provider, and loaded commit file lists through
a pure path matcher before the existing row models run.

## In scope

- Extract the shared presentation without changing Files behavior:
  - Move `ToolbarButton` (`file-browser-toolbar.tsx`) to
    `panel-toolbar-icon-button.tsx` as `PanelToolbarIconButton`.
  - Rename `FileBrowserSearchHeader` (`file-browser-search-header.tsx`) to
    `PanelSearchHeader` (`panel-search-header.tsx`). Add `placeholder` and
    `closeLabel` props and the close button's `aria-label`. Update
    `file-browser-header.tsx` and `file-browser-toolbar.tsx`.
- New `changes-panel-file-filter.ts` with `normalizeChangesFileQuery`,
  `matchesChangesFileQuery`, and `filterChangesFiles` (which returns the same
  array for an empty query). It also holds `useFilteredTimelineProps` and
  `useChangesFileFilter(contextKey)`, which manages open, close, query,
  `deferredQuery`, the search-button ref, focus return, and context reset.
- `changes-panel-header.tsx`: an optional `fileFilter` prop. When it is active,
  return `PanelSearchHeader`. Otherwise add the search `PanelToolbarIconButton`
  after `PullDropdown` when `showDiffReview` is true. Do not grow
  `changes-panel-header-actions.tsx`, which is 590 lines.
- `changes-panel.tsx` and `mobile/mobile-changes-panel.tsx`: call the hook and
  pass `fileFilter` to the header and `fileQuery` to the body.
- `changes-panel-body.tsx`, `changes-panel-data.tsx` (`fileQuery` on
  `ChangesPanelBodyProps`), and `changes-panel-timeline-types.ts`: apply
  `useFilteredTimelineProps`. Add the no-match empty-state branch in
  `ChangesPanelTimeline`.
- `changes-panel-timeline-history.tsx` and `changes-timeline-history-model.ts`:
  pass `fileQuery` into commit sections, filter `detail.files` in
  `appendCommitFileRows`, and add the `"no-match"` status.
  `changes-timeline-history-row.tsx` renders that status.
- `apps/web/src/locales/*/task.json`: reuse `searchFiles` and `searchFiles2`.
  Add `closeSearch`, `changesFilterNoMatches`, and
  `changesFilterCommitNoMatches` to every locale, including `pseudo`. Do not
  use em dashes.

## Out of scope

Root files, section-level action semantics, review counts, persistence, Files
search behavior, and E2E. Task 02 owns E2E.

## Acceptance

1. Unit tests cover the matcher with a case-insensitive full-path match, an
   `oldPath` match, a whitespace-only query, and empty-query array identity.
   Tree tests show that matching ancestors remain and non-matching directories
   disappear. Hook tests show that close clears the query and that a
   `contextKey` change closes and resets.
2. Header component tests cover four cases. The search button is the last
   right-side action, has the "Search files" tooltip and name, and stays out of
   overflow at narrow widths. Activating it swaps in the search bar with a
   focused input. Escape or the close button restores the header with focus on
   the search button. `MobileChangesPanel` shows the same entry.
3. Timeline and body tests cover three cases. First, filtered unstaged, staged,
   and PR lists, with commits still visible. Second, the `"no-match"` commit
   status, with no detail fetch. Third, the global empty state and select-all
   that selects only matching keys.

## ASCII UI preview

Excerpt from the [combined preview](plan.md#ascii-ui-preview).

```text
UI-01 Closed
| Diff  Review  Walkthrough   feature/x  Pull  ...  [Q]        |  [Q] "Search files"

UI-02 Open, query "button"
| (Q) button_______________________________________  [x]       |  replaces header
| v Unstaged (12)                        Stage all   ...       |
|   v apps/web/components                                     |
|       button.tsx                                             |
| v Commits (4)                                                |
|   > fix: align toolbar                                       |
|   v feat: add icons                                          |
|       No files match the search                              |

UI-03 No match
| (Q) zzz__________________________________________  [x]       |
|            No files match "zzz"                              |

UI-04 Phone
closed: | [route] [eye]  ...  [Q] |   open: | (Q) button____  [ x ] |  44px targets
```

## Verification

Write the matcher, hook, and history-model tests first, and confirm that they
fail.

```bash
(cd apps/web && pnpm exec vitest run components/task/changes-panel-file-filter.test.ts components/task/changes-panel-header.test.tsx components/task/changes-timeline-model.test.ts components/task/changes-panel-timeline-history.test.tsx components/task/changes-panel-body-context.test.tsx components/task/mobile/mobile-changes-panel.test.tsx)
(cd apps/web && pnpm run lint && pnpm run lint:i18n && pnpm run typecheck)
```

## Likely files

- `apps/web/components/task/panel-toolbar-icon-button.tsx` (moved)
- `apps/web/components/task/panel-search-header.tsx` (renamed)
- `apps/web/components/task/file-browser-toolbar.tsx`, `file-browser-header.tsx`
- `apps/web/components/task/changes-panel-file-filter.ts` (+ `.test.ts`)
- `apps/web/components/task/changes-panel-header.tsx` (+ `.test.tsx`)
- `apps/web/components/task/changes-panel.tsx`, `mobile/mobile-changes-panel.tsx`
- `apps/web/components/task/changes-panel-body.tsx`, `changes-panel-data.tsx`,
  `changes-panel-timeline-types.ts`
- `apps/web/components/task/changes-panel-timeline-history.tsx`,
  `changes-timeline-history-model.ts`, `changes-timeline-history-row.tsx`
- `apps/web/src/locales/*/task.json`

## Results

Status: complete.

- Extracted `PanelToolbarIconButton` and `PanelSearchHeader`; the Files panel
  uses both with unchanged search behavior, and the search bar close button now
  has an accessible name.
- Added `changes-panel-file-filter.ts` with the normalized path matcher, the
  identity-preserving empty-query filter, deferred query state, context reset,
  focus return, and the filtered timeline projection. The reset writes the
  closed state back to the stored snapshot, so revisiting a previous task or
  environment cannot restore its old query.
- Wired the header entry and search-bar swap into `ChangesPanelHeader`; the
  button is the last right-side action, outside the overflow menu, and only
  appears when the panel has reviewable content.
- Filtered working-tree, provider, and loaded commit file lists before the row
  models, kept commit rows visible, added the commit `"no-match"` status and the
  panel no-match empty state, and kept section counts and review progress on the
  complete collection. The empty state also requires no PR commits, so provider
  commit history stays visible when no PR file matches.
- Added `closeSearch`, `changesFilterNoMatches`, and
  `changesFilterCommitNoMatches` to every locale, including `pseudo`.

Review remediation: the filter now preserves working-tree disclosure state
through the no-match state, keeps complete per-repository counts for
working-tree and PR sections, offers search for provider-only history, keeps a
focusable search trigger after live updates empty the panel, and exposes
no-match results through polite live regions. The E2E specs restore persisted
layout settings and verify a seeded nonmatching file.

Verification: the six focused Vitest suites pass (58 tests), and
`pnpm run lint`, `pnpm run lint:i18n`, and `pnpm run typecheck` pass in
`apps/web`.
