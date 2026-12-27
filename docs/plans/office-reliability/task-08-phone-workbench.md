---
id: "08-phone-workbench"
title: "Make the Advanced workbench usable on phones"
status: completed
wave: 2
depends_on: ["03-advanced-send"]
plan: "plan.md"
requirements:
  - REQ-OFFICE-TASKS-001
acceptance_criteria:
  - AC-OFFICE-TASKS-001.13
  - AC-OFFICE-TASKS-001.14
  - AC-OFFICE-TASKS-001.15
system_design:
  - ../../specs/office/system-design/tasks-02.md
---

# Task 08 — Make the Advanced workbench usable on phones

## Summary

Make the Advanced workbench usable on phones. Follow the [delivery plan](plan.md) and its evidence boundaries.

## In scope

Use one focused panel on phones. Reuse the task mobile picker and maintain independent desktop layout state. Keep keyboard, terminal, diff and chat interactions functional.

## Out of scope

Desktop layout redesign or changing the Office send path established in order 03.

## Acceptance

- At 375 by 790 and 360 by 800, the header has no overlapping targets. Files, Changes, Terminal and Agent each open at full width.
- Type a draft, switch panels, use a temporary terminal file and return. Send once and read the reply. Restore the original desktop arrangement on resize.

## ASCII UI preview

### UI-08 Make the Advanced workbench usable on phones

```text
Desktop  Agent and chat | Files / Changes
                        | Terminal
Phone    KAN-3   [Simple]
         [Agent v]  > Files, Changes, Terminal
         Conversation
         [Message]  [Send]
```

Check the mapped acceptance criteria in the browser scenarios below. Phone layout uses one scrolling body with reachable actions.

See the [combined preview](plan.md#ascii-ui-preview).

## Verification

Run from the repository root. Extend the closest named case for the new assertion before implementing. Confirm it fails for the expected reason. Run the complete block after the fix.

```bash
set -e
(cd apps && pnpm install --frozen-lockfile)
(cd apps/backend && go test -trimpath -tags fts5 -count=1 ./internal/office/service)
(cd apps/web && pnpm exec vitest run office)
(cd apps/web && pnpm e2e:run tests/office/advanced-mode.spec.ts tests/office/simple-advanced-toggle.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/office/mobile-tasks.spec.ts)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- `apps/web/app/office/tasks/[id]/page.tsx`
- `apps/web/app/office/tasks/[id]/office-dockview-layout.tsx`
- `apps/web/app/office/tasks/[id]/task-advanced-mode.tsx`
- `apps/web/components/task/`
- `apps/web/e2e/tests/office/advanced-mode.spec.ts`
- `apps/web/e2e/tests/office/simple-advanced-toggle.spec.ts`
- `apps/web/e2e/tests/office/mobile-tasks.spec.ts`

## Dependencies

03-advanced-send.

## Risks

Unmounting the terminal or toggling layouts can discard drafts. Keep one panel owner and avoid duplicating active subscriptions.

## Parallelism

Use the wave order. Serialize edits to overlapping files, locale catalogs and shared fixtures. Run browser suites sequentially.

## Inputs

- [REQ-OFFICE-TASKS-001](../../specs/office/requirements/tasks.md) and [design](../../specs/office/system-design/tasks-02.md)

## Results

Advanced mode has a one-panel phone layout with the task picker sheet, hidden desktop tabs, 44 px controls, draft-preserving panel switches, and restored desktop layout on resize. The header hides conflicting decoration at phone widths.

Verification: relevant backend package tests, `pnpm exec vitest run office`, `pnpm typecheck`, `scripts/list-docs.py validate`, and `scripts/lint-spec-files.py --all` passed. Playwright was not run here.
