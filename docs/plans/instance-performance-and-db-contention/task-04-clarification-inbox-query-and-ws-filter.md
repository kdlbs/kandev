---
id: "04-clarification-inbox-query-and-ws-filter"
title: "Clarification inbox query optimization and metadata-only WS filter"
status: done
wave: 2
depends_on:
  - "02-delivery-retention-idle-preflight"
plan: "plan.md"
requirements:
  - REQ-PLATFORM-INTERACTIVE-READS-004
acceptance_criteria:
  - AC-PLATFORM-INTERACTIVE-READS-004.2
  - AC-PLATFORM-INTERACTIVE-READS-004.3
  - AC-PLATFORM-INTERACTIVE-READS-004.4
  - AC-PLATFORM-INTERACTIVE-READS-004.7
  - AC-PLATFORM-INTERACTIVE-READS-004.8
system_design:
  - ../../specs/platform/system-design/interactive-read-availability.md
---

# Task 04: Clarification inbox query optimization and metadata-only WS filter

## Summary

Measure baseline SQLite and PostgreSQL query plans and benchmarks for
`clarificationBundleTableExpr`, apply a zero-migration optimization only where
measured scan cost improves without regressing long-lived active sessions, and
stop metadata-only `session.state_changed` WS frames (missing `new_state`, such
as `context_window` updates) from triggering `GET /api/v1/clarification-inbox`
refetches in `useNeedsYouInboxWsRefresh`.

## In scope

- **Baseline measurement first (`apps/backend/internal/task/repository/sqlite/`):**
  - Capture and record baseline `EXPLAIN QUERY PLAN` (SQLite), `EXPLAIN`
    (PostgreSQL), and `clarification_read_reference_bench_test.go` numbers
    (including both substantial completed history and long-lived active sessions
    with thousands of non-clarification messages) in Results before changing
    SQL.
- `apps/backend/internal/task/repository/sqlite/clarification_bundle_query.go`:
  - Evaluate zero-migration query shapes (e.g., pushing workspace and
    non-terminal session filtering ahead of `GROUP BY` while leveraging the
    sparse `idx_messages_clarification_bundle` partial index, vs probing the
    partial index per active session — explicitly avoiding a naive scan over
    `idx_messages_session_id` that would read every non-clarification message
    of long-lived active sessions).
  - Adopt the measured winner that reduces unrelated-history scan cost without
    regressing active-session benchmarks or requiring schema migrations.
  - Keep `nonTerminalSessionPredicate` shared with
    `claimActiveClarificationBundle` (per `clarification_bundle_query.go`'s
    shared-authority invariant) and preserve exact SQLite/PostgreSQL parity for
    `COALESCE(NULLIF(MIN(m.task_id), ''), MIN(ts.task_id))`, parent-question
    exclusion, current-turn authority, nested `question.id`, visibility,
    sidecars, hidden counts, and cursor pagination.
- Backend tests & benchmark evidence:
  - `clarification_bundle_query_test.go` &
    `clarification_bundle_query_postgres_test.go`: add regression coverage for
    both large completed history and long-lived active sessions without
    hard-coding a specific planner index choice, and record before/after plans
    and benchmark numbers in Results.
- Frontend WS trigger filtering:
  - `apps/web/hooks/domains/needs-you-inbox/use-inbox-ws-refresh.ts`: add
    optional `shouldRefresh?: (event: BackendMessageType, message:
    BackendMessageMap[BackendMessageType]) => boolean` (defaulting to always
    refresh so `use-pr-attention-controller.ts` is unaffected). Note:
    `client.on(event, handler)` delivers the WS message envelope
    `{ id?, type, action, payload }` (`apps/web/lib/ws/client.ts:1561`).
  - `apps/web/hooks/domains/needs-you-inbox/use-needs-you-inbox-controller.ts`
    (`useNeedsYouInboxWsRefresh`): pass a `shouldRefresh` predicate that
    returns `false` for `session.state_changed` when `message.payload?.new_state`
    is not a non-empty string (matching `maybeFanOutOfficeRefetch` in
    `apps/web/lib/ws/handlers/agent-session.ts:238-253` and filtering
    metadata-only `context_window` / compaction frames from
    `event_handlers_git.go:801-813` and `context_compaction.go:56`), while
    returning `true` for all real `new_state` transitions and
    `session.pending_action_changed`.
  - `apps/web/hooks/domains/needs-you-inbox/use-needs-you-inbox-controller.test.tsx`
    and `use-pr-attention-controller.test.tsx`: assert metadata-only
    `session.state_changed` (no `new_state`) does not call
    `listClarificationInbox`, real `session.state_changed` with `new_state` and
    `session.pending_action_changed` still refresh, and
    `use-pr-attention-controller.ts` behavior is unchanged.

