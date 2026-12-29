---
status: draft
system: costs
requirements:
  - REQ-COSTS-USAGE-IMPORT-001
  - REQ-COSTS-USAGE-IMPORT-002
  - REQ-COSTS-USAGE-IMPORT-003
  - REQ-COSTS-USAGE-IMPORT-004
  - REQ-COSTS-USAGE-IMPORT-005
  - REQ-COSTS-USAGE-IMPORT-006
---

# Usage History Import System Design

## Purpose and boundaries

This design extends [Retained Usage History](usage-history.md).
Core owns which existing sessions become eligible. Session Cost owns tokscale reads, the import worker, and the settings card.
Import uses the existing `ListTargets`, `CurrentTarget`, `Report`, and plugin state APIs.
The [source adoption decision](../../../decisions/2026-11-01-usage-source-adoption.md) records why adoption exists and what it may trust.

| Requirement | Section |
| --- | --- |
| REQ-COSTS-USAGE-IMPORT-001 | Core source adoption |
| REQ-COSTS-USAGE-IMPORT-002 | Import worker |
| REQ-COSTS-USAGE-IMPORT-003 | Status contract, Settings card |
| REQ-COSTS-USAGE-IMPORT-004 | Worker lifecycle |
| REQ-COSTS-USAGE-IMPORT-005 | Per-session isolation, Live cost with Usage History off |
| REQ-COSTS-USAGE-IMPORT-006 | Incremental collection, Settings card |

## Core source adoption

`refreshUsageSourceContextTx` marks `usage_collection_contexts.trusted` only when `CaptureUsageCollectionSessionTx` runs at session creation.
Existing sessions therefore stay `unknown`.

Add `BackfillUsageSourceAdoption(ctx, limit)` to `analytics/repository/sqlite` as a new final step of `BackfillUsageHistory`, so `UsageHistoryWorker` runs it without a new goroutine.
Its cursor is a new `usage_history_migration_state` row with `source_key='source-adoption'`. It pages `task_sessions` by `id` and commits each page with its cursor. Once `complete=1`, it does no further work.

For each session without a trusted context, in one transaction:

1. Stop for this session if `ensureUsageScopeWritableTx` reports an erasing or erased fence.
2. Call `bindExternalUsageScopeTx` to create the scope, subject, and binding.
3. Skip if `ExternalSessionID` is empty, `Forked` is set, `usageSourceScopeUnsafeTx` is true, or `task_transfer_audit` has a row for the task.
4. Set `trusted=1` and `evidence='migration'` on the context, then call `captureCollectionTargetTx` to publish the eligible binding.

Add `usage_collection_contexts.evidence` with values `creation` and `migration`. Normal creation capture writes `creation`.
Discovery and `currentUsageTargetTx` never set `trusted`. Actor fields continue to come only from `captureTargetActorTx`, which reads execution bindings.

`prepareUsageCollectionTargetsTx` returns not ready until the `source-adoption` cursor is complete. Snapshot discovery therefore reports `Preparing=true` during adoption, and no import reads a half-adopted workspace.
Current-target lookups do not wait. During the short adoption window an unadopted session is reported as `unknown`, and the plugin treats it as skipped.

## Incremental collection

For REQ-COSTS-USAGE-IMPORT-006 keep three independent records in versioned plugin state under the authorized workspace. Partition by existing subject binding where applicable and page large sets. Keep amounts in retained usage. Never save prompts, file paths or raw source identifiers in checkpoints or logs.

- Collection activation periods and pending final reads survive restart. On initial enable enumerate active eligible sessions and track subsequent activity including sessions completed between ticks. Record a durable time boundary before discovery and overlap the next query for races. Close the period on disable. Preserve earlier periods, never infer coverage across gaps. On upgrade retain established bindings and pending work. Show unknown start when no evidence exists.
- Record imported lifetime membership and disjoint source-day ranges as the Host accepts each batch. Preserve partial progress and explicit gaps. A last-success timestamp alone cannot authorize backfill. For legacy runs with insufficient evidence retain saved totals and require explicit import to establish missing coverage.
- Store source fingerprints, parser and pricing versions, source timezone, acknowledged revision, pending ranges and separate due and success times for each reconciliation. Advance after Host acknowledgement, replay uncertain writes with the same digest and revision. Revalidate permission, scope, incarnation and binding before using any match. Erase affected state on revocation or erasure.

