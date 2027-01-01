---
id: "01-preserve-outgoing-layout"
title: "Preserve the departing task's layout"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-UI-TASK-LAYOUT-PROFILES-001
acceptance_criteria:
  - AC-UI-TASK-LAYOUT-PROFILES-001.12
system_design:
  - ../../specs/ui/system-design/task-layout-profiles.md
---

# Task 01: Preserve the departing task's layout

## Summary

Save and release the outgoing desktop Dockview layout before the next task
may reconcile its panels. Use the owner of the mounted layout for persistence,
including while the next task's session or environment ID is still loading.

## In scope

- Extend the desktop backup switch to handle a task change with no resolved
  session or environment. Coordinate the route-owned session with current
  application selection. Preserve the explicit switch helper path and
  the same-environment handoff.
- Save the departing grid using its actual owner. Release it once to the
  existing default workbench when the incoming task has no environment.
  Adopt the incoming environment's own saved layout when its ID becomes
  available. Route and session effects must check live ownership before
  mutating the grid. Run reconciliation after the current restore settles.
- Fence the debounce, unload flush, and handoff restore completion by the
  originating API and layout application. Keep outgoing maximize and hidden
  pane handling and explicit reset behavior.
- Add the focused regressions below. Extend existing browser coverage for
  archive navigation and layout restoration.

## Out of scope

- Storage migration or automatic reset of layouts already affected.
- Resizing algorithms, default profile content, archive behavior, backend
  changes, and mobile or tablet composition.

## Acceptance

1. With either loading order and different environments, A's saved record
   retains A's groups and tabs.
   Returning to A and reloading preserves the separate Agent and Files/Changes
   groups when A had those groups. No intermediate record for A contains B's
   session tabs.
2. When B has no environment, its saved conversation remains readable without
   launching an agent or writing B's layout into A's record. A late environment
   ID restores B's layout. A known shared environment keeps its live grid;
   deliberate single-group layouts, hidden right panes, and maximize state
   retain existing behavior.
3. A delayed save or restore after navigation cannot write a successor's
   layout or publish a stale completion. A current layout change still saves
   to the owning environment, including on an unload flush.

## ASCII UI preview

