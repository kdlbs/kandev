---
id: "01-settle-empty-detail-loading"
title: "Settle the empty Git detail loading state"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-UI-CHANGES-LOADING-001
acceptance_criteria:
  - AC-UI-CHANGES-LOADING-001.4
  - AC-UI-CHANGES-LOADING-001.6
system_design:
  - ../../specs/ui/system-design/changes-loading-feedback.md
---

# Task 01: Settle the empty Git detail loading state

## Summary

When the current branch has no differences from its reference branch, the
Changes panel replayed pending file-detail state over an empty file set and
kept the toolbar spinner visible forever. Pending detail state now requires a
non-empty file set, so the panel settles to its clean empty state as soon as
complete empty membership arrives.

## In scope

- `changes-panel-git-status.ts`: `hasPendingDetails` requires at least one
  file before pending detail state contributes to the loading projection.
- `git-status-refresh-coordinator.ts`: the replay guard requires the same
  non-empty file set before pending detail state keeps replaying.
- Regression tests for the empty-worktree pending-detail case.

## Out of scope

- Toolbar spinner presentation, priorities, and localization, which follow the
  linked requirement unchanged.
- Backend Git publication and wire formats.

## Acceptance

- With a complete empty file-membership snapshot, pending detail state no
  longer holds the toolbar loading indicator, and the panel shows its empty
  state.
- With a non-empty file set and pending details, the loading indicator
  behaves exactly as before.
- The web changes-panel-git-status tests pass.

## Verification

Run the focused unit tests from the repository root:

```bash
pnpm --dir apps/web test -- changes-panel-git-status
pnpm --dir apps/web exec tsrs --noEmit --fast
```

## Files Likely Touched

- `apps/web/components/task/changes-panel-git-status.ts`
- `apps/web/components/task/changes-panel-git-status.test.ts`
- `apps/web/hooks/domains/session/git-status-refresh-coordinator.ts`
- `docs/plans/changes-empty-detail-loading/plan.md`
- `docs/plans/changes-empty-detail-loading/task-01-settle-empty-detail-loading.md`

## Dependencies

None.

## Results

Implemented the empty-set settlement fix.

- `hasPendingDetails` in both the panel projection and the refresh
  coordinator now requires a non-empty file set, so pending detail state over
  an empty membership snapshot no longer produces a perpetual loading
  projection.
- Updated the existing details-pending fixture to include a file and added a
  regression for the empty-worktree pending-detail case.
- Focused tests and the fast typecheck pass.
