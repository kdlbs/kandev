---
status: current
system: platform
requirements:
  - REQ-PLATFORM-SQLITE-SNAPSHOT-001
  - REQ-PLATFORM-STARTUP-LIFECYCLE-001
---

# SQLite snapshot copy design

## Decision and ownership

Use the existing mattn/go-sqlite3 native Backup API for backup-only consumers.
[The decision](../../../decisions/2026-10-12-separate-sqlite-backups-from-compaction.md)
partially supersedes ADR 0008's snapshot mechanism. Persistence owns verified
publication; internal/db owns the driver-specific bounded copy primitive.

## Copy lifecycle

Add CopySQLiteSnapshot and CopySQLiteSnapshotContext in persistence, backed by
internal/db/sqlite_backup.go. Pin source and destination sql.Conn handles and use
Raw to obtain SQLiteConn values. Create the destination exclusively in caller-owned
private staging, with DELETE journaling and FULL synchronization. Reject an existing
destination without truncation. Keep source and destination distinct.

Call destination.Backup("main", source, "main"). Bound each Step by approximately
4 MiB using the measured source page size. Check context between steps. The driver
returns false,nil for both progress and BUSY/LOCKED; compare remaining/page counts
and use a cancellable retry delay for no progress. Abort after five consecutive
seconds without progress, using the existing SQLite busy-timeout bound, even when
the caller provides no deadline. Progress resets the stall timer. Completion requires the
API's done result, not a zero sampled counter. Always Finish and propagate its error;
close pinned handles before validation or publication. Cancellation and copy errors
remove only owned incomplete output. Driver mismatch fails closed. Native copy is built only with CGO; non-CGO helper
binaries retain a stub that reports SQLite backup unavailable without creating a file.

Online callers use a reader/dedicated source connection, avoiding holding the single
application writer for the entire backup. Startup and offline callers may use their
existing pool while application mutation is gated. The native backup API owns WAL
consistency and writer coordination. Never copy the live main/WAL files directly.
Keep existing shared maintenance admission for backup versus retention.

For an autocommit WAL source connection, establish a deferred read transaction
and read the schema before starting the copy. This pins one committed snapshot
while independent WAL writers continue to commit. Without the read transaction,
each independent commit can restart the incremental copy, leaving the same page
counts until the existing stall bound expires. Release only the transaction opened
by the copy, using a cleanup context independent of cancellation, before returning
the connection to its pool. Preserve already-open caller transactions, non-WAL
journal modes, the bounded step size and the existing contention timeout.

## Consumer migration and compaction

Switch backup-only calls in persistence/provider.go, persistence/sqlite_selection.go,
system/backups/retention_preparation.go, system/database/reset.go,
maintenance/backup.go and task/inventoryrepair/journal.go to the new copy helper.
Audit all SnapshotSQLite references when implementing to catch callers added on main.

Keep SnapshotSQLite(Context) and its existing VACUUM INTO implementation for
maintenance/run.go's explicit compact callback. Do not globally substitute page copy
for that API: a page copy preserves free pages and cannot implement --compact.
Legacy adoption retains its existing private copy, verification and atomic install.

## Verification and readiness

Full integrity_check through inspectSQLiteCandidate remains mandatory for legacy
adoption, and other consumers keep their existing checks. Upgrade backups use the
comparison below. Preserve
0600 artifacts, private staging, atomic no-replace installation, cleanup and backup
rotation. Copy success alone cannot release startup's migration/readiness gate.
No new database schema, settings or runtime flag is needed. The receipt carries a
database path identity while automatic backup filenames keep their shared
`kandev-<version>-<timestamp>.db` shape; the SQLite backup payload remains
unchanged. Existing startup phase reporting continues; do not invent percentages
or ETA from file size.

## Upgrade backup comparison

[The decision](../../../decisions/2026-12-28-faster-upgrade-backups.md) replaces
integrity_check in `createPreMigrationBackup` with a sequential comparison.

1. On the startup writer, before the copy, confirm a file-backed WAL database and
   run `PRAGMA wal_checkpoint(TRUNCATE)`. Require `busy=0`. The main file then holds
   the complete committed image. No repository exists yet, so nothing writes until
   the comparison ends.
2. Copy pages as today.
3. Read both files once, front to back, in 4 MiB blocks. Check the context between
   blocks. Require equal sizes and equal bytes, with two exceptions:
   - Header counters on page 1 that the Backup API rewrites: bytes 24-27 (change
     counter), 40-43 (schema cookie), 92-95 (version-valid-for) and 96-99 (library
     version).
   - The lock-byte page that contains offset 1,073,741,824. SQLite never stores
     content there and the Backup API does not copy it.
4. Run `inspectSQLiteCandidateLightweight` on the copy to prove that it opens.
   Then apply the existing permissions, installation and pruning.

If step 1 does not apply or reports busy, use `inspectSQLiteCandidate` with the full
integrity_check. A mismatch is an error, never a reason to fall back.

POSIX releases every process lock on a file when any descriptor for it closes.
Closing a raw source handle while the pool is open would silently drop SQLite's
locks. The `db.Pool` owns the source handle through its close hook and closes it
once, after both writer and reader pools close. This also covers Restore, which
closes the pool directly without calling provider cleanup.

The existing `database.backup` step covers copy and comparison. The completion log
adds `copy_duration`, `verify_duration` and `verification` (`compare` or
`integrity_check`).

## Upgrade backup reuse

After installation and before migrations, write one `kandev_meta` row with key
`pre_migration_backup`. Its JSON value holds the backup file name, a hash of the
configured database path, `size_bytes` and `completed_at` in UTC. A failed write
logs a warning, so the next upgrade makes a new backup. The row is absent from its
own snapshot, which is harmless: a restored database can only refer to an older
backup.

