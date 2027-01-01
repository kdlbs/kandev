---
created: 2026-12-31
status: implemented
requirements:
  - REQ-UI-SIDEBAR-TASK-ROW-PRESENTATION-001
system_design:
  - ../../specs/ui/system-design/sidebar-task-row-presentation.md
legacy_specs: []
---

# Implementation Plan: Repository count in task rows

## Overview

Add [#6515](https://github.com/kdlbs/kandev/issues/6515). A task row in the sidebar
names one repository, also when the task has several. The board card shows them all.
Add the [number of the others](../../specs/ui/requirements/sidebar-task-row-presentation.md#req-ui-sidebar-task-row-presentation-001-configurable-task-row-presentation)
to the row and make every name reachable, in one vertical change.

## Scope

### In scope

- The repository detail of the shared task row, on desktop, tablet and phone, also for archived tasks.
- The list of names in the task actions menu where there is no hover.
- The repository badge of the recent task switcher.
- A paragraph in the public docs.

### Out of scope

- Tasks with one repository and lists grouped by repository. They stay as they are.
- The board card, the task list page and the task top bar.
- Repository filters, grouping and attachment order.
- API, stored data and new texts. The list and the heading exist already.

## Technical approach

**Row.** `TaskItemStatsRow` receives `TaskSwitcherItem.repositories`, which both
sidebar projections already fill. With more than one name it renders
`RepositoryCountLabel`: a name that can shrink, a count that cannot, a tooltip with
one name per line, and hidden text with all names.

**Menu.** `TaskMenuRepositories` shows the same list above the actions on phone
layouts and with a coarse pointer, only when the row shows the count.

**Recent tasks.** The switcher resolves the names of a loaded task and keeps them in
its browser-local visit entry for tasks that are not loaded.

## ASCII UI preview

UI-01. Task rows in a list that is not grouped by repository, desktop and phone.
Covers AC-UI-SIDEBAR-TASK-ROW-PRESENTATION-001.18 and
AC-UI-SIDEBAR-TASK-ROW-PRESENTATION-001.19.

```text
Before                          After
  Fix the login page              Fix the login page
  5m ago  cloud-app               5m ago  cloud-app
  Add the export button           Add the export button      +-----------+
  5m ago  cloud-app               5m ago  cloud-app +2  <--  | cloud-app |
  Move the network rules          Move the network rules     | cloud-api |
  5m ago  infrastructure-mod...   5m ago  infrastruc... +1   | cloud-web |
                                                             +-----------+
```

UI-02. The task actions menu on a phone or tablet. Covers
AC-UI-SIDEBAR-TASK-ROW-PRESENTATION-001.20.

```text
  Task actions                    [x]
  Add the export button
  -----------------------------------
  Repositories
  cloud-app
  cloud-api
  cloud-web
  -----------------------------------
  Pin
  Color                             >
```

Required: the count stays visible beside a shortened name. The list opens below the label, so
the title of the row stays readable. A desktop row keeps its height.
On a phone the row stays the only touch target of the label.

## Tests

| Criterion | Evidence |
| --- | --- |
| 001.18, 001.19 | `task-item-repository.test.tsx`, `task-switcher-repository-labels.test.tsx` |
| 001.20 | `task-menu-repositories.test.tsx` |
| 001.21 | `recent-task-switcher-model.test.ts`, `recent-tasks.test.ts` |

## E2E tests

| Criterion | Test |
| --- | --- |
| 001.18, 001.19, 001.21 | `sidebar-repository-count.spec.ts` (`chromium`) |
| 001.18, 001.20 | `mobile-sidebar-repository-count.spec.ts` (`mobile-chrome`) |

The existing sidebar layout, keyboard, title width, recent task and phone menu tests stay as controls.

## Work orders

- [x] [Task 01: Count and list the repositories](task-01-repository-count.md)

## Verification results

- 37,751 web tests passed, with typecheck, lint and locale checks. 24 more failed on this
  machine the same way as on the base commit.
- Two new browser tests passed, one on desktop and one on the emulated phone. The existing
  sidebar, recent task and phone menu tests passed as controls: 19 on desktop and 33 on the
  emulated phone.
- After the review, 11,142 web tests of the task, sidebar and store code and all browser tests
  above passed again on the final code.
- By hand in a running copy: up to six repositories, long names, no repository, archived
  tasks, tablet, dark theme, keyboard only, a second language and a grouped list.

## Risks

- The label of a task with several repositories is one more tab stop in its row. The
  queue indicators beside it work the same way.
