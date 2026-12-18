---
id: "01-sqlite-pragmas-and-reader-pool"
title: "SQLite connection-local pragmas and default reader pool"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-SQLITE-READER-POOL-001
  - REQ-PLATFORM-SQLITE-READER-POOL-002
  - REQ-PLATFORM-SQLITE-FILE-HYGIENE-001
acceptance_criteria:
  - AC-PLATFORM-SQLITE-READER-POOL-001.1
  - AC-PLATFORM-SQLITE-READER-POOL-001.2
  - AC-PLATFORM-SQLITE-READER-POOL-001.3
  - AC-PLATFORM-SQLITE-READER-POOL-001.4
  - AC-PLATFORM-SQLITE-READER-POOL-001.5
  - AC-PLATFORM-SQLITE-READER-POOL-002.1
  - AC-PLATFORM-SQLITE-READER-POOL-002.2
  - AC-PLATFORM-SQLITE-READER-POOL-002.3
  - AC-PLATFORM-SQLITE-FILE-HYGIENE-001.3
system_design:
  - ../../specs/platform/system-design/sqlite-reader-pool.md
  - ../../specs/platform/system-design/sqlite-file-hygiene.md
---

# Task 01: SQLite connection-local pragmas and default reader pool

## Summary

Raise the default SQLite read-only pool from 4 to 8 connections, register a
reader-only `ConnectHook` to apply `PRAGMA temp_store = MEMORY` and bounded
`PRAGMA cache_size` on both writer and reader SQLite connections, and remove
unused `_cache=shared` from the single-connection writer DSN. PostgreSQL,
reader default `journal_size_limit`, and all WAL/durability pragmas remain
unchanged.

## In scope

- `apps/backend/internal/db/sqlite.go`:
  - Change `defaultSQLiteReaderConns` from `4` to `8`.
  - Extend `applyWriterPragmas` to set `PRAGMA journal_size_limit = 67108864`,
    `PRAGMA temp_store = MEMORY`, and `PRAGMA cache_size = -32768`.
  - Register `sqliteReaderDriverName = "sqlite3_kandev_reader"` with
    `applyReaderPragmas` setting `PRAGMA temp_store = MEMORY` and
    `PRAGMA cache_size = -16384` (without setting `journal_size_limit` or any
    WAL/durability pragma on readers, matching amended
    `AC-PLATFORM-SQLITE-FILE-HYGIENE-001.3`).
  - Open read-only pools via `sqliteReaderDriverName` in
    `OpenSQLiteReaderWithConns`.
  - Remove `&_cache=shared` from `OpenSQLite`'s writer DSN.
- `apps/backend/internal/common/config/source.go`:
  - Update `sqliteReaderConnsDefault` from `4` to `8`.
- `apps/backend/internal/db/sqlguard/exemptions.json`:
  - Add the `sqlite-catalog` exemption for `applyReaderPragmas`.
- Tests in `apps/backend/internal/db/sqlite_test.go`,
  `apps/backend/internal/common/config/source_test.go`, and
  `apps/backend/internal/persistence/provider_legacy_test.go` covering default 8,
  override bounds `1..64`, writer/reader pragma values across initial and
  `driver.ErrBadConn`-replaced connections, unchanged writer `journal_size_limit`
  and reader default `journal_size_limit`, and unchanged PostgreSQL startup.

## Out of scope

- WAL checkpoint scheduling, `wal_autocheckpoint`, `synchronous`, `mmap_size`,
  `VACUUM`, or any schema migration.
- PostgreSQL pool sizing or connection parameters.
- Health probe intervals or failure classification.

## Acceptance

- Writer connections report `temp_store = 2` (`MEMORY`), `cache_size = -32768`,
  and `journal_size_limit = 67108864` on initial and `driver.ErrBadConn`-replaced
  connections; reader connections report `temp_store = 2`, `cache_size = -16384`,
  and default `journal_size_limit` (`-1`).
- Default SQLite reader pool opens with 8 max open and 8 max idle connections
  when unconfigured, while `database.sqliteReaderConns` /
  `KANDEV_SQLITE_READER_CONNS` (`1..64`) and PostgreSQL driver-scoped
  validation remain unchanged.
