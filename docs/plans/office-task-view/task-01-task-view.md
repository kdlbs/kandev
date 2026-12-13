---
id: "01-task-view"
title: "Group, filter and restore the Office task view"
status: done
wave: 1
depends_on: []
plan: plan.md
requirements:
  - REQ-OFFICE-TASK-VIEW-001
acceptance_criteria:
  - AC-OFFICE-TASK-VIEW-001.1
  - AC-OFFICE-TASK-VIEW-001.2
  - AC-OFFICE-TASK-VIEW-001.3
  - AC-OFFICE-TASK-VIEW-001.4
  - AC-OFFICE-TASK-VIEW-001.5
system_design:
  - ../../specs/office/system-design/task-view.md
---

# Implement the Office Tasks view

1. Wire each group option in tasks-list, tasks-content and use-tasks-tree.
   Cover sorting, orphans, empty assignments and collapse across groups.
2. Expose the workspace project selector in task-filters. Check list and
   board with a match beyond the initial unfiltered page.
3. Use workspace-scoped user settings for filters and validated browser storage
   for presentation choices. Import old local filters only into an absent entry.
   Exercise sort direction independently from sort field.
4. Guard task page writes against a later workspace, query, or first-page request.
5. Use a touch-sized filter button and a drawer on phones. Cover selection and
   reload through the phone controls.

Use the existing Office pagination endpoint and board controls. The work order
covers the Office Tasks toolbar, listing, and workspace-specific filters.

## ASCII UI preview

UI-01, Office > Tasks after refresh. Project names and task titles are illustrative.

```text
[Filter]  [Sort: Title, ascending]  [Group by: Project]
What Remains
  Combat lab
WildStar
  Outpost patrol
```

Opening Filter exposes Project with All and one entry per workspace project.
Selecting WildStar leaves only its section. The phone toolbar opens a drawer
with the same choices and one scroll area. Group headings are accessible headings.

```text
Phone, Office > Tasks
[New Task]  [Show system tasks]
[Search]
[List] [Board] [Nesting] [Filter] [Sort] [Group by]
WildStar
  Outpost patrol

Filter drawer
  Project [WildStar]
  Status and priority
  [Clear filters]
```

## Verification

Run from the repository root. The browser cases verify grouped rows, the saved
project after a reload, pagination, and touch access to the filter.

```sh
pnpm --dir apps install --frozen-lockfile
pnpm --dir apps/web exec playwright install --with-deps chromium
go -C apps/backend test -trimpath ./internal/user/...
pnpm --dir apps/web exec vitest run app/office/tasks/use-tasks-tree.test.ts \
  app/office/tasks/task-view-preferences.test.ts app/office/tasks/task-filter-settings.test.ts \
  app/office/tasks/use-paginated-tasks.test.ts
pnpm --dir apps/web typecheck
pnpm --dir apps/web e2e:run --host --project chromium tests/office/task-view.spec.ts
pnpm --dir apps/web e2e:run --host --project mobile-chrome tests/office/mobile-office-task-filters.spec.ts
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Contributor validation

Frontend lint, typecheck, E2E build and all nine focused unit tests passed.
The Chromium regression used a disposable backend and three projects. It
verified grouping, reload, row order and fetching the second page of a
project-filtered board. The tree regression used 50 distinct project IDs.
On Windows the browser run used the existing backend binary with global
setup skipped and a foreground fixture child process.

## Review fixes validation

- The focused Vitest run passed 85 tests. The pagination tests held an old
  response until the new query completed. The tree test verified the order of
  a child whose parent belongs to another group.
- The backend user package tests passed. The HTTP regression verified workspace
  access, independent workspace filters, and retention of an explicit clear
  during a later import.
- Desktop Chromium and the Pixel 5 Playwright project each passed the focused
  Office Tasks case. Both restored a project filter after reload. The desktop
  case selected a project absent from the first unfiltered page and loaded
  additional cards for that project. The phone case verified the filter drawer
  and touch target sizes.
- Typechecking, changed-file lint, settings catalog checks, specification
  validation, and public documentation validation passed.
- The desktop and phone browser cases verified that priority headings follow
  metadata order. The desktop case also verified that a child task stays
  visible under Unknown when its parent is outside the search results.
- The Office Tasks pseudo-locale case verified that the page renders a
  translated workspace selection prompt when no workspace is active.
