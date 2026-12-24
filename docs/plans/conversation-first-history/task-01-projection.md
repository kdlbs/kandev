---
id: "01-projection"
specification_version: 1
title: Project session history and resolve members
status: in_progress
wave: 2
depends_on: ["00-baseline"]
finishes_after: []
plan: plan.md
requirements:
  - REQ-UI-CONVERSATION-FIRST-001
acceptance_criteria:
  - AC-UI-CONVERSATION-FIRST-001.1
  - AC-UI-CONVERSATION-FIRST-001.2
  - AC-UI-CONVERSATION-FIRST-001.4
  - AC-UI-CONVERSATION-FIRST-001.10
  - AC-UI-CONVERSATION-FIRST-001.11
  - AC-UI-CONVERSATION-FIRST-001.12
  - AC-UI-CONVERSATION-FIRST-001.13
  - AC-UI-CONVERSATION-FIRST-001.14
system_design:
  - ../../specs/ui/system-design/conversation-first-history.md
---

# Task 01: Project session history and resolve members

## Summary

Add an opt-in timeline and bounded member reads without changing the default
message list. Establish parity and measure cold projection before adoption.

## In scope

Implement Reads in the design. Extend the repository read interface and real
adapter with context-bound chunk scans. Use the same projector for WS and
HTTP; leave boot unchanged. Replay Task 00's shared synthetic
fixture keyed by original IDs including equal timestamps, nested tools,
paired shell events, failed operations and two runs separated by prose.
Include a subagent with 300 children and nested ownership. Place setup,
permissions, duplicated resumes/recovery, superseded notices and todo/plan
winners across chunk boundaries. Supply the design's bounded reader context,
user adjacency fact, turn-level coverage and independent fold facts. Implement
incremental active summary updates and release on last subscriber.

## Out of scope

Client activation, migrations, provider writes and output transport.

## Acceptance

1. All page cuts reproduce the reference order, boundaries, counts, pending
   actions and turn coverage. No growing member collection in a summary.
2. Only a valid session/owner/structural epoch returns projected operations, with
   accurate continuation, targeted lookup and no embedded shell output.
