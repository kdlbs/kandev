---
id: "02-filter-e2e"
title: "Changes file filter desktop and phone E2E"
status: complete
wave: 2
depends_on:
  - "01-filter-model-and-input"
plan: "plan.md"
requirements:
  - REQ-UI-CHANGES-FILE-FILTER-001
  - REQ-UI-BOUNDED-CHANGES-001
acceptance_criteria:
  - AC-UI-CHANGES-FILE-FILTER-001.1
  - AC-UI-CHANGES-FILE-FILTER-001.2
  - AC-UI-CHANGES-FILE-FILTER-001.4
  - AC-UI-CHANGES-FILE-FILTER-001.5
  - AC-UI-CHANGES-FILE-FILTER-001.6
  - AC-UI-CHANGES-FILE-FILTER-001.10
  - AC-UI-CHANGES-FILE-FILTER-001.11
  - AC-UI-BOUNDED-CHANGES-001.6
  - AC-UI-BOUNDED-CHANGES-001.8
system_design:
  - ../../specs/ui/system-design/changes-file-filter.md
  - ../../specs/ui/system-design/bounded-changes-rendering.md
---

# Task 02: Changes File Filter Desktop and Phone E2E

## Summary

Prove the filter end to end against a real workspace on desktop Chromium and
the mobile-chrome project.

## In scope

- New `apps/web/e2e/tests/git/changes-file-filter.spec.ts`. Seed unstaged,
  staged, and committed files in nested directories. Type a mixed-case partial
  path. First, open search from the header's "Search files" button and assert
  its tooltip. Then assert the search bar replaces the header with a focused
  input. Assert matching rows, kept ancestors, visible commit rows, the expanded
  commit's filtered list and its "no-match" status, and the global empty state.
  Finally, assert that the close button and Escape restore the header and full
  tree, with focus on the search button.
- New `apps/web/e2e/tests/git/mobile-changes-file-filter.spec.ts`. Check the
  same flow in `MobileChangesPanel`. The search button is visible outside the
  overflow menu. The search bar stays fixed while content scrolls. The search
  and close targets are at least 44px, and there is one content scroller.
- A large-collection check that reuses `tests/git/large-changes-helpers.ts`.
  With the virtualization fixture, typing keeps the input value in sync, and the
  filtered rows are contiguous with no overlapping bounding boxes.
- Run the existing Files search and panel-toolbar specs to show that the
  shared button and search-bar extraction did not change them.
- If `/docs-maintainer` finds a public Changes panel page, add one sentence
  about the filter there.

## Out of scope

Production behavior changes beyond defects found by these tests. Fix those in
task 01's files and record them in Results.

## Acceptance

1. Both specs pass locally with the commands below and use no fixed sleeps.
2. Rendered desktop and phone screenshots match the structure of UI-01 to UI-04.
   Record any difference in Results.

## ASCII UI preview

See [UI-01 to UI-04 in the plan](plan.md#ascii-ui-preview).

## Verification

```bash
(cd apps/web && pnpm e2e:run --project chromium tests/git/changes-file-filter.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/git/mobile-changes-file-filter.spec.ts)
(cd apps/web && pnpm e2e:run --project chromium tests/task/file-tree-search.spec.ts tests/panel-toolbars.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/mobile-panel-toolbars.spec.ts)
(cd apps/web && pnpm run lint:e2e-sleeps)
```

## Likely files

- `apps/web/e2e/tests/git/changes-file-filter.spec.ts`
- `apps/web/e2e/tests/git/mobile-changes-file-filter.spec.ts`
- `apps/web/e2e/tests/git/large-changes-helpers.ts` (reuse only)

## Results

Status: complete.

- Added `apps/web/e2e/tests/git/changes-file-filter.spec.ts`: search entry and
  tooltip, the focused search bar replacing the header, mixed-case partial path
  filtering across unstaged, staged, and commit files in tree layout, complete
  section counts while filtered, visible commit rows, the filtered expanded
  commit list and its `"no-match"` status, the global empty state, close and
  Escape focus return, and the 50,000-file virtualization check.
- Added `apps/web/e2e/tests/git/mobile-changes-file-filter.spec.ts`: search
  entry outside overflow, 44px search and close targets, one content scroller,
  the search bar staying fixed while content scrolls, filtered rows, the empty
  state, and Escape focus return.
- Reused `tests/git/large-changes-helpers.ts` and
  `tests/git/changes-commit-spacing-helpers.ts`.
- Added one sentence about the filter to `docs/public/sessions-and-review.md`.

Verification on the host runner after the E2E build:

- `chromium tests/git/changes-file-filter.spec.ts`: 3 passed.
- `mobile-chrome tests/git/mobile-changes-file-filter.spec.ts`: 1 passed.
- `chromium tests/task/file-tree-search.spec.ts tests/panel-toolbars.spec.ts`:
  12 passed.
- `mobile-chrome tests/mobile-panel-toolbars.spec.ts`: 5 passed.
- `pnpm run lint:e2e-sleeps`: passed.
- `python3 scripts/list-docs.py validate`: passed (495 decisions, 2266
  specifications).
- `python3 scripts/lint-spec-files.py --all`: passed for every specification
  file.
