---
created: 2026-12-08
status: done
requirements:
  - REQ-UI-TASK-LAYOUT-PROFILES-001
system_design:
  - ../../specs/ui/system-design/task-layout-profiles.md
legacy_specs: []
---

# Implementation Plan: Preserve Dockview layouts when switching tasks

## Overview

Keep the desktop layout of the task the user leaves intact while the next task
loads. The [layout-profile requirement](../../specs/ui/requirements/task-layout-profiles.md)
owns this behavior because the saved desktop arrangement is a UI preference.
The [archived navigation design](../../specs/ui/system-design/sidebar-archived-filter.md)
continues to own how Kandev reads archived conversations.

## Root cause and evidence

The reported layout contained one group, `group-right-top`, with Agent,
Files, and Changes. Dockview continued to save and restore that arrangement.
The supplied trace starts after the collapse. It also shows an outgoing save
that includes the next task's session IDs.

Two temporary React hook probes used a real Dockview API, two task layouts,
and controlled store updates. They failed on these assertions:

- **Task selected before session.** A has Agent in the center and Files and
  Changes on the right. Select B after its session list loads and before an
  active session is selected. Then publish B's session and environment. The
  backup switch does not save or
  release A in the intermediate state. Session reconciliation closes A's
  Agent, and Dockview drops its empty group. Returning to A restores only the
  right group and adds Agent there. This reproduces the reported split loss.
- **Session selected before environment.** Select B's owned session, then
  publish its environment ID. The tab hook replaces A's Agent before
  `saveOutgoingEnv` runs. The saved A record contains B's session instead of
  A's session.

Both probes failed at the expected assertion. The 29 existing tests in the
three focused suites passed in the same run. The temporary probes were
removed. This evidence establishes the failure mechanism. The browser entry
point that produced the first intermediate state in the report remains unknown.

## Scope

### In scope

- Desktop layout switching through the sidebar and through task selection
  updates that bypass its explicit layout switch.
- The save of the departing layout, ownership during session and environment
  loading, and delayed saves.
- Preservation of an existing split layout on return and reload.

### Out of scope

- Automatic repair of previously saved layouts. The existing **Reset Layout**
  action applies the effective default when the user requests it.
- New presets, pane width rules, storage keys, or schema changes.
- Agent launch, archive lifecycle, and phone or tablet navigation changes.

## Technical approach

1. Use the existing environment switch and default release actions. In
   [the desktop layout](../../../apps/web/components/task/dockview-desktop-layout.tsx),
   resolve the next task and its owned session together. Process a change of
   task even when the next environment is absent. Save the mounted environment
   before incoming tab or contextual panel effects can change its grid.
2. Keep the existing in-place handoff when the destination is known to share
   that environment. Otherwise switch to the destination layout, or release
   once to an unowned default if the destination needs time to load or has no
   environment. A later environment ID adopts its own layout. Check fresh
   state in [Agent tab reconciliation](../../../apps/web/components/task/dockview-session-tabs.ts)
   so stale effects and restore callbacks cannot touch the wrong grid.
3. Use the mounted API and `currentLayoutEnvId` for saves. In
   [layout persistence](../../../apps/web/components/task/dockview-layout-setup.ts),
   capture the layout application when scheduling a save and validate it
   before the timer or unload handler serializes. Use the existing
   [Dockview ownership guard](../../../apps/web/lib/state/dockview-store.ts)
   to reject stale completions. Preserve the existing save behavior for a
   regular layout, a maximize overlay, and hidden right-pane metadata.

This reuses the established switch, restore, and layout storage paths.
Changing placement on restore alone would leave the original saved split
and its proportions lost. A layout with one group can represent a valid user
choice, so its shape alone is insufficient evidence for repair.

## ASCII UI preview

### UI-01: Desktop workbench after returning to task A

Entry point: Open an archived task from the task sidebar, then return to A.
The same structure must remain after reload at the same workbench size.

