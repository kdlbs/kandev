---
status: active
system: platform
created: 2026-08-01
updated: 2026-10-13
owners:
  - kandev
---

# Bounded Task Status Delivery Requirements

## Overview

Task rows currently obtain compact status indicators by observing large, session-owned streams. With many agents working, one browser receives messages, shell activity, model updates, MCP state, and Git events from sessions that are not open. Switching tasks rebuilds those subscriptions. The resulting traffic can delay or drop request responses, producing an unknown message-send result and temporarily hiding active-session controls such as the model selector.

## Requirements

### REQ-PLATFORM-BOUNDED-TASK-STATUS-DELIVERY-001: Bounded Task Status Delivery

**Intent:** Task rows currently obtain compact status indicators by observing large, session-owned streams. With many agents working, one browser receives messages, shell activity, model updates, MCP state, and Git events from sessions that are not open. Switching tasks rebuilds those subscriptions. The resulting traffic can delay or drop request responses, producing an unknown message-send result and temporarily hiding active-session controls such as the model selector.

#### Acceptance criteria

- **AC-PLATFORM-BOUNDED-TASK-STATUS-DELIVERY-001.1:** Every task snapshot may carry a `status_summary` containing the complete set of runtime facts needed by desktop and mobile task switchers.
- **AC-PLATFORM-BOUNDED-TASK-STATUS-DELIVERY-001.2:** The backend derives that summary from authoritative task, session, message, Git, and pull-request state. It is a rebuildable read model, not a second source of truth.
- **AC-PLATFORM-BOUNDED-TASK-STATUS-DELIVERY-001.3:** Summary updates use the existing workspace task feed. Task rows never subscribe to a session merely to obtain a badge.
- **AC-PLATFORM-BOUNDED-TASK-STATUS-DELIVERY-001.4:** Full session snapshots and live session notifications are delivered only to explicitly opened session detail surfaces.
- **AC-PLATFORM-BOUNDED-TASK-STATUS-DELIVERY-001.5:** Repeated subscribe/focus requests do not replay full session state. Git refresh has a targeted action that does not alter focus.
- **AC-PLATFORM-BOUNDED-TASK-STATUS-DELIVERY-001.6:** Correlated WebSocket responses and errors are prioritized over unsolicited notifications and cannot be silently dropped by notification pressure.
- **AC-PLATFORM-BOUNDED-TASK-STATUS-DELIVERY-001.7:** One session's streaming text or reasoning cannot monopolize persistence, notification delivery, or browser state work. Intermediate replacement updates are bounded while the final transcript remains lossless.
- **AC-PLATFORM-BOUNDED-TASK-STATUS-DELIVERY-001.8:** `message.add` uses a stable client-generated message ID so an uncertain send can be reconciled or retried without creating or dispatching a duplicate.
- **AC-PLATFORM-BOUNDED-TASK-STATUS-DELIVERY-001.9:** One frontend animation-frame
  flush shall apply all accepted `session.message.updated` replacements in one
  store transaction while preserving semantic barriers and final transcript
  content.
- **AC-PLATFORM-BOUNDED-TASK-STATUS-DELIVERY-001.10:** When task opening resumes
  an idle agent after a restart, `status_summary.last_activity_at` shall remain
  unchanged. A later task mutation, user prompt, or conversational agent turn
  can advance it.
- **AC-PLATFORM-BOUNDED-TASK-STATUS-DELIVERY-001.11:** When a queue-status event
  arrives after its task is deleted, the projector shall discard the task's
  cached summary state without publishing a replacement. A transient task read
  failure shall remain an error.

- **AC-PLATFORM-BOUNDED-TASK-STATUS-DELIVERY-001.12:** A hidden sibling chat tab shall not acquire a rich subscription or detail loader solely because it remains mounted. One visible desktop chat shall own one session stream, two visible split chats shall own their two streams, and the phone chat shall own one.
- **AC-PLATFORM-BOUNDED-TASK-STATUS-DELIVERY-001.13:** Hiding, revealing, moving, or restoring chat panels shall preserve drafts and selection. Hidden loaded tabs shall retain lifecycle and attention indicators through compact events. Revealing a tab shall reconcile missed detail before treating it as current.
- **AC-PLATFORM-BOUNDED-TASK-STATUS-DELIVERY-001.14:** Task switches and released panels shall release obsolete detail demand. Late results shall not update another task or restore dismissed panels. An explicitly visible preview shall retain its detail demand independently of unread acknowledgement.
- **AC-PLATFORM-BOUNDED-TASK-STATUS-DELIVERY-001.15:** A message, turn, activity, clarification, permission, Git, or pull-request event shall not re-read a task's launch queue after the projector has observed it. Task-row, session-state, and prompt-queue events shall refresh it, so a queue change still reaches the summary through those events.

- **AC-PLATFORM-BOUNDED-TASK-STATUS-DELIVERY-001.16:** A lost launch-queue mutation publication shall recover through the existing periodic ceiling sweep, including enqueue and clear. Durable deferrals and persisted positive queue summaries remain eligible on each pass until an authoritative refresh succeeds. Recovery shall not depend on message/turn traffic, change task state or deferral ownership, or change the sweep cadence. Transient reload, delivery, or projection failures retain eligibility for subsequent passes.

- **AC-PLATFORM-BOUNDED-TASK-STATUS-DELIVERY-001.17:** Notification pressure shall not silently drop a semantic notification on an open connection. When the gateway cannot queue a semantic notification, such as a task, session-state, message creation or deletion, turn, or Git event, it shall close that client's connection. The browser shall then reconnect and reconcile through its existing reconnect recovery. Replaceable `session.message.updated` eviction under `.7` shall not close the connection. Other clients and the backend shall be unaffected.

## System design

The migrated technical source is split into [part 1](../system-design/bounded-task-status-delivery.md).

The [journey loading design](../system-design/journey-data-loading.md) clarifies visibility-owned desktop demand without changing the existing multi-panel capability.