- `go run ./cmd/sqlguard ./internal`, `go vet`, and `CGO_ENABLED=0 go build
  ./internal/db/` pass.

## Verification

```bash
(cd apps/backend && go test -tags fts5 ./internal/db -run '^TestSQLite' -count=1 -v)
(cd apps/backend && go test -tags fts5 ./internal/common/config -run '^TestSQLiteReaderConns' -count=1 -v)
(cd apps/backend && go test -tags fts5 ./internal/persistence -run 'Reader' -count=1 -v)
(cd apps/backend && go run ./cmd/sqlguard ./internal)
(cd apps/backend && go vet ./internal/db/... ./internal/common/config/... ./internal/persistence/...)
(cd apps/backend && CGO_ENABLED=0 go build ./internal/db/)
```

## Files likely touched

- `apps/backend/internal/db/sqlite.go`
- `apps/backend/internal/db/sqlite_test.go`
- `apps/backend/internal/db/sqlguard/exemptions.json`
- `apps/backend/internal/common/config/source.go`
- `apps/backend/internal/common/config/source_test.go`
- `apps/backend/internal/persistence/provider_legacy_test.go`

## Dependencies

None.

## Risks

- Worst-case lazily allocated SQLite page cache is ~160 MiB at the default of 8
  readers (`8 × 16 MiB + 32 MiB` writer), and up to ~1.06 GiB (`64 × 16 MiB +
  32 MiB`) when an operator explicitly configures the maximum
  `database.sqliteReaderConns: 64`. Operators on memory-constrained hosts can
  set `database.sqliteReaderConns` lower (`1..4`).

## Parallelism

`parallel-safe`

## Inputs

- `docs/specs/platform/requirements/sqlite-reader-pool.md`
- `docs/specs/platform/system-design/sqlite-reader-pool.md`
- `docs/specs/platform/requirements/sqlite-file-hygiene.md`
- `docs/specs/platform/system-design/sqlite-file-hygiene.md`
- `apps/backend/internal/db/sqlite.go` and `apps/backend/internal/db/sqlite_test.go`

## Results

Implemented in `apps/backend/internal/db/sqlite.go`:

- `defaultSQLiteReaderConns` raised from 4 to 8; `sqliteReaderConnsDefault` and
  the startup catalog default raised from 4 to 8.
- Writer `ConnectHook` sets `journal_size_limit = 67108864`,
  `temp_store = MEMORY`, and `cache_size = -32768` on every new connection.
- New `sqlite3_kandev_reader` driver runs `temp_store = MEMORY` and
  `cache_size = -16384` on every read-only connection. Readers keep SQLite's
  default `journal_size_limit` and set no WAL/durability pragma.
- Removed `_cache=shared` from the single-connection writer DSN.
- No SQL guard exemption is required: the pragmas are package constants and
  `sqlguard` reports zero findings and zero unused exemptions.
- Public configuration documentation now shows the default of eight.

Tests added or updated in `apps/backend/internal/db/sqlite_test.go`,
`apps/backend/internal/common/config/source_test.go`, and
`apps/backend/internal/persistence/provider_legacy_test.go`:
`TestSQLiteWriterAndReaderPerformancePragmas` (initial and
`driver.ErrBadConn`-replaced connections), default reader pool size 8, default
startup resolution 8, PostgreSQL ignoring the SQLite-only setting, and provider
reader-pool wiring.

Verification (from `apps/backend`):

- `go test -trimpath -tags fts5 ./internal/db -run '^TestSQLite' -count=1 -v` — pass.
- `go test -trimpath -tags fts5 ./internal/common/config -run '^TestSQLiteReaderConns' -count=1` — pass.
- `go test -trimpath -tags fts5 ./internal/persistence -run 'Reader' -count=1` — pass.
- `go run ./cmd/sqlguard ./internal` — pass.
- `go vet ./internal/db/... ./internal/common/config/... ./internal/persistence/...` — pass.
- `CGO_ENABLED=0 go build ./internal/db/` — pass.

