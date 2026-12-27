---
id: "03-list-multi-value-scope"
specification_version: 1
title: "List view multi-value scope"
status: pending
wave: 3
depends_on:
  - 01-workflow-selection-setting
finishes_after:
  - 02-board-multi-select-controls
plan: "plan.md"
requirements:
  - REQ-UI-BOARD-MULTI-SELECT-FILTERS-004
acceptance_criteria:
  - AC-UI-BOARD-MULTI-SELECT-FILTERS-004.1
  - AC-UI-BOARD-MULTI-SELECT-FILTERS-004.2
  - AC-UI-BOARD-MULTI-SELECT-FILTERS-004.3
  - AC-UI-BOARD-MULTI-SELECT-FILTERS-004.4
  - AC-UI-BOARD-MULTI-SELECT-FILTERS-004.5
  - AC-UI-BOARD-MULTI-SELECT-FILTERS-004.6
  - AC-UI-BOARD-MULTI-SELECT-FILTERS-004.7
  - AC-UI-BOARD-MULTI-SELECT-FILTERS-004.8
system_design:
  - ../../specs/ui/system-design/board-multi-select-filters.md
---

# Task 03: List view multi-value scope

## Summary

Let the workspace task-list endpoint accept repeated `workflow_id` and
`repository_id`, and make the Tasks list send the selected sets.

## In scope

- Handler, service and store signature change to slices (search and non-search
  paths, boot query); web API helper, `tasks-list-query.ts` arrays and URL form,
  `tasks-list-filters.tsx` controls and chips (non-phone page; phone List is out of scope),
  query state and `persistScope`.

- Round-4 closures R4-04, R4-10: a failed boot list read withholds rows and leaves
  authority unset so the client loads the lists then queries; boot rows are used only
  on URLs without scope parameters; boot treats a selection stored under another
  workspace as empty; the failed state shows only when no list ever loaded.

## Out of scope

Board projection, settings contract, command-panel behaviour beyond the
exactly-one rule.

## Acceptance

- Repeated parameters OR within and AND across, single occurrence unchanged,
  total counts each task once, over 500 distinct values is a 400, duplicates collapse first.
- First paint of the Tasks list matches the persisted multi-selection; URL
  repeated params restore the scope on reload and Back.
- Changing a selection resets to page one and ignores stale replies.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/task/handlers/task_http_handlers.go","apps/web/lib/api/domains/kanban-api.ts","apps/web/app/tasks/tasks-page-desktop-client.tsx","apps/web/e2e/tests/task/multi-select-list-filters.spec.ts"],"scenarios":[{"id":"repeated-params","ac":["AC-UI-BOARD-MULTI-SELECT-FILTERS-004.2","AC-UI-BOARD-MULTI-SELECT-FILTERS-004.3"],"owner":"03-list-multi-value-scope","setup":"tasks across three workflows and two repositories, one task linked to both repositories","action":"list with two workflow_id, two repository_id, empty values, 501 values, command panel with two","expected":"OR within, AND across, task counted once, 400 for oversize and multi command panel","check":"go test handler and store cases","surfaces":[]},{"id":"list-selection","ac":["AC-UI-BOARD-MULTI-SELECT-FILTERS-004.1","AC-UI-BOARD-MULTI-SELECT-FILTERS-004.4","AC-UI-BOARD-MULTI-SELECT-FILTERS-004.5"],"owner":"03-list-multi-value-scope","setup":"Tasks list with two workflows selected and a slow older reply","action":"change selection, load page two, change again","expected":"first page rows for new selection, stale reply ignored, URL single params and repeated params restore scope on reload","check":"vitest query state plus managed Playwright chromium","surfaces":["desktop"]},{"id":"list-unavailable-state","ac":["AC-UI-BOARD-MULTI-SELECT-FILTERS-004.6"],"owner":"03-list-multi-value-scope","setup":"persisted workflow selection holds one existing and one deleted ID, plus a hidden workflow selected; second case: workflow list still loading","action":"open the Tasks page, wait for lists, remove the chip; separately load while the list is pending","expected":"unavailable state and no list request while any ID is absent, hidden workflow resolves with its name, persisted dead ID is not auto-pruned, chip removal or All resolves it; while lists are pending the loading state shows and no request is sent","check":"vitest query state plus managed Playwright chromium","surfaces":["desktop"]},{"id":"list-boot-first-paint","ac":["AC-UI-BOARD-MULTI-SELECT-FILTERS-004.7","AC-UI-BOARD-MULTI-SELECT-FILTERS-004.8"],"owner":"03-list-multi-value-scope","setup":"persisted selections with one absent ID, and a valid selection; tasks matching a search by title and by a linked repository name","action":"load the Tasks page server-side, search with a repository selection","expected":"absent ID gives no boot rows and the unavailable state at first paint, valid selection paints the same rows the client query returns, search matches only selected linked repositories","check":"go test boot data and store cases plus vitest","surfaces":["desktop"]}]}
```

## Verification

```bash
(cd apps/backend && go test ./internal/task/... -count=1)
(cd apps/web && pnpm exec vitest run app/tasks lib/api/domains)
(cd apps/web && NODE_OPTIONS=--max-old-space-size=8192 pnpm run typecheck)
(cd apps/web && pnpm e2e:run --project chromium tests/task/multi-select-list-filters.spec.ts)
```

## Files likely touched

- `apps/backend/internal/task/handlers/task_http_handlers.go`, service and sqlite store list query
- `apps/web/lib/api/domains/kanban-api.ts`, `apps/web/app/tasks/tasks-page-desktop-client.tsx`, `tasks-list-filters.tsx`, `tasks-list-filters-drawer.tsx`, `apps/web/lib/tasks/tasks-list-query.ts`, `apps/backend/internal/backendapp/boot_state_routes.go`
- `apps/web/e2e/tests/task/multi-select-list-filters.spec.ts` (new)

## Dependencies

Task 01; completion follows Task 02.

## Risks

- Search keeps its joined-row repository semantics (`004.8`).
- Several callers of the list service signature.

## Parallelism

`sequential`

## Inputs

- System design `List view`.

## Results

Pending.
