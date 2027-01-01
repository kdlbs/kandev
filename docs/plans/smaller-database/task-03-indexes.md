---
id: "03-indexes"
specification_version: 1
title: "Reduce message indexes"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-RETAINED-DETAIL-STORAGE-002
acceptance_criteria:
  - AC-TASKS-RETAINED-DETAIL-STORAGE-002.1
  - AC-TASKS-RETAINED-DETAIL-STORAGE-002.2
system_design:
  - ../../specs/tasks/system-design/retained-detail-storage.md
---

# Task 03: Reduce message indexes

## Summary

Drop two duplicate message indexes and replace four wide ones with partial indexes. Keep every existing lookup backed by an index.

## In scope

- Replacement definitions with new names on both engines, created before the old index is dropped.
- Removal of the analytics copy of the turn index.
- Literal user filters where the partial index needs them.

## Out of scope

- `idx_messages_session_id`, `idx_messages_created_at`, `idx_messages_author_type` and indexes on other tables.

## Acceptance

- Query plans for all changed lookups use an index without a new sort.
- Interrupted and repeated upgrades reach the same schema.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/analytics/repository/sqlite/repository.go",
    "apps/backend/internal/db/dialect/pendingindex.go",
    "apps/backend/internal/db/dialect/promptindex.go",
    "apps/backend/internal/task/repository/repository_indexes_test.go",
    "apps/backend/internal/task/repository/sqlite/base_migrations.go",
    "apps/backend/internal/task/repository/sqlite/base_schema.go",
    "apps/backend/internal/task/repository/sqlite/message.go",
    "apps/backend/internal/task/repository/sqlite/message_clarification_claim_index_test.go",
    "apps/backend/internal/task/repository/sqlite/message_index_footprint_postgres_test.go",
    "apps/backend/internal/task/repository/sqlite/message_index_footprint_test.go",
    "apps/backend/internal/task/repository/sqlite/message_pending_index_postgres_test.go",
    "apps/backend/internal/task/repository/sqlite/message_pending_index_test.go",
    "apps/backend/internal/task/repository/sqlite/message_postgres_test.go",
    "apps/backend/internal/task/repository/sqlite/message_prompt_index.go",
    "apps/backend/internal/task/repository/sqlite/message_test.go",
    "apps/backend/internal/task/repository/sqlite/startup_cost_test.go",
    "apps/backend/internal/task/repository/sqlite/subagent_context_migration_test.go",
    "apps/backend/internal/task/repository/sqlite/subagent_context_postgres_test.go",
    "apps/backend/internal/task/repository/sqlite/subagent_messages.go",
    "apps/backend/internal/task/repository/sqlite/subagent_messages_index_test.go",
    "docs/specs/tasks/system-design/clarification-response-reliability.md"
  ],
  "scenarios": [
    {
      "id": "plans",
      "ac": [
        "AC-TASKS-RETAINED-DETAIL-STORAGE-002.1"
      ],
      "owner": "03-indexes",
      "setup": "Seed sessions with many tool rows, few user rows and pending IDs on SQLite and PostgreSQL.",
      "action": "Explain and run the tool, permission, clarification, turn, user-prompt, agent-page and rowid-page queries, including joins on pending ID.",
      "expected": "Results match the previous schema, and every plan uses an index with no added sort.",
      "check": "TestMessageIndexFootprintPlans and TestMessageIndexFootprintPostgresPlans",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "replay",
      "ac": [
        "AC-TASKS-RETAINED-DETAIL-STORAGE-002.2"
      ],
      "owner": "03-indexes",
      "setup": "Build a database with the previous indexes.",
      "action": "Stop the upgrade between create and drop, start again, then start twice more with the analytics repository.",
      "expected": "The old indexes are gone, the replacements exist once and no start recreates the old ones.",
      "check": "TestMessageIndexFootprintReplay",
      "surfaces": []
    }
  ]
}
```

## Verification

The most likely failure is a planner that ignores a partial index and scans a session. `plans` compares each lookup on both engines.

```bash
cd apps/backend
: "${KANDEV_TEST_POSTGRES_DSN:?set it to a disposable PostgreSQL database}"
go test -trimpath -race ./internal/task/repository/sqlite -run 'Index|Prompt|Pending|Clarification|Migration' -count=1
go test -trimpath -race ./internal/task/repository ./internal/analytics/repository/sqlite ./internal/db/dialect -count=1
go run ./cmd/sqlguard ./internal
```

## Files likely touched

- `apps/backend/internal/analytics/repository/sqlite/repository.go`
- `apps/backend/internal/db/dialect/pendingindex.go`
- `apps/backend/internal/db/dialect/promptindex.go`
- `apps/backend/internal/task/repository/repository_indexes_test.go`
- `apps/backend/internal/task/repository/sqlite/base_migrations.go`
- `apps/backend/internal/task/repository/sqlite/base_schema.go`
- `apps/backend/internal/task/repository/sqlite/message.go`
- `apps/backend/internal/task/repository/sqlite/message_clarification_claim_index_test.go`
- `apps/backend/internal/task/repository/sqlite/message_index_footprint_postgres_test.go`
- `apps/backend/internal/task/repository/sqlite/message_index_footprint_test.go`
- `apps/backend/internal/task/repository/sqlite/message_pending_index_postgres_test.go`
- `apps/backend/internal/task/repository/sqlite/message_pending_index_test.go`
- `apps/backend/internal/task/repository/sqlite/message_postgres_test.go`
- `apps/backend/internal/task/repository/sqlite/message_prompt_index.go`
- `apps/backend/internal/task/repository/sqlite/message_test.go`
- `apps/backend/internal/task/repository/sqlite/startup_cost_test.go`
- `apps/backend/internal/task/repository/sqlite/subagent_context_migration_test.go`
- `apps/backend/internal/task/repository/sqlite/subagent_context_postgres_test.go`
- `apps/backend/internal/task/repository/sqlite/subagent_messages.go`
- `apps/backend/internal/task/repository/sqlite/subagent_messages_index_test.go`
- `docs/specs/tasks/system-design/clarification-response-reliability.md`

## Dependencies

None.

## Risks

- The first start after the upgrade scans the message table for each new index.

## Parallelism

`sequential`

## Inputs

- The linked requirements and the matching design sections.
- The existing tests beside the listed files.

## Results

Implemented as designed. Permission lookups never used the replaced indexes and
are unchanged. Plans for the unedited parent-call and bundle joins match `main`.

- The three commands above pass on SQLite and a disposable PostgreSQL 16, with no skipped PostgreSQL case.
- `TestMessageIndexFootprintReplay` passes on both engines.
- `main` added a full index on `parent_tool_call_id` during this work. It became the fourth partial index.

```json
[
  {
    "id": "plans",
    "attempt": 1,
    "revision": "a5b074fcfdd6",
    "digest": "745253c27c0ad2c743525db7b2af1c23a44152afcc811fa6777c8d5747deaa84",
    "observed": "Every changed lookup used its partial index on SQLite and PostgreSQL.",
    "evidence": [
      "/root/.cache/kdev-control/runs/smaller-database/backend-indexes-diffs.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/smaller-database/backend-indexes-diffs.log": "631c8a8207df5dca76203ea90c59eedd769d17d6baf0c2f613c4c01bee730928"
    },
    "verdict": "pass"
  },
  {
    "id": "replay",
    "attempt": 1,
    "revision": "a5b074fcfdd6",
    "digest": "745253c27c0ad2c743525db7b2af1c23a44152afcc811fa6777c8d5747deaa84",
    "observed": "Legacy indexes were replaced once and stayed absent after later starts on both engines.",
    "evidence": [
      "/root/.cache/kdev-control/runs/smaller-database/backend-indexes-diffs.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/smaller-database/backend-indexes-diffs.log": "631c8a8207df5dca76203ea90c59eedd769d17d6baf0c2f613c4c01bee730928"
    },
    "verdict": "pass"
  }
]
```
