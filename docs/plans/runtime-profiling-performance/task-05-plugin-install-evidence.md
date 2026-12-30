---
id: "05-plugin-install-evidence"
specification_version: 1
title: "Measure bounded plugin installation"
status: in_progress
wave: 1
depends_on: []
finishes_after: ["06-measurement-tooling"]
plan: "plan.md"
requirements:
  - REQ-PLATFORM-RUNTIME-PROFILING-002
acceptance_criteria:
  - AC-PLATFORM-RUNTIME-PROFILING-002.3
system_design:
  - ../../specs/platform/system-design/runtime-profiling-performance.md
---

# Task 05: Measure bounded plugin installation

## Summary

Compare the existing buffered install pipeline with bounded download staging and streaming extraction before retaining a change.

## In scope

Trial compressed-download staging plus extraction into a private staging directory. Measure full InstallFromURL-to-publication behavior with a local HTTP server, representative packages and concurrent foreground traffic; do not measure only the tar helper.

## Out of scope

New archive formats, weaker validation, permanent package caches, unsafe partial publication or accepting disk-induced runtime slowdown. Queue changes belong to order 12.

## Acceptance

- All validation, executable modes, size limits, cleanup and atomic publication cases remain intact.
- Full-install comparison meets speed and correctness gates, or record measured rejection and leave production unchanged.
- Installation timing and the foreground fixed-workload results are reported with observed variability; no p99 or unsupported non-inferiority claim is made.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/plugins/service_install.go",
    "apps/backend/internal/plugins/service_install_test.go",
    "apps/backend/internal/plugins/runtime_perf_test.go",
    "apps/backend/internal/plugins/pkgtar/pkgtar.go",
    "apps/backend/internal/plugins/pkgtar/pkgtar_test.go",
    "docs/plans/runtime-profiling-performance/measurement.md",
    "scripts/runtime-efficiency.py",
    "apps/web/e2e/helpers/runtime-sample.ts",
    "apps/web/e2e/helpers/runtime-efficiency.ts"
  ],
  "scenarios": [
    {
      "id": "05-plugin-install-evidence-archive-parity",
      "ac": [
        "AC-PLATFORM-RUNTIME-PROFILING-002.3"
      ],
      "owner": "05-plugin-install-evidence",
      "setup": "Valid packages plus truncated, oversized, duplicate, unsafe-path, bad-manifest and interrupted downloads.",
      "action": "Install through real service with local HTTP fixture, inspect publication and cleanup independently.",
      "expected": "Only completely validated packages published; failed staging removed and executable modes preserved.",
      "check": "(cd apps/backend && go test -trimpath -tags fts5 ./internal/plugins ./internal/plugins/pkgtar -run 'Test.*(Install|Extract|Package|Archive|Capped)' -count=1)",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "05-plugin-install-evidence-install-disposition",
      "ac": [
        "AC-PLATFORM-RUNTIME-PROFILING-002.3"
      ],
      "owner": "05-plugin-install-evidence",
      "setup": "Small/large fixed packages and baseline/candidate install paths; foreground event workload.",
      "action": "Run full-install fixture and integrated Linux comparison; retain or reject staging from measured results.",
      "expected": "No foreground or installation regression accepted; no memory-only success.",
      "check": "(cd apps/backend && go test -trimpath -tags fts5,runtimeperf ./internal/plugins -run '^TestRuntimeSpeedComparison05$' -count=1 -v -timeout=7m); follow measurement.md and the Verification commands for the disposition.",
      "surfaces": [],
      "risk": "standard",
      "cadence": "focused"
    }
  ]
}
```

## Verification

From the repository root after implementing the named new fixtures:

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/plugins ./internal/plugins/pkgtar -run 'Test.*(Install|Extract|Package|Archive|Capped)' -count=1)
```

Performance fixtures live in the consumer package and carry the `runtimeperf` build
tag. They do not execute in ordinary or race CI suites. Each fixture implements only
the short consumer protocol in [measurement.md](measurement.md#consumer-measurements);
`-count=1` runs its bounded pairs once. It does not launch the integrated foreground
workload. An internal five-minute cap leaves cleanup room within `-timeout=7m`. Run:

```bash
(cd apps/backend && go test -trimpath -tags fts5,runtimeperf ./internal/plugins -run '^TestRuntimeSpeedComparison05$' -count=1 -v -timeout=7m)
```

For a production candidate, follow the integrated comparison in
[measurement.md](measurement.md#integrated-comparison) once order 06 supplies a runnable command. This host is macOS; the offered Linux runner must be idle and safely isolated.
User approval of the foreground margin is also unresolved. All four optimization
orders remain blocked from final closure until the margin, Linux evidence and
order 06 tooling obligations are satisfied. Local correctness is not a substitute.
Retain all failed and inconclusive runs.

Measure the entire service pipeline, not only readCapped. Streaming staging is the
named candidate; full installation latency and foreground latency are independent
required checks. A slower or inconclusive candidate leaves production unchanged.

## Files likely touched

- `apps/backend/internal/plugins/service_install.go`
- `apps/backend/internal/plugins/service_install_test.go`
- `apps/backend/internal/plugins/runtime_perf_test.go`
- `apps/backend/internal/plugins/pkgtar/pkgtar.go`
- `apps/backend/internal/plugins/pkgtar/pkgtar_test.go`

## Dependencies

Local correctness and fixture work may start independently. Completion follows
order 06 for measurement tooling, plus this order’s own required Linux evidence
and the user-approved margin. Neither the profiling proxy nor the sleep-query
optimization is a prerequisite.

## Risks

Publishing a partially validated plugin or blocking foreground agent delivery on disk I/O.

## Parallelism

`sequential`

## Inputs

[Requirements](../../specs/platform/requirements/runtime-profiling-performance.md),
[design](../../specs/platform/system-design/runtime-profiling-performance.md), and
all source/test/context paths in Scenarios. Proposed new files are intentional.
Update inputs for any additional changed wiring or fixture before verification.

## Resume

```json
{
  "progress": "Added a build-tagged probe for InstallFromURL and a test-only staged-download variant using a local HTTP server, the same in-memory extractor, real publication, a fake runtime, and a fresh service and directory per install. The discovery probe now uses five alternating pairs and a five-minute deadline. No production staging change was made.",
  "files": "apps/backend/internal/plugins/runtime_perf_test.go and this work order.",
  "evidence": "An initial smoke run exposed accumulating fixture state, so those timings were discarded. After isolating each install, three preliminary macOS runs for a synthetic 1 MiB executable measured 30.2-36.9 ms and about 4.76 MB allocated for buffered download, versus 33.8-38.5 ms and about 2.55 MB for staged download only. Both variants verified active status and installed files. A subsequent alternating ten-pair discovery with three installs per variant measured median changes of +0.81% for 2 KiB and +9.12% for 1 MiB staged download. A later five-pair run was highly variable and inconclusive. The focused existing installation and archive regression tests pass. These are local preliminary probes, and extraction still buffers entries; none proves a foreground verdict or the outcome of a complete streaming-extraction candidate.",
  "remaining": "Implement the bounded staging candidate and full paired installation fixture, cover failure cleanup and publication, and run consumer plus integrated foreground comparisons before choosing a disposition.",
  "next": "Create a behavior-preserving staging trial and compare it with the buffered path under the declared protocol."
}
```

## Results

The full-install baseline and test-only staged-download probe run locally. The small timing sample is inconclusive, and the staged probe does not implement streaming extraction. No production optimization or speed conclusion is claimed.
