---
status: current
system: system-page
created: 2026-12-17
requirements:
  - REQ-SYSTEM-PAGE-DATABASE-CLEANUP-001
  - REQ-SYSTEM-PAGE-DATABASE-CLEANUP-002
  - REQ-SYSTEM-PAGE-DATABASE-CLEANUP-003
  - REQ-SYSTEM-PAGE-DATABASE-CLEANUP-004
  - REQ-SYSTEM-PAGE-DATABASE-CLEANUP-005
  - REQ-SYSTEM-PAGE-DATABASE-CLEANUP-006
---

# Database cleanup system design

## Purpose and boundaries

System page coordinates administrator consent and reports results. Tasks owns eligibility, protected work and Git refs. Costs owns [usage history](../../costs/system-design/usage-history.md). Platform owns [delivery retention](../../platform/system-design/backend-agent-delivery-retention.md). Reuse those decisions in the UI, CLI and scheduler.

## Requirement mapping

| Requirement                          | Design section                        |
| ------------------------------------ | ------------------------------------- |
| REQ-SYSTEM-PAGE-DATABASE-CLEANUP-001 | Permanent usage preservation          |
| REQ-SYSTEM-PAGE-DATABASE-CLEANUP-002 | Storage and cleanup estimates         |
| REQ-SYSTEM-PAGE-DATABASE-CLEANUP-003 | One-time cleanup and disk reclamation |
| REQ-SYSTEM-PAGE-DATABASE-CLEANUP-004 | Schedule continuity                   |
| REQ-SYSTEM-PAGE-DATABASE-CLEANUP-005 | Storage and analysis workspace        |
| REQ-SYSTEM-PAGE-DATABASE-CLEANUP-006 | Review, execution and recovery        |

## Permanent usage preservation

Use an allowlist of owner operations, never generic age-based table deletion. Preserve tasks and task_sessions including usage rollups. Deleting a task cascades task_usage_events and deleting a session nulls attribution. Forbid both paths. Preserve immutable usage_event_id, source and billing fields, raw versus normalized counts, rate versions, native and imported observations, identity bindings, revisions, daily projections and their rebuild inputs. Preserve unknown versus zero. Never reprice or sum overlapping sources. Never put usage data in a cleanup category, including when features.usageHistory is off. Keep existing explicit erasure authority separate.

Use models.ReduceToolPayload only for recognized removable fields and matching incremental chunks. Compare protected metadata before writing. Retain any sole or uncertain accounting evidence, including unprojected delivery input. Enforce the guard inside owner transactions for all entry points. Skip on budget exhaustion, reactivation, pending capture, missing attribution or lease conflict. Test sorted per-event equality plus Costs query equivalence over frozen fixtures and after backfill. With concurrent ingestion compare the original event cohort and verify new events appear once. Avoid a full ledger scan on production writes.

## Storage and cleanup estimates

Extend database.Stats with sampled-at, per-source availability and page_size times freelist_count. Record at most one comparable aggregate size sample per database per UTC day for 90 days. Reset comparison after restore or database replacement. Show change only with two comparable samples. Allow an optional local size warning threshold, off initially. Distinguish database, WAL, backup directory and recognized recovery files without following arbitrary paths. Reuse backup management. Never delete or count backups as cleanup gains. Show unknown where files cannot be measured.

Read cheap file facts first. Defer expensive table and index inventory to cancellable background work. Use supported page statistics where available, fall back to labeled logical sizes and unclassified space. Never add nested totals. Evaluate redundant indexes against actual query plans and write cost on a large synthetic fixture. Keep indexes until separate evidence supports removal.

Under /api/v1/system/database/cleanup register GET on authenticated group g for sanitized status. Members see capabilities, measurements and phase only, without candidate identities, operation handles, backup locations, receipts or actor details. Admin GET may pass an exact `run_id` to look up a retained receipt in `RunHistory`; return `run_lookup={run_id, retained}` and an explicit `retained=false` result once the receipt is no longer retained while keeping the latest-run view for clients that do not name a run. Register POST /analyze, /runs, /cancel, /shrink and revision-checked PUT /schedule on admin with ScopeOrgSettingsManage. Request replay returns the accepted run for an identical preview, backup choice and shrink confirmation, and returns 409 conflict when the same request ID is reused with different confirmation fields. Require the same scope for backup download. Reject unauthenticated access in auth mode and return 403 for member writes before parsing or starting work. Hide mutation controls in member views. Extend existing system routes, API domain and job tracking. Use SQLite only in the unified executor. Return capabilities and retain supported legacy paths on other engines. Return counts, logical bytes, archive bytes, skipped reasons, coverage, selected cutoff instants and generation per category. Never return message bodies, raw paths or usage facts in progress.

