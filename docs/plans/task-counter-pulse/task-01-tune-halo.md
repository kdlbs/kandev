---
id: "01-tune-halo"
title: "Tune and verify the halo"
status: done
wave: 1
depends_on: []
plan: plan.md
requirements:
  - REQ-TASKS-WORKSPACE-RUNNING-COUNTS-001
acceptance_criteria:
  - AC-TASKS-WORKSPACE-RUNNING-COUNTS-001.4
  - AC-TASKS-WORKSPACE-RUNNING-COUNTS-001.5
system_design:
  - ../../specs/tasks/system-design/workspace-overview-counts.md
---

# Task 01. Tune and verify the halo

## Summary

Make the shared Tasks heading pulse apparent at sidebar size. Start with a
browser regression for the visible change in halo width and opacity, then tune
the CSS animation to match the heading design.

## In scope

- Update the halo keyframes and timing in `apps/web/app/globals.css`.
- Extend the existing desktop and phone running-count browser cases.

## Out of scope

- Badge markup, picker-row presentation, workspace count state, and navigation.

## Acceptance

- With motion allowed, the halo visibly grows and recedes. At its peak its
  diameter is at least 13px and at most 14px, it is at least 3px wider than at
  the start, and opacity is at least 50%. The previous pulse fails the peak
  check because it is already faint halfway through the cycle.
- The dot is 6px wide and the icon slot and heading controls hold their bounds
  during the pulse. With reduced motion, the core is visible and the halo is
  transparent and has no active animation.
- The Tasks header in the phone navigation sheet displays the pulse within
  its icon slot. Existing tests cover the zero and unknown states and the
  accessible count description.

## ASCII UI preview

UI-01. Ready count of six on desktop and phone, motion allowed
(`AC-TASKS-WORKSPACE-RUNNING-COUNTS-001.5`).

```text
                         Start            Peak             Return
Desktop sidebar          TASKS (o) 6     TASKS ((o)) 6     TASKS (o) 6
Phone navigation sheet   Tasks (o) 6 >   Tasks ((o)) 6 >   Tasks (o) 6 >
```

Check the size and brightness changes at the normal heading size. See the
[full preview](plan.md#ascii-ui-preview) for reduced motion and scope.

## Verification

Pause the halo's CSS animation and sample it at the start and midpoint of its
computed duration using browser animation time. Sample near the end to confirm
it returns to its starting appearance. Restore the animation before continuing
each flow. Check the peak in light and dark at the app's normal heading scale.

Run from the repository root. The phone run reuses the build from the desktop
run after the latest CSS change.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run components/app-sidebar/sections/tasks-section.test.tsx)
(cd apps/web && pnpm e2e:run --host --project chromium tests/layout/workspace-picker-shortcut.spec.ts -- --grep 'shows live per-workspace running counts')
(cd apps/web && pnpm e2e:run --host --no-build --project mobile-chrome tests/layout/mobile-workspace-running-counts.spec.ts -- --grep 'tracks selection, and recovers after a stop')
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- `apps/web/app/globals.css`
- `apps/web/e2e/tests/layout/workspace-picker-shortcut.spec.ts`
- `apps/web/e2e/tests/layout/mobile-workspace-running-counts.spec.ts`

## Dependencies

None.

## Risks

Wait for a positive ready count before sampling the halo. Zero and unknown
states have no halo to sample.

## Parallelism

Sequential.

## Inputs

- [Workspace running counts](../../specs/tasks/requirements/workspace-overview-counts.md#running-tasks-in-workspace-navigation)
- [Tasks heading presentation](../../specs/tasks/system-design/workspace-overview-counts.md#tasks-heading-presentation)

## Results

Updated `workspace-running-task-count-halo` in `apps/web/app/globals.css` to a
1.6-second `ease-in-out` cycle under `prefers-reduced-motion: no-preference`.
The halo starts and ends at 9px and 20% opacity and reaches 13.5px and 60%
opacity halfway through, inside the existing 14px slot. Its base opacity stays
zero for reduced motion.

Added a shared pulse assertion in
`apps/web/e2e/helpers/workspace-running-count-pulse.ts` and used it in the
existing desktop and phone running-count flows. The check seeks the running
animation to the start, midpoint and near the end, verifies halo growth,
opacity, slot fit, 6px stationary dot, and stable heading control, badge and
count geometry, then restores playback. The desktop flow runs it in light and
dark themes and checks the reduced-motion still state. The phone flow runs it in
the open navigation sheet in both themes.

Verification passed:

- `pnpm exec vitest run components/app-sidebar/sections/tasks-section.test.tsx`
  (6 tests)
- Desktop `chromium` live count case in
  `tests/layout/workspace-picker-shortcut.spec.ts`
- Phone `mobile-chrome` selection and stop case in
  `tests/layout/mobile-workspace-running-counts.spec.ts`
- `pnpm run lint`, `pnpm run typecheck`, `pnpm run lint:e2e-sleeps`
- `python3 scripts/list-docs.py validate`,
  `python3 scripts/lint-spec-files.py --all`, `git diff --check`

The timing follow-up increased the cycle to two seconds, reducing the pulse
rate by 20%. Both targeted Playwright cases passed with `--no-build` after
`make build-web-e2e`. The six heading unit tests and specification checks
also passed.
