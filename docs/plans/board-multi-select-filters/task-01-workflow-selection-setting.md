---
id: "01-workflow-selection-setting"
specification_version: 1
title: "Workflow selection setting and migration"
status: pending
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-BOARD-MULTI-SELECT-FILTERS-001
acceptance_criteria:
  - AC-UI-BOARD-MULTI-SELECT-FILTERS-001.1
  - AC-UI-BOARD-MULTI-SELECT-FILTERS-001.2
  - AC-UI-BOARD-MULTI-SELECT-FILTERS-001.3
  - AC-UI-BOARD-MULTI-SELECT-FILTERS-001.4
  - AC-UI-BOARD-MULTI-SELECT-FILTERS-001.5
  - AC-UI-BOARD-MULTI-SELECT-FILTERS-001.6
  - AC-UI-BOARD-MULTI-SELECT-FILTERS-001.7
  - AC-UI-BOARD-MULTI-SELECT-FILTERS-001.8
  - AC-UI-BOARD-MULTI-SELECT-FILTERS-001.9
  - AC-UI-BOARD-MULTI-SELECT-FILTERS-001.10
system_design:
  - ../../specs/ui/system-design/board-multi-select-filters.md
---

# Task 01: Workflow selection setting and migration

## Summary

Add the persisted `workflow_filter_ids` set beside the legacy scalar, with the
read and write rules that keep old and new clients consistent, and carry it
through the web store, commit path and pruning. The existing single-select
control keeps working over a one-element or empty set.

## In scope

- Backend model, DTOs, service normalization and limits, catalog, boot payload,
  `user/store/sqlite.go` field lists, `publishUserSettingsEvent`, SSR and HTTP types.
- Web settings state, commit payload, normalization, unchanged check, prune,
  `effectiveWorkflowSelection`, workspace-change clearing, one module-scoped coalescing save queue shared by all display-settings
  writes, echo guard in `lib/ws/handlers/users.ts`, call-time store reads, prune
  guards (repository loaded flag, workflows `hiddenLoadedByWorkspaceId` flag,
  deleted event on every route), workspace-change clearing on the server write rule,
  route hydration no longer writing the override into settings state.
- Flag invariant: every write replacing `workflows.items` sets `hiddenLoadedByWorkspaceId`
  in the same update, the created and deleted handlers preserve it, the ensure hook
  refetches hidden-inclusive when it is unset; prune hook `enabled` is false on the Tasks
  page (R3-01, R3-02). Queue field list excludes the Tasks list sort and group; an event
  skipped by the echo guard is discarded (R3-05, R3-06, R3-08).

- Round-4 closures (R4-02, R4-03, R4-05..R4-09): workspace-scoping effect and
  `scopedSelection` selector in `useUserDisplaySettings` (sidebar, deep link and route
  changes clear and commit the workspace); echo guard also covers fetched-settings
  `hydrate`; legacy-write precedence (workspace-change rule first); exact queue field
  list; single-entry flag map replaced with `items`, ensure-hook refetch on unset flag
  with its own error record; both prune hooks `enabled=false` on Tasks.

## Out of scope

Controls, summary, swimlanes, List query.

## Acceptance

- A legacy-only stored value reads as a one-element set; every write keeps the
  pair consistent; limits reject without changing state.
