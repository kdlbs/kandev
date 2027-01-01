---
id: "01-preserve-applied-set-state"
specification_version: 1
title: "Preserve applied set rows and saved bases"
status: done
wave: 0
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-WORKSPACES-REPOSITORY-SETS-003
acceptance_criteria:
  - AC-WORKSPACES-REPOSITORY-SETS-003.2
  - AC-WORKSPACES-REPOSITORY-SETS-003.4
  - AC-WORKSPACES-REPOSITORY-SETS-003.10
system_design:
  - ../../specs/workspaces/system-design/repository-sets.md
---

# Task 01: Preserve Applied Set Rows and Saved Bases

## Summary

Repair two New Task dialog regressions in repository-set application. The
last-used contents snapshot effect could wipe rows that a set application had
just filled, and branch autoselection ignored a row's saved base. Restore both
behaviors required by `REQ-WORKSPACES-REPOSITORY-SETS-003` with focused state
and selection fixes.

## In scope

- Mark repository state as touched when a set application dispatches so the
  last-used snapshot effect cannot reset applied rows.
- Thread each row's saved base into branch autoselection ahead of the global
  last-used branch for worktree execution. Keep Local checkout selection
  separate from the saved integration base.
- Add regression tests for application against an empty or stale snapshot and
  for saved-base precedence and passthrough.

## Out of scope

- Set persistence, the set editor, and set APIs.
- The multi-repository Local executor picker guard.
- Quick Chat and New Subtask surfaces beyond the shared apply path.

## Acceptance

- Applying a set leaves the set's rows in the draft when an empty or stale
  last-used snapshot arrives afterwards.
- A row with a saved base autoselects that base; a row without one keeps the
  existing defaulting chain.
- Local rows preserve their saved base separately from their checkout branch,
  including when the current local branch is unknown.
- Applying a set over existing rows still skips duplicates and preserves
  existing rows.

## Verification

Run the focused dialog tests from the repository root:

```bash
cd apps && pnpm --filter @kandev/web test -- --run components/task-create-dialog-repository-sets-apply-effect.test.tsx components/task-create-dialog-helpers.test.ts components/task-create-dialog-repository-branch-data.test.tsx components/task-create-dialog-helpers-saved-base.test.ts components/task-create-dialog-repository-sets-apply.test.tsx components/task-create-dialog-repository-sets.test.ts
```

Run the full regression, lint, and typecheck from `apps/`:

```bash
pnpm --filter @kandev/web test -- --run
pnpm --filter @kandev/web lint
pnpm --filter @kandev/web typecheck
```

## Files likely touched

- `apps/web/components/task-create-dialog-repositories-state.ts`
- `apps/web/components/task-create-dialog-repository-sets-setup.ts`
- `apps/web/components/task-create-dialog-types.ts`
- `apps/web/components/task-create-dialog-repo-branch-autoselect.ts`
- `apps/web/components/task-create-dialog-repository-branch-data.ts`
- `apps/web/components/task-create-dialog-helpers.ts`
- `apps/web/components/task-create-dialog-repository-sets-apply-effect.test.tsx`
- `apps/web/components/task-create-dialog-repository-branch-data.test.tsx`
- `apps/web/components/task-create-dialog-helpers.test.ts`
- `apps/web/components/task-create-dialog-helpers-saved-base.test.ts`

## Dependencies

- None. This repair restores behavior shipped by the
  [repository-set-base-branches](../repository-set-base-branches/plan.md)
  initiative.

## Risks

- The touched marker must stay scoped to the set application path so ordinary
  snapshot restoration still works.
- Saved-base precedence must not change rows without a saved base.

## Parallelism

`sequential`

## Inputs

- `REQ-WORKSPACES-REPOSITORY-SETS-003` and the system-design sections for
  task-form application and branch autoselection.
- Existing apply, saved-base, and branch-data tests.

## Results

- Applied-row regression: the last-used contents snapshot effect overwrote
  rows after a set application, resetting the draft to the empty scratch
  workspace. The reducer `reset` action now accepts a `markTouched` flag, and
  the new `applyRepositorySelections` setter dispatches it, so the snapshot
  effect skips a draft a set just filled.
- Saved-base regression: `autoSelectBranch` preferred the global last-used
  branch over a row's saved base, so chips showed a last-used branch instead
  of the set's saved base. `autoSelectBranch` and `runAutoselect` now accept
  an optional `savedBaseBranch`, checked after the preferred default and
  before the global last-used branch. `useRepositoryBranchData` passes each
  row's `baseBranch` through.
- Regression tests were written first and failed before the fix.
- Verification: the focused command passes 6 files and 80 tests. The full web
  regression passes 786 files and 7707 tests. `oxlint` deny-warnings and the
  web typecheck pass. Live verification on an isolated instance reproduced
  both bugs before the fix and confirmed both behaviors after it.
- Follow-up correction: Local execution no longer passes `row.baseBranch` into
  checkout autoselection. The saved base remains in the task payload's
  `base_branch`, while each selected `row.branch` remains the Local checkout.
- Follow-up regression: the two added tests first failed because both Local
  rows passed their saved base to autoselection. After the fix, the focused
  command `cd apps && pnpm --filter @kandev/web test -- --run
  components/task-create-dialog-repository-branch-data.test.tsx
  components/task-create-dialog-helpers-saved-base.test.ts
  components/task-create-dialog-repository-sets-apply-effect.test.tsx
  components/task-create-dialog-helpers.test.ts` passed 4 files and 56 tests.