```text
Before the fix, after the failing handoff
+---------------------------------------------+
| Task A                                      |
+---------------------------------------------+
| [Agent] [Files] [Changes]                   |
| A's conversation                           |
+---------------------------------------------+

After the fix, for the reproduced split layout
+----------------------------------------------------+
| Task A                                             |
+-----------------------------+----------------------+
| [Agent]                     | [Files] [Changes]    |
| A's conversation            | Saved right pane     |
+-----------------------------+----------------------+
```

The task header and group tab strips stay fixed. Each panel keeps its existing
scroll region. The split and tab placement shown here are required when A's
prior layout had those groups. Spacing and tab selection are illustrative.
Existing focus and pane visibility rules still apply. The desktop round-trip
test covers `AC-UI-TASK-LAYOUT-PROFILES-001.12`.

### UI-02: Phone archived conversation

Entry point: Tap an archived task in the existing **Tasks** picker.

```text
+----------------------------+
| Task B          [Archived] |
+----------------------------+
| B's saved conversation     |
|                            |
+----------------------------+
| Existing task actions      |
+----------------------------+
```

The closest shipped surface is `SessionMobileLayout`. The picker closes on
selection and the transcript keeps its own scroll region. Phones and tablets
use their existing task detail surfaces. The existing phone archive scenario
verifies this path under `AC-UI-SIDEBAR-ARCHIVED-FILTER-001.10`.

## Tests

For `AC-UI-TASK-LAYOUT-PROFILES-001.12`, extend
`apps/web/components/task/dockview-desktop-layout.env-switch.test.tsx` with
both failing sequences and an owner-bound delayed save case. Assert the live
split and the environment record. Use the existing Dockview test host, the real
switch and reconciliation hooks, and controlled state updates. Run the existing
session and environment switch tests for shared environments and maximize.

## E2E tests

- Extend `tests/task/archived-task-navigation.spec.ts` in Chromium. Start with
  an environment-backed task whose split is visible, visit an archived
  conversation, then return and reload. Check separate groups, the same saved
  geometry, and the expected Agent tabs. Retain the archived launch request
  assertions and the existing archive-to-archive flow.
- Run the existing shared-environment checks in
  `tests/layout/saved-layout-session-isolation.spec.ts` in Chromium. Run
  `tests/task/mobile-archived-task-navigation.spec.ts` in `mobile-chrome` as
  compatibility evidence. The two controlled loading orders belong in the hook
  test and require no browser timing assumptions.

## Work orders

- [x] [Task 01: Preserve the departing task's layout](task-01-preserve-outgoing-layout.md)

## Verification results

Implementation and verification passed on 2026-12-09, including the
code-review follow-up findings.

- The focused handoff, session, task-selection, profile, and Plan suites passed
  127 tests, including both loading orders, the owner-bound delayed save,
  retained-route ownership, owner replacement, Plan auto-open ordering, and
  the existing session and environment switch coverage.
- All 56 Dockview Vitest suites passed 808 tests.
- `pnpm run typecheck` and focused `oxlint --deny-warnings` passed.
- Chromium E2E passed 5 tests in `archived-task-navigation.spec.ts` and
  `saved-layout-session-isolation.spec.ts`. This includes the new
  environment-backed split round trip through an archived conversation and
  reload, checked from both serialized root sizes and rendered group bounds.
- `mobile-chrome` passed the existing phone archived-navigation
  compatibility scenario.
- `python3 scripts/list-docs.py validate`,
  `python3 scripts/lint-spec-files.py --all`, and `git diff --check` passed.

## Risks

- A route can retain the previous task while the application store selects
  the next task. A stale completion must not unblock panel mutations for a
  later task, including when navigation returns to the same environment.
- An archived task can have a readable session without an environment. The
  desktop workbench must still show that session and remain usable.
- The handoff must preserve existing hidden-pane and maximize data, as well
  as intentional single-group layouts.