- The web store holds the set, derives `workflowId` and `workflows.activeId`
  from it, prunes missing IDs and applies rapid toggles in order.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/user/service/service.go","apps/backend/internal/user/models/models.go","apps/backend/internal/user/dto/dto.go","apps/backend/internal/backendapp/boot_state_routes.go","apps/web/hooks/use-user-display-settings.ts","apps/web/hooks/use-kanban-display-settings.ts","apps/web/lib/state/slices/settings/types.ts"],"scenarios":[{"id":"legacy-migrates","ac":["AC-UI-BOARD-MULTI-SELECT-FILTERS-001.3","AC-UI-BOARD-MULTI-SELECT-FILTERS-001.4"],"owner":"01-workflow-selection-setting","setup":"stored settings with workflow_filter_id set and no workflow_filter_ids","action":"read settings, then patch ids, patch only a changed legacy value, patch only an unchanged legacy value with a two-id set","expected":"read returns the one id; each patch leaves ids and legacy consistent; unchanged legacy-only write keeps the set","check":"go test service table cases","surfaces":[]},{"id":"limits-and-clear","ac":["AC-UI-BOARD-MULTI-SELECT-FILTERS-001.5","AC-UI-BOARD-MULTI-SELECT-FILTERS-001.1","AC-UI-BOARD-MULTI-SELECT-FILTERS-001.2"],"owner":"01-workflow-selection-setting","setup":"stored selection of two ids","action":"patch omitted, empty array, 501 distinct ids, 501 ids with duplicates that dedupe under 500, whitespace ids, 129-byte id","expected":"omitted keeps, empty clears, oversize rejected with state unchanged","check":"go test service table cases","surfaces":[]},{"id":"rapid-toggles","ac":["AC-UI-BOARD-MULTI-SELECT-FILTERS-001.6","AC-UI-BOARD-MULTI-SELECT-FILTERS-001.7","AC-UI-BOARD-MULTI-SELECT-FILTERS-001.8","AC-UI-BOARD-MULTI-SELECT-FILTERS-001.9","AC-UI-BOARD-MULTI-SELECT-FILTERS-001.10"],"owner":"01-workflow-selection-setting","setup":"store with loaded settings and workflows","action":"two toggles back to back, on-then-off of one id, failed then queued save, a workspace change, a stale id, a hidden workflow on the Tasks page, empty repository list, select-all","expected":"both toggles persist in order, on-off nets empty, failed save keeps display, workspace change clears, stale id pruned only where authoritative, hidden workflow kept on Tasks page, select-all stays explicit","check":"vitest use-user-display-settings","surfaces":[]},{"id":"workspace-scope-and-hydrate","ac":["AC-UI-BOARD-MULTI-SELECT-FILTERS-001.2","AC-UI-BOARD-MULTI-SELECT-FILTERS-001.4","AC-UI-BOARD-MULTI-SELECT-FILTERS-001.6"],"owner":"01-workflow-selection-setting","setup":"stored workspace A with a selection; active workspace switched to B outside the display hook; an older-tab patch changing workspace with a legacy value; a settings fetch hydrate during a pending save","action":"mount the hook, switch workspace, send the patch, hydrate while pending, replace workflows.items with another workspace then return","expected":"selection reads empty at once and commit clears it; patch leaves set and legacy empty; hydrate skips queue fields; stale hidden-loaded flag does not survive the return","check":"vitest use-user-display-settings and go test service","surfaces":[]}]}
```

## Verification

Use `/tdd`: write the table tests and Vitest cases first and see them fail.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/backend && go test ./internal/user/... ./internal/backendapp/... -count=1)
(cd apps/web && pnpm exec vitest run hooks/use-user-display-settings hooks/use-kanban-display-settings)
(cd apps/web && NODE_OPTIONS=--max-old-space-size=8192 pnpm run typecheck)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
```

## Files likely touched

- `apps/backend/internal/user/store/sqlite.go`, `apps/web/lib/ssr/user-settings.ts`, `lib/types/http-user-settings.ts`, `lib/ws/handlers/workflows.ts`
- `apps/backend/internal/user/models/models.go`, `dto/dto.go`, `service/service.go`, `controller/controller.go`
- `apps/backend/internal/settingscatalog/defaults.go`
- `apps/backend/internal/backendapp/boot_state.go`, `boot_state_routes.go`
- `apps/web/hooks/use-user-display-settings.ts`, `use-kanban-display-settings.ts`
- `apps/web/lib/state/slices/settings/types.ts`, `lib/kanban/effective-workflow-selection.ts` (new)

## Dependencies

None.

## Risks

- Boot hydration and route hydration read the legacy scalar; cover set sizes 0, 1, 2.
- Backend patch semantics for nil versus empty pointer.

## Parallelism

`sequential`

## Inputs

- System design `Settings contract`; `sqlite.go` JSON settings persistence.

## Results

Pending.
