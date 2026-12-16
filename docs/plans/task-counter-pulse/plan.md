---
created: 2026-12-14
status: implemented
requirements:
  - REQ-TASKS-WORKSPACE-RUNNING-COUNTS-001
system_design:
  - ../../specs/tasks/system-design/workspace-overview-counts.md
legacy_specs: []
---

# Make the Tasks counter pulse visible

## Overview

A positive running-task count should look active at the normal Tasks heading
size. The existing halo starts behind the opaque 6px dot and reaches its
largest diameter at zero opacity. It is invisible for the final 30% of its
cycle. One work order delivers and verifies a more visible pulse on desktop
and phone. This follows the [compact running count delivery](../compact-running-count/plan.md).

## Scope

### In scope

- Halo motion in the desktop Tasks section and the phone navigation sheet.
- Still-dot rendering with the reduced-motion preference.

### Out of scope

- Count calculation, refresh, picker-row styling, and header interactions.

## Technical approach

Tune `workspace-running-task-count-halo` in `apps/web/app/globals.css` using
the existing centered 14px slot in `WorkspaceRunningTaskCountBadge`. The
shared heading variant already renders in `TasksSection` and `InlineTaskHeader`,
including the latter's 44px disclosure in the phone navigation sheet. Use
the [Tasks heading design](../../specs/tasks/system-design/workspace-overview-counts.md#tasks-heading-presentation)
for the animation and reduced-motion behavior.

## ASCII UI preview

UI-01. The expanded desktop sidebar section header and the Tasks disclosure
in the phone navigation sheet, each with a ready count of six and motion allowed.

```text
                         Start            Peak             Return
Desktop sidebar          TASKS (o) 6     TASKS ((o)) 6     TASKS (o) 6
Phone navigation sheet   Tasks (o) 6 >   Tasks ((o)) 6 >   Tasks (o) 6 >
```

`o` is the stationary amber core. The parentheses represent changing halo
size and brightness in the same slot. The `>` is the phone disclosure chevron
when the Tasks list is closed. Spacing is illustrative. With reduced motion,
the heading shows `o` and the count. The workspace's count stays beside the
label throughout the cycle. This view maps to
`AC-TASKS-WORKSPACE-RUNNING-COUNTS-001.5` and both browser checks below.

## Tests

Run the existing `TasksSection` cases in `apps/web/components/app-sidebar/sections/tasks-section.test.tsx`
for positive, zero, unknown, and accessible-description states
(`AC-TASKS-WORKSPACE-RUNNING-COUNTS-001.4` and `.5`).

## E2E tests

- Desktop `chromium`, `tests/layout/workspace-picker-shortcut.spec.ts`. Extend
  the live count flow to sample the rendered halo at the start and peak, check
  the core and heading geometry, and retain the reduced-motion check (`.5`).
- Phone `mobile-chrome`, `tests/layout/mobile-workspace-running-counts.spec.ts`.
  In the existing selection and stop flow, sample the same pulse in the open
  navigation sheet and verify the halo fits its slot (`.5`).

## Work orders

- [x] [Task 01. Tune and verify the halo](task-01-tune-halo.md)

## Verification results

Design prototype rendered in Chromium at heading size in both themes. The
current halo measured 12.34px at 5% opacity halfway through its cycle. The
proposed halo measured 13.5px at 60% opacity at its peak and displayed a
stationary 6px core with reduced motion. All six existing Tasks heading unit
tests passed, and Playwright discovered one focused case in each project.

Application verification passed. The desktop `chromium` live count flow sampled
the pulse in light and dark themes, checked stable heading geometry and the
reduced-motion still state, and passed. The phone `mobile-chrome` selection and
stop flow sampled the same pulse within its icon slot in the open navigation
sheet in both themes and passed. `pnpm run lint`, `pnpm run typecheck`,
`pnpm run lint:e2e-sleeps`, spec validation and `git diff --check` passed.

## Risks

Real-time sampling can land between animation phases and produce intermittent
assertions. Seek the running CSS animation to explicit times in browser tests.
Review light and dark screenshots at the normal heading scale to assess the
pulse against both backgrounds.