When `shouldBackup` is true, reuse requires all of these conditions:

- The row parses, identifies this configured database, and its name is a plain
  `kandev-<version>-<timestamp>.db` base name.
- `completed_at` is not in the future and is less than 24 hours old.
- The file in the current backup directory is regular and has the recorded size.
- `inspectSQLiteBackupCandidateLightweight` succeeds through an immutable
  read-only connection, so eligibility checks do not create WAL or SHM sidecars
  in the backups directory.

Otherwise create a backup. Log the reason without failing startup. Reuse does not
compare the backup with the current database; later writes are absent from that
restore point. It can be nearly 24 hours old when an upgrade starts, so rolling
back can lose up to 24 hours of pre-upgrade work. Restoring it later also
discards every change made since the snapshot, including work accepted after the
upgrade. Operators should take a manual backup before a risky upgrade. Factory
Reset clears the receipt before dropping user tables so a later upgrade
snapshots the rebuilt database. Upgrade and pre-reset backups use the shared
keep-newest-two retention policy. Another configured database using the same
backup directory may prune a selected backup; the receipt then becomes
ineligible and its next upgrade creates a new verified backup.

On reuse, skip the backup phase and pruning, leave the row unchanged and log
`pre-migration backup reused` with path and age. The 24-hour window is a constant.
It is measured from the original backup, so consecutive upgrades cannot extend it.

Maintenance backup pruning matches its own `kandev-pre-maintenance-` prefix and
does not prune automatic upgrade or Factory Reset snapshots. Upgrade rotation
excludes that maintenance prefix.

## Stored version compatibility

The stored `kandev_meta.kandev_version` value is opaque version metadata.
Historical local builds can contain namespaced Git descriptions such as
`pluginsdk/v0.1.0-16-gbe9d2485554`. Persistence must accept these values without
changing the metadata or skipping the required upgrade backup.

`snapshotPath` prefixes automatic snapshots with `kandev-`, the sanitized version
component and a UTC timestamp. The receipt, rather than the filename, carries
the configured database path identity.
It formats the version as one portable filename component before it joins the
component to the backup directory. Preserve ASCII letters,
digits, dots, underscores, hyphens and plus signs. Replace every other
character with an underscore. The empty version keeps the `pre-meta` fallback.
Reserve eight bytes for SQLite's `-journal` sidecar suffix. Bound the database
filename to 247 ASCII bytes, including its fixed prefix, separator, timestamp
and extension. Both database and journal components then fit within 255 bytes.
For an oversized version component, keep
a readable prefix and append a short SHA-256 digest of the original version.
The stored value remains unchanged, and atomic no-replace publication still
protects against any collision.
Upgrade backups retain the existing `kandev-<version>-<timestamp>.db` name and
share two-file rotation with pre-reset snapshots. Existing backups with that
name stay eligible for rotation when this code is deployed. Keep these names
short because filenames occupy the Backups table's first column; a long database
identifier pushes Download, Restore and Delete beyond the visible action area.
The short name keeps the desktop action column in view and bounds the phone's
existing horizontal table scroll. A receipt can point to a file removed by
shared rotation; the missing file causes a new backup at the next upgrade.

The result remains a direct child of the backup directory on Linux, macOS
and Windows. A separator or traversal-shaped version cannot create a nested
path. Backup discovery and pruning continue to use their existing filename
shape. Normalization can produce identical version components, so the existing
atomic no-replace installation remains mandatory.

Keep the existing private staging, verification and atomic installation in
`createPreMigrationBackup`. Do not create version-derived directories as a
workaround. A publication error still prevents application migrations.

The root `Makefile` and `apps/backend/Makefile` produce version metadata for
local runtime builds. Their default Git descriptions match only `v[0-9]*`
tags and exclude all namespaced tags with `--exclude "*/*"`. Use double
quotes for POSIX and native Windows shells. SDK tags such
as `pluginsdk/v0.1.0` cannot become runtime version defaults. Preserve explicit
version overrides, commit-hash fallback, the dirty suffix and the existing
`dev` fallback outside a Git repository. Build filtering cannot repair values
already stored in a user's database, so persistence normalization is required.

This repair implements AC-PLATFORM-SQLITE-SNAPSHOT-001.3,
AC-PLATFORM-SQLITE-SNAPSHOT-001.4 and AC-PLATFORM-STARTUP-LIFECYCLE-001.7.
The pending work package owns regression and implementation evidence.

## Compatibility and requirement mapping

| Boundary | Behavior and evidence |
| --- | --- |
| SQLite file/WAL/in-memory (.001.1) | Small native-copy fixtures include committed WAL rows and exact schema/data |
| Context/contention (.001.2) | Controlled step/retry cancellation, concurrent source writer and handle release |
| Publication (.001.3) | Existing-target sentinel, failed copy/Finish/integrity, permissions and source preservation |
| Startup (.001.4; STARTUP-LIFECYCLE-001.7) | Upgrade snapshot before migration, failure blocks, same-version boot skips |
| Upgrade comparison (.001.5) | Match, altered page, truncated copy, header and lock-byte exemptions, busy checkpoint fallback, cancellation |
| Upgrade reuse (.001.6) | Recent backup reused; each ineligible state creates a new backup; failed upgrade retry |
| Explicit compaction (.001.4) | Deleted-page fixture proves VACUUM path still shrinks |
| PostgreSQL | Unchanged operator-managed pg_dump; SQLite helper rejects unsupported drivers |

## Implementation plans

[Database maintenance throughput](../../../plans/database-maintenance-throughput/plan.md).

[Stored version compatibility repair](../../../plans/upgrade-backup-version-paths/plan.md).

[Faster upgrade backups](../../../plans/faster-upgrade-backups/plan.md).
