---
status: active
system: platform
created: 2026-12-30
owners:
  - kandev
---

# Idle Live Updates Requirements

## Overview

An open Kandev tab must show current data without asking for it again and again.
Several surfaces poll on a timer even when nothing can change. Some of those
polls also blank content that is already on screen. Platform owns this contract
because it covers event delivery, recovery, and refresh cadence across systems.
Each domain system keeps authority over its own records.

## Terminology

- **Active work:** An open automation run, a pending automation retry, a
  system job that is not terminal, or a maintenance operation that is not idle.
- **Recovery read:** One read after the connection returns or the document
  becomes visible again.
- **Navigation surface:** The desktop sidebar or the phone navigation.

## Requirements

### REQ-PLATFORM-IDLE-LIVE-UPDATES-001: Quiet navigation

**Intent:** An idle tab must not create backend load.

#### Acceptance criteria

- **AC-PLATFORM-IDLE-LIVE-UPDATES-001.1:** While a navigation surface is loaded, connected, and has no active work or failed read, it shall send no periodic automation or canvas requests.
- **AC-PLATFORM-IDLE-LIVE-UPDATES-001.2:** While the document is hidden, automation, canvas, and task environment refresh timers shall send no requests.
- **AC-PLATFORM-IDLE-LIVE-UPDATES-001.3:** After a reconnect or a return to the foreground, a mounted navigation surface shall perform a recovery read of its automations and canvases.
- **AC-PLATFORM-IDLE-LIVE-UPDATES-001.4:** The built-in automation section and pinned shortcuts on one navigation surface shall share one automation list read and one activity read for each refresh.

### REQ-PLATFORM-IDLE-LIVE-UPDATES-002: Stable content during refresh

**Intent:** A background refresh must not be visible unless data changed.

#### Acceptance criteria

- **AC-PLATFORM-IDLE-LIVE-UPDATES-002.1:** While a background refresh is pending, pinned canvases shall remain available and pinned automations shall keep their last activity state.
- **AC-PLATFORM-IDLE-LIVE-UPDATES-002.2:** When a refresh fails, the loaded automation and canvas lists shall remain. Automation activity shall show as unknown. The visible surface shall retry within ten seconds until a read succeeds.
- **AC-PLATFORM-IDLE-LIVE-UPDATES-002.3:** After a workspace switch, the surface shall never show items from the previous workspace.

### REQ-PLATFORM-IDLE-LIVE-UPDATES-003: Pushed automation changes

**Intent:** Users see automation changes when they happen, not on the next timer.

#### Acceptance criteria

- **AC-PLATFORM-IDLE-LIVE-UPDATES-003.1:** When an automation or its triggers are created, changed, enabled, disabled, or deleted, or its runs are deleted, connected surfaces for that workspace shall show the result within two seconds without a reload.
- **AC-PLATFORM-IDLE-LIVE-UPDATES-003.2:** When a run starts, connected surfaces shall show it within two seconds. While a run is open or a retry is pending, a visible surface shall refresh activity at least every ten seconds.
- **AC-PLATFORM-IDLE-LIVE-UPDATES-003.3:** Change notifications shall reach only users who can read the workspace and shall contain identifiers only.
- **AC-PLATFORM-IDLE-LIVE-UPDATES-003.4:** When an open automation is deleted, its page shall say that it no longer exists, offer a way back to the automation list, and stop reading it.
- **AC-PLATFORM-IDLE-LIVE-UPDATES-003.5:** When a run opens or closes because its task is archived, restored, or deleted, or because the task's primary session is cancelled, restarted, or replaced, connected surfaces shall show the result within two seconds, including from idle.

### REQ-PLATFORM-IDLE-LIVE-UPDATES-004: System job and maintenance updates

**Intent:** Operators see progress and results promptly without rapid polling.

#### Acceptance criteria

- **AC-PLATFORM-IDLE-LIVE-UPDATES-004.1:** While connected, a tracked system job shall update from its pushed event and be read at most once every five seconds. Reads shall stop when the job is terminal.
- **AC-PLATFORM-IDLE-LIVE-UPDATES-004.2:** While disconnected, a tracked job shall keep its current recovery cadence, so restore and factory reset still report their result.
- **AC-PLATFORM-IDLE-LIVE-UPDATES-004.3:** A late response shall never replace a terminal job state with an earlier state.
- **AC-PLATFORM-IDLE-LIVE-UPDATES-004.4:** When a database maintenance run starts, connected clients shall learn about it from a pushed event. While all operations are idle, clients shall send no periodic maintenance requests. A run that reaches the display threshold shall show its notice even if it ends five seconds later.

### REQ-PLATFORM-IDLE-LIVE-UPDATES-005: Lighter task page recovery

**Intent:** Recovery reads must stay available without dominating task page traffic.

#### Acceptance criteria

- **AC-PLATFORM-IDLE-LIVE-UPDATES-005.1:** While a visible, connected session runs, the transcript recovery read shall occur once shortly after the turn starts and then every 30 seconds. Turn end, reconnect, and return to the foreground shall still refresh immediately.
- **AC-PLATFORM-IDLE-LIVE-UPDATES-005.2:** When a periodic transcript read repairs missing or stale messages, the client shall record a diagnostic with the session identifier and counts, without message content.
- **AC-PLATFORM-IDLE-LIVE-UPDATES-005.3:** Environment status shall refresh every three seconds while its details are open, or while the environment is preparing, starting, or unavailable, and every 30 seconds otherwise. Returning to the foreground shall refresh it immediately.
- **AC-PLATFORM-IDLE-LIVE-UPDATES-005.4:** Session state reconciliation shall send at most six scheduled reads in its 30-second window and shall still recover a state change missed during subscription.
- **AC-PLATFORM-IDLE-LIVE-UPDATES-005.5:** When the agent connection of an open task is lost, and when the user submits a prompt, the environment status shall be read again immediately. The read shall not delay or block the prompt.

### REQ-PLATFORM-IDLE-LIVE-UPDATES-006: Event-first pull request discovery

**Intent:** Opening a chat without a pull request must not start a series of requests.

#### Acceptance criteria

- **AC-PLATFORM-IDLE-LIVE-UPDATES-006.1:** After a successful pull request read for an open task, the client shall send no further automatic reads until a reconnect, also when the task has no pull request.
- **AC-PLATFORM-IDLE-LIVE-UPDATES-006.2:** When that read fails, the client shall keep its bounded retry schedule and stop it on the first success.
- **AC-PLATFORM-IDLE-LIVE-UPDATES-006.3:** When the server links a pull request to an open task, the task shall show it from the pushed event without a client request.

## Out of scope

- Integration health, settings page, inbox, Office, and plugin polling.
- Login, restart, update, and startup polling.
- A generic subscription protocol, event replay, or revision numbers.
- Pushing run status changes that do not open or close a run through its task.
- Changing layout, copy, or navigation composition.

## Related contracts

- [Journey data loading](journey-data-loading.md) owns shared read guarantees.
- [Session subscription recovery](session-subscription-recovery.md) owns session entry and reconnect recovery.
- [Sidebar customization](../../ui/requirements/sidebar-customization.md) owns shortcut presentation.
- [Hidden running backfill](../../ui/requirements/hidden-running-backfill.md) owns the hidden-document rule.
- [GitHub task pull request sync coordination](../../integrations/requirements/github-task-pr-sync-coordination.md) owns the shared pull request read.
- [Automation runs](../../office/requirements/automation-runs.md) owns run semantics.

## Implementation plans

- [Idle live updates](../../../plans/idle-live-updates/plan.md)
