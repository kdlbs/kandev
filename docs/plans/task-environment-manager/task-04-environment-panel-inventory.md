---
id: "04-environment-panel-inventory"
title: "Environment panel inventory"
status: done
wave: 3
depends_on:
  - "02-env-file-session-actions"
  - "03-environment-conflict-check"
plan: "plan.md"
requirements:
  - REQ-WORKSPACES-TASK-ENV-MANAGER-001
  - REQ-WORKSPACES-TASK-ENV-MANAGER-002
  - REQ-WORKSPACES-TASK-ENV-MANAGER-003
  - REQ-WORKSPACES-TASK-ENV-MANAGER-006
acceptance_criteria:
  - AC-WORKSPACES-TASK-ENV-MANAGER-001.1
  - AC-WORKSPACES-TASK-ENV-MANAGER-001.2
  - AC-WORKSPACES-TASK-ENV-MANAGER-001.3
  - AC-WORKSPACES-TASK-ENV-MANAGER-001.4
  - AC-WORKSPACES-TASK-ENV-MANAGER-001.5
  - AC-WORKSPACES-TASK-ENV-MANAGER-001.6
  - AC-WORKSPACES-TASK-ENV-MANAGER-001.7
  - AC-WORKSPACES-TASK-ENV-MANAGER-002.1
  - AC-WORKSPACES-TASK-ENV-MANAGER-003.5
  - AC-WORKSPACES-TASK-ENV-MANAGER-006.1
  - AC-WORKSPACES-TASK-ENV-MANAGER-006.2
system_design:
  - ../../specs/workspaces/system-design/task-environment-manager.md
---

# Task 04: Environment panel inventory

## Summary

Register the **Environment** panel on desktop and phone and render every
source group read-only with scope labels, masked values, missing and conflict
states, and persistent impact statements.

## In scope

- Panel id/component `environment` in layout constants, renderable
  components, panel titles, `addEnvironmentPanel`, the add-panel menu, and the
  phone Panels picker.
- `environment-sources-model.ts`: grouping order, labels, missing references,
  conflict marks, impact statement selection.
- `useTaskEnvironmentSources(sessionId)`: compose secrets, repositories
  (live via `repository.updated`), profiles, env files, conflicts; reload on
  visibility and refresh.
- Read-only rendering, secret reveal through `revealSecret`, unavailable and
  not-visible states, env file kind/tracked labels and limits note.
- i18n keys in all supported locales.

## Out of scope

Any mutation (Tasks 05 and 06), apply notice.

## Preview

[UI-01 and UI-03 in the plan](plan.md#ascii-ui-preview), without edit actions.

## Acceptance

1. Model tests cover group order, missing reference, conflict marks, and every
   impact statement variant.
2. The panel opens from the desktop add-panel menu and the phone Panels picker
   and renders all six groups for a seeded task.
3. Values are masked; profile literals have no reveal action.

## Verification

```bash
cd apps && pnpm --filter @kandev/web test -- components/task/environment
cd apps && pnpm --filter @kandev/web test -- lib/state/layout-manager
cd apps/web && pnpm run typecheck && pnpm run lint
```

## Likely files

- `apps/web/components/task/environment/environment-panel.tsx`
- `apps/web/components/task/environment/environment-source-group.tsx`
- `apps/web/components/task/environment/environment-sources-model.ts` (+ test)
- `apps/web/components/task/environment/use-task-environment-sources.ts` (+ test)
- `apps/web/lib/state/layout-manager/constants.ts`, `renderable-components.ts`,
  `panel-title.ts`; `apps/web/lib/state/dockview-extra-panel-actions.ts`
- `apps/web/components/task/dockview-header-actions.tsx`
- `apps/web/components/task/mobile/session-mobile-bottom-nav.tsx`,
  `plugin-panel-picker.tsx`
- `apps/web/src/locales/*/task.json`

## Risks

Read `apps/web/AGENTS.md`, `UI-COMPONENTS.md`, and `/mobile-parity` first.
Adding a known panel id may affect saved layout validation tests.

## Results

- Panel files live in `apps/web/components/task/environment/`: the panel,
  one component per source group, `use-task-environment-sources.ts`,
  `environment-remote.ts` (env files and conflicts), and
  `environment-profiles.ts` (read-only executor and agent profiles fetched
  by id, with Settings links).
- Web had no `repository.updated` handler. `lib/ws/handlers/repositories.ts`
  now merges the event into loaded repositories, so binding changes made
  elsewhere reach the panel without a reload (AC-003.5).
- Workspace secrets are listed by the panel hook, not `useSecrets`, so the
  refresh action and visibility reload re-read them.
- Phone: `MobileSessionCorePanel` gains `environment`; the Panels picker
  lists it for any task session.
- Checks: `pnpm --filter @kandev/web test -- components/task/environment
  lib/state/layout-manager lib/state/dockview lib/ws/handlers/repositories
  components/task/mobile` (783 passed); `pnpm run typecheck`, `pnpm run
  lint`, `pnpm run lint:i18n`, `pnpm run i18n:check` pass.
- Acceptance 2 (rendering from both entry points) is covered by the Task 07
  Playwright specs.
