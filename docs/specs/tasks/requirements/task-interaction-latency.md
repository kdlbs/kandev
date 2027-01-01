---
status: draft
system: tasks
created: 2026-12-13
owners:
  - kandev
---

# Task interaction latency requirements

## Overview

People monitoring many running tasks need to move from the board or sidebar to
current work, act on it and archive it without waiting for unrelated work.
Tasks owns the journey across these surfaces. Existing owners retain authority
over notification delivery, replay, selection and cleanup.

## Terminology

- **Current content** means the latest authorized conversation for the selected
  session, including changes made while it was away.
- **Optional reads** fetch data for inactive files, changes or review panels.
- **Paired comparison** uses the same isolated fixture, machine and workload
  before and after a change. Relative targets apply to the stated workload,
  not to every installation.

## Requirements

### REQ-TASKS-INTERACTION-LATENCY-001: Current task lists

A user should be able to check for new output across a large workspace without
paying for earlier history on every refresh.

#### Acceptance criteria

- **AC-TASKS-INTERACTION-LATENCY-001.1:** After opening, moving or revisiting a task, Kanban and sidebar shall agree on its placement and unread state under the [unread rules](task-unread-dot.md), including hidden sessions, missing cursors, excluded output and reconnect.
- **AC-TASKS-INTERACTION-LATENCY-001.2:** On a 64-task, 79-session workload where the newest output qualifies, median unread evaluation time shall fall by at least half in paired comparisons. Both list surfaces shall retain the same ordering, membership, badges and counts.

### REQ-TASKS-INTERACTION-LATENCY-002: Task switching under load

Users need current conversation content and responsive controls when optional
reads overlap a session switch.

#### Acceptance criteria

- **AC-TASKS-INTERACTION-LATENCY-002.1:** During isolated task switches, diagnostics shall distinguish request handling, outbound queueing, socket writes and browser processing, identify disconnect reasons when observable and report gaps without exposing content or credentials.
- **AC-TASKS-INTERACTION-LATENCY-002.2:** On desktop and phone, switching A to B to A or reconnecting shall allow current content and a queue status reply to arrive while unrelated optional reads are held. Late results shall never replace the selected session's state. Required live changes shall remain recoverable.
- **AC-TASKS-INTERACTION-LATENCY-002.3:** Under reproducible mixed traffic, the affected interactive operation's p95 shall improve over the paired baseline without additional timeouts, lost updates or duplicate effects. Concurrent equivalent optional reads shall share work while distinct targets and deliberate refreshes remain independent.

### REQ-TASKS-INTERACTION-LATENCY-003: Foreground progress during cleanup

#### Acceptance criteria

- **AC-TASKS-INTERACTION-LATENCY-003.1:** During a sweep of protected records, foreground writes shall incur less cumulative waiting than on the same baseline workload, with equal cleanup coverage. Output, read acknowledgments and task moves shall remain durable.
- **AC-TASKS-INTERACTION-LATENCY-003.2:** Eligible records beyond protected work shall remain reachable after cancellation, restart and ownership changes. Cleanup shall preserve [delivery retention and replay guarantees](../../platform/requirements/backend-agent-delivery-retention.md).

### REQ-TASKS-INTERACTION-LATENCY-004: Multi-session archive

#### Acceptance criteria

- **AC-TASKS-INTERACTION-LATENCY-004.1:** Archiving a task with two independently capturable active sessions shall complete faster in paired delayed-capture trials while preserving each session's eligible history, repository identity and uncommitted changes.
- **AC-TASKS-INTERACTION-LATENCY-004.2:** A failed or slow capture shall preserve existing archive outcomes, deadlines, authorization, cancellation order and recovery for the task and descendants. Unrelated or replacement sessions shall never receive another session's evidence.

## Out of scope

No new UI, retention policy, network protocol, external provider guarantee or
archive semantics. The [navigation contract](../../ui/requirements/task-navigation-responsiveness.md)
and [delivery contract](../../platform/requirements/bounded-task-status-delivery.md)
continue to apply.

[System design](../system-design/task-interaction-latency.md) · [Implementation plan](../../../plans/task-interaction-latency/plan.md)
