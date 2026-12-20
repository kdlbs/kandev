---
created: 2026-12-18
status: complete
requirements:
  - REQ-WORKSPACES-REPOSITORY-SETS-003
system_design:
  - ../../specs/workspaces/system-design/repository-sets.md
legacy_specs: []
---

# Implementation Plan: Repository Set Apply Preservation

## Overview

Applying a repository set in the New Task dialog regressed in two ways. A
last-used contents snapshot could replace the rows that a set application had
just filled, and branch autoselection ignored a row's saved base in favor of
the global last-used branch. This plan records the repair that restores the
application behavior required by `REQ-WORKSPACES-REPOSITORY-SETS-003`.

## Scope

### In scope

- Keep applied set rows when an empty or stale last-used snapshot arrives.
- Prefer a row's saved base during branch autoselection.
- Regression tests for both application paths.

### Out of scope

- Set persistence, the set editor, and set APIs.
- The multi-repository Local executor picker guard.
- Quick Chat and New Subtask surfaces beyond the shared apply path.

## Technical approach

### Applied-row preservation

The last-used contents snapshot effect restores a previous workspace's rows
into the draft. Mark repository state as touched when a set application
dispatches so this effect skips a draft that a set just filled. The applied
rows, including their saved bases, remain in the draft.

### Saved-base autoselection

Thread each row's saved base into branch autoselection as an optional
`savedBaseBranch`. Check it after the preferred default and before the global
last-used branch for worktree execution. Local execution keeps the saved base
in `row.baseBranch` and selects its checkout from the current or normal task
branch defaults.

## Tests

| Acceptance criteria                                  | Evidence                                                                                                          |
| ---------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------- |
| `AC-WORKSPACES-REPOSITORY-SETS-003.2`, `.10`         | `task-create-dialog-repository-sets-apply-effect.test.tsx` keeps applied rows against empty and stale snapshots. |
| `AC-WORKSPACES-REPOSITORY-SETS-003.4`                | `task-create-dialog-helpers.test.ts` and `task-create-dialog-repository-branch-data.test.tsx` cover saved-base precedence and passthrough. |
| `AC-WORKSPACES-REPOSITORY-SETS-003.6`                | `task-create-dialog-repository-branch-data.test.tsx` keeps Local saved bases out of checkout autoselection; `task-create-dialog-helpers-saved-base.test.ts` checks two Local payload rows. |

## Work orders

- [x] [Task 01: Preserve applied set state](task-01-preserve-applied-set-state.md)

## Verification results

- Focused dialog tests pass with 6 files and 80 tests. The work-order command
  is recorded there.
- Full web regression passes with 786 files and 7707 tests. `oxlint` with
  deny-warnings and the web typecheck pass.
- Live verification on an isolated instance reproduced both bugs before the
  fix and confirmed both behaviors after it.

## Risks

- The touched marker must stay scoped to the set application path so ordinary
  snapshot restoration still works.
- Saved-base precedence changes worktree autoselection only when a saved base
  exists. Local rows keep the checkout branch separate from the saved base.