### Source access

Tokscale 4.23.0 filters model reports after message loading. Its CLI lacks joint session, model and day grouping. First prove an explicitly file-scoped, offline-capable aggregate reader using a supported Tokscale interface or an upstream extension. Require a reproducible packaged build on supported platforms and equivalence to the pinned source for model, provider, pricing, missing rates, token semantics, forks, time zones, undated and late records. A private cache decoder, a second billing parser and silently falling back to whole-home reads on each tick are excluded. If no such interface passes, leave dependent orders pending and record the missing capability. Keep explicit compatibility guidance for unsupported sources and custom commands without unscoped CLI scans or full history reads.

Use metadata discovery to locate candidates and verify transcript identity before attribution. Group by verified session and model, retaining provider and source-local date. Bound memory by batching eligible sources and spilling only private temporary aggregates when necessary. Remove temporary data on cancellation, completion and crash recovery. Validate identity, size, high-resolution modification time and bounded samples before reuse. Re-read changed or replaced files, including truncated sources. Retry files that change during a read. Missing or ambiguous data cannot retract accepted usage. Metadata and samples can miss a silent interior edit. Explicit full rebuild bypasses fingerprints and still checks authorization and preserves prior data until replacements are accepted.

### Scheduling and consistency

At the configured interval (five minutes by default) check active and newly changed targets. Keep idle and waiting bindings cheap through metadata checks. Wake on activity and finalize on observed completion with one delayed retry at the next tick. For already open sessions publish available lifetime data but limit dated results to source days intersecting enabled periods, including the activation day. Respect the source calendar across daylight saving changes. Live-only requests continue without retained state when history is off.

Every 24 hours reconcile today and six preceding source dates intersected with collected or imported coverage. Every seven days check older imported coverage only. Persist due times across restarts, coalesce missed ticks into one catch-up, skip absent scopes and merge overlapping checks. Reconcile now uses the same restricted union, including older collected periods on manual request. Only explicit import can add historical ranges. Track outstanding failures separately for retry even after the rolling window moves. Keep scheduling defaults internal.

Serialize writes per binding. If a live write wins while import runs, reject the stale result and refresh the affected source before committing. Reuse matching in-flight work only across equal scope, command, source version, calendar and pricing context. Explicit refresh rechecks freshness. Yield between bounded batches for live work. Interrupt on disable, shutdown or access loss and preserve only authorized resumable state. Unchanged results do not advance accounting revisions.

## Import worker

Replace the page-by-page loop in `server/import.go`. A run has three phases, all persisted in the checkpoint.

**`scanning` and all-time step.** Walk every snapshot page through `readUsageTargetPage`, then build an in-memory index of eligible targets keyed by `SubjectBinding`. Source rows are matched to each target with `sessionMatches` on the target's `ExternalSessionID`, so two eligible sessions that share one transcript inside a scope keep separate ranges and writes.
Build one combined lifetime and daily snapshot of eligible sources with the scoped reader. For each target, select rows with the existing `sessionMatches` rule and call `persistTargetUsage` with empty `usageCoverage`.
Count found, imported, missing, and skipped by `SourceScopeStatus`. Merge each eligible target's import date range into a sorted, non-overlapping interval list.
The import range is the trusted range when both bounds are known. When a start is known and the session has no end, the import range runs from that start to today, so an open eligible session still receives daily history. A target with no known start contributes only lifetime usage. The extension exists only in the import index; `trustedTargetDateRange` keeps its two-bounds rule for current-target callers.

