---
created: 2026-12-30
status: implemented
requirements:
  - REQ-UI-SIDEBAR-PRIORITY-SORT-001
system_design:
  - ../../specs/ui/system-design/sidebar-running-first-activity-sort.md
legacy_specs: []
---

# Implementation Plan: Sidebar priority sort

## Overview

Fix [#6485](https://github.com/kdlbs/kandev/issues/6485). The board can sort cards
by priority, the sidebar cannot. Add Priority to the existing
[sort chain](../../specs/ui/requirements/sidebar-running-first-activity-sort.md)
in one vertical change, with the same order in local data and in server pages.

## Scope

### In scope

- `priority` as a sort key in saved views, drafts, the server query and local evaluation.
- The rule in the desktop and phone sort editor, starting as Highest first.
- Its texts in every supported locale and one row in the public sort table.

### Out of scope

- Default views, board sorting, priority icons and priority filters.
- Subtree aggregation. A critical subtask does not promote its parent.
- Schema, migration and settings changes.

## Technical approach

**Server.** Accept the key in `sidebar_task_view.go`. When the chain contains it,
`sidebarPriorityFields` projects a numeric `priority_rank` into the candidate
rows, the same way the color rank works. `sidebar_task_query_page_sql.go` orders
by that column before paging. Both SQL dialects use the same `CASE`.

**Web.** `applySort` and `sidebar-local-order.ts` compare with the board's
`priorityRank`. `task-overview-coverage.ts` requires the `priority` field, so an
incomplete snapshot falls back to the server. The key joins the existing lists
that validate stored views.

**Editor.** `sort-picker.tsx` offers the field and `sort-chain-rule-card.tsx`
names its two directions. New Priority rules start descending, like the date fields.

**Live updates.** A priority change arrives as `task.updated`, which already
refreshes both paths. No new event or client option.

## ASCII UI preview

UI-01. Sidebar grouped by step, desktop and phone. Covers
AC-UI-SIDEBAR-PRIORITY-SORT-001.2 and AC-UI-SIDEBAR-PRIORITY-SORT-001.5.

```text
Before (Newest first)       After (Priority, then Title)
  Todo                        Todo
    rename a label   low        payment outage    critical
    update the guide medium     update the guide  medium
    payment outage   critical   rename a label    low
```

UI-02. Sort section of the view editor, desktop and phone. Covers
AC-UI-SIDEBAR-PRIORITY-SORT-001.1 and AC-UI-SIDEBAR-PRIORITY-SORT-001.6.

```text
  Sort                         desktop, one line per rule
  [ Priority  v ] [ Highest first v ] ... x
  [ Title     v ] [ Ascending     v ] ... x
  + Add sort

  Sort                         phone, fields stacked in each rule
  Sort field 1          ... x
  [ Priority       v ]
  [ Highest first  v ]
```

Required: Priority is one more field in the existing picker, and the phone
direction control keeps its 44 px touch target. The priority words in UI-01 are
illustrative. Task rows keep their current look.

## Tests

| Criterion | Evidence |
| --- | --- |
| 001.1 | `sort-chain-editor.test.tsx`: offered once, starts as Highest first, can be reversed |
| 001.2, 001.3, 001.4 | Shared `priority` cases in `sidebar-local-conformance.json`, run by `TestSidebarLocalViewSQLiteConformance` and `sidebar-local-conformance.test.ts` |
| 001.3 | `TestSidebarPriorityRanksBeforePaging` on SQLite and PostgreSQL; `task-overview-coverage.test.ts` |
| 001.6 | `sidebar_task_view_test.go`, `sidebar-sort-chain.test.ts`, `ui-slice-migration.test.ts` |

## E2E tests

| Criterion | Test |
| --- | --- |
| 001.1, 001.2, 001.3, 001.5, 001.6 | `sidebar-priority-sort.spec.ts` (`chromium`), once with local data and once with server pages |
| 001.1, 001.2, 001.5, 001.6 | `mobile-sidebar-priority-sort.spec.ts` (`mobile-chrome`) |

`sidebar-running-first-activity-sort.spec.ts` and its phone version stay as controls.

## Work orders

- [x] [Task 01: Sort sidebar tasks by priority](task-01-priority-rule.md)

## Verification results

- The new web and Go tests failed before the change for the expected reason.
- 1233 focused web tests in 121 files passed, with typecheck, lint and locale checks.
- The Go sidebar tests passed on SQLite and PostgreSQL 17. Go lint found no issues.
- Three new browser tests passed: desktop with local data, desktop with server
  pages, and phone. The four running-first browser tests still passed as controls.
- Review found that the first local browser run used server pages, because it opened
  the task directly. The local runs now start on the board and assert that no
  priority query reaches the server. All checks were repeated, without code changes.
- The phone journey uses mobile Chrome emulation.

## Risks

- A server page that ranks after slicing would look right on short lists. The
  paging test puts the critical task outside the first page.
- An older Kandev does not know the new key. It drops that rule from the view and
  shows its existing warning, as with earlier sort keys.
