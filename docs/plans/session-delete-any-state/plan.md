---
created: 2026-12-30
status: implemented
requirements:
  - REQ-TASKS-SESSION-SHUTDOWN-RECOVERY-001
system_design:
  - ../../specs/tasks/system-design/session-shutdown-recovery.md
legacy_specs: []
---

# Implementation Plan: Delete a session in any state

## Overview

One confirmed delete removes a session whether it is idle, running, starting, resuming or stopped. The backend comes first because the UI must not offer an action the server refuses.

## Root cause

A resume creates a new agent execution. The web client drops the new ID from the resume response and stores the agentctl event ID only as agent status. The session row keeps the old ID, so the backend rejects delete as changed until the session list reloads. Separately, the server and UI both refuse deletion for RUNNING and STARTING, and claimDeletion rejects an active launch.

Evidence: on 2026-12-30 a resume settled at 12:23:51 UTC. Deletes at 12:23:52 and 12:23:57 were refused as changed, with no session list read between them. The logs omit the submitted ID, so the stale value is inferred from code.

## Scope

### In scope

- Deletion from every state, with graceful stop of a working agent.
- Current execution identity after a resume, which also repairs Stop.
- Desktop and phone delete controls and confirmation copy.
- Tab close confirmation anchored to the tab instead of centered.

### Out of scope

- Task and Quick Chat deletion, Stop semantics, hide-panel tabs and workspace file cleanup.
- Durable pending deletes across a backend restart.
- Publication is deferred to the assigned PR step.

## Technical approach

Follow [Deletion in any state](../../specs/tasks/system-design/session-shutdown-recovery.md#deletion-in-any-state-7-8). Reuse the prepared stop, resume invalidation and existing removal path. The only new mechanism is a drain notification in sessionAdmissionRegistry. A client-side stop followed by delete would be smaller, but a resume could start between the two requests and a lost reply would leave the outcome half done.

## ASCII UI preview

UI-01: Desktop session tabs (AC .7, delete-on-close enabled)

```text
Before  [1 Sol  (running)  ] [2 Sonnet x]
After   [1 Sol  (running) x] [2 Sonnet x]
Pending [1 Sol  (running) o] [2 Sonnet x]
Done                         [1 Sonnet  ]
```

UI-02: Desktop confirmation under the close button, agent working or starting (AC .7, .9). It replaces the centered dialog and page overlay.

```text
[1 Sonnet x] [2 Sol  (running) x]
   +------------------------------+
   | Delete session?              |
   | This will permanently delete |
   | the conversation.            |
   | The agent is still working.  |
   | It will be stopped first.    |
   |          [Cancel]  [Delete]  |
   +------------------------------+
```

UI-03: Phone session menu and confirmation (AC .7)

```text
| Sol  running      [:] |     | Delete session?         |
|   Stop                |     | Sol                     |
|   Restart session     | --> | The agent is still      |
|   Delete              |     | working. It will be     |
|                       |     | stopped first.          |
|                       |     | [ Delete ]  [ Cancel ]  |
```

The x opens the confirmation and o is the existing spinner. Delete visibility, the stop sentence and the anchored desktop position are required. The sentence is absent for idle and stopped sessions. Existing primary and only-session notices stay. Spacing and surrounding copy are illustrative. Phone rows keep existing touch sizes and the session list scrolls.

## Tests

- AC .7: session_delete_any_state_test.go covers running, starting, resuming, stopping and unconfirmed shutdown.
- AC .8: the same file covers a changed execution and a replaced incarnation. agent-session.test.ts, use-session-resumption.test.ts and use-session-actions.test.ts cover client identity.

## E2E tests

AC .7, .8 and .9 in chromium tests/task/session-delete-any-state.spec.ts and mobile-chrome tests/task/mobile-session-delete-any-state.spec.ts. The existing session-shutdown specs keep covering progress, failure and Retry.

## Work orders

- [x] [Task 01: Stop and delete a session in any state](task-01-backend-delete.md)
- [x] [Task 02: Offer delete everywhere and track the resumed agent](task-02-web-delete.md)

## Verification results

- Before the rebase: the full orchestrator and lifecycle suites pass with the race detector. TestAgentSubscriptionReconcileEndsRowsForMissingResources fails about once in 60 runs, with or without this change.
- After the rebase onto origin/main (d4e3867497): the focused orchestrator and lifecycle race tests, the handler tests, changed-Go lint, 165 web test files (1725 tests), web typecheck, the format check and the spec and harness lints pass. The 22 browser journeys in the two delete-any-state and session-shutdown specs pass on desktop and phone. The full orchestrator and lifecycle suites were not rerun after the rebase.
- Resumed-session and delete-any-state journeys and the new backend tests failed on the previous code.

## Risks

- Draining under the cancel guard would deadlock with a resume. Task 01 tests this first.
- A startup that ignores cancellation could outlast the budget. The session must stay retryable.
- An older client can still send an execution ID. The server must accept it.
