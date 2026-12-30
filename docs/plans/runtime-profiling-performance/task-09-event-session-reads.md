---
id: "09-event-session-reads"
specification_version: 1
title: "Decode less session JSON on turn events"
status: in_progress
wave: 2
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-RUNTIME-PROFILING-002
acceptance_criteria:
  - AC-PLATFORM-RUNTIME-PROFILING-002.7
system_design:
  - ../../specs/platform/system-design/runtime-profiling-performance.md
---

# Task 09: Decode less session JSON on turn events

## Summary

Stop hydrating full session snapshots on turn and stream events that read only a few fields.

## In scope

Inventory the `GetTaskSession` callers reached by turn and stream events, with fields used, before editing. Add narrow typed reads where a caller needs no snapshot, and pass one loaded value through a single operation.

## Out of scope

Caches across events, partial `TaskSession` values passed to general consumers, and relaxed compare-and-set or ownership checks.

## Acceptance

A recorded read inventory; turn start, completion, review-state and delivery convergence outcomes match the baseline; decode counts and bytes per turn drop.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "docs/plans/runtime-profiling-performance/event-read-inventory.md",
    "apps/backend/internal/orchestrator/event_handlers_streaming.go",
    "apps/backend/internal/orchestrator/event_handlers_agent.go",
    "apps/backend/internal/task/service/service_turns.go",
    "apps/backend/internal/task/repository/sqlite/session.go"
  ],
  "scenarios": [
    {
      "id": "09-event-session-reads",
      "ac": [
        "AC-PLATFORM-RUNTIME-PROFILING-002.7"
      ],
      "owner": "09-event-session-reads",
      "setup": "A recorded read inventory; turn start, completion, review-state and delivery convergence outcomes match the baseline; decode counts and bytes per turn drop.",
      "action": "Inventory the `GetTaskSession` callers reached by turn and stream events, with fields used, before editing. Add narrow typed reads where a caller needs no snapshot, and pass one loaded value through a single operation.",
      "expected": "Outputs match the baseline; target work improves with no slower foreground result.",
      "check": "(cd apps/backend && go test -trimpath -tags fts5 ./internal/orchestrator ./internal/task/service ./internal/task/repository/sqlite -count=1)",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    }
  ]
}
```

## Verification

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/orchestrator ./internal/task/service ./internal/task/repository/sqlite -count=1)
```

Add benchmarks under the `runtimeperf` build tag and follow
[measurement.md](measurement.md). Record baseline and candidate results.

## Files likely touched

- `docs/plans/runtime-profiling-performance/event-read-inventory.md`

- `apps/backend/internal/orchestrator/event_handlers_streaming.go`
- `apps/backend/internal/orchestrator/event_handlers_agent.go`
- `apps/backend/internal/task/service/service_turns.go`
- `apps/backend/internal/task/repository/sqlite/session.go`

## Dependencies

Local work can start now; completion requires measured proof, which this change does not provide.

## Risks

A stale or missing field settles or restarts the wrong turn.

## Parallelism

`sequential`

## Inputs

[Evidence](evidence.md),
[requirements](../../specs/platform/requirements/runtime-profiling-performance.md)
and [design](../../specs/platform/system-design/runtime-profiling-performance.md).

## Resume

```json
{
  "progress": "Started the required read inventory and generated an explicitly incomplete mechanical call-site index; no event-path production changes have been made.",
  "files": "event_handlers_streaming.go and service_turns.go inspected; event-read-inventory.md contains a draft call-site index; this work order records partial findings.",
  "evidence": "persistNativeCodexTurnID reads AgentProfileSnapshot.agent_name; backgroundCompletionActivityValue reads State and falls back to generating on read errors; writeTaskReviewState reads State while holding the task runtime guard; loadCompleteEventSession shares the full session across completion operations; createTurn reads TaskID, ExecutionProfileID, RouteGeneration and runtime metadata under workspace-source locking.",
  "remaining": "Inventory the remaining event, start, completion and delivery reads and their failure semantics before choosing typed projections. Preserve error and ownership behavior, then implement and measure the candidates.",
  "next": "Continue the inventory and add parity tests before changing any event path."
}
```

## Results

Partial inventory only; no event-path optimization is claimed.
