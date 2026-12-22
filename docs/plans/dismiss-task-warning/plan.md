---
created: 2026-12-20
status: implemented
requirements:
  - REQ-TASKS-INTERRUPTED-TASK-INDICATOR-001
system_design:
  - ../../specs/tasks/system-design/interrupted-task-indicator.md
legacy_specs: []
---

# Dismiss a task warning

## Overview

The amber task triangle signals a restart interruption. Let users acknowledge
it from the same menu as a failed turn. The task system owns the warning
across sessions and devices. The completed [continuation plan](../interrupted-task-warning-continuation/plan.md)
covers automatic resolution and remains historical.

## Scope

Include single-task dismissal, persistent readback, localized feedback and
the shared phone action sheet. Exclude bulk actions, palette commands,
inline notice removal, and changes to prompt recovery or turn errors.

## Technical approach

In one work order, prove conditional removal in task_interruption.go first.
Follow the turn-error handler and service for POST /api/v1/tasks/:id/interruption/dismiss.
Use the [design](../../specs/tasks/system-design/interrupted-task-indicator.md#explicit-dismissal)
for the stamp, access checks and event contract. Carry interruption_stamp
from dto.go and service_events.go through map-task.ts and task-merge.ts
to TaskSwitcherItem. Add Dismiss warning before TaskTurnErrorDismissItem
in the single selection group. Reuse the hook and API conventions of
useTaskTurnError, including localized feedback. No new storage or dependency.

## ASCII UI preview

UI-01 and UI-02 cover AC-TASKS-INTERRUPTED-TASK-INDICATOR-001.11, AC-TASKS-INTERRUPTED-TASK-INDICATOR-001.12, AC-TASKS-INTERRUPTED-TASK-INDICATOR-001.13 in the desktop and phone browser checks.

```text
UI-01 Desktop sidebar                 UI-02 Phone switcher
[!] Task  (right-click)               [!] Task  [...]
  +--------------------+              +--------------------+
  | Dismiss warning    |              | Task               |
  | Dismiss turn error |              | Dismiss warning    |
  +--------------------+              | Dismiss turn error |
                                      +--------------------+
Success  [ordinary status] Task       Failure  [!] Task + error toast
```

Keep these localized rows together in the existing menu or scrolling sheet.
Each row appears independently. The sketch shows both for illustration.
Selection closes the menu. A failed action remains available on reopen.
The pending action is disabled. Spacing and icon artwork are illustrative.

## Tests

- 001.12 and 001.13 use TestDismissTaskInterruption in task_interruption_regression_test.go
  and task_interruption_test.go in handlers for atomicity, access and events.
- 001.11 through 001.13 use tasks-activity.test.ts (interrupted marker)
  and task-switcher-action-items.test.tsx (Dismiss warning) for identity,
  conditional actions, pending state and retry.

## E2E tests

All three criteria use task-interrupted-icon.spec.ts on chromium and
mobile-task-interrupted-icon.spec.ts on mobile-chrome. Verify the actual
menu action, retry, live status and persistent board readback.

## Work orders

- [x] [Task 01: Dismiss warning](task-01-dismiss-warning.md)

## Verification results
The original feature verification passed with desktop and phone E2E evidence and independent review. Hosted run `50728064409` exposed two E2E assertion failures on `08b862ad128650c7f4649f1328e245964ec40dc4`; assertion-only corrections now pass the managed focused E2E tests. The refreshed work-order suite passed: focused Go regressions, 70 focused web tests, typecheck, i18n validation, lint, desktop and phone feature E2E, two recovery repetitions, and the container user namespace case. PostgreSQL tests were skipped locally because `KANDEV_TEST_POSTGRES_DSN` is not set. Fixes are committed locally as `a749bafbf8db47d7dad8cb95c1235a526ce0a3c9`; implementation handoff identity is `9850529e18474972d04d63313b3ac5d5cd2eb1a4efe51aa3c002409a5ceaa52d`. Renewed review is pending before push, and the PR remains open and ready at the approved head.

## Risks

A boolean alone could acknowledge an unseen interruption. Compare the
observed set under lock, including replacements with the same timestamp.
