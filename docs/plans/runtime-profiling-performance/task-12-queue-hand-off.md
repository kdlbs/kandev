---
id: "12-queue-hand-off"
specification_version: 1
title: "Make agent event queues faster and smaller"
status: in_progress
wave: 2
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-RUNTIME-PROFILING-002
acceptance_criteria:
  - AC-PLATFORM-RUNTIME-PROFILING-002.10
system_design:
  - ../../specs/platform/system-design/runtime-profiling-performance.md
---

# Task 12: Make agent event queues faster and smaller

## Summary

Two preallocated event queues hold about 9 MB per session. Experimental replacements have not established a comparable hand-off speed improvement.

## In scope

Investigate pooled stream-event slots while preserving the 4096 limit, ordering, admission accounting and close/cancel behavior. The admission handshake cannot simply be removed: completion may otherwise precede admission and leave pending counts inflated; admission before a blocked send would require cancellation-safe rollback. Separately investigate an on-demand bounded ACP notification queue with unchanged count and byte limits. The ACP sketch is only an idea: there is no fork change or version. Do not adopt either candidate without real-processor measurements showing no slowdown and the required correctness coverage.

## Out of scope

Lower limits, unpooled pointer channels, changed overflow behavior and the bus index.

## Acceptance

Ordering, back-pressure, overflow, shutdown, cancellation and race tests pass. A consumer never retains a pooled event. Benchmarks include bursts, a stalled consumer, several concurrent sessions and retained memory after a burst.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agent/runtime/lifecycle/stream_event_processor.go",
    "apps/backend/internal/agent/runtime/lifecycle/stream_queue_runtime_perf_test.go",
    "apps/backend/go.mod",
    "apps/backend/go.sum"
  ],
  "scenarios": [
    {
      "id": "12-queue-hand-off",
      "ac": [
        "AC-PLATFORM-RUNTIME-PROFILING-002.10"
      ],
      "owner": "12-queue-hand-off",
      "setup": "Ordering, back-pressure, overflow, shutdown, cancellation and race tests pass. A consumer never retains a pooled event. Benchmarks include bursts, a stalled consumer, several concurrent sessions and retained memory after a burst.",
      "action": "Investigate separately a pooled stream-event slot with admission accounting intact and an on-demand bounded ACP queue. Preserve limits, ordering, cancellation, shutdown and overflow semantics; adopt only with real-processor evidence of no slowdown.",
      "expected": "Behavior matches the baseline with no slower foreground result.",
      "check": "(cd apps/backend && go test -trimpath -race -tags fts5 ./internal/agent/runtime/lifecycle ./internal/agentctl/server/adapter/transport/acp -count=1)",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    }
  ]
}
```

## Verification

```bash
(cd apps/backend && go test -trimpath -race -tags fts5 ./internal/agent/runtime/lifecycle ./internal/agentctl/server/adapter/transport/acp -count=1)
```

Add benchmarks under the `runtimeperf` build tag and follow
[measurement.md](measurement.md).

## Files likely touched

- `apps/backend/internal/agent/runtime/lifecycle/stream_event_processor.go`
- `apps/backend/internal/agent/runtime/lifecycle/stream_queue_runtime_perf_test.go`
- `apps/backend/go.mod`
- `apps/backend/go.sum`

## Dependencies

Local work can start now; completion requires measured proof, which this change does not provide.

## Risks

Reusing an event still in use corrupts a transcript. An ACP implementation would require a separately reviewed change in `kdlbs/acp-go-sdk`; none exists yet.

## Parallelism

`sequential`

## Inputs

[Evidence](evidence.md),
[requirements](../../specs/platform/requirements/runtime-profiling-performance.md)
and [design](../../specs/platform/system-design/runtime-profiling-performance.md).

## Results

No production queue change has been made. The original pooled-pointer microbenchmark omitted admission accounting and cancellation, so it cannot establish a speed win. A later standalone pooled-token model retained the handshake but was noisy and did not rule out a slowdown; it did not exercise the real processor, full queue, cancellation or close. The ACP sketch lacks production lifecycle and budget semantics. See [evidence](evidence.md).
