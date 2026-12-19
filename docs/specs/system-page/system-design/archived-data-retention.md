---
status: current
system: system-page
requirements:
  - REQ-SYSTEM-PAGE-ARCHIVED-DATA-RETENTION-001
  - REQ-SYSTEM-PAGE-ARCHIVED-DATA-RETENTION-002
  - REQ-SYSTEM-PAGE-ARCHIVED-DATA-RETENTION-003
  - REQ-SYSTEM-PAGE-ARCHIVED-DATA-RETENTION-004
---

# Archived Data Retention System Design

> **Superseded controls:** The ArchivedDataRetentionCard and its shared lifecycle
> card/controls are superseded by
> [Database cleanup](../requirements/database-cleanup.md) and its
> [design](database-cleanup.md). The target reducers, eligibility rules, preparation
> safeguards, and batch behavior remain owner behavior.

## Purpose and boundaries

`internal/system/dataretention` owns an opt-in policy that reduces data of
finished work, one target at a time. The [requirements](../requirements/archived-data-retention.md)
define the outcomes. Task persistence owns the per-target SQL and reducers
(`internal/task/repository/sqlite/archived_data_retention_scan.go`,
`internal/task/models/cleanup_snapshot_retention.go`).

The policy does not replace [tool payload retention](tool-payload-retention.md).
It is a second policy with its own settings row (`archived_data_retention`), and
it reuses that policy's building blocks instead of copying their contracts:

| Shared piece | Where it lives | How this policy uses it |
| --- | --- | --- |
| Pre-mutation backup and receipt verification | `backups.Service.CreateForRetention`, `VerifyRetentionBackupWithSources` | The same closures (`retentionBackupCreator`, `retentionBackupVerifier` in `system.go`) are passed to both services. |
| Maintenance admission | `maintenance.ForPool` | Every mutating batch takes the same lease, so the two retention passes never write at the same time. |
| Quiesce | `retentionQuiesce` | Restore and database reset stop both workers. |
| Progress reporting | `events.SystemJobUpdate` | Operations publish as `archived-data-retention-<kind>` jobs. |
| Lifecycle vocabulary | states, kinds, backup/skip choice | Same values, so one settings surface can read both. |

The lifecycle code (revision fencing, preparation handoff, interrupt on save,
retry exhaustion) follows the tool payload worker. It is kept as its own small
state machine because the record shapes differ; extracting a shared engine is a
possible follow-up once both policies are stable.

## Policy shape

```json
{
  "cleanup_snapshots": { "enabled": false, "age": { "days": 7 } },
  "message_metadata": { "enabled": false, "age": { "days": 14 } },
  "revision": 0
}
```

Each target is a `TargetPolicy` (`enabled`, `age.days`). `Policy.targets()`
lists the targets in pass order; adding a target is one entry there plus its
scanner. There is no global switch: the policy is **armed** when some target is
enabled and `approved()` holds (preparation `ready`, `approved_revision` equal to
the saved revision, and a receipt unless the choice was skip). Status reports
this as `active`.

### Review rule