Scan one bounded keyset page per transaction with captured upper bounds and existing row, byte and time limits. Share an ordered message cursor across both predicates, credit a matching message once and count its incremental output once. Keep the existing task inactivity rules for broader scope and HistoryTaskEligible for finished or archived scope. Default to finished or archived. Protect active, queued, pending and recently changed work in both. Show the wider inactive scope only by explicit selection. Use UTC days for new presets with strict older-than for activity and inclusive completion for successful jobs. Preserve existing calendar semantics on migration. Use the same frozen cutoffs for preview and execution.

Delegate diff expiry to HistoryService with owned-ref verification and retry. Separate SQL from Git bytes. Reduce successful job snapshots through dataretention, retaining archive evidence. Expose eligible obsolete plan revisions, duplicate snapshots, orphaned payloads and settled delivery data under Advanced, initially unselected. Reuse maintenance candidate queries with HEAD, ancestry, replay and receipt protections. Provide additional age floors only where trustworthy timestamps exist. Drain bounded pages to completion or mark partial. Unsupported categories stay disabled. Never run the offline command against a live server.

### Slow preview reads

In Service.stepAnalysis, treat a nonterminal, empty page with the same cursor and both Partial and LimitReached as a possible read budget expiry. The SQLite adapter sets these flags from the 250 ms page deadline. Retry the same read at most twice within this step, capping MaxRows at 25 then 1 without increasing configured limits. Keep MaxBytes, scope, cutoffs and cursor fixed. Carry forward first-page upper bounds even before the first successful commit. On progress return to normal paging. Never advance past an unread row. An advancing page with only skipped rows still counts as progress.

Discard uncommitted attempt counters. Merge only the accepted page through the existing transaction and manifest deduplication. Recheck cancellation, operation identity, generation and context between attempts and at commit. Handle database changes and errors immediately. An inconsistent page or exhausted retries still fails closed with analysis_stalled and invalidates the manifest. Record category, attempt count and elapsed time on exhaustion without identifiers or payloads. Do not retry apply operations. Leave the existing status contract and review interlock intact.

For accounting parity, exercise the unified one-time run after recovery with both native and plugin:kandev-session-cost observations. Compare session_usage_measurements, session_usage_buckets, observation identities and attributed usage before and after cleanup. Keep undated all-time measurements separate from daily buckets. Cleanup must never require the original transcript to recover accepted measurements.

## One-time cleanup and disk reclamation

Persist a versioned operation in the existing system store with request ID, actor, database identity, normalized selection, frozen cutoffs, policy revision, cursor, phase, counts and timestamps. Keep the active candidate manifest through its run, then discard it and retain only recent terminal summaries. Issue a single-use preview ID valid for 24 hours or until relevant scope, source generation, policy or maintenance changes. Bind execution to the observed candidate set using per-page identity and version digests, revalidate before mutation and conservatively skip changed pages. Never admit new candidates. Incomplete previews cannot run. Require admin checks on every transition and deduplicate requests transactionally. Reject conflicts with fresh status.

Use the shared maintenance guard, releasing it before calling another guard-owning operation. Serialize workers by durable operation claim. Reuse verified snapshot preparation, default on, and require explicit acknowledgement to skip. Check free space on each relevant volume before backup and again before shrink. Budget the backup plus WAL growth and conservative SQLite temporary rewrite headroom (twice the current database size plus reserve for shrink). Unknown capacity blocks that stage. Backups must complete and verify before the first destructive batch; keep the maintenance lease from verification through the first destructive commit and re-verify a resumed run before its first page. A protected backup failure never falls through to skip. Standalone administrator VACUUM advances the cleanup generation so existing previews become stale, while cleanup's own shrink keeps the generation of the run that performed the rewrite.

Commit mutation and cursor together. On cancellation stop between batches and disclose committed effects. Recover persisted work on restart only with valid authorization and verified preparation, otherwise pause for review. Drain owned Git intents safely. Offer optional shrink off by default after a successful manual run, using database.Service.Vacuum under its own guard. While SQLite is rewriting explain write contention and disable cancellation. On ambiguous restart remeasure and require explicit retry. Never retry deletion to retry shrink. Refresh cached statistics and compare measured file sizes, WAL and new backups on the same volumes. Label unavailable or concurrent net deltas, including increases. Emit phase, duration, count and skip codes without sensitive labels.

