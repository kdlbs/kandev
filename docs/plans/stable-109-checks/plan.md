---
created: 2026-12-15
status: in_progress
requirements:
  - REQ-PLATFORM-UPGRADE-REGRESSION-003
  - REQ-TASKS-CROSS-WORKSPACE-TRANSFER-004
system_design:
  - ../../specs/platform/system-design/release-upgrade-regression.md
  - ../../specs/tasks/system-design/cross-workspace-task-transfer.md
legacy_specs: []
---

# Stable 0.109 follow-up checks

## Overview

Two existing tests observe intermediate states. Address the upgrade rehearsal first because it affects both database engines. The mobile check is independent. Both repairs preserve existing requirements and production behavior.

## Scope and technical approach

- Wait for task reconciliation before each workflow move in the upgrade fixture. Keep response and session assertions and submit each move once.
- Wait for the desktop dialog's finite animations before measuring its submit button at the coarse-pointer breakpoint. Keep the 44 CSS pixel minimum.
- Exclude dependency launch handling, changes to workflow conflict detection, session recovery failures, and CSS changes.

## Tests and work orders

- [ ] [Upgrade seed and resumed task moves on PostgreSQL and SQLite](task-01-upgrade-moves.md)
- [x] [Mobile Chrome drawer to dialog transition](task-02-dialog-height.md)

## Verification results

All five mobile repetitions, nine upgrade helper tests and fifteen runner checks passed locally. The full upgrade rehearsal runs on main after merge.

## Risks

A blanket wait on every mock turn would impose a primary task state on sibling sessions. Retrying a failed move could conceal a real concurrent edit. Rounding a height up could hide an undersized button.