**`daily` step.** Walk the merged intervals one day at a time. Read the day from that same snapshot and match its rows against the index. Never invoke a report per date. For each matched target whose range includes the day, call `currentSourceTarget` with the target's binding and then `persistTargetUsage` with that day's coverage. A row with no match in the index is ignored. A matched target with no row for the day is not visited, so a day with no rows writes nothing.

**`completed`.** Save counts and finish the run.

The index is rebuilt after a restart, because the immutable snapshot makes the rebuild deterministic. It holds only target identifiers and date bounds.
`validateUsageSnapshot` runs before each report. `currentSourceTarget` runs before each write. An `errUsageSourceUnavailable` or `errUsageScopeChanged` result reclassifies that target as skipped and removes it from the index. A denied snapshot still discards the checkpoint.

Use a distinct finite import deadline at both caller and subprocess, calibrated against the cold benchmark. Keep the 120-second interactive limit. Bound retries with backoff and cancel the subprocess when its last waiter leaves. Rebuild lost temporary aggregates after restart from revalidated sources and continue at the saved step.

### Checkpoint

Evolve the released version 3 of `historicalImportState` compatibly, stored in the existing `workspace` state scope:

- `RunID`, `Status`, `Phase`, `SnapshotID`, `SnapshotUpperBound`, `ScanCursor`.
- `Intervals`, `NextDay`, `DaysTotal`, `DaysDone`, `DayAttempts`, `DaySecondsTotal`.
- `SessionsFound`, `SessionsImported`, `SessionsMissing`, `SessionsSkipped`.
- `StartedAt`, `FinishedAt`, `LastSuccessfulAt`, `LastError`.

Test migration from released checkpoints. Preserve valid queue position, completed counts and resume cursors. Surface invalid checkpoints for explicit recovery without resetting accepted data or starting a scan.
The checkpoint holds no usage amounts and no transcript content. `usage_state_privacy.go` keeps enforcing that boundary.

## Worker lifecycle

One worker per plugin process runs one import at a time to bound source load across workspaces.
Add a plugin-scope `import-queue` state value containing workspace IDs in start order.

| Trigger | Result |
| --- | --- |
| Start, no active import | Append to queue and start the worker |
| Start, another workspace active | Append to queue with status `queued` |
| Start, same workspace active | Return current status |
| Cancel | Set `cancelled`, remove from queue, and cancel the context only if this workspace is active |
| Plugin start (`SetHost`) | After state cleanup, start the worker if the queue is not empty |
| `Close()` | Set an internal `shuttingDown` flag and cancel the context. Do not write a terminal status |
| Disabled collection | Set `disabled`, keep position, and remove from queue. Starting again resumes |
| Worker finishes a run | Remove from queue and start the next entry |

Replace `importCancel` and `importWorkspace` with one active-run record holding workspace, run ID, and cancel function.
Every exit from the run function passes through one deferred `settle(result)`. It writes `failed` when no terminal status has been written, except during shutdown. This removes the silent returns in the current loop.
A state write failure retries `settle` on a short background context, then logs the error. A running status left by a crashed process is resolved by the restart rule above.
A failed config read is not a disabled collection setting. The worker waits and retries it; only an observed `false` stops the run with `disabled`.
`DayAttempts` resets after a successful day. Three consecutive failures produce `failed`, with position kept. Start on a `failed` or `disabled` checkpoint resumes; Start on `completed` or `cancelled` begins a new run.

### Shared blocking work

The plugin worker is the only caller that owns an import report. Its context is the active-run context. An interactive request never joins a long import subprocess. If matching bounded reads share work in `reportCoordinator`, cancellation leaves the read running while another authorized waiter exists. If the import is the last waiter, the existing `wait` logic cancels the process.
Verify this boundary with a test that cancels the import while a composer waiter is blocked on the same scope, and asserts the composer still receives the result.

## Status contract

`historicalImportView` carries only what the card renders:

