---
id: "02-sidebar"
title: "Keep sidebar activity counts authoritative"
status: done
wave: 1
depends_on: []
plan: plan.md
requirements:
  - REQ-UI-SIDEBAR-EFFECTIVE-TASK-TREE-STATE-002
acceptance_criteria:
  - AC-UI-SIDEBAR-EFFECTIVE-TASK-TREE-STATE-002.1
  - AC-UI-SIDEBAR-EFFECTIVE-TASK-TREE-STATE-002.4
  - AC-UI-SIDEBAR-EFFECTIVE-TASK-TREE-STATE-002.7
system_design:
  - ../../specs/ui/system-design/sidebar-effective-task-tree-state.md
---

# Task 02: Keep sidebar activity counts authoritative

## Summary

Change `mobile-task-list-facets.ts` to apply facet-scoped counts to each rendered row, and update local sidebar eligibility around `sidebar-local-projection.ts` and `sidebar-page-overviews.ts` to require known running state before publishing a locally computed activity count.

- In a three-level phone plugin group, both resting parent rows show a ring for an included running grandchild. A sibling facet does not contribute visible children.
- Missing summary state uses a server-backed page. An explicit false remains eligible as a known state.

Reuse the current indicator and row layout in the [plan preview](plan.md#ascii-ui-preview).

## Verification

- `cd apps/web && pnpm exec vitest run components/task/mobile/mobile-task-list-facets.test.ts lib/sidebar/sidebar-local-conformance.test.ts lib/sidebar/sidebar-local-view.test.ts`
- `cd apps/web && pnpm e2e:run --project mobile-chrome tests/task/mobile-sidebar-group-activity.spec.ts`

## Results

Implemented:

- Phone facet rows: every rendered row, roots and nested child rows, carries `runningSubtaskCount`. A row uses the local running count only when its descendants are all loaded with known running state. Otherwise it uses the server `running_subtask_count`, taking the larger value.
- Fallback: when a row's local state is unknown or it has paged-out descendants, the server count minus the known running descendants on this page that sit in other facet sections stands in. A running child in another facet no longer shows a ring on an unknown-state row.
- Coverage: a sidebar task set that contains a child task without a boolean `has_running_session` returns no coverage (`coveredTaskOverviews` returns null), so the server page stays authoritative for the counts.
- Deviation from the work order text: the gate is in `lib/state/slices/task-overview-coverage.ts`. `sidebar-page-overviews.ts` and `sidebar-local-projection.ts` are unchanged, because the gate only needs the child running flags.

Verified:

- RED: three new unit tests (three-level nested counts, unknown state uses the server count, child running flag coverage) failed before the change.
- GREEN: `components/task/mobile/mobile-task-list-facets.test.ts`, `lib/sidebar/sidebar-local-conformance.test.ts`, `lib/sidebar/sidebar-local-view.test.ts`, and `lib/state/slices/task-overview-coverage.test.ts` pass (part of the 283-test web run).
- `pnpm e2e:run --project mobile-chrome tests/task/mobile-sidebar-group-activity.spec.ts`: 1 passed. This run used the code before a type-only change to the entry map; typecheck and the facets unit test pass after it.
- `pnpm e2e:run --project chromium tests/task/sidebar-group-activity.spec.ts`: 1 passed.
- Review round: `mobile-task-list-facets.test.ts` 7 of 7 pass, including the cross-facet regression, which failed before the fix (`expected 1 to be 0`).
