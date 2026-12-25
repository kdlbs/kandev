---
created: 2026-12-23
status: implemented
requirements:
  - REQ-AGENTS-BACKGROUND-WORK-012
system_design:
  - ../../specs/agents/system-design/background-work-omp.md
legacy_specs: []
---

# Implementation plan for OMP background jobs

## Overview

Show OMP background jobs in the shared Background Work viewer. The first work
order adds the adapter tracker. The second adds browser coverage, public
documentation, and a run with a real OMP release.

## Technical approach

Follow the structure of the [Cursor watch tracker](../cursor-shell-watches/plan.md)
and reuse the existing observation event, store, and viewer. OMP jobs survive a
cancelled prompt, so the tracker ages them to unknown instead of interrupting
them. Four shared changes support this for every agent:

- The context-reset fence accepts unknown shell workloads.
- The fence also keeps the newest final state of each job of the replaced session
  when it arrives as its own `background_work_updated` event. A failed reset drops
  the states that it has not delivered yet.
- Job updates no longer cancel the clarification watchdog.
- Cancelling a prompt no longer rejects job updates from the same execution.

Shared code also has steps that act only on OMP jobs: the grace period starts where
a prompt gives up its turn, jobs are retired where a new session is bound, and task
MCP changes wait for unsettled jobs. Queued ACP updates carry their receive time.

## Out of scope

- Job controls, live output, and message delivery during a background wait.
- New teardown, recovery, or journal mechanisms.
- New viewer components.

## Work orders

- [x] [Task 01 Track OMP background jobs](task-01-omp-job-tracker.md)
- [x] [Task 02 Verify OMP jobs in the browser and with a real release](task-02-browser-and-release-checks.md)

## Verification strategy

Task 01 uses adapter tests with synthetic frames, real-store tests for each
ending, and a client store test. Task 02 covers the visible result on desktop
and phone. [Protocol evidence](protocol-evidence.md) lists the frame shapes.

## Risks

- OMP 19.8.11 frames are recorded with a scripted model and with one real model.
  A shape that differs keeps the ordinary tool path and shows no job.
- The browser tests use synthetic frames. The live run in task 02 covers five
  cases once each.

## Decisions

### 2026-12-23: Inline task results

- **Source:** The coordinating pilot task, after a tracker review reproduced the
  missing text on `main`.
- **Affected:** AC-AGENTS-BACKGROUND-WORK-012.2 and the `tracker`,
  `late-results`, and `task-batch` scenarios.
- **Before:** Successful inline results reach the launch card.
- **Now:** The tool event carries them once. The launch card does not show them.
  A failed call still shows its error on the card.
- **Reason:** The card never showed these results, with or without the tracker.
  Showing them is a separate change.
- **Repeat:** The checks of both work orders.
