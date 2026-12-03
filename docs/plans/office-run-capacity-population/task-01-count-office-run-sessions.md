---
id: "01-count-office-run-sessions"
title: "fix(capacity): count taskless Office run sessions in session capacity"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-SESSION-CEILING-001
acceptance_criteria:
  - AC-AGENTS-SESSION-CEILING-001.14
system_design:
  - ../../specs/agents/system-design/session-concurrency-ceiling.md
---

# fix(capacity): count taskless Office run sessions in session capacity

## Outcome and scope

Live taskless Office run sessions occupy session-ceiling slots and grade
counts. Office launch admission, native review capacity and cross-source
queue ordering are out of scope.

## Implementation

- `orchestrator.AdmittedExecutionSource` and
  `Service.SetAdmittedExecutionSource` add an optional source that the
  controller reads in the same critical section as task sessions, for both the
  automatic and all-execution policies.
- `backendapp` wires `officeRunCapacitySource`, which lists `preparing` and
  `running` run sessions with an `office-run-session:` ID prefix and the Office
  agent's logical execution grade. A grade read failure is reported as unknown.

## Implementation acceptance

1. A new task launch is refused when live Office run sessions fill the total
   or grade limit.
2. A finished Office run session frees its slot on the next decision.
3. Existing task-session counting, reservations and replay are unchanged.

## Files and dependencies

- [Plan](plan.md)
- [System design](../../specs/agents/system-design/session-concurrency-ceiling.md)