`workspace_id`, `status`, `phase`, `sessions_found`, `sessions_imported`, `sessions_missing`, `sessions_skipped`, `days_total`, `days_done`, `current_day`, `eta_seconds`, `last_successful_at`, `undated`, `last_error`.

`status` is one of `not_started`, `preparing`, `queued`, `running`, `completed`, `failed`, `cancelled`, `disabled`, `unsupported`.
`unsupported` now means only that the Host lacks retained usage. It is never used for an ineligible session.
`eta_seconds` is omitted until `DaysDone` in this run reaches 3. It is the average elapsed time applying a day multiplied by the remaining days.
`last_error` stays the existing fixed public message.
A status read never runs target discovery or creates a snapshot. A checkpoint without a snapshot returns the current state; the verified action context already proves workspace access, and only the worker captures membership.

## Settings card

Read collection start, imported ranges or gaps, last successful sync and reconciliation from authorized status without running a source command. Distinguish never imported, partial, running, disabled and failed. Keep Import history available before backfill. Show Reconcile now for existing coverage and label the explicit full reread separately as Rebuild history with scope confirmation. Rebuild rechecks existing coverage only. Disable duplicate actions while busy. Show localized recovery and last success after errors. Both layouts keep actions and coverage accessible.

Keep `makeHistoricalImportSettings` and its 2-second poll in `ui/bundle.js`. Poll while the status is `preparing`, `queued`, or `running`.
Use `host.ui.Progress` with `value` and `max` during the daily step, and no value during earlier phases.
The import action is Import history, Cancel while active or queued, Resume after `failed` or `disabled`, and Import again after `completed` or `cancelled`. Import again discovers missing history and changed sources. Reconcile now and Rebuild history stay within existing coverage.
The layout is one column on every width. Actions keep the existing `min-h-11` touch target, and status text uses `aria-live="polite"`.
New copy goes in `IMPORT_TRANSLATIONS`, which covers the plugin's `en` and `pt-pt` catalogs.

### Repeated runs and recovery

For AC-COSTS-USAGE-IMPORT-003.8 and AC-COSTS-USAGE-IMPORT-003.9 start a fresh snapshot after completion and preserve the cursor only on resume. In the Session Cost repository compare the first and repeat paths at `importIndex.add`, `currentSourceTarget`, `writeImportTarget` and `skipImportTarget`. Distinguish invalid source evidence, changed binding, missing local data, unchanged accepted membership and transport failure. Revalidate permission and scope before reusing prior work. Count a verified unchanged match once as successful with wording that includes current sessions. Keep unsafe targets excluded. Retain the last checkpoint on retryable failure. Never infer success from a previous run alone or publish binding details.

The plugin settings action should return the effective collection state alongside authorized workspace status. A disabled action offers the exact setting to enable. Recheck on start to cover stale settings and handle conflicts without parsing HTTP text. Keep cancel available. Re-read status after save, restart and workspace changes, discarding late responses for another scope. Format stored timestamps for the active locale without modifying persisted values.

The current Host context exposes workspace IDs. Reuse an authorized public label source if present. Otherwise add an optional read for display names restricted to the same visible workspaces, with rename, removal and lifecycle invalidation. Keep IDs as selection keys and disambiguate duplicate labels. On older Hosts use a localized current-workspace label and shortened identifier fallback. Never read private store state from plugin code or grant broader workspace access. Follow SDK release compatibility checks for public changes. No new history store or migration.

## Per-session isolation

Add a helper that classifies `resolveUsageTarget` errors: `errUsageSourceUnavailable` and `errUsageScopeChanged` are per-session, and everything else aborts the pass.

In `collectOnce`, a per-session result marks the pending entry `Skipped`, keeps it for rechecking while the session is active, and excludes it from `eligible`. A terminal skipped session is removed from `Pending`. If no session is eligible, no report runs.
Remove pending entries that have no `SubjectBinding` and no live session, which currently stay in the checkpoint forever.

