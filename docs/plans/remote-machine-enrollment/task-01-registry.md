---
id: "01-registry"
title: "Link and machine registry"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-MACHINE-ENROLL-001
  - REQ-EXECUTORS-MACHINE-ENROLL-004
  - REQ-EXECUTORS-MACHINE-ENROLL-007
acceptance_criteria:
  - AC-EXECUTORS-MACHINE-ENROLL-001.1
  - AC-EXECUTORS-MACHINE-ENROLL-001.2
  - AC-EXECUTORS-MACHINE-ENROLL-001.4
  - AC-EXECUTORS-MACHINE-ENROLL-001.6
  - AC-EXECUTORS-MACHINE-ENROLL-004.1
  - AC-EXECUTORS-MACHINE-ENROLL-004.2
  - AC-EXECUTORS-MACHINE-ENROLL-004.3
  - AC-EXECUTORS-MACHINE-ENROLL-004.6
  - AC-EXECUTORS-MACHINE-ENROLL-007.4
system_design:
  - ../../specs/executors/system-design/remote-machine-enrollment.md
---

# Task 01: Link and machine registry

## Summary

Add the `features.remoteMachines` flag and the `internal/remotemachines`
package with its store and admin API. Administrators can create, list, and close
links, and can approve, deny, revoke, and dismiss machine rows. Decisions and
closures serialize on the link row.

## In scope

- Flag wiring in `profiles.yaml` (prod off; dev and e2e on, as approved by the
  user), `FeaturesConfig.RemoteMachines`, the runtime-flag registry and config
  binding, and the frontend features type.
- The `remote_machine_links` and `remote_machines` schemas, with descriptors in
  `requiredstores` and `storeconformance`.
- The admin routes from the design's admin API table, guarded by
  `org.config.manage`.
- Code and secret generation, `sha256` secret storage, address validation, and
  the derived machine `state`.
- Decision transactions that lock the link row first.

## Out of scope

- Claims, bootstrap, helper downloads (Task 02), connections and presence
  (Task 03), and the UI (Task 05). Seed machine rows directly in tests.

## Acceptance

- The create response returns the secret and command once. A retry with the same
  `request_id` returns the same link without the secret.
- `TestApproveRacesLinkClose` runs 200 concurrent approve and close pairs on
  SQLite and PostgreSQL and asserts exactly one committed outcome for each pair.
- With the flag off, every new route returns 404.

## Verification

```bash
(cd apps/backend && go test -trimpath -race ./internal/remotemachines/... ./internal/runtimeflags/... ./internal/persistence/requiredstores/... ./internal/backendapp/... -run 'Remote|Flag|Registry|Required' -count=1)
(cd apps/backend && go test -trimpath -race ./internal/persistence/storeconformance -count=1)
(cd apps/backend && go run ./cmd/sqlguard ./internal)
(cd apps/backend && KANDEV_TEST_POSTGRES_DSN="${KANDEV_TEST_POSTGRES_DSN:?}" go test -trimpath ./internal/remotemachines/... -run Postgres -count=1)
```

## Files likely touched

- `profiles.yaml`
- `apps/backend/internal/common/config/config.go`
- `apps/backend/internal/runtimeflags/registry.go`, `config.go`
- `apps/backend/internal/remotemachines/{store,service,handlers,address,models}.go` and tests
- `apps/backend/internal/backendapp/remote_machines.go`, route registration
- `apps/backend/internal/persistence/requiredstores/catalog.go`, `storeconformance/`
- `apps/web/lib/state/slices/features/types.ts`

## Dependencies

None.

## Risks

- PostgreSQL READ COMMITTED needs the link-row update before the machine update.
  If the statements are reversed, the race becomes possible again.
- The flag completeness tests require exact key parity across the profile,
  backend, and frontend.

## Parallelism

`sequential`

## Inputs

- Design sections: Data and contracts, Decisions and link closure, Persistence,
  Feature flag.
- Patterns: `internal/sshconnections/service.go` `authorize`, and the
  `features.sshConnectionManager` wiring.

## Results

Done on 2026-12-14.

- `go test -trimpath -race ./internal/remotemachines/... ./internal/runtimeflags/... ./internal/persistence/requiredstores/... ./internal/backendapp/... -run 'Remote|Flag|Registry|Required' -count=1`: ok.
- `go test -trimpath -race ./internal/persistence/storeconformance -count=1` with `KANDEV_TEST_POSTGRES_DSN` set: ok (SQLite and pgx, including `remote-machines`).
- `go run ./cmd/sqlguard ./internal`: exit 0.
- `go test -trimpath ./internal/remotemachines/... -run Postgres -count=1`: `TestPostgresApproveRacesLinkClose` and `TestPostgresConcurrentClaims` pass against a scratch PostgreSQL.
- Deviations: links carry `org_id`, and listing and creation are scoped to the caller's organization. The store is listed in the `v0.93.0` upgrade fixture's `known_missing_required_stores`, and the repositories sweep counts rose from 20 to 21.
