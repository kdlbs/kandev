---
id: "03-writer"
specification_version: 1
title: "Shorten measured SQLite deletion stalls"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-RUNTIME-EFFICIENCY-001
acceptance_criteria:
  - AC-PLATFORM-RUNTIME-EFFICIENCY-001.3
system_design:
  - ../../specs/platform/system-design/runtime-efficiency.md
---

# Task 03: Shorten measured SQLite deletion stalls

## Summary

Profile deletion using file-backed SQLite with separate reader and writer, foreign keys and production migrations. Time teardown, admission, preparation, cascades and settlement. Scale unrelated child rows from 100 to 100000. Optimize the measured hot query using a justified index or remove redundant work. Record per-table size, WAL growth and insertion overhead.

## In scope

Compare plans and five paired runs on identical copies. With another writer sending messages, cancel before commit, reopen, retry deletion successfully, reopen again and inspect both tasks.

## Out of scope

Live instance mutations, log suppression and changes to other work orders' contracts.

## Acceptance

- Canceled deletion rolls back. Successful deletion preserves retained usage, removes owned rows and leaves messages readable once. Median writer hold falls on the identified case and upgrade preserves existing rows.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/task/repository/sqlite/task.go",
    "apps/backend/internal/task/repository/sqlite/base_migrations.go",
    "apps/backend/internal/task/repository/sqlite/task_delete_pressure_test.go",
    "apps/backend/internal/db/durability_barrier.go",
    "apps/backend/internal/task/repository/sqlite/usage_events_schema_test.go",
    "apps/backend/internal/task/repository/sqlite/subagent_context_test.go"
  ],
  "scenarios": [
    {
      "id": "writer-under-load",
      "ac": [
        "AC-PLATFORM-RUNTIME-EFFICIENCY-001.3"
      ],
      "owner": "03-writer",
      "setup": "Fresh and prior-schema databases with task sessions, transitions, bindings, retained usage and unrelated deliveries.",
      "action": "Compare plans and five paired runs on identical copies. With another writer sending messages, cancel before commit, reopen, retry deletion successfully, reopen again and inspect both tasks.",
      "expected": "Canceled deletion rolls back. Successful deletion preserves retained usage, removes owned rows and leaves messages readable once. Median writer hold falls on the identified case and upgrade preserves existing rows.",
      "check": "TestTaskDeletePressure via Verification commands. A fast delete could lose dependent data. Keep foreign_key_check, plans, row counts, held versus waiting times and commit outcomes. A slow external teardown alone cannot justify an index.",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    }
  ]
}
```

## Verification

For AC-PLATFORM-RUNTIME-EFFICIENCY-001.3, use the scenario above. A fast delete could lose dependent data. Keep foreign_key_check, plans, row counts, held versus waiting times and commit outcomes. A slow external teardown alone cannot justify an index. Run the new regression against the unoptimized path first. Confirm the named test actually runs in each affected package and retain failing and passing evidence.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run 'TestTaskDeletePressure|DeleteTaskWithVacatedStep|ManagedDeletion' ./internal/task/repository/sqlite)
```

## Files likely touched

- `apps/backend/internal/task/repository/sqlite/task.go`
- `apps/backend/internal/task/repository/sqlite/base_migrations.go`
- `apps/backend/internal/task/repository/sqlite/task_delete_pressure_test.go`
- `apps/backend/internal/db/durability_barrier.go`

## Dependencies

None.

## Risks

A fast delete could lose dependent data. Keep foreign_key_check, plans, row counts, held versus waiting times and commit outcomes. A slow external teardown alone cannot justify an index.

## Parallelism

sequential

## Inputs

[Requirement](../../specs/platform/requirements/runtime-efficiency.md) and [design](../../specs/platform/system-design/runtime-efficiency.md). Use the manifest's baseline and expand scenario inputs for any additional changed dependencies.

## Results

Focused checks from Verification ran in combined package groups with verbose output. Earlier red runs and fixture corrections are included in the evidence.

```json
[
  {
    "id": "writer-under-load",
    "attempt": 1,
    "revision": "8999931fd77f + working tree",
    "digest": "d1f6edc05f403fa0a009bb93e8d2d28d2d7b7dbe24e7c18f35652eeba9bf2eb6",
    "observed": "The original plan scanned transitions. In the file-backed fixture at 100000 unrelated rows median cascade plus rollback fell from 12.42 ms to 1.78 ms across five trials per variant. Fresh and replay schema checks passed. The fixture uses the writer to explain deletion and a real turn for the unrelated message. Cancellation, new reader verification and foreign keys passed. This measures a cascade, not end-to-end live deletion.",
    "evidence": [
      "/root/.cache/kdev-control/runs/runtime-efficiency-0372/g35b",
      "/root/.cache/kdev-control/runs/runtime-efficiency-0372/red3",
      "/root/.cache/kdev-control/runs/runtime-efficiency-0372/g3",
      "/root/.cache/kdev-control/runs/runtime-efficiency-0372/g34"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/runtime-efficiency-0372/g35b": "d490b0a5760eb37ac1616341bfee87c9cdcdbda38d2dcfa184d5bb0ab6204c64",
      "/root/.cache/kdev-control/runs/runtime-efficiency-0372/red3": "9a238a9c23ea8fce4d4621600d5544f4348be6946c39953137c8cf009120d6df",
      "/root/.cache/kdev-control/runs/runtime-efficiency-0372/g3": "7aac20800cac8056cb91e8f17eae5159904779a8bc0d5c8730f7ee75fbfa3561",
      "/root/.cache/kdev-control/runs/runtime-efficiency-0372/g34": "a944224021801131c9f8fb65978042f92f00e4cf0d93552d68de87f0a0f78830"
    },
    "verdict": "pass"
  }
]
```