### First backup of repository history

For AC-SYSTEM-PAGE-DATABASE-CLEANUP-003.3, a common Git directory can supply objects before any archive installation. In GitHistoryStore.archivePack ensure the configured root exists with os.MkdirAll and mode 0700 before os.CreateTemp, matching archive installation. Reject an unconfigured root. Keep bounded packing, deferred removal, retryable I/O classification and source verification. Never substitute empty history. Keep snapshot publication rollback and stop backupRun on failure. No startup write, migration or new API.

### Shared repository packs

For AC-SYSTEM-PAGE-DATABASE-CLEANUP-003.4, PublishRetentionBackup groups the snapshot inventory by source repository: the common Git directory, or the archive source ID. Each group becomes one pack holding the union of the endpoint commits and the tree closures of all its turns. A pack per turn repeats almost the whole repository each time, so its cost grows with turns times repository size.

List the closure with `git rev-list --objects --no-object-names --stdin` over the unique endpoint trees and add the commits. Passing commits to rev-list would pull in full history. Stream pack-objects output to the staged file while hashing it, so no pack is held in memory. The 32 MiB pack and 200,000 object limits protect archives received from executors. Keep them on Import and do not apply them to backup packs, which are bounded by the measured free space instead. Use one deadline per repository, sized for large repositories, and honor cancellation.

Manifest version 3 lists packs, with file, digest, size, hash algorithm and object count, and turns that refer to a pack by digest and keep their endpoint identities and receipt digest. Version 2 backups stay verifiable and restorable. Older builds reject version 3 with the existing unsupported-version error.

Before packing, check every endpoint with one `cat-file --batch-check` per repository. A turn with a missing endpoint or an incomplete tree closure goes to the manifest's `unavailable` list with its identity and receipt digest. It has no pack entry. Verification requires that turns plus unavailable entries equal the snapshot inventory exactly. An unreadable repository, a timeout or any other error is not a missing object and fails the backup. Return the unavailable count in the receipt and in the run's backup result.

Verify each pack once: index it in a temporary repository, prove connectivity of all endpoint trees with one rev-list, then compare endpoint identities in one batch. Restore installs each pack once per retained source with index-pack, then records the refs for its turns.

Run the endpoint check before copying the database, so an unreadable repository fails in seconds rather than after the copy. Publish the sidecar while the snapshot is still in its staging directory and rename both into place last. SQLite side files then disappear with the staging directory on every failure.

The capacity check runs in the prepare phase of the run. Add twice the measured `rev-list --disk-usage` total of the grouped closures to the database and WAL sizes. The status endpoint keeps its cheap estimate and never starts Git.

## Schedule continuity

Store a versioned schedule alongside the existing policies. Atomically claim scheduler ownership before legacy workers start. Preserve original predicates, cadence, next due times, age units, approved revisions and preparation receipts as compatibility rules. Let active legacy work finish before switching. Block migration on ambiguous state and report the reason. Keep legacy reads and links, reject competing stale writes after adoption. Prevent older workers from resuming obsolete approvals by disarming the legacy records transactionally after preserving their exact scopes. Rollback leaves automation paused for review. No automatic catch-up beyond a single due pass. Serialize due and manual work and rescan after each mutation.

New schedules are off. Show existing rules explicitly until the user previews and confirms replacement. Schedule changes require separate revision and backup consent. Run approved categories every 24 hours while running. Do not schedule shrink or inherit a manual backup waiver. Retry failed preparation only with valid approval. Record last outcome, next check and disabled reason.

## Storage and analysis workspace

Replace the two cards in DataLogsSettings with a single database view. Move BackupsTable to a dedicated Backups tab and route its existing target there. Keep Logs and both cleanup deep links. Use the existing query provider, shared draft and operation-ID keyed polling. Display skeletons only for missing sources. Preserve prior measurements with age during refresh. Drop older responses after edits. Present 7, 30, 90 days and custom per-category ages. Preview defaults to 30 days, with no standing authorization. Show exact scope and exclusions. Announce phase changes politely. Display counts without a percentage when the denominator is unknown. A connection loss means reconnecting, never success. Cancel by operation ID. On empty results offer a different cutoff. On stale or partial results offer fresh analysis.

## Review, execution and recovery

