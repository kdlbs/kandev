---
status: draft
system: platform
created: 2026-12-30
owners:
  - Kandev
---

# OpenCode storage failure recovery requirements

## Overview

OpenCode sessions on one host share a local database. A temporary lock ends the
active turn with `Internal error: Failed to execute statement`. Agent sessions
are expected to run unattended, so Kandev recovers without user action.

Platform owns automatic recovery and its feedback, as for
[interruption continuation](provider-interruption-continuation.md).

## Terminology

- **Storage failure:** The exact OpenCode prompt error defined in the system design.
- **Unsettled work:** A tool without a terminal result, an unanswered permission
  request, or active background or subagent work.

## Requirements

### REQ-PLATFORM-OPENCODE-STORE-RECOVERY-001: Unattended recovery from storage failures

**Intent:** A temporary storage failure does not stop an agent or alarm the user.

#### Acceptance criteria

- **AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.1:** When a current OpenCode prompt ends with a storage failure in a
  concrete-profile task session, the system shall recover automatically with at
  most five attempts after nominal delays of 5, 10, 20, 40, and 60 seconds.
- **AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.2:** When the failed attempt produced no output and no tool activity,
  recovery shall resend the original prompt. Otherwise the system shall send the
  internal prompt `continue` in the same conversation and runtime, and that
  prompt shall not appear in chat history.
- **AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.3:** Failed tool results shall not prevent continuation. This is an
  exception to `AC-PLATFORM-INTERRUPTION-CONTINUATION-001.2` for storage
  failures only. The number of settled tools in the turn shall not prevent it.
- **AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.4:** When there is unsettled work, evidence is missing or stale, or the
  runtime is no longer usable, the system shall not continue automatically.
- **AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.5:** Cancel, stop, a new user or queued prompt, and the other
  supersession events in `AC-PLATFORM-INTERRUPTION-CONTINUATION-002.2` shall end
  pending recovery.
- **AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.6:** While recovery is pending, desktop and phone shall show one amber
  row reading "Reconnecting…" with Cancel, without a countdown, attempt count, or
  error text. The row shall be removed when the agent recovers.
- **AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.7:** When automatic recovery stops without success, desktop and phone
  shall show one amber row reading "The agent paused unexpectedly." with Details,
  and Continue when the session can accept a prompt. Details shall reveal the raw
  diagnostic, Copy, and Dismiss. Continue shall send one visible `continue`.
  This state shall replace the recovering row; at most one storage-failure row
  shall be visible in a session, including after reload.
- **AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.8:** Other errors, other agents, Office, dynamic profiles,
  automation-owned retries, utility calls, and passthrough sessions shall keep
  their current behavior.

## Out of scope

- Fixing database locking inside OpenCode.
- Recovery across a backend restart.
- Restoring a replaced OpenCode runtime to continue automatically.
