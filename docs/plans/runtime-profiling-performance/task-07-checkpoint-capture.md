---
id: "07-checkpoint-capture"
specification_version: 1
title: "Make turn checkpoint capture cheaper"
status: in_progress
wave: 2
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-RUNTIME-PROFILING-002
acceptance_criteria:
  - AC-PLATFORM-RUNTIME-PROFILING-002.5
system_design:
  - ../../specs/platform/system-design/runtime-profiling-performance.md
---

# Task 07: Make turn checkpoint capture cheaper

## Summary

Cut time and allocations of per-turn checkpoint capture, the largest agentctl allocation path.

## In scope

Make index-entry parsing and path validation allocation-free with identical accept/reject results. Reuse one index listing only when later index changes cannot affect staged metadata or missing-entry preservation; clearing assume-unchanged changes only the listing flag case, while clearing skip-worktree requires a fresh listing. Size or reuse output buffers within the current output limits.

## Out of scope

Removing safety checks, changing checkpoint content or limits, or skipping capture.

## Acceptance

Table tests compare old and new path decisions, including absolute, `..`, `a/../b`, Windows separators and non-UTF-8 names. Flagged, sparse, gitlink and missing entries produce the same checkpoint tree as the baseline.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agentctl/server/process/turn_checkpoint_capture.go",
    "apps/backend/internal/agentctl/server/process/turn_checkpoint_test.go",
    "apps/backend/internal/agentctl/server/process/turn_checkpoint_runtime_perf_test.go"
  ],
  "scenarios": [
    {
      "id": "07-checkpoint-capture",
      "ac": [
        "AC-PLATFORM-RUNTIME-PROFILING-002.5"
      ],
      "owner": "07-checkpoint-capture",
      "setup": "Table tests compare old and new path decisions, including absolute, `..`, `a/../b`, Windows separators and non-UTF-8 names. Flagged, sparse, gitlink and missing entries produce the same checkpoint tree as the baseline.",
      "action": "Make index-entry parsing and path validation allocation-free with identical accept/reject results. Reuse one index listing only when later index changes cannot affect staged metadata or missing-entry preservation; clearing assume-unchanged changes only the listing flag case, while clearing skip-worktree requires a fresh listing. Size or reuse output buffers within the current output limits.",
      "expected": "Outputs match the baseline; target work improves with no slower foreground result.",
      "check": "(cd apps/backend && go test -trimpath -tags fts5 ./internal/agentctl/server/process -run 'TurnCheckpoint' -count=1)",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    }
  ]
}
```

## Verification

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/agentctl/server/process -run 'TurnCheckpoint' -count=1)
```

Add benchmarks under the `runtimeperf` build tag and follow
[measurement.md](measurement.md). Record baseline and candidate results.

## Files likely touched

- `apps/backend/internal/agentctl/server/process/turn_checkpoint_capture.go`
- `apps/backend/internal/agentctl/server/process/turn_checkpoint_test.go`
- `apps/backend/internal/agentctl/server/process/turn_checkpoint_runtime_perf_test.go`

## Dependencies

Local work can start now; completion requires measured proof, which this change does not provide.

## Risks

A weaker path check lets an index entry escape the checkout; reusing a stale listing changes checkpoint content.

## Parallelism

`sequential`

## Inputs

[Evidence](evidence.md),
[requirements](../../specs/platform/requirements/runtime-profiling-performance.md)
and [design](../../specs/platform/system-design/runtime-profiling-performance.md).

## Resume

```json
{
  "progress": "Implemented an allocation-free metadata field parser with the same Unicode whitespace behavior as strings.Fields, eliminated the candidate-record slice allocation, and added an allocation-free ordinary-path fast path with the original validator retained for unusual paths. A staged index listing is reused when flag refresh leaves it unchanged or clears only assume-unchanged flags, whose case changes do not affect missing-entry preservation; clearing skip-worktree requires a fresh listing; failed or unparseable staged listings fall back to the original path. Index scans now avoid materializing a slice of records.",
  "files": "turn_checkpoint_capture.go, turn_checkpoint_test.go, turn_checkpoint_runtime_perf_test.go and this work order.",
  "evidence": "The first parser version was slower (112-118 ns versus 68-84 ns), so it was replaced with an ASCII fast path. Three local microbenchmark samples measured 63-69 ns and 0 allocations versus 70-72 ns and 2 allocations; this is preliminary, not integrated proof. The full TurnCheckpoint suite passed after the initial parser revision (203.433s) and again after the path and candidate-scan changes (158.594s); metadata, path-containment, candidate-record and size-limit tests also passed separately. A preliminary scan-only benchmark on 10,000 path records measured 86-89 µs with zero allocations against 107-122 µs and 245,760 B in one allocation. Ordinary path validation measured 79-88 ns and zero allocations against 397-407 ns and 128 B; parent-traversal fallback ranges overlapped at 454-519 ns against 417-522 ns. These three-sample microbenchmarks are not end-to-end evidence. Generated and hand-selected path parity cases passed. Focused sparse, unmerged, gitlink and flag regressions passed after the listing change; a ten-pair local 1,000-file private-index probe produced identical trees and a 13.01% median preparation-time reduction. The full checkpoint suite passed on the listing-reuse revision (157.102s). Record-boundary and cancellation tests passed after the later scan change; a 10,000-record local flag-scan probe measured 0.86-0.88 ms with zero allocations versus 0.92-0.98 ms and 245,760 B for a conservative baseline. The full checkpoint suite passed again after that scan change (156.055s). In a follow-up three-run probe, the original listing-reuse candidate was 2.66-4.44% slower for an assume-unchanged entry, so it was adjusted to reuse the equivalent listing after clearing only that flag. Three new local ten-pair probes showed median changes of -8.42% to -15.53% for ordinary entries and -4.82% to -23.15% for assume-unchanged entries; these are exploratory and do not establish non-regression. The full TurnCheckpoint suite passed after the assume-unchanged change (155.660s), including missing-entry equivalence and private-index flag tests. Three additional ten-pair local probes with one skip-worktree entry showed median changes of -6.24% to -23.26%; these are likewise exploratory.",
  "remaining": "Evaluate unusual-path fallback without weakening invariants; record ten-pair consumer and Linux foreground evidence and record the measured proof.",
  "next": "Record the required consumer and foreground proof. Do not mark this order complete without the plan's performance gate."
}
```

## Results

The parser-specific correctness test and preliminary local microbenchmark passed.
The speed observation alone does not establish a foreground non-regression.

