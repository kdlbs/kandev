---
id: "01-heading"
title: "Compact Tasks heading"
status: "done"
wave: 1
depends_on: []
plan: plan.md
requirements:
  - REQ-TASKS-WORKSPACE-RUNNING-COUNTS-001
acceptance_criteria:
  - AC-TASKS-WORKSPACE-RUNNING-COUNTS-001.1
  - AC-TASKS-WORKSPACE-RUNNING-COUNTS-001.4
  - AC-TASKS-WORKSPACE-RUNNING-COUNTS-001.5
system_design:
  - ../../specs/tasks/system-design/workspace-overview-counts.md
---

# Task 01: Compact Tasks heading

## Summary

Render the selected workspace count beside a breathing amber dot. Keep the same presentation in both Tasks headings.

## In scope

Extend the heading tests first, then implement the badge variant and motion styling.

## Out of scope

Workspace row presentation, counting logic and new interactions.

## Acceptance

- Center the 6px dot on the digits without an inline label. Only the halo moves. Respect reduced motion.
- Hide the badge at ready zero or without selection. Show a still dash for unknown. Retain the localized tooltip and accessible description.
- Preserve picker counts, heading actions and phone touch targets across updates.

## ASCII UI preview

Tasks heading on desktop and phone, AC-TASKS-WORKSPACE-RUNNING-COUNTS-001.1, .4 and .5

```text
Active       Tasks  o 6
Active       Tasks  o 12
Idle         Tasks
Unknown      Tasks  -
```

The o represents an amber dot centered on the digits. Spacing and case are illustrative. Keep the phone sheet toggle, chevron and touch target intact. Reduced motion uses the same layout with a still dot.

[Full preview](plan.md#ascii-ui-preview)

## Verification

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run components/app-sidebar/sections/tasks-section.test.tsx components/app-sidebar/app-sidebar-workspace-picker.test.tsx)
(cd apps/web && pnpm e2e:run --host --project chromium tests/layout/workspace-picker-shortcut.spec.ts)
(cd apps/web && pnpm e2e:run --host --project mobile-chrome tests/layout/mobile-workspace-running-counts.spec.ts)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

Compare screenshots for 6 and 12 in the app font. Check for halo clipping, motion under reduced motion and movement of adjacent controls.

## Files likely touched

Under `apps/web/`

- `components/workspaces/workspace-running-task-count-badge.tsx`
- `components/app-sidebar/sections/tasks-section.tsx` and `components/app-sidebar/sections/tasks-section.test.tsx`
- `components/task/mobile/task-picker-surface.tsx`
- `app/globals.css`
- `e2e/tests/layout/workspace-picker-shortcut.spec.ts`
- `e2e/tests/layout/mobile-workspace-running-counts.spec.ts`

## Dependencies

None.

## Risks

A missing badge can also mean the data has yet to load. Wait for a successful count refresh before asserting the idle state.

## Parallelism

sequential

## Inputs

[Running counts](../../specs/tasks/requirements/workspace-overview-counts.md#running-tasks-in-workspace-navigation) and [heading presentation](../../specs/tasks/system-design/workspace-overview-counts.md#tasks-heading-presentation).

## Results

Implemented the heading variant in
`apps/web/components/workspaces/workspace-running-task-count-badge.tsx`. It
renders a 6px amber core inside the existing 14px icon slot with a CSS halo
that expands to 13.2px and fades over 2s only under
`prefers-reduced-motion: no-preference`. Ready zero returns null; unknown keeps
the dash in the reserved count column. `TasksSection` and the phone
`InlineTaskHeader` opt in; workspace rows keep the activity icon and zero.

Unit coverage in `tasks-section.test.tsx` checks the count alone, hidden zero,
unknown placeholder and the tooltip/`aria-describedby` description. The
desktop live-count E2E checks the hidden zero, 6px dot, 2s animation,
reduced-motion still state and restoration after reconnect. The phone E2E
checks selection, the dot, hidden zero and picker rows retaining zero.

Verification from `apps/web`:

```sh
pnpm exec vitest run components/app-sidebar/sections/tasks-section.test.tsx \
  components/app-sidebar/app-sidebar-workspace-picker.test.tsx \
  hooks/domains/workspace/use-workspace-running-task-counts.test.tsx \
  lib/workspace-running-task-count-description.test.ts \
  lib/state/slices/workspace/workspace-running-counts.test.ts \
  components/task/mobile/session-task-switcher-sheet.test.tsx
pnpm run lint
pnpm run typecheck
pnpm run build
pnpm e2e:run --host --project chromium tests/layout/workspace-picker-shortcut.spec.ts
pnpm e2e:run --host --no-build --project mobile-chrome tests/layout/mobile-workspace-running-counts.spec.ts
(cd ../.. && python3 scripts/list-docs.py validate)
(cd ../.. && python3 scripts/lint-spec-files.py --all)
```

All pass. The docs gates validated 497 decisions and 2,272 specifications, and
reported every specification file passed. The full `pnpm test` suite also
passes (3,679 files, 33,866 tests, 4 skipped). Rendered captures for 6 and 12
show matching vertical centers with no optical offset in Figtree; the 1px
preview offset was not carried into the implementation because the app font
already aligns.
