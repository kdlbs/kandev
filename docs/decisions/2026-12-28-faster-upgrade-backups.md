# Compare and reuse upgrade backups

**Status:** accepted
**Date:** 2026-12-28
**Area:** platform persistence

## Context

Every version change copies the SQLite database and runs a full integrity_check
before migrations. On a 36.4 GB database, two upgrades on 2026-12-28 spent 799 and
935 seconds there. In the second, the copy took about 131 seconds and verification
took the rest. The remaining startup took about 48 seconds.

A 45-second sample of quick_check on the same backup read 33 MB/s. A sequential read
of the file reached 300 MB/s. Index and overflow traversal, not disk bandwidth,
dominates the check.

## Decision

Verify an upgrade backup by comparing it with its source sequentially, and reuse a
verified upgrade backup for 24 hours. This supersedes the full-validation and
per-version eligibility parts of
[the October decision](2026-10-12-separate-sqlite-backups-from-compaction.md).

## Alternatives rejected

- **Migration fingerprint:** Over 200 recent backend commits, a file-level
  fingerprint changed in 93% of five-commit windows and all ten-commit windows.
  A narrower text match still changed in 76% of ten-commit windows and could miss
  a migration.
- **quick_check:** It was no faster in the sample.
- **Full check after readiness:** It competes with normal work for disk and cache.

## Consequences

- An upgrade within 24 hours of a backup avoids both the copy and verification.
- Rolling back a bad upgrade can lose up to 24 hours of work instead of almost none.
  Users who need a current restore point create a manual backup first.
- Comparison proves a faithful copy. It does not detect damage already in the source.
  Restore from the Backups page still runs integrity_check before replacing data.
- A retried upgrade keeps using the snapshot from before the failed migration
  instead of rotating it out.
- Upgrade and pre-reset snapshots keep their existing short names and share the
  two-newest rotation pool. Maintenance backups keep their separate prefix and
  retention. A database sharing a backup directory can lose its selected file
  to global rotation; the missing receipt then causes a new backup on its next
  upgrade.

## References

- [Requirements](../specs/platform/requirements/sqlite-snapshot-copy.md)
- [Design](../specs/platform/system-design/sqlite-snapshot-copy.md)
- [Plan](../plans/faster-upgrade-backups/plan.md)
- [SQLite locking and POSIX descriptors](https://www.sqlite.org/howtocorrupt.html)
