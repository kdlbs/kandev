---
status: active
system: tasks
created: 2026-12-15
owners:
  - kandev
---

# Session shutdown recovery

## Overview

An agent can exit before Kandev finishes its own cleanup. A person stopping or deleting a session should only need one action when that delay is brief. Shutdown is confirmed when the targeted execution and its owned work have stopped or their absence is established. An unreachable runtime alone proves neither.

## Requirements

### REQ-TASKS-SESSION-SHUTDOWN-RECOVERY-001: Complete a safe shutdown after a temporary delay

**Intent:** Preserve the user's chosen outcome through transient shutdown failures.

**User story:** As a task owner, I want Kandev to finish a slow stop or deletion and let me retry if it cannot confirm the outcome.

#### Acceptance criteria

- **AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.1:** When the agent exits before cleanup finishes, Kandev shall automatically recheck within a finite window. If shutdown is confirmed within that window, the original action shall succeed once without a failure notification. Already confirmed shutdown shall incur no retry delay.
- **AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.2:** Stop shall retain the conversation and settle the targeted work. An eligible deletion shall remove only the requested session and its history after confirmed shutdown. Confirmed absence shall follow existing [stop settlement](session-stop-settlement.md) and [delete ownership](session-delete-resource-cleanup.md) rules, preserving sibling sessions and workspace files.
- **AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.3:** While deletion is pending, automatic recovery and competing launches shall not revive the target. Duplicate requests and late completion shall never repeat deletion or affect a successor execution. A failed or interrupted request shall leave an uncommitted deletion recoverable without silently replaying it after restart.
- **AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.4:** If shutdown remains uncertain or work is still live, Kandev shall retain the session and cleanup responsibility, report failure and permit a fresh authorized retry. Access and eligibility failures shall remain immediate and shall not initiate cleanup.
- **AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.5:** On desktop and phone, slow actions shall show accessible progress and prevent conflicting actions. A confirmed result shall survive refresh. A recoverable failure shall show one localized explanation with Retry for that session, without internal errors. Lost responses shall trigger state reconciliation before offering another attempt.
- **AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.6:** After confirming deletion from a desktop session tab or its menu with delete-on-close enabled, the user shall see a disabled, accessible spinner in the close button until the request settles, even after switching tabs. Tab widths shall remain stable and no deletion progress toast shall appear. Success removes the target. On confirmed failure, restore the eligible close action and show one localized error with Retry only when permitted.

## Exclusions

No automatic deletion of running or starting sessions, change to prompt cancellation, task or Quick Chat deletion, or force-forget action.

## System design

[Session shutdown recovery](../system-design/session-shutdown-recovery.md)
