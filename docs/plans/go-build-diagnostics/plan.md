---
created: 2026-12-22
status: implemented
requirements:
  - REQ-PLATFORM-GO-DIAGNOSTICS-001
system_design:
  - ../../specs/platform/system-design/go-build-diagnostics.md
legacy_specs: []
---

# B1 Go build and test diagnostics

## Overview

Deliver one on-demand measurement tool and one sanitized baseline for the [change-aware CI initiative](../change-aware-ci/plan.md). The [requirement](../../specs/platform/requirements/go-build-diagnostics.md) and [protocol](../../specs/platform/system-design/go-build-diagnostics.md) cover local attribution and read-only hosted evidence. This order has no start dependency on A4 or A5.

## Scope

Build and exercise the driver, then use measured costs to prioritize B2–B5. Publication is deferred to the assigned PR step. Keep one focused PR. No merges, host or runner changes, paid capacity, cache clearing, Nx, package refactors, lint skips, profiling, workflow or classifier edits. Preserve draft and ready parity, required checks and full integration coverage. No UI or browser journey changes.

## Technical approach

Start with isolation and synthetic overlapping traces. Exercise one package before expanding serially to all four. Keep one Python entry point, reuse existing diagnostics and Make targets, and store raw observations privately. Publish a reproducible summary with source identities and gaps. No per-PR benchmark job.

## Existing evidence

At origin/main 1ee69808a0 including #6058 and #6083 the backend Makefile injects BUILD_TIME into linker flags and selects development helpers by host. Neither proves a relink or a saving.

[Static attempt 1](https://github.com/kdlbs/kandev/actions/runs/50853026771/job/156955097278) on bd67c5934d had one prerequisite, changes. On 2026-12-21 UTC it completed at 17:02:58 when the static job was created. Start at 17:08:57 gives 359 seconds of ready delay, with cause unknown. Build took 187 seconds. Lint ran 17:16:37–17:38:14 and timed out with exit 4. [Attempt 2](https://github.com/kdlbs/kandev/actions/runs/50853026771/job/156996693546) passed lint in 1175 seconds versus 1297 seconds on attempt 1. Both restored modules and missed static compilation and lint keys including fallback. The [workflow at that revision](https://github.com/kdlbs/kandev/blob/bd67c5934dd2fdd5a6a38b57d6edea25ef1e3a0b/.github/workflows/backend-tests.yml) limits static saves to main pushes. The retry cannot establish a cache benefit. Producer availability, host contention and internal lint phase costs remain unresolved.

## Tests

In scripts/go-build-diagnostics.test.py use test_isolation for criterion 4, test_intervals for criterion 2 and test_matrix for criteria 1 and 3. Confirm the real report against independent traces and Actions evidence in the go-baseline scenario. Existing CI cannot establish this local baseline.

## Work orders

- [ ] [Task 01 · Measure and explain Go costs](task-01-measure.md)

## Verification results

Review correction pass 4 corrected the PR validation handoff (current code head `6238743`, 10 passing tests, historical timing limitations, unresolved corrected baseline, reproducible private-output command) and updated the baseline notice/task verification. Fresh isolation, 10-test suite and repository validation pass; validation evidence is in `evidence/19-validation-r4.txt`. Corrected full-baseline attempts `20261222T175841Z-93de798cdd05`, `20261222T180609Z-1fa8075c4c68` and `20261222T180925Z-589f8615000d` all stopped safely before cold-test with owned scratch removed; disk was adequate and shared load/locks blocked admission, so corrected full-matrix rows remain open as a blocker. Historical baseline limitations remain documented without relabelling; implementation handoff remains blocked. Hosted checks for the correction push are pending; no merge.

## Risks

The shared host may lack idle time, disk space or attributable queue events. Preserve exclusions and sample counts. The confirmed parent roadmap is B2 incremental development builds (P0), B3 narrow E2E fixture compilation (P0), B4 slow tests and shard balance (P1), and B5 orchestrator package pilot (P1); the baseline ranks these with observed evidence, projections kept separate and gaps explicit.
