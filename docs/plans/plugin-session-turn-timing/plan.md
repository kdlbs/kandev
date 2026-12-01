---
created: 2026-11-30
status: complete
requirements:
  - REQ-PLUGINS-SESSION-TURNS-001
system_design:
  - ../../specs/plugins/system-design/session-turn-timing.md
legacy_specs: []
---

# Implementation plan for plugin session turn timing

## Overview

Expose retained agent turn timestamps to an authorized backend plugin. Deliver
the task store, Host RPC, and optional SDK reader in one verifiable work order.
[Kandev issue #5599](https://github.com/kdlbs/kandev/issues/5599).

## Investigation

The source review used `e675fc1ee4af`, the head of `main` at triage. Kandev
already writes start and completion times to `task_session_turns`.
`ListTurnsBySession` reads the history in the task store. The plugin Host
offers session summaries, and its public service descriptor has no method
that lists turn timestamps. This missing contract is the cause of the issue.

A source-level reproduction is to start and settle an agent turn, then inspect
the task store and the Host API descriptor. The turn exists in storage and
there is no Host method that returns it. An SDK-to-Host test is the main
regression test because a repository-only test would miss this gap.

The existing turn resolution, task transfer, Host authorization, snapshot,
and SDK transport tests passed. An in-memory SQLite query check exercised both
selectors, empty and invisible targets, open and settled turns, and transfer.
It used the current session and turn table definitions. PostgreSQL verification
is part of the work order.

## Scope

### In scope

- A bounded read by workspace and either task or session.
- A per-workspace capability, capability discovery, and an optional SDK reader.
- Authoring documentation and validation over the broker connection.

### Out of scope

- Timing on `session.turn_finished` and changes to the turn lifecycle.
- Windshift configuration, worklog calculation, and writes to external services.
- Schema migrations and historical backfills.

## Technical approach

Start with the task service projection and test both selector paths. Join scope
and timing in the same store statement. Reuse the turn history predicates.
Add the protobuf and SDK extension, then wire it through the Host snapshot and
approval helpers. Finish with the SDK-to-Host check and authoring documentation.
[System design](../../specs/plugins/system-design/session-turn-timing.md).

## Tests

Criterion suffixes refer to `AC-PLUGINS-SESSION-TURNS-001`.

| Criteria | Verification |
| --- | --- |
| .1–.3 | `session_turn_timings_test.go` and `session_turn_timings_postgres_test.go`: `TestListSessionTurnTimings` and `TestListSessionTurnTimingsPostgres` |
| .4 | `host_session_turns_test.go`: `TestSessionTurnHostAuthorization` and `TestSessionTurnHostSnapshots` |
| .5 | `host_session_turns_test.go`: `TestSessionTurnHostSnapshots` |
| .2, .6, .7 | `host_session_turns_test.go`: `TestSessionTurnHostWire` and `TestSessionTurnHostAvailability` |
| .7 | `session_turns_test.go`: `TestSessionTurnsRoundTrip` and `TestSessionTurnsOptionalHost` |

## Work orders

- [x] [Task 01 — expose scoped turn timing](task-01-expose-session-turn-timing.md)

## Verification results

All work-order checks passed on the implementation branch except the PostgreSQL
fixture, which skipped because `KANDEV_TEST_POSTGRES_DSN` is unset in this
environment. SQLite coverage exercises the same fixture and assertions.

- `make -C pluginsdk proto` regenerated the Host bindings.
- `go test -trimpath ./internal/task/repository/sqlite -run '^TestListSessionTurnTimings(Postgres)?$' -count=1` passed; the Postgres case skipped.
- `go test -trimpath ./internal/plugins -run '^TestSessionTurnHost(Authorization|Snapshots|Wire|Availability)$' -count=1` passed.
- `go test -trimpath ./... -run '^Test(SessionTurns(RoundTrip|OptionalHost)|HostCallContextClassificationCoversHostService)$' -count=1` in `pluginsdk` passed.
- `make -C apps/backend sqlguard` passed.
- `go test -trimpath -race ./internal/persistence/storeconformance -count=1` passed.
- `node --test scripts/validate-public-docs.test.mjs` and
  `node scripts/validate-public-docs.mjs` passed; specification validation and
  linting also passed.
- Full package tests for `internal/plugins`, `internal/task/service`,
  `internal/task/repository/sqlite`, and `internal/task/handlers` passed, as did
  the full backend build, all backend test-package compilation, and
  `bash scripts/lint-go-changed`.

Review remediation adds PostgreSQL-safe sub-microsecond bound rounding while
keeping SQLite precision and the original normalized filter in the snapshot
identity. The shared fixture now exercises both bounds one nanosecond after a
stored microsecond. Host admission and timing-source paths preserve raw and
wrapped `Canceled` and `DeadlineExceeded` statuses while other storage failures
remain bounded `Unavailable` results. The wire test now proves the session
selector reaches the source and returns only that session's rows.

## Risks

- The old workspace must lose access to a cached page after a task transfer.
- Hosts with no timing method need an explicit unsupported result for consumers.
- The stored duration includes pauses that occur within an open turn.
  Windshift can use these timestamps to omit gaps between turns.
  [Windshift issue #5](https://github.com/escendit/kandev-plugin-windshift/issues/5).
