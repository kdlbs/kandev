---
id: "04-compression-evidence"
specification_version: 1
title: "Profile compression before selecting a change"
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

# Task 04: Profile compression before selecting a change

## Summary

Measure compression cost and existing pool turnover before proposing a production candidate.

The initial local CPU probe found substantial compression work on a synthetic
large response. A test-only discovery candidate compares `gzip.BestSpeed` with
the current default level over identical JSON responses and simulated fast and
rate-limited client reads. This is not a decision to change production: wire
size, full-response time and foreground evidence can rule it out.

## In scope

Own opt-in HTTP response workloads and discovery measurements. Record small/large JSON, pool misses, GC turnover, wire bytes, CPU, throughput and latency on local and throttled connections. If no avoidable speed cost is found, close with evidence and no change. If a candidate is justified, record the exact bounded change and comparative fixture before altering production code.

## Out of scope

Speculative extra pools, blanket compression disablement and a promised candidate without evidence. Queue changes belong to order 12.

## Acceptance

- Discovery evidence distinguishes compressor creation, compression CPU and network response time.
- Either record justified no-change, or name and test a measured candidate against identical baseline workloads using the strict gate.
- Retained code preserves negotiation, ETags, streaming, panic cleanup and all current gzip regressions.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/common/httpmw/gzip.go",
    "apps/backend/internal/common/httpmw/gzip_test.go",
    "apps/backend/internal/common/httpmw/runtime_perf_test.go",
    "apps/backend/internal/common/httpmw/runtime_perf_network_test.go",
    "docs/plans/runtime-profiling-performance/measurement.md",
    "scripts/runtime-efficiency.py",
    "apps/web/e2e/helpers/runtime-sample.ts",
    "apps/web/e2e/helpers/runtime-efficiency.ts"
  ],
  "scenarios": [
    {
      "id": "04-compression-evidence-compression-discovery",
      "ac": [
        "AC-PLATFORM-RUNTIME-PROFILING-002.3"
      ],
      "owner": "04-compression-evidence",
      "setup": "Current gzip pool, small/large JSON, concurrency, repeated GC and fixed network delay/rate.",
      "action": "Run discovery fixture, attribute cost and record candidate or no-change disposition.",
      "expected": "No invented candidate or performance claim; sufficient discovery samples retained.",
      "check": "(cd apps/backend && go test -trimpath -tags fts5,runtimeperf ./internal/common/httpmw -run '^TestRuntimeSpeedComparison04$' -count=1 -v -timeout=7m); follow measurement.md and the Verification commands for the disposition.",
      "surfaces": [],
      "risk": "standard",
      "cadence": "focused"
    },
    {
      "id": "04-compression-evidence-compression-disposition",
      "ac": [
        "AC-PLATFORM-RUNTIME-PROFILING-002.3"
      ],
      "owner": "04-compression-evidence",
      "setup": "Existing gzip regression cases; candidate fixture only if discovery justifies one.",
      "action": "Run semantic tests; for a proposed change run paired consumer and integrated comparisons.",
      "expected": "Unchanged behavior and passing speed gate for retained code; otherwise retain current code and explain no change.",
      "check": "(cd apps/backend && go test -trimpath -tags fts5,runtimeperf ./internal/common/httpmw -run '^TestRuntimeSpeedComparison04$' -count=1 -v -timeout=7m); follow measurement.md and the Verification commands for the disposition.",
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
(cd apps/backend && go test -trimpath ./internal/common/httpmw -run 'Test(Gzip|ParseAcceptEncoding|AppendVary)' -count=1)
```

Performance fixtures live in the consumer package and carry the `runtimeperf` build
tag. They do not execute in ordinary or race CI suites. Each fixture implements only
the short consumer protocol in [measurement.md](measurement.md#consumer-measurements);
`-count=1` runs its bounded pairs once. It does not launch the integrated foreground
workload. An internal five-minute cap leaves cleanup room within `-timeout=7m`. Run:

```bash
(cd apps/backend && go test -trimpath -tags fts5,runtimeperf ./internal/common/httpmw -run '^TestRuntimeSpeedComparison04$' -count=1 -v -timeout=7m)
```

For a production candidate, follow the integrated comparison in
[measurement.md](measurement.md#integrated-comparison) once order 06 supplies a runnable command. This host is macOS; the offered Linux runner must be idle and safely isolated.
User approval of the foreground margin is also unresolved. All four optimization
orders remain blocked from final closure until the margin, Linux evidence and
order 06 tooling obligations are satisfied. Local correctness is not a substitute.
Retain all failed and inconclusive runs.

If discovery identifies no justified candidate, attach measured current-path costs
and the explicit no-change conclusion; no baseline/candidate timing assertion is
required for a nonexistent change. If a candidate is identified, update this order
with its concrete mechanism and fixture before the trial. A new public contract or
architecture choice requires design review rather than silently broadening scope.

## Files likely touched

- `apps/backend/internal/common/httpmw/gzip.go`
- `apps/backend/internal/common/httpmw/gzip_test.go`
- `apps/backend/internal/common/httpmw/runtime_perf_test.go`
- `apps/backend/internal/common/httpmw/runtime_perf_network_test.go`

## Dependencies

Local correctness and fixture work may start independently. Completion follows
order 06 for measurement tooling, plus this order’s own required Linux evidence
and the user-approved margin. Neither the profiling proxy nor the sleep-query
optimization is a prerequisite.

## Risks

A CPU improvement increasing network tail latency or replacing bounded pooling with excessive retention.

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
  "progress": "Added build-tagged in-memory and HTTP discovery fixtures with response round-trip verification, CPU, allocations, pool-writer creation, GC and wire byte counts. A test-only best-speed compression level is compared against the default. No production compression changes were made.",
  "files": "apps/backend/internal/common/httpmw/runtime_perf_test.go, runtime_perf_network_test.go and this work order.",
  "evidence": "Three preliminary macOS runs: a 465-byte response remained uncompressed for both modes at 0.85-0.98 µs. A highly repetitive 57,361-byte JSON response cost 14-16 µs and 57,361 wire bytes without gzip, versus 112-119 µs and 183 wire bytes with gzip; writer creation was infrequent. A subsequent five-pair HTTP fixture passed locally for small and large synthetic JSON on loopback and simulated 10 Mb/s client reads. For the large response, best-speed had a -26.32% median elapsed change on loopback but +8.80% on the simulated limited link, with 7908 response-body bytes versus 6954 for default. Small-response results were noisy and below the compression threshold. The required gzip correctness filter passed. This is a simulated connection and not an integrated foreground comparison.",
  "remaining": "Additional representative workloads, concurrency, actual network throttling and integrated Linux foreground evidence remain. The test-only best-speed candidate was not promoted because its limited-link trial was slower; no production change has been made.",
  "next": "Complete representative network and foreground evidence if pursuing another candidate; do not promote best-speed based on its local CPU result."
}
```

## Results

Local discovery found that best-speed reduced time on a large loopback response but increased response bytes and slowed the simulated limited-link case. It was not promoted. Actual throttled-network, concurrency and integrated evidence remain incomplete; this work order stays open.
