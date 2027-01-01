---
status: draft
system: costs
requirements:
  - REQ-COSTS-USAGE-CONSISTENCY-001
---

# Workflow usage consistency

## Ownership and mapping

Costs owns this vertical contract. AC .1 maps to Panel access; .2 to Defaults;
.3 and .6 to Collection; .4 to Read reconciliation; .5 to Presentation; .7 to Step
attribution; .8 to Bounded collection;
.9 to Agent-reported and plugin usage.
The change extends the existing retained selector rather than introducing a
third accounting store. See the [decision](../../../decisions/2026-12-29-workflow-selected-usage.md).

## Current boundaries

`service.GetTaskWorkflowUsage` reads `ReadTaskStepUsage` and reconciles against
`task_usage_events`. Plugin observations go through Host retained usage APIs,
including ownership generations, into analytics storage and publication.
`ListCanonicalUsagePage` reads the last committed projection. Returning a live
plugin action response does not write task metadata or native ledger events.
The Session Cost repository owns `server/plugin.go`, `server/collector.go`,
`server/canonical_usage.go`, `server/source_reader.go` and `ui/bundle.js`.
The production plugin must remain in its own repository.

## Panel access

Add the localized `task:panelWorkflowUsage` item next to Plan in
`AddPanelMenuItems`, gated only by a real task ID. Call existing
`addWorkflowUsagePanel({groupId})`; preserve singleton focus and placement.
Do not require a plugin, retained-history toggle or positive usage amount.
Reuse `useOpenWorkflowUsage` and `MobileWorkflowUsage` for phone Full breakdown.
`phone-task-navigation.tsx` must allow empty tasks to reach Usage. Keep its
existing drawer and the full-height breakdown instead of introducing phone docks.

## Defaults

`profiles.yaml` sets `KANDEV_FEATURES_USAGE_HISTORY` to true in production,
development, and E2E. This runtime flip was made by explicit user decision on
2026-12-31 ahead of the installed-plugin release gate; the gate remains open
and no installed receipt is claimed. Keep the backend flag registry and the
restart-required kill switch. Explicit configured, saved, or environment false
remains effective. Environment overrides outrank saved overrides, which outrank
configured and profile defaults; do not rewrite runtime_flag_overrides or
synthesize saved defaults.

The compatible plugin change manifest `collect_statistics` default and the
absent-key fallback in `collectionSetting` remain pending and must change
together. Only absent settings default true; explicit false remains false,
malformed settings fail closed with feedback, and a failed Host config read is
unknown. A stored false without provenance is preserved. Existing profile
defaults need no data migration. Validate fresh and upgraded configurations,
including Settings saves of unrelated fields. No automatic historical import of
closed sessions or widening of retained coverage is permitted; enabled native
startup adoption remains bounded and asynchronous.

## Collection

Reuse `enqueueOwnershipRefresh` and existing bounded ownership collection,
source fingerprints, revision identities and canonical readback. A changed or
stale hover result can request one current-target refresh after both settings
and ownership are verified. Passive polls of an unchanged publication do not
start another refresh. Never feed an aggregate live estimate directly into the
native ledger or blindly use legacy Report after ownership cutover.

The plugin worker owns queued collection. Closing a hover cancels only its
request-owned read/wait, not already admitted shared collection. Plugin shutdown
cancels the worker; checkpoint/reconciliation recovers unfinished work. Multiple
viewers coalesce by authorized target and source version; a cancelled viewer
does not cancel another viewer's work. Retry uncertain admission with the same
identity, revalidate eligibility before writing, and never seal an incomplete
snapshot as complete. Preserve background five-minute and final-read behavior.

Read-only preparation or invalid saved publications are not permission to scan
or save. Only an independently eligible retained target may enter the queue.
The off-path LiveUsageSource remains display-only. Retain the current finite
130-second UI attempt budget, actionable retry and last authorized publication.
An admission receipt is not publication proof; confirm canonical readback before
claiming Saved. Older Hosts remain live-only or show existing compatibility
feedback without false claims of persistence.

## Bounded collection

Today each scheduled pass and each hover inventories every prior source in the
workspace. Codex inventory lists file names and checks metadata, then rereads only
changed files. `history.rs` instead calls an uncached Tokscale parse of the complete
history of every other represented client. The Host then ranks all winning claims in
the workspace while holding a write transaction. Neither cost may remain.

Collect only admitted targets. Preserve every other source from its Host prior
metadata without opening it. Replace the whole-client inventory with the existing
session-scoped readers in `scoped.rs`, extended to emit ownership claims:

