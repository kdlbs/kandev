---
id: "01-bind-generation-as-text"
specification_version: 1
title: "Bind the recovery generation as text"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-REMOTE-CONTINUITY-005
acceptance_criteria:
  - AC-PLATFORM-REMOTE-CONTINUITY-005.2
system_design:
  - ../../specs/platform/system-design/remote-executor-continuity.md
---

# Task 01: Bind the recovery generation as text

## Summary

Bind the generation floor as decimal text so PostgreSQL accepts the reservation
query. Add the PostgreSQL regression test that the SQLite test cannot replace.

## In scope

- The bound parameter in `ReserveRemoteRecoveryGeneration`.
- One PostgreSQL repository test.

## Out of scope

- SQL, schema, summary projection and UI changes.

## Acceptance

- On PostgreSQL, successive floors 2000, 1000 and 3000 return 2000, 2001 and
  3000.
- The new test fails with the text encoding error before the correction.
- The SQLite clock rollback test still passes.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/task/repository/sqlite/remote_recovery_epoch.go","apps/backend/internal/task/repository/sqlite/remote_recovery_epoch_postgres_test.go","apps/backend/internal/orchestrator/remote_recovery_notification_test.go"],"scenarios":[{"id":"postgres-generation","ac":["AC-PLATFORM-REMOTE-CONTINUITY-005.2"],"owner":"01-bind-generation-as-text","setup":"Isolated PostgreSQL schema with no stored generation","action":"Reserve with floors 2000, 1000 and 3000","expected":"Returns 2000, 2001 and 3000 without an encoding error","check":"remote_recovery_epoch_postgres_test.go / TestPostgresReserveRemoteRecoveryGeneration, not skipped","prerequisites":["KANDEV_TEST_POSTGRES_DSN"],"surfaces":[]},{"id":"sqlite-generation","ac":["AC-PLATFORM-REMOTE-CONTINUITY-005.2"],"owner":"01-bind-generation-as-text","setup":"SQLite repository with no stored generation","action":"Reserve with floor 2000, then with floor 1000","expected":"Returns 2000, then 2001","check":"remote_recovery_notification_test.go / TestRemoteContinuityGenerationSurvivesClockRollback","surfaces":[]}]}
```

## Verification

Set `KANDEV_TEST_POSTGRES_DSN` to a disposable PostgreSQL database first. Run
the PostgreSQL test before the correction and confirm the encoding error. After
the correction, run the full block and confirm that no test skipped.

```bash
: "${KANDEV_TEST_POSTGRES_DSN:?set a disposable PostgreSQL DSN}"
(cd apps/backend && go test -v -count=1 -run '^TestPostgresReserveRemoteRecoveryGeneration$' ./internal/task/repository/sqlite)
(cd apps/backend && go test -v -count=1 -run '^TestRemoteContinuityGenerationSurvivesClockRollback$' ./internal/orchestrator)
(cd apps/backend && go run ./cmd/sqlguard ./internal)
(cd apps/backend && test -z "$(gofmt -l internal/task/repository/sqlite/remote_recovery_epoch.go internal/task/repository/sqlite/remote_recovery_epoch_postgres_test.go)")
git diff --check
```

## Files likely touched

- `apps/backend/internal/task/repository/sqlite/remote_recovery_epoch.go`
- `apps/backend/internal/task/repository/sqlite/remote_recovery_epoch_postgres_test.go`

## Dependencies

None.

## Risks

None beyond the skip risk in the plan.

## Parallelism

`sequential`

## Inputs

- System design: the generation reservation rule in
  `remote-executor-continuity.md`.
- Test pattern: `remote_recovery_owner_cas_postgres_test.go` with
  `testutil.PostgresDSNFromEnv` and `testutil.OpenIsolatedPostgres`.

## Results

Before the correction, the PostgreSQL test failed at floor 2000 with
`unable to encode 0x7d0 into text format for text (OID 25)`. After it, the same
test passed on a disposable PostgreSQL 16 container. The SQLite clock rollback
test, `sqlguard`, `gofmt`, `git diff --check` and `go build ./cmd/kandev` passed.

```json
[{"id": "postgres-generation", "attempt": 1, "revision": "1b4e00dfac3a plus uncommitted declared inputs", "digest": "713743afbf6c71e6b8017e566e5bd85ac488ad773e02ba2ac3efec0e7b97101f", "observed": "PostgreSQL 16 returned 2000, 2001 and 3000; the test ran and did not skip", "evidence": ["/root/.cache/kdev-control/runs/pg-recovery-generation-6154/postgres.log"], "sha256": {"/root/.cache/kdev-control/runs/pg-recovery-generation-6154/postgres.log": "8ad51c3426a3cd35c861e455bb9721d7fba01c32ee93cfc6fbc6bbc0a1b50d73"}, "verdict": "pass"}, {"id": "sqlite-generation", "attempt": 1, "revision": "1b4e00dfac3a plus uncommitted declared inputs", "digest": "713743afbf6c71e6b8017e566e5bd85ac488ad773e02ba2ac3efec0e7b97101f", "observed": "SQLite returned 2000, then 2001", "evidence": ["/root/.cache/kdev-control/runs/pg-recovery-generation-6154/sqlite.log"], "sha256": {"/root/.cache/kdev-control/runs/pg-recovery-generation-6154/sqlite.log": "a4aeb4ca56ff58bf7b6a1c39f8acc62ca93819999fc92706dc5c5ed62e2b92ac"}, "verdict": "pass"}]
```
