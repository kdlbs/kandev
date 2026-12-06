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
system_design:
  - ../../specs/office/system-design/task-view.md
---

# Implement the Office Tasks view

1. Wire each group option in tasks-list, tasks-content and use-tasks-tree.
   Cover sorting, orphans, empty assignments and collapse across groups.
2. Expose the workspace project selector in task-filters. Check list and
   board with a match beyond the initial unfiltered page.
3. Replace filter-only hydration in tasks-list with validated preferences.
   Test legacy storage, malformed data, reload and switching workspaces.
   Exercise sort direction independently from sort field.

Use existing Office slice defaults, pagination and board behavior. Scope is
the Office Tasks toolbar and list. Agent scheduling and synchronized
account preferences are outside this work order.

## ASCII UI preview

UI-01, Office > Tasks after refresh. Project names and task titles are illustrative.

```text
[Filter]  [Sort: Title, ascending]  [Group by: Project]
What Remains
  Combat lab
WildStar
  Outpost patrol
```

Opening Filter exposes Project with All projects and one entry per workspace project.
Selecting WildStar leaves only its section. Phone uses the same section order and
a viewport-bounded, scrollable filter popover. Group headings are accessible headings.

## Verification

Run from apps/web. Seed the browser test with at least three named projects and verify
both the selected controls and rendered order after a real page reload.

```sh
pnpm exec vitest run app/office/tasks/use-tasks-tree.test.ts app/office/tasks/task-view-preferences.test.ts
pnpm run lint
pnpm run typecheck
pnpm run build:e2e
pnpm exec playwright test tests/office/task-view.spec.ts --config=e2e/playwright.config.ts --project=chromium --workers=1
```


## Results

Frontend lint, typecheck, E2E build and all nine focused unit tests passed.
The Chromium regression used a disposable backend and three projects. It
verified grouping, reload, row order and fetching the second page of a
project-filtered board. The tree regression used 50 distinct project IDs.
On Windows the browser run used the existing backend binary with global
setup skipped and a foreground fixture child process.
