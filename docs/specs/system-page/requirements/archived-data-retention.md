---
status: active
system: system-page
created: 2026-12-02
owners:
  - kandev
---

# Archived Data Retention Requirements

## Overview

Administrators can reduce stored data that belongs to finished work. Each kind of
data is a separate **target** with its own switch and its own window. Every target
ships disabled, including on upgrades, and nothing is reduced until an
administrator enables a target and completes the backup-or-skip preparation.

This policy sits next to [Tool Payload Retention](tool-payload-retention.md). It
reuses that policy's preparation, backup receipt, and maintenance admission, but
keeps its own setting, revision, and approved state, so enabling one never arms
the other.

> **Superseded controls:** The separate History retention card and its shared
> manual/automatic controls are superseded by
> [Database cleanup](database-cleanup.md) and
> [ADR-2026-12-17-database-cleanup](../../../decisions/2026-12-17-database-cleanup.md).
> Existing approvals retain their original rules as preserved schedule entries until
> explicitly replaced. The target eligibility, reducers, backup preparation, and
> batch safeguards below remain owner requirements for the cleanup coordinator.

## Terminology

- **Target:** One kind of reducible data, such as succeeded cleanup-job
  snapshots. A target has a switch and a whole-day window.
- **Armed:** The saved policy has at least one enabled target and the
  preparation for the saved revision succeeded. Only an armed policy mutates rows.
- **Succeeded cleanup job:** A cleanup job that completed successfully and has
  a readable completion time.
- **Archive source evidence:** The evidence the archive-source-manifest reader
  needs to serve source manifests after task deletion.
- **Committed deletion evidence:** The evidence needed to replay a managed
  deletion that already committed.
- **Stored-byte reduction:** The reduction in stored column bytes. It is not a
  reduction in database file size.

## Requirements

### REQ-SYSTEM-PAGE-ARCHIVED-DATA-RETENTION-001: Independent targets and preparation

**Intent:** Let administrators turn each target on or off on its own, and never
reduce data without the backup-or-skip decision the tool payload policy already
requires.

**User story:** As an administrator, I want to enable only the reductions I
trust, each with its own window, so that I can adopt them one at a time.

#### Acceptance criteria

- **AC-SYSTEM-PAGE-ARCHIVED-DATA-RETENTION-001.1:** The policy shall hold one
  switch and one whole-day window per target. Every switch shall default to off,
  including when no setting is stored. Valid windows are 1-3650 days. Invalid
  input shall save nothing.
- **AC-SYSTEM-PAGE-ARCHIVED-DATA-RETENTION-001.2:** A save request shall name
  every target, so a client that omits a target cannot reset it. A save against
  a stale revision shall be rejected as a conflict.
- **AC-SYSTEM-PAGE-ARCHIVED-DATA-RETENTION-001.3:** A save that enables a target
  or moves an enabled target's cutoff later shall require an explicit backup or
  skip choice. It shall arm nothing until preparation succeeds. A change to an
  unarmed policy shall require a choice only when at least one target remains
  enabled. If no target remains enabled, the save shall clear preparation and
  require no choice. A save that only disables a target or lengthens a window on
  an armed policy shall stay armed without a new choice while at least one target
  remains enabled. Disabling the last enabled target shall disarm the policy.
- **AC-SYSTEM-PAGE-ARCHIVED-DATA-RETENTION-001.4:** The backup choice shall use
  the same retention backup and receipt verification as tool payload retention.
  The receipt shall be verified once, before the first row is changed. A failed,
  interrupted, or cancelled preparation shall leave the policy unarmed and keep
  the saved switches as the administrator chose them.
- **AC-SYSTEM-PAGE-ARCHIVED-DATA-RETENTION-001.5:** An administrator shall be able
  to analyze a draft policy while it is not armed. Analysis shall measure every
  target with the draft windows, whether or not the target is enabled, and shall
  write nothing.
- **AC-SYSTEM-PAGE-ARCHIVED-DATA-RETENTION-001.6:** An armed policy shall run one
  daily pass, and an administrator may start a pass. A pass shall cover only the
  enabled targets, in a fixed order, sharing one bounded batch budget.
- **AC-SYSTEM-PAGE-ARCHIVED-DATA-RETENTION-001.7:** Every result shall report each
  target separately: rows scanned, rows eligible, rows reduced, bytes removed,
  stored bytes scanned, oversize rows, and skipped-row counts by reason. A pass
  with an undecided row shall end partial, never succeeded.
- **AC-SYSTEM-PAGE-ARCHIVED-DATA-RETENTION-001.8:** Cleanup batches shall run
  under the shared maintenance admission, so backup, restore, reset, compaction,
  and the tool payload retention pass defer them. Restore and reset shall stop
  this worker as they stop the tool payload worker.
- **AC-SYSTEM-PAGE-ARCHIVED-DATA-RETENTION-001.9:** Reading the status shall be
  available to readers of the system settings; saving, analyzing, running, and
  cancelling shall require administrator admission. Engines other than SQLite
  shall report the policy as unsupported.
- **AC-SYSTEM-PAGE-ARCHIVED-DATA-RETENTION-001.10:** A stored setting the system
  cannot read shall be treated as the default policy, with every target off, so
  nothing is reduced. The status shall report that the stored setting was reset
  and invalidate stale client revisions. The next valid write shall replace it.

