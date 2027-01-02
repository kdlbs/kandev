---
created: 2026-12-21
status: draft
requirements:
  - REQ-TASKS-CLEAR-REPOSITORIES-001
  - REQ-TASKS-CLEAR-REPOSITORIES-002
system_design:
  - ../../specs/tasks/system-design/task-create-clear-repositories.md
legacy_specs: []
---

# Implementation Plan: Clear All Task Repositories

## Overview

Add one clear-all action to the task-creation repository picker so a user can
remove every selected local repository, remote repository, and folder in a
single click instead of pressing each chip's removal control. The action lands
in the existing ordered-draft reducer, reuses the final-row removal semantics
(scratch state plus the all-sources-removed executor adjustment), and renders
a labeled desktop control next to Add plus a phone row in the management
sheet. The [requirement](../../specs/tasks/requirements/task-create-clear-repositories.md)
and [design](../../specs/tasks/system-design/task-create-clear-repositories.md)
own the behavior contract.

## Scope

### In scope

- A `clear` reducer action and `clearRepositorySelections` hook action that
  mark the draft touched and dirty.
- The shared desktop clear-all control and the phone management-sheet row,
  visible with two or more rows and hidden when locked.
- New `task` locale copy in English and every supported locale.
- Focused Vitest regressions and the two existing mixed-repository E2E specs.

### Out of scope

- Quick Chat, the legacy remote/local picker branches, undo of a clear,
  confirmation dialogs, backend or transport changes, and changes to saved
  repository sets or last-used preferences.

## Technical approach

Extend the existing selection state first, then wire the two surfaces through
the existing mixed-picker composition. The chip-row files sit at the 600-line
Oxlint ceiling, so the control is a new standalone component composed by
`MixedRepositoryChips` rather than inline markup. Clearing mirrors the
final-row removal exactly: clear, `setNoRepository(true)`, then
`onAllWorkspaceSourcesRemoved`, which keeps the existing executor adjustment
authoritative. Because the control hides after the clear, both surfaces move
focus to the Add control when the click removes it. Task 01 owns the state and
desktop path with unit and component proof; Task 02 owns the phone row and the
browser journeys.

## ASCII UI preview

Desktop New Task chip row, two repositories selected (criteria 001.1, 002.1, 002.3):

```text
  [kandov  main  x] [docs-site  develop  x] [Clear all] [Add v]
```

After clicking Clear all, the row resets to the empty state (criteria 001.2):

```text
  [+ Add Repository/Folder]
  An empty scratch workspace will be created.   (existing bottom hint)
```

Phone repository management sheet, two rows selected (criteria 002.2):

```text
  Selected (2)                          Done
  +-----------------------------------------------+
  | kandov  main                             x    |
  | docs-site  develop                       x    |
  | Clear all                                      |
  | + Add repository or folder                   > |
  +-----------------------------------------------+
```

Spacing, icons, and control chrome are illustrative. The desktop control keeps
the compact sizing of the adjacent Add control; the phone row keeps the
44px touch geometry of the Add row.

## Tests

- Reducer: `task-create-dialog-repository-selection.test.ts` gains the clear
  cases: empty touched dirty result, and no repopulation by a later hydrate or
  autopick-style reset.
- Component: `task-create-dialog-mixed-repository-chips.test.tsx` gains
  visibility (hidden at 0/1 rows and when locked), clear semantics (rows
  removed, scratch entered, all-sources-removed callback fired once), and the
  accessible name/tooltip plus focus move to Add.
- Locale parity: `pnpm run i18n:check` plus the existing parity script cover
  the new keys in every catalog.

## E2E tests

Task 02 owns the journeys. Extend
`tests/task/create-task-mixed-repositories.spec.ts` (chromium) with the
desktop clear-all flow: two registered repositories, assert the control,
clear, assert the empty state and the full Add label. Extend
`tests/task/mobile-create-task-mixed-repositories.spec.ts` (mobile-chrome)
with the phone sheet flow: manage view, assert the clear-all row geometry,
tap, assert the rows are gone and the trigger resets.

## Work orders

- [x] [Task 01: Clear draft action and desktop control](task-01-clear-draft-action-and-desktop.md)
- [x] [Task 02: Phone sheet action and browser journeys](task-02-phone-sheet-and-e2e.md)

Execution is sequential in the primary conversation. No subagent delegation is
planned or authorized.

## Verification results

- Task 01: focused reducer and component command 27/27 green after the RED
  first run (3 reducer and 2 desktop component failures); i18n:check and
  i18n:parity green in all nine catalogs.
- Task 02: phone sheet component cases 16/16 green after the RED first run
  (2 failures); managed desktop E2E 4/4 and mobile-chrome E2E 3/3 green,
  including the two new clear-all journeys. The pre-existing last-row removal
  test raced with the source menu open animation; it now awaits the
  animation to settle before its 28px control checks (assertion unchanged).
- Package checks: pnpm run typecheck, pnpm run lint, and the focused Vitest
  sweep across the six related suites (69 tests) all pass.
- Review fix (attempt 2): Clear all now exits Remote mode so the seed effect
  cannot refill a cleared draft. RED first (hook regression plus the desktop
  binding), then 46/46 focused, full desktop E2E 4/4 and mobile-chrome E2E
  3/3, typecheck, lint, and i18n:check green at the fix revision.
- Package fix (attempt 3): the work orders declare `.changelog/pr-6357.json`
  as an input so the implementation handoff sees every changed file. No
  product code changed after attempt 2; the focused suites re-ran 57/57
  green and the attempt-2 journey logs remain the valid proof.

## Risks

- The chip-row files are near the 600-line Oxlint ceiling; the control must
  stay a separate component and existing files must not grow past the limit.
- The cleared draft must stay cleared against late defaults: the reducer's
  touched flag is the fence, and the unit regression must assert the settled
  state after a late hydrate, not only the immediate result.
- Hiding the control after the clear can strand focus; both surfaces move
  focus to Add, and the component test asserts it.
- The E2E specs seed repositories through existing helpers; new cases must
  restore shared fixtures (last-used settings, registered repositories) in
  cleanup so neighboring specs keep their semantics.