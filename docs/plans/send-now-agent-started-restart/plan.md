---
created: 2027-01-01
status: done
requirements:
  - REQ-UI-MESSAGE-QUEUE-SEND-NOW-001
system_design:
  - ../../specs/ui/system-design/message-queue-send-now.md
legacy_specs: []
---

# Implementation Plan: Send Now after an agent-started turn

## Overview

Send Now fails every time it must restart an agent whose self-started turn did
not confirm its cancellation. The message returns to the queue without any
feedback. Task 01 repairs the restart. Task 02 then shows a chat warning when a
pre-transport Send Now failure leaves its restored entries queued because FIFO
does not take them over. Task 01 comes first because it restores delivery on its
own.

## Evidence and root cause

A running install showed the defect twice for one queued message. Both attempts
logged `updates stream re-attach superseded by a newer startup`, and no newer
startup existed.

1. `releaseDeliveryStartupAttempt` keeps a successful startup attempt.
2. Cancellation and `restartAgentProcess` each advance the startup generation.
3. `deliveryStreamStartupSnapshot` still returns the generation of the old
   attempt, so `dialUpdatesStream` refuses the connection. Every retry repeats
   this.

The existing test `TestCopilotAsyncCancelReplacementResumesNativeSession` passes
because its fixture has no retained startup attempt.

## Scope

### In scope

- Delivery through Send Now after an agent-started turn.
- The same stale record in context reset and workspace rebind, through the shared
  boundary.
- A persisted, localized warning for a failed Send Now attempt.

### Out of scope

- Feedback for ordinary FIFO delivery failures.
- Automatic retry, a retry button in the warning, or raw error details.
- Messages that an already affected install still holds in its queue. They stay
  queued and can be sent after the update.

Publication is deferred to the assigned PR step.

## Technical approach

**Startup boundary.** Change only `deliveryStreamStartupSnapshot` in
`apps/backend/internal/agent/runtime/lifecycle/delivery_bootstrap.go`. When the
recorded attempt succeeded and its generation is not current, return the current
generation and no attempt. This is simpler than clearing the record in each of
the three functions that advance the generation, and it leaves the other readers
of the record unchanged.

**Failure notice.** In `queue_send_now.go`, record that the claim was restored
after a failed prompt. After the deferred drain, apply the conditions in the
[design](../../specs/ui/system-design/message-queue-send-now.md#failed-attempt-notice)
and call `CreateLifecycleSessionMessage`. Keep the helper in
`queue_send_now_claim.go`. In the web app, add a `send_now_failed` branch beside
`branch_recreated` in `status-message.tsx`. No schema, endpoint, or event changes.

## UI mocks

Source: [mocks.html](mocks.html). Before is based on the current component source
and a user report. Both views cover AC-UI-MESSAGE-QUEUE-SEND-NOW-001.15.

- `UI-01`: desktop chat, before and after a failed Send Now.
- `UI-02`: phone chat, before and after a failed Send Now.

Required structure: the warning is a chat row above the queue panel, in transcript
order. The warning icon comes first, then the title, then the explanation. Text
wraps without horizontal scrolling. The queue row keeps its controls. Colors and
sample content are illustrative.

## Tests

| Criterion | Evidence |
| --- | --- |
| 001.2, 001.7 | `TestCopilotAsyncCancelReplacementResumesNativeSession` with a retained startup attempt, and a context reset case, in the lifecycle package |
| 001.12 | Existing `TestSendNowRestoreDrainsRestoredEntryThroughFIFO`, extended to assert that no warning is added |
| 001.15 | New `queue_send_now_failure_notice_test.go`, and `status-message.test.tsx` |

## E2E tests

| Flow | Criteria | File and project |
| --- | --- | --- |
| Send Now interrupts an agent-started turn and the message runs once | 001.2, 001.7 | `tests/chat/queue-after-background-followup.spec.ts`, chromium |
| The warning is readable and remains after reload | 001.15 | `tests/chat/send-now-failed-notice.spec.ts`, chromium |
| The warning fits a phone without horizontal overflow | 001.15 | `tests/chat/mobile-send-now-failed-notice.spec.ts`, mobile-chrome |

## Work orders

- [x] [Task 01: Reconnect after a restart](task-01-reconnect-after-restart.md)
- [x] [Task 02: Show failed Send Now attempts](task-02-show-failed-attempt.md)

## Verification results

- Lifecycle regressions passed: a retained successful startup attempt no longer blocks the replacement prompt or a context reset, while an unfinished older attempt is still refused. Both regressions failed with `updates stream re-attach superseded by a newer startup` before the fix.
- Managed Playwright chromium passed the agent-started Send Now journey and the desktop failure-warning journey; mobile-chrome passed the phone warning journey with no horizontal overflow and a 44px Send Now touch target.
- Delivery added atomic startup-attempt locking, source-specific FIFO ownership with dispatch-guard coordination, `role="alert"` on the warning, and audited fixture selection for both notice specs. Orchestrator SendNow tests, the `status-message` and fixture-selection unit tests, changed-Go lint, and web typecheck, lint, and i18n checks passed. Detailed observations and private evidence hashes are in each work order's Results.

## Risks

- The startup rule was tried in a temporary change and then removed. A replacement
  after an agent-started turn and a context reset both failed with the reported
  error before the change and passed after it. The lifecycle tests matching
  `CopilotAsync|Startup|Reattach|Bootstrap|Delivery|Restart|Rebind` also passed.
  This used a mock agent server on Linux. A real provider was not tested.
- In the reported incident, the log shows no FIFO attempt after the restore, and
  the reason is not known. Task 01 removes the failure that led there. Task 02
  covers the remaining case because its warning depends on the queue, not on the
  reason.
- If FIFO takes over the entry and then also fails, this package adds no warning.
