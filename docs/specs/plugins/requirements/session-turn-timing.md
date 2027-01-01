---
status: active
system: plugins
created: 2026-11-30
owners:
  - kandev
---

# Session turn timing for plugins

## Overview

Time-tracking plugins need the start and completion time of each agent turn.
They can use these timestamps to calculate task time without counting gaps
between turns. The timestamps measure elapsed time and include pauses within
an open turn. [Kandev issue #5599](https://github.com/kdlbs/kandev/issues/5599).

The plugin system owns the Host read contract and workspace grants. The
[task system](../../tasks/README.md) owns turn history and its timestamps.

## Terminology

- An **agent turn** is a recorded unit of agent work visible in session history.
  Lifecycle bookkeeping and private prompt reservations are outside this set.

## Requirements

### REQ-PLUGINS-SESSION-TURNS-001: Workspace-authorized turn timing

An authorized time-tracking plugin can recover retained agent turn timing after
a restart or after it misses an event.

#### Acceptance criteria

- **AC-PLUGINS-SESSION-TURNS-001.1:** The plugin shall specify one workspace and
  either one task or one session. A task query shall include agent turns across
  all its retained sessions, including sessions of an archived task. A session
  query shall include only that session.
  A visible target with no matching turns shall return an empty list. Selectors
  with both identifiers or neither identifier shall return an invalid-request error.
- **AC-PLUGINS-SESSION-TURNS-001.2:** Each item shall contain only `turn_id`,
  `session_id`, `started_at`, and `completed_at`. The API shall return the recorded
  timestamps and preserve an absent completion time for an open turn. A recorded
  zero-duration turn shall retain equal start and completion times.
- **AC-PLUGINS-SESSION-TURNS-001.3:** Each list shall contain only retained agent
  turns. Private prompt reservations and lifecycle bookkeeping rows shall be
  absent, even when a lifecycle row has a completion time.
- **AC-PLUGINS-SESSION-TURNS-001.4:** Every page shall require a declared turn
  timing capability and its active grant in the selected workspace. An unknown
  target and a target from another workspace shall return the same not-found
  result. If the target moves outside the workspace, a continuation shall also
  return that result. A grant change shall invalidate prior continuations.
- **AC-PLUGINS-SESSION-TURNS-001.5:** The API shall return a stable sequence of
  bounded pages with explicit continuation and exhaustion. A plugin can narrow
  a query by turn start time. An oversized query or invalid continuation shall
  return an explicit error without a partial success response.
- **AC-PLUGINS-SESSION-TURNS-001.6:** The read shall have no effect on task, session,
  or turn state and shall publish no events. Existing callers shall continue to
  use their current Host methods and event contracts.
- **AC-PLUGINS-SESSION-TURNS-001.7:** Discovery shall distinguish support from
  workspace authorization. Older Hosts shall report the operation as unsupported.
  Missing timing data services shall cause an availability error.

## Out of scope

- Timing fields on `session.turn_finished` and changes to turn lifecycle rules.
- Worklog totals, rounding, and duplicate prevention in consuming plugins.
- Historical backfills and new retention guarantees.

## Related documents

- [System design](../system-design/session-turn-timing.md).
- [Implementation plan](../../../plans/plugin-session-turn-timing/plan.md).
