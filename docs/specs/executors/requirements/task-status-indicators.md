---
status: active
system: executors
created: 2026-09-19
owners:
  - kandev
---

# Task executor status indicators

## Overview

Executor indicators let users inspect the current execution environment without
opening a task. Executors owns the status contract; task lists consume it.
This document extracts the compact indicator contract from the
[Kubernetes foundation](../../kubernetes-executor/spec.md) and extends it with
continued automatic refresh. Task-page executor controls remain in that foundation.

## Requirements

### REQ-EXECUTORS-TASK-STATUS-001: Fresh, inspectable task indicators

Sidebar and Kanban remote executor indicators shall expose current exact-session
status without requiring pointer interaction.

#### Acceptance criteria

- **AC-EXECUTORS-TASK-STATUS-001.1:** A valid rendered indicator shall read its
  exact executor/task/session status before hover. While the document is visible
  and the indicator remains mounted, it shall start another read within 90 seconds
  of the previous read settling, without user interaction. Returning to a visible
  document shall refresh an expired result. Timing excludes browser suspension.
- **AC-EXECUTORS-TASK-STATUS-001.2:** Duplicate indicators for the same exact scope
  shall share an in-flight read and recent result. Invalid scope shall issue no
  request and show unavailable. A changed session shall never display a late
  result belonging to its predecessor. Externally supplied status remains authoritative.
- **AC-EXECUTORS-TASK-STATUS-001.3:** Hover or keyboard focus shall open an anchored,
  viewport-contained details surface and refresh status, joining any in-flight
  read. Escape shall dismiss it. The summary shall identify the executor and show
  labelled state, creation and check times, plus Kubernetes restart count and
  workspace mode when available. Errors shall be sanitized, visible as text, and
  retry automatically; loading shall retain previously known facts.
- **AC-EXECUTORS-TASK-STATUS-001.4:** Touch users shall open the same facts in a
  bounded bottom drawer through an effective target of at least 44 px, without
  selecting or opening the underlying task. The drawer shall support dismissal,
  focus return, internal scrolling, and bottom safe-area clearance.
- **AC-EXECUTORS-TASK-STATUS-001.5:** When an SSH session starts before its
  first runtime check, the indicator shall show a neutral pending state.
  A visible indicator shall check again within two seconds of the first
  incomplete reply, excluding browser suspension. The first confirmed result
  shall update the badge and any open tooltip or drawer without a reload,
  another hover or another tap.
  If startup remains unconfirmed after the short retries, show unknown status.
- **AC-EXECUTORS-TASK-STATUS-001.6:** When the browser cannot read SSH status,
  the indicator shall distinguish an unknown state from a confirmed executor
  failure. Show a safe read error. Only a runtime check may supply the last
  check time. Retry a timeout automatically and clear the error on success.
  Preserve reported SSH failures even when the agent appears active.
- **AC-EXECUTORS-TASK-STATUS-001.7:** For a Remote Docker task that Kandev is
  attached to, the indicator shall report the state of that task's container
  on the remote host. A removed container shall read as missing and a lost host
  connection as disconnected with a safe error. Only a running container may
  use the healthy glyph. Reading status shall never connect to the host or
  start a container. Before Kandev attaches, status remains unavailable.
- **AC-EXECUTORS-TASK-STATUS-001.8:** While the first browser connection is still
  opening, an indicator without a result shall show loading, not a failure. If
  the attempt fails, it shall show the read as failed without waiting for the
  next scheduled read. A visible indicator whose read was skipped for lack of a
  connection shall read its status as soon as the connection opens, without
  user interaction.

## Exclusions

No executor lifecycle changes, new backend APIs, persisted live status, credential
changes, or continuous reads while the document is hidden or no consumer remains.
