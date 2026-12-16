---
created: 2026-12-12
status: done
requirements:
  - REQ-TASKS-WORKSPACE-RUNNING-COUNTS-001
system_design:
  - ../../specs/tasks/system-design/workspace-overview-counts.md
legacy_specs: []
---

# Compact running count

## Overview

Deliver the selected workspace's Tasks heading on desktop and phone together because both use the same badge.

## Scope

### In scope

Show an aligned amber dot and count while active, hide the badge at zero and retain the unknown state and accessible description.

### Out of scope

Keep workspace picker rows, data, filters and controls unchanged.

## Technical approach

Add a heading variant in `components/workspaces/workspace-running-task-count-badge.tsx` under `apps/web`. Opt in from `TasksSection` and `InlineTaskHeader`. Keep the existing tooltip and animate only a decorative halo with CSS when motion is allowed.

## ASCII UI preview

Tasks heading on desktop and phone, AC-TASKS-WORKSPACE-RUNNING-COUNTS-001.1, .4 and .5

```text
Active       Tasks  o 6
Active       Tasks  o 12
Idle         Tasks
Unknown      Tasks  -
```

The o represents an amber dot centered on the digits. Spacing and case are illustrative. Keep the phone sheet toggle, chevron and touch target intact. Reduced motion uses the same layout with a still dot.

## Tests

Extend “shows the selected workspace running count beside the Tasks heading” in `apps/web/components/app-sidebar/sections/tasks-section.test.tsx` for .1, .4 and .5. Verify the count alone, hidden zero, unknown placeholder and accessible description.

## E2E tests

For .1, .4 and .5 extend the live count flow in `tests/layout/workspace-picker-shortcut.spec.ts` (chromium) and the selection and stop flow in `tests/layout/mobile-workspace-running-counts.spec.ts` (mobile-chrome). Confirm the heading badge disappears at zero while picker rows retain zero. Check still and animated states and digit alignment in rendered captures.

## Work orders

- [x] [Task 01: Compact Tasks heading](task-01-heading.md)

## Verification results

- Both Tasks headings opt into the heading badge. Ready zero hides it, unknown
  keeps a still dash, and workspace rows keep the activity icon and zero.
- `pnpm exec vitest run` across the Tasks heading, picker, running-count hook,
  store, description and phone switcher suites passes. The full `pnpm test`
  suite also passes: 3,679 files and 33,866 tests, with 4 skipped.
- `pnpm run lint`, `pnpm run typecheck` and `pnpm run build` pass.
- `pnpm e2e:run --host --project chromium tests/layout/workspace-picker-shortcut.spec.ts`
  passes all five cases, including the live count, hidden zero, 6px dot,
  2-second halo, reduced-motion still state and picker retry flow.
- `pnpm e2e:run --host --no-build --project mobile-chrome tests/layout/mobile-workspace-running-counts.spec.ts`
  passes the selection and stop flow.
- Rendered captures for 6 and 12 (a 4x preview from the built CSS and live app
  screenshots) show the dot and numeral centers at the same vertical position
  without an optical offset; the dot stays fixed while the digits grow. The
  13.2px maximum halo fits inside the old 14px icon slot.

## Risks

Font metrics differ between the preview and app. Verify visible centers with one and two digits.