| Source | Change check | Read when changed |
|---|---|---|
| Codex | Cached path, then size and modification time | That rollout file |
| Claude, Copilot, Cursor, Antigravity, Grok | Session files and their metadata | Those files |
| OpenCode | Session-indexed row query on the read-only database | That session's rows |
| Vibe | Existing session store metadata | That session store |
| Client without a scoped reader | None | Explicit import only |

A missing cached Codex path may repeat the existing name-only directory walk.
A missing or replaced file fails closed as today. Keep full rereads of one changed
file; do not add a resumable parser. For scheduled reads, wait at least 20 times the
last read duration before rereading that source. Hover and final collection bypass
this wait but keep coalescing and the freshness window.

Delivery has two stages. The first is plugin-only and works with existing Hosts. An
unrequested pass blanks the transcript of every saved source it does not admit, so the
reader never sees it, and still sends the complete manifest. Saved sources keep their
relative order, an erased source closes its gap, and a new source follows them. If two
saved sources share a rank, the pass fails closed. Clients without a scoped reader keep
the whole-client scan in this stage, because stopping it would lose their background
saving. The Host still ranks the complete manifest. The second stage below bounds
publication and adds the reread limit.

Add a delta ownership generation to the Host contract. Its manifest names only
changed sources and their expected prior revisions. Existing ranks stay fixed and a
new source is appended after them. Resolve claims that share a key with another
source through an index on scope, collector and key, then republish only affected
aggregates. Full generations remain for import, rebuild and rank repair. Fork
quarantine, revision conflicts and erasure keep their current rules. The Host
advertises support. Without it, the plugin keeps existing full generations for
explicit import but does not start scheduled or hover whole-client scans.

## Step attribution

Attribution has two stages. The first needs no protocol change: the reader matches a
saved daily aggregate to the turns of its session that touch that day. If all of them
carry one step, the amount belongs to it; its visit is known only when the transition
also matches. A day that spans steps stays Unattributed. The second stage below adds
message times so that such a day can be divided. It replaces the first when present.

Add optional first and last occurrence times to `UsageOwnershipClaimV1`. The reader
already has message times; a merged keyless claim carries its full range. Unknown
protobuf fields would invalidate the claim digest on older Hosts, so send times only
when the Host advertises support. Times are usage evidence, not identity: they must
not enter deduplication keys or aggregate dimensions.

During publication, match each winning claim to recorded turns of its bound session.
One containing turn supplies its existing step and transition stamp. A range that
spans turns is attributed only when all of them carry the same step; its visit is
known only when the transition also matches. Usage follows the step stamped on the
turn, including when the task moves during that turn, as native usage does.
Anything else is Unattributed. Never use elapsed-time shares or the current step.

A merged range cannot show whether a message fell between turns. Before this stage
is built, give each contribution its own time or choose a split rule that keeps a
merged record inside one recorded turn. A merged range alone proves no step.

Store the result in an additive split table keyed by scope and published item
revision, written and removed in the same transaction as its aggregate. Canonical
selection stays unchanged. The selected reader uses the split only when that plugin
metric wins selection. Each split sums exactly to its aggregate; allocate integer
cost rounding by largest remainder in stable order. Transfer and erasure remove or
move split rows with their aggregate. A turn stored after its usage is matched on
that session's next publication. Usage saved before this capability stays
Unattributed until its session is collected again; there is no background rescan.

## Read reconciliation

Add an internal task/session-scoped selected-usage reader at the analytics
repository boundary, reusing the existing canonical selection and its per-metric
coverage identities. Inject it into task service at composition; do not make
HTTP calls between internal services. Read one committed publication revision
and task ownership snapshot; retry/fail on revision changes instead of mixing
pages. Batch workspace task reads; never issue one unbounded scan per task.

The selected contributions are the monetary/token authority for enabled task
and session summaries and workflow reports. Reuse native step stamps only for
selected native contributions with matching identity and coverage. Selected
plugin contributions use the split in Step attribution; the rest is Unattributed.
Do not subtract a native total from a plugin total to invent a residual, and do
not add native spend again when its coverage lost selection. Token and cost
winners may differ: preserve each metric's source, quality and missingness.

### Agent-reported and plugin usage

Native events hold ACP tokens and cost, recorded when a turn ends. The plugin reads
the transcript, including the active turn. For one proven transcript and window:

| Evidence | Tokens | Cost |
|---|---|---|
| Agent reported positive tokens and positive cost for every finished turn | Native | Native reported |
| Native complete and at least as many tokens; no reported cost | Native | Better cost basis, then native |
| Native missing turns or fewer tokens, or an active turn without the first row | Plugin | Plugin |
| Only one source has the metric | That source | That source |

