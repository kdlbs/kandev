---
id: "02-split-control-ui"
title: "Narrow #4628 to read APIs"
status: done
specification_version: 1
wave: 2
depends_on:
  - "01-task-owned-counts"
plan: "plan.md"
requirements:
  - REQ-TASKS-WORKSPACE-OVERVIEW-COUNTS-001
acceptance_criteria:
  - AC-TASKS-WORKSPACE-OVERVIEW-COUNTS-001.1
  - AC-TASKS-WORKSPACE-OVERVIEW-COUNTS-001.4
  - AC-TASKS-WORKSPACE-OVERVIEW-COUNTS-001.5
  - AC-TASKS-WORKSPACE-OVERVIEW-COUNTS-001.6
system_design:
  - ../../specs/tasks/system-design/workspace-overview-counts.md
---

# Task 02: Narrow #4628 to read APIs

## Summary

Keep the core count API and the Office read-only aggregate in #4628. Return
Integrated Control presentation to the base branch behavior. Document how the
dependent PRs use the core count response.

## Scope

- Remove the provisional `dashboard?view=control` contract and #4628's extra panels and actions. Use the current base to identify the added code, tests, and copy.
- Restore the base behavior on desktop and phone. Reconcile the three draft Integrated Control requirements, their design, and the previous work orders with the reduced PR scope.
- Verify the batched count request in a browser with Office disabled. Record the route and partial result contract for #5636 and #5682.

## Acceptance

1. The #4628 application diff contains the core count API and the independently reviewable Office aggregate API. The existing Integrated Control views match the current base behavior.
2. A browser can read counts for two ordinary workspaces with Office disabled. One page request supplies the counts.
3. The updated PR links the core count contract and the integration order for the picker and per-task reasons.

## ASCII UI preview

**UI-01 Existing Integrated Control after scope cleanup**

```text
Desktop                             Phone
Integrated control / Overview       [Menu] Integrated control / Overview
[Workspaces] [Coordinators]         [Workspaces]
[Current conversations]             [Coordinators]
Engineering                         [Current conversations]
Support                             Engineering, Support
```

See [the full preview](plan.md#ascii-ui-preview). The desktop and phone flow
both retain the existing header and scroll behavior. The picker UX from UI-02
is delivered in #5682.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/integrated-control/integrated-control-page.tsx",
    "docs/plans/integrated-control-office-aggregate/plan.md",
    "docs/plans/integrated-control-office-aggregate/task-01-office-workspace-aggregate-api.md",
    "docs/plans/integrated-control-office-aggregate/task-04-workspace-recent-activity.md",
    "docs/specs/office/requirements/workspace-overview.md",
    "docs/specs/office/system-design/workspace-overview.md"
  ],
  "scenarios": [
    {
      "id": "control-read-boundaries",
      "owner": "kandev",
      "setup": "Prepare Kanban boards and the existing Office aggregate fixture.",
      "action": "Open Integrated Control in the browser fixture and read the authorized counts and Office aggregate.",
      "expected": "The flagged Integrated Control route and the Office read remain available independently of Kanban overview.",
      "check": "(cd apps/backend && go test -trimpath ./internal/task/repository/sqlite ./internal/task/service ./internal/backendapp -run '^TestWorkspace(Overview|RunningTaskCounts)' -count=1) && (cd apps/backend && go test -trimpath ./internal/office/dashboard ./internal/office/repository/sqlite -run '^Test(GetWorkspacesAggregate|QueryTaskBreakdown|BucketTaskBreakdown)' -count=1) && (cd apps/web && pnpm e2e:run --host --no-build --project chromium e2e/tests/coordinator/integrated-control.spec.ts e2e/tests/layout/workspace-picker-shortcut.spec.ts -- --retries=0) && (cd apps/web && pnpm e2e:run --host --no-build --project mobile-chrome e2e/tests/coordinator/mobile-integrated-control.spec.ts -- --retries=0)",
      "ac": [
        "AC-TASKS-WORKSPACE-OVERVIEW-COUNTS-001.1",
        "AC-TASKS-WORKSPACE-OVERVIEW-COUNTS-001.4",
        "AC-TASKS-WORKSPACE-OVERVIEW-COUNTS-001.5",
        "AC-TASKS-WORKSPACE-OVERVIEW-COUNTS-001.6"
      ],
      "surfaces": []
    }
  ]
}
```

## Verification

```bash
(cd apps/backend && go test -trimpath ./internal/task/repository/sqlite ./internal/task/service ./internal/backendapp -run '^TestWorkspace(Overview|RunningTaskCounts)' -count=1)
(cd apps/backend && go test -trimpath ./internal/office/dashboard ./internal/office/repository/sqlite -run '^Test(GetWorkspacesAggregate|QueryTaskBreakdown|BucketTaskBreakdown)' -count=1)
(cd apps/web && pnpm e2e:run --host --no-build --project chromium e2e/tests/coordinator/integrated-control.spec.ts e2e/tests/layout/workspace-picker-shortcut.spec.ts -- --retries=0)
(cd apps/web && pnpm e2e:run --host --no-build --project mobile-chrome e2e/tests/coordinator/mobile-integrated-control.spec.ts -- --retries=0)
```

```bash
(cd apps/backend && go test -trimpath ./internal/office/dashboard ./internal/office/repository/sqlite -run '^Test(GetWorkspacesAggregate|QueryTaskBreakdown|BucketTaskBreakdown)' -count=1)
(cd apps/backend && go test -trimpath ./internal/backendapp -run '^(TestOfficeScope|TestOfficeRoute|TestWorkspaceOverviewRoutes)' -count=1)
(cd apps/web && pnpm run typecheck)
(cd apps/web && pnpm run i18n:check)
(cd apps/web && pnpm e2e:run --project chromium e2e/tests/coordinator/integrated-control.spec.ts -- --retries=0)
(cd apps/web && pnpm e2e:run --project mobile-chrome e2e/tests/coordinator/mobile-integrated-control.spec.ts -- --retries=0)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

