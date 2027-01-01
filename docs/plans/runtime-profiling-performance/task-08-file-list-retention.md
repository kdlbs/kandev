---
id: "08-file-list-retention"
specification_version: 1
title: "Retain less per workspace file list"
status: in_progress
wave: 2
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-RUNTIME-PROFILING-002
acceptance_criteria:
  - AC-PLATFORM-RUNTIME-PROFILING-002.6
system_design:
  - ../../specs/platform/system-design/runtime-profiling-performance.md
---

# Task 08: Retain less per workspace file list

## Summary

Reduce the two file slices and retained `git ls-files` output held by each workspace tracker.

## In scope

Share one immutable slice between `allFiles` and `currentFiles` when no exclusion applies. Store paths so the staged listing with its object headers is not retained. Keep the change only if refresh and search are not slower.

## Out of scope

New cross-session caches, slower refresh cadence and changes to file-list payloads.

## Acceptance

File list, search and recovery-exclusion results match the baseline, including exclusion changes and concurrent reads. Retained bytes and refresh time are measured at 1,000 and 42,000 files.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agentctl/server/process/workspace_files.go",
    "apps/backend/internal/agentctl/server/process/workspace_files_test.go",
    "apps/backend/internal/agentctl/server/process/workspace_recovery_exclusions_test.go",
    "apps/backend/internal/agentctl/server/process/workspace_tracker.go",
    "apps/backend/internal/agentctl/server/process/workspace_files_runtime_perf_test.go"
  ],
  "scenarios": [
    {
      "id": "08-file-list-retention",
      "ac": [
        "AC-PLATFORM-RUNTIME-PROFILING-002.6"
      ],
      "owner": "08-file-list-retention",
      "setup": "File list, search and recovery-exclusion results match the baseline, including exclusion changes and concurrent reads. Retained bytes and refresh time are measured at 1,000 and 42,000 files.",
      "action": "Share one immutable slice between `allFiles` and `currentFiles` when no exclusion applies. Store paths so the staged listing with its object headers is not retained. Keep the change only if refresh and search are not slower.",
      "expected": "Outputs match the baseline; target work improves with no slower foreground result.",
      "check": "(cd apps/backend && go test -trimpath -tags fts5 ./internal/agentctl/server/process -run 'FileList|SearchFile|FileInventory|Exclusion|OwnershipMarker' -count=1)",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    }
  ]
}
```

## Verification

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/agentctl/server/process -run 'FileList|SearchFile|FileInventory|Exclusion|OwnershipMarker' -count=1)
```

Add benchmarks under the `runtimeperf` build tag and follow
[measurement.md](measurement.md). Record baseline and candidate results.

## Files likely touched

- `apps/backend/internal/agentctl/server/process/workspace_files.go`
- `apps/backend/internal/agentctl/server/process/workspace_files_test.go`
- `apps/backend/internal/agentctl/server/process/workspace_recovery_exclusions_test.go`
- `apps/backend/internal/agentctl/server/process/workspace_tracker.go`
- `apps/backend/internal/agentctl/server/process/workspace_files_runtime_perf_test.go`

## Dependencies

Local work can start now; completion requires measured proof, which this change does not provide.

## Risks

Mutating a shared slice corrupts the unfiltered inventory.

## Parallelism

`sequential`

## Inputs

[Evidence](evidence.md),
[requirements](../../specs/platform/requirements/runtime-profiling-performance.md)
and [design](../../specs/platform/system-design/runtime-profiling-performance.md).

## Resume

```json
{
  "progress": "Implemented immutable no-exclusion list sharing while preserving non-nil empty-list behavior. A paths-only packed listing remains test-only because controlled search non-regression has not been established.",
  "files": "workspace_files.go, workspace_recovery_exclusions_test.go, workspace_files_runtime_perf_test.go and this work order.",
  "evidence": "The zero-exclusion allocation test failed on the original code (one allocation) and passed with the change, alongside focused exclusion/search/ownership-marker regressions. Three local no-exclusion microbenchmark samples showed 0 allocations versus one; the baseline copies only and is a conservative lower-bound proxy for the old filter. A final three-sample synthetic staged-inventory benchmark at 42,000 files measured about 2.04-2.22 ms and 6.94 MB per operation for packing versus 2.95-3.17 ms and 13.88 MB for the old parsing algorithm. Focused final race coverage for packed inventory, exclusion changes, ownership markers and submodule filtering passed. An additional ten-pair local discovery using actual isolated Git index listings measured median listing-plus-parse changes of +0.01% at 1,000 files and -3.45% at 42,000 files; this is not the prescribed full refresh/search or foreground verdict. Three repeated ten-pair in-process search probes produced median changes from -1.21% to +0.79% at 1,000 files and -1.97% to +2.92% at 42,000 files, with large individual outliers; they do not establish non-regression. Neither microbenchmark is an end-to-end refresh measurement.",
  "remaining": "Run controlled 1,000/42,000-file refresh/search comparisons of the test-only packing candidate; the local search results are noisy and include possible slowdowns. Order 06 and Linux/selected margin remain required.",
  "next": "Compare refresh/search under real Git listings and promote the test-only packed representation only if the speed gate passes."
}
```

## Results

The no-exclusion fast path has focused functional coverage. Packed inventory is test-only because local search results do not establish non-regression; end-to-end refresh, search, retention and foreground evidence remain unrun.
