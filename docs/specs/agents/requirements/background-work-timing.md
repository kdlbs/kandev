---
status: active
system: agents
created: 2026-12-28
owners:
  - kandev
---

# Background Work Timing

## Overview

Users need to know when a background job started and how long it ran. Agents
owns this contract because it owns workload runs and their recorded times. It
extends [Agent Background Work](background-work.md), which owns the overview,
detail and running summary.

## Terminology

- **Start time:** the recorded start of the job's current run. When the
  provider reports none, it is when Kandev first observed the run.
- **Elapsed time:** start time to now, for a running or waiting job.
- **Duration:** start time to recorded finish, for a finished job.

## Requirements

### REQ-AGENTS-BACKGROUND-WORK-TIMING-001: Job start and duration

**Intent:** Tell similar jobs apart and judge how long each one took.

- **AC-AGENTS-BACKGROUND-WORK-TIMING-001.1:** When a job has a valid start
  time, its row in the Active and History tabs shall show the start date and
  time in the user's locale and local time zone.
- **AC-AGENTS-BACKGROUND-WORK-TIMING-001.2:** When a job has a valid start
  time, its detail view shall show the same start date and time. A running or
  waiting job shall also show elapsed time that advances while the view is open.
- **AC-AGENTS-BACKGROUND-WORK-TIMING-001.3:** When a completed, failed or
  interrupted job has valid start and finish times, its detail view shall show
  a fixed duration that is the same after reload.
- **AC-AGENTS-BACKGROUND-WORK-TIMING-001.4:** The system shall omit a value it
  cannot establish and shall not show a placeholder or zero for it. A missing
  or invalid start omits all timing. A future start omits elapsed time. A
  missing finish, or one before the start, omits duration. Unknown and ended
  jobs show the start only, because their finish can be the time Kandev noticed
  the end.
- **AC-AGENTS-BACKGROUND-WORK-TIMING-001.5:** When a new run replaces an open
  run of the same job, timing shall describe the new run. Updates to the same
  run, delayed updates from an older run, and a run identity that arrives after
  the job is first observed shall not move the start time.
- **AC-AGENTS-BACKGROUND-WORK-TIMING-001.6:** Desktop and phone shall show the
  same timing in all supported locales. Timing shall wrap without horizontal
  overflow or hiding a control. Advancing time shall not be announced to
  assistive technology or move the output scroll position.

## Out of scope

- Finish timestamps, sorting or filtering by time, and duration in job rows.
- Changes to the running summary, which already shows elapsed time.
- Correcting start times already stored for replaced runs.
