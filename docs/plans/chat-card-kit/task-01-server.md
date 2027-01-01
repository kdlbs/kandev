---
id: "01-server"
specification_version: 1
title: "Task 01 · One card type, abilities, saved data and agent text"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-PLUGINS-CARDKIT-001
  - REQ-PLUGINS-CARDKIT-002
  - REQ-PLUGINS-CARDKIT-003
acceptance_criteria:
  - AC-PLUGINS-CARDKIT-001.3
  - AC-PLUGINS-CARDKIT-002.2
  - AC-PLUGINS-CARDKIT-003.1
  - AC-PLUGINS-CARDKIT-003.2
system_design:
  - ../../specs/plugins/system-design/chat-home-card-kit.md
---

# Task 01 · One card type, abilities, saved data and agent text

## Summary

The checker accepts one card environment with every building block, derives abilities, and the server stores per-card data. Checkout: chat-plugins-task-li (Go). One commit per bullet.

## In scope

- `env.d.ts` + `card.d.ts` from the contract; one module template; no required frame; `status`/`tasks` drafts check against it; delete the two old type files.
- Ability derivation, conditional binding, union approval and `Reads` containment.
- `cardEntry.Saved`, the data route with limits, `saved` in state.
- Starters, `types` in create and detail results, shorter tool descriptions.

## Out of scope

- Any file under `apps/web`.

## Acceptance

