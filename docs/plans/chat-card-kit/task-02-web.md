---
id: "02-web"
specification_version: 1
title: "Task 02 · Controls, task actions, saved state and Allow text"
status: done
wave: 1
depends_on: []
finishes_after: ["01-server"]
plan: plan.md
requirements:
  - REQ-PLUGINS-CARDKIT-001
  - REQ-PLUGINS-CARDKIT-002
acceptance_criteria:
  - AC-PLUGINS-CARDKIT-001.1
  - AC-PLUGINS-CARDKIT-001.2
  - AC-PLUGINS-CARDKIT-001.3
  - AC-PLUGINS-CARDKIT-002.1
  - AC-PLUGINS-CARDKIT-002.2
system_design:
  - ../../specs/plugins/system-design/chat-home-card-kit.md
---

# Task 02 · Controls, task actions, saved state and Allow text

## Summary

The browser implements `host.cardV1` and the new `host.ui` components to the contract, and Allow names the abilities. Checkout: chat-plugins-typed (web).

## In scope

- New components from `@kandev/ui` only, with required labels and 44px touch targets; `TaskRow` children and `workflowName`.
- `host.cardV1`: `useSaved`, `useWorkflows`, `useCreateTask`, `useMoveTask`, with the live-version and user-gesture checks.
- Ability lines in the Allow state; all locales.
- After merging task 01, the browser journeys and screenshots.

## Out of scope

- Go files; Home layout, sidebar and top bar.

## Acceptance

- Actions resolve names, show pending and error, ignore calls without a gesture, on trial or without `tasks.write`.
- A write shows at once, survives reload and appears in a second tab; a failed write keeps the screen value and shows an error.
- Desktop and 390px journeys pass, with no horizontal scroll.

## ASCII UI preview

