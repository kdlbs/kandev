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

- [x] [Task 01 · Measure and explain Go costs](task-01-measure.md)

## Verification results

Implemented and verified on 2026-12-22 at `1ee69808a05c3072e8647aee4b598b28f2c19d71` with dirty implementation inputs. Isolation, synthetic attribution and the full serial baseline passed. The sanitized report is in `docs/plans/go-build-diagnostics/baseline.md`; raw traces and logs remain private. Sibling host load rose after admission, so package, fixture and development trials are labelled contaminated and queue wait is unknown with reasons; timing is descriptive only. No optimization, CI job or merge was added.

## Risks

The shared host may lack idle time, disk space or attributable queue events. Preserve exclusions and sample counts. The confirmed parent roadmap is B2 incremental development builds (P0), B3 narrow E2E fixture compilation (P0), B4 slow tests and shard balance (P1), and B5 orchestrator package pilot (P1); the baseline ranks these with observed evidence, projections kept separate and gaps explicit.
