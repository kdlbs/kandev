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

## Terminology

- **Target:** One kind of reducible data, such as succeeded cleanup-job
  snapshots. A target has a switch and a whole-day window.
- **Armed:** The saved policy has at least one enabled target and the
  preparation for the saved revision succeeded. Only an armed policy mutates rows.
- **Succeeded cleanup job:** A `task_resource_cleanup_jobs` row in the
  `succeeded` state with a readable `completed_at` at or before the target's
  cutoff.
- **Archive source evidence:** The snapshot fields `archive_source_manifest`,
  `workspace_id`, and `worktrees`, which the archive-source-manifest reader still
  consumes from a succeeded job.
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
- **AC-SYSTEM-PAGE-ARCHIVED-DATA-RETENTION-001.3:** A save that enables a target,
  moves an enabled target's cutoff later, or changes a policy that is not armed
  shall require an explicit backup or skip choice and shall arm nothing until that
  preparation succeeds. A save that only disables a target or lengthens a window
  of an armed policy shall stay armed without a new choice only while at least one
  target remains enabled. Disabling the last enabled target shall disarm the policy.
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

### REQ-SYSTEM-PAGE-ARCHIVED-DATA-RETENTION-002: Succeeded cleanup-job snapshots

**Intent:** Reclaim the operational snapshot of cleanup jobs that already
succeeded, without losing the evidence the archive-source-manifest reader serves.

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
  not have the types the reader decodes shall be left unchanged.
- **AC-SYSTEM-PAGE-ARCHIVED-DATA-RETENTION-002.4:** Eligibility shall be checked
  again inside the writing transaction, and the write shall apply only to the
  exact stored value the reduction was computed from while the job is still
  succeeded. A failed write shall roll back the batch.
- **AC-SYSTEM-PAGE-ARCHIVED-DATA-RETENTION-002.5:** A snapshot larger than the
  payload size limit shall be counted as oversize and never loaded. A snapshot
  whose size changed between measuring and loading shall be skipped.