See [UI-01 to UI-03](plan.md#ascii-ui-preview).

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/plugins/recipe-ui.ts",
    "apps/web/components/plugins/recipe-controls.tsx",
    "apps/web/components/plugins/recipe-controls.test.tsx",
    "apps/web/components/plugins/recipe-tasks-layout.tsx",
    "apps/web/components/plugins/recipe-tasks-frame.tsx",
    "apps/web/lib/plugins/card-host.ts",
    "apps/web/lib/plugins/card-host.test.ts",
    "apps/web/lib/plugins/card-saved.ts",
    "apps/web/lib/plugins/card-saved.test.ts",
    "apps/web/lib/plugins/host-api.ts",
    "apps/web/lib/plugins/chat-card-api.ts",
    "apps/web/lib/plugins/chat-card-types.ts",
    "apps/web/components/plugins/chat-card-panel.tsx",
    "apps/web/src/locales/en/plugins.json",
    "apps/web/e2e/tests/plugins/card-kit.spec.ts",
    "apps/backend/internal/plugins/recipes/env.d.ts",
    "apps/backend/internal/plugins/recipes/card.d.ts",
    "apps/backend/internal/plugins/recipes/board.tsx",
    "apps/backend/internal/plugins/recipes/todo.tsx",
    "apps/backend/internal/plugins/recipes/notes.tsx",
    "apps/backend/internal/plugins/recipes/summary.tsx",
    "apps/backend/internal/plugins/recipe_registry.go",
    "apps/backend/internal/plugins/check.go",
    "apps/backend/internal/plugins/card_abilities.go",
    "apps/backend/internal/plugins/card_abilities_test.go",
    "apps/backend/internal/plugins/card_approval.go",
    "apps/backend/internal/plugins/card_store.go",
    "apps/backend/internal/plugins/card_data.go",
    "apps/backend/internal/plugins/card_data_test.go",
    "apps/backend/internal/plugins/card_handlers.go",
    "apps/backend/internal/plugins/draft.go",
    "apps/backend/internal/mcp/server/plugin_tools.go"
  ],
  "scenarios": [
    {
      "id": "actions",
      "ac": ["AC-PLUGINS-CARDKIT-001.1", "AC-PLUGINS-CARDKIT-001.2"],
      "setup": "fake APIs and two workflows",
      "action": "create and move by name, including unknown, ambiguous and guarded moves",
      "expected": "right calls or a readable error",
      "check": "vitest card-host",
      "surfaces": [],
      "owner": "02-web"
    },
    {
      "id": "todo-journey",
      "ac": ["AC-PLUGINS-CARDKIT-002.1", "AC-PLUGINS-CARDKIT-002.2"],
      "setup": "solo fixture, mock agent builds the todo starter",
      "action": "add, tick, reload, remove, Undo, second tab",
      "expected": "items kept",
      "check": "managed Playwright",
      "surfaces": ["desktop", "phone"],
      "owner": "02-web"
    },
    {
      "id": "board-journey",
      "ac": ["AC-PLUGINS-CARDKIT-001.1", "AC-PLUGINS-CARDKIT-001.3"],
      "setup": "empty workspace, board starter",
      "action": "Allow, add a task, move it; then an edit that only reads",
      "expected": "both lines shown once; task moved; no second Allow",
      "check": "managed Playwright",
      "surfaces": ["desktop", "phone"],
      "owner": "02-web"
    }
  ]
}
```

## Verification

```bash
cd apps && pnpm --filter @kandev/web test -- recipe- card-host card-saved chat-card
cd apps && pnpm --filter @kandev/web run typecheck && pnpm --filter @kandev/web run i18n:check
flock /tmp/epic-6215-heavy.lock sh -c 'cd apps/web && pnpm exec playwright test e2e/tests/plugins/card-kit.spec.ts'
```

## Files likely touched

- `apps/web/components/plugins/recipe-ui.ts`
- `apps/web/components/plugins/recipe-controls.tsx`
- `apps/web/components/plugins/recipe-controls.test.tsx`
- `apps/web/components/plugins/recipe-tasks-layout.tsx`
- `apps/web/components/plugins/recipe-tasks-frame.tsx`
- `apps/web/lib/plugins/card-host.ts`
- `apps/web/lib/plugins/card-host.test.ts`
- `apps/web/lib/plugins/card-saved.ts`
- `apps/web/lib/plugins/card-saved.test.ts`
- `apps/web/lib/plugins/host-api.ts`
- `apps/web/lib/plugins/chat-card-api.ts`
- `apps/web/lib/plugins/chat-card-types.ts`
- `apps/web/components/plugins/chat-card-panel.tsx`
- `apps/web/src/locales/en/plugins.json`
- `apps/web/e2e/tests/plugins/card-kit.spec.ts`

## Dependencies

None to start. The [contract](../../specs/plugins/system-design/chat-home-card-kit.md#contract) is the interface between the two orders.

## Risks

- Card state refetches on every hint; a slow refetch must not overwrite a newer typed value.
- `userActivation` is missing in jsdom; inject it in tests.

## Parallelism

parallel with the other order, in a separate checkout

## Inputs

[Design](../../specs/plugins/system-design/chat-home-card-kit.md).

## Resume

## Results

- Implemented the card host controls and task actions against the shared server contract.
- Saved writes coalesce by key, serialize in order, and flush on hidden page, page hide, card unmount, and card removal. Failed writes leave the current value visible.
- Added coverage for recreated object and array initials, stored objects, and writes during initial loading in `useSaved`; the object/array loop regression test was confirmed to fail before the stable-initial-value fix and passes after it.
- Card moves call the app's move directly, keep one in-flight request per task, and show the server's localized refusal with the prompt to open the task.
- Playwright card-kit journey: 4 passed in 1.1m, Chromium, one worker. Command: `nice -n 10 env E2E_PORT_OFFSET=23 KANDEV_E2E_SCREENSHOT_DIR=/root/.cache/kdev-control/runs/workbench/card-kit pnpm --dir apps/web e2e:raw --project=chromium --workers=1 --output=/root/.cache/kdev-control/runs/workbench/card-kit/test-results tests/plugins/card-kit.spec.ts`.
- Focused Vitest: 4 files, 19 tests passed. Typecheck, lint, i18n check, E2E sleep ratchet, and `git diff --check` passed.
- `build:e2e`, backend `build-e2e-dev`, and `e2e-plugin-package` passed; Vite completed in 13.50s.
- 40 screenshots are in `/root/.cache/kdev-control/runs/workbench/card-kit`. Each state has desktop 1440px and phone 390px images in light and dark themes: `allow`, `board-adding`, `board-empty`, `board-move-error`, `board-tasks`, `notes`, `summary`, `todo-empty`, `todo-filled`, and `todo-save-error`.