Agents can send zero when they have no measurement or price, so zero is weak evidence.
Treat native zero tokens as fewer tokens, and native zero cost as no reported cost,
whenever the plugin has a positive amount. If the plugin has none, keep the reported
zero. Keep the raw native event unchanged.

Never add the sources or publish their difference as a remainder. The first row does
not compare with the plugin, so it needs no transcript read. An active turn does not
revoke it: show the amount through the last finished turn. Before the first turn ends
there is no agent evidence, so an estimate can appear and then become the reported
amount. Show the basis so that this change is explained.

The Host computes this first-row status from recorded turns and native events. Zero
tokens or cost, counter gaps, partial token evidence, unpriced events and Kandev list-price estimates do not
qualify. Expose it, with the native amounts, as a negotiated read-only field on the
current collection target and the live usage context, under the existing authorization.
The plugin checks it before resolving a command, syncing a cache or starting a reader.
A qualifying session is skipped by hover, refresh, scheduled and final collection.
If a later turn loses the evidence, normal bounded collection resumes and rereads that
session. Explicit historical import is unchanged. An older Host omits the field, so
the plugin keeps transcript collection.

The shared selector implements this table for one proven transcript and window,
including when model or provider labels differ. A finished turn that overlaps the
window without a native event counts as unreported. A transcript with cost and no
tokens is replaced only by a complete agent report. Each ready projection records
the selection rule version; an older version starts one shadow rebuild while the
previous generation stays readable, and cutover notifies open views. Native usage
outside the plugin window and unproven transcript identities keep their treatment.

Keep raw native ledger endpoints, immutable events, correction/undo, session
rollups and Office accounting contracts intact. Add a scoped display-summary
contract alongside native detail reads where needed; route Conversation summary
to it while leaving recent native turns explicitly labelled as recorded turn
coverage. Workflow totals and step reconciliation use the selected reader;
agent time and distinct turns still use their existing evidence. Retain a
separate native-ledger integrity check rather than comparing selected plugin
amounts to the native ledger. Apply the same reader to workspace workflow
statistics, including contributor pages and filters. Undated lifetime usage
participates only in all-time totals, never dated charts. Unknown profile/step
ownership cannot match a specific filter. Corrected selected native usage keeps
its correction stamps; erased or superseded contributions disappear through
existing publication rules.

With history off, use the existing native path and mark its source/coverage.
While the first enabled publication is preparing, show preparing/unavailable or
a labelled native-only provisional result, not a purported complete zero.
No task-metadata JSON cost field and no duplicate persisted cost rollup are added.
Any required query indexes are additive and tested on SQLite and PostgreSQL.

## Presentation and refresh

Carry measurement availability, partial coverage, source basis and publication
revision through typed DTOs to shared usage formatters. Preserve real zero.
No accepted events with recorded work means unavailable; no work gets the
existing empty state. A known subtotal with unknown contributors is partial.
Keep live estimates separate from published saved figures.

Publish a task-scoped invalidation after canonical commit, not mere admission.
Reuse `task.usage_updated` authorization, coalescing and reconnect behavior in
`use-workflow-usage.ts`; refresh the conversation summary similarly. Version-fence
late task/session responses and retain authorized last values on transient errors.
No tokens or cost tick optimistically in the browser.

Two triggers share this one path: the plugin collector interval for running
sessions, and a hover whose saved result is outside the 30-second freshness window.
Both collect, publish and then emit the task invalidation. An open report refetches
on that event; the plugin does not call or push amounts into the report. A closed
report loads current saved data when opened. An unchanged publication emits nothing.
The end of a workspace backlog changes no amount and so has no event. While an open
view shows a pending publication, it rereads at most six times, five seconds apart.
There is no other browser polling. A dropped event converges on reconnect or reopening.

Desktop uses the existing popover and panel; phone uses Usage drawer and full-height
`MobileWorkflowUsage`, with fixed heading/back, one internal vertical scroller,
dynamic viewport height and bottom safe area. Reuse shared model/formatters,
44px touch actions, keyboard focus return and localized text in all locales.

## Safety and diagnostics

Keep Host capability checks, workspace/task/session authorization, source binding,
fork quarantine, transfer and erasure constraints. No provider credentials or real
transcripts in fixtures. Record bounded reason codes for queue/admission/publication
failures and mismatches, without task IDs as metric labels. Existing logs and
publication state suffice; no new dashboard or scheduler.

## Delivery boundary

Core and the separately packaged plugin must be tested together before promoting
the production default. Record both revisions and package hash. Unsupported
provider shapes retain native or unavailable coverage; no guessed attribution.