- Both old starters, the board example and the four new starters compile with the real compiler.
- A view that only names a write function needs Allow for `tasks.write`; approvals saved by the current build still allow their versions.
- Saved data survives edit, Remove then Undo and reload; rejects a removed or never-live card, oversize values and the 33rd key; leaves `revision` and `pending` unchanged.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/plugins/recipes/env.d.ts","apps/backend/internal/plugins/recipes/card.d.ts","apps/backend/internal/plugins/recipes/status.d.ts","apps/backend/internal/plugins/recipes/tasks.d.ts","apps/backend/internal/plugins/recipes/board.tsx","apps/backend/internal/plugins/recipes/todo.tsx","apps/backend/internal/plugins/recipes/notes.tsx","apps/backend/internal/plugins/recipes/summary.tsx","apps/backend/internal/plugins/recipe_registry.go","apps/backend/internal/plugins/check.go","apps/backend/internal/plugins/card_abilities.go","apps/backend/internal/plugins/card_abilities_test.go","apps/backend/internal/plugins/card_approval.go","apps/backend/internal/plugins/card_store.go","apps/backend/internal/plugins/card_data.go","apps/backend/internal/plugins/card_data_test.go","apps/backend/internal/plugins/card_handlers.go","apps/backend/internal/plugins/draft.go","apps/backend/internal/mcp/server/plugin_tools.go"],"scenarios":[{"id":"abilities","ac":["AC-PLUGINS-CARDKIT-001.3","AC-PLUGINS-CARDKIT-003.2"],"setup":"old journal with a tasks approval","action":"apply versions needing less, same and more","expected":"only more asks","check":"Go TestCardAbilities","surfaces":[],"risk":"high","cadence":"early","owner":"01-server"},{"id":"saved","ac":["AC-PLUGINS-CARDKIT-002.2"],"setup":"live, pending and removed cards","action":"write through the route","expected":"limits and lifecycle as designed","check":"Go TestCardData","surfaces":[],"owner":"01-server"},{"id":"starters","ac":["AC-PLUGINS-CARDKIT-003.1","AC-PLUGINS-CARDKIT-003.2"],"setup":"real compiler","action":"check every starter and old draft source","expected":"all compile; binding matches abilities","check":"Go TestCardStarters","surfaces":[],"owner":"01-server"}]}
```

## Verification

```bash
cd apps/backend && go test -trimpath -tags fts5 ./internal/plugins -run 'Card|Recipe|Check|Draft' -count=1
cd apps/backend && go test -trimpath -tags fts5 ./internal/mcp/... -run 'Plugin|HomeCard|Builtin' -count=1
git diff --name-only HEAD~4 | grep '\.go$' | xargs -r gofmt -l
```

## Files likely touched

- `apps/backend/internal/plugins/recipes/env.d.ts`
- `apps/backend/internal/plugins/recipes/card.d.ts`
- `apps/backend/internal/plugins/recipes/status.d.ts`
- `apps/backend/internal/plugins/recipes/tasks.d.ts`
- `apps/backend/internal/plugins/recipes/board.tsx`
- `apps/backend/internal/plugins/recipes/todo.tsx`
- `apps/backend/internal/plugins/recipes/notes.tsx`
- `apps/backend/internal/plugins/recipes/summary.tsx`
- `apps/backend/internal/plugins/recipe_registry.go`
- `apps/backend/internal/plugins/check.go`
- `apps/backend/internal/plugins/card_abilities.go`
- `apps/backend/internal/plugins/card_abilities_test.go`
- `apps/backend/internal/plugins/card_approval.go`
- `apps/backend/internal/plugins/card_store.go`
- `apps/backend/internal/plugins/card_data.go`
- `apps/backend/internal/plugins/card_data_test.go`
- `apps/backend/internal/plugins/card_handlers.go`
- `apps/backend/internal/plugins/draft.go`
- `apps/backend/internal/mcp/server/plugin_tools.go`

## Dependencies

None to start. The [contract](../../specs/plugins/system-design/chat-home-card-kit.md#contract) is the interface between the two orders.

## Risks

- The compiler may accept only the fixed file names; if so concatenate env and card types.
- `card_store.go` copies entry fields in three places; `saved` must not be lost by any of them.
- The data route must not reuse the 4 KiB body limit.

## Parallelism

parallel with the other order, in a separate checkout

## Inputs

[Design](../../specs/plugins/system-design/chat-home-card-kit.md).

## Resume

## Results

Done.

Implementation commits:

- `ed78670ed0d7` — unified card types, shared checker/module template, abilities, and six starters.
- `bd64fcc8b8c7` — union-based ability approvals and `Reads` containment.
- `e4cd3f96235c` — per-card saved data, lifecycle persistence, and dedicated data route limit.
- `aa8a556f2b5e` — shorter authoring tool descriptions with shared types guidance.
- `25a35a31cb42` — refined the todo, board, summary, and notes starters and clarified starter choice and approval-upgrade guidance.

Validation passed:

- `env -i HOME="$HOME" PATH="$PATH" go test -trimpath -tags fts5 ./internal/plugins -run 'Card|Recipe|Check|Draft' -count=1`
- `env -i HOME="$HOME" PATH="$PATH" KANDEV_TSC_REAL=1 go test -trimpath -tags fts5 ./internal/plugins -run '^TestRecipeCheckRealCompiler$' -count=1`
- `env -i HOME="$HOME" PATH="$PATH" go test -trimpath -tags fts5 ./internal/mcp/... -run 'Plugin|HomeCard|Builtin' -count=1`
- `git diff --name-only --diff-filter=ACMRT HEAD~4 | grep '\.go$' | xargs -r gofmt -l` and `git diff --check HEAD~4`

The focused checks cover the six starters and all declared building blocks with the real compiler, ability approval upgrades, saved data through edit/remove/undo/reload, per-card isolation, key/value limits, and the independent route body limit. Full CI was not run per the work order. The unfiltered gofmt pipeline includes the intentionally deleted legacy Go test, so the recorded formatting check excludes deleted paths.

After the follow-up commit, the focused plugin tests, real compiler test, and MCP authoring checks were rerun and passed. The todo list stays private, stores each `{id, text, done}` item with a persistent increasing ID, and has no task ability; the board adds Kandev tasks and reports per-row move state; the summary counts tasks per step and in total; notes shows only save errors.

Review follow-up commits:

- `6a41c9460ca5` — write saved JSON without HTML escaping so the on-disk size stays within the same limit after reload; added a reload-then-write regression test.
- `7aba612c42f2` — strip `saved` from author-tool MCP responses while keeping it in browser state; added coverage for list, apply, undo, remove, and page results.
- `90d0426a8e39` — clear saved data when an empty entry is reused for a different card ID; added a lifecycle regression test.

Validation rerun after these review fixes:

- `env -i HOME="$HOME" PATH="$PATH" go test -trimpath -tags fts5 ./internal/plugins -run 'Card|Recipe|Check|Draft' -count=1`
- `env -i HOME="$HOME" PATH="$PATH" KANDEV_TSC_REAL=1 go test -trimpath -tags fts5 ./internal/plugins -run '^TestRecipeCheckRealCompiler$' -count=1`
- `env -i HOME="$HOME" PATH="$PATH" go test -trimpath -tags fts5 ./internal/mcp/... -run 'Plugin|HomeCard|Builtin' -count=1`

All three checks passed. Full CI was not run per the work order.
