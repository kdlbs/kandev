# ADR-2026-12-30-compress-quiet-task-detail: Compress retained detail of quiet tasks in place

**Status:** proposed
**Date:** 2026-12-30
**Area:** backend

## Context

After delivery cleanup and a 30-day cleanup, a measured database still used 13.0 GiB.
Command output and saved diffs that users keep used about 2.2 GiB of it uncompressed.
Kandev already compresses some large command output in `task_message_payloads`.
Older inline output and newer incremental output do not use it.

## Decision

Compress command output and archive diffs of quiet tasks in the background.
Use the existing payload store for command output.
Store a compressed copy of the full diff JSON beside a readable summary that keeps
paths, status and line counts.
Keep every live write path unchanged.

## Consequences

A previous release reads compressed command output. It shows compressed diffs as a
file list with line counts and no hunks. A new upgrade shows the hunks again.
The upgrade snapshot restores the original form.
Every reader of diff hunks must use the shared decoder.
Compression ratios of about 4 to 1 save about 1.6 GiB in the measured database.

## Alternatives considered

- **Compress all message metadata:** Saves more, but SQL reads those fields in many
  recovery, permission and clarification queries.
- **Compress at write time:** Adds work to active streams and complicates incremental output.
- **Put diffs in the message payload store:** Its orphan cleanup in a previous release
  knows only message references and could delete them.
- **Compress cleanup-job records:** Saves about 0.2 GiB and touches deletion recovery.

## References

- [Requirements](../specs/tasks/requirements/retained-detail-storage.md)
- [System design](../specs/tasks/system-design/retained-detail-storage.md)
- [Implementation plan](../plans/smaller-database/plan.md)
