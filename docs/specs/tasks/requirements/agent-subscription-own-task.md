---
status: draft
system: tasks
created: 2026-12-31
owners:
  - kandev
---

# Own-Task Subscription Requirements

## Overview

An agent can watch its own task to follow the other sessions in it. Its own turns
must not wake it, because each wake starts another turn and the watch never ends.

This document narrows task-target events in
[agent subscriptions](agent-subscriptions.md) (`AC-TASKS-AGENT-SUBSCRIPTIONS-002.6`)
for one case. All other subscription rules stay there.

## Terminology

- **Own-task watch:** A subscription whose target is the subscriber's own task.
- **Watcher:** The session that owns the subscription.

## Requirements

### REQ-TASKS-AGENT-SUBSCRIPTION-OWN-TASK-001: Ignore the watcher's own activity

**Intent:** An own-task watch reports what other sessions do and cannot sustain itself.

#### Acceptance criteria

- **AC-TASKS-AGENT-SUBSCRIPTION-OWN-TASK-001.1:** For an own-task watch, the system
  shall produce `settled` only when at least one other session is settled and every
  other session is settled or ended. The watcher's state shall not affect it.
- **AC-TASKS-AGENT-SUBSCRIPTION-OWN-TASK-001.2:** When only the watcher has taken a
  turn since the last `settled` event, the system shall not produce another one.
- **AC-TASKS-AGENT-SUBSCRIPTION-OWN-TASK-001.3:** An own-task watch shall not produce
  `needs_input` or `failed` for the watcher's own questions, permissions or failures.
- **AC-TASKS-AGENT-SUBSCRIPTION-OWN-TASK-001.4:** Watches from other tasks shall keep
  counting every session of the target task.

## Out of scope

- Two sessions that watch each other. The
  [wait modes decision](../../../decisions/2026-12-26-agent-subscription-wait-modes.md)
  accepts recurring wakes there.
- Blocking waits on the own task, which are already rejected.
