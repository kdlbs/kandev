---
status: active
system: platform
created: 2026-10-29
updated: 2026-12-08
owners:
  - kandev
---

# SQLite Reader Pool Requirements

## Overview

SQLite WAL mode lets readers proceed alongside a single writer, but the read
pool and connection-local memory defaults limit concurrency and cause disk temp
spills on large databases. Platform owns the shared SQLite persistence factory
and its startup configuration, so it owns both default read concurrency and
safe connection-local performance pragmas. This contract does not alter
database schemas, durability pragmas, or required-store health semantics.

## Requirements

### REQ-PLATFORM-SQLITE-READER-POOL-001: Startup-only reader pool sizing

**Intent:** Provide sufficient default read concurrency for SQLite WAL
installations and let operators override the read pool size at startup without
changing the writer pool, PostgreSQL, or storage failure detection.

#### Acceptance criteria

- **AC-PLATFORM-SQLITE-READER-POOL-001.1:** With no reader-pool override,
  Kandev shall open the SQLite read-only pool with eight maximum open
  connections and eight maximum idle connections.
- **AC-PLATFORM-SQLITE-READER-POOL-001.2:** When `database.sqliteReaderConns`
  or `KANDEV_SQLITE_READER_CONNS` supplies an integer from 1 through 64,
  Kandev shall open the SQLite read-only pool with that value as both the
  maximum open and maximum idle connection count. An environment value shall
  win over a configured file value.
- **AC-PLATFORM-SQLITE-READER-POOL-001.3:** When the SQLite driver is
  selected and the override is unparseable (including an explicitly present but
  empty environment value), below 1, or above 64, startup shall fail with an
  error naming `database.sqliteReaderConns` before the reader pool is opened.
  The value shall not be silently replaced, clamped, or ignored. A PostgreSQL
  selection shall not fail startup because of this setting.
- **AC-PLATFORM-SQLITE-READER-POOL-001.4:** The override shall be resolved once
  at startup and shall not apply to PostgreSQL. A PostgreSQL startup shall
  remain unaffected by an invalid or out-of-range value for this setting. The
  override shall not change the single-connection SQLite writer pool,
  transaction admission, or durability pragmas.
- **AC-PLATFORM-SQLITE-READER-POOL-001.5:** Reader pool sizing shall not change
  required-store probe interval, probe timeout, probe failure hysteresis,
  destructive unavailability marking, or the immediate fail-closed response to
  missing stores, closed pools, or actual storage faults.

### REQ-PLATFORM-SQLITE-READER-POOL-002: Safe connection-local SQLite performance pragmas

**Intent:** Reduce page-cache thrashing and on-disk temp-table I/O on large
SQLite databases without changing on-disk file format, WAL durability, or
PostgreSQL behavior.

#### Acceptance criteria

- **AC-PLATFORM-SQLITE-READER-POOL-002.1:** Every SQLite writer connection and
  every SQLite read-only connection, including replacement connections opened
  after a discarded connection, shall configure `PRAGMA temp_store = MEMORY`
  and a bounded negative `PRAGMA cache_size` (32 MiB `-32768` on the writer and
  16 MiB `-16384` per reader).
- **AC-PLATFORM-SQLITE-READER-POOL-002.2:** The single-connection SQLite writer
  DSN shall not enable shared-cache mode (`_cache=shared`). Existing durability
  and schema settings (`journal_mode=WAL`, `synchronous=NORMAL`,
  `journal_size_limit=67108864` on writer only, `foreign_keys=on`,
  `txlock=immediate`, `busy_timeout=5000`, and default `wal_autocheckpoint`)
  shall remain unchanged, and existing databases shall open without migration.
- **AC-PLATFORM-SQLITE-READER-POOL-002.3:** PostgreSQL connections shall keep
  their existing configuration unchanged, and builds with `CGO_ENABLED=0` shall
  continue to compile.

## Out of scope

- Probe timeout or consecutive-failure hysteresis changes.
- Classifying reader-pool contention as a storage fault.
- Runtime or Settings-page overrides.
- WAL checkpoint scheduling, `synchronous` relaxation, `mmap_size`, or `VACUUM`.
- PostgreSQL pool sizing beyond the existing `database.maxConns` and
  `database.minConns`.
