---
created: 2026-12-23
status: in_progress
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
- The fence also keeps a final workload state from the replaced session.
- Job updates no longer cancel the clarification watchdog.
- Cancelling a prompt no longer rejects job updates from the same execution.

## Out of scope

- Job controls, live output, and message delivery during a background wait.
- New teardown, recovery, or journal mechanisms.
- New viewer components.

## Work orders

- [x] [Task 01 Track OMP background jobs](task-01-omp-job-tracker.md)
- [ ] [Task 02 Verify OMP jobs in the browser and with a real release](task-02-browser-and-release-checks.md)

## Verification strategy

Task 01 uses adapter tests with synthetic frames, real-store tests for each
ending, and a client store test. Task 02 covers the visible result on desktop
and phone. [Protocol evidence](protocol-evidence.md) lists the frame shapes.

## Risks

- OMP 19.8.11 frames are recorded only with a scripted model. A shape that
  differs from its source keeps the ordinary tool path and shows no job.
- The visible desktop and phone result for OMP is unverified until task 02.
