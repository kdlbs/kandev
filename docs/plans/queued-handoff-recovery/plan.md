---
created: 2026-12-26
status: implemented
requirements:
  - REQ-TASKS-RESUME-PROMPT-QUEUE-005
system_design:
  - ../../specs/tasks/system-design/resume-prompt-queue.md
legacy_specs: []
---

# Implementation Plan: Queued handoff recovery

## Overview

Prevent a completed queued prompt from blocking a session after restart.
Repair delivery first, then verify the remaining manual recovery experience.

## Scope

Cover ordinary queued handoffs, startup settlement and the existing task
warning and chat card. Exclude automatic replay, legacy record rewrites,
new provider protocols and changes to queue scheduling.

## Technical approach

The incident showed a pending queue claim alongside a completed initial
submission with different identifiers and overlapping text. This suggests
an identity loss but cannot prove those records belong to the same attempt.
Reproduce with a synthetic peer handoff through `prepareAutoStartStepPrompt`
in `event_handlers_workflow.go`. Carry the claim through prepared launch
and reuse `acknowledgeTerminalQueueDispatches` in the existing startup order.
No schema change. Use `session-recovery-flow.ts` to project the active
reason for both surfaces across all locales.

| Transport | Identity and behavior | Evidence |
| --- | --- | --- |
| Durable agent delivery | Preserve queue attempt across composed prompts | Restart with completed claim |
| Legacy delivery | Keep explicit acceptance, block ambiguous attempts | Unconfirmed control |
| Direct launch | Keep generated initial identity | No-queue control |

## ASCII UI preview

UI-01. Open task with uncertain delivery, AC-TASKS-RESUME-PROMPT-QUEUE-005.3. Use the same explanation in each recovery surface. When chat owns recovery,
show the card alone to avoid duplicate controls.

```text
Task warning
Queued message delivery is uncertain
Kandev paused retries to avoid sending the message twice.
Check the conversation before resuming, as the message may return to the queue.
[Retry]

Chat recovery card
Queued message delivery is uncertain
Kandev paused retries to avoid sending the message twice.
Check the conversation before resuming, as the message may return to the queue.
[Resume session]  [Start fresh session]
```

Keep the existing banner and scrolling chat positions and authorized actions.
On phones wrap text and stack actions in the same order within the viewport.
Keep focus visible, announce the reason, and use existing busy states.
Wording and spacing are illustrative. Both warnings clear on resolution.
Check UI-01 with the desktop and phone recovery journeys.

## Tests

In `queue_dispatch_recovery_test.go`, TestQueuedHandoffRestart covers
AC-TASKS-RESUME-PROMPT-QUEUE-005.1 and TestUnknownQueueDispatchOutcomeParksWithRecoveryBlock
covers AC-TASKS-RESUME-PROMPT-QUEUE-005.2. Extend `session-recovery-flow.test.ts` with
"shows only the active uncertain queue reason" for AC-TASKS-RESUME-PROMPT-QUEUE-005.3.
Keep focused evidence local. Check CI eligibility for broader backend static
checks and browser suites before publication.

## E2E tests

AC-TASKS-RESUME-PROMPT-QUEUE-005.3 uses Chromium in `session-recovery.spec.ts` and mobile-chrome
in `mobile-session-recovery.spec.ts` for opening, resuming and reloading.
Use an isolated session with the actual recovery block and retained claim.

## Work orders

- [x] [Task 01: Settle queued handoffs across restart](task-01-settle-handoffs.md)
- [x] [Task 02: Explain uncertain delivery](task-02-explain-recovery.md)

## Verification results

The focused Go suite passed for startup, live dispatch, fallback, terminal
settlement, two restarts and ambiguous claims. The frontend suite passed
76 tests including the standalone task banner. Both Playwright journeys
passed on an isolated local backend with a simulated agent. The chat card
owns feedback in those layouts, so it includes the complete warning.
Keyboard and touch recovery each restored a single pending entry with
Auto-run off. See work orders for commands and private capture references.
No changes were applied to the live instance.

## Risks

A false match can discard a real second request. A missed match can replay
work during recovery. Never match by text. Retain the queue block
while another dispatch in the session is unresolved.
