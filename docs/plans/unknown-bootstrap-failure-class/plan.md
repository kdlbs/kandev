---
status: done
created: 2026-11-16
requirements:
  - REQ-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-006
  - REQ-AGENTS-UNKNOWN-BOOTSTRAP-CLASS-001
system_design:
  - ../../specs/agents/system-design/session-startup-failure-explanations.md
---

# Unknown bootstrap failure class

## Overview

Asynchronous start failures outside the allowlisted cause codes were persisted
as `cause=unknown` with the generic detail. The session record never said why
the agent did not start, and the real error survived only in backend logs.

## Technical approach

Classify every unknown bootstrap failure with one bounded classifier and record
the class in the existing unknown cause and its bounded `reason`. Classify
unwrapped failures for both start and resume. The agentctl client preserves
typed request transport evidence when readiness expires. An agentctl start
rejection records its status and a recognized fixed request reason. Other
wrapped errors keep the generic detail.

## UI Preview: UI-01 bootstrap class in technical details

The active and historical recovery cards use the existing technical details
disclosure and shared display/copy formatter.

```text
Technical details
  Phase: bootstrap
  Operation: Session start attempt
  Cause: unknown
  Reason: agentctl_unreachable
  [Copy details]
```

The phone view keeps the same fields. The disclosure and copy action use the
existing touch-sized controls.

## Waves

Wave 1:

- [x] [Task 01: Record a bounded class for unknown bootstrap failures](task-01-unknown-bootstrap-class.md)
