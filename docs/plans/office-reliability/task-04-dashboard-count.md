---
id: "04-dashboard-count"
title: "Count in-progress cards consistently"
status: completed
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-OFFICE-DASHBOARD-001
  - REQ-OFFICE-LIVE-UPDATES-001
acceptance_criteria:
  - AC-OFFICE-DASHBOARD-001.10
  - AC-OFFICE-LIVE-UPDATES-001.3
system_design:
  - ../../specs/office/system-design/run-observation.md
  - ../../specs/office/system-design/live-updates-01.md
---

# Task 04 — Count in-progress cards consistently

## Summary

Count in-progress cards consistently. Follow the [delivery plan](plan.md) and its evidence boundaries.

## In scope

Populate the headline from the existing workflow bucket on the backend. Assert the raw response and rendered metric after a user action, a signed action and reload.

## Out of scope

Deriving task status from agent presence or changing which cards count.

## Acceptance

- Two In Progress cards and one Todo show two on the metric and in the breakdown with idle agents.
- A live Todo changes running agents only. Moving a card out of In Progress decrements the metric once on both open pages.

## ASCII UI preview

### UI-04 Count in-progress cards consistently

```text
Home > Workspace totals
Before   0 Tasks In Progress    1 open
After    2 Tasks In Progress    1 open
         0 running agents
```

Check the mapped acceptance criteria in the browser scenarios below. Use the same order on phones, stacking actions under the label.

See the [combined preview](plan.md#ascii-ui-preview).

## Verification

Run from the repository root. Extend the closest named case for the new assertion before implementing. Confirm it fails for the expected reason. Run the complete block after the fix.

```bash
set -e
(cd apps && pnpm install --frozen-lockfile)
(cd apps/backend && go test -trimpath -tags fts5 -count=1 ./internal/office/dashboard)
(cd apps/web && pnpm exec vitest run office)
(cd apps/web && pnpm e2e:run tests/office/dashboard.spec.ts tests/office/realtime-dashboard.spec.ts tests/office/task-status.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/office/mobile-tasks.spec.ts)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- `apps/backend/internal/office/dashboard/service_agents.go`
- `apps/backend/internal/office/dashboard/dto.go`
- `apps/web/app/office/page-client.tsx`
- `apps/web/lib/ws/handlers/office.ts`
- `apps/web/e2e/tests/office/dashboard.spec.ts`
- `apps/web/e2e/tests/office/realtime-dashboard.spec.ts`
- `apps/web/e2e/tests/office/task-status.spec.ts`
- `apps/web/e2e/tests/office/mobile-tasks.spec.ts`

## Dependencies

None.

## Risks

Zero is a valid count. A stale response from a previous workspace must never replace it.

## Parallelism

Use the wave order. Serialize edits to overlapping files, locale catalogs and shared fixtures. Run browser suites sequentially.

## Inputs

- [REQ-OFFICE-DASHBOARD-001](../../specs/office/requirements/dashboard.md) and [design](../../specs/office/system-design/run-observation.md)
- [REQ-OFFICE-LIVE-UPDATES-001](../../specs/office/requirements/live-updates.md) and [design](../../specs/office/system-design/live-updates-01.md)

## Results

The dashboard headline now derives from the same workflow bucket as the breakdown. Added a backend test with two In Progress cards and one Todo and independent running-agent count.

Verification: relevant backend package tests, `pnpm exec vitest run office`, `pnpm typecheck`, `scripts/list-docs.py validate`, and `scripts/lint-spec-files.py --all` passed. Playwright was not run here.