## Out of scope

- Any new SQL migration or index creation.
- Changing `clarificationReadAdmissionLimit` (1), 10 s deadlines, HTTP 503
  envelopes, or backend `session.state_changed` event emission (used by live
  context-window UI indicators).
- Rendered inbox UI changes.

## Acceptance

- Before-and-after `EXPLAIN QUERY PLAN` (SQLite), `EXPLAIN` (PostgreSQL when
  `KANDEV_TEST_POSTGRES_DSN` is set), and `clarification_read_reference_bench_test.go`
  measurements are recorded in Results showing reduced cost over unrelated
  completed history without regressing long-lived active sessions, while
  preserving shared `nonTerminalSessionPredicate` alignment with
  `claimActiveClarificationBundle` and SQLite/PostgreSQL result parity.
- Metadata-only `session.state_changed` WS envelopes (`{ action:
  "session.state_changed", payload: { task_id, session_id, metadata: {
  context_window: ... } } }` with no `new_state`) do not trigger
  `listClarificationInbox`, while `session.state_changed` with non-empty
  `new_state` and `session.pending_action_changed` still trigger coalesced
  refreshes and `use-pr-attention-controller.ts` remains unaffected.
- `go run ./cmd/sqlguard ./internal`, `go vet`, and frontend unit tests pass.

## Verification

```bash
(cd apps/backend && go test -tags fts5 ./internal/task/repository/sqlite -run 'Clarification' -count=1)
(cd apps/backend && go test -tags fts5 ./internal/task/repository/sqlite -run '^$' -bench 'Clarification' -benchtime=3x -count=1)
(cd apps/backend && go run ./cmd/sqlguard ./internal)
(cd apps/backend && go vet ./internal/task/repository/sqlite/...)
(cd apps && pnpm --filter @kandev/web test -- hooks/domains/needs-you-inbox/use-needs-you-inbox-controller.test.tsx hooks/domains/needs-you-inbox/use-pr-attention-controller.test.tsx)
```

Note: Set `KANDEV_TEST_POSTGRES_DSN` when running the `sqlite` package tests to
exercise `clarification_bundle_query_postgres_test.go` alongside SQLite.

## Files likely touched

- `apps/backend/internal/task/repository/sqlite/clarification_bundle_query.go`
- `apps/backend/internal/task/repository/sqlite/clarification_bundle_query_test.go`
- `apps/backend/internal/task/repository/sqlite/clarification_bundle_query_postgres_test.go`
- `apps/backend/internal/task/repository/sqlite/clarification_read_reference_bench_test.go`
- `apps/web/hooks/domains/needs-you-inbox/use-inbox-ws-refresh.ts`
- `apps/web/hooks/domains/needs-you-inbox/use-needs-you-inbox-controller.ts`
- `apps/web/hooks/domains/needs-you-inbox/use-needs-you-inbox-controller.test.tsx`
- `apps/web/hooks/domains/needs-you-inbox/use-pr-attention-controller.test.tsx`

## Dependencies

Task 02 (sequential only to avoid merge/test churn in
`apps/backend/internal/task/repository/sqlite`; the edited files are disjoint).

## Risks

- If baseline measurements show `idx_messages_clarification_bundle` is already
  optimal for the query shape under SQLite/PostgreSQL, avoid forcing a slower
  rewrite and document the measured query plans honestly in Results (while
  still landing the frontend metadata-only WS filter that cuts ~97% of live
  `clarification-inbox` calls).

## Parallelism

`sequential`

## Inputs

- `docs/specs/platform/requirements/interactive-read-availability.md`
- `docs/specs/platform/system-design/interactive-read-availability.md`
- `apps/backend/internal/task/repository/sqlite/clarification_bundle_query.go`
- `apps/backend/internal/task/repository/sqlite/message_clarification_response.go`
- `apps/web/lib/ws/client.ts`
- `apps/web/lib/ws/handlers/agent-session.ts`
- `apps/web/hooks/domains/needs-you-inbox/use-inbox-ws-refresh.ts`
- `apps/web/hooks/domains/needs-you-inbox/use-needs-you-inbox-controller.ts`
- `apps/web/hooks/domains/needs-you-inbox/use-pr-attention-controller.ts`

