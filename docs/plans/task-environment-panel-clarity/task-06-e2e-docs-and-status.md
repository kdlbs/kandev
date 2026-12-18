---
id: "06-e2e-docs-and-status"
title: "E2E, docs, and status"
status: done
wave: 4
depends_on:
  - "05-reset-needed-marks-and-git-warnings"
plan: "plan.md"
requirements:
  - REQ-WORKSPACES-TASK-ENV-MANAGER-004
  - REQ-WORKSPACES-TASK-ENV-MANAGER-005
  - REQ-WORKSPACES-TASK-ENV-MANAGER-007
acceptance_criteria:
  - AC-WORKSPACES-TASK-ENV-MANAGER-004.3
  - AC-WORKSPACES-TASK-ENV-MANAGER-004.6
  - AC-WORKSPACES-TASK-ENV-MANAGER-005.8
  - AC-WORKSPACES-TASK-ENV-MANAGER-007.1
  - AC-WORKSPACES-TASK-ENV-MANAGER-007.5
system_design:
  - ../../specs/workspaces/system-design/task-environment-manager.md
---

# Task 06: E2E, docs, and status

## Summary

Prove the new behavior in Playwright, update public docs, and promote the
specification statuses.

## In scope

- Desktop spec: section order; edit a binding's secret value from Settings
  and see the row shaded and listed in the notice; select the reset-needed
  chip and see only matching rows; reset and see marks clear; an unignored `.env` shows the Git warning tooltip.
- Phone spec: tap a state icon and see its drawer; no horizontal overflow.
- `docs/public/executors.md`: describe sections, reset-needed marks, and the
  Git warning, via `/docs-maintainer`.
- Promote the requirement to `active`, the system design to `current`, and
  this plan to `implemented` after all work orders pass.

## Out of scope

New behavior.

## Acceptance

1. Both specs pass against the production build.
2. Public docs describe precedence order, reset-needed marks, and the Git
   warning.

## Verification

```bash
cd apps/web && pnpm e2e:run tests/task/task-environment-panel.spec.ts
cd apps/web && pnpm e2e:run --no-build --project mobile-chrome tests/task/mobile-task-environment-panel.spec.ts
node scripts/validate-public-docs.mjs
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
```

## Likely files

- `apps/web/e2e/tests/task/task-environment-panel.spec.ts`
- `apps/web/e2e/tests/task/mobile-task-environment-panel.spec.ts`
- `apps/web/e2e/tests/task/task-environment-panel-helpers.ts`
- `docs/public/executors.md`

## Risks

The reset step relaunches the mock agent; wait for the session to reach a
running state before asserting cleared marks.

## Results

- Desktop E2E: section and group order, shaded row and secret, notice key
  list, pending filter with `1 of N`, Git warning tooltip, marks after
  reload, and reset clearing the notice and marks.
- Phone E2E: shaded row, visible row actions, and the hint drawer.
- `docs/public/executors.md` describes sections, ranks, marks, filters, the
  Git warning, and the reset behavior.
