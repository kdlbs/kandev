---
status: active
system: platform
created: 2026-10-12
owners:
  - kandev
---

# SQLite snapshot copy requirements

## Ownership

Platform owns consistent SQLite snapshots shared by startup, backup, reset,
maintenance, repair and legacy database adoption. Physical compaction is a
separate maintenance operation.

## Requirements

### REQ-PLATFORM-SQLITE-SNAPSHOT-001: Consistent backups without mandatory compaction

**Intent:** Protect large databases without rebuilding tables and indexes for every backup.

#### Acceptance criteria

- **AC-PLATFORM-SQLITE-SNAPSHOT-001.1:** Backup-only operations shall copy a transactionally consistent SQLite image, including committed WAL content, without requiring physical compaction. Supported file and in-memory sources shall preserve schema and data.
- **AC-PLATFORM-SQLITE-SNAPSHOT-001.2:** Copy work shall execute in bounded increments, observe cancellation between increments and contention retries, and release all acquired resources after success or failure. Online backup shall allow ordinary source writes between increments.

  For a WAL source, independent committed writes must not continually restart the
  copy. The copied view remains consistent while those writers proceed. Returning
  a borrowed source connection must not leave a copy-owned read transaction open
  or end a caller-owned transaction.
- **AC-PLATFORM-SQLITE-SNAPSHOT-001.3:** Backup copying shall complete before publication. Verification, private staging and atomic installation gates shall remain effective for every backup. Upgrade backups use the verification in AC-PLATFORM-SQLITE-SNAPSHOT-001.5; every other backup keeps full integrity verification. Failure shall preserve existing destinations and the source, and remove only owned partial artifacts.
- **AC-PLATFORM-SQLITE-SNAPSHOT-001.4:** Upgrade backups shall retain version eligibility, retention and pre-migration ordering, except when AC-PLATFORM-SQLITE-SNAPSHOT-001.6 permits reuse. Failure shall block migrations as required by AC-PLATFORM-STARTUP-LIFECYCLE-001.7. Explicit physical compaction shall still reclaim free pages through its established maintenance workflow.
- **AC-PLATFORM-SQLITE-SNAPSHOT-001.5:** Before publication, an upgrade backup shall be proven to match the source database content at the time of the copy. Any content difference, size difference or read failure shall fail the backup and block migrations. When the source cannot be compared safely, Kandev shall run full integrity verification on the copy instead. Verification shall finish before application migrations and shall not continue after readiness. Matching does not prove that the source was undamaged; restoring a snapshot from the Backups page shall keep its full integrity check.
- **AC-PLATFORM-SQLITE-SNAPSHOT-001.6:** When the version changes, Kandev shall reuse the last upgrade backup instead of creating another if its receipt identifies the configured database, the backup was verified and published less than 24 hours earlier, and its file is still present, readable and unchanged in size. Reuse is time-based and does not compare the backup with the live database; writes since the backup are outside that restore point. The snapshot can be nearly 24 hours old when an upgrade starts, so rolling back can lose up to 24 hours of pre-upgrade work. Restoring it later also discards all changes made since the snapshot, including work accepted after the upgrade. Operators shall take a manual backup before a risky upgrade. A missing, changed, unreadable, unrecorded, mismatched, expired or future-dated receipt shall cause a new backup. Factory Reset shall clear the receipt before dropping user tables. Automatic upgrade backups shall keep the short `kandev-<version>-<timestamp>.db` filename so the Backups page action column remains reachable at desktop and phone widths. Upgrade and pre-reset backups shall share the two-newest automatic-backup retention pool; maintenance backups shall use their own prefix-specific retention. If shared rotation removes a database's selected backup, the missing file shall cause a new verified backup on that database's next upgrade. Reuse shall not remove, replace or extend the age of an existing backup, and startup output shall name the reused backup and its age. An upgrade retried after a failed migration shall follow the same rule.

## Exclusions

Configurable reuse windows, reuse of manual or pre-reset snapshots, verification after readiness, retention registry changes, secure erasure, PostgreSQL backup automation,
and automatic live physical compaction are excluded. Page-copy artifacts may include free pages.

## Design and delivery

- [Snapshot copy design](../system-design/sqlite-snapshot-copy.md)
- [Implementation plan](../../../plans/database-maintenance-throughput/plan.md)
- [Stored version compatibility repair](../../../plans/upgrade-backup-version-paths/plan.md)
- [Faster upgrade backups](../../../plans/faster-upgrade-backups/plan.md)