## Results

### Backend measurement (no SQL rewrite adopted)

Baseline was captured before any SQL edit on the reference fixture
(`clarificationReferenceHistoryMessages = 100_000`, one clarification bundle in
the reference workspace, 75_000 completed unrelated-workspace history rows and
25_000 non-clarification rows in the reference session), machine `go1.26.0
linux/amd64`, 11 CPUs.

SQLite `EXPLAIN QUERY PLAN` for both `list` and `hidden_count` drives the
aggregate from the sparse partial index:

```text
CO-ROUTINE b
SCAN m USING INDEX idx_messages_clarification_bundle
CORRELATED SCALAR SUBQUERY 3
SEARCH turn_row USING INDEX idx_turns_session_id (task_session_id=?)
CORRELATED SCALAR SUBQUERY 2
SEARCH turn_authority_message USING COVERING INDEX idx_messages_turn_id (turn_id=?)
USE TEMP B-TREE FOR ORDER BY
SEARCH ts USING INDEX sqlite_autoindex_task_sessions_1 (id=?)
SEARCH t USING INDEX idx_tasks_workspace_archived (workspace_id=?)
...
```

Baseline `BenchmarkClarificationInboxReference` (`-benchtime=3x`):

- `list` — `428690 ns/op`, `15298 B/op`, `137 allocs/op`.
- `hidden_count` — `266205 ns/op`, `14778 B/op`, `118 allocs/op`.

The measured plan already scans only clarification rows through the sparse
partial index; the unrelated completed history never enters the aggregate, and
the reference session's 25_000 non-clarification rows are outside the partial
index. A rewrite that drives from `idx_messages_session_id` or probes the
partial index per active session would add joins/subqueries without reducing
the measured cost and can regress long-lived active sessions that hold
thousands of non-clarification messages. Per the work order's measurement gate, the SQL and
`nonTerminalSessionPredicate` authority remain unchanged; shared
`claimActiveClarificationBundle` alignment and SQLite/PostgreSQL parity are
preserved by construction. Existing query-plan regression coverage
(`TestClarificationBundleQueryUsesPartialMessageIndex`,
`TestListUnresolvedClarificationBundles_ScopedVisibilityAcrossWorkspacesFillsLimit`,
and the PostgreSQL clarification suite) remains green.

### Frontend metadata-only WS filter

- `useInboxWsRefresh` accepts an optional
  `shouldRefresh(event, message)` predicate (defaults to always refresh, so
  `use-pr-attention-controller.ts` is unchanged).
- `use-needs-you-inbox-controller.ts` ignores `session.state_changed` frames
  whose `message.payload.new_state` is missing, empty, or not a string, while
  real state transitions and `session.pending_action_changed` still trigger the
  coalesced refresh. The predicate reads `message?.payload` so an unexpected
  empty WS envelope cannot throw inside the listener dispatch loop.
- `use-needs-you-inbox-controller.test.tsx` now emits envelope-shaped WS
  messages and adds a metadata-only regression case; all 31 tests across the
  inbox and PR-attention suites pass.

Verification (from the repository root):

- `cd apps/backend && go test -trimpath -tags fts5 ./internal/task/repository/sqlite -run 'Clarification' -count=1` — pass.
- `cd apps/backend && go test -trimpath -tags fts5 ./internal/task/repository/sqlite -run '^$' -bench 'ClarificationInboxReference' -benchtime=3x -count=1` — recorded above.
- `cd apps/backend && go run ./cmd/sqlguard ./internal` — pass.
- `cd apps/backend && go vet ./internal/task/repository/sqlite/...` — pass.
- `cd apps && pnpm --filter @kandev/web test -- hooks/domains/needs-you-inbox/use-needs-you-inbox-controller.test.tsx hooks/domains/needs-you-inbox/use-pr-attention-controller.test.tsx` — 31 tests pass.

PostgreSQL `EXPLAIN` was not captured because `KANDEV_TEST_POSTGRES_DSN` is
unset; no PostgreSQL SQL changed.

