---
id: "06-office-routine-editor"
title: "Make routine schedules and policies readable"
status: done
wave: 2
depends_on: []
plan: "plan.md"
requirements:
  - REQ-OFFICE-SETTINGS-LAYOUT-002
acceptance_criteria:
  - AC-OFFICE-SETTINGS-LAYOUT-002.1
  - AC-OFFICE-SETTINGS-LAYOUT-002.2
  - AC-OFFICE-SETTINGS-LAYOUT-002.3
system_design:
  - ../../specs/office/system-design/settings-layout.md
---

# Task 06 Make routine schedules and policies readable

## Summary

Give an Office routine a readable schedule summary and a phone form that fits its policies.

## In scope

- Show the assignee, trigger or schedule state, and the next run when available.
- Use plain policy labels and preserve the existing selectable values, fields, and validation.
- Stack long policy controls on phones. Keep the Save and Run now actions readable.

## Out of scope

- Scheduling, concurrency, catch-up, and run-state changes.

## Acceptance

- An enabled routine with no schedule remains identifiable. A scheduled routine shows its next run where known.
- A 393 px phone shows the full selected policy and lets the user change and save it.
- Cron, time zone, limits, and error state remain accessible with the same save effects.

## ASCII UI preview

See [UI-06 Office routine detail](plan.md#ui-06-office-routine-detail) and the acceptance IDs above.

```text
Review open incidents            [Run now] [Save]
Morgan | Enabled | Weekdays at 09:00 UTC
When it runs
Run behavior
  If a run is already active
  [Skip if active                       v]
Phone stacks each label and its control.
```

## Verification

Run from the repository root with the dependencies in the plan.

```bash
pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/office/routine-catch-up-policy-ui.spec.ts tests/office/routine-schedule-state.spec.ts
pnpm --dir apps/web e2e:run --host --shards 1 --no-build --project mobile-chrome tests/office/mobile-routine-catch-up-policy-ui.spec.ts tests/office/mobile-routine-schedule-state-layout.spec.ts
```

## Files likely touched

- `apps/web/app/office/routines/[id]/routine-detail-view.tsx`
- `apps/web/app/office/routines/schedule-state-badge.tsx`
- `apps/web/e2e/tests/office/routine-catch-up-policy-ui.spec.ts`
- `apps/web/e2e/tests/office/mobile-routine-catch-up-policy-ui.spec.ts`
- `apps/web/e2e/tests/office/mobile-routine-schedule-state-layout.spec.ts`

Update the relevant English and translated labels in the existing locale namespaces.

## Dependencies

None.

## Risks

- Unsaved trigger settings can disagree with the actual scheduled state. Label the saved state from the existing schedule source.

## Parallelism

Sequential in the primary session.

## Inputs

- Read Routines in the system design and the Office schedule-state and catch-up contracts.

## Results

Desktop and phone checks passed for routine scheduling state and catch-up policy. The next run uses the persisted schedule.