3. Appends and status updates meet the live work budget without conflicts.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/backendapp/gateway.go","apps/backend/internal/task/service/service.go","apps/backend/internal/task/service/service_events.go","apps/backend/internal/task/service/timeline_activity.go","apps/backend/internal/task/service/timeline_live.go","apps/backend/internal/task/repository/sqlite/timeline.go",
"apps/backend/internal/task/repository/sqlite/message.go","apps/backend/internal/task/service/service_messages.go","apps/backend/internal/task/service/timeline.go","apps/backend/internal/task/service/timeline_test.go","apps/backend/internal/task/handlers/message_handlers.go","apps/backend/internal/task/handlers/timeline.go","apps/backend/internal/task/handlers/timeline_test.go","apps/backend/internal/task/service/testdata/timeline.json","apps/web/hooks/chat-activity.ts",
"apps/backend/internal/task/repository/interface.go","apps/backend/internal/task/repository/sqlite/message_turn_window.go","apps/backend/internal/task/repository/sqlite/timeline_test.go","apps/backend/internal/task/dto/dto.go","apps/web/hooks/processed-message-filtering.ts","apps/web/hooks/processed-message-filtering.test.ts","apps/web/hooks/use-processed-messages.ts"],"scenarios":[
{"id":"projection","owner":"01-projection","risk":"high","cadence":"early","ac":["AC-UI-CONVERSATION-FIRST-001.1"],"setup":"Seed paired, nested and repeated activity with 3, 300 and 2000 tools","action":"Read latest, before and around with multiple chunk sizes over WS and HTTP; compare raw control","expected":"Same visible order, no split runs or member arrays, unchanged raw list","check":"TestTimelineProjection and BenchmarkTimelineProjection; inspect encoded bytes, query count, allocations and latency","surfaces":[]},
{"id":"scoped-members","owner":"01-projection","risk":"high","cadence":"early","ac":["AC-UI-CONVERSATION-FIRST-001.2","AC-UI-CONVERSATION-FIRST-001.10"],"setup":"Two sessions, a long run and a parent with 300 children including a nested agent","action":"Page both ways across appends and status edits, locate nested and paired IDs, split the run, delete its first member and swap session or cursor","expected":"No conflicts on ordinary updates; structural conflict or missing owner resolves surviving ID; parent summary stays bounded and foreign targets are indistinguishable from absent","check":"TestTimelineMembers through authorized session handlers","surfaces":[]},
{"id":"timeline-cursors","owner":"01-projection","risk":"high","cadence":"early","prerequisites":["SQLite","isolated PostgreSQL via KANDEV_TEST_POSTGRES_DSN"],"ac":["AC-UI-CONVERSATION-FIRST-001.1","AC-UI-CONVERSATION-FIRST-001.2"],"setup":"Identical equal-time and mixed precision rows on both engines","action":"Cross every chunk edge with before, around and member cursors","expected":"No loss, split or duplicate in either engine","check":"TestTimelineCursorSQLite and TestTimelineCursorPostgres, neither skipped","surfaces":[]},
{"id":"facts","owner":"01-projection","ac":["AC-UI-CONVERSATION-FIRST-001.11","AC-UI-CONVERSATION-FIRST-001.12","AC-UI-CONVERSATION-FIRST-001.13","AC-UI-CONVERSATION-FIRST-001.14"],"setup":"Mixed failed and cancelled operations with permission and setup evidence outside the page","action":"Project partial and complete turns and page prompt history","expected":"Both outcomes set, protected work never eligible, pending controls, setup, recovery, todo and prompt adjacency survive without per-member coverage IDs","check":"TestTimelineProjection context and serialized shape assertions","surfaces":[]},
{"id":"live-cost","owner":"01-projection","risk":"high","cadence":"early","ac":["AC-UI-CONVERSATION-FIRST-001.4"],"setup":"Seed 2000 operations and subscribe","action":"Alternate 300 appends and 300 status replacements at 20 events per second for 30 seconds; reconcile then detach","expected":"No steady full scan, at most 4700 source rows classified after seed including terminal reconcile, accumulator released","check":"TestTimelineLiveBudget with deterministic clock and counted repository reads","surfaces":[]}
]}
```

## Verification

Keep Go output and benchmark samples. Verify the generated row order, count
and boundary IDs match the browser seed before comparing costs. Compare against equivalent raw reads
through the same visible boundary on the same database. Include a cancelled
scan and sustained updates; reject per-tool queries or a slower median cold
read than the equivalent raw traversal. Missing isolated PostgreSQL or any
skipped engine blocks this order. Count source rows at the query boundary,
not just rows returned to the client. Verify the 2,300-row final run plus
four classifications per change bound against actual requests.

```bash
test -n "$KANDEV_TEST_POSTGRES_DSN" &&
  (cd apps/backend && go test -trimpath -v ./internal/task/handlers ./internal/task/service ./internal/task/repository/sqlite -run '^TestTimeline' -bench '^BenchmarkTimelineProjection$' -benchmem -count=3)
