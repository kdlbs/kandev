---
id: "04-visual-hierarchy"
title: "Visual hierarchy"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-WORKSPACES-TASK-ENV-MANAGER-007
acceptance_criteria:
  - AC-WORKSPACES-TASK-ENV-MANAGER-007.6
system_design:
  - ../../specs/workspaces/system-design/task-environment-manager.md
---

# Task 04: Visual hierarchy

## Summary

Make sections the strongest text, groups second, rows third. Design:
[Frontend panel](../../specs/workspaces/system-design/task-environment-manager.md#frontend-panel).
Preview: [UI-01](plan.md#ui-01-desktop-hierarchy-after).

## In scope

- Section heading band: `bg-muted/40`, top border, `text-xs font-semibold
  text-foreground`, `text-sm` on coarse pointers. Drop the `uppercase` class; the locale titles are already
  sentence case, so no copy changes.
- Group spacing instead of dividers; group name `font-medium`.
- Rows indented to the group name; keys `font-normal text-foreground/80`.
- Env file group title: muted `<repository>/`, bright path.
- Phone: same hierarchy; two-line rows and 44px targets unchanged.
- E2E: assert computed font weight and color order (section heading heavier
  or brighter than a row key) on desktop and phone.

## Out of scope

Behavior changes.

## Acceptance

1. A section heading renders at a larger or equal size and higher contrast
   than any row key in the panel.
2. Groups within a section have no divider between them.
3. Desktop and phone E2E pass with the new structure.

## Verification

```bash
cd apps/web && pnpm exec vitest run components/task/environment
cd apps/web && pnpm e2e:run tests/task/task-environment-panel.spec.ts
cd apps/web && pnpm e2e:run --no-build --project mobile-chrome tests/task/mobile-task-environment-panel.spec.ts
cd apps/web && pnpm run lint
```

## Likely files

- `apps/web/components/task/environment/environment-group.tsx`
- `apps/web/components/task/environment/environment-row.tsx`
- `apps/web/components/task/environment/environment-env-file-group.tsx`
- `apps/web/e2e/tests/task/task-environment-panel*.ts`, `mobile-task-environment-panel.spec.ts`

## Risks

The section-hiding rule (`not-has-[[data-env-item]]:hidden`) must survive the
band markup.
