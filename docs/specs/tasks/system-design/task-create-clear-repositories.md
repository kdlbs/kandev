---
status: draft
system: tasks
requirements:
  - REQ-TASKS-CLEAR-REPOSITORIES-001
  - REQ-TASKS-CLEAR-REPOSITORIES-002
updated: 2026-12-21
---

# Clear All Task Repositories System Design

## Purpose and boundaries

The clear-all action is one reducer transition plus one shared control rendered
by the existing mixed picker surfaces. It reuses the selection authority of
[mixed repository selection](mixed-repository-selection.md) and the existing
all-sources-removed executor adjustment. It introduces no transport, storage,
or backend change.

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| REQ-TASKS-CLEAR-REPOSITORIES-001 | Components and responsibilities, Control flow |
| REQ-TASKS-CLEAR-REPOSITORIES-002 | Shared control, Desktop row, Phone sheet, Failure and recovery |

## Components and responsibilities

- `repositorySelectionReducer` in
  `apps/web/components/task-create-dialog-repositories-state.ts` gains a
  `clear` action. It returns an empty selection list with `touched: true` and
  `dirty: true`, matching what per-row `remove` produces, so the
  untouched-draft hydration fence treats a cleared draft as a user edit.
- `useRepositorySelectionState` exposes `clearRepositorySelections`.
- `DialogFormState` (`task-create-dialog-types.ts`) and the form-state
  assembly in `task-create-dialog-state.ts` and
  `task/new-subtask-form-state.ts` carry the action, so New Task and editable
  New Subtask share it. `MixedRepositoryChipsState` extends its `Pick` with
  the action.
- `useMixedRepositoryActions` in `task-create-dialog-mixed-repository-actions.ts`
  gains `clearAll`, which performs the same sequence the final-row removal
  performs: clear the draft, `setNoRepository(true)`, then
  `onAllWorkspaceSourcesRemoved`.
- A new shared component
  `apps/web/components/task-create-dialog-clear-repositories-button.tsx`
  renders the desktop control, mirroring `AddRepositoryButton`
  (`task-create-dialog-add-repository-button.tsx`): tooltip, accessible name,
  `data-testid="clear-all-repositories"`, compact desktop sizing. It lives in
  its own file because the chip-row files are at the 600-line Oxlint ceiling.
- `DesktopMixedRepositoryChips` and `MobileRepositoryManagement` in
  `task-create-dialog-mixed-repository-chips-surfaces.tsx` render the control
  through props computed by `MixedRepositoryChips`: visible when
  `repositorySelections.length >= 2` and `!repositoryLocked`. The desktop
  control renders before the source menu; the phone row renders above the
  `+ Add repository or folder` row with `min-h-11` and
  `data-testid="mobile-repository-clear-all"`.

## Data and contracts

- Reducer action: `{ type: "clear" }` produces
  `{ selections: [], touched: true, dirty: true }`. No new exported types.
- Control props: visibility and lock state from the selection count; the
  click handler is `clearAll`. Test IDs `clear-all-repositories` (desktop)
  and `mobile-repository-clear-all` (phone) are stable selectors.
- Locale keys in the `task` namespace: `clearAll` (label) and
  `clearAllHint` (tooltip/hint: "Remove all selected repositories and
  folders"). English plus every supported locale; pseudo-locale regeneration
  follows.

## Control flow

One click performs, in order: `clearRepositorySelections()` (draft becomes
empty and touched), `setNoRepository(true)`, `onAllWorkspaceSourcesRemoved()`.
The last step is the existing executor adjustment for a fully removed source
list; it restores an automatic executor choice only under the conditions
`useFolderOnlyExecutorHandlers` already defines.

Because the control hides once fewer than two rows remain, the surfaces move
focus to the Add control (desktop source menu trigger, phone Add row) when the
click removes the control from the DOM. The sheet stays open after a phone
clear; the management view shows the empty list and the trigger label resets
to the empty-state label.

## Failure and recovery

The action is synchronous draft state with no async work, so it has no
network or validation failure mode. The only regression risk is repopulation:
late last-used hydration, repository autopick, and branch discovery must not
refill a cleared draft. `touched: true` fences hydration; the unit and E2E
regressions assert the cleared rows stay cleared. Clearing never writes
backend state, so recovery is simply re-adding rows.