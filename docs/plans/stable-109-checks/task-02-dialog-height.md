---
id: "02-dialog-height"
title: "Measure the dialog after its opening animation"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-CROSS-WORKSPACE-TRANSFER-004
acceptance_criteria:
  - AC-TASKS-CROSS-WORKSPACE-TRANSFER-004.5
system_design:
  - ../../specs/tasks/system-design/cross-workspace-task-transfer.md
---

# Measure the dialog after its opening animation

## Summary

The [mobile run](https://github.com/kdlbs/kandev/actions/runs/49420081332/job/152123501399) measured 43.835 CSS pixels during a change from drawer to dialog. Visibility alone allows the opening transform to affect the bounding box.

## In scope

Reuse `waitForFiniteAnimations(form.desktopDialog)` after the drawer disappears and before reading the submit button's bounding box. Keep the existing phone measurements.

## Out of scope

No CSS, animation duration, viewport, or threshold changes.

## Acceptance

- At 767 px, select the destination and step. At 768 px, verify the dialog retains an enabled submit action after the drawer disappears.
- On a coarse pointer the settled button measures at least 44 CSS pixels high with no rounding, tolerance or document overflow.

## Verification

Run the existing boundary scenario repeatedly for AC-TASKS-CROSS-WORKSPACE-TRANSFER-004.5.

```bash
cd apps/web
pnpm e2e:run --host --project mobile-chrome tests/kanban/mobile-task-workspace-move.spec.ts -- --grep '768px' --repeat-each=5
```

## Files likely touched

- `apps/web/e2e/tests/kanban/mobile-task-workspace-move.spec.ts`

## Dependencies

None.

## Risks

A persistent undersized target must still fail after all finite animations settle.

## Results

AC-TASKS-CROSS-WORKSPACE-TRANSFER-004.5 passed five of five runs on top of `80782bb21f18` with the dialog wait added. The command above used `--no-build` after `--host` to reuse the unchanged application build from the diagnostic run. The enabled button measured at least 44 CSS pixels after the switch, with no horizontal overflow.

### Diagnostic evidence

At `80782bb21f18`, a temporary probe recorded the rendered submit height at the dialog's animation start, at the existing assertion point, and after `waitForFiniteAnimations`. All three Mobile Chrome runs measured 42.2854, 44 and 44 CSS pixels respectively. The transient shrinkage was reproducible. The original assertion did not fail locally. No CSS adjustment is indicated. The probe was removed.

```bash
cd apps/web
pnpm e2e:run --host --project mobile-chrome tests/kanban/mobile-task-workspace-move.spec.ts -- --grep '768px' --repeat-each=3 --reporter=list
```
