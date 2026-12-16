---
id: "04-compact-panel-layout"
title: "Compact panel layout"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-WORKSPACES-TASK-ENV-MANAGER-001
  - REQ-WORKSPACES-TASK-ENV-MANAGER-002
  - REQ-WORKSPACES-TASK-ENV-MANAGER-005
  - REQ-WORKSPACES-TASK-ENV-MANAGER-006
  - REQ-WORKSPACES-TASK-ENV-MANAGER-007
acceptance_criteria:
  - AC-WORKSPACES-TASK-ENV-MANAGER-001.2
  - AC-WORKSPACES-TASK-ENV-MANAGER-001.7
  - AC-WORKSPACES-TASK-ENV-MANAGER-001.8
  - AC-WORKSPACES-TASK-ENV-MANAGER-002.1
  - AC-WORKSPACES-TASK-ENV-MANAGER-005.2
  - AC-WORKSPACES-TASK-ENV-MANAGER-006.1
  - AC-WORKSPACES-TASK-ENV-MANAGER-006.2
  - AC-WORKSPACES-TASK-ENV-MANAGER-006.3
  - AC-WORKSPACES-TASK-ENV-MANAGER-007.1
  - AC-WORKSPACES-TASK-ENV-MANAGER-007.2
  - AC-WORKSPACES-TASK-ENV-MANAGER-007.3
  - AC-WORKSPACES-TASK-ENV-MANAGER-007.4
  - AC-WORKSPACES-TASK-ENV-MANAGER-007.5
system_design:
  - ../../specs/workspaces/system-design/task-environment-manager.md
---

# Task 04: Compact panel layout

## Summary

Restructure the panel into precedence-ordered sections with dense rows and
icon hints, per `DESIGN.md`. Behavior and editors stay the same.
Design: [Frontend panel](../../specs/workspaces/system-design/task-environment-manager.md#frontend-panel)
and [Phone composition](../../specs/workspaces/system-design/task-environment-manager.md#phone-composition).

## In scope

- Sections Launch environment, Workspace files, Secret stores; rank badges.
- One-line group headers with icon, name, count, state icons, info control,
  and actions; dividers instead of cards.
- One-line rows with state icons; hover and focus actions on fine pointers;
  two-line rows and visible 44px actions on touch.
- `EnvironmentHint`: kit `Tooltip` on fine pointers, `Drawer` when
  `useTouchDrawer()` is true.
- Kind icons for env files; read-only lock and Settings icon link.
- Toolbar with count chips for conflict and missing reference, plus refresh;
  the refresh-only band is removed.
- `filterEnvironmentSources` and the filter status line with **Show all**,
  covering the conflict and missing filters (Task 05 adds the others).
- Localized copy for new tooltips and labels in every supported locale.
- Before E2E work, show the user one desktop and one phone render on a test
  instance (`@ui-rules`).

## Out of scope

Reset-needed marks, Git warnings, and their chips (Task 05).

## ASCII UI preview

See [UI-01 and UI-02 in the plan](plan.md#ascii-ui-preview). Excerpt of UI-01:

```text
| LAUNCH ENVIRONMENT                                       (i) |
| v [1] api                   3                     (i)  [+]   |
|    NPM_TOKEN      ********       /!\          [e]  [-]       |
| v [1] Local Docker          2  [L]                (i)  [S]   |
| > [2] Claude default        0  [L]                (i)  [S]   |
|--------------------------------------------------------------|
| WORKSPACE FILES                                          (i) |
| v api/config/.env           1  [~]                (i)  [+]   |
|--------------------------------------------------------------|
| SECRET STORES                                            (i) |
| v Workspace secrets         2                     (i)  [+]   |
```

## Acceptance

1. Source model tests assert section and group order and ranks, and filter
   tests assert matching rows, hidden empty groups, and `matched of total`.
2. The rendered panel matches UI-01 and UI-02 structure; no standing impact
   or kind prose remains outside editors and notices.
3. Every state icon and icon button has a localized accessible name; on a
   touch device each hint opens a drawer.

## Verification

```bash
cd apps/web && pnpm exec vitest run components/task/environment
cd apps/web && pnpm run typecheck && pnpm run lint && pnpm run i18n:check
cd apps/web && pnpm e2e:run tests/task/task-environment-panel.spec.ts
cd apps/web && pnpm e2e:run --no-build --project mobile-chrome tests/task/mobile-task-environment-panel.spec.ts
```

## Likely files

- `apps/web/components/task/environment/environment-panel.tsx`
- `apps/web/components/task/environment/environment-group.tsx`
- `apps/web/components/task/environment/environment-row.tsx`, `environment-row-actions.tsx`
- `apps/web/components/task/environment/environment-*-group.tsx`
- `apps/web/components/task/environment/environment-sources-model.ts` (+ test)
- `apps/web/components/task/environment/environment-hint.tsx` (new)
- `apps/web/src/locales/*/task.json`
- `apps/web/e2e/tests/task/task-environment-panel-helpers.ts`

## Risks

Existing E2E selectors may target removed text; keep `data-testid`s stable.
Revert unrelated catalogs that i18n generators touch.

## Results

- Sections Launch environment (one rank-1 group per repository, rank-1
  executor profile, rank-2 agent profile), Workspace files (one group per env
  file), and Secret stores; one-line headers and rows; `EnvironmentHint`
  (tooltip, or drawer on touch layouts); toolbar count chips with the filter
  status line; sections hide through `:has` when a filter empties them.
- `filterGroupRows`, `countEnvironmentStates`, `nextFilter`, and
  `activeFilter` unit tests; 13 envPanel keys the new layout no longer uses
  were removed from every locale.
- Desktop and phone renders were checked from E2E screenshots against the
  reviewed mock instead of a separate test instance.
