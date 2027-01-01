---
status: active
system: platform
created: 2026-12-28
owners:
  - kandev
---

# Automatic reclamation of redundant delivery data

## Overview

Operators need obsolete transport data to stop accumulating without turning on
manual database cleanup. Platform owns both ends of durable delivery. This
extends [backend retention](backend-agent-delivery-retention.md) and
[agent journal durability](durable-agent-delivery.md).

A receipt is the stored evidence of one delivered event. The replay window is
the existing limit of 24 hours or 10,000 newer events, whichever expires first.
Protected evidence is a receipt whose own removal checks do not pass.

On adoption, REQ-PLATFORM-DELIVERY-RECLAMATION-001 replaces the rule in
AC-PLATFORM-DELIVERY-RETENTION-005.7 that a protected event stops removal of
later events. All other retention criteria remain in force.

## Requirements

### REQ-PLATFORM-DELIVERY-RECLAMATION-001: Expiry past protected evidence

**Intent:** One protected event must not keep the rest of its stream.

#### Acceptance criteria

- **AC-PLATFORM-DELIVERY-RECLAMATION-001.1:** With manual cleanup disabled, when an event is outside the replay window and passes its own removal checks, the system shall remove its receipt even when an earlier event in the stream is protected. Unsettled terminals, permission events, unknown event types, and events with missing ownership or accounting evidence shall remain stored.
- **AC-PLATFORM-DELIVERY-RECLAMATION-001.2:** A replay of any expired position shall return the existing expired result without a message, workflow, prompt, tool or permission action, whether its receipt was removed or retained. Acknowledgment recovery, later settlement of a retained terminal, conversation, usage and audit data shall match their results before cleanup.
- **AC-PLATFORM-DELIVERY-RECLAMATION-001.3:** Work per batch shall not depend on stream length. Later streams, payload cleanup and prompt cleanup shall progress within one sweep. Removal shall stop before a missing, unprojected or recent event. Interruption, owner replacement and restart shall neither remove unproved data nor repeat committed work. An idle sweep that fits in one batch shall not write. A longer idle sweep shall write only its position. After a pass that removed data, a batch that ran out of time shall not cause an increasing delay.
- **AC-PLATFORM-DELIVERY-RECLAMATION-001.4:** Aggregate diagnostics shall separate committed removals, retained evidence by bounded reason, and discovery deadlines. Sampled counts shall indicate partial coverage. Diagnostics shall disclose no content or identifiers.

### REQ-PLATFORM-DELIVERY-RECLAMATION-004: Final decision for turns without a signal

**Intent:** A completed turn that did not advance its workflow must still settle.

#### Acceptance criteria

- **AC-PLATFORM-DELIVERY-RECLAMATION-004.1:** When a turn ends on a step that requires a completion signal and no matching signal exists, the system shall record that this turn caused no automatic transition. The turn shall settle and remain settled after restart. The task shall stay on its step and wait for input.
- **AC-PLATFORM-DELIVERY-RECLAMATION-004.2:** A valid signal that arrives after that record shall advance the workflow exactly once. Replay of the original turn shall not advance it again.
- **AC-PLATFORM-DELIVERY-RECLAMATION-004.3:** Pending clarification, an undelivered step-entry prompt, unfinished native asynchronous work, a changed step or policy, and read or write failures shall leave the turn unsettled. The system shall not infer a decision for earlier turns.

### REQ-PLATFORM-DELIVERY-RECLAMATION-003: Small retained journals

**Intent:** Reclaim unused disk blocks in small agent journals while keeping all durable records.

#### Acceptance criteria

- **AC-PLATFORM-DELIVERY-RECLAMATION-003.1:** After a successful owner startup, including recovery from a force kill, an eligible small journal on a filesystem that reports allocated space with substantial reusable space shall undergo at most one automatic lossless rewrite at an idle opportunity. Readiness and recovery shall never wait for the rewrite. Reopening shall preserve all records, stream positions, owner identities, current and uncertain submissions, replay and deduplication. Repeated startup without additional reclaimable space shall avoid a rewrite.
- **AC-PLATFORM-DELIVERY-RECLAMATION-003.2:** Shutdown shall cancel pending maintenance and shall never initiate a rewrite. Uncertain ownership, foreground work, unavailable capacity or interruption during replacement shall leave a recoverable journal without extending the shutdown budget. Inspection, live detach and unrelated journal directories shall remain untouched.

## Exclusions

No new UI, global cleanup switch, automatic SQLite file rebuild, archive purge,
settlement of historical turns, removal of permission requests, deletion of
journal directories, or automatic expiry of conversation, tool history, billing
or Git evidence. Compression of tool output is separate work. The
[database cleanup policy](../../system-page/requirements/database-cleanup.md)
continues to govern user-selected tool reduction.
