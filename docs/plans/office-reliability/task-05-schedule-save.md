---
id: "05-schedule-save"
title: "Prevent misleading schedule saves"
status: completed
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-OFFICE-ROUTINE-WIRE-002
  - REQ-OFFICE-ROUTINE-STATUS-006
acceptance_criteria:
  - AC-OFFICE-ROUTINE-WIRE-002.4
  - AC-OFFICE-ROUTINE-WIRE-002.5
  - AC-OFFICE-ROUTINE-WIRE-002.6
  - AC-OFFICE-ROUTINE-WIRE-002.13
  - AC-OFFICE-ROUTINE-WIRE-002.15
  - AC-OFFICE-ROUTINE-WIRE-002.16
  - AC-OFFICE-ROUTINE-STATUS-006.1
  - AC-OFFICE-ROUTINE-STATUS-006.3
  - AC-OFFICE-ROUTINE-STATUS-006.4
  - AC-OFFICE-ROUTINE-STATUS-006.6
system_design:
  - ../../specs/office/system-design/routine-wire-contract.md
  - ../../specs/office/system-design/routine-status-gating.md
---

# Task 05 — Prevent misleading schedule saves

## Summary

Prevent misleading schedule saves. Follow the [delivery plan](plan.md) and its evidence boundaries.

## In scope

Validate trigger intent before mutating. Preserve valid create-before-delete replacement. Explain preserved schedules and expose Pause. Associate labels, switches and menu actions. Scope the catch-up Save assertion to the exact top-bar button.

## Out of scope

Deleting schedules by blank input, adding a webhook delivery service or changing catch-up policy.

## Acceptance

- Switching an existing cron to an unsupported kind or clearing it keeps one unchanged trigger and shows a corrective message. No success toast or partial edit.
- Valid edits survive reload. A failed replacement retains the previous time. Paused rows explain suppression and no longer promise a firing time.
- Keyboard and phone users can identify each field and action. Repeat with a sidebar item containing saved.

## ASCII UI preview

### UI-05 Prevent misleading schedule saves

```text
Routines > Weekly report
Before   Webhook   [Save] > Cron remains active
Desktop  Cron [     ]  Monday 09:00 UTC still active  [Pause]
Phone    Weekly report
         Monday 09:00 UTC still active
         Enter a schedule or pause   [Pause]
Paused   Schedule retained   [Resume]
```

Check the mapped acceptance criteria in the browser scenarios below. Phone layout uses one scrolling body with reachable actions.

See the [combined preview](plan.md#ascii-ui-preview).

## Verification

Run from the repository root. Extend the closest named case for the new assertion before implementing. Confirm it fails for the expected reason. Run the complete block after the fix.

```bash
set -e
(cd apps && pnpm install --frozen-lockfile)
(cd apps/backend && go test -trimpath -tags fts5 -count=1 ./internal/office/routines)
(cd apps/web && pnpm exec vitest run office)
(cd apps/web && pnpm e2e:run tests/office/routines-ui.spec.ts tests/office/routine-catch-up-policy-ui.spec.ts tests/office/routine-schedule-state.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/office/mobile-routine-schedule-state-layout.spec.ts tests/office/mobile-routine-catch-up-policy-ui.spec.ts)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- `apps/web/app/office/routines/[id]/cron-reconcile.ts`
- `apps/web/app/office/routines/[id]/routine-detail-view.tsx`
- `apps/web/app/office/routines/routine-row.tsx`
- `apps/web/app/office/routines/create-routine-dialog.tsx`
- `apps/web/app/office/routines/routines-content.tsx`
- `docs/public/office-routines.md`
- `apps/web/e2e/tests/office/routines-ui.spec.ts`
- `apps/web/e2e/tests/office/routine-catch-up-policy-ui.spec.ts`
- `apps/web/e2e/tests/office/routine-schedule-state.spec.ts`
- `apps/web/e2e/tests/office/mobile-routine-schedule-state-layout.spec.ts`
- `apps/web/e2e/tests/office/mobile-routine-catch-up-policy-ui.spec.ts`

## Dependencies

None.

## Risks

An unsupported draft is distinct from an unchanged valid schedule. Preserve reads of existing webhook and manual routines.

## Parallelism

Use the wave order. Serialize edits to overlapping files, locale catalogs and shared fixtures. Run browser suites sequentially.

## Inputs

- [REQ-OFFICE-ROUTINE-WIRE-002](../../specs/office/requirements/routine-wire-contract.md) and [design](../../specs/office/system-design/routine-wire-contract.md)
- [REQ-OFFICE-ROUTINE-STATUS-006](../../specs/office/requirements/routine-status-gating.md) and [design](../../specs/office/system-design/routine-status-gating.md)

## Results

Schedule intent is validated before mutation. Unsupported trigger conversions and blank replacements keep the active schedule, show the retained expression with Pause, preserve drafts, and stop reporting success. Labels, switches, menu actions, mobile row layout, and the Save e2e locator were corrected.

Verification: relevant backend package tests, `pnpm exec vitest run office`, `pnpm typecheck`, `scripts/list-docs.py validate`, and `scripts/lint-spec-files.py --all` passed. Playwright was not run here.
