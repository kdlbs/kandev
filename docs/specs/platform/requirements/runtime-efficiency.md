---
status: draft
system: platform
created: 2026-12-27
owners:
  - kandev
---

# Runtime efficiency under contention

## Overview

An operator running many tasks needs responsive task switching, reliable message delivery and full debug diagnostics. Platform owns the shared runtime cost across workspaces. Tasks, agents and analytics retain their existing data and lifecycle contracts.

## Terminology

A visible consumer is a connected, visible task view displaying a session. A background workspace has runtime or subscription interest but no visible consumer. An idle workspace has neither after startup and teardown settle.

## Requirements

### REQ-PLATFORM-RUNTIME-EFFICIENCY-001: Responsive concurrent tasks

**Intent:** Reduce repeated background work as task count grows while keeping visible work current and recoverable.

#### Acceptance criteria

- **AC-PLATFORM-RUNTIME-EFFICIENCY-001.1:** After focus transitions settle, idle workspaces shall perform zero periodic Git scans. Background workspaces shall start each periodic scan type at most once per 30 seconds. One explicit refresh shall leave the prior interest level intact. On desktop and phone, hiding one view shall preserve other visible views. Showing or reconnecting the last view shall refresh changes without waiting for a background interval.
- **AC-PLATFORM-RUNTIME-EFFICIENCY-001.2:** Under sustained contention, redundant background scans shall collapse. Focus, explicit refresh, turn checkpoints and final refresh shall still progress. After a missed change notification or failed scan, reconciliation shall recover tracked, staged and untracked changes, including subsequent edits to dirty files. Separate checkouts shall never share results.
- **AC-PLATFORM-RUNTIME-EFFICIENCY-001.3:** Deleting one task amid concurrent messages shall reduce writer hold time on the identified high-cost workload relative to the same unoptimized workload. Unrelated accepted messages shall remain readable exactly once after restart. Cancellation before commit shall leave the task and its dependent records intact. Successful deletion shall retain the existing cleanup and usage guarantees.
- **AC-PLATFORM-RUNTIME-EFFICIENCY-001.4:** Concurrent agent catalog and discovery reads for the same host and generation shall share one installation sweep. A warm catalog shall remain usable during revalidation. Cancellation by one reader shall leave others able to finish. Explicit invalidation shall prevent old results from reappearing. Failed cold discovery shall retain the existing unavailable outcome and permit retry.
- **AC-PLATFORM-RUNTIME-EFFICIENCY-001.5:** Idle usage processing shall wake less often than once per second after settling. Sustained contention shall delay discretionary maintenance within existing retention deadlines. New work, recovery and restart shall resume progress without losing usage, pruning protected data or duplicating delivery. Repeated equivalent refresh requests shall produce the latest state while preserving every distinct ordered transition.
- **AC-PLATFORM-RUNTIME-EFFICIENCY-001.6:** At equal task counts and debug settings, operators shall be able to compare CPU, memory, Git work, database size and waits, message and task-open latency, and checkpoint failures. With 20 and 40 mostly idle tasks, periodic Git starts and aggregate runtime CPU shall decrease against a baseline exhibiting the polling problem. The same workload shall complete with no additional failed checkpoints, lost messages or suppressed debug records.

## Out of scope

Journal ownership migration, reducing debug verbosity, changing task concurrency limits, automatic deletion of user data, new user controls and changes to agent permissions or delivery semantics.
