---
status: active
system: ui
created: 2026-12-11
owners:
  - kandev
---

# Changes File Filter Requirements

## Purpose and ownership

In workspaces with many changed files, scanning the Changes tree for one file
is slow. Users need a path filter that narrows the visible Changes file rows.
UI owns this view-only presentation contract. Workspaces and integrations keep
Git data, mutation, and provider-file ownership.

The [bounded Changes rendering](bounded-changes-rendering.md) contract still
applies to the filtered collection. This filter is an explicit user choice. It
is not the silent file exclusion that AC-UI-BOUNDED-CHANGES-001.3 forbids.

Source request: [kdlbs/kandev#5823](https://github.com/kdlbs/kandev/issues/5823).

## Terms

- **Query:** The trimmed text in the Changes search bar input.
- **Match:** A file whose current path, or previous path for a rename, contains
  the query. Matching ignores letter case.
- **Filtered file sections:** Unstaged files, staged files, provider (PR) files,
  and the file lists inside expanded commits.

## Requirements

### REQ-UI-CHANGES-FILE-FILTER-001: Changes path filter

**Intent:** As a user reviewing many changes, I want to type part of a file path,
so that I can find a file in the Changes tree quickly.

#### Acceptance criteria

- **AC-UI-CHANGES-FILE-FILTER-001.1:** When the Changes panel has at least one
  working-tree file, provider file, or commit, the Changes header shall show a
  "Search files" icon button with a matching tooltip and accessible name. It
  shall be the last header action and stay out of the overflow menu. This
  matches the Files panel's search entry point.
- **AC-UI-CHANGES-FILE-FILTER-001.11:** When the user activates the search
  button, the system shall replace the Changes header with a search bar. The
  bar shall contain a search icon, a focused text input, and a close button, as
  the Files panel search bar does. The search bar shall stay visible while the
  content scrolls on desktop and phone.
- **AC-UI-CHANGES-FILE-FILTER-001.2:** When the query is not empty, the system
  shall show only matching files in the filtered file sections. Matching shall
  use the full repository-relative path, not only the file name. For example,
  `web/button` shall match `apps/web/button.tsx`. A case-only difference such
  as `BUTTON` shall also match.
- **AC-UI-CHANGES-FILE-FILTER-001.3:** In tree layout, the system shall show
  each ancestor directory of a matching file and no directory without a
  matching descendant. Collapsed directories shall keep their collapsed state.
- **AC-UI-CHANGES-FILE-FILTER-001.4:** Commit rows shall stay visible while a
  query is active. An expanded commit with loaded files shall list only its
  matching files. When none of its loaded files match, the commit shall show a
  localized "no matching files" status. Typing a query shall not fetch commit
  details.
- **AC-UI-CHANGES-FILE-FILTER-001.5:** When a query matches no file in any
  filtered file section and no commit exists, the system shall show a localized
  empty state. The empty state shall name the query and keep the search bar
  open.
- **AC-UI-CHANGES-FILE-FILTER-001.6:** When the user closes search with the
  close button or the Escape key, the system shall clear the query. It shall
  restore the normal Changes header and the full tree with its previous
  expansion state, and move focus to the search button. The search and close
  buttons shall have accessible names and touch targets of at least 44px on
  phone and coarse-pointer devices.
- **AC-UI-CHANGES-FILE-FILTER-001.7:** While a query is active, range selection,
  select-all, and selection-based stage, unstage, and discard actions shall
  target only matching files. File rows hidden by the filter shall not be
  selected.
- **AC-UI-CHANGES-FILE-FILTER-001.8:** Section-level actions such as Stage all,
  Unstage all, and Commit shall keep their existing complete-section targets.
  Section and review counts shall keep reporting the complete collection.
- **AC-UI-CHANGES-FILE-FILTER-001.9:** When the task or environment changes,
  the system shall close search and reset the query to empty. Neither the
  search state nor the query shall persist across page reloads.
- **AC-UI-CHANGES-FILE-FILTER-001.10:** With 50,000 working-tree files, typing
  a query shall keep the input responsive. Each keystroke shall appear in the
  input before the filtered rows update, and the panel shall stay operable.

## Compatibility and exclusions

Existing section order, layout preferences, expansion defaults, review
progress, and Git confirmation dialogs stay unchanged. With an empty query,
the Changes panel behaves exactly as before.

Workspace root files, commit messages, diff contents, the Files browser,
fuzzy or glob matching, server-side search, and saved queries are outside this
contract.

## System design

- [Changes file filter](../system-design/changes-file-filter.md)

## Implementation plans

- [Changes file filter](../../../plans/changes-file-filter/plan.md)
