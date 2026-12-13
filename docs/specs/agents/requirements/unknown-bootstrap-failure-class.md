---
status: active
system: agents
created: 2026-11-16
updated: 2026-11-29
owners:
  - kandev
---
# Unknown Bootstrap Failure Class Requirements

## Overview

An asynchronous start failure outside the allowlisted cause codes was persisted
as `cause=unknown` with the generic detail, so a failed session never said why
the agent did not start and the real error survived only in backend logs. These
requirements narrow the safe fallback of
[session recovery failures](session-recovery-failures.md)
(AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-006.25 and 006.26) without widening the
cause-code contract.

## Requirements

### REQ-AGENTS-UNKNOWN-BOOTSTRAP-CLASS-001: Unknown bootstrap failures name their boundary

**Intent:** A failed start that has no allowlisted cause code still records which
boundary failed, using bounded values only.

As an operator, I want a failed session to say where the start failed, so that I
can act without searching backend logs.

#### Acceptance criteria

- **AC-AGENTS-UNKNOWN-BOOTSTRAP-CLASS-001.1:** A bootstrap failure outside the
  allowlisted cause codes shall record a bounded class instead of `unknown`:
  agentctl start rejection, unreachable agentctl, unavailable passthrough CLI,
  uncertain remote initial prompt, or unclassified. One classifier shall derive
  the class on every unknown start or resume path, including errors returned
  before the start wrapper and resume failures without a typed bootstrap failure.
- **AC-AGENTS-UNKNOWN-BOOTSTRAP-CLASS-001.2:** Only an agentctl start rejection
  may add detail: its HTTP status and a recognized fixed server request reason.
  Unclassified agentctl text shall stay in backend logs. Other wrapped errors
  shall keep the generic detail. The cause code, message, recovery actions, and
  log text shall be unchanged.
- **AC-AGENTS-UNKNOWN-BOOTSTRAP-CLASS-001.3:** The bounded class shall remain in
  the `reason` field of the existing unknown start or resume cause. Active and
  historical recovery technical details shall show this value and include it
  in copied details.
- **AC-AGENTS-UNKNOWN-BOOTSTRAP-CLASS-001.4:** When readiness expires and the
  latest agentctl health probe fails before an HTTP response, the class shall
  be `agentctl_unreachable`. An unhealthy HTTP response or caller
  cancellation/deadline shall not receive this class.

## Exclusions

- New allowlisted cause codes, new recovery controls, or new primary summary copy.
- Classes for further unknown boundaries; they can be added later.

## System design

[Session startup failure explanations](../system-design/session-startup-failure-explanations.md#unknown-bootstrap-classes).
