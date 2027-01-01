---
status: current
system: platform
updated: 2026-12-08
requirements:
  - REQ-PLATFORM-SQLITE-READER-POOL-001
  - REQ-PLATFORM-SQLITE-READER-POOL-002
---

# SQLite Reader Pool System Design

## Purpose and boundaries

Platform owns the shared SQLite persistence factory in `internal/db` and the
stable startup configuration catalog in `internal/common/config`. This design
defines the SQLite read-only pool sizing input, raises the shipped default from
four to eight readers, and applies safe connection-local memory pragmas
(`temp_store`, `cache_size`) to SQLite writer and reader connections. It does
not change the single-connection writer pool, WAL durability pragmas,
`journal_size_limit`, or the required-store health probe.

The [required-store contract](postgres-domain-store-parity.md#runtime-health)
and the
[SQLite writer-admission decision](../../../decisions/2026-10-05-sqlite-writer-transaction-admission.md)
remain authoritative. The [SQLite file hygiene design](sqlite-file-hygiene.md)
continues to own the WAL bound and boot staging cleanup.

## Requirement mapping

| Requirement | Design sections |
| --- | --- |
| `REQ-PLATFORM-SQLITE-READER-POOL-001` | Configuration ownership; Factory contract; Failure boundaries; PostgreSQL |
| `REQ-PLATFORM-SQLITE-READER-POOL-002` | Factory contract; Connection-local pragmas; PostgreSQL |

## Configuration ownership

`database.sqliteReaderConns` is a stable operator setting with the compatible
environment alias `KANDEV_SQLITE_READER_CONNS`. It follows the existing startup
catalog and validation conventions:

- The built-in default is eight (`defaultSQLiteReaderConns = 8`,
  `sqliteReaderConnsDefault = 8`).
- Accepted configured values are integers from one through 64.
- A configured-file value outside that range fails startup validation and names
  the selected file and key when the SQLite driver is selected.
- An environment value is parsed strictly when the SQLite driver is selected;
  an unparseable or out-of-range value fails startup instead of falling back to
  the default. An explicitly present empty environment value is invalid, not
  absent.
- Validation is driver-scoped. A PostgreSQL selection keeps its existing
  startup behavior even if the SQLite-only key or environment variable is
  invalid; the value is not used by the PostgreSQL provider.
- The value is resolved once during `config.Load`. It is not watched, polled, or
  exposed as a live runtime setting.

The setting is SQLite-only. PostgreSQL keeps its existing shared pool and the
`database.maxConns` and `database.minConns` settings.

## Factory contract

`db.OpenSQLiteReader` remains the default-eight entry point.
`db.OpenSQLiteReaderWithConns` takes the resolved size and applies it to both
`SetMaxOpenConns` and `SetMaxIdleConns`, so idle capacity matches the configured
open capacity. A zero value means the default and keeps zero-value internal
configuration fixtures working; negative values and values above the factory
bound are rejected.

`internal/persistence.provideSQLite` passes the typed configuration value to the
reader factory. The writer still opens through `db.OpenSQLite` with one
connection, and reader transactions still use deferred/read-only snapshots.

## Connection-local pragmas

SQLite applies `temp_store` and `cache_size` per connection; neither has a DSN
parameter in `go-sqlite3`. Register a read-only driver `sqlite3_kandev_reader`
alongside `sqlite3_kandev_writer` using `ConnectHook` through
`driver.ExecerContext` (preserving `CGO_ENABLED=0` builds):

- `applyWriterPragmas`: sets `PRAGMA journal_size_limit = 67108864`,
  `PRAGMA temp_store = MEMORY`, and `PRAGMA cache_size = -32768` (32 MiB ceiling).
- `applyReaderPragmas`: sets `PRAGMA temp_store = MEMORY` and
  `PRAGMA cache_size = -16384` (16 MiB ceiling per reader; readers keep default
  `journal_size_limit` per `AC-PLATFORM-SQLITE-FILE-HYGIENE-001.3`).
- Remove `_cache=shared` from `OpenSQLite`'s writer DSN: the writer pool has
  `MaxOpenConns(1)`, so shared-cache mode only adds locking overhead.

These settings are strictly connection-local memory choices. They do not change
database file format, `journal_mode=WAL`, `synchronous=NORMAL`, `foreign_keys`,
`txlock=immediate`, `busy_timeout`, or `wal_autocheckpoint`. With the default
eight readers plus one writer, worst-case SQLite page cache is bounded to
160 MiB (allocated lazily as pages are accessed).

## Failure boundaries

Reader pool sizing and connection-local pragmas are not a health policy. Startup
checks, missing required stores, closed pools, destructive `MarkUnavailable`,
and actual query or storage faults keep their existing immediate fail-closed
behavior.

## PostgreSQL

The PostgreSQL provider continues to use one pool for writer and reader roles.
`database.sqliteReaderConns` and SQLite connection pragmas have no effect there,
and no PostgreSQL behavior changes with this design. The strict environment
parse and configured-file range check apply only when the selected driver is
SQLite, so an unused SQLite-only value cannot reject a PostgreSQL startup.

## Verification

Focused tests cover the default of eight, configured and environment overrides,
the one and 64 boundaries, rejection of unparseable and out-of-range values,
actual maximum open and idle counts, writer/reader pragma values across initial
and `driver.ErrBadConn`-replaced connections, unchanged writer `journal_size_limit`
and reader default `journal_size_limit`, `CGO_ENABLED=0` compilation, and
unchanged PostgreSQL startup. Existing required-store tests continue to cover
immediate fail-closed behavior.

## Implementation plans

- [Instance performance and DB contention](../../../plans/instance-performance-and-db-contention/plan.md).
