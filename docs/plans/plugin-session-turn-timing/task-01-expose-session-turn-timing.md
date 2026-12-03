---
id: "01-expose-session-turn-timing"
title: "Expose scoped turn timing"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-PLUGINS-SESSION-TURNS-001
acceptance_criteria:
  - AC-PLUGINS-SESSION-TURNS-001.1
  - AC-PLUGINS-SESSION-TURNS-001.2
  - AC-PLUGINS-SESSION-TURNS-001.3
  - AC-PLUGINS-SESSION-TURNS-001.4
  - AC-PLUGINS-SESSION-TURNS-001.5
  - AC-PLUGINS-SESSION-TURNS-001.6
  - AC-PLUGINS-SESSION-TURNS-001.7
system_design:
  - ../../specs/plugins/system-design/session-turn-timing.md
---

# Task 01 — expose scoped turn timing

## Summary

Implement the stored timing read through the existing plugin Host broker.
Use snapshots for pagination and check the current scope on each call.

## In scope

- Add a task service reader and a bounded query for SQLite and PostgreSQL.
- Add `ListSessionTurnsExact`, its dedicated grant, and the optional SDK reader.
- Document the manifest declaration, workspace grant, filters, and paging.
- Document elapsed time semantics and the discovery path for older Hosts.

## Out of scope

- Turn writes, event payload additions, and changes to Windshift.

## Acceptance

- SQLite and PostgreSQL fixtures cover task and session selectors, archived
  history, empty targets, hidden reservations, and timestamp presence.
- The Host denies out-of-scope reads and rejects stale continuations after a
  transfer or grant change. Pages preserve the original timing snapshot.
- An SDK client reads timing over the broker. Discovery distinguishes
  unavailable data and unauthorized access. A legacy Host reports
  `Unimplemented` for the new method.

## Test sequence

1. Use `TestListSessionTurnTimings` as the first red test. Seed two sessions in
   one task and an unrelated session in another workspace. Include an open
   turn, a zero-duration turn, a lifecycle row, and private and visible
   reservations. Reuse the fixture for `TestListSessionTurnTimingsPostgres`.
2. Use `TestSessionTurnHostWire` to pin the missing Host behavior through
   `dialPluginHostOverWire`. Add the protobuf and Go shapes needed to compile
   the test before wiring the reader. Assert that the read returns the four
   timing fields with absent completion preserved. Verify the read changes
   no source state and that existing Host reads still work.
3. Exercise the boundary in `TestSessionTurnHostAuthorization` and
   `TestSessionTurnHostSnapshots`. Cover selector validation, missing grant,
   foreign IDs, replacement and revocation, transfer between pages, and
   cursor reuse with changed scope or filters. Cover an oversized query and a
   narrow time range with a small page size. Start a fresh read after a turn
   completes.
4. Verify discovery in `TestSessionTurnHostAvailability`. Use the SDK round
   trip and optional Host tests to cover transport compatibility.

## Verification

Run from the repository root. Set `KANDEV_TEST_POSTGRES_DSN` to a disposable
PostgreSQL database to execute the PostgreSQL fixture and store conformance.

```bash
make -C pluginsdk proto
(cd apps/backend && go test -trimpath ./internal/task/repository/sqlite -run '^TestListSessionTurnTimings(Postgres)?$' -count=1 -v)
(cd apps/backend && go test -trimpath ./internal/plugins -run '^TestSessionTurnHost(Authorization|Snapshots|Wire|Availability)$' -count=1)
(cd pluginsdk && go test -trimpath ./... -run '^Test(SessionTurns(RoundTrip|OptionalHost)|HostCallContextClassificationCoversHostService)$' -count=1)
make -C apps/backend sqlguard
(cd apps/backend && go test -trimpath -race ./internal/persistence/storeconformance -count=1)
node --test scripts/validate-public-docs.test.mjs
node scripts/validate-public-docs.mjs
```

## Files likely touched

- `apps/backend/internal/task/models/session_turn_timings.go`
- `apps/backend/internal/task/repository/interface.go`
- `apps/backend/internal/task/repository/sqlite/session_turn_timings.go`
- `apps/backend/internal/task/repository/sqlite/session_turn_timings_test.go`
- `apps/backend/internal/task/repository/sqlite/session_turn_timings_postgres_test.go`
- `apps/backend/internal/task/service/service_turns.go`
- `apps/backend/internal/plugins/host_session_turns.go` and `host_session_turns_test.go`
- `apps/backend/internal/plugins/host_exact.go` and `host_exact_queries.go`
- `pluginsdk/session_turns.go`, `session_turns_grpc.go`, and `session_turns_test.go`
- `pluginsdk/host_call_classification.go`
- `pluginsdk/proto/kandev/plugin/v1/plugin.proto` and generated Go bindings
- `docs/public/plugins-authoring.md` and `docs/plans/plugins/GRPC-CONTRACT.md`

## Dependencies

This work order uses the existing task service and plugin broker. It has no
work-order dependencies.

## Risks

- Keep the SQL ownership check on every page, including snapshot cache hits.
- Preserve an absent completion time through storage, gRPC, and the SDK.

## Parallelism

Sequential.

## Inputs

- [Requirement](../../specs/plugins/requirements/session-turn-timing.md).
- [System design](../../specs/plugins/system-design/session-turn-timing.md).
- [Implementation plan](plan.md).

## Results

Implemented the task store projection, service read, Host RPC, dedicated
`host.v2.read:session_turns` grant, capability discovery, and optional
`pluginsdk.HostSessionTurns` reader. SQLite and PostgreSQL fixtures share one
seed and assertion path; the PostgreSQL case skips without
`KANDEV_TEST_POSTGRES_DSN`. Host authorization and snapshot tests cover
selector validation, foreign and missing targets, transfer between pages,
revocation and replacement, oversized results, and normalized time bounds. The
SDK round trip and optional-host tests cover wire presence, absent completions,
and `Unimplemented` on older servers. Authoring and contract documentation
describe the capability, filters, paging, and elapsed-time semantics.

Verification commands from this work order passed, except the PostgreSQL fixture
which skipped. Full package tests for the touched backend packages, the full
backend build, `sqlguard`, store conformance, and public-doc validation also
passed.

Review remediation covers PostgreSQL sub-microsecond bound rounding, context
status preservation through admission and timing-source errors, and a wire test
that proves the session selector reaches the source.