In `unavailableSource`, add `ReportError="source_ineligible"` for those two errors. The composer maps it to the new safe-attribution copy.
Live calculation for eligible existing sessions needs no change beyond core adoption.

## Native usage on existing sessions

`BackfillUsageHistory` runs `BackfillUsageSourceAdoption` before any source page. Native backfill needs an eligible binding, so adoption must finish first, or eligible sessions record a permanent gap.
A successful native retention deletes that event's `usage_history_migration_gaps` row under both record-key forms: `usage_event_id` and the ledger row ID.

Deletion of an event that stays ineligible is allowed only when the `source-adoption` cursor is complete and a native gap row exists for the event. `preserveNativeUsageRowTx` and `requireNativeUsagePreservedTx` share that check. Before adoption completes, they keep failing with `unpreservedNativeUsageError`, so deletion stays retryable. See AC-COSTS-USAGE-HISTORY-007.11 and 007.12.

## Live cost with Usage History off

When `features.usageHistory` is off, the authenticated action relay can attach an optional `LiveUsageSource` to `VerifiedActionContext`. The plugin opts in on a task-scoped action through `live_usage_source: true` and needs `api_read: session_usage`. The relay derives the workspace, task, and session from the authenticated action context. The composer supplies only its Kandev IDs and refresh intent.

The Host resolves one extant session in a read transaction. It checks transcript and fork evidence, committed transfers, indexed live and running transcript lookups, and existing source guard and erasure evidence. Only a transfer audit entry that records a completed transfer changes live eligibility. The lookup reads retained ownership and guard metadata to reject unsafe sources and creates no subject, grant, guard, or adoption evidence. A previously unseen but eligible local session can return live usage before any retained migration has run.

The context carries an eligible transcript ID, a no-transcript state, or an ineligible state. The relay uses the existing action deadline and rechecks caller access, session incarnation, and source before releasing the plugin response. A changed scope or transcript invalidates the response. Lookup failures use the action error path. The field is absent with Usage History on or on a Host that predates the field.

When the field is present and eligible, `session-usage` reuses the bounded toolbar report coordinator and the normal cost response. Each composer request, including polls and refresh, uses its current Host proof before it can read the in-memory report. The live path checks Tokscale report membership without reserving or quarantining retained membership. It neither requests saved measurements nor publishes observations. A no-transcript or ineligible reply uses the existing composer state without running Tokscale.

When the field is absent, the composer uses its existing retained path. A Host that returns `Unimplemented` on that path shows the existing compatibility message. The retained API continues to gate background collection and import. Its compatibility guidance still names the required Host version and feature toggle.

## Failure and security

- Import writes use `Report`, so existing scope, ownership, and idempotency checks still apply.
- An ineligible session's `ExternalSessionID` is already withheld by `retainedTarget.dto`, so its transcript cannot be matched.
- Adoption's transfer rule relies on `task_transfer_audit`. A cross-organization workspace move that left no audit row cannot be detected. In that case `usageSourceScopeUnsafeTx` still blocks a transcript shared across scopes, and the adopted session keeps unknown actor attribution.

## Observability

Add these registered counters beside the other usage history metrics: `usage_source_adoption_total`, labelled by the closed set `adopted`, `no_transcript`, `forked`, `unsafe`, `transferred`. No task, session, or workspace identifier is a label.
The plugin logs phase changes, elapsed time, files checked, files parsed, unchanged skips and pending retries without session or transcript identifiers, paths or source contents.

## Related decisions

- [Usage source adoption](../../../decisions/2026-11-01-usage-source-adoption.md)
- [Retained usage history](../../../decisions/2026-10-28-retained-usage-history.md)
- [Live Session Cost and Usage History](../../../decisions/2026-12-11-live-session-cost-without-history.md)

## Current-session refresh extension

[Workflow usage consistency](workflow-usage-consistency.md) defines the planned
production and plugin missing-setting defaults and bounded enabled-hover
collection. It does not alter historical import, disabled behavior or ownership
proof requirements.
