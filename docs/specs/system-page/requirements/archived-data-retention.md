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
  nothing is reduced. The status shall report that the stored setting was reset,
  and the next save shall replace it.

### REQ-SYSTEM-PAGE-ARCHIVED-DATA-RETENTION-002: Succeeded cleanup-job snapshots

**Intent:** Reclaim the operational snapshot of cleanup jobs that already
succeeded, without losing archive source or committed deletion evidence.

**User story:** As an administrator, I want old succeeded cleanup snapshots
shrunk to their evidence, so that finished cleanups stop occupying storage.

#### Acceptance criteria

- **AC-SYSTEM-PAGE-ARCHIVED-DATA-RETENTION-002.1:** Only a succeeded cleanup job
  with a readable completion time at or before the cutoff shall be reduced.
  Every other state, and a missing or unreadable completion time, shall be kept.
- **AC-SYSTEM-PAGE-ARCHIVED-DATA-RETENTION-002.2:** A cleanup snapshot shall be
  kept while another cleanup record for the same task indicates that its
  workspace must be retained, cannot be classified, or still needs cleanup.
- **AC-SYSTEM-PAGE-ARCHIVED-DATA-RETENTION-002.3:** Reduction shall keep archive
  source and committed deletion evidence byte-for-byte, drop operational data,
  and record which fields and how many bytes it removed. A snapshot that was
  already reduced, has no operational data, or contains evidence the reader
  cannot decode shall be left unchanged.
- **AC-SYSTEM-PAGE-ARCHIVED-DATA-RETENTION-002.4:** A job that is no longer
  eligible when its reduced snapshot is saved shall remain unchanged. A snapshot
  that changed while it was processed shall also remain unchanged. A failed
  batch shall leave that batch unchanged.
- **AC-SYSTEM-PAGE-ARCHIVED-DATA-RETENTION-002.5:** A snapshot above the payload
  size limit shall be counted as oversize and left unchanged. If a snapshot's
  size changes during processing, the system shall skip it and leave it
  unchanged.