### REQ-SYSTEM-PAGE-ARCHIVED-DATA-RETENTION-002: Succeeded cleanup-job snapshots

**Intent:** Reclaim the operational snapshot of cleanup jobs that already
succeeded, without losing archive source or committed deletion evidence.

**User story:** As an administrator, I want old succeeded cleanup snapshots
shrunk to their evidence, so that finished cleanups stop occupying storage.

#### Acceptance criteria

- **AC-SYSTEM-PAGE-ARCHIVED-DATA-RETENTION-002.1:** Only a succeeded cleanup job
  with a readable completion time at or before the cutoff shall be reduced. Every
  other state, and a missing or unreadable completion time, shall be kept.
- **AC-SYSTEM-PAGE-ARCHIVED-DATA-RETENTION-002.2:** A job shall be kept while any
  job of the same task has a `retain`, `unknown`, or `unclassified` workspace
  protection, or an unfinished `cleanup` protection, because the workspace
  protection inventory still derives decisions from those snapshots.
- **AC-SYSTEM-PAGE-ARCHIVED-DATA-RETENTION-002.3:** Reduction shall keep the
  archive source evidence fields byte-for-byte, drop every other field, and add a
  `snapshot_reduced` marker that lists the removed fields and bytes. A snapshot
  that already carries the marker, has no other field, or whose evidence fields do
  not satisfy the source-manifest or managed-deletion reader contract shall be
  left unchanged.
- **AC-SYSTEM-PAGE-ARCHIVED-DATA-RETENTION-002.4:** Eligibility shall be checked
  again inside the writing transaction, and the write shall apply only to the
  exact stored value the reduction was computed from while the job is still
  succeeded. A failed write shall roll back the batch.
- **AC-SYSTEM-PAGE-ARCHIVED-DATA-RETENTION-002.5:** A snapshot larger than the
  payload size limit shall be counted as oversize and never loaded. A snapshot
  whose size changed between measuring and loading shall be skipped.

### REQ-SYSTEM-PAGE-ARCHIVED-DATA-RETENTION-003: Finished-task message metadata

**Intent:** Reclaim tool payload detail kept in the message metadata of finished
or archived tasks, without changing the conversation itself.

**User story:** As an administrator, I want tool progress detail removed from old
finished conversations, so that they stop dominating storage while staying
readable.

#### Acceptance criteria

- **AC-SYSTEM-PAGE-ARCHIVED-DATA-RETENTION-003.1:** This target shall have its own
  switch, off by default, and its own window, 14 days by default. Enabling it
  shall need a backup or skip choice even when the cleanup-snapshot target is
  already armed.
- **AC-SYSTEM-PAGE-ARCHIVED-DATA-RETENTION-003.2:** A task shall qualify when it is
  archived at or before the cutoff, or when its state is terminal and it satisfies
  the tool payload inactivity contract at the cutoff. Active tasks, live sessions,
  and queued work shall be kept.
- **AC-SYSTEM-PAGE-ARCHIVED-DATA-RETENTION-003.3:** Reduction shall use the tool
  payload reducer and its removal marker, so a row either policy already reduced
  is counted as already removed. Only agent-authored rows of the walked task shall
  be reduced.
- **AC-SYSTEM-PAGE-ARCHIVED-DATA-RETENTION-003.4:** Message rows, content,
  identity, ordering, type, and timestamps shall be preserved; only `metadata`
  shall shrink. A reduced message that stored incremental shell output shall have
  its `task_message_shell_output` rows removed in the same transaction.
- **AC-SYSTEM-PAGE-ARCHIVED-DATA-RETENTION-003.5:** Task eligibility shall be
  checked again inside the writing transaction, and the write shall apply only to
  the exact stored metadata the reduction was computed from. Messages appended
  after a pass started shall not be walked by that pass.
- **AC-SYSTEM-PAGE-ARCHIVED-DATA-RETENTION-003.6:** Open conversations shall be
  told which messages a committed batch rewrote, through the same notification the
  tool payload policy uses.

### REQ-SYSTEM-PAGE-ARCHIVED-DATA-RETENTION-004: Settings card

**Intent:** Let administrators see, analyze, and change each target from Data &
Logs without the API.

**User story:** As an administrator, I want one card that shows every target's
switch, window, estimate, and last result, so that I can adopt targets one at a
time.

#### Acceptance criteria

- **AC-SYSTEM-PAGE-ARCHIVED-DATA-RETENTION-004.1:** Data & Logs > Database shall
  show a History retention card, reachable from settings search, with one switch
  and one day field per target. Opening the page shall not start an analysis,
  backup, or cleanup.
- **AC-SYSTEM-PAGE-ARCHIVED-DATA-RETENTION-004.2:** The card shall ask for the
  backup or skip choice exactly when the server rule requires it, and shall not
  save while that choice or a valid window is missing. Enabled targets that are
  not armed shall be explained, and saving them again with a choice shall retry.
- **AC-SYSTEM-PAGE-ARCHIVED-DATA-RETENTION-004.3:** Analysis and run results
  shall be shown per target, including whether a target was part of the run, its
  cutoff, and its skipped-row reasons. An estimate shall be marked stale after a
  day, a saved policy change, or a draft window change.
- **AC-SYSTEM-PAGE-ARCHIVED-DATA-RETENTION-004.4:** The card shall use the same
  status, polling, mutation, and backup-list refresh lifecycle as the history
  compaction card, and non-administrators shall see the policy read-only.
