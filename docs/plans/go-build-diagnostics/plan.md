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

Review correction pass 5 recorded the parent-endorsed remote 16 GB Sprite trial: dedicated Sprite `kandev-go-diag-6095` verified 8 CPU / ~16 GB RAM / no swap / 99 GiB scratch and Go 1.26.0 linux/amd64 CGO=1 on clean head `372e921f74ec8586e2b2acf72a00fc0069d186bc`; the orchestrator pilot with `GOFLAGS=-p=1 -trimpath -mod=readonly`, `GOMAXPROCS=2`, `GOMEMLIMIT=10GiB` stopped safely at unsafe memory pressure during cold build (MemAvailable 402 MiB, cgroup peak 6.84 GiB, max individual RSS 6.83 GB, no OOM/swap, build exit 143, scratch removed) with partial evidence retained privately. Full matrix was not started, so corrected full-matrix rows remain open as a blocker; historical baseline limitations remain documented without relabelling and the constrained Sprite attempt is not directly comparable with local timings. Dedicated Sprite was destroyed after evidence pull. Fresh isolation, 10-test suite and repository validation pass; evidence `21`-`24`. Implementation handoff remains blocked; hosted checks for the correction push are pending; no merge.

## Risks

The shared host may lack idle time, disk space or attributable queue events. Preserve exclusions and sample counts. The confirmed parent roadmap is B2 incremental development builds (P0), B3 narrow E2E fixture compilation (P0), B4 slow tests and shard balance (P1), and B5 orchestrator package pilot (P1); the baseline ranks these with observed evidence, projections kept separate and gaps explicit.
