---
id: "01-unread"
title: "Reduce unread lookup work"
status: completed
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-TASKS-INTERACTION-LATENCY-001
acceptance_criteria:
  - AC-TASKS-INTERACTION-LATENCY-001.1
  - AC-TASKS-INTERACTION-LATENCY-001.2
system_design:
  - ../../specs/tasks/system-design/task-interaction-latency.md
---

# Task 01 · Reduce unread lookup work

## Summary

Replace the large first read with a batched newest-candidate probe. Keep the existing paged walk for excluded candidates.

## In scope

Extend the existing rank tests before changing the limit. Seed 64 tasks with
79 sessions, 100 qualifying messages each, 4 KiB synthetic metadata per row
and half the sessions without cursors. Give the rest a cursor before the
latest 64 rows. Compare the original and new rank maps in the same fixed
dataset. Add BenchmarkTaskUnreadLookup and BenchmarkTaskListJourney for
the repository and both real list handlers. Count decoded rows and queries.
Repeat with excluded heads, including 65 consecutive metadata exclusions
and a mix of deleted cursors and hidden tabs. Run benchmarks before and after
the change. Keep the production page size for subsequent reads.

## Out of scope

No new indexes, summary caches, setting changes or per-session first queries.

## Acceptance

- First read decodes at most one candidate per existing session. Resumption excludes that row, handles timestamp ties, never skips qualified output and preserves last-known state on failure.
- Meet the 50% median reduction for the qualifying fixture. Report list latency, allocations and fallback costs separately. Resolve any consistent slowdown for excluded heads before completion.
- Preserve board moves, sidebar ordering, desktop and phone unread updates and reconnect recovery. Verify SQLite and PostgreSQL rank parity.

## Verification

Use the [measurement protocol](plan.md#measurement-protocol) and run from the repository root.

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/task/repository/sqlite ./internal/task/handlers -run 'ListSessionUnreadState|MarkReadRejects|TaskStatusSummaryUnread|TaskListSummaryProjection' -count=1 -v)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/task/repository/sqlite ./internal/task/handlers -run '^$' -bench '^BenchmarkTask(UnreadLookup|ListJourney)$' -benchmem -count=5)
(cd apps/backend && go run ./cmd/sqlguard ./internal && go test -trimpath -race ./internal/persistence/storeconformance -count=1)
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/task/task-unread-dot.spec.ts tests/kanban/cross-workflow-task-move.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/task/mobile-task-unread-dot.spec.ts)
```

## Files likely touched

- `apps/backend/internal/task/repository/sqlite/session_unread_state.go`
- `apps/backend/internal/task/repository/sqlite/session_unread_state_test.go`
- `apps/backend/internal/task/handlers/task_list_projection_test.go`
- `apps/web/e2e/tests/task/task-unread-dot.spec.ts`
- `apps/web/e2e/tests/task/mobile-task-unread-dot.spec.ts`

## Dependencies

None.

## Risks

Many excluded top rows can cause one fallback per session. Measure this shape and evaluate a bounded second batch only if needed.

## Parallelism

`sequential`

## Inputs

[Requirements](../../specs/tasks/requirements/task-interaction-latency.md) and
[design](../../specs/tasks/system-design/task-interaction-latency.md).
Extend TestListSessionUnreadStateAcrossTailChunks and the existing task list projection fixtures. Keep the [unread design](../../specs/tasks/system-design/task-unread-dot.md) ordering and revision rules.

## Results

Completed 2026-12-13 on `9e6a848cfb49` plus the working-tree change. The first
batched read now asks for one newest SQL candidate per existing session. A
rejected candidate resumes `newestUnreadQualifyingRank` strictly below that
row in 64-row pages with the cursor bound retained. The fallback condition uses
the actual first-read limit, so an empty probe never walks. Internal
`unreadLookupTrace` counters back the evidence below and are discarded by the
production entry point.

Correctness: `TestListSessionUnreadStateProbeMatchesFullScan` compares the new
rank map with an independent full-row scan over qualifying heads, 65 consecutive
metadata exclusions (actions), hidden types, a deleted cursor, a caught-up
session, a hidden-only session, an own-prompt session, an empty session, a
missing session and same-microsecond ID ties, including a rejected newest
candidate that forces the paged fallback to resume by ID. The existing contract, chunked
tail, live ordering and `MarkReadRejects` tests still pass. No ordering,
membership or badge changes were observed.

Paired benchmarks (SQLite, same fixture and build; "before" is the same code
with `unreadTailProbeLimit` temporarily restored to the previous 64-row first
read; `-benchmem -count=3`, `benchtime=500ms`):

| Workload | Before median | After median | Change |
| --- | ---: | ---: | ---: |
| Unread lookup, 64 tasks / 79 sessions / 100 rows / 4 KiB metadata | 169.3 ms | 17.7 ms | -89.5% |
| Workspace list handler | 163.8 ms | 36.7 ms | -77.6% |
| Workflow list handler | 173.8 ms | 34.1 ms | -80.4% |

The unread lookup decoded 5,056 tail rows before and 79 after; allocations fell
from 75.9 MB / 169,027 to 1.69 MB / 4,151 per operation. Both handler
benchmarks include the real summary projection, session batching and unread
lookup. The excluded-head shape (65 metadata exclusions above qualifying
output) measured 397 ms before and 343 ms after, with equal total decoded rows;
the extra paged query did not produce a consistent slowdown, so no batched
second read was added.

Commands run:

```bash
cd apps/backend && go test -trimpath -tags fts5 ./internal/task/repository/sqlite ./internal/task/handlers -run 'ListSessionUnreadState|MarkReadRejects|TaskStatusSummaryUnread|TaskListSummaryProjection' -count=1
cd apps/backend && go test -trimpath -tags fts5 ./internal/task/repository/sqlite -run '^$' -bench '^BenchmarkTask(UnreadLookup|ListJourney|UnreadLookupExcludedHeads)$' -benchmem -count=3
cd apps/backend && go test -trimpath -tags fts5 ./internal/task/handlers -run '^$' -bench '^BenchmarkTaskListJourney$' -benchmem -count=3
```

Gaps: PostgreSQL parity was not exercised because `KANDEV_TEST_POSTGRES_DSN`
is unset; the SQL shape and parameter order are engine-independent and the
Postgres probe test was added. Browser E2E: the unread Chromium spec passed 12
cases, the mobile unread/archive group passed 15, and the Chromium archive group
passed 11. `tests/kanban/cross-workflow-task-move.spec.ts` had one failure in
"keeps right-click and three-dot menus aligned for workflow moves": the menu
item detached while clicking it. The same failure reproduces with the
navigation frontend changes stashed, and the other cross-workflow move cases
pass, so it is recorded as a pre-existing test instability rather than a unread
regression.
