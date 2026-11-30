---
status: done
created: 2026-11-30
requirements:
  - REQ-UI-CHANGES-LOADING-001
system_design:
  - ../../specs/ui/system-design/changes-loading-feedback.md
---

# Changes empty detail loading settlement

## Overview

When a task's current branch had no differences from its reference branch, the
Changes panel kept showing the toolbar loading spinner indefinitely. The Git
status snapshot carried `detail_state: pending` with an empty file set, and
the loading projection and replay coordinator treated pending detail state as
unconditionally unresolved. This package makes pending detail state require a
non-empty file set so the panel settles to its clean empty state.

## Technical approach

Tighten `hasPendingDetails` in `changes-panel-git-status.ts` and the replay
guard in `git-status-refresh-coordinator.ts`: pending detail state contributes
to loading only when the snapshot contains at least one file. Non-empty
pending-detail behavior is unchanged, matching criterion `.4`, and a complete
empty membership settles to the existing empty state, matching criterion `.6`.

## Delivery order

1. [Task 01: Settle the empty Git detail loading state](task-01-settle-empty-detail-loading.md)

## Verification strategy

- Add a regression for the empty-worktree pending-detail case asserting the
  loading projection settles.
- Run the focused changes-panel-git-status tests and the fast typecheck.

## Verification results

- `pnpm --dir apps/web test -- changes-panel-git-status` passed.
- `pnpm --dir apps/web exec tsrs --noEmit --fast` passed.