```

## Files likely touched

`apps/backend/internal/task/{handlers,service}/timeline.go`, handler registration
in `message_handlers.go`, `service_messages.go`, repository interface and
`repository/sqlite/message.go`; include all changed inputs before evidence.

## Dependencies

00-baseline must confirm the intervention before any production change.

## Risks

Reading full metadata for all tools could remove the transfer cost but retain
the CPU bottleneck. Keep rejected session lookups free of member data.

## Parallelism

`sequential`

## Inputs

Design Reads, ADR 0042, `chat-activity.ts`, message turn-window tests.

## Results

The verification command passed three repetitions with an isolated PostgreSQL
16.15 instance and SQLite. A prior raw-around assertion incorrectly expected
older neighbors; it now checks the target and newer neighbors. The browser
fixture and benchmark share the ordered tool recipe, not browser overhead.
Cold SQLite median for 300: 4.65 ms projected vs 5.32 ms raw; for 2,000:
22.85 ms vs 37.01 ms. This is not a browser latency measurement.

Recheck after skipping response construction for undersized source chunks:
all three repetitions passed, including both SQLite and PostgreSQL cursor
tests without skips. Cold SQLite medians were 2.70 vs 3.64 ms (300 tools)
and 17.32 vs 34.37 ms (2,000). The first recheck before that change had a
4.56 vs 4.48 ms median at 300 tools and did not meet the bound.

```json
[
{"id":"projection","attempt":1,"revision":"4852921e10 + working tree","digest":"195185ad6d63096acc7672d53fc976103919718f6226bd2f3edec208501f3a3b","verdict":"pass","observed":"HTTP and WS agree, raw control unchanged; compact medians lower in both benchmark sizes.","evidence":["~/.cache/kdev-control/runs/conversation-first-52LLGmKP/step01-verified.log"],"sha256":{"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/step01-verified.log":"481248230b45ebc1e0615c4a931cd26cd5d80ff07c3ac30b874550ae7ad73b51"}},
{"id":"scoped-members","attempt":1,"revision":"4852921e10 + working tree","digest":"195185ad6d63096acc7672d53fc976103919718f6226bd2f3edec208501f3a3b","verdict":"pass","observed":"Scoped handler checks, append, replacement, loss of first member, around, foreign denial, nested 300-child page and paired operation passed.","evidence":["~/.cache/kdev-control/runs/conversation-first-52LLGmKP/step01-verified.log"],"sha256":{"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/step01-verified.log":"481248230b45ebc1e0615c4a931cd26cd5d80ff07c3ac30b874550ae7ad73b51"}},
{"id":"timeline-cursors","attempt":1,"revision":"4852921e10 + working tree","digest":"195185ad6d63096acc7672d53fc976103919718f6226bd2f3edec208501f3a3b","verdict":"pass","observed":"Both engines passed ordered chunk traversal, scoped detail readback, raw cursor and cancellation checks without skips.","evidence":["~/.cache/kdev-control/runs/conversation-first-52LLGmKP/step01-verified.log"],"sha256":{"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/step01-verified.log":"481248230b45ebc1e0615c4a931cd26cd5d80ff07c3ac30b874550ae7ad73b51"}},
{"id":"facts","attempt":1,"revision":"4852921e10 + working tree","digest":"195185ad6d63096acc7672d53fc976103919718f6226bd2f3edec208501f3a3b","verdict":"pass","observed":"Pending, setup, boot, todo, adjacency, coverage and mixed outcomes tested in service and handler projections.","evidence":["~/.cache/kdev-control/runs/conversation-first-52LLGmKP/step01-verified.log"],"sha256":{"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/step01-verified.log":"481248230b45ebc1e0615c4a931cd26cd5d80ff07c3ac30b874550ae7ad73b51"}},
{"id":"live-cost","attempt":1,"revision":"4852921e10 + working tree","digest":"195185ad6d63096acc7672d53fc976103919718f6226bd2f3edec208501f3a3b","verdict":"pass","observed":"600 committed single-row deltas, revision-only header hits at each sampled refresh, final 2300 operations, detached cache unavailable. Client timing belongs to the next orders.","evidence":["~/.cache/kdev-control/runs/conversation-first-52LLGmKP/step01-verified.log"],"sha256":{"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/step01-verified.log":"481248230b45ebc1e0615c4a931cd26cd5d80ff07c3ac30b874550ae7ad73b51"}},
{"id":"projection","attempt":2,"revision":"4852921e10 + working tree","digest":"c3016482d5965af2905c37e284856e8adb75db4333ea3a7503b41bb766071103","resolution":"Repeat on the current projection after removing discarded window construction.","verdict":"pass","observed":"Projection tests passed; projected median was below raw at 300 and 2000 tools.","evidence":["~/.cache/kdev-control/runs/conversation-first-52LLGmKP/pr-postgres-final.log"],"sha256":{"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/pr-postgres-final.log":"231be872452ef4077ea973f61fb7d66dc7bd1884276ff32bda76a12153397de2"}},
{"id":"scoped-members","attempt":2,"revision":"4852921e10 + working tree","digest":"c3016482d5965af2905c37e284856e8adb75db4333ea3a7503b41bb766071103","resolution":"Repeat handler and service tests on changed inputs.","verdict":"pass","observed":"Scoped member, nested lookup and execution pairing checks passed three times.","evidence":["~/.cache/kdev-control/runs/conversation-first-52LLGmKP/pr-postgres-final.log"],"sha256":{"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/pr-postgres-final.log":"231be872452ef4077ea973f61fb7d66dc7bd1884276ff32bda76a12153397de2"}},
{"id":"timeline-cursors","attempt":2,"revision":"4852921e10 + working tree","digest":"c3016482d5965af2905c37e284856e8adb75db4333ea3a7503b41bb766071103","resolution":"Recheck against both configured engines.","verdict":"pass","observed":"SQLite and isolated PostgreSQL cursor tests passed three times each without skips.","evidence":["~/.cache/kdev-control/runs/conversation-first-52LLGmKP/pr-postgres-final.log"],"sha256":{"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/pr-postgres-final.log":"231be872452ef4077ea973f61fb7d66dc7bd1884276ff32bda76a12153397de2"}},
{"id":"facts","attempt":2,"revision":"4852921e10 + working tree","digest":"c3016482d5965af2905c37e284856e8adb75db4333ea3a7503b41bb766071103","resolution":"Repeat reader fact tests on current inputs.","verdict":"pass","observed":"Reader facts, mixed outcomes and folding coverage passed the focused service suite.","evidence":["~/.cache/kdev-control/runs/conversation-first-52LLGmKP/pr-postgres-final.log"],"sha256":{"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/pr-postgres-final.log":"231be872452ef4077ea973f61fb7d66dc7bd1884276ff32bda76a12153397de2"}},
{"id":"live-cost","attempt":2,"revision":"4852921e10 + working tree","digest":"c3016482d5965af2905c37e284856e8adb75db4333ea3a7503b41bb766071103","resolution":"Repeat 600-event service test on current inputs.","verdict":"pass","observed":"Live budget test passed three times, confirming cached header hits and 2300 final operations.","evidence":["~/.cache/kdev-control/runs/conversation-first-52LLGmKP/pr-postgres-final.log"],"sha256":{"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/pr-postgres-final.log":"231be872452ef4077ea973f61fb7d66dc7bd1884276ff32bda76a12153397de2"}},
{"id":"projection","attempt":3,"revision":"4852921e10 + working tree","digest":"2110fc8a16b9f5faeebfd48b8ffe4f814d88580a04c390145f3322bbd0893bb5","resolution":"Rerun after splitting the projection functions for Go lint.","verdict":"pass","observed":"Passed three times; projected median below raw at 300 and 2000 tools (2.47 vs 3.5 ms, 14.2 vs 33 ms).","evidence":["~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/pg.log"],"sha256":{"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/pg.log":"b6f7fd1c0024d0cd5f4219a724e9eabe522c23cece10704c3497ddedd76d9ebc"}},
{"id":"scoped-members","attempt":3,"revision":"4852921e10 + working tree","digest":"2110fc8a16b9f5faeebfd48b8ffe4f814d88580a04c390145f3322bbd0893bb5","resolution":"Rerun after the lint refactor.","verdict":"pass","observed":"Scoped member, nested lookup and execution pairing checks passed three times.","evidence":["~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/pg.log"],"sha256":{"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/pg.log":"b6f7fd1c0024d0cd5f4219a724e9eabe522c23cece10704c3497ddedd76d9ebc"}},
{"id":"timeline-cursors","attempt":3,"revision":"4852921e10 + working tree","digest":"2110fc8a16b9f5faeebfd48b8ffe4f814d88580a04c390145f3322bbd0893bb5","resolution":"Rerun after the chunk scan was extracted.","verdict":"pass","observed":"SQLite and isolated PostgreSQL cursor tests passed three times without skips.","evidence":["~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/pg.log"],"sha256":{"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/pg.log":"b6f7fd1c0024d0cd5f4219a724e9eabe522c23cece10704c3497ddedd76d9ebc"}},
{"id":"facts","attempt":3,"revision":"4852921e10 + working tree","digest":"2110fc8a16b9f5faeebfd48b8ffe4f814d88580a04c390145f3322bbd0893bb5","resolution":"Rerun after the lint refactor.","verdict":"pass","observed":"Reader facts, mixed outcomes and folding coverage passed.","evidence":["~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/pg.log"],"sha256":{"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/pg.log":"b6f7fd1c0024d0cd5f4219a724e9eabe522c23cece10704c3497ddedd76d9ebc"}},
{"id":"live-cost","attempt":3,"revision":"4852921e10 + working tree","digest":"2110fc8a16b9f5faeebfd48b8ffe4f814d88580a04c390145f3322bbd0893bb5","resolution":"Rerun after the live tail refactor.","verdict":"pass","observed":"Live budget test passed three times.","evidence":["~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/pg.log"],"sha256":{"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/r4/pg.log":"b6f7fd1c0024d0cd5f4219a724e9eabe522c23cece10704c3497ddedd76d9ebc"}}
]
```