Separate review from analysis. Show selected categories, cutoff, protected accounting, losses, backup destination and space, full-restore consequences, shrink cost and explicit one-time action. Invalidate estimates on mutation. Replace the review with progress and a terminal receipt, keeping separate backup, cleanup, shrink and net outcomes. Return focus to the initiating control on dismiss. Reuse i18next across supported locales. Desktop uses compact rows and dialog. Phone uses stacked rows, inset picker and review drawers with scrollable body, safe-area footer and 44px targets. Support keyboard, zoom, long translations and both themes. Reconnect from persisted status on reload.

### Simple by default

For AC-SYSTEM-PAGE-DATABASE-CLEANUP-005.3 and 005.4, the card shows in order: the current or latest outcome as a single line, a storage line with database and backup sizes, the cleanup action and the automatic-cleanup row. Move timestamps, WAL, reusable space, recovery copies, growth, the backup retention note and the size warning into Details. An active size warning still appears on the page.

Options is a collapsed disclosure with task scope, the available categories and custom ages. Its label gains a short summary when the draft differs from the defaults. Filter out categories whose capability is unavailable, both here and in the schedule editor. delivery_data stays unavailable because background delivery retention already removes settled records and no exact-identity apply path exists.

The analysis states share one slot: action, progress with Cancel, or total with Review. Omit the disabled Review button and the instructions explaining it. One pure function maps a run to its outcome headline, tone and single action. The page and tests share it.

Review shows one row per choice. Show details reveals cutoffs, counts, destination and restore consequences. The shrink check uses free space minus the backup requirement when backup is selected. This is a client-side calculation on existing status fields.

### Cleanup presentation

For AC-SYSTEM-PAGE-DATABASE-CLEANUP-005.3 and AC-SYSTEM-PAGE-DATABASE-CLEANUP-006.3, compose AdminSections from the existing controller and workspace. Put active work and the latest terminal result ahead of storage and analysis; when no run is active or terminal, storage starts the page. Move focus to accepted work when the review surface closes, and move the run region into view when its state changes or a saved run is restored after reload. Show the terminal result expanded on entry and after reload; collapse it only while new work runs. When a newer analysis supersedes a run, hide retries for that older run and keep the Review action available. Do not lose a failed shrink retry. Resolve by operation identity, never arrival order. Reuse polling and freshness guards. Offline, pending or invalidated previews cannot submit.

Use a single settings surface with section dividers, aligned tabular amounts, restrained status colors plus icons and text. Use compact timestamps; collapse matching source times to one updated label and retain differing times and WAL in Details. Keep backup management, warning and schedule state discoverable. Pair age and scope above selectable rows, align eligible counts and bytes with categories, and summarize protected data and skips. Wrap category amounts below labels on phones. Use indeterminate activity with real counts where known. Put one primary action beside the current summary.

Use CleanupDialogShell across review, custom ages, details and schedule editing. Lead review with impact, then scope, permanent losses and protected data; place backup destination, capacity and restore consequences with the backup choice, and shrink capacity and write impact with the shrink choice. Keep risks visible, one scrolling body, stable heading and reachable safe-area actions. Return focus to the trigger or to progress after submission. Prevent duplicate announcements by routing errors to the open dialog or active panel once. Show one terminal headline and the next step, with technical measurements in expandable details. Only claim zero removals from confirmed untouched state. Require a verified successful backup to mention its contribution and never infer causation from a positive delta. Use safe localized messages for unknown failures. Preserve member redaction.

### Result dismissal and schedule row

For AC-SYSTEM-PAGE-DATABASE-CLEANUP-005.5, store the dismissed run ID in localStorage per signed-in user and database identity, using the key scheme of the size warning. Keep one ID, because the page shows one run. Hide the run region when the finished run has that ID. Offer the control for every finished run except one whose single action is Retry shrink. Move focus to the period control. If storage is unavailable, hide the result for the current visit.

For AC-SYSTEM-PAGE-DATABASE-CLEANUP-005.6, the workspace records whether changeDraft ran. A mismatch between the default draft and the last operation is a changed selection only after an edit. Otherwise it is the plain first-check state. A mismatched estimate still cannot be reviewed.

For AC-SYSTEM-PAGE-DATABASE-CLEANUP-004.2, the schedule heading carries an On or Off badge and replaces the repeated state sentence. The badge shows On while the unified schedule or any preserved rule is enabled. When no preserved rule is enabled, show one count line and Review. Otherwise show one row per enabled rule with its name, removed categories with ages and next check, then the count of paused rules. Review opens the existing schedule editor with its replacement warning. No API change.