UI-01 and UI-02, excerpt from the [full previews](plan.md#ascii-ui-preview).

```text
Desktop, return to A   Before: [Agent] [Files] [Changes]
                        After: [Agent] | [Files] [Changes]
Phone, open archive B: [Task B / Archived] -> B's saved conversation
```

The desktop split matches the user's arrangement before navigation. The
phone preview uses the existing picker and single transcript scroll region.
Coverage maps to `AC-UI-TASK-LAYOUT-PROFILES-001.12` on desktop and
`AC-UI-SIDEBAR-ARCHIVED-FILTER-001.10` for phone compatibility.

## Regression sequence

1. In `dockview-desktop-layout.env-switch.test.tsx`, reproduce
   **keeps the previous task's tabs when the incoming session hydration is late**
   and **keeps the previous task's separate group through a task selection
   with a pending session**. Mount the real Dockview test host with Agent in
   a group by itself and Files and Changes in the right group. Wire
   `useEnvSwitchCleanup` and `useAutoSessionTab` to the same app store as
   the production workbench. Use separate updates for task, owned session,
   and environment. Require RED on the saved session IDs and restored split
   as observed in the probes.
2. Extend the same suite with **discards a pending save when the layout
   application changes**. Schedule A's save using `setupLayoutPersistence`,
   then change the mounted owner before draining timers. Check the stale
   callback cannot write B. Include an A-to-B-to-A return so API and env ID
   equality alone cannot qualify an old callback. Check that a new A save can
   still complete or flush on unload.
3. Extend the existing desktop archived navigation spec. Use a completed
   task A with an environment, verified from its session record. If the
   current archive fixture lacks an environment on A, use the existing
   mock-agent task creation helper pattern for A. Capture the initial split
   tree and proportions. After opening the archives, clear the Archived
   sidebar filter and select A. Verify A's stored layout and restored groups
   before and after reload. Wait for the owned storage record and rendered
   geometry with assertions. Keep the deterministic loading-order checks in
   the hook test.

## Verification

From the repository root, install dependencies with
`(cd apps && pnpm install --frozen-lockfile)` if using a fresh checkout. Run
these checks after the targeted RED and implementation:

```bash
(cd apps/web && pnpm exec vitest run components/task/dockview-desktop-layout.env-switch.test.tsx components/task/dockview-desktop-layout.handoff.test.tsx components/task/dockview-session-tabs.hook.test.tsx hooks/use-plan-panel-auto-open.test.ts components/task/task-select-helpers-archived.test.ts lib/state/dockview-env-switch-action.test.ts lib/state/dockview-preset-persistence.test.ts)
(cd apps/web && pnpm run typecheck)
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium -- tests/task/archived-task-navigation.spec.ts tests/layout/saved-layout-session-isolation.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome -- tests/task/mobile-archived-task-navigation.spec.ts)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- `apps/web/components/task/dockview-desktop-layout.tsx` and
  `apps/web/components/task/dockview-session-tabs.ts` for handoff and
  reconciliation ordering.
- `apps/web/components/task/dockview-session-ownership.ts` for the live grid
  ownership check used by Agent-tab reconciliation.
- `apps/web/components/task/dockview-layout-setup.ts` and
  `apps/web/lib/state/dockview-store.ts` for mounted owner and save guards.
- `apps/web/components/task/dockview-desktop-layout.env-switch.test.tsx`,
  `apps/web/components/task/dockview-desktop-layout.handoff.test.tsx`, and
  `apps/web/e2e/tests/task/archived-task-navigation.spec.ts` with its helpers
  for regression coverage.

## Dependencies

None.

## Risks

- A release plus a later environment adoption must not save the temporary
  default under the outgoing environment a second time.
- A new active task and a retained route can disagree for a render. Validate
  the live task and session before removing tabs or clearing restore state.
- Preserve the deferred layout intent for an incoming task that requested a
  preset in its route. Confirm the existing first-adoption and same-env
  behavior with the switch suite.

## Parallelism

`sequential`

## Inputs

- [Layout preservation criterion](../../specs/ui/requirements/task-layout-profiles.md#requirements)
  and [ownership design](../../specs/ui/system-design/task-layout-profiles.md#task-layout-ownership-during-navigation).
- [Reproduction evidence](plan.md#root-cause-and-evidence) and the existing
  [shared environment repair](../dockview-shared-environment-layout/plan.md).
- [Browser storage wait helper](../../../apps/web/e2e/helpers/dockview-persistence.ts)
  and [real Dockview test host](../../../apps/web/lib/state/layout-manager/dockview-test-host.test-helpers.ts).

## Results

Implementation and verification passed on 2026-12-09, including the
code-review follow-up findings.

- The regression harness mounts the real Dockview test host with Agent alone in
  the center group and Files and Changes in the right group. Both controlled
  loading orders save the departing environment before reconciliation, keep
  the separate groups, and never write the incoming session into the
  departed task's record.
- A separately controlled rendered route, explicit sidebar switch, and delayed
  route update keep the adopted or shared environment grid live. The backup
  switch defers while the retained route still renders the previous task, and
  reconciliation rejects a session owned by another task before it can touch
  the successor grid.
- Unmounting during a pending default build retires the restore and transient
  maximize state. Mounting a saved non-maximized layout leaves the new
  workbench settled and usable, and the stale frame cannot clear its state.
- Task-scoped Plan auto-open runs after the outgoing save. An incoming task's
  unseen agent Plan cannot add a Plan tab to the departing task's saved
  layout, and the hook re-evaluates when the mounted grid adopts the active
  task's environment.
- Review follow-up removed the obsolete previous-environment parameter from
  the default-layout release action and restored the hydration test's
  empty-string environment mapping setup.
- The delayed-save regression schedules an A save, changes the layout
  application through an A→B→A return, and proves the stale callback writes
  nothing. A new A save and the unload flush still write to A.
- Chromium E2E passed the environment-backed archived round trip: visit an
  archived conversation, return to the original task, and reload with the same
  separate groups and root proportions. The existing shared-environment and
  archived-navigation checks also passed.
- Verification passed: focused Vitest 127 tests, all Dockview Vitest 808
  tests, `pnpm run typecheck`, focused `oxlint --deny-warnings`, Chromium 5
  tests with rendered split bounds, `mobile-chrome` 1 test, spec catalog
  validation, spec lint, and `git diff --check`.
- Agent pause, resume, and backend restart are outside this client layout
  change.
