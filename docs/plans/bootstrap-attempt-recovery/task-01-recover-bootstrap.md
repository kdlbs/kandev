---
id: "01-recover-bootstrap"
title: "Recover the failed bootstrap on the same session"
status: complete
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-TASKS-TASK-LAUNCH-FAILURE-RECOVERY-005
acceptance_criteria:
  - AC-TASKS-TASK-LAUNCH-FAILURE-RECOVERY-005.2
  - AC-TASKS-TASK-LAUNCH-FAILURE-RECOVERY-005.3
  - AC-TASKS-TASK-LAUNCH-FAILURE-RECOVERY-005.4
  - AC-TASKS-TASK-LAUNCH-FAILURE-RECOVERY-005.5
system_design:
  - ../../specs/tasks/system-design/bootstrap-attempt-recovery.md
---

# Recover the failed bootstrap on the same session

## Scope

Admit a stamped explicit recovery of a failed startup with no executor
record. Check the bound session and attempt under the existing lifecycle
fence. Retain the queue on that session and dispatch it after readiness.

## Verification

Run the bootstrap recovery and resume tests under the race detector. Run the
desktop and phone bootstrap browser cases on an isolated local test instance.
The actual managed provider acceptance has a separate work order.

The Go race run passed 43 tests and subtests. The browser unit suites passed
72 tests. Isolated Chromium and mobile Chrome each passed the same-session
recovery case. The patch also applies to the newer main snapshot with the
queued-workflow claim fix.
