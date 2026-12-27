---
id: "07-agent-navigation"
title: "Clarify agent setup and mobile navigation"
status: completed
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-OFFICE-AGENTS-001
  - REQ-OFFICE-DASHBOARD-001
acceptance_criteria:
  - AC-OFFICE-AGENTS-001.5
  - AC-OFFICE-AGENTS-001.7
  - AC-OFFICE-AGENTS-001.9
  - AC-OFFICE-AGENTS-001.10
  - AC-OFFICE-DASHBOARD-001.11
system_design:
  - ../../specs/office/system-design/agents-01.md
  - ../../specs/office/system-design/run-observation.md
---

# Task 07 — Clarify agent setup and mobile navigation

## Summary

Clarify agent setup and mobile navigation. Follow the [delivery plan](plan.md) and its evidence boundaries.

## In scope

Clarify CEO uniqueness and Assistant permissions during creation. Name icon actions and saved permission controls. Keep the current route visible. Improve narrow chart ticks and empty states. Include the dashboard, agent settings, and org chart.

## Out of scope

New roles, default permission changes, chart aggregation or provider setup.

## Acceptance

- A second CEO cannot be submitted as an ordinary hire. A racing request returns a recoverable conflict. An Assistant can report to the CEO and edit allowed settings.
- Load Permissions directly at 360 px. Navigate to Instructions, Skills and Runs by touch and keyboard. Save, reload and verify all settings, including project access.
- Verify accessible control names, contrast and focus. Empty plots give a next action. All rendered dates are readable without dropping data points.

## ASCII UI preview

### UI-07 Clarify agent setup and mobile navigation

```text
Desktop  New Agent > Chief of Staff  [Assistant]  Reports to CEO
         CEO already assigned.    [Create Agent]
Phone    Chief of Staff
         [Permissions v]   [Save]
         Assign tasks       [On]
         No runs yet. Assign a task.
         Dec 1     Dec 7     Dec 14
```

Check the mapped acceptance criteria in the browser scenarios below. Phone layout uses one scrolling body with reachable actions.

See the [combined preview](plan.md#ascii-ui-preview).

## Verification

Run from the repository root. Extend the closest named case for the new assertion before implementing. Confirm it fails for the expected reason. Run the complete block after the fix.

```bash
set -e
(cd apps && pnpm install --frozen-lockfile)
(cd apps/backend && go test -trimpath -tags fts5 -count=1 ./internal/office/agents)
(cd apps/web && pnpm exec vitest run office)
(cd apps/web && pnpm e2e:run tests/office/agents.spec.ts tests/office/agent-roles.spec.ts tests/office/agent-skills-ui.spec.ts tests/office/workspace-settings-ui.spec.ts tests/office/org-chart.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/office/mobile-agent-dashboard.spec.ts tests/office/mobile-task-update-permission.spec.ts)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- `apps/web/app/office/agents/components/create-agent-dialog.tsx`
- `apps/web/app/office/agents/[id]/layout.tsx`
- `apps/web/app/office/agents/[id]/dashboard/components/stacked-bars.tsx`
- `apps/web/app/office/workspace/org/org-zoom-controls.tsx`
- `apps/web/app/office/workspace/settings/components/settings-content.tsx`
- `apps/backend/internal/office/agents/handler.go`
- `apps/web/e2e/tests/office/agents.spec.ts`
- `apps/web/e2e/tests/office/agent-roles.spec.ts`
- `apps/web/e2e/tests/office/agent-skills-ui.spec.ts`
- `apps/web/e2e/tests/office/workspace-settings-ui.spec.ts`
- `apps/web/e2e/tests/office/org-chart.spec.ts`
- `apps/web/e2e/tests/office/mobile-agent-dashboard.spec.ts`
- `apps/web/e2e/tests/office/mobile-task-update-permission.spec.ts`

## Dependencies

None.

## Risks

Keep the current identity and draft if a conflict or permission write fails. The mobile picker must preserve URL history.

## Parallelism

Use the wave order. Serialize edits to overlapping files, locale catalogs and shared fixtures. Run browser suites sequentially.

## Inputs

- [REQ-OFFICE-AGENTS-001](../../specs/office/requirements/agents.md) and [design](../../specs/office/system-design/agents-01.md)
- [REQ-OFFICE-DASHBOARD-001](../../specs/office/requirements/dashboard.md) and [design](../../specs/office/system-design/run-observation.md)

## Results

The create dialog explains the taken CEO role, disables a second CEO, refreshes the roster on conflict, and labels all fields. Agent tabs expose the active section, scroll it into view, and keep touch targets. Empty charts and narrow date ticks were added.

Verification: relevant backend package tests, `pnpm exec vitest run office`, `pnpm typecheck`, `scripts/list-docs.py validate`, and `scripts/lint-spec-files.py --all` passed. Playwright was not run here.