### Structured GitHub results

For AC-SYSTEM-PAGE-DATABASE-CLEANUP-001.3, ReduceToolPayload takes a rule set. The extended set also accepts a structured output when the generic tool name starts with `codex_apps/github.` and its action starts with `fetch`, `get_`, `list_` or `search_`. Match the action as a whole identifier, not anywhere in the name. The accounting guard ignores attribution-only keys such as `created_at` inside that output, because GitHub objects carry them. Usage, token, cost, model and provider keys inside it still block removal. The guard for the rest of the document is unchanged.

For AC-SYSTEM-PAGE-DATABASE-CLEANUP-001.4, a reviewed one-time run uses the extended set. A saved schedule records the rule-set version that it approved. Preserved legacy rules, the legacy services and schedules without a version use the original set. The preview records its rule set, so an estimate made before the upgrade becomes stale.

Removal also covers compressed command output. See [retained detail storage](../../tasks/system-design/retained-detail-storage.md#removal-of-compressed-detail).

## Owner interfaces and enforcement

Extend system.Wiring with CleanupCandidates, a narrow live adapter with PreviewPage(ctx, selection, cursor, upper, limits) and ApplyPage(ctx, tx, approvedPage). Compose it in internal/backendapp/main.go alongside historyCompactorAdapter in turn_changes_runtime.go, using the existing task repository. cmd/kandev/main.go remains the launcher. Missing adapters disable affected categories. Never call maintenance.Run, offline execute, unrestricted CompactOnce or RunAgentDeliveryRetentionBatch to execute a reviewed selection.

Carry a required scope enum through the preview ID, schedule, HistoryService, HistoryRepository, ListTurnHistoryRetentionCandidatesPage, ExpireTurnHistory and expireTurnHistorySet. Use HistoryTaskEligible for finished_or_archived and PayloadTaskEligible only for explicit inactive or equivalent legacy approval. Reject unknown scopes. Use the same predicate on discovery and inside the writer transaction. Skip if it no longer holds. Apply pending preservation, reader lease, queue and active-work protection in both modes. Keep immutable Git object identity and expiry intent until owned-ref cleanup completes. Analysis includes tasks with diffs but no tool rows.

Capture a per-category upper bound and stable keyset order, including a task and revision cursor for plans. Extend the existing repository queries with bounded pagination and exact-ID operations. Store server-private pages of category, immutable key, task owner, version or relevant field hash and expected ref OID under the preview ID. Bind the page digest to that ordered manifest and selection. Validate the digest before applying. Never reconstruct membership from totals, current matches or upper bounds alone. At most 200 rows and 4 MiB per page, honoring tighter owner limits. Skip oversize items explicitly. Re-read only listed keys, compare versions and ownership, and repeat eligibility inside the same short write transaction that advances the durable cursor. Skip vanished or changed rows without substitution. Roll back cursor and mutations together. Discard abandoned manifests on cancellation, invalidation or expiry.

For duplicate snapshots recheck canonical survivor and digest. For plan revisions recheck task scope, HEAD and ancestry. For orphan payloads recheck zero references. For delivery extend the existing preview and commit paths to consume exact approved event or prompt identities under existing retirement, projection, receipt and replay barriers. Do not advance the global sweeper cursor past unreviewed work. Keep ordinary background delivery retention independent. Categories without safe identity checks stay unavailable.

### Accounting guard

In ReduceToolPayload compare structured JSON by path and lossless value before and after reduction, including root, normalized, normalized[kind] and result. Protect usage, token_usage, usage_event_id, model, provider, cost, cost_subcents, tokens_in, tokens_out, tokens_total, tokens_cached_read, tokens_cached_write, tokens_thought, reasoning_output_tokens, reported_total_tokens, reported_cache_write_tokens and every additional field of the native usage event contract wherever present. Preserve nulls, missing fields, precision, arrays and unknown siblings. Allow differences only at existing removable tool paths and the payload_retention marker. Reject a removal that contains protected fields, ambiguous structured evidence or an unknown accounting shape. Skip its linked chunks too. Do not pattern-match arbitrary terminal prose. In agent_delivery_retention event and prompt commits, require durable projection and equivalent usage admission proof for accounting-bearing envelopes, including source identity and values. Missing or uncertain proof yields a protected skip even when collection is disabled. Compare stable native and authorized retained reads independently after all entry points.

## Runtime lifecycle and compatibility

Start cleanup.Service once in system.Service.StartBackground. StopBackground closes admission, cancels and joins scans, batches and pending preparation, waits for noninterruptible work and releases maintenance leases before pool shutdown. Include it in DatabaseQuiesce and RestoreQuiesce before reset or restore takes the writer. Fence admission before waiting to avoid lock inversion. Call InvalidateDatabase on replacement, clear scan caches, growth samples, preview manifests and approvals tied to the previous database generation, and reject late callbacks. Use a generation outside the restored snapshot or invalidate all restored previews on boot. Resume only after normal service initialization. Test reset and restore during both scan and commit.

Keep the production adoption hook dormant until the integrated UI ships. Before adoption the existing routes remain authoritative. After adoption both legacy GETs remain sanitized compatibility projections. On /database/tool-payload-retention and /database/archived-data-retention reject authorized PUT and POST /analyze, /run, /cancel and /cancel-preparation with HTTP 409 and code cleanup_policy_adopted, without dispatch. Add the tool cancel-preparation compatibility route only for adopted instances, since the current tool handler lacks that route. Keep 403 precedence. Return a link to the new settings surface. Never reinterpret an old request as new consent.

## Storage details and capacity

Keep existing fts5 builds. Default Details to logical message content, metadata, payload and snapshot totals. Label index sizes and physical attribution unavailable when dbstat is absent. Never subtract logical values from allocated bytes. Use optional physical breakdown only after a capability probe. Extend GET /api/v1/system/database for cached facts and per-source status. Reuse authenticated POST /database/refresh for coalesced logical refresh. Return a generation for polling GET. Closing Details aborts local requests and polling only. Shared scans end on their existing budgets, invalidation or shutdown. Only POST /database/cleanup/cancel with matching job ID cancels a cleanup scan.

Reuse [database footprint](storage-database-footprint.md) and databasestore. Count the entire database sibling backups/ tree once, including `kandev-pre-reset-*.db` and `.db.history` directories. Recovery copies include only sibling `<database>.pre-compact-<UTC yyyyMMddTHHmmss.nnnnnnnnnZ>.bak` and `<home>/recovery/kandev-recovery-<yyyyMMdd>/kandev-before-offline-repair.db`. Reject symlinks, path escapes and nonregular leaves. Deduplicate file identities with live, WAL and backup precedence. Unknown access is unavailable, never zero. No recovery deletion.

For CreateForRetention include the full PublishRetentionBackup object set, even outside the selected cutoff. Reserve a conservative upper bound for complete .db.history packs, manifest and staging alongside the database snapshot and WAL. Use a bounded counting pass over the frozen object set if necessary. Refuse unknown requirements or changed object sets before mutation. Verify sidecar integrity and measure its final footprint in the receipt. Recheck remaining capacity for vacuum separately.

## Navigation and controls

Database, Backups, Logs is the tab order. ArrowLeft from Logs focuses Backups. Route /settings/system/backups, the old database backup fragment and discovery to ?tab=backups#setting-system-backups. Preserve system-backups-row there. Resolve both old retention fragments and discovery IDs to one cleanup anchor on Database without duplicate search hits. Migrate tests off old card selectors.

Keep system-database-card on Database. Below scheduling show an always reachable Database maintenance section with Run vacuum, Run optimize and a separate danger area for Factory reset. Retain original selectors, job indicators, confirmations, unsupported states and permissions. Details opens the driver, path, schema, WAL help, metadata freshness and logical totals with retry, preserving system-db-\* selectors. Keep current masking rules. On phones use scrollable drawers and stack maintenance actions. Store an optional positive GiB threshold in localStorage per origin, signed-in user and opaque database identity. Default off. At or above the threshold show a local warning with Edit and Disable after a fresh sample. Never trigger deletion. Mark stale values and handle unavailable storage explicitly.

Expose task scope beside the period. Selecting inactive warns that old open work can qualify. Custom opens independent category ages in a dialog or phone drawer. Repeat scope, effective ages and any wider-scope warning in the confirmation. Every edit invalidates approval.

## Related decisions

- [Independent authorization](../../../decisions/2026-12-17-database-cleanup.md)
- [Retained usage](../../../decisions/2026-10-28-retained-usage-history.md)
- [Snapshot safety](../../../decisions/2026-10-12-separate-sqlite-backups-from-compaction.md)