`validatePolicyUpdate` requires a backup choice when the draft enables any target
and either the stored policy is not armed, or `widens(stored, draft)` is true (a
target newly enabled or an enabled target's cutoff moved later). This is the
tool payload rule applied per target. A failed or cancelled preparation leaves
the saved switches unchanged and the policy unarmed. Saving the same draft
without a new choice cannot arm it; saving it with a new backup or skip choice
can retry preparation.

## Operations

| Kind | Targets | Writes |
| --- | --- | --- |
| `analysis` | every target, draft windows | none |
| `backup` | enabled targets | backup only |
| `cleanup` | enabled targets, saved windows | reduced rows |

`startOperation` captures `PRAGMA schema_version`, each target's cutoff, and each
target's upper cursor (`SucceededCleanupUpperJobID`). `Operation.Results` holds a
`TargetResult` per target. A schema change ends the pass as `partial` with
`database_changed`.

## Batches

`scanBatch` walks `Progress.Phase` through the operation's targets in order. One
`batch` value carries the shared budget: 100 rows, 8 MiB of admitted bytes, and
200 ms once a row was handled. A row larger than the remaining byte budget waits
for the next batch unless it is the first row. Each SQL statement has a 200 ms
budget; an eligibility timeout is recorded as `eligibility_budget` and makes the
pass partial.

A cleanup batch runs inside one writer transaction opened by `change()`, which
first locks the settings row. Rows are re-checked for eligibility inside that
transaction and written with a compare-and-swap on the stored value.

Before the first mutation of a backup-prepared revision, `prepareFirstBatch`
runs the batch as a dry run on the reader. If nothing is eligible the cursor
advances without touching the backup; otherwise the receipt is verified once.

## Cleanup-snapshot target

`task_resource_cleanup_jobs.state` and `completed_at` define job eligibility.
The reducer reads `resource_snapshot`, which stores the source evidence under
`archive_source_manifest`, `workspace_id`, and `worktrees`. It preserves those
raw JSON values and writes its removal summary under `snapshot_reduced`.
The `managed_delete` envelope stores committed deletion evidence consumed by
`InspectManagedDeletion`, so the reducer also preserves its original JSON bytes.
Before reduction, it checks that each source-manifest entry names the cleanup
job being reduced and matches its worktree, and that any managed-delete claim
has the expected version and required identity fields, matches the cleanup job
ID, and has an owner and valid phase. A malformed
evidence value leaves the complete snapshot unchanged. Workspace protection
remains derived from sibling jobs' `workspace_protection` values.

`NextSucceededCleanupJobID` walks succeeded jobs in id order with the window in
the cursor, so out-of-window jobs cost nothing. For each job the scanner reads
the length, applies the oversize and byte bounds, loads the body only at the
measured size, re-checks `SucceededCleanupJobEligible` (state, completion time,
and the task's workspace protection rows), and writes `ReduceCleanupSnapshot`'s
output with `WriteReducedCleanupSnapshot`.

The writer transaction repeats eligibility and compares the stored snapshot
with the exact value that the reducer inspected. A failed write rolls back the
batch. If the measured size changes before loading, the scanner skips the row
without reading the body. `ReduceCleanupSnapshot` rebuilds the object from the
original bytes of the archive and deletion evidence fields and appends a
deterministic `snapshot_reduced` marker. The marker makes a second pass a no-op
(`already_removed`).

## Scheduling and recovery

The worker ticks every minute, continues a running pass in 100 ms steps for up to
30 seconds, and starts a pass when `next_due_at` has passed. Saving a policy
cancels a running operation of the older revision. A preparation still marked
running when a tick observes it has lost its worker and is failed as
`backup_interrupted`. Five consecutive failures of one operation end it as failed,
or partial when it already reduced rows; maintenance deferrals do not count. The
worker reports that terminal operation after its state commits, so a client can
finish the job with the same operation ID. A cancelled operation is reported as
a cancelled system job, which is terminal in the settings UI and is not shown as
a failure.

## API

These legacy routes apply only before cleanup policy adoption. After adoption,
GET remains a sanitized compatibility read; PUT, POST `/analyze`, `/run`,
`/cancel`, and `/cancel-preparation` return HTTP 409 with code
`cleanup_policy_adopted` without dispatch. Use the
[Database cleanup API](database-cleanup.md#storage-and-cleanup-estimates) for
post-adoption contracts.

Routes under `/api/v1/system/database/archived-data-retention`:

| Method | Path | Admission |
| --- | --- | --- |
| GET | `/` | system settings reader |
| PUT | `/` | administrator |
| POST | `/analyze` | administrator |
| POST | `/run` | administrator |
| POST | `/cancel` | administrator |
| POST | `/cancel-preparation` | administrator |

`/cancel-preparation` requires the current policy revision. It cancels a pending
or running backup preparation, keeps the saved target switches, and leaves the
policy unarmed.

Bodies are decoded strictly (unknown fields rejected, one JSON value, 1 MiB).
Errors map to `invalid_age`, `invalid_backup_choice`, `backup_choice_required`
(400), `conflict`, `busy`, `preparation_required` (409), `not_found` (404), and
`unsupported` (501).

## Message metadata target

Target name `message_metadata`, default window 14 days, second in pass order.
`startOperation` captures the highest candidate task id (`HistoryUpperTaskID`)
and the highest message rowid (`HistoryUpperMessageRowID`); every session's upper
cursor is clamped to that rowid.

The scanner walks candidate tasks (archived, or in a terminal state) by id, then
their sessions, then message pages by rowid. A task is checked with
`HistoryTaskEligible`: archived at or before the cutoff, or terminal and
`PayloadTaskEligible` (the tool payload inactivity contract) at the cutoff. Rows
not authored by the agent or stored under another task are skipped as
`invalid_message`. Each row is sized first, loaded only at the measured size,
reduced with `models.ReduceToolPayload`, re-checked for task eligibility inside
the writer transaction, and written with `WriteReducedMessageMetadata`
(compare-and-swap). A message that used incremental shell output loses its
`task_message_shell_output` rows through `RemoveMessageShellOutputTx` in the same
transaction. After commit, the rewritten ids go to `Options.Changed`, which is
wired to the same `ToolPayloadChanged` notification as tool payload retention.

Steps that skip a task or open a session charge no row, so the message loop is
also bounded by 100 steps and the batch time budget.

## Settings card (superseded)

The old `ArchivedDataRetentionCard` was replaced by the Database cleanup workspace.
The lifecycle notes below remain useful for legacy compatibility reads only.

The status and mutation lifecycle lives in `hooks/domains/system/use-retention-policy.ts`
and is shared with history compaction: `useToolPayloadRetention` and
`useArchivedDataRetention` each pass a stable endpoint object to
`useRetentionPolicy`. Backup correlation (`observeBackupPreparation`) reads only
the preparation and revision, so both policies refresh the backup list once a
prepared backup settles. Skip-reason rendering and dates come from
`retention-shared.tsx`.

`useArchivedDataRetentionDraft` holds a draft of every target.
`needsArchivedBackupReview` mirrors the server review rule using the status
`active` flag. A draft whose targets are enabled but not armed can be saved
unchanged with a new choice. Results render one block per target in
`ARCHIVED_DATA_TARGETS` order; a target absent from `operation.targets` is shown
as not part of that run.

## Unreadable stored record

`readRecord` returns `defaultRecord()` with `stored_policy_reset: true` when the
settings row exists but `decodeRecord` rejects it: malformed JSON, an unknown
`version`, an older policy shape, an invalid window, or a preparation or
operation state that no code path writes. A retention setting that cannot be
read defaults to removing nothing, and reads, saves, and the worker keep working
instead of failing with `invalid_stored_policy`. Old values are never migrated
into the new policy, because a guessed policy could remove data the
administrator did not choose.

The unreadable row stays in place until a write. The worker writes nothing for
the default record (no target is enabled, so no pass is due). `change()` clears
the flag before `writeRecord`, so the next policy save or analysis replaces the
row with a readable record. The reset uses a stable synthetic revision in the
JavaScript-safe integer range. The next write increments that revision, so a
client draft from before the reset cannot reuse an old revision and overwrite
the replacement. The flag is never persisted. Database errors other than a
missing row are still returned. When status reports the reset, the shared
retention hook clears any accepted operation that cannot exist in the reset
record.

`decodeStoredPolicy` rejects unknown policy keys while still defaulting omitted
current targets. `decodeRecord` also rejects operation results with nil target
entries and running passes whose targets, phase, revision, or cutoffs do not
match the saved policy. These checks keep malformed persisted state on the same
safe reset path.
