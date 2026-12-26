---
created: 2026-12-22
status: draft
requirements:
  - REQ-UI-BOARD-MULTI-SELECT-FILTERS-001
  - REQ-UI-BOARD-MULTI-SELECT-FILTERS-002
  - REQ-UI-BOARD-MULTI-SELECT-FILTERS-003
  - REQ-UI-BOARD-MULTI-SELECT-FILTERS-004
system_design:
  - ../../specs/ui/system-design/board-multi-select-filters.md
legacy_specs: []
---

# Implementation Plan: Board multi-select workflow and repository filters

## Overview

Make the workflow and repository display filters multi-select. Order: first the
persisted workflow set with its legacy migration (everything reads it), then the
board and phone controls, summary and swimlane behaviour, then the List view
query. Each order leaves a working product: after 01 the old single-select
control still works over the new set, after 02 the board is complete, 03 extends
the List.

## Scope

### In scope

- `workflow_filter_ids` setting, legacy compatibility, boot payload.
- Desktop and phone checkbox controls, summary, i18n in all locales.
- Swimlane subset rendering, subset reorder, demand limiting, URL rule.
- List endpoint repeated `workflow_id` and `repository_id` parameters, the Tasks
  list scope controls and URL form, and the Tasks page boot query.

### Out of scope

Presets, plugin filters, per-workspace remembered selections, priority and sort
changes (see the requirement's Out of scope).

## UI preview

UI-01 desktop display popover, Filters expanded (names illustrative):

```text
Filters   Fix / Chore, New Feature Dev, kandev, All priorities
+--------------------------------------+
| Workflow                             |
| [ ] All Workflows                    |
| [x] Fix / Chore                      |
| [x] New Feature Dev                  |
| [ ] Research                         |
|--------------------------------------|
| Repository                           |
| [ ] All repositories                 |
| [x] kandev                           |
| [ ] kandev-plugin-template           |
|--------------------------------------|
| Priority                             |
| [ ] Critical  [ ] High ...           |
+--------------------------------------+
```

UI-01 phone: the same rows in the display options sheet, one per line, each row
at least 44px tall, All row first, no horizontal overflow. Empty selection shows
`[x] All Workflows` and the "All" summary. Covers AC-UI-BOARD-MULTI-SELECT-FILTERS-002.1,
.2 and .3. Spacing and names are illustrative; row order is required.

## Tests

| Acceptance criteria | Evidence |
| --- | --- |
| `001.3` to `001.5` | Go service and store tests: legacy-only, ids-only, both, disagree, over-limit, omitted vs empty |
| `001.6`, `001.7`, `001.8`, `001.9` | Vitest on `use-user-display-settings` and `effectiveWorkflowSelection` |
| `002.3`, `002.4` | Vitest on `display-settings-summary` |
| `002.1`, `002.2`, `002.5`, `002.7` | Vitest component tests plus desktop and phone Playwright |
| `003.*` | Vitest on `workflow-swimlanes`, subset reorder merge, `swimlane-container`; Playwright board flow |
| `004.*` | Go handler and store tests (repeat, empty, dedupe, over-limit, command panel, search with repository filter, boot query) and a List Playwright flow with URL reload |
| `001.4`, `001.6`, `001.7`, `001.10` | Go legacy-only equal-value case; Vitest prune guards (hidden workflows, empty repository list, workspace change), write queue order, rapid on/off toggle |
| `001.1`, `001.2`, `003.8` | Playwright: select, reload, persisted readback, URL |

## E2E tests

Desktop (`chromium`) and phone (`mobile-chrome`): seed two workflows with tasks
in two repositories; select both workflows and one repository; assert lanes,
summary text, persisted readback after reload via the settings API, drag
reorder persisting, All row reset. The Tasks List flow runs on desktop only (phone List is out of scope). Reuse `apps/web/e2e/tests/kanban/workflow-filter.spec.ts`
fixtures.

## Work orders

- [ ] [Task 01: Workflow selection setting and migration](task-01-workflow-selection-setting.md)
- [ ] [Task 02: Board and phone multi-select controls and swimlanes](task-02-board-multi-select-controls.md)
- [ ] [Task 03: List view multi-value scope](task-03-list-multi-value-scope.md)

Sequential: 01 then 02 then 03. 03 depends on 01 only for the persisted set and
may run after 02.

## Risks

- Many readers of `workflows.activeId`; keep it derived from the set.
- Settings writes need an ordered queue and call-time store reads; the current persist path has neither.
- Prune must not delete hidden workflows on pages that do not load them.
- Service signature change for the list query touches several callers.
- Locale files: nine locales must change together.
