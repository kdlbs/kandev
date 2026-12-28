---
id: "01-clear-draft-action-and-desktop"
specification_version: 1
title: "Clear draft action and desktop control"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-CLEAR-REPOSITORIES-001
  - REQ-TASKS-CLEAR-REPOSITORIES-002
system_design:
  - ../../specs/tasks/system-design/task-create-clear-repositories.md
acceptance_criteria:
  - AC-TASKS-CLEAR-REPOSITORIES-001.1
  - AC-TASKS-CLEAR-REPOSITORIES-001.2
  - AC-TASKS-CLEAR-REPOSITORIES-001.3
  - AC-TASKS-CLEAR-REPOSITORIES-001.4
  - AC-TASKS-CLEAR-REPOSITORIES-001.5
  - AC-TASKS-CLEAR-REPOSITORIES-002.1
  - AC-TASKS-CLEAR-REPOSITORIES-002.3
  - AC-TASKS-CLEAR-REPOSITORIES-002.4
---

# Task 01: Clear draft action and desktop control

## Summary

Add the `clear` reducer action, expose `clearRepositorySelections` through the
form state, and render the labeled desktop clear-all control in the mixed
picker for New Task and editable New Subtask.

## In scope

- `clear` action in `repositorySelectionReducer` returning an empty, touched,
  dirty selection state.
- `clearRepositorySelections` on `useRepositorySelectionState`, wired through
  `DialogFormState`, `task-create-dialog-state.ts`,
  `task/new-subtask-form-state.ts`, and `MixedRepositoryChipsState`.
- `clearAll` in `useMixedRepositoryActions`: clear, `setNoRepository(true)`,
  `onAllWorkspaceSourcesRemoved`.
- New `task-create-dialog-clear-repositories-button.tsx` component and its
  placement before the source menu in `DesktopMixedRepositoryChips`, visible
  with two or more unlocked rows.
- Focus move to the Add control when the click hides the control.
- `task:clearAll` and `task:clearAllHint` in English and every supported
  locale, plus pseudo regeneration.

## Out of scope

- The phone management-sheet row and browser journeys (Task 02).
- Quick Chat, legacy picker branches, backend changes, undo, confirmation
  dialogs.

## Acceptance

- A mixed draft clears to an empty touched dirty state in one action, and a
  late hydrate or default cannot repopulate it.
- The desktop control appears only with two or more unlocked rows, removes
  every row, enters scratch, fires the all-sources-removed callback once, and
  moves focus to Add.
- The new copy resolves in every supported locale.

## TDD sequence

1. Add the reducer and component regressions and run them to confirm RED.
2. Add the `clear` action, the hook action, and the form-state wiring; run
   the reducer suite to GREEN.
3. Add the button component and surface wiring; run the component suite to
   GREEN.