Extend the shared coordinator browser scenario for the Office-off count read.
After the dependents adopt the core routes, verify UI-02 and partial results
through their desktop and phone coverage before landing #5682.

## Likely files

- `apps/backend/internal/office/dashboard` and `apps/backend/internal/office/repository/sqlite`
- `apps/web/components/integrated-control` and `apps/web/hooks/domains/coordinator`
- `apps/web/e2e/tests/coordinator/integrated-control-helpers.ts`
- `docs/specs/ui/requirements/integrated-control-navigation.md` and its paired system design
- `docs/specs/office/requirements/workspace-overview.md` and its paired system design
- `docs/plans/integrated-control-office-aggregate`

## Dependencies and risks

Task 01 supplies the core route. The #5636 and #5682 branches use the previous
projection. Verify their integration against the new head before closing the
related stack work. Keep base branch fixes when removing branch-only changes.

## Results

```json
[
  {
    "id": "control-read-boundaries",
    "attempt": 1,
    "observed": "The flagged Integrated Control route and the Office read remain available independently of Kanban overview.",
    "revision": "98505ddbfc91832ac2fce91e5bd41d2f8ec93619 with PR fixup working-tree changes captured in the input digest",
    "digest": "dbc9e2d5e773e1dcbdd618b275d8d817d29dc137a1519319f289a172e40cf8e1",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/kanban-overview-delivery/r2-overview-go.log",
      "/root/.cache/kdev-control/runs/kanban-overview-delivery/r2-aggregate-go.log",
      "/root/.cache/kdev-control/runs/kanban-overview-delivery/r2-desktop.log",
      "/root/.cache/kdev-control/runs/kanban-overview-delivery/r2-phone.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/kanban-overview-delivery/r2-overview-go.log": "5a08e3a938f70b2a9c1b945837ba916d9e10d7fc7a54321ed7af60d92a219ea4",
      "/root/.cache/kdev-control/runs/kanban-overview-delivery/r2-aggregate-go.log": "85dfcc8d13230d1c38b102c0825caf7354412ed82c4e65b1fc63413cf7eef203",
      "/root/.cache/kdev-control/runs/kanban-overview-delivery/r2-desktop.log": "e20e3aceac16d8f0c1bc896031a8faf49c1e8366cba6c7d4762c040b60475898",
      "/root/.cache/kdev-control/runs/kanban-overview-delivery/r2-phone.log": "bb91619ea541d71439c9961b8a66792c18cf6f8ea1a26b2e7752f45899131708"
    }
  }
]
```

- The Office aggregate, dashboard, and route scope tests passed. The Office
  agent-count test exercised batching and soft-deleted profiles.
- The Office-off browser case read ready counts of one and zero for two
  workspaces in one request. The desktop Chromium and phone `mobile-chrome`
  coordinator suites each passed all six tests.
- Web typecheck and `pnpm run i18n:check` passed. The i18n check reported the
  existing orphan-key warning.
- The synthetic merge with `main` at `35031c4ba0b1` was clean. Focused Go tests,
  changed-file Go lint, and the documentation checks passed.
- Merge checks against `39279114f93d` (#5636) and `a3071c638ffc` (#5682) found
  conflicts in the provisional Office projection. These branches need to adopt
  the task-owned reads in the delivery order recorded in the plan.