4. Add the locale keys to every catalog and run the i18n checks.
5. Refactor only where a helper or extraction keeps files under the Oxlint
   limits.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/task-create-dialog-repositories-state.ts",
    "apps/web/components/task-create-dialog-types.ts",
    "apps/web/components/task-create-dialog-state.ts",
    "apps/web/components/task/new-subtask-form-state.ts",
    "apps/web/components/task-create-dialog-mixed-repository-types.ts",
    "apps/web/components/task-create-dialog-mixed-repository-actions.ts",
    "apps/web/components/task-create-dialog-mixed-repository-chips.tsx",
    "apps/web/components/task-create-dialog-mixed-repository-chips-surfaces.tsx",
    "apps/web/components/task-create-dialog-clear-repositories-button.tsx",
    "apps/web/components/task-create-dialog-repository-selection.test.ts",
    "apps/web/components/task-create-dialog-mixed-repository-chips.test.tsx",
    "apps/web/components/task-create-dialog-state.test.ts",
    "apps/web/components/quick-chat/use-quick-chat-sources.ts",
    "apps/web/src/locales/en/task.json",
    "apps/web/src/locales/fr/task.json",
    "apps/web/src/locales/ja/task.json",
    "apps/web/src/locales/ko/task.json",
    "apps/web/src/locales/pt-pt/task.json",
    "apps/web/src/locales/zh-cn/task.json",
    "apps/web/src/locales/zh-hk/task.json",
    "apps/web/src/locales/zh-tw/task.json",
    "apps/web/src/locales/pseudo/task.json",
    "docs/specs/tasks/README.md"
  ],
  "scenarios": [
    {
      "id": "clear-draft-action",
      "ac": [
        "AC-TASKS-CLEAR-REPOSITORIES-001.3"
      ],
      "setup": "useRepositorySelectionState seeded with local, remote, and folder rows, plus a pending late hydrate",
      "action": "Call clearRepositorySelections, then apply the late hydrate or default-style reset",
      "expected": "Selections become empty with touched and dirty set, and the late default cannot repopulate the draft",
      "check": "Focused reducer cases in task-create-dialog-repository-selection.test.ts",
      "surfaces": [],
      "owner": "01-clear-draft-action-and-desktop"
    },
    {
      "id": "desktop-clear-all-control",
      "ac": [
        "AC-TASKS-CLEAR-REPOSITORIES-001.1",
        "AC-TASKS-CLEAR-REPOSITORIES-001.2",
        "AC-TASKS-CLEAR-REPOSITORIES-001.4",
        "AC-TASKS-CLEAR-REPOSITORIES-001.5",
        "AC-TASKS-CLEAR-REPOSITORIES-002.1",
        "AC-TASKS-CLEAR-REPOSITORIES-002.3"
      ],
      "setup": "MixedRepositoryChips with zero, one, two, and locked variants of a mixed selection",
      "action": "Render the desktop row, click Clear all, then re-render after the clear",
      "expected": "The control shows only with two or more unlocked rows; clicking removes every row, enters scratch, fires the all-sources-removed callback once, hides the control, and moves focus to Add",
      "check": "Component cases in task-create-dialog-mixed-repository-chips.test.tsx",
      "surfaces": [
        "desktop"
      ],
      "owner": "01-clear-draft-action-and-desktop"
    },
    {
      "id": "locale-parity",
      "ac": [
        "AC-TASKS-CLEAR-REPOSITORIES-002.4"
      ],
      "setup": "New task namespace keys clearAll and clearAllHint added to every catalog",
      "action": "Run the i18n key, em-dash, and parity checks",
      "expected": "Every supported locale resolves the new keys and the checks pass",
      "check": "cd apps/web && pnpm run i18n:check && pnpm run i18n:parity",
      "surfaces": [],
      "owner": "01-clear-draft-action-and-desktop"
    }
  ]
}
```

## Verification

**clear-draft-action** (AC-TASKS-CLEAR-REPOSITORIES-001.3). Mixed seeded
draft with a pending late hydrate. Clear, then apply the late default. The
draft stays empty and touched.

**desktop-clear-all-control** (AC-TASKS-CLEAR-REPOSITORIES-001.1,
-001.2, -001.4, -001.5, AC-TASKS-CLEAR-REPOSITORIES-002.1, -002.3). Render
the visibility matrix, click Clear all, and assert the settled selection,
scratch entry, callback count, control removal, and focus move.

**locale-parity** (AC-TASKS-CLEAR-REPOSITORIES-002.4). Keys resolve in every
catalog without literal copy or em dashes.

Record the focused results and any RED failure before the fix. Add newly
created files, such as the button component, to Scenarios inputs before
recording proof.

```bash
cd apps/web && pnpm test -- components/task-create-dialog-repository-selection.test.ts components/task-create-dialog-mixed-repository-chips.test.tsx
cd apps/web && pnpm run i18n:check
cd apps/web && pnpm run typecheck
cd apps/web && pnpm run lint
```

## Files likely touched

- `apps/web/components/task-create-dialog-repositories-state.ts`
- `apps/web/components/task-create-dialog-repository-selection.test.ts`
- `apps/web/components/task-create-dialog-types.ts`
- `apps/web/components/task-create-dialog-state.ts`
- `apps/web/components/task/new-subtask-form-state.ts`
- `apps/web/components/task-create-dialog-mixed-repository-types.ts`
- `apps/web/components/task-create-dialog-mixed-repository-actions.ts`
- `apps/web/components/task-create-dialog-mixed-repository-chips.tsx`
- `apps/web/components/task-create-dialog-mixed-repository-chips-surfaces.tsx`
- `apps/web/components/task-create-dialog-clear-repositories-button.tsx` (new)
- `apps/web/components/task-create-dialog-mixed-repository-chips.test.tsx`
- `apps/web/src/locales/*/task.json`

## Dependencies

None.

## Parallelism

`sequential` — Task 02 renders the same state and surfaces.

## Inputs

[Requirement](../../specs/tasks/requirements/task-create-clear-repositories.md)
and
[design](../../specs/tasks/system-design/task-create-clear-repositories.md).
Reuse the final-row removal semantics in
`useRepositoryRemoveActions` and the `AddRepositoryButton` control pattern.

## Risks

- The chip-row files sit at the 600-line Oxlint ceiling; keep the control in
  its own file and extract instead of growing existing components.
- Assert the settled state after a late hydrate, not only the immediate clear
  result, so a repopulation regression cannot pass.

## Results

The focused reducer and component command passed after the RED-first sequence
below. The desktop surface review uses the managed desktop E2E capture of the
same control; the command logs are retained with their SHA-256 hashes.
Attempt 2 re-verifies every scenario at the review-fix revision that exits
Remote mode on Clear all; the fix regression logs and refreshed captures are
retained alongside.

```json
[
  {
    "id": "clear-draft-action",
    "attempt": 1,
    "revision": "fd3967e2fe629ac638562528843417f3083d28f1",
    "observed": "RED first: the three new reducer cases failed before the clear action existed (task-01-red.txt). After wiring the clear reducer action, clearRepositorySelections, and the touched/dirty state, the focused suite passes: a cleared draft stays empty when a late hydrate or default-style reset lands.",
    "digest": "84992255b0cd8b4bfccfafa5a7a79a7848b0411a105e74414232177cfb727edc",
    "verdict": "pass",
    "evidence": [
      "docs/plans/task-create-clear-repositories/evidence/task-01-red.txt",
      "docs/plans/task-create-clear-repositories/evidence/task-01-focused-tests.txt"
    ],
    "sha256": {
      "docs/plans/task-create-clear-repositories/evidence/task-01-red.txt": "c11bc1cc5307ad5a666239c9d8d2414f8f0dd4afb62c61393916268905c50c8c",
      "docs/plans/task-create-clear-repositories/evidence/task-01-focused-tests.txt": "c109a128fffc933299dd43fc74f38a1a1370c7e7d57b8bd0090c7dcf3444b651"
    }
  },
  {
    "id": "desktop-clear-all-control",
    "attempt": 1,
    "revision": "fd3967e2fe629ac638562528843417f3083d28f1",
    "observed": "RED first: the two desktop component cases failed with \"Unable to find an element by: [data-testid=clear-all-repositories]\" (task-01-red.txt). After adding the control, the focused suite passes: the control renders only with two or more unlocked rows, clears every source, enters scratch, fires the all-sources-removed callback once, hides, and moves focus to Add.",
    "digest": "84992255b0cd8b4bfccfafa5a7a79a7848b0411a105e74414232177cfb727edc",
    "verdict": "pass",
    "evidence": [
      "docs/plans/task-create-clear-repositories/evidence/task-01-red.txt",
      "docs/plans/task-create-clear-repositories/evidence/task-01-focused-tests.txt"
    ],
    "sha256": {
      "docs/plans/task-create-clear-repositories/evidence/task-01-red.txt": "c11bc1cc5307ad5a666239c9d8d2414f8f0dd4afb62c61393916268905c50c8c",
      "docs/plans/task-create-clear-repositories/evidence/task-01-focused-tests.txt": "c109a128fffc933299dd43fc74f38a1a1370c7e7d57b8bd0090c7dcf3444b651",
      "docs/plans/task-create-clear-repositories/evidence/desktop-clear-all-visible.png": "9ab635572491ca77618f6c297b45b56a80cc423ed9584f2d58bf62b9e472e8ab"
    },
    "review": {
      "desktop": {
        "capture": "docs/plans/task-create-clear-repositories/evidence/desktop-clear-all-visible.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "One labeled control next to Add; no confirmation, undo, or extra chrome.",
        "visual": "Muted text palette matching the adjacent chip-row actions at desktop width with the documented compact sizing."
      }
    }
  },
  {
    "id": "locale-parity",
    "attempt": 1,
    "revision": "fd3967e2fe629ac638562528843417f3083d28f1",
    "observed": "i18n:check and i18n:parity pass with task:clearAll and task:clearAllHint resolved in all nine catalogs; the parity report lists only pre-existing baseline extras.",
    "digest": "84992255b0cd8b4bfccfafa5a7a79a7848b0411a105e74414232177cfb727edc",
    "verdict": "pass",
    "evidence": [
      "docs/plans/task-create-clear-repositories/evidence/task-01-i18n.txt"
    ],
    "sha256": {
      "docs/plans/task-create-clear-repositories/evidence/task-01-i18n.txt": "0076ca0a49475386da6a3ed4a4915aa73806ad5ff7cb95d87d652ea1866feafb"
    }
  },
  {
    "id": "clear-draft-action",
    "attempt": 2,
    "revision": "11811a904353cf50bfa7621056c44ffe8abcb3ca",
    "resolution": "Review fix: clearAll must also exit Remote mode, because the seed effect refills a cleared draft while useRemote stays on. Re-verified the reducer and hook path against the fix.",
    "observed": "RED first: the new hook regression failed with the seed effect re-inserting the remote-0 paste row after Clear all (task-01-review-fix-red.txt). After clearAll calls setUseRemote(false), the focused suite passes 46/46 and a cleared Remote-mode draft stays empty.",
    "digest": "6de92df646081571f1c315b0f4f1a01672e2f70f46a304b59a586c894ab2e558",
    "verdict": "pass",
    "evidence": [
      "docs/plans/task-create-clear-repositories/evidence/task-01-review-fix-red.txt",
      "docs/plans/task-create-clear-repositories/evidence/task-01-review-fix-focused.txt"
    ],
    "sha256": {
      "docs/plans/task-create-clear-repositories/evidence/task-01-review-fix-red.txt": "ace26bb21f7f13161624f01076f8f14089eab7bebe03d1d45b8313843443a626",
      "docs/plans/task-create-clear-repositories/evidence/task-01-review-fix-focused.txt": "004ea8f779c4a38ebd35e47ce1f5e1ac4e2d496b68ee7b3fc61a3b1479903dcf"
    }
  },
  {
    "id": "desktop-clear-all-control",
    "attempt": 2,
    "revision": "11811a904353cf50bfa7621056c44ffe8abcb3ca",
    "resolution": "Review fix: the desktop binding now asserts the mutually exclusive source-mode invariant (setUseRemote(false) on clear) and the capture is refreshed post-fix.",
    "observed": "RED first: the desktop case failed on the missing setUseRemote(false) assertion (task-01-review-fix-red.txt). Post-fix the focused suite passes 46/46; the fresh capture shows the labeled control beside Add with two unlocked rows.",
    "digest": "6de92df646081571f1c315b0f4f1a01672e2f70f46a304b59a586c894ab2e558",
    "verdict": "pass",
    "evidence": [
      "docs/plans/task-create-clear-repositories/evidence/task-01-review-fix-red.txt",
      "docs/plans/task-create-clear-repositories/evidence/task-01-review-fix-focused.txt",
      "docs/plans/task-create-clear-repositories/evidence/review-fix-desktop-visible.png"
    ],
    "sha256": {
      "docs/plans/task-create-clear-repositories/evidence/task-01-review-fix-red.txt": "ace26bb21f7f13161624f01076f8f14089eab7bebe03d1d45b8313843443a626",
      "docs/plans/task-create-clear-repositories/evidence/task-01-review-fix-focused.txt": "004ea8f779c4a38ebd35e47ce1f5e1ac4e2d496b68ee7b3fc61a3b1479903dcf",
      "docs/plans/task-create-clear-repositories/evidence/review-fix-desktop-visible.png": "67b299d335251426ce350a2679d9dc49370e7fb68b026b3ea6d1f93e02cfb80c"
    },
    "review": {
      "desktop": {
        "capture": "docs/plans/task-create-clear-repositories/evidence/review-fix-desktop-visible.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Unchanged from attempt 1: one labeled control next to Add; no confirmation, undo, or extra chrome.",
        "visual": "Unchanged from attempt 1: muted text palette matching the adjacent chip-row actions at desktop width."
      }
    }
  },
  {
    "id": "locale-parity",
    "attempt": 2,
    "revision": "11811a904353cf50bfa7621056c44ffe8abcb3ca",
    "resolution": "Re-ran the locale checks after the fix to confirm the new keys remain resolved in every catalog.",
    "observed": "i18n:check exits 0 and i18n:parity reports only the pre-existing baseline extras (task-01-review-fix-i18n.txt).",
    "digest": "6de92df646081571f1c315b0f4f1a01672e2f70f46a304b59a586c894ab2e558",
    "verdict": "pass",
    "evidence": [
      "docs/plans/task-create-clear-repositories/evidence/task-01-review-fix-i18n.txt"
    ],
    "sha256": {
      "docs/plans/task-create-clear-repositories/evidence/task-01-review-fix-i18n.txt": "0076ca0a49475386da6a3ed4a4915aa73806ad5ff7cb95d87d652ea1866feafb"
    }
  }
]
```